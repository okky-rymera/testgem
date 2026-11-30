package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// report sends a Playwright report with a new API token. It gives the status.
func (a *app) report(t *testing.T, project string, rep api.PlaywrightReport) (int, api.PlaywrightReceipt) {
	t.Helper()
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(rep)
	req, _ := http.NewRequest("POST", a.base+"/api/projects/"+project+"/playwright", &buf)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out api.PlaywrightReceipt
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (a *app) mustReport(t *testing.T, project, key string, tests ...api.PlaywrightTest) {
	t.Helper()
	if st, _ := a.report(t, project, api.PlaywrightReport{RunKey: key, Tests: tests}); st != 200 {
		t.Fatalf("report %s: status %d", key, st)
	}
}

func (a *app) sync(t *testing.T) []string {
	t.Helper()
	var rep api.SyncReport
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.srv.WorkAll(ctx)
	return rep.Messages
}

func (a *app) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := a.pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// driftApp gives a project CHK where CHK-1 is automated and in sync with the
// test code in the fake GitHub.
func driftApp(t *testing.T) (*app, *fakeGitHub) {
	t.Helper()
	gh := &fakeGitHub{issues: map[int]map[string]any{}, files: map[string]string{"tests/checkout.spec.ts": specV1}}
	ghServer := httptest.NewServer(gh.handler())
	t.Cleanup(ghServer.Close)
	a := newFullApp(t, ghServer.URL)
	a.setup()
	a.setKey(t)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a saved card",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Select Pay now.", Expected: "The order is confirmed."}}}}, nil)
	a.mustReport(t, "CHK", "gh-1",
		api.PlaywrightTest{Title: "pays with a saved card", File: "tests/checkout.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "passed"})
	a.sync(t) // the code of the test is the base now
	return a, gh
}

func (g *fakeGitHub) set(path, text string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if text == "" {
		delete(g.files, path)
		return
	}
	g.files[path] = text
}

// A proposal that a person rejected must not come back at the next sync.
func TestRejectedProposalsStayRejected(t *testing.T) {
	a, gh := driftApp(t)
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"drift": {Mode: "ask"}}}, nil)
	changed := strings.Replace(specV1, ".click()", ".click()\n  await page.getByText('Ready').waitFor()", 1)

	// The test code changes. The AI proposes an update, a person rejects it.
	gh.set("tests/checkout.spec.ts", changed)
	a.sync(t)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].AcceptLabel != "Update case" {
		t.Fatalf("drift proposal: %+v", in.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", in.Items[0].ID), nil, nil)
	calls := a.ai.calls
	a.sync(t)
	a.sync(t)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 0 || a.ai.calls != calls {
		t.Fatalf("after a reject the sync asked the AI again: %d proposals, %d more model calls", len(in.Items), a.ai.calls-calls)
	}

	// The case gets a new version. The reject was for the old one, so the
	// sync asks again.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	edit := c.CaseContent
	edit.Steps = append(edit.Steps, api.Step{Kind: api.StepInline, Action: "Open the order page.", Expected: "The order is there."})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	a.sync(t)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 1 {
		t.Fatalf("after the case changed the sync must ask again: %d proposals", len(in.Items))
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", in.Items[0].ID), nil, nil)

	// A drift task that failed is not started again at each sync.
	a.ai.mode = "bad"
	gh.set("tests/checkout.spec.ts", strings.Replace(changed, "Ready", "Done", 1))
	a.sync(t)
	jobs := a.count(t, `select count(*) from ai_jobs where kind = 'drift_case'`)
	a.sync(t)
	a.sync(t)
	if n := a.count(t, `select count(*) from ai_jobs where kind = 'drift_case'`); n != jobs {
		t.Fatalf("a failed drift task was added again: %d tasks, want %d", n, jobs)
	}
	a.ai.mode = ""

	// The test goes away. A person rejects "the test is gone".
	gh.set("tests/checkout.spec.ts", "import { test } from '@playwright/test'\n")
	a.sync(t)
	in = a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].AcceptLabel != "Mark manual" {
		t.Fatalf("'the test is gone' proposal: %+v", in.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", in.Items[0].ID), nil, nil)
	msgs := a.sync(t)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 0 || strings.Contains(strings.Join(msgs, " "), "See the AI inbox") {
		t.Fatalf("after a reject 'the test is gone' came back: %+v, sync said %v", in.Items, msgs)
	}
	// A newer Playwright result says that the test is there again. When it
	// goes away after that, the proposal comes again.
	a.mustReport(t, "CHK", "gh-2",
		api.PlaywrightTest{Title: "pays with a saved card", File: "tests/checkout.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "passed"})
	a.sync(t)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 1 || in.Items[0].AcceptLabel != "Mark manual" {
		t.Fatalf("after a newer report the proposal must come again: %+v", in.Items)
	}
}

// A test with no case gets one draft, also when its line changes. A tester
// can decide that draft.
func TestDraftForTestWithNoCase(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	card := func(line int) api.PlaywrightTest {
		return api.PlaywrightTest{Title: "checkout.spec.ts › pays with card", File: "tests/checkout.spec.ts", Line: line, Status: "passed"}
	}
	a.mustReport(t, "CHK", "ci-1", card(12))
	a.srv.WorkAll(ctx)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].AcceptLabel != "Accept case" {
		t.Fatalf("draft for the test: %+v", in.Items)
	}
	// Someone adds an import. The test is one line lower. Two browsers ran it.
	both := card(13)
	both.Browser = "webkit"
	a.mustReport(t, "CHK", "ci-2", card(13), both)
	a.srv.WorkAll(ctx)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 1 {
		t.Fatalf("a test that moved got a second draft: %d proposals", len(in.Items))
	}

	// A tester decides case drafts, also this one.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "tester pass 1"}, nil)
	lena := newClient(t, a.base)
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "tester pass 1"}, nil)
	lena.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", in.Items[0].ID), nil, nil)

	// The rejected draft does not come back with the next report.
	a.mustReport(t, "CHK", "ci-3", card(14))
	a.srv.WorkAll(ctx)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 0 {
		t.Fatalf("a rejected draft came back: %+v", in.Items)
	}
}

// A viewer gets a mask for the secret default of a shared step parameter.
func TestViewerDoesNotSeeSecretDefaults(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in", Steps: []api.SharedLine{{Action: "Open {base_url} and enter {password}."}},
		Params: []api.SharedParam{{Key: "base_url", Type: api.ParamText, Default: "https://staging.acme.dev"}, {Key: "password", Type: api.ParamSecret, Default: "Hunter2!"}},
	}}, nil)
	one := 1
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one}}}}, nil)
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Priya", Email: "priya@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	v := newClient(t, a.base)
	v.must(200, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "viewer pass 1"}, nil)

	for _, path := range []string{"/api/projects/CHK/shared-steps/1", "/api/projects/CHK/cases/1"} {
		var raw json.RawMessage
		v.must(200, "GET", path, nil, &raw)
		if strings.Contains(string(raw), "Hunter2!") || !strings.Contains(string(raw), "https://staging.acme.dev") {
			t.Fatalf("viewer, %s: the secret default must be a mask, the other default must stay: %s", path, raw)
		}
		a.must(200, "GET", path, nil, &raw)
		if !strings.Contains(string(raw), "Hunter2!") {
			t.Fatalf("admin, %s: the real default is missing: %s", path, raw)
		}
	}
}

// A long text with characters of more than one byte must not break a report
// or a sync.
func TestLongTextWithWideCharacters(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	for pad := 7997; pad <= 7999; pad++ {
		long := strings.Repeat("a", pad) + strings.Repeat("›", 400)
		st, _ := a.report(t, "CHK", api.PlaywrightReport{RunKey: fmt.Sprint("ci-", pad), Branch: strings.Repeat("ветка", 3), Commit: "ааааааааа", Tests: []api.PlaywrightTest{
			{Title: "no case", File: "tests/a.spec.ts", Line: 3, Status: "failed", Error: long},
			{Title: "with case", File: "tests/b.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "failed", Error: long},
		}})
		if st != 200 {
			t.Fatalf("report with a long error text (cut inside a character, %d): status %d", pad, st)
		}
	}

	// Two cases with the same two steps. The first action is longer than the
	// 60 bytes of the shared step name, in Cyrillic.
	steps := []api.Step{
		{Kind: api.StepInline, Action: "я" + strings.Repeat("Откройте страницу входа ", 4), Expected: "Форма входа"},
		{Kind: api.StepInline, Action: "Введите пароль", Expected: "Меню"},
	}
	for _, title := range []string{"One", "Two"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Steps: steps}}, nil)
	}
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 1 || in.Items[0].Kind != "dup" {
		t.Fatalf("shared step proposal with a long Cyrillic name: %+v", in.Items)
	}
}

// A CI job that runs again with the same run key replaces its old results.
func TestPlaywrightRetryReplacesResults(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	tests := func(status string) []api.PlaywrightTest {
		return []api.PlaywrightTest{
			{Title: "pays", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Browser: "chromium", Status: status, DurationMS: 1000, Error: "timeout"},
			{Title: "pays", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Browser: "webkit", Status: "passed", DurationMS: 1000},
			{Title: "no case", File: "tests/other.spec.ts", Line: 5, Browser: "chromium", Status: status},
			{Title: "no case", File: "tests/other.spec.ts", Line: 5, Browser: "webkit", Status: "passed"},
		}
	}
	a.mustReport(t, "CHK", "gitlab-500", tests("failed")...)
	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	res := run.Items[0].Results[0]
	if run.Status != "closed" || *run.RuleMet || res.Status != "failed" || len(res.Tests) != 2 {
		t.Fatalf("first try: %+v / %+v", run.RunSummary, res)
	}
	// A person labels the failure. Then the job runs again and passes.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d/label", res.ID), api.LabelRequest{Label: "test_issue"}, nil)
	a.mustReport(t, "CHK", "gitlab-500", tests("passed")...)
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	res = run.Items[0].Results[0]
	if !*run.RuleMet || res.Status != "passed" || len(res.Tests) != 2 || res.FailureLabel != nil {
		t.Fatalf("after the retry: rule met %v, %+v", *run.RuleMet, res)
	}
	if n := a.count(t, `select count(*) from run_unlinked`); n != 2 {
		t.Fatalf("tests with no case after the retry: %d rows, want 2", n)
	}
	if n := a.count(t, `select count(*) from run_unlinked where status = 'failed'`); n != 0 {
		t.Fatalf("the old failed result of the test with no case is still there")
	}

	// Two shards, each with another browser of the same test that has no
	// case. The second shard must not remove the row of the first one.
	for shard, browser := range []string{"chromium", "webkit"} {
		st, _ := a.report(t, "CHK", api.PlaywrightReport{RunKey: "gitlab-501", Shard: shard + 1, ShardTotal: 2, Tests: []api.PlaywrightTest{
			{Title: "no case", File: "tests/other.spec.ts", Line: 5, Browser: browser, Status: "passed"}}})
		if st != 200 {
			t.Fatalf("shard %d: status %d", shard+1, st)
		}
	}
	if n := a.count(t, `select count(*) from run_unlinked u join runs r on r.id = u.run_id where r.ci_key = 'gitlab-501'`); n != 2 {
		t.Fatalf("two shards with two browsers: %d rows for the test with no case, want 2", n)
	}
}

// When a CI job runs again after the AI sorted its failures, the old summary
// and the old label proposals go away.
func TestPlaywrightRetryDropsOldTriage(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"label": {Mode: "ask"}}}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	pays := api.PlaywrightTest{Title: "pays", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "failed", Error: "timeout"}
	a.mustReport(t, "CHK", "gitlab-7", pays)
	a.srv.WorkAll(ctx)
	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 1 || run.AISummary == "" {
		t.Fatalf("after the first try: %d proposals, summary %q", len(in.Items), run.AISummary)
	}
	pays.Status, pays.Error = "passed", ""
	a.mustReport(t, "CHK", "gitlab-7", pays)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 0 || run.AISummary != "" || !*run.RuleMet {
		t.Fatalf("after the retry passed: %d proposals, summary %q, rule met %v", len(in.Items), run.AISummary, *run.RuleMet)
	}
}

// A failure label belongs to one failure. It goes away when the result is
// not a failure any more.
func TestFailureLabelGoesWithTheFailure(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{1}}, &run)
	base := fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID)
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed"}, nil)
	a.must(200, "PUT", base+"/label", api.LabelRequest{Label: "environment"}, nil)
	// A new note on the failure keeps the label.
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed", Actual: "The mail server was down."}, &run)
	if l := run.Items[0].Results[0].FailureLabel; l == nil || *l != "environment" {
		t.Fatalf("a note on the failure removed its label: %v", l)
	}
	a.must(200, "PUT", base, api.ResultUpdate{Status: "passed"}, nil)
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed", Actual: "The total is wrong."}, &run)
	if l := run.Items[0].Results[0].FailureLabel; l != nil {
		t.Fatalf("the new failure has the old label %q", *l)
	}
	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, &run)
	if *run.RuleMet {
		t.Fatal("the new failure must count against the pass rule")
	}
}

// One test can report for two data rows of one case.
func TestOneTestForTwoDataRows(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Pay with {card}."}},
		Params: []api.Param{{Key: "card", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Visa"}}, {Values: map[string]string{"card": "Amex"}}, {Values: map[string]string{"card": "Diners"}}},
	}}, nil)
	st, rec := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		// The tag for row 1 is in the tags and in the title: it counts one time.
		{Title: "pays with Visa and Amex @CHK-1:1", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1:1", "@CHK-1:2"}, Status: "passed"},
		// The tags name a case that is not there: one "no case" entry.
		{Title: "gone", File: "tests/gone.spec.ts", Line: 3, Tags: []string{"@CHK-9:1", "@CHK-9:2"}, Status: "passed"},
	}})
	if st != 200 || rec.Unlinked != 1 {
		t.Fatalf("report: status %d, %+v", st, rec)
	}
	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	r := run.Items[0].Results
	if r[0].Status != "passed" || r[1].Status != "passed" || r[2].Status != "untested" || len(r[0].Tests) != 1 || len(r[1].Tests) != 1 {
		t.Fatalf("rows 1 and 2 must have the result, row 3 not: %s (%d tests), %s (%d tests), %s", r[0].Status, len(r[0].Tests), r[1].Status, len(r[1].Tests), r[2].Status)
	}
}

// An undo of an AI change must not remove the changes that people made after it.
func TestUndoKeepsLaterEdits(t *testing.T) {
	a, gh := driftApp(t)
	gh.set("tests/checkout.spec.ts", strings.Replace(specV1, ".click()", ".click()\n  await page.getByText('Ready').waitFor()", 1))
	a.sync(t) // the default rule accepts the code drift update: version 2
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 2 {
		t.Fatalf("the drift update must make version 2, got %d", c.Version)
	}
	edit := c.CaseContent
	edit.Steps = append(edit.Steps, api.Step{Kind: api.StepInline, Action: "Open the order page.", Expected: "The order is there."})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 2, CaseContent: edit}, nil)

	done := a.inbox(t, "CHK", "done")
	if len(done.Items) != 1 {
		t.Fatalf("decided proposals: %+v", done.Items)
	}
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", done.Items[0].ID), nil, nil)
	a.must(409, "POST", "/api/projects/CHK/cases/1/versions/2/undo", nil, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 3 || len(c.Steps) != 2 {
		t.Fatalf("the undo removed the later edit: version %d, %d steps", c.Version, len(c.Steps))
	}
}
