package server

// The guard for a request that signs in with an API token on a route of the
// API (not through a tool of the MCP server).
//
// An API token never gets a secret test data value. A token is a text in a CI
// setting, a script or an AI tool, and it can leak; a member in the browser
// reads the secret values, a program does not need them. So a request with a
// token gets the rules of a tool of the MCP server (mcp.go), on each route:
//
//   - the mask "•••" in place of each secret value (hideSecrets), and
//     "[secret]" in the free text of each JSON answer (scrubJSON);
//   - the stored text back where a save sends "[secret]" back unchanged, and
//     a refusal for each other write that holds "[secret]";
//   - no file of a result and no step screenshot: testgem cannot hide a secret
//     value inside a file.
//
// Before this guard, a token of a tester read the real values on the API,
// while /mcp hid them from the same token.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// tokenRule says what the guard does for a route that is not a tool of the
// MCP server. The zero value is the rule of each tool route.
type tokenRule struct {
	// refuse: a token gets no answer from this route (a file download).
	refuse bool
	// browser: only a member who is signed in to testgem in the browser uses
	// this route. It changes members or the settings of the install, and a
	// token that leaked must not get a sign-in from it: a password for a
	// member, a new admin, an account that an admin turned off.
	browser bool
	// allProjects: the route is outside a project and shows text of
	// projects, so its answer loses the secret values of all projects.
	allProjects bool
	// rawBody: the guard does not read the request. It is an upload, or the
	// Playwright report (new data, which can hold the text "[secret]").
	rawBody bool
	// csv, picture: the answer is not JSON, and a token may get it.
	csv, picture bool
}

// tokenRules has each route of mcpNotOffered: a route with no tool has no
// rules of a tool, so its rule for a token is written here. A test fails for
// a route of mcpNotOffered with no entry.
var tokenRules = map[string]tokenRule{
	"GET /api/session":                    {},
	"POST /api/setup":                     {},
	"POST /api/login":                     {},
	"POST /api/logout":                    {},
	"GET /api/auth/github/start":          {},
	"GET /api/auth/github/callback":       {},
	"PATCH /api/me":                       {},
	"PUT /api/me/photo":                   {rawBody: true},
	"DELETE /api/me/photo":                {},
	"GET /api/users/{id}/photo":           {picture: true},
	"POST /api/users":                     {browser: true},
	"PATCH /api/users/{id}":               {browser: true},
	"GET /api/attachments/{id}":           {refuse: true},
	"DELETE /api/attachments/{id}":        {},
	"GET /api/tokens":                     {},
	"POST /api/tokens":                    {},
	"DELETE /api/tokens/{id}":             {},
	"GET /api/admin/ai":                   {allProjects: true}, // the failed AI tasks, with their reasons
	"PATCH /api/admin/ai":                 {allProjects: true},
	"POST /api/admin/ai/test":             {},
	"POST /api/admin/ai/jobs/{id}/retry":  {},
	"GET /api/admin/embeddings":           {},
	"PATCH /api/admin/embeddings":         {},
	"POST /api/admin/embeddings/test":     {},
	"GET /api/admin/github":               {},
	"PATCH /api/admin/github":             {},
	"POST /api/admin/github/test":         {},
	"GET /api/github/repo-check":          {},
	"GET /api/admin/activity":             {allProjects: true},
	"GET /api/admin/install":              {},
	"PATCH /api/admin/install":            {browser: true},
	"GET /api/admin/tokens":               {},
	"DELETE /api/admin/tokens/{id}":       {},
	"POST /api/admin/users/{id}/sign-out": {browser: true},
	"GET /api/admin/audit":                {allProjects: true},
	"GET /api/admin/audit.csv":            {allProjects: true, csv: true},
	"POST /api/sample-project":            {},
	"DELETE /api/projects/{key}":          {},
	"GET /api/projects/{key}/backup":      {},
	"GET /api/projects/{key}/access":      {},
	"PUT /api/projects/{key}/access":      {},
	"PUT /api/projects/{key}/star":        {},
	"DELETE /api/projects/{key}/star":     {},
	"POST /api/projects/{key}/playwright": {rawBody: true},
	"POST /api/projects/{key}/runs/{number}/results/{result}/attachments": {rawBody: true},
	"POST /api/projects/{key}/step-images":                                {rawBody: true},
	"POST /api/step-image-uploads/{token}":                                {rawBody: true},
	"GET /api/projects/{key}/step-images/{id}":                            {refuse: true},
	"POST /api/projects/{key}/cases/preview":                              {},
}

// tokenUnscrubs are the save routes that put the stored text back where
// "[secret]" comes back unchanged (mcpUnscrub). The guard lets "[secret]"
// through to them; the route refuses what is left.
var tokenUnscrubs = func() map[string]bool {
	out := map[string]bool{}
	for _, t := range mcpTools {
		if t.unscrubs {
			out[t.method+" /api"+t.path] = true
		}
	}
	return out
}()

const (
	tokenNoFile     = "An API token cannot get this file: testgem cannot hide a secret test data value inside a file. Sign in to testgem in the browser to open it."
	tokenSecretWord = `The request has "[secret]". It marks a secret value that testgem hides from an API token. ` +
		`Do not send it: leave that text as it was, or write it again without "[secret]". A secret test data value shows as "•••": send "•••" to keep it.`
	tokenNoMembers = "An API token cannot change members or the settings of the install. Sign in to testgem in the browser to do this."
	tokenJSONOnly  = "An API token gets the JSON answers of the API only. Sign in to testgem in the browser for this page."
	// tokenBodyLimit is the largest JSON body of a route (readJSON).
	tokenBodyLimit = 4 << 20
)

// refusal is why a token gets no answer from the route, or "".
func (r tokenRule) refusal() string {
	switch {
	case r.refuse:
		return tokenNoFile
	case r.browser:
		return tokenNoMembers
	}
	return ""
}

// browserOnly refuses a request that signed in with an API token. It is on
// each route with the rule "browser", after the router chose the route: the
// guard refuses these routes first, but it finds the route by itself, and a
// path that it reads in another way must not reach a route that changes a
// member.
func browserOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if viaToken(r) {
			writeError(w, http.StatusForbidden, tokenNoMembers)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// routeKey gives the name of a route as mcpNotOffered writes it.
func routeKey(method, pattern string) string {
	if pattern == "" {
		return ""
	}
	return method + " " + strings.TrimSuffix(pattern, "/")
}

// routeOf finds the route that the router will choose for a request. A
// middleware of the API runs before the router knows the full route.
func (s *Server) routeOf(r *http.Request) string {
	routes, ok := s.apiHandler().(chi.Routes)
	if !ok {
		return ""
	}
	path := r.URL.RawPath
	if path == "" {
		path = r.URL.Path
	}
	rctx := chi.NewRouteContext()
	if !routes.Match(rctx, r.Method, path) {
		return ""
	}
	return routeKey(r.Method, rctx.RoutePattern())
}

// answerBuffer keeps the answer of a route, so that the guard can take the
// secret values out before a byte goes to the program.
type answerBuffer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (a *answerBuffer) Header() http.Header { return a.header }

func (a *answerBuffer) WriteHeader(status int) {
	if a.status == 0 {
		a.status = status
	}
}

func (a *answerBuffer) Write(b []byte) (int, error) {
	if a.status == 0 {
		a.status = http.StatusOK
	}
	return a.body.Write(b)
}

// guardToken runs the route of a request that signed in with an API token.
func (s *Server) guardToken(w http.ResponseWriter, r *http.Request, next http.Handler) {
	route := s.routeOf(r)
	rule := tokenRules[route]
	if why := rule.refusal(); why != "" {
		writeError(w, http.StatusForbidden, why)
		return
	}
	if !rule.rawBody && r.Body != nil && r.Body != http.NoBody {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, tokenBodyLimit))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, "The request is too large. The limit is 4 MB.")
				return
			}
			if errors.Is(err, errSlowBody) {
				writeError(w, http.StatusRequestTimeout, slowBodyText)
				return
			}
			writeError(w, http.StatusBadRequest, "testgem cannot read the request.")
			return
		}
		raw = dropIgnored(raw)
		if !tokenUnscrubs[route] && hasSecretWord(raw) {
			writeError(w, http.StatusUnprocessableEntity, tokenSecretWord)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		r.ContentLength = int64(len(raw))
	}

	// From here the request is as a request of a tool of the MCP server:
	// each route hides the secret values (hideSecrets, mcpUnscrub), and
	// loadProject names the project of the route.
	call := &mcpCall{}
	r = r.WithContext(context.WithValue(r.Context(), mcpKey{}, call))
	rec := &answerBuffer{header: http.Header{}}
	next.ServeHTTP(rec, r)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}

	// The router knows the route now. It decides the rule of the answer, so
	// that a difference with routeOf cannot open a route.
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		if after := routeKey(r.Method, rctx.RoutePattern()); after != "" && after != route {
			if route != "" {
				slog.Warn("token guard: the router chose another route", "before", route, "after", after)
			}
			route, rule = after, tokenRules[after]
		}
	}
	if why := rule.refusal(); why != "" {
		writeError(w, http.StatusForbidden, why)
		return
	}

	var secrets []string
	var err error
	switch {
	case rule.allProjects || adminRoute(route):
		secrets, err = s.guardSecrets(r.Context(), 0)
	case call.projectID != 0:
		secrets, err = s.guardSecrets(r.Context(), call.projectID)
	}
	if err != nil {
		s.answerUnread(w, r, rec.status, route, err)
		return
	}
	body := rec.body.Bytes()
	ctype, _, _ := mime.ParseMediaType(rec.header.Get("Content-Type"))
	switch {
	case len(bytes.TrimSpace(body)) == 0 || rule.picture:
	case ctype == "application/json":
		if len(secrets) > 0 {
			if body, err = scrubAnswer(body, secrets); err != nil {
				s.answerUnread(w, r, rec.status, route, err)
				return
			}
		}
	case rec.status >= 400:
		// A plain message of the server, for example "404 page not found".
		body = []byte(scrub(string(body), secrets))
	case rule.csv:
		if body, err = scrubCSV(body, secrets); err != nil {
			slog.Error("token guard: scrub the CSV file", "route", route, "err", err)
			writeError(w, http.StatusInternalServerError, "Something went wrong on the server.")
			return
		}
	default:
		// An answer that the guard cannot read does not go out.
		slog.Warn("token guard: an answer that is not JSON", "route", route, "type", ctype)
		writeError(w, http.StatusForbidden, tokenJSONOnly)
		return
	}
	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.Header().Del("Content-Length")
	w.WriteHeader(rec.status)
	_, _ = w.Write(body)
}

// adminRoute says if the route is one of Admin. Such a route is outside a
// project, and its answer can hold text of each project: the reason of a
// failed AI task, an entry of the audit log. So each answer of Admin loses
// the secret values of all projects, also the answer of a route that is
// added later. (Code review, 2026-12-09: "Try again" for a failed AI task
// answers with the list of the failed tasks, and had no rule.)
func adminRoute(route string) bool { return strings.Contains(route, " /api/admin/") }

// guardReadWaits are the waits before the guard reads the secret values
// again after a read that failed.
var guardReadWaits = []time.Duration{50 * time.Millisecond, 200 * time.Millisecond}

// guardSecrets reads the secret values that an answer must lose: the ones of
// one project, or of all projects (project 0). The route is done when the
// guard reads them, so it tries again after an error of the database.
func (s *Server) guardSecrets(ctx context.Context, project int64) (secrets []string, err error) {
	for try := 0; ; try++ {
		switch {
		case s.failGuardReads.Add(-1) >= 0:
			err = errors.New("a test made this read fail")
		case project == 0:
			secrets, err = s.allSecretValues(ctx)
		default:
			secrets, err = s.secretValues(ctx, project)
		}
		if err == nil || try == len(guardReadWaits) || ctx.Err() != nil {
			return secrets, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(guardReadWaits[try]):
		}
	}
}

// savedUnread is the answer of a change that is saved, when the guard cannot
// take the secret values out of the real answer.
const savedUnread = "The change is saved, but testgem cannot give its answer now. Do not send the change again: read the item again."

// answerUnread answers a request whose real answer cannot go out, because
// the guard could not read the secret values or could not read the answer.
// A change that the route saved keeps the status of the route, with a
// message in place of the answer: after a 500, a program sends the change
// again, and makes a copy or gets a version conflict. Each other request
// gets the general error.
func (s *Server) answerUnread(w http.ResponseWriter, r *http.Request, status int, route string, err error) {
	if r.Context().Err() != nil {
		// The request stopped: the other side went away, or its body was
		// late (then limitTime gives the reason). As fail, write nothing.
		return
	}
	slog.Error("token guard: the answer cannot go out", "route", route, "status", status, "err", err)
	if r.Method == http.MethodGet || r.Method == http.MethodHead || status < 200 || status > 299 {
		writeError(w, http.StatusInternalServerError, "Something went wrong on the server.")
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	writeJSON(w, status, map[string]any{"saved": true, "message": savedUnread})
}

// scrubAnswer is scrubJSON for the answer of a route. The "field" of an
// error names a field of the request, so it stays as it is.
func scrubAnswer(body []byte, secrets []string) ([]byte, error) {
	out, err := scrubJSON(body, secrets)
	if err != nil {
		return nil, err
	}
	var before, after map[string]json.RawMessage
	if json.Unmarshal(body, &before) == nil && before["error"] != nil && before["field"] != nil && json.Unmarshal(out, &after) == nil {
		after["field"] = before["field"]
		if out, err = json.Marshal(after); err != nil {
			return nil, err
		}
	}
	return append(out, '\n'), nil
}

// scrubCSV takes the secret values out of each cell of a CSV file, but not
// out of its first line (the names of the columns) and its first column (the
// time).
func scrubCSV(body []byte, secrets []string) ([]byte, error) {
	if len(secrets) == 0 {
		return body, nil
	}
	in := csv.NewReader(bytes.NewReader(body))
	in.FieldsPerRecord = -1
	rows, err := in.ReadAll()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	out := csv.NewWriter(&buf)
	for i, row := range rows {
		for j := range row {
			if i > 0 && j > 0 {
				row[j] = scrub(row[j], secrets)
			}
		}
		if err := out.Write(row); err != nil {
			return nil, err
		}
	}
	out.Flush()
	return buf.Bytes(), out.Error()
}

// allSecretValues gives the secret values of all projects, the longest
// first (scrub needs this order).
func (s *Server) allSecretValues(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `select id from projects order by id`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	by, err := s.secretValuesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, id := range ids {
		all = append(all, by[id]...)
	}
	slices.SortStableFunc(all, func(a, b string) int { return len(b) - len(a) })
	return noCopies(all), nil
}

// noCopies drops the copies of a value and keeps the order.
func noCopies(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
