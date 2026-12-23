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
// case) and for CHK-2 (a manual case, linked by its tag only). CHK-1 has the
// tag in upper case (@CHK-TC1), CHK-2 in lower case (@chk-tc2). Both link.
const stepsSpec = `import { test } from '@playwright/test'

test(
  'pays with a saved card',
  { tag: ['@smoke', '@CHK-TC1'] },
  async ({ page }) => {
    await test.step('Open the cart', async () => {})
    await test.step('Select "Pay now"', async () => {})
  },
)

test('adds a coupon', { tag: '@chk-tc2' }, async ({ page }) => {
  await test.step('Type the code', async () => {})
})
`

const payFeature = `@area:checkout
Feature: Pay

  Background:
    Given the shopper logs in

  @CHK-TC3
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
		"e2e/helpers/util.ts":       "export const x = 1 // @CHK-TC9 is not at a test\n",
		"features/Pay & go.feature": payFeature,
		"src/app.ts":                "test('not in a test folder', { tag: '@CHK-TC4' }, () => {})\n",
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
		content := api.CaseContent{Title: title, Steps: steps, Preconditions: []api.Precondition{}}
		if title == "Pay with a gift card" {
			// The Background of its scenario is a precondition, not a step.
			content.Preconditions = []api.Precondition{{Text: "The shopper logs in.", Steps: []api.Step{}}}
		}
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: content}, nil)
	}
	mk("Pay with a saved card", api.Step{Kind: api.StepInline, Action: "Open the cart."}, api.Step{Kind: api.StepInline, Action: "Select 'Pay now'.", Expected: "The order is confirmed."})
	mk("Add a coupon", api.Step{Kind: api.StepInline, Action: "Type the coupon code."})
	mk("Pay with a gift card",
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

// proposals gives the items that wait in the AI inbox, with no warnings about
// changed tests ("review").
func (a *app) proposals(t *testing.T) []api.Suggestion {
	t.Helper()
	out := []api.Suggestion{}
	for _, it := range a.inbox(t, "CHK", "").Items {
		if it.Type != "review" {
			out = append(out, it)
		}
	}
	return out
}

// reviews gives the warnings about changed tests that wait in the AI inbox.
func (a *app) reviews(t *testing.T) []api.Suggestion {
	t.Helper()
	out := []api.Suggestion{}
	for _, it := range a.inbox(t, "CHK", "").Items {
		if it.Type == "review" {
			out = append(out, it)
		}
	}
	return out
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

	// The sync finds the tags in the folders. A test with the words of its
	// case follows it with no model call (CHK-1, CHK-3). The AI reads only
	// the test with other words (CHK-2). It makes no proposal that changes a case.
	calls := a.ai.calls
	msgs := a.sync(t)
	if a.ai.calls != calls+1 || len(a.proposals(t)) != 0 {
		t.Fatalf("the code sync must ask the AI for CHK-2 only: %d calls, %+v", a.ai.calls-calls, a.inbox(t, "CHK", "").Items)
	}
	if !slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "3 cases are automated now") }) {
		t.Fatalf("sync messages: %v", msgs)
	}
	// CHK-1: the step names follow the actions (case, quotes and the end do not count).
	c, code := a.caseState(t, 1)
	if c.Automation != "automated" || c.SyncState != "in_sync" || c.CodeCompare != "same" || code.Kind != "playwright" || code.Compare != "same" ||
		code.File != "e2e/pay.spec.ts" || *code.Line != 3 || code.Title != "pays with a saved card" || len(code.Steps) != 2 ||
		len(code.StepDiffs) != 0 || len(code.PreDiffs) != 0 || code.SameRows != 2 {
		t.Fatalf("CHK-1: %s %s / %+v", c.Automation, c.SyncState, code)
	}
	if code.CheckedHow != "words" || code.ApprovedCode != code.Code || len(code.Findings) != 0 {
		t.Fatalf("CHK-1 is approved by its words: %+v", code)
	}
	// CHK-2: a manual case is automated by the tag in its test. Its step name
	// is other words: the AI read it, and (in this test) said that the test
	// does not follow the case. A warning waits for a person.
	c, code = a.caseState(t, 2)
	if code.CheckedHow != "ai" || len(code.Findings) != 1 || code.Findings[0].Kind != "ai" || code.ApprovedCode != "" || len(a.reviews(t)) != 1 {
		t.Fatalf("CHK-2 waits for a person: %+v / %+v", code, a.reviews(t))
	}
	if c.Automation != "automated" || c.SyncState != "drifted" || code.Compare != "differs" || len(code.StepDiffs) != 1 ||
		code.StepDiffs[0].Case.Action != "Type the coupon code." || code.StepDiffs[0].Code.Action != "Type the code" || code.StepDiffs[0].Place != 1 {
		t.Fatalf("CHK-2: %s %s / %+v", c.Automation, c.SyncState, code)
	}
	// CHK-3: a Gherkin scenario. The Background matches the precondition;
	// Then and And are the expected result of the step before.
	c, code = a.caseState(t, 3)
	if code.Kind != "gherkin" || code.Compare != "same" || code.File != "features/Pay & go.feature" || *code.Line != 8 ||
		!slices.Equal(code.Background, []string{"Given the shopper logs in"}) || len(code.Steps) != 2 || code.SameRows != 3 ||
		!slices.Equal(code.Steps[1].Lines, []string{"And the shopper pays with a gift card", "Then the order is confirmed", "And the balance shows"}) ||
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
	// The words differ now: the check waits for the AI, and the case is not green.
	if _, code = a.caseState(t, 1); c.SyncState != "in_sync" || c.CodeCompare != "waiting" || code.Compare != "waiting" || code.Wait != "ai" {
		t.Fatalf("after the case changed, before the AI: %s %s %+v", c.SyncState, c.CodeCompare, code)
	}
	a.srv.WorkAll(ctx)
	if c, _ = a.caseState(t, 1); c.SyncState != "drifted" {
		t.Fatalf("after the case changed: %s", c.SyncState)
	}
	// The case uses a shared step for its first step: the title of the shared
	// step is compared, not its lines. The test calls it as one step.
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Open the cart", Steps: []api.SharedLine{{Action: "Go to {base_url}/cart"}, {Action: "Wait for the items", Expected: "The items show."}}}}, &sh)
	c, _ = a.caseState(t, 1)
	edit = c.CaseContent
	edit.Steps[0] = api.Step{Kind: api.StepShared, SharedNumber: &sh.Number}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	if c.SyncState != "in_sync" {
		t.Fatalf("a shared step with the title of the step name: %s", c.SyncState)
	}
	// Other lines with the same title: still the same.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: sh.Version, SharedContent: api.SharedContent{
		Title: "Open the cart", Steps: []api.SharedLine{{Action: "Open the basket"}}}}, &sh)
	if c, _ = a.caseState(t, 1); c.SyncState != "in_sync" {
		t.Fatalf("after the lines of the shared step changed: %s", c.SyncState)
	}
	// Another title: the compare runs again, and the row of the case names the shared step.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: sh.Version, SharedContent: api.SharedContent{
		Title: "Open the basket", Steps: []api.SharedLine{{Action: "Open the basket"}}}}, nil)
	a.srv.WorkAll(ctx)
	c, code = a.caseState(t, 1)
	if c.SyncState != "drifted" || len(code.StepDiffs) != 1 || code.StepDiffs[0].Case == nil ||
		code.StepDiffs[0].Case.Action != "Open the basket" || code.StepDiffs[0].Case.SharedNumber != sh.Number {
		t.Fatalf("after the title of the shared step changed: %s %+v", c.SyncState, code.StepDiffs)
	}

	// The switch of a kind: off, the case shows no compare and is not drifted.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{ComparePlaywright: ptr(false)}, nil)
	if c, code = a.caseState(t, 1); c.SyncState != "in_sync" || code.Compare != "off" {
		t.Fatalf("compare off: %s %s", c.SyncState, code.Compare)
	}
	// The steps of the code still show, with no differences.
	if len(code.Steps) != 2 || len(code.StepDiffs) != 0 || code.SameRows != 0 {
		t.Fatalf("the steps with the compare off: %+v", code)
	}
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{ComparePlaywright: ptr(true)}, nil)
	a.srv.WorkAll(ctx)
	if c, _ = a.caseState(t, 1); c.SyncState != "drifted" {
		t.Fatalf("compare on again: %s", c.SyncState)
	}

	// The code changes to follow the case again. The words are the same now,
	// but the code of a Playwright test changed, so the AI reads it (the fake
	// AI says "follows" for a test with "same meaning" in it).
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'Open the cart'", "'Open the basket' /* same meaning */", 1))
	calls = a.ai.calls
	a.sync(t)
	if c, code = a.caseState(t, 1); c.SyncState != "in_sync" || code.Compare != "same" || code.CheckedHow != "ai" || a.ai.calls != calls+1 ||
		code.ApprovedCode != code.Code || len(a.reviews(t)) != 1 {
		t.Fatalf("after the code changed: %s %+v, %d calls, %+v", c.SyncState, code, a.ai.calls-calls, a.reviews(t))
	}

	// The Gherkin switch: off for Gherkin, on for Playwright.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{CompareGherkin: ptr(false)}, nil)
	if _, code = a.caseState(t, 3); code.Compare != "off" {
		t.Fatalf("Gherkin compare off: %s", code.Compare)
	}

	// The tag of CHK-3 is in a second scenario: the case has two tests, with
	// no warning. The first one shows first.
	gh.set("features/Pay & go.feature", strings.Replace(payFeature, "  Scenario: No tag", "  @CHK-TC3\n  Scenario: No tag", 1))
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-TC1-1' }, () => {})\ntest('row 2', { tag: '@CHK-TC1-2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 3); code.Warning != "" || len(code.Tests) != 2 || *code.Line != 8 || *code.Tests[1].Line != 15 {
		t.Fatalf("a tag in two scenarios: %+v", code)
	}
	gh.set("e2e/rows.spec.ts", "")
	gh.set("e2e/pay.spec.ts", "")
	// CHK-2 gets two data rows: the numbers 1 and 2.
	c2 := a.getCase(t, 2)
	c2.Params = []api.Param{{Key: "card", Type: api.ParamText}}
	c2.Rows = []api.DataRow{{Values: map[string]string{"card": "Visa"}}, {Values: map[string]string{"card": "Amex"}}}
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c2.Version, CaseContent: c2.CaseContent}, nil)
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-TC2-1' }, () => {})\ntest('row 2', { tag: '@CHK-TC2-2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 2); code.Warning != "" || code.File != "e2e/rows.spec.ts" {
		t.Fatalf("tags for data rows: %+v", code)
	}
	// A test with a row tag and the tag of the whole case is a test for its row: no warning.
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: ['@CHK-TC2-1', '@CHK-TC2'] }, () => {})\ntest('row 2', { tag: '@CHK-TC2-2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 2); code.Warning != "" {
		t.Fatalf("a row tag wins over the tag of the case: %+v", code)
	}
	// A test with only the tag of the whole case and a test for a row: two
	// tests for the case, with no warning.
	gh.set("e2e/rows.spec.ts", "test('all rows', { tag: '@CHK-TC2' }, () => {})\ntest('row 2', { tag: '@CHK-TC2-2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 2); code.Warning != "" || len(code.Tests) != 2 || !code.Tests[0].AllRows || !slices.Equal(code.Tests[1].Rows, []int{2}) {
		t.Fatalf("a test for the whole case and a test for a row: %+v", code)
	}
	// A row that the case does not have, and an old form: warnings that name the tag.
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-TC2-1' }, () => {})\ntest('row 7', { tag: '@CHK-TC2-7' }, () => {})\ntest('old', { tag: '@CHK-TC2:2' }, () => {})\n")
	a.sync(t)
	if _, code = a.caseState(t, 2); code.Warning != "The tag @CHK-TC2-7 names a data row that CHK-TC2 does not have. (e2e/rows.spec.ts:2) Old tag form @CHK-TC2:2. Write @CHK-TC2-2, the ID of the row at place 2 now. (e2e/rows.spec.ts:3)" {
		t.Fatalf("the warnings of a missing row and an old form: %q", code.Warning)
	}
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-TC2-1' }, () => {})\ntest('row 2', { tag: '@CHK-TC2-2' }, () => {})\n")
	a.sync(t)

	// A test that the sync cannot find: "the test is gone" waits for a person,
	// and the case shows it.
	if _, code = a.caseState(t, 1); code.Compare != "gone" {
		t.Fatalf("CHK-1 after its file was removed: %s", code.Compare)
	}
	if in := a.inbox(t, "CHK", ""); !slices.ContainsFunc(in.Items, func(s api.Suggestion) bool { return s.AcceptLabel == "Mark manual" }) ||
		slices.ContainsFunc(in.Items, func(s api.Suggestion) bool { return s.Type == "review" && *s.CaseNumber == 1 }) {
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

// A report and the sync link each test with the tag of a case: the case has
// one test for each, with no copy when both name the same test.
func TestReportAndSyncLinkEachTest(t *testing.T) {
	a, gh := codeApp(t)
	files := func() []string {
		t.Helper()
		_, code := a.caseState(t, 1)
		out := []string{}
		for _, ct := range code.Tests {
			out = append(out, ct.File)
		}
		return out
	}
	// A report links CHK-1 to its test in e2e/pay.spec.ts. No folders are set yet.
	a.mustReport(t, "CHK", "gh-1",
		api.PlaywrightTest{Title: "pays with a saved card", File: "e2e/pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"})
	if got := files(); !slices.Equal(got, []string{"e2e/pay.spec.ts"}) {
		t.Fatalf("the report: %v", got)
	}
	// A second test with the tag, in a file that comes first by name.
	gh.set("e2e/other.spec.ts", "test('pays again', { tag: '@CHK-TC1' }, async () => {})\n")
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	if _, code := a.caseState(t, 1); !slices.Equal(files(), []string{"e2e/other.spec.ts", "e2e/pay.spec.ts"}) || code.Warning != "" {
		t.Fatalf("the sync links both tests: %+v", code)
	}
	// The report names both tests: no copy.
	a.mustReport(t, "CHK", "gh-2",
		api.PlaywrightTest{Title: "pays again", File: "e2e/other.spec.ts", Line: 1, Tags: []string{"@CHK-TC1"}, Status: "passed"},
		api.PlaywrightTest{Title: "pays with a saved card", File: "e2e/pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"})
	a.sync(t)
	if got := files(); !slices.Equal(got, []string{"e2e/other.spec.ts", "e2e/pay.spec.ts"}) {
		t.Fatalf("after the report and the sync: %v", got)
	}
	// The tag leaves e2e/pay.spec.ts, and a new test has it: testgem takes
	// it as the same test in another file, so it keeps its approved copy.
	// The file has a test of another case too: name the test of CHK-TC1.
	idIn := func(file string) int {
		return a.count(t, `select t.id from case_tests t join test_cases c on c.id = t.case_id
			where t.file = $1 and c.number = 1 and c.project_id = (select id from projects where key = 'CHK')`, file)
	}
	before := idIn("e2e/pay.spec.ts")
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'@CHK-TC1'", "'@CHK-TC7'", 1))
	gh.set("e2e/zzz.spec.ts", "test('pays last', { tag: '@CHK-TC1' }, async () => {})\n")
	a.sync(t)
	if got := files(); !slices.Equal(got, []string{"e2e/other.spec.ts", "e2e/zzz.spec.ts"}) || idIn("e2e/zzz.spec.ts") != before {
		t.Fatalf("a test that moved: %v", got)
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
	if len(code.StepDiffs) != 1 || strings.Contains(code.StepDiffs[0].Code.Action, "7421") || strings.Contains(code.Steps[0].Action, "7421") ||
		strings.Contains(code.Code, "7421") {
		t.Fatalf("a viewer must not get the secret: %+v", code)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/2/code", nil, &code)
	if !strings.Contains(code.StepDiffs[0].Code.Action, "7421") || !strings.Contains(code.Steps[0].Action, "7421") {
		t.Fatalf("an admin gets the code as it is: %+v", code)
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

// A test whose row tag names a row that the case does not have links no case:
// it reports for no row, so the case does not become automated. A test that
// the sync cannot find says so with the reason of the tag that links nothing.
func TestCodeTagsThatLinkNothing(t *testing.T) {
	a, gh := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	gh.set("e2e/refund.spec.ts", "test('refund row 3', { tag: '@CHK-TC4-3' }, () => {})\n")
	a.sync(t)
	c, code := a.caseState(t, 4)
	if c.Automation != "manual" || code.File != "" || code.Warning != "The tag @CHK-TC4-3 names a data row that CHK-TC4 does not have. (e2e/refund.spec.ts:1)" {
		t.Fatalf("a tag of a row that is not there must link nothing: %s, %+v", c.Automation, code)
	}

	// The case is linked, then its test gets an old tag and a new title: the
	// test is gone, and the message says what to write.
	gh.set("e2e/refund.spec.ts", "test('refund', { tag: '@CHK-TC4' }, () => {})\n")
	a.sync(t)
	if c, _ = a.caseState(t, 4); c.Automation != "automated" {
		t.Fatalf("CHK-4 with its tag: %s", c.Automation)
	}
	gh.set("e2e/refund.spec.ts", "test('refund again', { tag: '@CHK-4' }, () => {})\n")
	a.sync(t)
	in := a.inbox(t, "CHK", "")
	i := slices.IndexFunc(in.Items, func(s api.Suggestion) bool { return s.Title == "The test of CHK-TC4 is not in the code any more" })
	if i < 0 || !strings.Contains(in.Items[i].Why, "Old tag form @CHK-4. Write @CHK-TC4. (e2e/refund.spec.ts:1)") {
		t.Fatalf("the message of a test that is gone must name the old tag: %+v", in.Items)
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
	if len(a.proposals(t)) != 0 || code.File != "e2e/pay.spec.ts" || code.Compare == "gone" ||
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
	if len(a.proposals(t)) != 0 {
		t.Fatalf("no proposal: %+v", a.inbox(t, "CHK", "").Items)
	}

	// The proposal waits. A person changes the case to follow the code: the
	// proposal is out of date, and its new task makes no model call.
	gh.set("e2e/pay.spec.ts", stepsSpec)
	a.sync(t)
	a.must(202, "POST", "/api/projects/CHK/cases/2/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	// An update from the code always waits for a person: it has no auto-accept rule.
	if in := a.proposals(t); len(in) != 1 || in[0].Type != "update" {
		t.Fatalf("the proposal must wait: %+v", in)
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
	// The warning about the code of CHK-2 went away with its test.
	if len(a.reviews(t)) != 0 {
		t.Fatalf("a gone test has no warning about its code: %+v", a.reviews(t))
	}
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
		api.PlaywrightTest{Title: "Pay with a gift card", File: "features/Pay & go.feature", Line: 8, Tags: []string{"@CHK-TC3"}, Status: "passed"})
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

// "Update from the code" for a case with a shared step: the model sees that a
// shared step counts as one step name, its title, and does not get its lines.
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
		t.Fatalf("one shared step and 3 step names must differ: %s", c.CodeCompare)
	}
	a.must(202, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "1. [shared step 1: Cart and pay] (it counts as one step name: its title; to keep it, give one step with shared_number 1") ||
		!strings.Contains(sent, "A shared step of the case counts as one step name: its title.") ||
		strings.Contains(sent, "Select 'Pay now'") {
		t.Fatalf("the text for the model:\n%s", sent)
	}
}

// The Background of a Gherkin scenario is compared with the preconditions of
// the case and of its folders. A change of a folder, a move and a folder that
// is deleted compare again. "Update the case from the code" takes the own
// preconditions from the Background with no model call when the steps are the same.
func TestCodeBackground(t *testing.T) {
	a, gh := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{GherkinDirs: &[]string{"features"}}, nil)
	a.sync(t)
	// The state after the AI checked what waits. A scenario with the words
	// of its case follows it with no model call; for other words, the fake AI
	// says that the test does not follow the case.
	state := func() string {
		t.Helper()
		a.srv.WorkAll(ctx)
		_, code := a.caseState(t, 3)
		return code.Compare
	}
	if got := state(); got != "same" {
		t.Fatalf("the Background matches the precondition: %s", got)
	}
	// After the upgrade (migration 0029) a scenario is not read yet: a save
	// does not compare it, the update waits, and the next sync compares it.
	if _, err := a.pool.Exec(ctx, `update case_tests set kind = '', code_compare = '' where case_id = (select id from test_cases where number = 3)`); err != nil {
		t.Fatal(err)
	}
	c, _ := a.caseState(t, 3)
	c.Title += " again"
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	if got := state(); got != "" {
		t.Fatalf("a save must not compare a scenario that the sync did not read yet: %q", got)
	}
	a.must(409, "POST", "/api/projects/CHK/cases/3/code-update", nil, nil)
	a.sync(t)
	if got := state(); got != "same" {
		t.Fatalf("the sync compares the scenario again: %s", got)
	}

	// A folder precondition with no line in the Background: the case differs.
	var folder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase}, &folder)
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{FolderID: &folder.ID}, nil)
	if got := state(); got != "same" {
		t.Fatalf("a folder with no preconditions changes nothing: %s", got)
	}
	setFolderPreconds(a.client, 204, folder.ID, 0, []api.Precondition{{Text: "The cart has one item.", Steps: []api.Step{}}})
	a.srv.WorkAll(ctx)
	_, code := a.caseState(t, 3)
	if code.Compare != "differs" || len(code.PreDiffs) != 1 || code.PreDiffs[0].Folder != "Checkout" || code.PreDiffs[0].Code != nil ||
		code.PreDiffs[0].Case.Action != "The cart has one item." || code.SameRows != 3 {
		t.Fatalf("after the folder change: %+v", code)
	}
	// The update never changes a folder: with only this difference, it says
	// so at once, and makes no proposal.
	var refused struct{ Error string }
	a.must(409, "POST", "/api/projects/CHK/cases/3/code-update", nil, &refused)
	if !strings.Contains(refused.Error, `"The cart has one item." of the folder Checkout`) {
		t.Fatalf("the refusal must name the folder precondition: %q", refused.Error)
	}
	// The same when the case changes while the task waits: the task ends
	// with that reason, with no proposal and no model call.
	c, _ = a.caseState(t, 3)
	extra := append(append([]api.Precondition{}, c.Preconditions...), api.Precondition{Text: "An extra state.", Steps: []api.Step{}})
	in := c.CaseContent
	in.Preconditions = extra
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, &c)
	// While the check of the changed case waits for the AI, an update is refused.
	a.must(409, "POST", "/api/projects/CHK/cases/3/code-update", nil, &refused)
	if !strings.Contains(refused.Error, "waits for the AI") {
		t.Fatalf("an update while the check waits: %q", refused.Error)
	}
	a.srv.WorkAll(ctx)
	a.must(202, "POST", "/api/projects/CHK/cases/3/code-update", nil, nil)
	in = c.CaseContent
	in.Preconditions = extra[:len(extra)-1]
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	calls := a.ai.calls
	a.srv.WorkAll(ctx)
	// One call: the check of the case that changed again. The update task asks no model.
	if a.ai.calls != calls+1 {
		t.Fatalf("a folder difference only must not ask the AI for an update: %d calls", a.ai.calls-calls)
	}
	if n := a.count(t, `select count(*) from ai_jobs where kind = 'drift_case' and status = 'failed' and error like '%of the folder Checkout%'`); n != 1 {
		t.Fatalf("the task must fail with the folder reason: %d", n)
	}
	if n := a.count(t, `select count(*) from ai_suggestions where payload->>'ver_source' = 'code_drift'`); n != 0 {
		t.Fatalf("no proposal for a folder difference only: %d", n)
	}

	// The Background gets the line, in another order: the case follows the code.
	gh.set("features/Pay & go.feature", strings.Replace(payFeature, "    Given the shopper logs in\n",
		"    Given the cart has one item\n    And the shopper logs in\n", 1))
	a.sync(t)
	if got := state(); got != "same" {
		t.Fatalf("the Background in another order: %s", got)
	}

	// Out of the folder, the line of the Background has no precondition.
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{NoFolder: true}, nil)
	if got := state(); got != "differs" {
		t.Fatalf("after the move out of the folder: %s", got)
	}
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{FolderID: &folder.ID}, nil)
	if got := state(); got != "same" {
		t.Fatalf("after the move back: %s", got)
	}
	// A folder that moves into the folder gives its case the precondition of the folder, and a
	// move out takes it away.
	var inner api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Saved cards", Kind: api.FolderCase}, &inner)
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{FolderID: &inner.ID}, nil)
	if got := state(); got != "differs" {
		t.Fatalf("in a folder at the top: %s", got)
	}
	innerPath := fmt.Sprintf("/api/projects/CHK/folders/%d", inner.ID)
	a.must(204, "PATCH", innerPath, api.FolderUpdate{ParentID: &folder.ID}, nil)
	if got := state(); got != "same" {
		t.Fatalf("after its folder moved into the folder: %s", got)
	}
	a.must(204, "PATCH", innerPath, api.FolderUpdate{NoParent: true}, nil)
	if got := state(); got != "differs" {
		t.Fatalf("after its folder moved out of the folder: %s", got)
	}
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{FolderID: &folder.ID}, nil)
	a.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/folders/%d", folder.ID), nil, nil)
	if got := state(); got != "differs" {
		t.Fatalf("after the folder was deleted: %s", got)
	}

	// Only the preconditions differ: the update takes them from the
	// Background, and asks no model.
	calls = a.ai.calls
	a.must(202, "POST", "/api/projects/CHK/cases/3/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	if a.ai.calls != calls {
		t.Fatalf("an update of the preconditions only must not ask the AI: %d calls", a.ai.calls-calls)
	}
	var got *api.Suggestion
	for _, list := range []api.Inbox{a.inbox(t, "CHK", ""), a.inbox(t, "CHK", "done")} {
		for i := range list.Items {
			if list.Items[i].Kind == "drift" && list.Items[i].Type == "update" {
				got = &list.Items[i]
			}
		}
	}
	if got == nil {
		t.Fatal("no proposal to update the case from the code")
	}
	// An update from the code always waits for a person.
	if got.Status != "pending" || got.Type != "update" {
		t.Fatalf("the update from the code must wait: %+v", got)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", got.ID), nil, nil)
	c, code = a.caseState(t, 3)
	if len(c.Preconditions) != 2 || c.Preconditions[0].Text != "The cart has one item." || c.Preconditions[1].Text != "The shopper logs in." ||
		code.Compare != "same" || len(c.Steps) != 2 {
		t.Fatalf("after the accept: %+v / %s", c.Preconditions, code.Compare)
	}
}

// An own precondition with the words of a folder precondition repeats it. The
// compare and "Update the case from the code" match a line of the Background
// to the folder precondition first, so the update takes out the own one, and
// does not send the person to change the folder.
func TestCodeUpdateOwnPreconditionRepeatsFolder(t *testing.T) {
	a, _ := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{GherkinDirs: &[]string{"features"}}, nil)
	var folder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase}, &folder)
	setFolderPreconds(a.client, 204, folder.ID, 0, []api.Precondition{{Text: "The shopper logs in.", Steps: []api.Step{}}})
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{FolderID: &folder.ID}, nil)
	a.sync(t)
	_, code := a.caseState(t, 3)
	if code.Compare != "differs" || len(code.PreDiffs) != 1 || code.PreDiffs[0].Folder != "" || code.PreDiffs[0].Case.Action != "The shopper logs in." {
		t.Fatalf("the own precondition that repeats the folder one must be the difference: %+v", code.PreDiffs)
	}
	calls := a.ai.calls
	a.must(202, "POST", "/api/projects/CHK/cases/3/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	if a.ai.calls != calls {
		t.Fatalf("an update of the preconditions only must not ask the AI: %d calls", a.ai.calls-calls)
	}
	acceptDrift(t, a)
	c, code := a.caseState(t, 3)
	if len(c.Preconditions) != 0 || code.Compare != "same" {
		t.Fatalf("after the accept: %+v / %s", c.Preconditions, code.Compare)
	}
}

// A proposal stores the case with the numbers of its shared steps only, not
// their content: a shared step can have a secret default.
func TestCodeUpdateProposalHasNoSharedContent(t *testing.T) {
	a, _ := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{GherkinDirs: &[]string{"features"}}, nil)
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps:  []api.SharedLine{{Action: "Sign in with {password}."}},
		Params: []api.SharedParam{{Key: "password", Type: api.ParamSecret, Default: "hunter2-long"}}}}, &sh)
	c, _ := a.caseState(t, 3)
	in := c.CaseContent
	in.Preconditions[0].Steps = []api.Step{{Kind: api.StepShared, SharedNumber: &sh.Number}}
	in.Steps = append(in.Steps, api.Step{Kind: api.StepShared, SharedNumber: &sh.Number})
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "differs" {
		t.Fatalf("the extra step must differ: %s", code.Compare)
	}
	a.must(202, "POST", "/api/projects/CHK/cases/3/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	if n := a.count(t, `select count(*) from ai_suggestions where payload->>'ver_source' = 'code_drift'`); n != 1 {
		t.Fatalf("the proposal: %d", n)
	}
	if n := a.count(t, `select count(*) from ai_suggestions where payload::text like '%hunter2-long%' or payload::text like '%"shared":%'`); n != 0 {
		t.Fatal("the proposal stores the content of a shared step, with its secret default")
	}
	acceptDrift(t, a)
	if c, _ = a.caseState(t, 3); len(c.Preconditions) != 1 || len(c.Preconditions[0].Steps) != 1 || c.Preconditions[0].Steps[0].SharedNumber == nil {
		t.Fatalf("the setup step must stay the shared step: %+v", c.Preconditions)
	}
}

// acceptDrift accepts the proposal to update a case from the code, when no
// auto-accept rule accepted it already.
func acceptDrift(t *testing.T, a *app) {
	t.Helper()
	for _, list := range []api.Inbox{a.inbox(t, "CHK", ""), a.inbox(t, "CHK", "done")} {
		for _, s := range list.Items {
			if s.Kind != "drift" {
				continue
			}
			// An update from the code always waits for a person.
			if s.Type != "update" {
				continue
			}
			if s.Status != "pending" {
				t.Fatalf("the update from the code must wait for a person: %+v", s)
			}
			a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", s.ID), nil, nil)
			return
		}
	}
	t.Fatal("no proposal to update the case from the code")
}

// A proposal to make a shared step says when the accept makes a case drift:
// the compare counts the shared step as one step, its title, and the test of
// the case has a step for each step that it replaces.
func TestShareProposalSaysTheCodeDrifts(t *testing.T) {
	a, _ := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	if c, _ := a.caseState(t, 1); c.CodeCompare != "same" {
		t.Fatalf("CHK-TC1 must follow its test first: %s", c.CodeCompare)
	}
	// Two more cases with the same 2 steps, and no test.
	for _, title := range []string{"Pay again", "Pay later"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Preconditions: []api.Precondition{},
			Steps: []api.Step{{Kind: api.StepInline, Action: "Open the cart."}, {Kind: api.StepInline, Action: "Select 'Pay now'.", Expected: "The order is confirmed."}}}}, nil)
	}
	a.sync(t)
	var share *api.Suggestion
	for _, it := range a.inbox(t, "CHK", "").Items {
		if it.Title == `Make "Open the cart" a shared step` {
			share = &it
		}
	}
	if share == nil {
		t.Fatalf("no proposal for the shared step: %+v", a.inbox(t, "CHK", "").Items)
	}
	want := `1 of these cases has a test that follows its steps. After the accept, the AI checks that test again: it must still do these 2 steps, in one step named "Open the cart" or in a helper.`
	if !strings.Contains(share.Why, want) {
		t.Fatalf("the reason of the proposal: %s", share.Why)
	}
	// The warning is true: after the accept, the check of CHK-TC1 waits for
	// the AI (which says in this test that the test does not follow the case).
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", share.ID), nil, nil)
	if c, _ := a.caseState(t, 1); c.CodeCompare != "waiting" {
		t.Fatalf("after the accept: %s", c.CodeCompare)
	}
	a.srv.WorkAll(ctx)
	if c, _ := a.caseState(t, 1); c.CodeCompare != "differs" {
		t.Fatalf("after the accept and the check: %s", c.CodeCompare)
	}
}

// After a change of the rules of the compare, the server compares each case
// again one time at start, from the stored test code: a stored result of the
// old rule does not wait for the next sync.
func TestCompareAgainAfterARuleChange(t *testing.T) {
	a, _ := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	old := func() {
		t.Helper()
		// A result of the old rule: CHK-TC1 differed.
		if _, err := a.pool.Exec(ctx, `update test_cases set code_compare = 'differs', sync_state = 'drifted' where number = 1`); err != nil {
			t.Fatal(err)
		}
	}
	// An install from before the change has no mark yet.
	if _, err := a.pool.Exec(ctx, `delete from settings where key = 'compare_rule'`); err != nil {
		t.Fatal(err)
	}
	old()
	if err := a.srv.RecheckCompareRule(ctx); err != nil {
		t.Fatal(err)
	}
	if c, _ := a.caseState(t, 1); c.CodeCompare != "same" || c.SyncState != "in_sync" {
		t.Fatalf("after the start: %s %s", c.CodeCompare, c.SyncState)
	}
	// One time only: the next start does not compare again.
	old()
	if err := a.srv.RecheckCompareRule(ctx); err != nil {
		t.Fatal(err)
	}
	if c, _ := a.caseState(t, 1); c.CodeCompare != "differs" {
		t.Fatalf("the second start compared again: %s", c.CodeCompare)
	}
}

// A new title of a shared step that is a precondition changes the text of
// that precondition, so the compare runs again at once: for a case that has it
// as its own precondition, and for each case in a folder that has it.
func TestCodeBackgroundSharedPrecondition(t *testing.T) {
	a, _ := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{GherkinDirs: &[]string{"features"}}, nil)
	a.sync(t)
	state := func() string {
		t.Helper()
		a.srv.WorkAll(ctx) // the AI checks what waits
		_, code := a.caseState(t, 3)
		return code.Compare
	}
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "The shopper logs in",
		Steps: []api.SharedLine{{Action: "Open the sign-in page."}}}}, &sh)
	rename := func(title string) {
		t.Helper()
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), nil, &sh)
		a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: sh.Version,
			SharedContent: api.SharedContent{Title: title, Steps: sh.Steps, Params: sh.Params}}, nil)
	}
	pre := []api.Precondition{{Text: "", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &sh.Number}}, SharedStep: true}}

	// The own precondition of the case is the shared step.
	c, _ := a.caseState(t, 3)
	in := c.CaseContent
	in.Preconditions = pre
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	if got := state(); got != "same" {
		t.Fatalf("the title matches the Background: %s", got)
	}
	rename("The shopper signs in")
	if got := state(); got != "differs" {
		t.Fatalf("a new title of the own precondition must compare at once: %s", got)
	}
	rename("The shopper logs in")
	if got := state(); got != "same" {
		t.Fatalf("the old title again: %s", got)
	}

	// The precondition of a folder of the case is the shared step.
	c, _ = a.caseState(t, 3)
	in = c.CaseContent
	in.Preconditions = []api.Precondition{}
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	var top, inner api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase}, &top)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, ParentID: &top.ID}, &inner)
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{FolderID: &inner.ID}, nil)
	setFolderPreconds(a.client, 204, top.ID, 0, pre)
	if got := state(); got != "same" {
		t.Fatalf("the folder precondition matches the Background: %s", got)
	}
	rename("The shopper signs in")
	if got := state(); got != "differs" {
		t.Fatalf("a new title of the folder precondition must compare at once: %s", got)
	}
}
