package server

// The MCP server of testgem (Model Context Protocol). An AI tool, for example
// Claude Code, connects to /mcp with the API token of a member. Each tool runs
// one route of the API inside this server, with the same token. So a tool has
// the same role checks, project access, input checks and activity log as the
// route. The list of tools is in mcp_tools.go.
//
// Over MCP the secret test data values are always hidden, also for a tester or
// a lead, because the answers go to an outside AI model:
//   - The routes give the mask "•••" in place of each secret value, as they do
//     for a viewer (hideSecrets). A save that sends the mask back keeps the
//     real value.
//   - Each other place of a secret value in the free text of an answer
//     becomes "[secret]" (scrubJSON), for example in a title, a note or test
//     code. IDs, keys, dates, roles and states stay as they are (plainField).
//   - A text that comes back unchanged with "[secret]" gets the stored text
//     back: save_case, save_shared_step and save_data_set do it (unscrub).
//     Each other write that holds "[secret]" is refused, so that the AI
//     cannot save the placeholder in place of the real text.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/testgem/testgem/internal/api"
)

// secretWord takes the place of a secret value in a text that goes to the model.
const secretWord = "[secret]"

type mcpKey struct{}

// mcpCall is in the context of each request that a tool of the MCP server
// makes to the API.
type mcpCall struct {
	projectID int64 // the project of the route; loadProject sets it
}

func fromMCP(ctx context.Context) *mcpCall {
	c, _ := ctx.Value(mcpKey{}).(*mcpCall)
	return c
}

// hideSecrets says if an answer gets the mask in place of the secret values:
// for a viewer, for each request of the MCP server, and for each request
// that signed in with an API token (guardToken puts the same mark on it).
func hideSecrets(ctx context.Context, role api.Role) bool {
	return role == api.RoleViewer || fromMCP(ctx) != nil
}

// The input schemas of the tools, made when the program starts. A tool whose
// schema cannot be made breaks /mcp with a clear message (and fails the tests).
var mcpSchemas, mcpSchemaErr = toolSchemas(mcpTools)

// mcpHandler gives the handler of /mcp. It is made at the first request.
func (s *Server) mcpHandler() http.Handler {
	s.mcpOnce.Do(func() {
		if mcpSchemaErr != nil {
			slog.Error("mcp: the tools cannot start", "err", mcpSchemaErr)
			s.mcp = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeError(w, http.StatusInternalServerError, "The MCP server of testgem cannot start. The log of the server has the reason.")
			})
			return
		}
		srv := mcp.NewServer(&mcp.Implementation{Name: "testgem", Version: "1"}, &mcp.ServerOptions{Instructions: mcpInstructions})
		for _, t := range mcpTools {
			s.addTool(srv, t)
		}
		// Stateless: each request stands alone, so a restart of testgem does
		// not break a connected AI tool.
		// The check against DNS rebinding of the SDK refuses a request that
		// comes to 127.0.0.1 with another host name. A web server on the same
		// machine that forwards to testgem sends such requests. The API token
		// protects /mcp: a web page cannot send it.
		h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
			&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
		s.mcp = s.mcpAuth(h)
	})
	return s.mcp
}

// apiHandler gives the router that the tools call. It is made one time.
func (s *Server) apiHandler() http.Handler {
	s.apiOnce.Do(func() { s.api = s.Handler() })
	return s.api
}

// mcpAuth lets a request in only with a valid API token. The session cookie
// of a browser does not work here.
func (s *Server) mcpAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		token = strings.TrimSpace(token)
		if !ok || token == "" {
			writeError(w, http.StatusUnauthorized, `Send an API token in the header "Authorization: Bearer tgm_…". Make a token in testgem, in Your settings.`)
			return
		}
		if _, err := s.tokenUser(r.Context(), token); errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "The API token is not valid. Make a new token in testgem, in Your settings.")
			return
		} else if err != nil {
			fail(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) addTool(srv *mcp.Server, t mcpTool) {
	srv.AddTool(&mcp.Tool{Name: t.name, Description: t.desc, InputSchema: mcpSchemas[t.name], Annotations: t.annotations()},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			auth := ""
			if req.Extra != nil {
				auth = req.Extra.Header.Get("Authorization")
			}
			var raw json.RawMessage
			if req.Params != nil {
				raw = req.Params.Arguments
			}
			return s.runTool(ctx, auth, t, raw), nil
		})
}

// runTool sends the call of a tool to its API route and gives the answer.
func (s *Server) runTool(ctx context.Context, auth string, t mcpTool, raw json.RawMessage) *mcp.CallToolResult {
	args := map[string]json.RawMessage{}
	if text := bytes.TrimSpace(raw); len(text) > 0 && !bytes.Equal(text, []byte("null")) {
		if err := json.Unmarshal(text, &args); err != nil {
			return toolError("The arguments must be a JSON object.")
		}
	}
	names := t.inputNames()
	for name := range args {
		if !slices.Contains(names, name) {
			return toolError(fmt.Sprintf("The tool %s has no input %q. Its inputs are: %s.", t.name, name, strings.Join(names, ", ")))
		}
	}

	path := t.path
	for _, p := range pathParams(t.path) {
		v, ok := args[p.arg]
		if !ok {
			return toolError(fmt.Sprintf("The input %q is needed.", p.arg))
		}
		text := argText(v)
		if p.typ == "integer" {
			n, ok := wholeNumber(v)
			if !ok {
				return toolError(fmt.Sprintf("The input %q must be a whole number.", p.arg))
			}
			text = strconv.FormatInt(n, 10)
		}
		path = strings.Replace(path, "{"+p.name+"}", url.PathEscape(text), 1)
	}
	q := url.Values{}
	for name, v := range t.always {
		q.Set(name, v)
	}
	for _, qp := range t.query {
		if v, ok := args[qp.name]; ok {
			q.Set(qp.name, argText(v))
		}
	}
	// A route reads an empty body, never a missing one, as from a real request.
	var body io.Reader = http.NoBody
	if t.body != nil {
		b, ok := args["body"]
		if !ok && !t.bodyOptional {
			return toolError(`The input "body" is needed.`)
		}
		if ok {
			b = dropIgnored(b)
			if !t.unscrubs && hasSecretWord(b) {
				return toolError(`The input has "[secret]". It marks a secret value that testgem hides from the AI. ` +
					`Do not send it: leave that text as it was, or write it again without "[secret]". A secret test data value shows as "•••": send "•••" to keep it.`)
			}
			body = bytes.NewReader(b)
		}
	}

	call := &mcpCall{}
	// A new route context: the router must find the route of the API, not
	// the route of /mcp.
	ictx := context.WithValue(context.WithValue(ctx, chi.RouteCtxKey, nil), mcpKey{}, call)
	target := "/api" + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ictx, t.method, target, body)
	if err != nil {
		return toolError("The inputs do not make a valid address: " + err.Error())
	}
	req.Header.Set("Authorization", auth)
	if body != http.NoBody {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.apiHandler().ServeHTTP(rec, req)

	// unread is the answer of a tool whose real answer cannot go out. A
	// change that the route saved is not an error: after an error, the AI
	// tool sends the change again (answerUnread does the same for a token).
	unread := func(what string, err error) *mcp.CallToolResult {
		slog.Error("mcp: "+what, "tool", t.name, "status", rec.Code, "err", err)
		if t.method != http.MethodGet && rec.Code >= 200 && rec.Code <= 299 {
			return toolText(savedUnread)
		}
		return toolError("Something went wrong on the server.")
	}
	var secrets []string
	if call.projectID != 0 {
		if secrets, err = s.guardSecrets(ctx, call.projectID); err != nil {
			return unread("secret values", err)
		}
	}
	if rec.Code >= 400 {
		var e api.Error
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		msg := e.Error
		if msg == "" {
			msg = http.StatusText(rec.Code)
		}
		if e.Field != "" {
			msg += " (field: " + e.Field + ")"
		}
		return toolError(fmt.Sprintf("testgem refused the call (status %d): %s", rec.Code, scrub(msg, secrets)))
	}
	text := bytes.TrimSpace(rec.Body.Bytes())
	if len(text) == 0 {
		return toolText("Done.")
	}
	if len(secrets) > 0 {
		if text, err = scrubJSON(text, secrets); err != nil {
			return unread("scrub the answer", err)
		}
	}
	return toolText(string(text))
}

func toolText(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func toolError(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// argText gives the value of an input as text for an address: a JSON string
// without its quotes, else the JSON as it is (a number, true or false).
func argText(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(bytes.TrimSpace(v))
}

// dropIgnored removes the parts of each step of a body that the server fills
// in an answer and ignores in a request: the content of a shared step
// ("shared"), and the name, type and size of a screenshot (the server reads
// only "image.id" and takes the rest from the stored picture). The AI sends a
// case back as get_case gave it, so these parts can come back with "[secret]"
// in them (a file name can hold a secret value), and they must not make the
// save fail. A body that is not valid JSON stays as it is: the route refuses it.
func dropIgnored(body json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return body
	}
	found := false
	var walk func(field string, v any)
	walk = func(field string, v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				if m, ok := e.(map[string]any); ok && field == "steps" {
					if _, ok := m["shared"]; ok {
						delete(m, "shared")
						found = true
					}
					if img, ok := m["image"].(map[string]any); ok {
						for _, k := range []string{"name", "content_type", "size"} {
							if _, ok := img[k]; ok {
								delete(img, k)
								found = true
							}
						}
					}
				}
				walk(field, e)
			}
		case map[string]any:
			for k, e := range x {
				walk(k, e)
			}
		}
	}
	walk("", v)
	if !found {
		return body
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return body
	}
	return bytes.TrimSpace(buf.Bytes())
}

// scrubJSON takes the secret values out of the free text of a JSON answer.
// The names of the fields stay, and so do the values of plain fields.
func scrubJSON(text []byte, secrets []string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var walk func(field string, v any) any
	walk = func(field string, v any) any {
		switch x := v.(type) {
		case string:
			if plainField(field) || isTime(x) {
				return x
			}
			return scrub(x, secrets)
		case []any:
			for i := range x {
				x[i] = walk(field, x[i])
			}
		case map[string]any:
			for k := range x {
				if namedByUser[field] {
					// A key here is a parameter name or a step number, not
					// a field name: "email" or "status" must not be plain.
					x[k] = walk("", x[k])
				} else {
					x[k] = walk(k, x[k])
				}
			}
		}
		return v
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(walk("", v)); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

// plainFields hold IDs, keys, dates, emails and fixed choices, never free
// text. A secret value such as "2026" or "admin" must not change them: the
// AI would get wrong dates, roles and row keys, and could not save them back.
var plainFields = map[string]bool{
	"id": true, "key": true, "keys": true, "row_key": true, "project_key": true, "email": true, "hint": true,
	"role": true, "my_role": true, "status": true, "last_run": true, "state": true, "type": true, "kind": true,
	"priority": true, "automation": true, "review_state": true, "sync_state": true, "source": true,
	"visibility": true, "pass_rule": true, "scope_kind": true, "started_by": true, "failure_label": true,
	"content_type": true, "commit": true, "commit_sha": true, "base_sha": true, "head_sha": true, "automation_rating": true,
	// The code map: the tools match units by path and hash, and the lines and
	// names come from the code, not from a person.
	"path": true, "hash": true, "sha": true, "range": true, "symbol": true, "decision": true, "file_state": true,
	// Addresses that testgem or GitHub makes: a link with "[secret]" in it
	// does not work, and the AI cannot tell which part is a secret value.
	"url": true, "repo_url": true, "repo": true, "issue_url": true, "source_url": true, "api_url": true, "photo": true, "link": true,
	// The curl command of an upload link (get_screenshot_upload_link): it holds the link.
	"command": true,
	// The code of a description: the AI tool sends it back.
	"description_rev": true,
}

// namedByUser are the fields that hold a map with keys that a person chose:
// the values of a data row and the defaults of shared step parameters (by
// parameter name), and the step and precondition marks of a result (by place).
var namedByUser = map[string]bool{"values": true, "defaults": true, "step_marks": true, "pre_marks": true, "set_step_marks": true, "set_pre_marks": true}

func plainField(field string) bool {
	return plainFields[field] || strings.HasSuffix(field, "_id") || strings.HasSuffix(field, "_at")
}

// isTime says if a text is a date and time, as the API writes them.
func isTime(s string) bool {
	_, err := time.Parse(time.RFC3339Nano, s)
	return err == nil
}

// hasSecretWord says if a text value of a JSON body holds "[secret]". It reads
// the decoded values, so an escaped form (\u005bsecret]) counts too.
func hasSecretWord(body []byte) bool {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return bytes.Contains(body, []byte(secretWord))
	}
	var walk func(any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case string:
			return strings.Contains(x, secretWord)
		case []any:
			return slices.ContainsFunc(x, walk)
		case map[string]any:
			for k, e := range x {
				if strings.Contains(k, secretWord) || walk(e) {
					return true
				}
			}
		}
		return false
	}
	return walk(v)
}

// wholeNumber reads an input that must be a whole number: a JSON number such
// as 12 or 12.0, or a text such as "12".
func wholeNumber(v json.RawMessage) (int64, bool) {
	var s string
	if json.Unmarshal(v, &s) == nil {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return n, err == nil
	}
	var f float64
	if json.Unmarshal(v, &f) != nil || f != math.Trunc(f) || math.Abs(f) > 1<<53 {
		return 0, false
	}
	return int64(f), true
}

// ---- unscrub: the stored text back where "[secret]" came back --------------

// errSecretWord is the answer to a save that still holds "[secret]".
var errSecretWord = errField("", `The input has "[secret]" in a text that you changed, or in a new text. It marks a secret value that testgem hides from an AI tool and from an API token. `+
	`Leave the text as it was, or write it again without "[secret]". When two values of a list (tags, options) show the same text with "[secret]", keep both or remove both. `+
	`A secret test data value shows as "•••": send "•••" to keep it.`)

// unscrub gives the stored text when the text came back unchanged from the
// MCP server, with "[secret]" in it. Else it gives the text as it came.
func unscrub(in, old string, secrets []string) string {
	if strings.Contains(in, secretWord) && scrub(old, secrets) == in {
		return old
	}
	return in
}

// unscrubList does unscrub for each value of a list (tags, options) that
// came back unchanged. Two stored values can show as the same text, for
// example "admin" and "root" both as "[secret]". When all of them came back,
// they get their stored values in their order. When only some came back,
// testgem cannot know which ones, so they keep "[secret]" and the save is
// refused.
func unscrubList(in, old []string, secrets []string) {
	done := map[string]bool{}
	for _, v := range in {
		if !strings.Contains(v, secretWord) || done[v] {
			continue
		}
		done[v] = true
		var stored []string
		for _, o := range old {
			if scrub(o, secrets) == v {
				stored = append(stored, o)
			}
		}
		var places []int
		for i, x := range in {
			if x == v {
				places = append(places, i)
			}
		}
		one := len(stored) > 0 && !slices.ContainsFunc(stored, func(o string) bool { return o != stored[0] })
		for k, i := range places {
			switch {
			case one:
				in[i] = stored[0]
			case len(stored) == len(places):
				in[i] = stored[k]
			}
		}
	}
}

// unscrubCase puts the stored text back in a case or in the test data of a
// data set. Steps match by their place, rows by their row key, and values
// by the parameter.
func unscrubCase(in *api.CaseContent, old api.CaseContent, secrets []string) {
	in.Title = unscrub(in.Title, old.Title, secrets)
	unscrubPreconds(in.Preconditions, old.Preconditions, secrets)
	in.DataSetName = unscrub(in.DataSetName, old.DataSetName, secrets)
	unscrubList(in.Tags, old.Tags, secrets)
	for i := range in.Definitions {
		for _, o := range old.Definitions {
			if o.ID == in.Definitions[i].ID && o.ID != 0 {
				in.Definitions[i].Name = unscrub(in.Definitions[i].Name, o.Name, secrets)
				in.Definitions[i].Category = unscrub(in.Definitions[i].Category, o.Category, secrets)
				in.Definitions[i].Text = unscrub(in.Definitions[i].Text, o.Text, secrets)
			}
		}
	}
	for i := range in.Steps {
		if i < len(old.Steps) {
			in.Steps[i].Action = unscrub(in.Steps[i].Action, old.Steps[i].Action, secrets)
			in.Steps[i].Expected = unscrub(in.Steps[i].Expected, old.Steps[i].Expected, secrets)
		}
	}
	oldParams := map[string]api.Param{}
	for _, p := range old.Params {
		oldParams[p.Key] = p
	}
	for i := range in.Params {
		unscrubList(in.Params[i].Options, oldParams[in.Params[i].Key].Options, secrets)
	}
	oldRows := map[string]api.DataRow{}
	for _, row := range old.Rows {
		oldRows[row.RowKey] = row
	}
	for _, row := range in.Rows {
		prev, ok := oldRows[row.RowKey]
		if !ok || row.RowKey == "" {
			continue
		}
		for k, v := range row.Values {
			row.Values[k] = unscrub(v, prev.Values[k], secrets)
		}
	}
}

// unscrubSteps puts the stored text back in steps that match by their place.
func unscrubSteps(in, old []api.Step, secrets []string) {
	for i := range in {
		if i < len(old) {
			in[i].Action = unscrub(in[i].Action, old[i].Action, secrets)
			in[i].Expected = unscrub(in[i].Expected, old[i].Expected, secrets)
		}
	}
}

// unscrubPreconds puts the stored text back in preconditions and their setup
// steps. They match by their place.
func unscrubPreconds(in, old []api.Precondition, secrets []string) {
	for i := range in {
		if i < len(old) {
			in[i].Text = unscrub(in[i].Text, old[i].Text, secrets)
			unscrubSteps(in[i].Steps, old[i].Steps, secrets)
		}
	}
}

// unscrubShared puts the stored text back in a shared step.
func unscrubShared(in *api.SharedContent, old api.SharedContent, oldTitle string, secrets []string) {
	in.Title = unscrub(in.Title, oldTitle, secrets)
	for i := range in.Steps {
		if i < len(old.Steps) {
			in.Steps[i].Action = unscrub(in.Steps[i].Action, old.Steps[i].Action, secrets)
			in.Steps[i].Expected = unscrub(in.Steps[i].Expected, old.Steps[i].Expected, secrets)
		}
	}
	for i, p := range in.Params {
		j := slices.IndexFunc(old.Params, func(o api.SharedParam) bool { return o.Key == p.Key })
		if j < 0 {
			continue
		}
		if p.Type != api.ParamSecret {
			in.Params[i].Default = unscrub(p.Default, old.Params[j].Default, secrets)
		}
		unscrubList(in.Params[i].Options, old.Params[j].Options, secrets)
	}
}

// mcpUnscrub is the step of a save route for a request of the MCP server: it
// puts the stored text back where it came back unchanged (fix), then refuses
// the save when "[secret]" is still in it. Other requests pass with no change.
func (s *Server) mcpUnscrub(ctx context.Context, projectID int64, content any, fix func(secrets []string)) error {
	if fromMCP(ctx) == nil {
		return nil
	}
	secrets, err := s.secretValues(ctx, projectID)
	if err != nil {
		return err
	}
	fix(secrets)
	b, err := json.Marshal(content)
	if err != nil {
		return err
	}
	if hasSecretWord(b) {
		return errSecretWord
	}
	return nil
}

// hideSecretText gives the function that an answer uses before it cuts or searches a text: over
// MCP and for an API token it puts "[secret]" in place of each secret value. Else the text stays.
func (s *Server) hideSecretText(ctx context.Context, projectID int64) (func(string) string, error) {
	if fromMCP(ctx) == nil {
		return func(text string) string { return text }, nil
	}
	secrets, err := s.secretValues(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return func(text string) string { return scrub(text, secrets) }, nil
}

// ---- tool inputs -----------------------------------------------------------

// mcpTool is one tool of the MCP server: one route of the API.
type mcpTool struct {
	name   string
	method string
	path   string // the route below /api, as in server.go, with no "/" at the end
	desc   string
	query  []mcpQuery
	// always are query values that the tool sends in each call. They are not inputs of the tool.
	always map[string]string
	// body is a value of the type that the route reads, or nil for no body.
	body         any
	bodyOptional bool
	bodyDesc     string
	// unscrubs: the route puts the stored text back where "[secret]" came
	// back unchanged, and refuses the rest itself (mcpUnscrub).
	unscrubs bool
}

// mcpQuery is a value that the route reads from the address (?name=value).
type mcpQuery struct {
	name, desc string
	enum       []string
}

type pathParam struct {
	name string // the name in the route, for example "number"
	arg  string // the name of the tool input, for example "project" for {key}
	typ  string // "string" or "integer"
	desc string
	enum []string
}

// pathParams gives the parameters of a route, with a description that
// depends on the part of the route before it.
func pathParams(path string) []pathParam {
	var out []pathParam
	parts := strings.Split(path, "/")
	for i, part := range parts {
		name, ok := strings.CutPrefix(part, "{")
		if !ok {
			continue
		}
		name = strings.TrimSuffix(name, "}")
		before := ""
		if i > 0 {
			before = parts[i-1]
		}
		p := pathParam{name: name, arg: name, typ: "integer"}
		switch name {
		case "key":
			p.arg, p.typ = "project", "string"
			p.desc = "The key of the project, for example CHK. An old key of the project works too."
		case "number":
			p.desc = map[string]string{
				"cases":        "The number of the case: 12 for CHK-TC12.",
				"runs":         "The number of the run in the project.",
				"shared-steps": "The number of the shared step: 3 for CHK-S3.",
			}[before]
		case "version":
			p.desc = "The version number."
		case "change":
			p.desc = "The ID of a change of the name or the description. list_folder_changes gives them."
		case "result":
			p.desc = "The ID of a result in the run (each data row of each case has one). get_run and list_run_items give them."
		case "item":
			p.desc = "The ID of a case in the run (an item). get_run and list_run_items give them."
		case "issue":
			p.desc = "The number of the GitHub issue."
		case "action":
			p.typ, p.enum = "string", []string{"accept", "reject", "undo"}
			p.desc = "What to do with the proposal. An undo is possible for 7 days after an accept."
		case "id":
			p.desc = "The ID of the " + map[string]string{
				"groups":           "project group",
				"folders":          "folder",
				"data-sets":        "data set",
				"definitions":      "definition",
				"run-types":        "run type",
				"step-suggestions": "step suggestion",
				"row-suggestions":  "row suggestion",
				"inbox":            "proposal in the AI inbox",
				"inbox-seen":       "notice in the AI inbox",
			}[before] + "."
		}
		out = append(out, p)
	}
	return out
}

// inputNames gives the names of all inputs of the tool.
func (t mcpTool) inputNames() []string {
	var out []string
	for _, p := range pathParams(t.path) {
		out = append(out, p.arg)
	}
	for _, q := range t.query {
		out = append(out, q.name)
	}
	if t.body != nil {
		out = append(out, "body")
	}
	return out
}

// toolSchemas makes the input schema of each tool.
func toolSchemas(tools []mcpTool) (map[string]*jsonschema.Schema, error) {
	out := map[string]*jsonschema.Schema{}
	for _, t := range tools {
		sc, err := t.schema()
		if err != nil {
			return nil, fmt.Errorf("the tool %s: %w", t.name, err)
		}
		out[t.name] = sc
	}
	return out, nil
}

func (t mcpTool) schema() (*jsonschema.Schema, error) {
	props := map[string]*jsonschema.Schema{}
	required := []string{}
	order := []string{}
	for _, p := range pathParams(t.path) {
		props[p.arg] = &jsonschema.Schema{Type: p.typ, Description: p.desc, Enum: anySlice(p.enum)}
		required = append(required, p.arg)
		order = append(order, p.arg)
	}
	for _, q := range t.query {
		props[q.name] = &jsonschema.Schema{Type: "string", Description: q.desc, Enum: anySlice(q.enum)}
		order = append(order, q.name)
	}
	if t.body != nil {
		b, err := bodySchema(t.body)
		if err != nil {
			return nil, err
		}
		b.Description = t.bodyDesc
		props["body"] = b
		order = append(order, "body")
		if !t.bodyOptional {
			required = append(required, "body")
		}
	}
	return &jsonschema.Schema{Type: "object", Properties: props, Required: required, PropertyOrder: order,
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}}}, nil
}

func (t mcpTool) annotations() *mcp.ToolAnnotations {
	if t.method == http.MethodGet {
		return &mcp.ToolAnnotations{ReadOnlyHint: true}
	}
	destructive := t.method == http.MethodDelete
	return &mcp.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: t.method == http.MethodPut || t.method == http.MethodDelete}
}

func anySlice(s []string) []any {
	if len(s) == 0 {
		return nil
	}
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// bodySchema gives the JSON schema of a body type. No field is required in
// the schema: a field that is not sent has its zero value, as for each other
// API client, and the route says what is missing.
func bodySchema(v any) (*jsonschema.Schema, error) {
	sc, err := jsonschema.ForType(reflect.TypeOf(v), &jsonschema.ForOptions{})
	if err != nil {
		return nil, fmt.Errorf("the schema of %T: %w", v, err)
	}
	var strip func(*jsonschema.Schema)
	strip = func(sc *jsonschema.Schema) {
		if sc == nil {
			return
		}
		sc.Required = nil
		for _, p := range sc.Properties {
			strip(p)
		}
		strip(sc.Items)
		strip(sc.AdditionalProperties)
		for _, x := range sc.AnyOf {
			strip(x)
		}
		for _, x := range sc.OneOf {
			strip(x)
		}
	}
	strip(sc)
	return sc, nil
}
