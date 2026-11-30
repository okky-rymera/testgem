package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// tester adds a member with the tester role and signs in as that member.
func (a *app) tester(t *testing.T) *client {
	t.Helper()
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "tester pass 1"}, nil)
	lena := newClient(t, a.base)
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "tester pass 1"}, nil)
	return lena
}

// The "Undo this change" of the case history follows the same role rule as
// the undo in the AI inbox: a tester cannot undo a change to a case.
func TestTesterCannotUndoFromTheHistory(t *testing.T) {
	a, gh := driftApp(t)
	gh.set("tests/checkout.spec.ts", strings.Replace(specV1, ".click()", ".click()\n  await page.getByText('Ready').waitFor()", 1))
	a.sync(t) // the default rule accepts the code drift update: version 2
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 2 {
		t.Fatalf("the drift update must make version 2, got %d", c.Version)
	}
	lena := a.tester(t)
	lena.must(403, "POST", "/api/projects/CHK/cases/1/versions/2/undo", nil, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 2 {
		t.Fatalf("the tester's undo changed the case: version %d", c.Version)
	}
	a.must(200, "POST", "/api/projects/CHK/cases/1/versions/2/undo", nil, &c)
	if c.Version != 3 {
		t.Fatalf("an admin's undo must make version 3, got %d", c.Version)
	}
	// After an undo the case and its test differ. The case stays "drifted",
	// also after the next sync.
	a.sync(t)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.SyncState != "drifted" || c.Version != 3 {
		t.Fatalf("after an undo and a sync: %s, version %d", c.SyncState, c.Version)
	}
}

// A secret value of 1 to 3 characters must not reach the model either.
func TestShortSecretsNeverReachTheModel(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Sign in with {pin}."}},
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}, {Key: "note", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"pin": "042", "note": ""}}}}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{1}}, &run)
	base := fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID)
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed", Actual: "Login refused with PIN 042. Order 10420 stays open."}, nil)
	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil) // starts the failure labels job
	a.srv.WorkAll(ctx)
	if len(a.ai.sent) == 0 {
		t.Fatal("the model got no request")
	}
	all := strings.Join(a.ai.sent, " ")
	if strings.Contains(all, "PIN 042") {
		t.Fatalf("a short secret value went to the model: %s", all)
	}
	// The value is removed as a whole word only, and an empty value removes nothing.
	if !strings.Contains(all, "PIN [secret]. Order 10420 stays open.") {
		t.Fatalf("the note must keep its other text: %s", all)
	}
}

// "File a bug" must check the result before it makes an issue in GitHub.
func TestBugNeedsAFailedResult(t *testing.T) {
	a, gh := driftApp(t)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{1}}, &run)
	res := run.Items[0].Results[0]
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, res.ID), api.ResultUpdate{Status: "passed"}, nil)
	bug := api.BugDraft{Title: "Wrong currency", Body: "The order page shows USD."}

	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/bug", run.Number, res.ID), bug, nil)
	a.must(404, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/999999/bug", run.Number), bug, nil)
	gh.mu.Lock()
	made := len(gh.created)
	gh.mu.Unlock()
	if made != 0 {
		t.Fatalf("GitHub got %d issues for results that are not failed", made)
	}
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if got := run.Items[0].Results[0]; got.IssueURL != "" || got.FailureLabel != nil {
		t.Fatalf("a passed result got a bug: %+v", got)
	}

	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, res.ID), api.ResultUpdate{Status: "failed", Actual: "USD."}, nil)
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/bug", run.Number, res.ID), bug, &run)
	if got := run.Items[0].Results[0]; got.IssueURL == "" || got.FailureLabel == nil || *got.FailureLabel != "product_bug" {
		t.Fatalf("a failed result must get the bug: %+v", got)
	}
}

// A Playwright report does not put an AI draft in a run. The test with the
// tag of the draft is ignored until a person accepts the draft.
func TestPlaywrightSkipsADraftCase(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(ctx)                                                                                              // the drafts CHK-1 and CHK-2
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil) // CHK-3

	report := func(key string) api.PlaywrightReceipt {
		t.Helper()
		st, out := a.report(t, "CHK", api.PlaywrightReport{RunKey: key, Tests: []api.PlaywrightTest{
			{Title: "klarna shows", File: "tests/klarna.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "failed", Error: "no Klarna"},
			{Title: "pays", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1", "@CHK-3"}, Status: "passed"},
		}})
		if st != 200 {
			t.Fatalf("report %s: status %d", key, st)
		}
		return out
	}
	out := report("gh-1")
	a.srv.WorkAll(ctx)
	var run api.Run
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", out.Run), nil, &run)
	if len(run.Items) != 1 || run.Items[0].CaseNumber != 3 || run.RuleMet == nil || !*run.RuleMet {
		t.Fatalf("the run must hold CHK-3 only and pass: %d items, rule met %v", len(run.Items), run.RuleMet)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Automation != "manual" || c.CodeFile != "" || c.ReviewState != "draft" {
		t.Fatalf("the draft changed: %s, %q, %s", c.Automation, c.CodeFile, c.ReviewState)
	}
	// The test is not "a test with no case": it must not get a second draft.
	if n := a.count(t, `select count(*) from run_unlinked`); n != 0 {
		t.Fatalf("%d tests are listed as tests with no case", n)
	}
	if n := a.count(t, `select count(*) from ai_jobs where kind = 'draft_test'`); n != 0 {
		t.Fatalf("the test of a draft got %d more draft tasks", n)
	}

	// After the accept, the next report counts the test.
	in := a.inbox(t, "CHK", "")
	for _, it := range in.Items {
		if it.CaseNumber != nil && *it.CaseNumber == 1 {
			a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
		}
	}
	out = report("gh-2")
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", out.Run), nil, &run)
	if len(run.Items) != 2 || run.RuleMet == nil || *run.RuleMet {
		t.Fatalf("after the accept the run must hold 2 cases and fail: %d items, rule met %v", len(run.Items), run.RuleMet)
	}
}

// The rule "no new failures": a case with no result or a blocked case counts
// against the run, as it does for the other pass rules.
func TestNoNewFailuresNeedsResults(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var rt api.RunType
	c.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Nightly", ScopeKind: "all", PassRule: "no_new_failures"}, &rt)
	for _, title := range []string{"Pay", "Refund"} {
		c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title}}, nil)
	}
	// judge makes a run, sets the 2 results, closes the run and gives the verdict.
	judge := func(name string, statuses ...string) bool {
		t.Helper()
		var run api.Run
		c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: name, RunTypeID: &rt.ID}, &run)
		if len(run.Items) != 2 {
			t.Fatalf("%s: %d cases in the run, want 2", name, len(run.Items))
		}
		for i, st := range statuses {
			if st != "" {
				c.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, run.Items[i].Results[0].ID), api.ResultUpdate{Status: st}, nil)
			}
		}
		c.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", run.Number), nil, &run)
		if run.RuleMet == nil {
			t.Fatalf("%s: the closed run has no verdict", name)
		}
		return *run.RuleMet
	}
	if judge("no results", "", "") {
		t.Error("a run with no results met the rule")
	}
	if judge("one case with no result", "passed", "") {
		t.Error("a run with a case that has no result met the rule")
	}
	if judge("one blocked case", "passed", "blocked") {
		t.Error("a run with a blocked case met the rule")
	}
	if judge("all skipped", "skipped", "skipped") {
		t.Error("a run where each case was skipped met the rule")
	}
	if !judge("one skipped case", "passed", "skipped") {
		t.Error("a skipped case must not count against the rule")
	}
	if judge("a new failure", "passed", "failed") {
		t.Error("a new failure met the rule")
	}
	if !judge("the same failure again", "passed", "failed") {
		t.Error("a failure that the run before had too must not count as new")
	}
}

// A case whose test was not found one time goes back to "in sync" when the
// test is there again with the same code.
func TestCaseIsInSyncAgainWhenItsTestIsBack(t *testing.T) {
	a, gh := driftApp(t)
	gh.mu.Lock()
	delete(gh.files, "tests/checkout.spec.ts")
	gh.mu.Unlock()
	a.sync(t)
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	in := a.inbox(t, "CHK", "")
	if c.SyncState != "drifted" || len(in.Items) != 1 || in.Items[0].AcceptLabel != "Mark manual" {
		t.Fatalf("after the file was removed: %s, %+v", c.SyncState, in.Items)
	}

	gh.set("tests/checkout.spec.ts", specV1)
	a.sync(t)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if in = a.inbox(t, "CHK", ""); c.SyncState != "in_sync" || len(in.Items) != 0 {
		t.Fatalf("after the file came back: %s, %d proposals", c.SyncState, len(in.Items))
	}

	// testgem dropped that proposal, a person did not reject it. So it comes
	// again when the test goes away again.
	gh.mu.Lock()
	delete(gh.files, "tests/checkout.spec.ts")
	gh.mu.Unlock()
	a.sync(t)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 1 || in.Items[0].AcceptLabel != "Mark manual" {
		t.Fatalf("the test went away again: %+v", in.Items)
	}
}

// A code change that someone takes back before a person decided: the case is
// in sync again and the update proposal goes away.
func TestCodeChangeTakenBack(t *testing.T) {
	a, gh := driftApp(t)
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"drift": {Mode: "ask"}}}, nil)
	gh.set("tests/checkout.spec.ts", strings.Replace(specV1, ".click()", ".click()\n  await page.getByText('Ready').waitFor()", 1))
	a.sync(t)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 1 || in.Items[0].AcceptLabel != "Update case" {
		t.Fatalf("drift proposal: %+v", in.Items)
	}
	gh.set("tests/checkout.spec.ts", specV1)
	a.sync(t)
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if in := a.inbox(t, "CHK", ""); c.SyncState != "in_sync" || len(in.Items) != 0 {
		t.Fatalf("after the code change was taken back: %s, %d proposals", c.SyncState, len(in.Items))
	}
}

// An AI key that an admin saves while a task runs with the old key: the
// error of the old key must not pause the AI, and the new key must stay.
func TestNewKeyIsNotPausedByTheOldKey(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)

	// The provider refuses the old key. In the same moment an admin saves a new key.
	a.ai.mode = "key"
	a.ai.before = func() {
		a.ai.before = nil
		a.ai.mode = ""
		a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{APIKey: ptr("sk-ant-new-key-9876")}, nil)
		a.ai.mode = "key" // this request still fails: it was sent with the old key
		a.ai.after = func() { a.ai.mode = ""; a.ai.after = nil }
	}
	a.srv.WorkAll(ctx)
	var settings api.AISettings
	a.must(200, "GET", "/api/admin/ai", nil, &settings)
	if settings.Status.State != "ok" || settings.KeyHint != "9876" {
		t.Fatalf("after the new key: state %q (%s), key hint %q", settings.Status.State, settings.Status.Reason, settings.KeyHint)
	}
	// The task waited. It runs with the new key.
	a.srv.WorkAll(ctx)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 2 {
		t.Fatalf("the task must run with the new key: %d drafts", len(in.Items))
	}

	// A refusal of the current key still pauses the AI.
	a.ai.mode = "key"
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/admin/ai", nil, &settings)
	if settings.Status.State != "paused" || settings.KeyHint != "9876" {
		t.Fatalf("a refused key: state %q, key hint %q", settings.Status.State, settings.KeyHint)
	}
}

// A "make a shared step" proposal that is out of date gets a new one at the
// next sync. A proposal that a person rejected stays rejected while its steps
// and its cases are the same.
func TestSharedStepProposalComesBackAfterAChange(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	signIn := []api.Step{
		{Kind: api.StepInline, Action: "Open the login page.", Expected: "The sign-in form is shown."},
		{Kind: api.StepInline, Action: "Enter the email and the password.", Expected: "The account menu shows the name."},
	}
	for _, title := range []string{"Pay", "Refund", "Search"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title,
			Steps: append(append([]api.Step{}, signIn...), api.Step{Kind: api.StepInline, Action: title + "."})}}, nil)
	}
	var rep api.SyncReport
	sync := func() []api.Suggestion {
		t.Helper()
		a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
		return a.inbox(t, "CHK", "").Items
	}
	items := sync()
	if len(items) != 1 {
		t.Fatalf("duplicate proposal: %+v", items)
	}
	first := items[0].ID

	// CHK-1 changes: the proposal is out of date. An accept is refused.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	edit := c.CaseContent
	edit.Steps = []api.Step{{Kind: api.StepInline, Action: "Pay as a guest."}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", first), nil, nil)
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", first), nil, nil)

	// The steps still repeat in CHK-2 and CHK-3: a new proposal comes.
	items = sync()
	if len(items) != 1 || items[0].ID == first {
		t.Fatalf("after the reject of an out-of-date proposal a new one must come: %+v", items)
	}
	second := items[0].ID

	// A person rejects the new one. Nothing changed, so it stays rejected.
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", second), nil, nil)
	if items = sync(); len(items) != 0 {
		t.Fatalf("a rejected proposal came back with no change: %+v", items)
	}

	// A proposal that waits while a case changes: the sync replaces it.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Wish list",
		Steps: append(append([]api.Step{}, signIn...), api.Step{Kind: api.StepInline, Action: "Open the wish list."})}}, nil) // CHK-4
	items = sync()
	if len(items) != 1 {
		t.Fatalf("a fourth case with the same steps must give a proposal: %+v", items)
	}
	third := items[0].ID
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	edit = c.CaseContent
	edit.Steps = []api.Step{{Kind: api.StepInline, Action: "Refund as a guest."}}
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	items = sync()
	if len(items) != 1 || items[0].ID == third {
		t.Fatalf("the sync must replace a proposal that is out of date: %+v", items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", items[0].ID), nil, nil)
	var shared api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &shared)
	if shared.UsedIn != 2 {
		t.Fatalf("the shared step must be in CHK-3 and CHK-4: used in %d", shared.UsedIn)
	}
}

// A rejected AI draft that a person takes out of the archive becomes a
// normal case. A draft with a proposal that still waits stays a draft.
func TestRestoreOfARejectedDraftAcceptsIt(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(ctx)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 2 {
		t.Fatalf("drafts: %d, want 2", len(in.Items))
	}
	rejected, waits := in.Items[0], in.Items[1]
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", rejected.ID), nil, nil)

	var c api.Case
	a.must(200, "PATCH", fmt.Sprintf("/api/projects/CHK/cases/%d", *rejected.CaseNumber), api.CaseMove{Archived: ptr(false)}, &c)
	if c.Archived || c.ReviewState != "accepted" {
		t.Fatalf("the restored draft: archived %v, %s", c.Archived, c.ReviewState)
	}
	var history []api.Version
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/versions", *rejected.CaseNumber), nil, &history)
	if history[0].Acceptance != "accepted" || history[0].AcceptedBy == nil {
		t.Fatalf("version of the restored draft: %+v", history[0])
	}
	var types []api.RunType
	a.must(200, "GET", "/api/projects/CHK/run-types", nil, &types)
	if types[2].Name != "Full" || types[2].CaseCount != 1 {
		t.Fatalf("the restored case must count for a run: %+v", types[2])
	}

	// The other draft still has its proposal. An archive and a restore keep it a draft.
	a.must(200, "PATCH", fmt.Sprintf("/api/projects/CHK/cases/%d", *waits.CaseNumber), api.CaseMove{Archived: ptr(true)}, nil)
	a.must(200, "PATCH", fmt.Sprintf("/api/projects/CHK/cases/%d", *waits.CaseNumber), api.CaseMove{Archived: ptr(false)}, &c)
	if c.ReviewState != "draft" {
		t.Fatalf("a draft with a waiting proposal must stay a draft: %s", c.ReviewState)
	}
}

// Two groups of steps that repeat can start with the same step, so their
// proposals have the same title. Each group keeps its own proposal.
func TestTwoSharedStepProposalsWithTheSameFirstStep(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	mk := func(title, second string) {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Steps: []api.Step{
			{Kind: api.StepInline, Action: "Open the login page."},
			{Kind: api.StepInline, Action: second},
			{Kind: api.StepInline, Action: title + "."},
		}}}, nil)
	}
	mk("Pay", "Sign in as a customer.")
	mk("Refund", "Sign in as a customer.")
	mk("Ban", "Sign in as an admin.")
	mk("Report", "Sign in as an admin.")
	ids := func() []int64 {
		t.Helper()
		a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
		out := []int64{}
		for _, it := range a.inbox(t, "CHK", "").Items {
			out = append(out, it.ID)
		}
		return out
	}
	first := ids()
	if len(first) != 2 {
		t.Fatalf("2 groups must give 2 proposals, got %d", len(first))
	}
	if second := ids(); fmt.Sprint(second) != fmt.Sprint(first) {
		t.Fatalf("a second sync changed the proposals: %v, then %v", first, second)
	}
	if n := a.count(t, `select count(*) from ai_suggestions`); n != 2 {
		t.Fatalf("%d proposals were made, want 2", n)
	}
}

// A restored draft that the AI wrote from a GitHub issue gets the link to
// that issue, as an accept in the AI inbox gives it.
func TestRestoreOfARejectedDraftKeepsItsIssue(t *testing.T) {
	a, gh := driftApp(t)
	gh.mu.Lock()
	gh.issues[30] = issue(30, "Klarna for orders of $35 or more", "Show Klarna at $35.", "")
	gh.mu.Unlock()
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Issue: "#30"}, nil)
	a.srv.WorkAll(ctx)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) == 0 || in.Items[0].CaseNumber == nil {
		t.Fatalf("drafts from the issue: %+v", in.Items)
	}
	draft := in.Items[0]
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", draft.ID), nil, nil)
	a.must(200, "PATCH", fmt.Sprintf("/api/projects/CHK/cases/%d", *draft.CaseNumber), api.CaseMove{Archived: ptr(false)}, nil)
	var issues []api.CaseIssue
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/issues", *draft.CaseNumber), nil, &issues)
	if len(issues) != 1 || issues[0].Number != 30 {
		t.Fatalf("issues of the restored draft: %+v", issues)
	}
}
