package server_test

// Tests of the MCP server (/mcp): an AI tool that connects with an API token
// and calls the routes of the API as tools.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/go-chi/chi/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/config"
	"github.com/testgem/testgem/internal/server"
)

// bearer adds the API token to each request of the MCP client.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// newToken makes an API token for the member of the client.
func (c *client) newToken() string {
	c.t.Helper()
	var tok api.Token
	c.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "AI tool"}, &tok)
	return tok.Secret
}

// mcpClient is a connection to the MCP server with one API token.
type mcpClient struct {
	t  *testing.T
	cs *mcp.ClientSession
}

func connectMCP(t *testing.T, base, token string) *mcpClient {
	t.Helper()
	tr := &mcp.StreamableClientTransport{Endpoint: base + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}}}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatalf("connect to /mcp: %v", err)
	}
	t.Cleanup(func() { cs.Close() })
	return &mcpClient{t: t, cs: cs}
}

// call calls a tool. It gives the text of the answer and if it is an error.
func (m *mcpClient) call(name string, args map[string]any) (string, bool) {
	m.t.Helper()
	res, err := m.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		m.t.Fatalf("%s: %v", name, err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

// must calls a tool, fails the test on an error, and decodes the answer.
func (m *mcpClient) must(name string, args map[string]any, out any) string {
	m.t.Helper()
	text, isErr := m.call(name, args)
	if isErr {
		m.t.Fatalf("%s %v: error: %s", name, args, text)
	}
	if out != nil {
		if err := json.Unmarshal([]byte(text), out); err != nil {
			m.t.Fatalf("%s: decode: %v: %s", name, err, text)
		}
	}
	return text
}

// mustFail calls a tool and fails the test when the answer is not an error
// that contains want.
func (m *mcpClient) mustFail(name string, args map[string]any, want string) {
	m.t.Helper()
	text, isErr := m.call(name, args)
	if !isErr || !strings.Contains(text, want) {
		m.t.Fatalf("%s %v: got error=%v %q, want an error with %q", name, args, isErr, text, want)
	}
}

// An MCP client cuts a long text at its end and tells nobody, so each text must fit. The instructions
// name only tools that exist.
func TestMCPTextsFit(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	m := connectMCP(t, a.base, a.newToken())
	list, err := m.cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	fits := func(what, text string) {
		t.Helper()
		if n := len(utf16.Encode([]rune(text))); n == 0 || n > 2048 {
			t.Errorf("%s has %d characters, want 1 to 2048: a client cuts the rest", what, n)
		}
	}
	instructions := m.cs.InitializeResult().Instructions
	fits("the text of the instructions", instructions)
	tools := map[string]bool{}
	for _, tool := range list.Tools {
		tools[tool.Name] = true
		fits("the description of "+tool.Name, tool.Description)
	}
	fields := []string{"base_version", "description_rev", "preconditions_rev"}
	for _, name := range regexp.MustCompile(`[a-z]+(_[a-z]+)+`).FindAllString(instructions, -1) {
		if !tools[name] && name != "ask_ai" && !slices.Contains(fields, name) {
			t.Errorf("the instructions name %q, which is not a tool", name)
		}
	}
	// The rules that an AI tool cannot find out by itself.
	for _, want := range []string{"•••", "[secret]", "base_version", "description_rev", "[[name]]", "@CHK-TC12-2"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("the instructions do not have %q", want)
		}
	}
}

func TestMCPNeedsAnAPIToken(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	initialize := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	host := ""
	post := func(auth string) int {
		req, _ := http.NewRequest("POST", a.base+"/mcp", bytes.NewReader(initialize))
		if host != "" {
			req.Host = host
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if got := post(""); got != 401 {
		t.Errorf("no token: status %d, want 401", got)
	}
	if got := post("Bearer tgm_not-a-token"); got != 401 {
		t.Errorf("a wrong token: status %d, want 401", got)
	}
	// The session cookie of a browser does not sign in: the client of the app has it.
	if got := a.do("POST", "/mcp", json.RawMessage(initialize), nil); got != 401 {
		t.Errorf("the session cookie only: status %d, want 401", got)
	}
	if got := post("Bearer " + a.newToken()); got != 200 {
		t.Errorf("a valid token: status %d, want 200", got)
	}
	// A web server on the same machine forwards the requests to 127.0.0.1
	// with the public host name.
	host = "testgem.example.com"
	if got := post("Bearer " + a.newToken()); got != 200 {
		t.Errorf("a request that a web server forwards: status %d, want 200", got)
	}

	m := connectMCP(t, a.base, a.newToken())
	list, err := m.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tools, _ := server.MCPRoutes()
	if len(list.Tools) != len(tools) {
		t.Fatalf("the server lists %d tools, want %d", len(list.Tools), len(tools))
	}
	for _, tool := range list.Tools {
		if tool.Description == "" {
			t.Errorf("the tool %s has no description", tool.Name)
		}
	}
}

// Each route of the API is a tool or is in the list of routes that are not
// offered. So a route that someone adds later must be put in one of them.
func TestMCPCoversEachRoute(t *testing.T) {
	tools, notOffered := server.MCPRoutes()
	for route, name := range tools {
		if _, ok := notOffered[route]; ok {
			t.Errorf("%s is the tool %s and is in the list of routes that are not offered", route, name)
		}
	}
	routes := server.New(config.Config{}, nil, nil, nil, nil).Handler().(chi.Routes)
	seen := map[string]bool{}
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api/") {
			return nil
		}
		key := method + " " + strings.TrimSuffix(route, "/")
		seen[key] = true
		_, isTool := tools[key]
		_, skipped := notOffered[key]
		if !isTool && !skipped {
			t.Errorf("the route %s is not a tool of the MCP server: add it to mcpTools, or to mcpNotOffered with the reason", key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) < 100 {
		t.Fatalf("the walk found only %d routes: the walk of the router is broken", len(seen))
	}
	for route, name := range tools {
		if !seen[route] {
			t.Errorf("the tool %s calls %s, which is not a route of the API", name, route)
		}
	}
	for route := range notOffered {
		if !seen[route] {
			t.Errorf("mcpNotOffered has %s, which is not a route of the API", route)
		}
	}
}

// A tool does what its route does, as the member of the token.
func TestMCPToolsUseTheAPI(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	m := connectMCP(t, a.base, a.newToken())

	var projects []api.Project
	m.must("list_projects", nil, &projects)
	if len(projects) != 1 || projects[0].Key != "CHK" {
		t.Fatalf("list_projects: got %+v, want CHK", projects)
	}

	var c api.Case
	m.must("create_case", map[string]any{"project": "CHK", "body": map[string]any{
		"title": "Refund an order", "priority": "high",
		"steps": []map[string]any{{"kind": "inline", "action": "Open the order.", "expected": "The order shows."}},
	}}, &c)
	if c.Number != 1 || c.Version != 1 {
		t.Fatalf("create_case: got case %d version %d, want case 1 version 1", c.Number, c.Version)
	}
	var fromAPI api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &fromAPI)
	if fromAPI.Title != "Refund an order" {
		t.Fatalf("the API gives the title %q, want the title that the tool sent", fromAPI.Title)
	}

	// A save makes a version, and a save from an old version is refused, as in the API.
	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	c.Title = "Refund a paid order"
	m.must("save_case", map[string]any{"project": "chk", "number": "1", "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, &c)
	if c.Version != 2 || c.Title != "Refund a paid order" {
		t.Fatalf("save_case: got version %d %q, want version 2 with the new title", c.Version, c.Title)
	}
	m.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: 1, CaseContent: c.CaseContent}}, "status 409")
	// The description of get_case says to leave folder_preconditions out of
	// save_case: the API refuses a field that the save does not have.
	m.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": map[string]any{
		"base_version": c.Version, "title": c.Title, "steps": c.Steps, "folder_preconditions": []any{}}}, "status 400")
	var tools []string
	listed, err := m.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range listed.Tools {
		if tl.Name == "get_case" {
			tools = append(tools, tl.Description)
		}
	}
	if len(tools) != 1 || !strings.Contains(tools[0], "leave folder_preconditions out of save_case") {
		t.Fatalf("the description of get_case: %q", tools)
	}
	// list_cases has no subfolders: the owner removed "Include subfolders" on 2026-12-17.
	for _, tl := range listed.Tools {
		if tl.Name == "list_cases" {
			schema, _ := json.Marshal(tl.InputSchema)
			if strings.Contains(string(schema), "subfolders") {
				t.Errorf("list_cases still offers subfolders: %s", schema)
			}
		}
	}

	// The query values of a route are inputs of the tool.
	var list api.CaseList
	m.must("list_cases", map[string]any{"project": "CHK", "q": "priority:low"}, &list)
	if list.Total != 0 {
		t.Fatalf("list_cases priority:low: got %d cases, want 0", list.Total)
	}
	m.must("list_cases", map[string]any{"project": "CHK", "q": "refund", "limit": 1}, &list)
	if list.Total != 1 || len(list.Cases) != 1 {
		t.Fatalf("list_cases refund: got %+v, want the one case", list)
	}

	// The messages of the API come back, so that the AI can correct its call.
	m.mustFail("create_case", map[string]any{"project": "CHK", "body": map[string]any{"title": ""}}, "status 422")
	m.mustFail("get_case", map[string]any{"project": "CHK", "number": 1, "colour": "red"}, `no input "colour"`)
	m.mustFail("get_case", map[string]any{"project": "CHK"}, `"number" is needed`)
	m.mustFail("get_case", map[string]any{"project": "NOPE", "number": 1}, "status 404")
}

func TestMCPKeepsTheRoles(t *testing.T) {
	a := closedProject(t) // CHK is for its members only
	outsider, _ := a.member(t, "Olga", api.RoleLead)
	viewer, viewerID := a.member(t, "Vic", api.RoleViewer)
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members",
		Members: []api.ProjectMemberSet{{UserID: viewerID, Role: api.RoleViewer}}}, nil)

	// A member who cannot open the project gets "no such project", as in the API.
	o := connectMCP(t, a.base, outsider.newToken())
	o.mustFail("get_case", map[string]any{"project": "CHK", "number": 1}, "status 404")
	var projects []api.Project
	o.must("list_projects", nil, &projects)
	if len(projects) != 0 {
		t.Fatalf("list_projects for a member who cannot open CHK: got %+v, want none", projects)
	}

	// A viewer reads, but cannot write.
	v := connectMCP(t, a.base, viewer.newToken())
	var c api.Case
	v.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	c.Title = "Changed by a viewer"
	v.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, "status 403")
}

// Over MCP, secret test data values are hidden also from a tester, because
// the answers go to an outside AI model.
func TestMCPHidesSecretValues(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a card",
		Preconditions: []api.Precondition{{Text: "The card PIN is 9731.",
			Steps: []api.Step{{Kind: api.StepInline, Action: "Set the PIN 9731 on the test card.", Expected: "The bank accepts 9731."}}}},
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {pin}.", Expected: "The payment is done."}},
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}, {Key: "card", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"pin": "9731", "card": "Visa"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Logins",
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "hunter2-long"}}}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
	runPath := fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number)
	a.must(200, "GET", runPath, nil, &run)
	result := run.Items[0].Results[0].ID
	a.must(200, "PUT", fmt.Sprintf("%s/results/%d", runPath, result), api.ResultUpdate{Status: "failed", Actual: new("PIN 9731 was refused.")}, nil)

	tester, _ := a.member(t, "Tess", api.RoleTester)
	// In the app, a tester sees the real value.
	var c api.Case
	tester.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Rows[0].Values["pin"] != "9731" {
		t.Fatalf("the app gives the tester the pin %q, want the real value", c.Rows[0].Values["pin"])
	}

	m := connectMCP(t, a.base, tester.newToken())
	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"get_case", map[string]any{"project": "CHK", "number": 1}},
		{"get_run", map[string]any{"project": "CHK", "number": run.Number}},
		{"list_data_sets", map[string]any{"project": "CHK"}},
		{"get_case_results", map[string]any{"project": "CHK", "number": 1}},
		{"get_result_history", map[string]any{"project": "CHK", "number": run.Number, "result": result}},
	} {
		text := m.must(call.tool, call.args, nil)
		if strings.Contains(text, "9731") || strings.Contains(text, "hunter2-long") {
			t.Errorf("%s gives a secret value over MCP: %s", call.tool, text)
		}
	}

	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	if c.Rows[0].Values["pin"] != "•••" || c.Rows[0].Values["card"] != "Visa" {
		t.Fatalf("get_case over MCP: got the values %v, want the mask for the pin only", c.Rows[0].Values)
	}
	if pre := c.Preconditions[0]; pre.Text != "The card PIN is [secret]." || pre.Steps[0].Action != "Set the PIN [secret] on the test card." {
		t.Fatalf("get_case over MCP: got the preconditions %+v, want the secret value replaced", c.Preconditions)
	}

	// A text that comes back unchanged with "[secret]" keeps the stored text.
	c.Tags = []string{"payments"}
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, &c)
	var stored api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &stored)
	if pre := stored.Preconditions[0]; pre.Text != "The card PIN is 9731." || pre.Steps[0].Action != "Set the PIN 9731 on the test card." ||
		pre.Steps[0].Expected != "The bank accepts 9731." || stored.Tags[0] != "payments" {
		t.Fatalf("after a save with the unchanged preconditions: got %+v %v, want the stored texts and the new tag", stored.Preconditions, stored.Tags)
	}
	// A changed text with "[secret]" is refused: it would put the placeholder in place of the real text.
	c.Preconditions[0].Text = "The card PIN is [secret]!"
	m.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, `"[secret]"`)
	c.Preconditions[0].Text = "The card PIN is [secret]."
	c.Preconditions[0].Steps[0].Action = "Set the PIN [secret] again."
	m.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, `"[secret]"`)
	// Also in an escaped form, in each other write.
	raw := json.RawMessage(`{"project":"CHK","body":{"title":"Sign in as \u005bsecret]","steps":[{"kind":"inline","action":"Go."}]}}`)
	res, err := m.cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_case", Arguments: raw})
	if err != nil || !res.IsError {
		t.Fatalf("create_case with an escaped [secret]: got %+v, %v; want a refusal", res, err)
	}
	// A save with the mask keeps the real value.
	c.Preconditions = []api.Precondition{{Text: "The card is valid.", Steps: []api.Step{}}}
	c.Title = "Pay with a saved card"
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Title != "Pay with a saved card" || c.Rows[0].Values["pin"] != "9731" {
		t.Fatalf("after a save over MCP: got %q with the pin %q, want the new title and the real pin", c.Title, c.Rows[0].Values["pin"])
	}
}

// The description of a folder is free text: MCP hides a secret value in it,
// and a rename with no description keeps the stored text.
func TestMCPFolderDescriptionHidesSecrets(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"pin": "9731"}}}}}, nil)
	desc := "Cases that use the PIN 9731."
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, Description: &desc}, &f)
	stored := func() string {
		var folders []api.Folder
		a.must(200, "GET", "/api/projects/CHK/folders", nil, &folders)
		return folders[0].Description
	}

	tester, _ := a.member(t, "Tess", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())
	var folders []api.Folder
	text := m.must("list_folders", map[string]any{"project": "CHK"}, &folders)
	if strings.Contains(text, "9731") || folders[0].Description != "Cases that use the PIN [secret]." {
		t.Fatalf("list_folders over MCP: %s", text)
	}
	// A rename with no description keeps the stored text.
	m.must("update_folder", map[string]any{"project": "CHK", "id": f.ID, "body": map[string]any{"name": "Payments"}}, nil)
	if got := stored(); got != desc {
		t.Fatalf("a rename over MCP changed the description to %q", got)
	}
	// The description with "[secret]" sent back unchanged keeps the stored text.
	var read api.Folder
	m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &read)
	m.must("update_folder", map[string]any{"project": "CHK", "id": f.ID,
		"body": map[string]any{"name": "Payments", "description": read.Description, "description_rev": read.DescriptionRev}}, nil)
	if got := stored(); got != desc {
		t.Fatalf("an unchanged description over MCP: stored %q, want %q", got, desc)
	}
	// A changed description with "[secret]" is refused.
	m.mustFail("update_folder", map[string]any{"project": "CHK", "id": f.ID,
		"body": map[string]any{"name": "Payments", "description": "Use [secret] here.", "description_rev": read.DescriptionRev}}, `"[secret]"`)

	// The preconditions of a folder: the same rules, by place.
	a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID), map[string]any{"preconditions_rev": 0,
		"preconditions": []api.Precondition{{Text: "The card has the PIN 9731.",
			Steps: []api.Step{{Kind: api.StepInline, Action: "Type 9731 in the bank page.", Expected: "9731 works."}}}}}, nil)
	m.must("list_folders", map[string]any{"project": "CHK"}, &folders)
	pre := folders[0].Preconditions
	if len(pre) != 1 || pre[0].Text != "The card has the PIN [secret]." || pre[0].Steps[0].Action != "Type [secret] in the bank page." {
		t.Fatalf("list_folders over MCP: the preconditions are %+v, want the secret value replaced", pre)
	}
	pre = append(pre, api.Precondition{Text: "The bank page is open.", Steps: []api.Step{}})
	m.must("update_folder", map[string]any{"project": "CHK", "id": f.ID,
		"body": map[string]any{"preconditions": pre, "preconditions_rev": folders[0].PreconditionsRev}}, nil)
	var full []api.Folder
	a.must(200, "GET", "/api/projects/CHK/folders", nil, &full)
	if got := full[0].Preconditions; len(got) != 2 || got[0].Text != "The card has the PIN 9731." || got[0].Steps[0].Action != "Type 9731 in the bank page." ||
		got[0].Steps[0].Expected != "9731 works." || got[1].Text != "The bank page is open." {
		t.Fatalf("after an update over MCP with the unchanged texts: %+v", got)
	}
	pre[0].Steps[0].Action = "Type [secret] twice."
	m.mustFail("update_folder", map[string]any{"project": "CHK", "id": f.ID,
		"body": map[string]any{"preconditions": pre, "preconditions_rev": full[0].PreconditionsRev}}, `"[secret]"`)
	// A new description over MCP is saved.
	m.must("update_folder", map[string]any{"project": "CHK", "id": f.ID,
		"body": map[string]any{"name": "Payments", "description": "Card cases.", "description_rev": read.DescriptionRev}}, nil)
	if got := stored(); got != "Card cases." {
		t.Fatalf("update_folder over MCP: the description is %q", got)
	}
	// A description with no name keeps the name.
	m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &read)
	m.must("update_folder", map[string]any{"project": "CHK", "id": f.ID, "body": map[string]any{"description": "Cards.", "description_rev": read.DescriptionRev}}, nil)
	var after []api.Folder
	a.must(200, "GET", "/api/projects/CHK/folders", nil, &after)
	if after[0].Name != "Payments" || after[0].Description != "Cards." {
		t.Fatalf("update_folder over MCP with no name: %+v", after[0])
	}
}

// A search over MCP reads the text that the tool gets, with "[secret]" in
// place of each secret value: a tool must not test a guess of a secret value
// with the count of the results.
func TestMCPSearchHidesSecrets(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title:  "Sign in with hunter22",
		Steps:  []api.SharedLine{{Action: "Open the sign-in page."}, {Action: "Type hunter22 in the password field."}},
		Params: []api.SharedParam{{Key: "password", Type: api.ParamSecret, Default: "hunter22"}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Leave the shop", Steps: []api.SharedLine{{Action: "Type hunter22 at the end."}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Log in as hunter22"}}, nil)

	// A member in the browser reads the text, so the search finds it.
	var picks api.SharedPickList
	a.must(200, "GET", "/api/projects/CHK/shared-steps/search?q=hunter22", nil, &picks)
	if picks.Total != 2 {
		t.Fatalf("the search of a member: %+v", picks)
	}
	var cases api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?q=hunter22", nil, &cases)
	if cases.Total != 1 {
		t.Fatalf("the case search of a member: %+v", cases)
	}

	m := connectMCP(t, a.base, a.newToken())
	for _, q := range []string{"hunter22", "hunter", "HUNT", "22 in the"} {
		text := m.must("search_shared_steps", map[string]any{"project": "CHK", "q": q}, &picks)
		if picks.Total != 0 {
			t.Fatalf("search_shared_steps %q over MCP found a secret value: %s", q, text)
		}
		text = m.must("list_cases", map[string]any{"project": "CHK", "q": q}, &cases)
		if cases.Total != 0 {
			t.Fatalf("list_cases %q over MCP found a secret value: %s", q, text)
		}
	}
	// The other words still match, in the title and in the lines.
	m.must("search_shared_steps", map[string]any{"project": "CHK", "q": "password field"}, &picks)
	if picks.Total != 1 || picks.Shared[0].MatchStep != 2 {
		t.Fatalf("search_shared_steps over MCP: %+v", picks)
	}
	m.must("search_shared_steps", map[string]any{"project": "CHK", "q": "sign in with"}, &picks)
	if picks.Total != 1 || picks.Shared[0].Title != "Sign in with [secret]" {
		t.Fatalf("search_shared_steps over MCP: %+v", picks)
	}
	m.must("list_cases", map[string]any{"project": "CHK", "q": "log in"}, &cases)
	if cases.Total != 1 {
		t.Fatalf("list_cases over MCP: %+v", cases)
	}
	m.must("list_cases", map[string]any{"project": "CHK", "q": "CHK-TC1"}, &cases)
	if cases.Total != 1 {
		t.Fatalf("list_cases by ID over MCP: %+v", cases)
	}
}

// The tools of the AI of testgem queue a task. The proposals come to the AI
// inbox, and a tool decides them.
func TestMCPUsesTheAIOfTestgem(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	m := connectMCP(t, a.base, a.newToken())

	m.must("ask_ai_to_draft_cases", map[string]any{"project": "CHK", "body": map[string]any{"text": "Klarna shows for orders of $35 or more."}}, nil)
	a.srv.WorkAll(ctx)
	var in api.Inbox
	m.must("list_ai_inbox", map[string]any{"project": "CHK"}, &in)
	if len(in.Items) != 2 {
		t.Fatalf("list_ai_inbox: got %d proposals, want the 2 drafts", len(in.Items))
	}
	// An accept with no body is a plain accept, as in the API.
	m.must("decide_ai_proposal", map[string]any{"project": "CHK", "id": in.Items[0].ID, "action": "accept"}, nil)
	m.must("decide_ai_proposal", map[string]any{"project": "CHK", "id": in.Items[1].ID, "action": "reject"}, nil)
	m.mustFail("decide_ai_proposal", map[string]any{"project": "CHK", "id": in.Items[1].ID, "action": "accept"}, "status 409")
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?review_state=accepted", nil, &list)
	if list.Total != 1 {
		t.Fatalf("after the accept over MCP: %d accepted cases, want 1", list.Total)
	}
}

// A save over MCP sends the mask back. The real value stays, also for a data
// set and for the default of a shared step. A mask with no stored value to
// keep is refused, so that no value is lost with no word.
func TestMCPSaveKeepsSecretValues(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var ds api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Logins",
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}, {Key: "user", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "hunter2-long", "user": "ana"}}}}, &ds)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps:  []api.SharedLine{{Action: "Sign in with {token}."}},
		Params: []api.SharedParam{{Key: "token", Type: api.ParamSecret, Default: "tok-998877"}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {pin}."}},
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"pin": "9731"}}}}}, nil)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())
	dsID := map[string]any{"project": "CHK", "id": ds.ID}
	with := func(args map[string]any, body any) map[string]any {
		out := map[string]any{"body": body}
		for k, v := range args {
			out[k] = v
		}
		return out
	}
	readSet := func() api.DataSet {
		var sets []api.DataSet
		a.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
		return sets[0]
	}

	// A data set, saved with the mask.
	var sets []api.DataSet
	m.must("list_data_sets", map[string]any{"project": "CHK"}, &sets)
	in := api.DataSetInput{Name: "Logins and users", Params: sets[0].Params, Rows: sets[0].Rows}
	m.must("save_data_set", with(dsID, in), nil)
	if got := readSet(); got.Name != "Logins and users" || got.Rows[0].Values["password"] != "hunter2-long" {
		t.Fatalf("after save_data_set with the mask: got %q with the password %q, want the real password", got.Name, got.Rows[0].Values["password"])
	}

	// A new name of a secret parameter, or a new row, has no value to keep.
	renamed := api.DataSetInput{Name: in.Name, Params: []api.Param{{Key: "pass", Type: api.ParamSecret}, {Key: "user", Type: api.ParamText}},
		Rows: []api.DataRow{{RowKey: in.Rows[0].RowKey, Values: map[string]string{"pass": "•••", "user": "ana"}}}}
	m.mustFail("save_data_set", with(dsID, renamed), "no stored value to keep")
	newRow := api.DataSetInput{Name: in.Name, Params: in.Params, Rows: append(in.Rows, api.DataRow{Values: map[string]string{"password": "•••", "user": "bo"}})}
	m.mustFail("save_data_set", with(dsID, newRow), "no stored value to keep")
	if got := readSet(); got.Rows[0].Values["password"] != "hunter2-long" || len(got.Rows) != 1 {
		t.Fatalf("after the refused saves: got %+v, want the data set as it was", got.Rows)
	}
	m.mustFail("create_data_set", map[string]any{"project": "CHK", "body": in}, "no stored value to keep")

	// A secret that becomes a text loses its value: the mask never turns into the real value.
	retyped := api.DataSetInput{Name: in.Name, Params: []api.Param{{Key: "password", Type: api.ParamText}, {Key: "user", Type: api.ParamText}}, Rows: in.Rows}
	text := m.must("save_data_set", with(dsID, retyped), nil)
	if strings.Contains(text, "hunter2-long") || readSet().Rows[0].Values["password"] != "" {
		t.Fatalf("a secret that became a text: got %s and %v, want no value", text, readSet().Rows[0].Values)
	}

	// The default of a secret parameter of a shared step.
	var sh api.SharedStep
	m.must("get_shared_step", map[string]any{"project": "CHK", "number": 1}, &sh)
	if sh.Params[0].Default != "•••" {
		t.Fatalf("get_shared_step over MCP: got the default %q, want the mask", sh.Params[0].Default)
	}
	sh.Title = "Sign in with a token"
	m.must("save_shared_step", map[string]any{"project": "CHK", "number": 1, "body": api.SharedSave{BaseVersion: sh.Version, SharedContent: sh.SharedContent}}, &sh)
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Title != "Sign in with a token" || sh.Params[0].Default != "tok-998877" {
		t.Fatalf("after save_shared_step with the mask: got %q with the default %q, want the real default", sh.Title, sh.Params[0].Default)
	}
	sh.Params[0].Key, sh.Params[0].Default = "key", "•••"
	m.mustFail("save_shared_step", map[string]any{"project": "CHK", "number": 1, "body": api.SharedSave{BaseVersion: sh.Version, SharedContent: sh.SharedContent}}, "no stored value to keep")

	// A case: a new name of a secret parameter, and a copy as a new case.
	var c api.Case
	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	content := c.CaseContent
	content.Params = []api.Param{{Key: "code", Type: api.ParamSecret}}
	content.Rows = []api.DataRow{{RowKey: c.Rows[0].RowKey, Values: map[string]string{"code": "•••"}}}
	m.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: content}}, "no stored value to keep")
	m.mustFail("create_case", map[string]any{"project": "CHK", "body": api.CaseCreate{CaseContent: c.CaseContent}}, "no stored value to keep")
}

// Each tool reaches its route with inputs of the right shape. The answer can
// be a refusal (no such thing, not allowed, no AI key), but never a crash, a
// body that the route cannot read, or an address that is not a route.
func TestMCPEachToolReachesItsRoute(t *testing.T) {
	a := closedProject(t)
	m := connectMCP(t, a.base, a.newToken())
	list, err := m.cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	fill := map[string]any{"project": "CHK", "number": 1, "id": 1, "result": 1, "item": 1, "version": 1, "issue": 1, "change": 1, "action": "reject"}
	for _, tool := range list.Tools {
		schema, _ := json.Marshal(tool.InputSchema)
		var sc struct {
			Properties map[string]struct {
				Description string `json:"description"`
				// The fields of the body.
				Properties map[string]struct {
					Type any `json:"type"`
				} `json:"properties"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(schema, &sc); err != nil {
			t.Fatalf("%s: %v", tool.Name, err)
		}
		args := map[string]any{}
		for name, p := range sc.Properties {
			if name != "body" && p.Description == "" {
				t.Errorf("%s: the input %q has no description", tool.Name, name)
			}
		}
		// The body has each field of the schema, with an empty value. A field
		// that the route does not know makes the route refuse the body.
		if body, ok := sc.Properties["body"]; ok {
			fields := map[string]any{}
			for name, f := range body.Properties {
				types, _ := f.Type.([]any)
				if typ, ok := f.Type.(string); ok {
					types = []any{typ}
				}
				var v any
				switch {
				case slices.Contains(types, "null"):
				case slices.Contains(types, "string"):
					v = ""
				case slices.Contains(types, "integer"):
					v = 0
				case slices.Contains(types, "boolean"):
					v = false
				case slices.Contains(types, "array"):
					v = []any{}
				default:
					v = map[string]any{}
				}
				fields[name] = v
			}
			args["body"] = fields
		}
		for _, name := range sc.Required {
			if name == "body" {
				continue
			}
			v, ok := fill[name]
			if !ok {
				t.Errorf("%s: the test has no value for the input %q", tool.Name, name)
			}
			args[name] = v
		}
		text, isErr := m.call(tool.Name, args)
		for _, bad := range []string{"status 500", "The request data is not valid", "No such API address", "is needed", "has no input"} {
			if isErr && strings.Contains(text, bad) {
				t.Errorf("%s %v: %s", tool.Name, args, text)
			}
		}
	}
}

// A common secret value ("admin", "2026") is hidden in free text only. Dates,
// roles and row keys stay, and a case with such a word in its title can still
// be saved.
func TestMCPCommonSecretValues(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in as admin",
		Tags:   []string{"admin"},
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Open the admin page.", Expected: "It shows."}},
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}, {Key: "pin", Type: api.ParamSecret}, {Key: "user", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "admin", "pin": "2026", "user": "admin"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Open the admin page",
		Steps: []api.SharedLine{{Action: "Go to /admin."}}}}, nil)
	var ds api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "admin logins",
		Params: []api.Param{{Key: "who", Type: api.ParamText}}, Rows: []api.DataRow{{Values: map[string]string{"who": "admin"}}}}, &ds)
	m := connectMCP(t, a.base, a.newToken())

	var p api.Project
	m.must("get_project", map[string]any{"project": "CHK"}, &p)
	if p.MyRole != api.RoleAdmin {
		t.Fatalf("get_project: got the role %q, want admin", p.MyRole)
	}
	var fromAPI, c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &fromAPI)
	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	if !c.UpdatedAt.Equal(fromAPI.UpdatedAt) || c.Rows[0].RowKey != fromAPI.Rows[0].RowKey {
		t.Fatalf("get_case: got the date %v and row key %q, want %v and %q", c.UpdatedAt, c.Rows[0].RowKey, fromAPI.UpdatedAt, fromAPI.Rows[0].RowKey)
	}
	if c.Title != "Sign in as [secret]" {
		t.Fatalf("get_case: got the title %q, want the secret word hidden", c.Title)
	}

	// A change to one step: the other texts come back with "[secret]" and keep the stored text.
	c.Steps[0].Expected = "The main page shows."
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &fromAPI)
	if fromAPI.Title != "Sign in as admin" || fromAPI.Tags[0] != "admin" || fromAPI.Steps[0].Action != "Open the admin page." ||
		fromAPI.Steps[0].Expected != "The main page shows." || fromAPI.Rows[0].Values["user"] != "admin" || fromAPI.Rows[0].Values["pin"] != "2026" {
		t.Fatalf("after save_case: got %+v, want the stored texts and the new step", fromAPI.CaseContent)
	}

	var sh api.SharedStep
	m.must("get_shared_step", map[string]any{"project": "CHK", "number": 1}, &sh)
	sh.Steps[0].Expected = "The page shows."
	m.must("save_shared_step", map[string]any{"project": "CHK", "number": 1, "body": api.SharedSave{BaseVersion: sh.Version, SharedContent: sh.SharedContent}}, nil)
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Title != "Open the admin page" || sh.Steps[0].Expected != "The page shows." {
		t.Fatalf("after save_shared_step: got %q %+v", sh.Title, sh.Steps)
	}

	var sets []api.DataSet
	m.must("list_data_sets", map[string]any{"project": "CHK"}, &sets)
	m.must("save_data_set", map[string]any{"project": "CHK", "id": ds.ID, "body": api.DataSetInput{Name: sets[0].Name, Params: sets[0].Params, Rows: sets[0].Rows}}, nil)
	a.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if sets[0].Name != "admin logins" || sets[0].Rows[0].Values["who"] != "admin" {
		t.Fatalf("after save_data_set: got %q %v", sets[0].Name, sets[0].Rows[0].Values)
	}
}

// Three edge cases of the secret word, found in the code review:
//   - a case that uses a shared step with a secret word in its text can be
//     saved and copied (the server ignores the content of a shared step);
//   - two tags that both show as "[secret]" keep their own values, and a
//     change that makes them unclear is refused;
//   - a test data column with a common name ("email", "status") is scrubbed.
func TestMCPSecretWordEdgeCases(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Open the admin page",
		Steps: []api.SharedLine{{Action: "Go to /admin."}}}}, nil)
	one := 1
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
		Tags: []string{"admin", "root"},
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one},
			{Kind: api.StepInline, Action: "Sign in.", Expected: "It works."}},
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}, {Key: "email", Type: api.ParamText}, {Key: "status", Type: api.ParamText}},
		Rows: []api.DataRow{{Values: map[string]string{"password": "admin", "email": "admin@shop.test", "status": "admin"}},
			{Values: map[string]string{"password": "root", "email": "root@shop.test", "status": "new"}}}}}, nil)
	m := connectMCP(t, a.base, a.newToken())

	// A test data column with a common name is scrubbed, in the case and in a run.
	var c api.Case
	text := m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	if strings.Contains(text, "admin@shop.test") || c.Rows[0].Values["email"] != "[secret]@shop.test" || c.Rows[0].Values["status"] != "[secret]" {
		t.Fatalf("get_case: got the values %v, want the secret values hidden", c.Rows[0].Values)
	}
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{1}}, &run)
	text = m.must("get_run", map[string]any{"project": "CHK", "number": run.Number}, nil)
	if strings.Contains(text, "admin@shop.test") || strings.Contains(text, "root@shop.test") {
		t.Fatalf("get_run gives a secret value in a test data column: %s", text)
	}

	// The case uses a shared step with "admin" in its title. A save with one
	// change, and a copy as a new case, are not refused.
	if c.Steps[0].Shared == nil || c.Steps[0].Shared.Title != "Open the [secret] page" {
		t.Fatalf("get_case: got the shared step %+v, want its title with the secret word hidden", c.Steps[0].Shared)
	}
	c.Steps[1].Expected = "The main page shows."
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, &c)
	var copied api.CaseContent
	copied.Title, copied.Steps = "Sign in again", c.Steps
	m.must("create_case", map[string]any{"project": "CHK", "body": api.CaseCreate{CaseContent: copied}}, nil)

	// Two tags that show as "[secret]" keep their own values.
	var fromAPI api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &fromAPI)
	if !slices.Equal(fromAPI.Tags, []string{"admin", "root"}) || fromAPI.Steps[1].Expected != "The main page shows." ||
		fromAPI.Rows[0].Values["email"] != "admin@shop.test" || fromAPI.Rows[0].Values["status"] != "admin" {
		t.Fatalf("after save_case: got the tags %v, the steps %+v and the rows %v; want the stored values", fromAPI.Tags, fromAPI.Steps, fromAPI.Rows)
	}
	if !slices.Equal(c.Tags, []string{"[secret]", "[secret]"}) {
		t.Fatalf("save_case answer: got the tags %v, want both hidden", c.Tags)
	}
	// One of the two removed: testgem cannot know which one, so it refuses.
	c.Tags = []string{"[secret]"}
	m.mustFail("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, "keep both")
	// Both removed is clear.
	c.Tags = []string{"login"}
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &fromAPI)
	if !slices.Equal(fromAPI.Tags, []string{"login"}) {
		t.Fatalf("after save_case: got the tags %v, want [login]", fromAPI.Tags)
	}
}

// The answer of a save hides a secret value as "•••", as the read does. So
// the AI can send the answer back.
func TestMCPSaveAnswersHideSecrets(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	m := connectMCP(t, a.base, a.newToken())

	var sh api.SharedStep
	m.must("create_shared_step", map[string]any{"project": "CHK", "body": api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps:  []api.SharedLine{{Action: "Sign in with {token}."}},
		Params: []api.SharedParam{{Key: "token", Type: api.ParamSecret, Default: "tok-998877"}}}}}, &sh)
	for i := range 2 {
		if sh.Params[0].Default != "•••" {
			t.Fatalf("answer %d of a shared step: got the default %q, want the mask", i+1, sh.Params[0].Default)
		}
		sh.Title += "!"
		m.must("save_shared_step", map[string]any{"project": "CHK", "number": sh.Number, "body": api.SharedSave{BaseVersion: sh.Version, SharedContent: sh.SharedContent}}, &sh)
	}
	m.must("duplicate_shared_step", map[string]any{"project": "CHK", "number": sh.Number}, &sh)
	if sh.Params[0].Default != "•••" {
		t.Fatalf("duplicate_shared_step: got the default %q, want the mask", sh.Params[0].Default)
	}

	var ds api.DataSet
	m.must("create_data_set", map[string]any{"project": "CHK", "body": api.DataSetInput{Name: "Logins",
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}}, Rows: []api.DataRow{{Values: map[string]string{"password": "hunter2-long"}}}}}, &ds)
	for i := range 2 {
		if ds.Rows[0].Values["password"] != "•••" {
			t.Fatalf("answer %d of a data set: got %q, want the mask", i+1, ds.Rows[0].Values["password"])
		}
		m.must("save_data_set", map[string]any{"project": "CHK", "id": ds.ID, "body": api.DataSetInput{Name: ds.Name + "!", Params: ds.Params, Rows: ds.Rows}}, &ds)
	}
	var sets []api.DataSet
	a.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if sets[0].Rows[0].Values["password"] != "hunter2-long" {
		t.Fatalf("after the saves: got the password %q, want the real one", sets[0].Rows[0].Values["password"])
	}
}

// One tool call writes the time of use of the token one time, and a number
// input takes 12.0 but not 1.5.
func TestMCPInputsAndTokenUse(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay."}}}}, nil)
	m := connectMCP(t, a.base, a.newToken())

	for _, sql := range []string{
		`create table token_writes (n int not null)`,
		`insert into token_writes values (0)`,
		dialect(`create function count_token_write() returns trigger language plpgsql as $$ begin update token_writes set n = n + 1; return new; end $$`, `select 1`),
		dialect(`create trigger count_token_write after update on api_tokens for each row execute function count_token_write()`,
			`create trigger count_token_write after update on api_tokens begin update token_writes set n = n + 1; end`),
	} {
		if _, err := a.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	m.must("get_case", map[string]any{"project": "CHK", "number": 1.0}, nil)
	if n := a.count(t, `select n from token_writes`); n != 1 {
		t.Fatalf("one tool call wrote the time of use of the token %d times, want 1", n)
	}
	m.mustFail("get_case", map[string]any{"project": "CHK", "number": 1.5}, "must be a whole number")
	m.mustFail("get_case", map[string]any{"project": "CHK", "number": "one"}, "must be a whole number")
}

// An outside AI tool learns that a folder description is Markdown, writes it
// as it is, and the search gives the text without the marks.
func TestMCPFolderDescriptionIsMarkdown(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase}, &f)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())

	listed, err := m.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, tl := range listed.Tools {
		switch tl.Name {
		case "create_folder", "update_folder", "list_folders":
			seen++
			if !strings.Contains(tl.Description, "Markdown") || strings.Contains(tl.Description, "plain text") {
				t.Errorf("the description of %s does not say that a folder description is Markdown: %q", tl.Name, tl.Description)
			}
		}
	}
	if seen != 3 {
		t.Fatalf("found %d of the 3 folder tools", seen)
	}

	desc := "## Scope\nPay with a **saved** card"
	m.must("update_folder", map[string]any{"project": "CHK", "id": f.ID, "body": map[string]any{"description": desc}}, nil)
	var folders []api.Folder
	m.must("list_folders", map[string]any{"project": "CHK"}, &folders)
	if len(folders) != 1 || folders[0].Description != desc {
		t.Fatalf("list_folders: %+v, want the description %q as it was sent", folders, desc)
	}
	var r api.SearchResult
	m.must("search_project", map[string]any{"project": "CHK", "q": "saved card"}, &r)
	if len(r.Items) != 1 || r.Items[0].Folder == nil || r.Items[0].Folder.DescriptionExcerpt != "Scope Pay with a saved card" {
		t.Fatalf("search_project: %+v", r.Items)
	}
}

// list_folders gives the start of a long description under its own name, and get_folder gives all of
// it. A secret value at the place of the cut leaves no part of it. A save over MCP or with an API token
// needs the code of the full text (description_rev), which only an answer with the full text has.
func TestMCPLongFolderDescription(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Params: []api.Param{{Key: "phrase", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"phrase": "correct horse battery"}}}}}, nil)
	// The place 200 is inside the secret value, after one of its words.
	start := strings.TrimSpace(strings.Repeat("word ", 37))
	desc := start + " correct horse battery opens it. " + strings.Repeat("More text. ", 50) + "The end."
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase, Description: &desc}, &f)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	token := tester.newToken()
	m := connectMCP(t, a.base, token)
	path := fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID)
	stored := func() string {
		t.Helper()
		var x api.Folder
		a.must(200, "GET", path, nil, &x)
		return x.Description
	}
	update := func(body map[string]any) map[string]any {
		return map[string]any{"project": "CHK", "id": f.ID, "body": body}
	}

	var folders []map[string]any
	text := m.must("list_folders", map[string]any{"project": "CHK"}, &folders)
	short, _ := folders[0]["description_start"].(string)
	if !strings.HasPrefix(short, start) || !strings.HasSuffix(short, "…") || len([]rune(short)) > 201 ||
		strings.Contains(text, "correct") || strings.Contains(text, "horse") {
		t.Fatalf("list_folders: %s", text)
	}
	for _, name := range []string{"description", "description_rev"} {
		if _, ok := folders[0][name]; ok {
			t.Errorf("list_folders gives %s for a long description: %s", name, text)
		}
	}
	text = m.must("search_project", map[string]any{"project": "CHK", "q": "the end."}, nil)
	if !strings.Contains(text, `"description_excerpt":"…`) || strings.Contains(text, `"description":`) || strings.Contains(text, "description_rev") {
		t.Fatalf("search_project: %s", text)
	}
	var full api.Folder
	m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &full)
	if full.Description != strings.Replace(desc, "correct horse battery", "[secret]", 1) || len(full.DescriptionRev) != 16 {
		t.Fatalf("get_folder: %+v", full)
	}
	// A secret value that is a part of the code does not change the code.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Type the PIN",
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"pin": full.DescriptionRev[3:8]}}}}}, nil)
	var again api.Folder
	m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &again)
	if again.DescriptionRev != full.DescriptionRev {
		t.Fatalf("the code %q became %q with a secret value in it", full.DescriptionRev, again.DescriptionRev)
	}
	// The browser of a member has another code: the one of a text with the secret value would let a program try values.
	var real api.Folder
	a.must(200, "GET", path, nil, &real)
	if real.DescriptionRev == full.DescriptionRev {
		t.Error("the code over MCP is the code of the text with the secret value")
	}

	// With no code, or a wrong one, no save: not of the part, and not of a new text.
	m.mustFail("update_folder", update(map[string]any{"description": short}), "send description_rev")
	m.mustFail("update_folder", update(map[string]any{"description": ""}), "send description_rev")
	m.mustFail("update_folder", update(map[string]any{"description": "New.", "description_rev": "1"}), "is not the code")
	tokenClient(t, a.base, token).must(422, "PATCH", path, map[string]any{"description": "New."}, nil)
	if stored() != desc {
		t.Fatalf("after the refused saves: %q", stored())
	}
	// A save of another field needs no code, and a save in the browser needs none.
	m.must("update_folder", update(map[string]any{"name": "Pay"}), nil)
	a.must(204, "PATCH", path, map[string]any{"description": desc + " Edited."}, nil)
	// Another member changed the text: the code of before is old.
	m.mustFail("update_folder", update(map[string]any{"description": "New.", "description_rev": full.DescriptionRev}), "is not the code")
	if stored() != desc+" Edited." {
		t.Fatalf("after the save with an old code: %q", stored())
	}

	// The full text with its code: an unchanged one keeps the stored text with the secret value.
	m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &full)
	m.must("update_folder", update(map[string]any{"description": full.Description, "description_rev": full.DescriptionRev}), nil)
	if stored() != desc+" Edited." {
		t.Fatalf("after a save with no change: %q", stored())
	}
	// A short text, and a text that ends with "…", are no special case.
	for _, sent := range []string{"More to come…", "One row."} {
		m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &full)
		m.must("update_folder", update(map[string]any{"description": sent, "description_rev": full.DescriptionRev}), nil)
		if stored() != sent {
			t.Fatalf("a new description: stored %q, want %q", stored(), sent)
		}
	}
	// An empty description has nothing to lose.
	m.must("get_folder", map[string]any{"project": "CHK", "id": f.ID}, &full)
	m.must("update_folder", update(map[string]any{"description": "", "description_rev": full.DescriptionRev}), nil)
	m.must("update_folder", update(map[string]any{"description": "Pour the first text."}), nil)
	if stored() != "Pour the first text." {
		t.Fatalf("the first description: %q", stored())
	}
	m.mustFail("get_folder", map[string]any{"project": "CHK", "id": 99999}, "No such folder")

	// The history over MCP: the summaries, the lines of one change with no secret value, and the restore.
	var history []api.FolderHistoryItem
	m.must("list_folder_changes", map[string]any{"project": "CHK", "id": f.ID}, &history)
	last := history[len(history)-1]
	if last.Kind != "name" || len(last.Changes) != 1 || last.Changes[0].Old != "Checkout" {
		t.Fatalf("the first change: %+v", last)
	}
	big := history[len(history)-3] // the description with the secret value became "More to come…"
	text = m.must("get_folder_change", map[string]any{"project": "CHK", "id": f.ID, "change": big.ID}, nil)
	if !strings.Contains(text, "[secret]") || strings.Contains(text, "horse") || !strings.Contains(text, "More to come…") {
		t.Fatalf("get_folder_change: %s", text)
	}
	m.must("restore_folder_change", map[string]any{"project": "CHK", "id": f.ID, "change": big.ID}, nil)
	if stored() != desc+" Edited." {
		t.Fatalf("after the restore: %q", stored())
	}
}

// The search strips the Markdown marks after it hides the secret values: a
// secret with Markdown characters in a folder description stays hidden, and
// its stripped form is not a guess that finds the folder.
func TestMCPSearchHidesSecretWithMarkdownCharacters(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"pin": "P*ss_w0rd!"}}}}}, nil)
	desc := "Sign in with P*ss_w0rd! first."
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, Description: &desc}, nil)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())

	var r api.SearchResult
	text := m.must("search_project", map[string]any{"project": "CHK", "q": "sign in with"}, &r)
	if len(r.Items) != 1 || r.Items[0].Folder == nil || r.Items[0].Folder.DescriptionExcerpt != "Sign in with [secret] first." || strings.Contains(text, "ss_w0rd") {
		t.Fatalf("search_project: %s", text)
	}
	for _, guess := range []string{"Pss_w0rd", "P*ss_w0rd"} {
		m.must("search_project", map[string]any{"project": "CHK", "q": guess}, &r)
		if r.Folders != 0 {
			t.Errorf("q=%s finds the folder: a guess of the secret value", guess)
		}
	}
}
