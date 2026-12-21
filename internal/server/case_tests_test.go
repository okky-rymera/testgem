package server_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// The second test of CHK-TC1 in checkApp: the same code in another file.
const moreFile = "e2e/more.spec.ts"

var moreSpec = strings.Replace(checksSpec, "'pays with a saved card'", "'pays again'", 1)

func (a *app) testCode(t *testing.T, number int, testID int64) api.CaseCode {
	t.Helper()
	var code api.CaseCode
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/code?test=%d", number, testID), nil, &code)
	return code
}

// Each test of a case has its own approved copy and its own check (owner
// decision of 2026-12-21): a change of one test asks the AI about that test
// only, and an OK of one test leaves the other one as it is.
func TestEachTestOfACaseHasItsOwnCheck(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(moreFile, moreSpec)
	calls := a.ai.calls
	a.sync(t)
	c, code := a.caseState(t, 1)
	if len(code.Tests) != 2 || code.Tests[0].Compare != "same" || code.Tests[1].Compare != "same" || c.CodeCompare != "same" || a.ai.calls != calls {
		t.Fatalf("a second test with the words of the case: %+v, %d AI calls", code.Tests, a.ai.calls-calls)
	}
	first, second := code.Tests[0].ID, code.Tests[1].ID
	if code.Tests[0].File != moreFile || code.Tests[1].File != checksFile {
		t.Fatalf("the tests by file: %+v", code.Tests)
	}

	// The second test loses a check: it goes to a person, the first does not.
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	c, code = a.caseState(t, 1)
	if c.CodeCompare != "differs" || c.SyncState != "drifted" || code.TestID != second || code.Compare != "differs" ||
		code.Tests[0].Compare != "same" || code.Tests[1].Compare != "differs" || len(a.reviews(t)) != 1 || *a.reviews(t)[0].TestID != second {
		t.Fatalf("one test lost a check: %+v, %+v", code, a.reviews(t))
	}
	if other := a.testCode(t, 1, first); other.Compare != "same" || len(other.Findings) != 0 || other.ReviewRev != "" {
		t.Fatalf("the other test: %+v", other)
	}
	a.must(404, "GET", "/api/projects/CHK/cases/1/code?test=999999", nil, nil)
	a.must(404, "GET", "/api/projects/CHK/cases/2/code?test="+fmt.Sprint(first), nil, nil)

	// The first test changes too: the AI checks that test only, one time.
	gh.set(moreFile, strings.Replace(moreSpec, "'Open the cart'", "'Go to the cart' /* same meaning */", 1))
	calls = a.ai.calls
	a.sync(t)
	_, code = a.caseState(t, 1)
	if a.ai.calls != calls+1 || code.Tests[0].Compare != "same" || code.Tests[1].Compare != "differs" {
		t.Fatalf("a change of the first test: %d AI calls, %+v", a.ai.calls-calls, code.Tests)
	}

	// "This is fine" for the second test.
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/cases/1/code-ok?test=%d", second), api.CodeAccept{ReviewRev: code.ReviewRev}, nil)
	c, code = a.caseState(t, 1)
	if c.CodeCompare != "same" || c.SyncState != "in_sync" || code.Tests[1].Compare != "same" || len(a.reviews(t)) != 0 {
		t.Fatalf("after the OK of the second test: %+v, %+v", code.Tests, a.reviews(t))
	}
	var list api.CodeCheckList
	a.must(200, "GET", "/api/projects/CHK/code-checks", nil, &list)
	if len(list.Checks) == 0 || list.Checks[0].Result != "member_ok" || list.Checks[0].File != checksFile {
		t.Fatalf("the checks name the file of the test: %+v", list.Checks)
	}
}

// When one test of several is gone, a person removes that test, and the
// case stays automated with the other one.
func TestOneGoneTestOfSeveral(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(moreFile, moreSpec)
	a.sync(t)
	gh.set(moreFile, "")
	a.sync(t)
	c, code := a.caseState(t, 1)
	if c.CodeCompare != "gone" || code.Tests[0].Compare != "gone" || code.Tests[1].Compare != "same" {
		t.Fatalf("one test is gone: %s, %+v", c.CodeCompare, code.Tests)
	}
	var gone api.Suggestion
	for _, it := range a.inbox(t, "CHK", "").Items {
		if it.Type == "deleted" {
			gone = it
		}
	}
	if gone.ID == 0 || gone.AcceptLabel != "Remove the test" {
		t.Fatalf("the proposal for the gone test: %+v", gone)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", gone.ID), nil, nil)
	c, code = a.caseState(t, 1)
	if c.Automation != "automated" || c.CodeCompare != "same" || c.SyncState != "in_sync" || len(code.Tests) != 1 || code.Tests[0].File != checksFile {
		t.Fatalf("after the accept: %s %s, %+v", c.Automation, c.CodeCompare, code.Tests)
	}
}

// A tag that the code computes (@CHK-TC2-${row}) does not say which rows the
// test covers: the CI reports say it. A CI run leaves out the rows that no
// test covers (owner decision of 2026-12-21), and a later part of the same
// run adds a row that it reports.
func TestRowsOfAComputedTag(t *testing.T) {
	a, gh := codeApp(t)
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'@chk-tc2'", "'@chk-tc8'", 1)) // CHK-TC2 has no other test
	c := a.getCase(t, 2)
	c.Params = []api.Param{{Key: "card", Type: api.ParamText}}
	c.Rows = cardRows("Visa", "Amex", "Diners")
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	const rowsSpec = "for (const row of [1, 2]) {\n  test(`pays, row ${row}`, { tag: `@CHK-TC2-${row}` }, async () => {})\n}\n"
	gh.set("e2e/rows.spec.ts", rowsSpec)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	c2, code := a.caseState(t, 2)
	if len(code.Tests) != 1 || !code.Tests[0].RowsUnknown || code.Tests[0].AllRows || !code.Rows.Unknown || code.Rows.Total != 3 ||
		!slices.Equal(code.Rows.Untested, []int{1, 2, 3}) || c2.UntestedRows != 0 || c2.Automation != "automated" {
		t.Fatalf("before a report: %+v, %+v, %d untested", code.Tests, code.Rows, c2.UntestedRows)
	}
	// testgem does not know yet which rows have no test: the case is not
	// "partly automated".
	var before api.Automation
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &before)
	if before.Partly != 0 || len(before.PartlyCases) != 0 {
		t.Fatalf("the Automation page before a report: %d partly, %+v", before.Partly, before.PartlyCases)
	}

	// The first part of a CI run reports rows 1 and 2.
	row := func(n int) api.PlaywrightTest {
		return api.PlaywrightTest{Title: fmt.Sprintf("pays, row %d", n), File: "e2e/rows.spec.ts", Line: 2,
			Tags: []string{fmt.Sprintf("@CHK-TC2-%d", n)}, Status: "passed"}
	}
	_, rec := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{row(1), row(2)}})
	var run api.Run
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", rec.Run), nil, &run)
	if len(run.Items) != 1 || len(run.Items[0].Results) != 2 || !slices.Equal(run.Items[0].LeftOutRows, []int{3}) || run.Items[0].Status != "passed" {
		t.Fatalf("the CI run: %+v", run.Items)
	}
	c2, code = a.caseState(t, 2)
	if code.Tests[0].RowsUnknown || !slices.Equal(code.Tests[0].Rows, []int{1, 2}) || !slices.Equal(code.Rows.Untested, []int{3}) || code.Rows.Unknown ||
		c2.UntestedRows != 1 || len(code.Tests) != 1 {
		t.Fatalf("after the report: %+v, %+v, %d untested", code.Tests, code.Rows, c2.UntestedRows)
	}
	var auto api.Automation
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	if auto.Partly != 1 || len(auto.PartlyCases) != 1 || auto.PartlyCases[0].Number != 2 ||
		!slices.Equal(auto.PartlyCases[0].Tested, []int{1, 2}) || !slices.Equal(auto.PartlyCases[0].Untested, []int{3}) {
		t.Fatalf("the Automation page: %d partly, %+v", auto.Partly, auto.PartlyCases)
	}
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?sort=status", nil, &list)
	if len(list.Cases) == 0 || list.Cases[0].Number != 2 || list.Cases[0].UntestedRows != 1 {
		t.Fatalf("the case list, by status: %+v", list.Cases)
	}
	var found api.SearchResult
	a.must(200, "GET", "/api/projects/CHK/search?status=partly", nil, &found)
	if found.Cases != 1 || found.Items[0].Case == nil || found.Items[0].Case.Number != 2 || found.Items[0].Case.UntestedRows != 1 {
		t.Fatalf("the search for partly automated cases: %+v", found.Items)
	}

	// A later part of the same run reports row 3 from another test: the row
	// is in the version of the case, so it links and joins the run.
	gh.set("e2e/diners.spec.ts", "test('pays with Diners', { tag: '@CHK-TC2-3' }, async () => {})\n")
	_, rec2 := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		{Title: "pays with Diners", File: "e2e/diners.spec.ts", Line: 1, Tags: []string{"@CHK-TC2-3"}, Status: "failed"}}})
	if rec2.Run != rec.Run || rec2.Unlinked != 0 {
		t.Fatalf("the second part: %+v", rec2)
	}
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", rec.Run), nil, &run)
	if len(run.Items[0].Results) != 3 || len(run.Items[0].LeftOutRows) != 0 || run.Items[0].Status != "failed" {
		t.Fatalf("after the second part: %+v", run.Items[0])
	}
	if c2, code = a.caseState(t, 2); c2.UntestedRows != 0 {
		t.Fatalf("each row has a test now: %d untested, %+v, %+v", c2.UntestedRows, code.Tests, code.Rows)
	}

	// A change of the code of the computed test: its rows are not known
	// again. (A change outside the test, such as the list of the loop, is
	// not a change of the test: the rows stay.)
	gh.set("e2e/rows.spec.ts", strings.Replace(rowsSpec, "[1, 2]", "[1]", 1))
	a.sync(t)
	if _, code = a.caseState(t, 2); code.Tests[1].RowsUnknown {
		t.Fatalf("after a change outside the test: %+v", code.Tests)
	}
	gh.set("e2e/rows.spec.ts", strings.Replace(rowsSpec, "async () => {}", "async ({ page }) => {}", 1))
	a.sync(t)
	if _, code = a.caseState(t, 2); !code.Tests[1].RowsUnknown || !code.Rows.Unknown || code.Tests[0].RowsUnknown {
		t.Fatalf("after a change of the code: %+v", code.Tests)
	}
}

// A case with no test of a row in a manual run: the run has each row, and no
// row is left out.
func TestManualRunHasEachRow(t *testing.T) {
	a, gh := codeApp(t)
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'@chk-tc2'", "'@chk-tc8'", 1)) // CHK-TC2 has no other test
	c := a.getCase(t, 2)
	c.Params = []api.Param{{Key: "card", Type: api.ParamText}}
	c.Rows = cardRows("Visa", "Amex")
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	gh.set("e2e/rows.spec.ts", "test('row 1', { tag: '@CHK-TC2-1' }, () => {})\n")
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "By hand", CaseNumbers: []int{2}}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if len(run.Items[0].Results) != 2 || len(run.Items[0].LeftOutRows) != 0 {
		t.Fatalf("a manual run: %+v", run.Items[0])
	}
}

// A case in the archive still shows its tests and their rows (code review of
// 2026-12-21: the tab of an archived case gave "No such test case.").
func TestArchivedCaseShowsItsTests(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(moreFile, moreSpec)
	a.sync(t)
	_, before := a.caseState(t, 1)
	a.must(200, "PATCH", "/api/projects/CHK/cases/1", api.CaseMove{Archived: ptr(true)}, nil)
	var code api.CaseCode
	a.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if len(code.Tests) != 2 || code.TestID == 0 || code.TestID != before.TestID || code.Code == "" {
		t.Fatalf("the code of an archived case: %+v", code)
	}
	second := code.Tests[1].ID
	if other := a.testCode(t, 1, second); other.TestID != second || other.Code == "" {
		t.Fatalf("one test of an archived case: %+v", other)
	}
}

// The accept of "the test is gone" removes that test only, and its undo puts
// it back as it was: its ID, its approved copy. A case becomes manual when its
// last test goes (code review of 2026-12-21: the accept removed all the tests,
// and the undo brought back one, with no approved copy).
func TestUndoOfARemovedGoneTest(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(moreFile, moreSpec)
	a.sync(t)
	_, before := a.caseState(t, 1)
	gh.set(moreFile, "")
	gh.set(checksFile, "")
	a.sync(t)
	var gone []api.Suggestion
	for _, it := range a.inbox(t, "CHK", "").Items {
		if it.Type == "deleted" && it.CaseNumber != nil && *it.CaseNumber == 1 {
			gone = append(gone, it)
		}
	}
	if len(gone) != 2 {
		t.Fatalf("two gone tests, two proposals: %+v", gone)
	}
	removed := *gone[0].TestID
	approved := a.testCode(t, 1, removed).ApprovedCode
	if approved == "" {
		t.Fatalf("the gone test has an approved copy")
	}

	// The accept of one: the other gone test stays, with its proposal.
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", gone[0].ID), nil, nil)
	c, code := a.caseState(t, 1)
	if c.Automation != "automated" || len(code.Tests) != 1 || code.Tests[0].ID != *gone[1].TestID || code.Tests[0].Compare != "gone" {
		t.Fatalf("after the accept of one: %s, %+v", c.Automation, code.Tests)
	}

	// The undo puts the test back as it was.
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", gone[0].ID), nil, nil)
	c, code = a.caseState(t, 1)
	if c.Automation != "automated" || len(code.Tests) != 2 || !slices.ContainsFunc(code.Tests, func(x api.CaseTest) bool { return x.ID == removed && x.Compare == "gone" }) {
		t.Fatalf("after the undo: %s, %+v", c.Automation, code.Tests)
	}
	if back := a.testCode(t, 1, removed); back.ApprovedCode != approved {
		t.Fatalf("the approved copy after the undo: %q", back.ApprovedCode)
	}
	if len(before.Tests) != 2 {
		t.Fatalf("before: %+v", before.Tests)
	}

	// The next sync asks again about the test that came back. The accept of
	// both: the case is manual.
	a.sync(t)
	accepted := 0
	for _, it := range a.inbox(t, "CHK", "").Items {
		if it.Type == "deleted" && it.Status == "pending" && it.CaseNumber != nil && *it.CaseNumber == 1 {
			a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
			accepted++
		}
	}
	if accepted != 2 {
		t.Fatalf("the gone tests after the undo and a sync: %d proposals", accepted)
	}
	if c, code = a.caseState(t, 1); c.Automation != "manual" || len(code.Tests) != 0 {
		t.Fatalf("after the accept of both: %s, %+v", c.Automation, code.Tests)
	}

	// An undo when the case is not there: a message, not a failure.
	if _, err := a.pool.Exec(context.Background(), `update test_cases set number = 999 where project_id = (select id from projects where key = 'CHK') and number = 1`); err != nil {
		t.Fatal(err)
	}
	var e map[string]string
	last := a.inbox(t, "CHK", "done").Items
	if len(last) == 0 || last[0].Type != "deleted" {
		t.Fatalf("the last accept: %+v", last)
	}
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", last[0].ID), nil, &e)
	if e["error"] != "The case is not there any more, so its test cannot come back." {
		t.Fatalf("the undo with no case: %+v", e)
	}
}

// rowsApp gives the project of codeApp, with 3 data rows in CHK-TC2 and no
// test of CHK-TC2 in the code.
func rowsApp(t *testing.T) (*app, *fakeGitHub) {
	t.Helper()
	a, gh := codeApp(t)
	gh.set("e2e/pay.spec.ts", strings.Replace(stepsSpec, "'@chk-tc2'", "'@chk-tc8'", 1))
	c := a.getCase(t, 2)
	c.Params = []api.Param{{Key: "card", Type: api.ParamText}}
	c.Rows = cardRows("Visa", "Amex", "Diners")
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	return a, gh
}

// A test changes its tag of the whole case into a row tag: the rows of the
// old reports ("each row") go, and the case is partly automated (code review
// of 2026-12-21).
func TestATagOfTheCaseThatBecomesARowTag(t *testing.T) {
	a, gh := rowsApp(t)
	gh.set("e2e/one.spec.ts", "test('pays', { tag: '@CHK-TC2' }, async () => {})\n")
	a.sync(t)
	a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		{Title: "pays", File: "e2e/one.spec.ts", Line: 1, Tags: []string{"@CHK-TC2"}, Status: "passed"}}})
	if _, code := a.caseState(t, 2); len(code.Rows.Untested) != 0 || len(code.Tests) != 1 || !code.Tests[0].AllRows {
		t.Fatalf("a tag of the whole case: %+v, %+v", code.Rows, code.Tests)
	}
	gh.set("e2e/one.spec.ts", "test('pays', { tag: '@CHK-TC2-2' }, async () => {})\n")
	a.sync(t)
	c, code := a.caseState(t, 2)
	if !slices.Equal(code.Rows.Untested, []int{1, 3}) || c.UntestedRows != 2 || len(code.Tests) != 1 || code.Tests[0].AllRows ||
		!slices.Equal(code.Tests[0].Rows, []int{2}) {
		t.Fatalf("after the change to a row tag: %d untested, %+v, %+v", c.UntestedRows, code.Rows, code.Tests)
	}
}

// After the upgrade of 2026-12-21 each test covered each row until a sync. A
// project with no repository only sends reports: a report that names row tags
// for the test ends "each row" (code review of 2026-12-21).
func TestAReportOfRowTagsEndsEachRow(t *testing.T) {
	a, _ := rowsApp(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `
		insert into case_tests (project_id, case_id, file, line, title, kind, tag_all)
		select project_id, id, 'e2e/old.spec.ts', 3, 'pays', 'playwright', true from test_cases
		where number = 2 and project_id = (select id from projects where key = 'CHK')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(ctx, `update test_cases set automation = 'automated' where number = 2 and project_id = (select id from projects where key = 'CHK')`); err != nil {
		t.Fatal(err)
	}
	_, rec := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		{Title: "pays", File: "e2e/old.spec.ts", Line: 3, Tags: []string{"@CHK-TC2-1"}, Status: "passed"}}})
	var run api.Run
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", rec.Run), nil, &run)
	if len(run.Items) != 1 || len(run.Items[0].Results) != 1 || !slices.Equal(run.Items[0].LeftOutRows, []int{2, 3}) {
		t.Fatalf("the CI run: %+v", run.Items)
	}
	c, code := a.caseState(t, 2)
	if len(code.Tests) != 1 || code.Tests[0].AllRows || !slices.Equal(code.Tests[0].Rows, []int{1}) || c.UntestedRows != 2 {
		t.Fatalf("the test after the report: %d untested, %+v", c.UntestedRows, code.Tests)
	}
}

// A report names a test that testgem does not know (its tag is in a
// variable), above a known test of the same file: it is a new test, and its
// row does not count for the known test. A known test whose line moved keeps
// its rows by its title (code review of 2026-12-21).
func TestAReportOfAnotherTestInTheSameFile(t *testing.T) {
	a, gh := rowsApp(t)
	// The sync cannot follow a tag from another file, so only a report links the Amex test.
	gh.set("e2e/cards.spec.ts", "import { amexTag } from './tags'\ntest('pays with Amex', { tag: amexTag }, async () => {})\n\n\ntest('pays with Visa', { tag: '@CHK-TC2-1' }, async () => {})\n")
	a.sync(t)
	if _, code := a.caseState(t, 2); len(code.Tests) != 1 || *code.Tests[0].Line != 5 || !slices.Equal(code.Tests[0].Rows, []int{1}) {
		t.Fatalf("the sync finds the Visa test only: %+v", code.Tests)
	}
	a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		{Title: "pays with Amex", File: "e2e/cards.spec.ts", Line: 2, Tags: []string{"@CHK-TC2-2"}, Status: "passed"},
		// The Visa test, on another line in the code of this CI run.
		{Title: "pays with Visa", File: "e2e/cards.spec.ts", Line: 7, Tags: []string{"@CHK-TC2-1"}, Status: "passed"}}})
	_, code := a.caseState(t, 2)
	if len(code.Tests) != 2 || !slices.Equal(code.Rows.Untested, []int{3}) {
		t.Fatalf("two tests: %+v, %+v", code.Tests, code.Rows)
	}
	for _, x := range code.Tests {
		want := map[string][]int{"pays with Amex": {2}, "pays with Visa": {1}}[x.Title]
		if !slices.Equal(x.Rows, want) {
			t.Fatalf("the rows of %q: %v, want %v", x.Title, x.Rows, want)
		}
	}
}

// A test in a loop takes its tag from a table of the same file: the sync
// links it with the rows of the table at once, with no CI report.
func TestASyncReadsTheTagsOfATable(t *testing.T) {
	a, gh := rowsApp(t)
	gh.set("e2e/roles.spec.ts", `const roles = [
  { user: 'admin', caseTag: '@CHK-TC2-1' },
  { user: 'shop', caseTag: '@CHK-TC2-3' },
]
for (const { user, caseTag } of roles) {
  test(`+"`${user} pays`"+`, { tag: ['@smoke', caseTag] }, async () => {
    await test.step('Pay with the card', async () => {})
  })
}
`)
	a.sync(t)
	c, code := a.caseState(t, 2)
	if c.Automation != "automated" || len(code.Tests) != 1 || code.Tests[0].Line == nil || *code.Tests[0].Line != 6 ||
		code.Tests[0].AllRows || code.Tests[0].RowsUnknown || !slices.Equal(code.Tests[0].Rows, []int{1, 3}) {
		t.Fatalf("the test of the table: %s, %+v", c.Automation, code.Tests)
	}
	if code.Rows.Unknown || !slices.Equal(code.Rows.Untested, []int{2}) || c.UntestedRows != 1 {
		t.Fatalf("the rows of the case: %+v, %d untested", code.Rows, c.UntestedRows)
	}
	if len(code.Steps) != 1 || code.Steps[0].Action != "Pay with the card" {
		t.Fatalf("the steps of the test: %+v", code.Steps)
	}
	var auto api.Automation
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	if auto.Partly != 1 || len(auto.PartlyCases) != 1 || !slices.Equal(auto.PartlyCases[0].Tested, []int{1, 3}) ||
		!slices.Equal(auto.PartlyCases[0].Untested, []int{2}) {
		t.Fatalf("the Automation page: %d partly, %+v", auto.Partly, auto.PartlyCases)
	}
}
