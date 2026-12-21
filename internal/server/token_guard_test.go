package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
)

// The secret value of the tests below. No answer to a token may hold it.
const canary = "hunter2-canary"

// secretProject makes the project CHK with the secret value in each kind of
// place: a data row, a data set, the default of a shared step, and the free
// text of a case, a folder, a shared step, a run, a Playwright result, the
// test code and the audit log. It gives the run and the ID of its first result.
func secretProject(t *testing.T) (a *app, run api.Run, result int64) {
	t.Helper()
	a = newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var folder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Sign-in", Kind: api.FolderCase}, &folder)
	a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", folder.ID), api.FolderUpdate{
		Description:      ptr("Use the password " + canary + "."),
		Preconditions:    &[]api.Precondition{{Text: "The account has the password " + canary + ".", Steps: []api.Step{}}},
		PreconditionsRev: ptr(0)}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title:  "Type " + canary,
		Steps:  []api.SharedLine{{Action: "Type " + canary + " in the field.", Expected: "The field shows " + canary + "."}},
		Params: []api.SharedParam{{Key: "pin", Type: api.ParamSecret, Default: canary}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Logins " + canary,
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": canary}}}}, nil)
	// A definition of the project (ID 1) and one of the case, with the secret value in their text.
	a.must(201, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "Vault account", Text: "Password: " + canary}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{
		Title: "Sign in with " + canary, Priority: "high", Tags: []string{"smoke"},
		Definitions: []api.Definition{{Name: "Guest account", Text: "Uses " + canary + "."}},
		Preconditions: []api.Precondition{{Text: "The tester knows " + canary + ".",
			Steps: []api.Step{{Kind: api.StepInline, Action: "Read " + canary + " from the vault.", Expected: "It is " + canary + "."}}}},
		Steps: []api.Step{
			{Kind: api.StepInline, Action: "Enter " + canary + ".", Expected: "The page takes " + canary + "."},
			{Kind: api.StepInline, Action: "Sign in with [[Vault account]] and [[Guest account]]."},
			{Kind: api.StepShared, SharedNumber: ptr(1)}},
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}, {Key: "browser", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": canary, "browser": "Firefox"}}}}}, nil)
	if _, err := a.pool.Exec(context.Background(), `
		update test_cases set automation = 'automated', code_file = 'tests/sign-in.spec.ts', code_title = $1 where number = 1`,
		"signs in with "+canary); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(context.Background(), `
		insert into case_tests (project_id, case_id, file, title, code_text, tag_all)
		select project_id, id, 'tests/sign-in.spec.ts', $1, $2, true from test_cases where number = 1`,
		"signs in with "+canary, "test('signs in', async () => { await page.fill('#p', '"+canary+"') })"); err != nil {
		t.Fatal(err)
	}

	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round " + canary}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	result = run.Items[0].Results[0].ID
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, result),
		api.ResultUpdate{Status: "failed", Actual: new("The password " + canary + " was refused.")}, nil)
	// An AI task that failed with the secret value in its reason.
	if _, err := a.pool.Exec(context.Background(), `
		insert into ai_jobs (kind, project_id, status, error, finished_at)
		select 'draft_text', id, 'failed', $1, now() from projects where key = 'CHK'`, "The model said "+canary+"."); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		{Title: "signs in with " + canary + " @CHK-TC1", File: "tests/sign-in.spec.ts", Status: "failed", Error: "Expected " + canary + " to work"},
		{Title: "a test with no case and " + canary, File: "tests/other.spec.ts", Status: "passed"}}}); st != 200 {
		t.Fatalf("the Playwright report: status %d", st)
	}
	return a, run, result
}

// Each route with no tool of the MCP server has a rule for a token.
func TestTokenRuleForEachRouteWithNoTool(t *testing.T) {
	_, notOffered := server.MCPRoutes()
	rules := server.TokenRuleRoutes()
	for route := range notOffered {
		if !rules[route] {
			t.Errorf("the route %s is not a tool and has no rule for an API token: add it to tokenRules", route)
		}
	}
	for route := range rules {
		if _, ok := notOffered[route]; !ok {
			t.Errorf("tokenRules has %s, which is not in mcpNotOffered: a tool route has the rules of its tool", route)
		}
	}
}

// A token never gets a secret value on the routes of the API, also not the
// token of a tester or an admin. The same member in the browser gets it.
func TestTokenNeverGetsSecretValue(t *testing.T) {
	a, run, result := secretProject(t)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	direct := tokenClient(t, a.base, tester.newToken())

	var inApp, c api.Case
	tester.must(200, "GET", "/api/projects/CHK/cases/1", nil, &inApp)
	if inApp.Rows[0].Values["password"] != canary || !strings.Contains(inApp.Title, canary) {
		t.Fatalf("in the app, the tester gets %q and %q, want the real values", inApp.Rows[0].Values["password"], inApp.Title)
	}
	_, _, body := direct.get("/api/projects/CHK/cases/1")
	if bytes.Contains(body, []byte(canary)) {
		t.Fatalf("the case with a token holds the secret value: %s", body)
	}
	direct.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Rows[0].Values["password"] != "•••" || c.Rows[0].Values["browser"] != "Firefox" || c.Title != "Sign in with [secret]" ||
		c.Steps[0].Action != "Enter [secret]." || c.Preconditions[0].Text != "The tester knows [secret]." {
		t.Fatalf("the case with a token: %+v", c.CaseContent)
	}
	// The search does not tell if a guess of a secret value is right.
	var list api.CaseList
	direct.must(200, "GET", "/api/projects/CHK/cases?q="+canary, nil, &list)
	if list.Total != 0 {
		t.Fatalf("a search for the secret value with a token finds %d cases, want 0", list.Total)
	}

	// A save with the case as the token got it keeps each stored text.
	c.Tags = []string{"smoke", "sign-in"}
	direct.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if c.Title != "Sign in with [secret]" || c.Rows[0].Values["password"] != "•••" {
		t.Fatalf("the answer of a save with a token: %q, %q", c.Title, c.Rows[0].Values["password"])
	}
	var stored api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &stored)
	if stored.Title != "Sign in with "+canary || stored.Steps[0].Action != "Enter "+canary+"." || stored.Rows[0].Values["password"] != canary ||
		stored.Preconditions[0].Steps[0].Action != "Read "+canary+" from the vault." || len(stored.Tags) != 2 {
		t.Fatalf("after a save with a token: %+v", stored.CaseContent)
	}
	// A changed text with "[secret]" is refused, and so is each other write with it.
	c.Title = "Sign in again with [secret]"
	direct.must(422, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	var refusal api.Error
	direct.must(422, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "New [secret]", Priority: "low",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Go."}}}}, &refusal)
	if !strings.Contains(refusal.Error, `hides from an API token`) {
		t.Fatalf("a new case with the placeholder: %q", refusal.Error)
	}
	// In the browser, "[secret]" is a text as each other.
	tester.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "New [secret]", Priority: "low",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Go."}}}}, nil)

	// The other three save routes put the stored text back too.
	var sh api.SharedStep
	direct.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Title != "Type [secret]" || sh.Params[0].Default != "•••" {
		t.Fatalf("the shared step with a token: %+v", sh)
	}
	direct.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: sh.Version, SharedContent: sh.SharedContent}, nil)
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Title != "Type "+canary || sh.Params[0].Default != canary || sh.Steps[0].Action != "Type "+canary+" in the field." {
		t.Fatalf("the shared step after a save with a token: %+v", sh.SharedContent)
	}
	var sets []api.DataSet
	direct.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if sets[0].Name != "Logins [secret]" || sets[0].Rows[0].Values["password"] != "•••" {
		t.Fatalf("the data set with a token: %+v", sets[0])
	}
	direct.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/data-sets/%d", sets[0].ID),
		api.DataSetInput{Name: sets[0].Name, Params: sets[0].Params, Rows: sets[0].Rows}, nil)
	a.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if sets[0].Name != "Logins "+canary || sets[0].Rows[0].Values["password"] != canary {
		t.Fatalf("the data set after a save with a token: %+v", sets[0])
	}
	var folders []api.Folder
	direct.must(200, "GET", "/api/projects/CHK/folders", nil, &folders)
	if folders[0].Description != "Use the password [secret]." {
		t.Fatalf("the folder with a token: %+v", folders[0])
	}
	direct.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", folders[0].ID),
		api.FolderUpdate{Name: ptr("Sign in"), Description: &folders[0].Description, DescriptionRev: &folders[0].DescriptionRev}, nil)
	a.must(200, "GET", "/api/projects/CHK/folders", nil, &folders)
	if folders[0].Name != "Sign in" || folders[0].Description != "Use the password "+canary+"." {
		t.Fatalf("the folder after a save with a token: %+v", folders[0])
	}

	// A file can hold a secret value, and testgem cannot take it out: a token
	// gets no file of a result and no step screenshot. The browser gets them.
	file := a.upload(t, "CHK", run.Number, result, "screen.png", pngBytes)
	img := a.stepImage("CHK", "expected.png")
	for _, path := range []string{"/api/attachments/" + file, "/api/projects/CHK/step-images/" + img.ID} {
		if st, _, body := direct.get(path); st != 403 || !strings.Contains(string(body), "An API token cannot get this file") {
			t.Errorf("GET %s with a token: status %d: %.80s", path, st, body)
		}
		if st, kind, _ := tester.get(path); st != 200 || kind != "image/png" {
			t.Errorf("GET %s in the browser: status %d, type %s", path, st, kind)
		}
	}
	// The reporter still sends a file with its token, and the photo of a member is no file of a project.
	if st := direct.sendFile(fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/attachments", run.Number, result), "trace.png", pngBytes, nil); st != 201 {
		t.Errorf("an upload with a token: status %d, want 201", st)
	}
	if st, _ := a.sendPhoto(pngBytes); st != 200 {
		t.Fatalf("the photo of the admin: status %d", st)
	}
	if st, kind, body := direct.get("/api/users/1/photo"); st != 200 || kind != "image/png" || !bytes.Equal(body, pngBytes) {
		t.Errorf("the photo of a member with a token: status %d, type %s", st, kind)
	}
}

// An admin token gets the audit log and the backup without the secret values.
func TestAdminTokenGetsNoSecretValue(t *testing.T) {
	a, _, _ := secretProject(t)
	direct := tokenClient(t, a.base, a.newToken())
	for _, path := range []string{"/api/admin/audit", "/api/admin/audit.csv", "/api/admin/activity", "/api/projects/CHK/backup"} {
		st, _, inApp := a.get(path)
		if st != 200 || !bytes.Contains(inApp, []byte(canary)) {
			t.Fatalf("GET %s in the browser: status %d, and the test needs the secret value in it: %.300s", path, st, inApp)
		}
		st, kind, body := direct.get(path)
		if st != 200 || bytes.Contains(body, []byte(canary)) || !bytes.Contains(body, []byte("[secret]")) {
			t.Errorf("GET %s with a token: status %d, type %s: %.300s", path, st, kind, body)
		}
	}
	// The text filter of the audit log reads the text that the token gets:
	// a part of the secret value finds nothing, so a token cannot test a guess.
	entries := func(c *client, find string) int {
		var page api.AuditPage
		c.must(200, "GET", "/api/admin/audit?q="+url.QueryEscape(find), nil, &page)
		return len(page.Entries)
	}
	if n := entries(a.client, "hunter2-can"); n == 0 {
		t.Fatal("the test needs an entry with the secret value in the audit log")
	}
	if n := entries(direct, "hunter2-can"); n != 0 {
		t.Errorf("a token finds %d entries of the audit log with a part of the secret value", n)
	}
	if n := entries(direct, "logins [SECRET]"); n != 1 {
		t.Errorf("a token finds %d entries with \"logins [SECRET]\", want 1", n)
	}
	if n := entries(direct, "the data set"); n != entries(a.client, "the data set") || n == 0 {
		t.Errorf("a token finds %d entries with \"the data set\"", n)
	}
	// The failed AI tasks of Admin › AI.
	var ai api.AISettings
	direct.must(200, "GET", "/api/admin/ai", nil, &ai)
	if len(ai.Failed) != 1 || ai.Failed[0].Error != "The model said [secret]." {
		t.Errorf("the failed AI tasks with a token: %+v", ai.Failed)
	}
	// "Try again" for a failed AI task answers with the failed tasks that
	// are left. (Code review, 2026-12-09: this route had no rule, and gave
	// the reason with the secret value.)
	var other int64
	if err := a.pool.QueryRow(context.Background(), `
		insert into ai_jobs (kind, project_id, status, error, finished_at)
		select 'draft_text', id, 'failed', 'The model was busy.', now() from projects where key = 'CHK' returning id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if st, _, inApp := a.get("/api/admin/ai"); st != 200 || !bytes.Contains(inApp, []byte(canary)) {
		t.Fatalf("the test needs the secret value in the failed AI tasks: status %d", st)
	}
	st, raw := direct.raw("POST", fmt.Sprintf("/api/admin/ai/jobs/%d/retry", other), nil)
	if st != 200 || bytes.Contains(raw, []byte(canary)) || !bytes.Contains(raw, []byte("The model said [secret].")) {
		t.Errorf("\"Try again\" with a token: status %d: %.300s", st, raw)
	}
	// The CSV file keeps its shape.
	_, kind, body := direct.get("/api/admin/audit.csv")
	if !strings.HasPrefix(kind, "text/csv") || !bytes.HasPrefix(body, []byte("time,who,project,what\n")) {
		t.Errorf("the CSV file with a token: type %s: %.120s", kind, body)
	}
}

// The reporter matches the tags of its tests with the keys of the receipt.
// A secret value that is the key of the project must not change them, and a
// report can hold the text "[secret]".
func TestTokenReportKeepsKeys(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in", Priority: "high",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {code}."}},
		Params: []api.Param{{Key: "code", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"code": "CHK"}}}}}, nil)
	st, receipt := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		{Title: "prints [secret] @CHK-TC1", File: "tests/a.spec.ts", Status: "failed", Error: "got [secret]"}}})
	if st != 200 || len(receipt.Keys) != 1 || receipt.Keys[0] != "CHK" {
		t.Fatalf("the report: status %d, keys %v, want 200 and [CHK]", st, receipt.Keys)
	}
}

// The test tries each read route of the API with an admin token. No answer
// holds the secret value. A route must answer 200, so that it does not pass
// only because it gives nothing; each other status is listed here.
func TestTokenHidesSecretOnEachReadRoute(t *testing.T) {
	a, run, result := secretProject(t)
	file := a.upload(t, "CHK", run.Number, result, "screen.png", pngBytes)
	img := a.stepImage("CHK", "expected.png")
	if st, _ := a.sendPhoto(pngBytes); st != 200 {
		t.Fatalf("the photo of the admin: status %d", st)
	}
	// The list of projects names the last closed run of each project: the one with the highest number.
	var last api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Last " + canary}, &last)
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", last.Number), nil, nil)
	if _, _, list := a.get("/api/projects"); !bytes.Contains(list, []byte(canary)) {
		t.Fatalf("the test needs the secret value in the list of projects: %.300s", list)
	}
	var typ api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Smoke " + canary, ScopeKind: "all", PassRule: "all_pass"}, &typ)
	direct := tokenClient(t, a.base, a.newToken())
	// The test reads the answer of the route itself, not the page that it sends a browser to.
	direct.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	paths := map[string]string{
		"/api/attachments/{id}":                   "/api/attachments/" + file,
		"/api/projects/{key}/step-images/{id}":    "/api/projects/CHK/step-images/" + img.ID,
		"/api/projects/{key}/run-types/{id}/pick": fmt.Sprintf("/api/projects/CHK/run-types/%d/pick", typ.ID),
		"/api/projects/{key}/cases":               "/api/projects/CHK/cases?q=sign",
		"/api/projects/{key}/shared-steps/search": "/api/projects/CHK/shared-steps/search?q=type",
		"/api/key-check":                          "/api/key-check?key=CHK&name=Checkout",
		"/api/projects/{key}/cases/similar":       "/api/projects/CHK/cases/similar?q=sign",
		"/api/github/repo-check":                  "/api/github/repo-check?repo=acme/shop",
	}
	// The routes that do not answer 200 here, with the reason.
	other := map[string]int{
		"/api/attachments/{id}":                   403, // a file: refused for a token
		"/api/projects/{key}/step-images/{id}":    403, // a file: refused for a token
		"/api/projects/{key}/cases/similar":       409, // the embeddings are off
		"/api/projects/{key}/run-types/{id}/pick": 409, // the run type does not let the AI pick its cases
		"/api/auth/github/start":                  404, // the sign-in with GitHub is off
		"/api/auth/github/callback":               403, // a page for the browser, not JSON: refused for a token
	}
	fill := strings.NewReplacer("{key}", "CHK", "{number}", "1", "{id}", "1", "{result}", fmt.Sprint(result), "{item}", fmt.Sprint(run.Items[0].ID), "{version}", "1", "{change}", "1")
	routes := a.srv.Handler().(chi.Routes)
	count, withSecretWord := 0, 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(route, "/")
		if method != http.MethodGet || !strings.HasPrefix(route, "/api/") {
			return nil
		}
		path, ok := paths[route]
		if !ok {
			path = fill.Replace(route)
		}
		if strings.ContainsAny(path, "{}*") {
			t.Errorf("the test cannot fill the route %s: add its parameter to the test", route)
			return nil
		}
		count++
		st, _, body := direct.get(path)
		want := 200
		if n, ok := other[route]; ok {
			want = n
		}
		if st != want {
			t.Errorf("GET %s with a token: status %d, want %d: %.200s", route, st, want, body)
		}
		if bytes.Contains(body, []byte(canary)) {
			t.Errorf("GET %s with a token holds the secret value: %.400s", route, body)
		}
		if bytes.Contains(body, []byte("[secret]")) {
			withSecretWord++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 50 {
		t.Fatalf("the test found only %d read routes: the walk of the router is broken", count)
	}
	// The test data reaches the answers: many of them had the value to hide.
	if withSecretWord < 15 {
		t.Fatalf("only %d answers have \"[secret]\": the test data does not reach the routes", withSecretWord)
	}
}

// A request with a token and a body that is too large for a route is refused
// as the route refuses it.
func TestTokenBodyLimit(t *testing.T) {
	c, base := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	req, _ := http.NewRequest("POST", base+"/api/projects/CHK/cases", io.MultiReader(strings.NewReader(`{"title":"`), strings.NewReader(strings.Repeat("a", 5<<20)), strings.NewReader(`"}`)))
	req.Header.Set("Authorization", "Bearer "+c.newToken())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var e api.Error
	json.NewDecoder(res.Body).Decode(&e)
	if res.StatusCode != 413 || !strings.Contains(e.Error, "4 MB") {
		t.Fatalf("a body of 5 MB with a token: status %d: %q", res.StatusCode, e.Error)
	}
}

// Each route of Admin loses the secret values of all projects for a token,
// with or without a rule of its own.
func TestAdminRoutesScrubForAToken(t *testing.T) {
	for route, want := range map[string]bool{
		"POST /api/admin/ai/jobs/{id}/retry": true,
		"GET /api/admin/embeddings":          true,
		"GET /api/users":                     false,
		"GET /api/projects/{key}/cases":      false, // the project of the route decides
	} {
		if got := server.AdminRoute(route); got != want {
			t.Errorf("AdminRoute(%q) = %v, want %v", route, got, want)
		}
	}
}

// The guard reads the secret values after the route saved its change. When
// that read fails, the token must not get a 500: a program sends the change
// again and makes a copy. (Code review, 2026-12-09.)
func TestTokenSaveKeepsItsStatusWhenTheScrubFails(t *testing.T) {
	a, _, _ := secretProject(t)
	direct := tokenClient(t, a.base, a.newToken())
	count := func() int {
		t.Helper()
		var list api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?q=Refund", nil, &list)
		return list.Total
	}
	in := api.CaseCreate{CaseContent: api.CaseContent{Title: "Refund an order"}}

	// One read fails: the guard reads again, and the answer is the normal one.
	a.srv.FailGuardReads(1)
	var made api.Case
	direct.must(201, "POST", "/api/projects/CHK/cases", in, &made)
	if made.Title != "Refund an order" || count() != 1 {
		t.Fatalf("after one failed read: %+v, %d cases", made, count())
	}

	// Each read fails: the status of the route, and a message in place of
	// the answer. No text of the project goes out.
	a.srv.FailGuardReads(3)
	in.Title = "Refund two orders"
	st, raw := direct.raw("POST", "/api/projects/CHK/cases", in)
	var note struct {
		Saved   bool   `json:"saved"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &note); st != 201 || err != nil || !note.Saved || !strings.Contains(note.Message, "Do not send the change again") || bytes.Contains(raw, []byte("Refund")) {
		t.Fatalf("a save whose answer cannot go out: status %d: %s", st, raw)
	}
	if count() != 2 {
		t.Fatalf("the cases after the save: %d, want 2", count())
	}

	// A read of data and an error of the route get the general error: a
	// program can send them again.
	a.srv.FailGuardReads(3)
	if st, raw := direct.raw("GET", "/api/projects/CHK/cases", nil); st != 500 || bytes.Contains(raw, []byte("Refund")) {
		t.Errorf("a read whose answer cannot go out: status %d: %.200s", st, raw)
	}
	a.srv.FailGuardReads(3)
	if st, raw := direct.raw("POST", "/api/projects/CHK/cases", api.CaseCreate{}); st != 500 {
		t.Errorf("a refused save whose answer cannot go out: status %d: %.200s", st, raw)
	}
	a.srv.FailGuardReads(0)
	if st, _ := direct.raw("GET", "/api/projects/CHK/cases", nil); st != 200 {
		t.Errorf("after the reads work again: status %d", st)
	}

	// A tool of the MCP server has the same rule: a saved change is not an
	// error of the tool.
	m := connectMCP(t, a.base, a.newToken())
	a.srv.FailGuardReads(1)
	if text, isErr := m.call("create_case", map[string]any{"project": "CHK", "body": map[string]any{"title": "Refund by tool"}}); isErr || !strings.Contains(text, "Refund by tool") {
		t.Errorf("a tool after one failed read: error %v: %.200s", isErr, text)
	}
	a.srv.FailGuardReads(3)
	text, isErr := m.call("create_case", map[string]any{"project": "CHK", "body": map[string]any{"title": "Refund by tool again"}})
	if isErr || !strings.Contains(text, "Do not send the change again") || strings.Contains(text, "Refund") {
		t.Errorf("a tool whose answer cannot go out: error %v: %.200s", isErr, text)
	}
	if count() != 4 {
		t.Errorf("the cases after the two tools: %d, want 4", count())
	}
	a.srv.FailGuardReads(3)
	if text, isErr := m.call("list_cases", map[string]any{"project": "CHK"}); !isErr || strings.Contains(text, "Refund") {
		t.Errorf("a read tool whose answer cannot go out: error %v: %.200s", isErr, text)
	}
	a.srv.FailGuardReads(0)
}

// raw is do, and it gives the bytes of the answer.
func (c *client) raw(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

// One text search of a token in the audit log reads a limited count of
// entries, and says where the next request goes on. (Code review,
// 2026-12-09: a search for a text that no entry has read the whole table.)
func TestTokenAuditSearchHasALimit(t *testing.T) {
	a, _, _ := secretProject(t)
	direct := tokenClient(t, a.base, a.newToken())
	for i := range 12 { // each new member is one entry of the log
		a.must(201, "POST", "/api/users", api.UserCreate{Name: fmt.Sprintf("Limit case %d", i), Email: fmt.Sprintf("limit%d@example.test", i),
			Password: "a long password", Role: api.RoleViewer}, nil)
	}
	var all api.AuditPage
	direct.must(200, "GET", "/api/admin/audit?q=Limit+case", nil, &all)
	if len(all.Entries) != 12 || all.More || all.Before != 0 {
		t.Fatalf("with the normal limit: %d entries, more %v, before %d", len(all.Entries), all.More, all.Before)
	}
	defer server.SetAuditScan(5)()

	// A text that no entry has: the request stops after 5 entries.
	var page api.AuditPage
	direct.must(200, "GET", "/api/admin/audit?q=no+entry+has+this", nil, &page)
	if len(page.Entries) != 0 || !page.More || page.Before == 0 {
		t.Fatalf("a search that reads to its limit: %+v", page)
	}
	// The next requests go on from there, and find each entry one time.
	var found []int64
	requests := 0
	for before := int64(0); ; requests++ {
		if requests > 100 {
			t.Fatal("the search does not end")
		}
		path := "/api/admin/audit?q=Limit+case"
		if before != 0 {
			path += fmt.Sprintf("&before=%d", before)
		}
		var page api.AuditPage
		direct.must(200, "GET", path, nil, &page)
		for _, e := range page.Entries {
			found = append(found, e.ID)
		}
		if !page.More {
			break
		}
		if before = page.Before; before == 0 {
			before = page.Entries[len(page.Entries)-1].ID
		}
	}
	if len(found) != 12 || requests < 3 {
		t.Fatalf("the search in parts found %d entries in %d requests, want 12 in 3 or more: %v", len(found), requests+1, found)
	}
	for i, id := range found {
		if id != all.Entries[i].ID {
			t.Fatalf("the search in parts gives other entries: %v", found)
		}
	}
	// A member in the browser searches in the database: no limit, no "before".
	var inApp api.AuditPage
	a.must(200, "GET", "/api/admin/audit?q=Limit+case", nil, &inApp)
	if len(inApp.Entries) != 12 || inApp.More || inApp.Before != 0 {
		t.Fatalf("in the browser: %d entries, more %v, before %d", len(inApp.Entries), inApp.More, inApp.Before)
	}
}

// The audit search of a token shows the mark of a secret value one time.
// (Code review, 2026-12-09: the search replaced the secret values, and the
// token guard replaced them again. A secret value that is a part of the mark,
// such as "secret", gave "[[secret]]".)
func TestTokenAuditSearchMarksOnce(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {word}."}},
		Params: []api.Param{{Key: "word", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"word": "secret"}}}}}, nil)
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Keeper of the secret", Email: "keeper@example.test",
		Password: "a long password", Role: api.RoleViewer}, nil)
	if st, _, inApp := a.get("/api/admin/audit?q=Keeper"); st != 200 || !bytes.Contains(inApp, []byte("Keeper of the secret")) {
		t.Fatalf("the test needs the secret value in an entry of the audit log: status %d: %.300s", st, inApp)
	}
	direct := tokenClient(t, a.base, a.newToken())
	for _, path := range []string{"/api/admin/audit?q=Keeper", "/api/admin/audit.csv?q=Keeper", "/api/admin/activity?q=Keeper",
		"/api/admin/audit?q=the+%5Bsecret%5D", "/api/admin/audit"} {
		st, _, body := direct.get(path)
		if st != 200 || !bytes.Contains(body, []byte("Keeper of the [secret]")) || bytes.Contains(body, []byte("[[")) {
			t.Errorf("GET %s with a token: status %d, want \"Keeper of the [secret]\" with one mark: %.300s", path, st, body)
		}
	}
}

// For a token, the list of projects takes out of each project the secret
// values of that project only, as get_project does, with one read for all
// projects.
func TestTokenProjectListKeepsTheValuesApart(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	for key, value := range map[string]string{"AAA": "alpha-value-1", "BBB": "beta-value-22"} {
		a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Project " + key, Key: key}, nil)
		a.must(201, "POST", "/api/projects/"+key+"/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
			Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {word}."}},
			Params: []api.Param{{Key: "word", Type: api.ParamSecret}},
			Rows:   []api.DataRow{{Values: map[string]string{"word": value}}}}}, nil)
		var run api.Run
		a.must(201, "POST", "/api/projects/"+key+"/runs", api.RunCreate{Name: key + " with alpha-value-1 and beta-value-22"}, &run)
		a.must(200, "POST", fmt.Sprintf("/api/projects/%s/runs/%d/close", key, run.Number), nil, nil)
	}
	// A project with no secret value, and with no run.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Project alpha-value-1", Key: "CCC"}, nil)

	direct := tokenClient(t, a.base, a.newToken())
	st, _, list := direct.get("/api/projects")
	for _, want := range []string{"AAA with [secret] and beta-value-22", "BBB with alpha-value-1 and [secret]", "Project alpha-value-1"} {
		if st != 200 || !bytes.Contains(list, []byte(want)) {
			t.Errorf("the list of projects with a token: status %d, want %q in it: %s", st, want, list)
		}
	}
	// The test needs the names of the runs in the list.
	if _, _, inApp := a.get("/api/projects"); !bytes.Contains(inApp, []byte("AAA with alpha-value-1 and beta-value-22")) {
		t.Fatalf("the list of projects in the browser has no name of a run: %s", inApp)
	}
}
