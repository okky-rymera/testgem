package server_test

// The test code of the cases: the folders and the branch of the project
// settings, the @KEY-n tags in Playwright tests and Gherkin scenarios, the
// copy of the files, and the compare of the steps of the code with the steps
// of the case.

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// A Playwright file with step names, for CHK-1 (step names that follow the
// case) and for CHK-2 (a manual case, linked by its tag only).
const stepsSpec = `import { test } from '@playwright/test'

test(
  'pays with a saved card',
  { tag: ['@smoke', '@CHK-1'] },
  async ({ page }) => {
    await test.step('Open the cart', async () => {})
    await test.step('Select "Pay now"', async () => {})
  },
)

test('adds a coupon', { tag: '@CHK-2' }, async ({ page }) => {
  await test.step('Type the code', async () => {})
})
`

const payFeature = `@area:checkout
Feature: Pay

  Background:
    Given the shopper logs in

  @CHK-3
  Scenario: Pay with a gift card
    When the shopper opens the cart
    And the shopper pays with a gift card
    Then the order is confirmed
    And the balance shows

  Scenario: No tag
    When nothing
`

func codeApp(t *testing.T) (*app, *fakeGitHub) {
	t.Helper()
	gh := &fakeGitHub{issues: map[int]map[string]any{}, files: map[string]string{
		"e2e/pay.spec.ts":           stepsSpec,
		"e2e/helpers/util.ts":       "export const x = 1 // @CHK-9 is not at a test\n",
		"features/Pay & go.feature": payFeature,
		"src/app.ts":                "test('not in a test folder', { tag: '@CHK-4' }, () => {})\n",
	}}
	ghServer := httptest.NewServer(gh.handler())
	t.Cleanup(ghServer.Close)
	a := newFullApp(t, ghServer.URL)
	a.setup()
	a.setKey(t)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	mk := func(title string, steps ...api.Step) {
		t.Helper()
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Steps: steps}}, nil)
	}
	mk("Pay with a saved card", api.Step{Kind: api.StepInline, Action: "Open the cart."}, api.Step{Kind: api.StepInline, Action: "Select 'Pay now'.", Expected: "The order is confirmed."})
	mk("Add a coupon", api.Step{Kind: api.StepInline, Action: "Type the coupon code."})
	mk("Pay with a gift card",
		api.Step{Kind: api.StepInline, Action: "The shopper logs in"},
		api.Step{Kind: api.StepInline, Action: "The shopper opens the cart"},
		api.Step{Kind: api.StepInline, Action: "The shopper pays with a gift card", Expected: "The order is confirmed.\nThe balance shows."})
	mk("Not in a folder")
	return a, gh
}

func (a *app) caseState(t *testing.T, n int) (api.Case, api.CaseCode) {
	t.Helper()
	var c api.Case
	var code api.CaseCode
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", n), nil, &c)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/code", n), nil, &code)
	return c, code
}

func TestCodeSteps(t *testing.T) {
	a, gh := codeApp(t)

	// With no folders, the sync reads no code: no case has a test yet.
	a.sync(t)
	if c, _ := a.caseState(t, 1); c.Automation != "manual" {
		t.Fatalf("with no folders CHK-1 must stay manual: %+v", c.Automation)
	}

	// The settings: bad folders are refused.
	a.must(422, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"../etc"}}, nil)
	a.must(422, "PATCH", "/api/projects/CHK", api.ProjectUpdate{GherkinDirs: &[]string{"tests/*"}}, nil)
	a.must(422, "PATCH", "/api/projects/CHK", api.ProjectUpdate{CodeBranch: ptr("bad branch")}, nil)
	var p api.Project
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{" /e2e/ ", "e2e", ""}, GherkinDirs: &[]string{"features"}}, &p)
	if !slices.Equal(p.PlaywrightDirs, []string{"e2e"}) || !slices.Equal(p.GherkinDirs, []string{"features"}) || !p.ComparePlaywright || !p.CompareGherkin {
		t.Fatalf("the settings: %+v", p)
	}

	// The sync finds the tags in the folders. It makes no model call and no proposal.
	calls := a.ai.calls
	msgs := a.sync(t)
	if a.ai.calls != calls || len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("the code sync must not ask the AI: %d calls, %+v", a.ai.calls-calls, a.inbox(t, "CHK", "").Items)
	}
	if !slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "3 cases are automated now") }) {
		t.Fatalf("sync messages: %v", msgs)
	}
	// CHK-1: the step names follow the actions (case, quotes and the end do not count).
	c, code := a.caseState(t, 1)
	if c.Automation != "automated" || c.SyncState != "in_sync" || c.CodeCompare != "same" || code.Kind != "playwright" || code.Compare != "same" ||
		code.File != "e2e/pay.spec.ts" || *code.Line != 3 || code.Title != "pays with a saved card" || len(code.Rows) != 2 || !code.Rows[1].Same {
		t.Fatalf("CHK-1: %s %s / %+v", c.Automation, c.SyncState, code)
	}
	// CHK-2: a manual case is automated by the tag in its test. Its step name is other words.
	c, code = a.caseState(t, 2)
	if c.Automation != "automated" || c.SyncState != "drifted" || code.Compare != "differs" || code.Rows[0].Same {
		t.Fatalf("CHK-2: %s %s / %+v", c.Automation, c.SyncState, code)
	}
	// CHK-3: a Gherkin scenario. The Background is the first step; Then and
	// And are the expected result of the step before.
	c, code = a.caseState(t, 3)
	if code.Kind != "gherkin" || code.Compare != "same" || code.File != "features/Pay & go.feature" || *code.Line != 8 ||
		!strings.Contains(code.Code, "Background:") || !strings.Contains(code.URL, "/blob/HEAD/features/Pay%20&%20go.feature#L8") {
		t.Fatalf("CHK-3: %+v", code)
	}
	// The case list has the result of the compare, for the mark of each case.
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases", nil, &list)
	marks := map[int]string{}
	for _, it := range list.Cases {
		marks[it.Number] = it.CodeCompare
	}
	if marks[1] != "same" || marks[2] != "differs" || marks[3] != "same" || marks[4] != "" {
		t.Fatalf("the compare in the case list: %v", marks)
	}
	// CHK-4: its tag is outside the folders.
	if c, _ = a.caseState(t, 4); c.Automation != "manual" {
		t.Fatalf("a tag outside the folders must not link: %s", c.Automation)
	}

	// A second sync with no change reads no file again: the copy has the same hash.
	reads := gh.blobReads
	a.sync(t)
	if gh.blobReads != reads {
		t.Fatalf("a sync with no change read %d files again", gh.blobReads-reads)
	}

	// The case changes: the compare runs again with no sync.
	c, _ = a.caseState(t, 1)
	edit := c.CaseContent
	edit.Steps[0].Action = "Open the basket."
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	if c.SyncState != "drifted" {
		t.Fatalf("after the case changed: %s", c.SyncState)
	}
	// The case uses a shared step for its first step: the lines of the shared
	// step are compared. A change of the shared step changes the compare.
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Cart", Steps: []api.SharedLine{{Action: "Open the cart"}}}}, &sh)
	c, _ = a.caseState(t, 1)
	edit = c.CaseContent
	edit.Steps[0] = api.Step{Kind: api.StepShared, SharedNumber: &sh.Number}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	if c.SyncState != "in_sync" {
		t.Fatalf("with the shared step: %s", c.SyncState)
	}
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: sh.Version, SharedContent: api.SharedContent{
		Title: "Cart", Steps: []api.SharedLine{{Action: "Open the basket"}}}}, nil)
	if c, _ = a.caseState(t, 1); c.SyncState != "drifted" {
		t.Fatalf("after the shared step changed: %s", c.SyncState)
	}

	// The switch of a kind: off, the case shows no compare and is not drifted.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{ComparePlaywright: ptr(false)}, nil)
	if c, code = a.caseState(t, 1); c.SyncState != "in_sync" || code.Compare != "off" {
		t.Fatalf("compare off: %s %s", c.SyncState, code.Compare)
	}
	// The steps still show side by side, with no row marked as the same.
	if len(code.Rows) != 2 || code.Rows[1].Code == nil || slices.ContainsFunc(code.Rows, func(r api.CodeRow) bool { return r.Same }) {
		t.Fatalf("the rows with the compare off: %+v", code.Rows)
	}
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{ComparePlaywright: ptr(true)}, nil)
	if c, _ = a.caseState(t, 1); c.SyncState != "drifted" {
		t.Fatalf("compare on again: %s", c.SyncState)
	}

	// The code changes to follow the case again.
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'Open the cart'", "'Open the basket'", 1))
	a.sync(t)
	if c, _ = a.caseState(t, 1); c.SyncState != "in_sync" {
		t.Fatalf("after the code changed: %s", c.SyncState)
	}

	// The Gherkin switch: off for Gherkin, on for Playwright.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{CompareGherkin: ptr(false)}, nil)
	if _, code = a.caseState(t, 3); code.Compare != "off" {
		t.Fatalf("Gherkin compare off: %s", code.Compare)
	}

	// The tag of CHK-3 is in a second scenario: a warning, and the first test
	// stays. Tags for data rows (@CHK-2:1, @CHK-2:2) are no warning.
	gh.set("features/Pay & go.feature", strings.Replace(payFeature, "  Scenario: No tag", "  @CHK-3\n  Scenario: No tag", 1))
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-1:1' }, () => {})\ntest('row 2', { tag: '@CHK-1:2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 3); !strings.Contains(code.Warning, "is in 2 tests") || *code.Line != 8 {
		t.Fatalf("the warning: %+v", code)
	}
	gh.set("e2e/rows.spec.ts", "")
	gh.set("e2e/pay.spec.ts", "")
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-2:1' }, () => {})\ntest('row 2', { tag: '@CHK-2:2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 2); code.Warning != "" || code.File != "e2e/rows.spec.ts" {
		t.Fatalf("tags for data rows: %+v", code)
	}
	// A test with a row tag and the tag of the whole case is a test for the whole case.
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: ['@CHK-2:1', '@CHK-2'] }, () => {})\ntest('row 2', { tag: '@CHK-2:2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 2); !strings.Contains(code.Warning, "is in 2 tests") {
		t.Fatalf("a test for the whole case and a test for a row: %+v", code)
	}
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-2:1' }, () => {})\ntest('row 2', { tag: '@CHK-2:2' }, () => {})\n")
	a.sync(t)

	// A test that the sync cannot find: "the test is gone" waits for a person,
	// and the case shows it.
	if _, code = a.caseState(t, 1); code.Compare != "gone" {
		t.Fatalf("CHK-1 after its file was removed: %s", code.Compare)
	}
	if in := a.inbox(t, "CHK", ""); !slices.ContainsFunc(in.Items, func(s api.Suggestion) bool { return s.AcceptLabel == "Mark manual" }) {
		t.Fatalf("'the test is gone' must wait: %+v", in.Items)
	}
	a.must(409, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil) // no code to update from
	// A change of the case or of its shared step does not hide that the test is gone.
	c, _ = a.caseState(t, 1)
	edit = c.CaseContent
	edit.Title = "Pay with a saved card, again"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	var shNow api.SharedStep
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), nil, &shNow)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: shNow.Version, SharedContent: api.SharedContent{
		Title: "Cart", Steps: []api.SharedLine{{Action: "Open the cart"}}}}, nil)
	if c, code = a.caseState(t, 1); c.SyncState != "drifted" || code.Compare != "gone" {
		t.Fatalf("a gone test after a save: %s %s", c.SyncState, code.Compare)
	}

	// The branch: testgem reads the files of that branch.
	gh.mu.Lock()
	gh.branches = map[string]map[string]string{"release/2.0": {"e2e/pay.spec.ts": stepsSpec, "features/Pay & go.feature": payFeature}}
	gh.mu.Unlock()
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{CodeBranch: ptr("release/2.0")}, nil)
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare == "gone" || !strings.Contains(code.URL, "/blob/release/2.0/e2e/pay.spec.ts") {
		t.Fatalf("on the branch: %+v", code)
	}
	// A branch that is not there: a message, and no test is gone.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{CodeBranch: ptr("nope")}, nil)
	waiting := len(a.inbox(t, "CHK", "").Items)
	msgs = a.sync(t)
	if !slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "cannot find the branch nope") }) || len(a.inbox(t, "CHK", "").Items) != waiting {
		t.Fatalf("a wrong branch: %v", msgs)
	}

	// A lead of the project only cannot change where testgem reads code.
	lead, leadID := a.member(t, "Lou", api.RoleTester)
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "all", Members: []api.ProjectMemberSet{{UserID: leadID, Role: api.RoleLead}}}, nil)
	lead.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{GherkinDirs: &[]string{"x"}}, nil)
	lead.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{CompareGherkin: ptr(true)}, nil)
}

// A Playwright report and the sync choose the same test of a case: the test
// in the file that the case has now. So the link does not change at each
// report or sync.
func TestReportKeepsTheLinkOfTheSync(t *testing.T) {
	a, gh := codeApp(t)
	// A report links CHK-1 to its test in e2e/pay.spec.ts. No folders are set yet.
	a.mustReport(t, "CHK", "gh-1",
		api.PlaywrightTest{Title: "pays with a saved card", File: "e2e/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "passed"})
	// A second test with the tag, in a file that comes first by name.
	gh.set("e2e/other.spec.ts", "test('pays again', { tag: '@CHK-1' }, async () => {})\n")
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	if _, code := a.caseState(t, 1); code.File != "e2e/pay.spec.ts" || !strings.Contains(code.Warning, "is in 2 tests") {
		t.Fatalf("the sync must keep the file of the case: %+v", code)
	}
	// The report names both tests.
	a.mustReport(t, "CHK", "gh-2",
		api.PlaywrightTest{Title: "pays again", File: "e2e/other.spec.ts", Line: 1, Tags: []string{"@CHK-1"}, Status: "passed"},
		api.PlaywrightTest{Title: "pays with a saved card", File: "e2e/pay.spec.ts", Line: 3, Tags: []string{"@CHK-1"}, Status: "passed"})
	if _, code := a.caseState(t, 1); code.File != "e2e/pay.spec.ts" {
		t.Fatalf("the report changed the link: %+v", code)
	}
	a.sync(t)
	if _, code := a.caseState(t, 1); code.File != "e2e/pay.spec.ts" {
		t.Fatalf("the sync changed the link: %+v", code)
	}
	// With no test in the file of the case, the first by file and line.
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'@CHK-1'", "'@CHK-7'", 1))
	gh.set("e2e/zzz.spec.ts", "test('pays last', { tag: '@CHK-1' }, async () => {})\n")
	a.sync(t)
	if _, code := a.caseState(t, 1); code.File != "e2e/other.spec.ts" {
		t.Fatalf("the first by name: %+v", code)
	}
}

// A viewer gets no secret test data value in the step names of the code.
func TestCodeRowsHideSecrets(t *testing.T) {
	a, gh := codeApp(t)
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'Type the code'", "'Type the code 7421'", 1))
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	edit := c.CaseContent
	edit.Params = []api.Param{{Key: "code", Type: api.ParamSecret}}
	edit.Rows = []api.DataRow{{Values: map[string]string{"code": "7421"}}}
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	a.sync(t)
	viewer, _ := a.member(t, "Vic", api.RoleViewer)
	var code api.CaseCode
	viewer.must(200, "GET", "/api/projects/CHK/cases/2/code", nil, &code)
	if len(code.Rows) != 1 || strings.Contains(code.Rows[0].Code.Action, "7421") || strings.Contains(code.Code, "7421") {
		t.Fatalf("a viewer must not get the secret: %+v", code)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/2/code", nil, &code)
	if !strings.Contains(code.Rows[0].Code.Action, "7421") {
		t.Fatalf("an admin gets the code as it is: %+v", code.Rows)
	}
}

// With no folders and no linked test, the sync does not read the code.
func TestCodeSyncWithNothingToRead(t *testing.T) {
	a, gh := codeApp(t)
	msgs := a.sync(t)
	if gh.treeReads != 0 || slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "code") }) {
		t.Fatalf("a sync with nothing to read: %d file lists, %v", gh.treeReads, msgs)
	}
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	if gh.treeReads != 1 {
		t.Fatalf("with a folder the sync reads the list of files: %d", gh.treeReads)
	}
}

// A list of files that GitHub cut: no test is gone, and no link moves.
func TestCodeSyncWithACutFileList(t *testing.T) {
	a, gh := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	gh.mu.Lock()
	gh.truncated = true
	delete(gh.files, "e2e/pay.spec.ts")
	gh.mu.Unlock()
	msgs := a.sync(t)
	_, code := a.caseState(t, 1)
	if len(a.inbox(t, "CHK", "").Items) != 0 || code.File != "e2e/pay.spec.ts" || code.Compare == "gone" ||
		!slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "too big for one list of files") }) {
		t.Fatalf("a cut list of files: %+v, %s, %v", a.inbox(t, "CHK", "").Items, code.File, msgs)
	}
}

// "Update the case from the code": the AI finds nothing to change, or the
// case follows its code before the task runs.
func TestCodeUpdateWithNothingToDo(t *testing.T) {
	a, gh := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	// The fake AI says "no change" when the text has "no real change".
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'Type the code'", "'Type the code' /* no real change */", 1))
	a.sync(t)
	a.must(202, "POST", "/api/projects/CHK/cases/2/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	if n := a.count(t, `select count(*) from ai_jobs where kind = 'drift_case' and status = 'failed' and error like '%found nothing to change%'`); n != 1 {
		t.Fatalf("the task must fail with the reason: %d", n)
	}
	if len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("no proposal: %+v", a.inbox(t, "CHK", "").Items)
	}

	// The proposal waits. A person changes the case to follow the code: the
	// proposal is out of date, and its new task makes no model call.
	gh.set("e2e/pay.spec.ts", stepsSpec)
	a.sync(t)
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"drift": {Mode: "ask"}}}, nil)
	a.must(202, "POST", "/api/projects/CHK/cases/2/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 1 || in.Items[0].Type != "update" {
		t.Fatalf("the proposal must wait: %+v", in.Items)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	edit := c.CaseContent
	edit.Steps = []api.Step{{Kind: api.StepInline, Action: "Type the code."}}
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	if c.CodeCompare != "same" {
		t.Fatalf("the case follows the code now: %s", c.CodeCompare)
	}
	calls := a.ai.calls
	a.srv.WorkAll(ctx)
	if a.ai.calls != calls || len(a.inbox(t, "CHK", "").Items) != 0 ||
		a.count(t, `select count(*) from ai_jobs where kind = 'drift_case' and status = 'failed'`) != 1 {
		t.Fatalf("after the case follows the code: %d model calls, %+v", a.ai.calls-calls, a.inbox(t, "CHK", "").Items)
	}
}

// The fixes of the code review of 2026-12-01.
func TestCodeReviewFixes(t *testing.T) {
	a, gh := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	if c, _ := a.caseState(t, 1); c.CodeCompare != "same" {
		t.Fatalf("CHK-1 must follow its code first: %s", c.CodeCompare)
	}

	// A rejected "the test is gone" does not leave the green mark on a gone test.
	gh.set("e2e/pay.spec.ts", "")
	a.sync(t)
	for _, it := range a.inbox(t, "CHK", "").Items {
		a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", it.ID), nil, nil)
	}
	a.sync(t)
	if c, code := a.caseState(t, 1); c.CodeCompare != "gone" || c.SyncState != "drifted" || code.Compare != "gone" {
		t.Fatalf("a gone test after a rejected notice: %s %s", c.CodeCompare, c.SyncState)
	}

	// A case that was read before the compare existed (a code hash, no
	// compare result) counts as read: a missing file is gone, not a setup fault.
	gh.set("e2e/pay.spec.ts", stepsSpec)
	a.sync(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{}}, nil)
	if _, err := a.pool.Exec(ctx, `update test_cases set code_compare = '' where number in (1, 2)`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(ctx, `delete from ai_suggestions`); err != nil {
		t.Fatal(err)
	}
	gh.set("e2e/pay.spec.ts", "")
	msgs := a.sync(t)
	if n := len(a.inbox(t, "CHK", "").Items); n != 2 || slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "found none of the") }) {
		t.Fatalf("after the upgrade a deleted file is gone: %d proposals, %v", n, msgs)
	}

	// A manual case (the person accepted "the test is gone") still holds old
	// code. "Update from the code" is refused for it.
	for _, it := range a.inbox(t, "CHK", "").Items {
		a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
	}
	if c, _ := a.caseState(t, 2); c.Automation != "manual" {
		t.Fatalf("CHK-2 must be manual: %s", c.Automation)
	}
	a.must(409, "POST", "/api/projects/CHK/cases/2/code-update", nil, nil)

	// A Playwright report that names a .feature file (playwright-bdd) keeps the kind Gherkin.
	a.mustReport(t, "CHK", "bdd-1",
		api.PlaywrightTest{Title: "Pay with a gift card", File: "features/Pay & go.feature", Line: 8, Tags: []string{"@CHK-3"}, Status: "passed"})
	if _, code := a.caseState(t, 3); code.Kind != "gherkin" {
		t.Fatalf("the kind of a reported .feature file: %q", code.Kind)
	}

	// A waiting "Update from the code" stops when the sync finds the test gone first.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}, GherkinDirs: &[]string{"features"}}, nil)
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'Open the cart'", "'Open the basket'", 1))
	a.sync(t)
	if c, _ := a.caseState(t, 1); c.CodeCompare != "differs" {
		t.Fatalf("CHK-1 must differ: %s", c.CodeCompare)
	}
	a.must(202, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	gh.set("e2e/pay.spec.ts", "")
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil) // no work yet
	calls := a.ai.calls
	a.srv.WorkAll(ctx)
	if a.ai.calls != calls || a.count(t, `select count(*) from ai_jobs where kind = 'drift_case' and status = 'failed' and error like '%no test of this case%'`) != 1 {
		t.Fatalf("the task for a gone test: %d model calls", a.ai.calls-calls)
	}
}

// "Update from the code" for a case with a shared step: the model sees the
// lines of the shared step and how many step names it counts as.
func TestCodeUpdateWithASharedStep(t *testing.T) {
	a, gh := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "    await test.step('Select \"Pay now\"', async () => {})",
		"    await test.step('Select \"Pay now\"', async () => {})\n    await test.step('Confirm', async () => {})", 1))
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Cart and pay", Steps: []api.SharedLine{{Action: "Open the cart"}, {Action: "Select 'Pay now'"}}}}, &sh)
	c, _ := a.caseState(t, 1)
	edit := c.CaseContent
	edit.Steps = []api.Step{{Kind: api.StepShared, SharedNumber: &sh.Number}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	a.sync(t)
	if c, _ = a.caseState(t, 1); c.CodeCompare != "differs" {
		t.Fatalf("2 shared lines and 3 step names must differ: %s", c.CodeCompare)
	}
	a.must(202, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "[shared step 1: Cart and pay] (it counts as 2 step names, its lines: \"Open the cart\"; \"Select 'Pay now'\";") ||
		!strings.Contains(sent, "A shared step of the case counts as all its lines") {
		t.Fatalf("the text for the model:\n%s", sent)
	}
}
