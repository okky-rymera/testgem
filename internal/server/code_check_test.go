package server_test

// The check of a changed test (code_check.go): the approved copy, the rules
// that need no AI, the AI for each other change, and what a person does with
// a warning.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
)

// The test of CHK-TC1 with a check in each step. Its step names are the words
// of the case.
const checksSpec = `import { test, expect } from '@playwright/test'

test('pays with a saved card', { tag: '@CHK-TC1' }, async ({ page }) => {
  await test.step('Open the cart', async () => {
    await expect(page.getByText('Cart')).toBeVisible()
  })
  await test.step('Select "Pay now"', async () => {
    await page.getByRole('button', { name: 'Pay now' }).click()
    await expect(page.getByText('Order confirmed')).toBeVisible()
  })
})
`

const checksFile = "e2e/pay.spec.ts"

// checksSpec with one check less.
var oneCheckSpec = strings.Replace(checksSpec, "    await expect(page.getByText('Order confirmed')).toBeVisible()\n", "", 1)

// checksSpec with another name for step 1. The fake AI says that it follows
// the case, because its code has "same meaning" in it.
var renamedSpec = strings.Replace(checksSpec, "'Open the cart'", "'Go to the cart' /* same meaning */", 1)

// checkApp gives the project of codeApp after its first sync: the test of
// CHK-TC1 (Playwright) and the scenario of CHK-TC3 (Gherkin) have the words
// of their cases, so each is approved with no AI call.
func checkApp(t *testing.T) (*app, *fakeGitHub) {
	t.Helper()
	a, gh := codeApp(t)
	gh.set(checksFile, checksSpec)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}, GherkinDirs: &[]string{"features"}}, nil)
	calls := a.ai.calls
	a.sync(t)
	for _, n := range []int{1, 3} {
		if _, code := a.caseState(t, n); code.Compare != "same" || code.CheckedHow != "words" || code.ApprovedCode != code.Code || code.Code == "" {
			t.Fatalf("CHK-TC%d must be approved by its words: %+v", n, code)
		}
	}
	if a.ai.calls != calls || len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("the first sync of tests with the words of their cases: %d AI calls, %+v", a.ai.calls-calls, a.inbox(t, "CHK", "").Items)
	}
	return a, gh
}

func (a *app) checks(t *testing.T, result string) api.CodeCheckList {
	t.Helper()
	var out api.CodeCheckList
	a.must(200, "GET", "/api/projects/CHK/code-checks?result="+result, nil, &out)
	return out
}

// Fewer checks, fewer steps or a new skip always go to a person. testgem
// finds them itself: the AI is not asked, so a test cannot talk it into an OK.
func TestCodeCheckRulesNeedNoAI(t *testing.T) {
	a, gh := checkApp(t)
	calls := a.ai.calls
	approved := func(code api.CaseCode) bool { return strings.Contains(code.ApprovedCode, "Order confirmed") }

	// One check is gone. The code says "same meaning", which makes the fake
	// AI say yes: the rule must decide before the AI.
	gh.set(checksFile, strings.Replace(oneCheckSpec, "'Open the cart'", "'Open the cart' /* same meaning */", 1))
	msgs := a.sync(t)
	c, code := a.caseState(t, 1)
	if code.Compare != "differs" || c.SyncState != "drifted" || len(code.Findings) != 1 || code.Findings[0].Kind != "check_gone" ||
		!strings.Contains(code.Findings[0].Text, "1 check is gone: the approved test had 2, the test has 1 now.") ||
		!strings.Contains(code.Findings[0].Text, "Order confirmed") || code.CheckedHow != "rule" || !approved(code) || code.ReviewRev == "" {
		t.Fatalf("a check that is gone: %+v", code)
	}
	if a.ai.calls != calls || !strings.Contains(strings.Join(msgs, " "), "1 test waits for a person") {
		t.Fatalf("the rule must decide with no AI call: %d calls, %v", a.ai.calls-calls, msgs)
	}
	rv := a.reviews(t)
	if len(rv) != 1 || rv[0].Title != "Check the test of CHK-TC1 in e2e/pay.spec.ts: it has fewer checks" || rv[0].AcceptLabel != "This is fine" ||
		len(rv[0].Change) != 1 || !strings.Contains(rv[0].Change[0].Text, "1 check is gone") || rv[0].Kind != "drift" {
		t.Fatalf("the warning in the inbox: %+v", rv)
	}
	log := a.checks(t, "review")
	if log.Total != 1 || log.Checks[0].Source != "rule" || log.Checks[0].CaseNumber != 1 || !strings.Contains(log.Checks[0].OldCode, "Order confirmed") ||
		strings.Contains(log.Checks[0].NewCode, "Order confirmed") || log.Checks[0].CanRevert {
		t.Fatalf("the log of checks: %+v", log)
	}

	// The next sync with no change, and a change of the case, leave the
	// warning as it is: one item in the inbox, one row in the log, no AI call.
	a.sync(t)
	edit := c.CaseContent
	edit.Steps = append([]api.Step{}, c.Steps...)
	edit.Steps[1].Expected = "The order page shows."
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	a.srv.WorkAll(ctx)
	_, after := a.caseState(t, 1)
	if rv2 := a.reviews(t); len(rv2) != 1 || rv2[0].ID != rv[0].ID || a.checks(t, "").Total != 1 || a.ai.calls != calls ||
		after.Compare != "differs" || after.ReviewRev == code.ReviewRev || len(after.Findings) != 1 {
		t.Fatalf("the warning must stay as it is: %+v, %d rows, %d calls, %+v", rv2, a.checks(t, "").Total, a.ai.calls-calls, after)
	}

	// The check comes back: the code is the approved code again.
	gh.set(checksFile, checksSpec)
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "same" || len(code.Findings) != 0 || code.ReviewRev != "" || len(a.reviews(t)) != 0 || a.ai.calls != calls {
		t.Fatalf("the approved code again: %+v, %+v, %d calls", code, a.reviews(t), a.ai.calls-calls)
	}

	// A step is gone. Its check moved into the other step, so the count of checks is the same.
	gh.set(checksFile, strings.Replace(checksSpec, "  })\n  await test.step('Select \"Pay now\"', async () => {\n", "", 1))
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "step_gone" ||
		!strings.Contains(code.Findings[0].Text, "1 step is gone: the approved test had 2, the test has 1 now.") || !strings.Contains(code.Findings[0].Text, "Pay now") {
		t.Fatalf("a step that is gone: %+v", code.Findings)
	}

	// A skip, and a mark that wants the test to fail.
	for call, name := range map[string]string{"test.skip(true, 'flaky')": "test.skip", "test.fixme()": "test.fixme", "test.fail()": "test.fail"} {
		gh.set(checksFile, strings.Replace(checksSpec, "async ({ page }) => {\n", "async ({ page }) => {\n  "+call+"\n", 1))
		a.sync(t)
		if _, code = a.caseState(t, 1); code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "skip" ||
			!strings.Contains(code.Findings[0].Text, "("+name+")") {
			t.Fatalf("%s: %+v", call, code.Findings)
		}
	}
	if rv = a.reviews(t); len(rv) != 1 || rv[0].Title != "Check the test of CHK-TC1 in e2e/pay.spec.ts: it is skipped or marked as failing now" || a.ai.calls != calls {
		t.Fatalf("one warning for the case, and no AI call: %+v, %d calls", rv, a.ai.calls-calls)
	}

	// The words "test.skip(" and "expect(" in a comment or in a text are no
	// skip and no check. No rule finds something, so the AI reads the change.
	gh.set(checksFile, strings.Replace(checksSpec, "async ({ page }) => {\n",
		"async ({ page }) => {\n  // test.skip() was here. same meaning\n  const note = 'expect(1) and test.fixme()'\n", 1))
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "same" || code.CheckedHow != "ai" || a.ai.calls != calls+1 || len(a.reviews(t)) != 0 {
		t.Fatalf("a comment is no skip: %+v, %d calls", code, a.ai.calls-calls)
	}
}

// A change that no rule finds goes to the AI. "Follows": the approved copy
// moves, with a row in the log that a lead can take back. "Does not follow":
// a person decides.
func TestCodeCheckByAI(t *testing.T) {
	a, gh := checkApp(t)
	lena := a.tester(t)
	calls := a.ai.calls

	// Until the AI answers, the case is "waiting": not green, and not in the list of the cases in sync.
	gh.set(checksFile, renamedSpec)
	var rep api.SyncReport
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	c, code := a.caseState(t, 1)
	if c.CodeCompare != "waiting" || code.Compare != "waiting" || code.Wait != "ai" || len(code.Findings) != 0 ||
		!strings.Contains(strings.Join(rep.Messages, " "), `1 test is new or changed. The AI checks if it still follows the case. Until then the case shows "Not checked".`) {
		t.Fatalf("before the AI answers: %+v, %v", code, rep.Messages)
	}
	inSync := func() []int {
		t.Helper()
		var list api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?sync_state=in_sync", nil, &list)
		out := []int{}
		for _, x := range list.Cases {
			out = append(out, x.Number)
		}
		return out
	}
	if got := inSync(); fmt.Sprint(got) != "[3]" {
		t.Fatalf("the cases in sync while CHK-TC1 waits: %v", got)
	}

	// The AI says "follows". It got the guide, the approved code and the code now.
	a.srv.WorkAll(ctx)
	_, code = a.caseState(t, 1)
	sent := a.ai.sent[len(a.ai.sent)-1]
	if code.Compare != "same" || code.CheckedHow != "ai" || code.Note != "The test does what the case says." || code.ApprovedCode != code.Code ||
		!strings.Contains(code.Code, "Go to the cart") || a.ai.calls != calls+1 || len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("after the AI said yes: %+v, %d calls", code, a.ai.calls-calls)
	}
	for _, want := range []string{"The guide (test case CHK-TC1):", "1. Open the cart.\n", "2. Select 'Pay now'. => The order is confirmed.", "<<<APPROVED\n", "'Open the cart'", "<<<NOW\n", "'Go to the cart'"} {
		if !strings.Contains(sent, want) {
			t.Fatalf("the text for the model has no %q:\n%s", want, sent)
		}
	}
	if got := inSync(); fmt.Sprint(got) != "[1 3]" {
		t.Fatalf("the cases in sync after the check: %v", got)
	}
	log := a.checks(t, "ai_ok")
	if log.Total != 1 || !log.Checks[0].CanRevert || log.Checks[0].Model == "" || !strings.Contains(log.Checks[0].OldCode, "'Open the cart'") ||
		!strings.Contains(log.Checks[0].NewCode, "'Go to the cart'") || log.Checks[0].Note != "The test does what the case says." || log.Checks[0].CaseTitle != "Pay with a saved card" {
		t.Fatalf("the row of the AI in the log: %+v", log)
	}

	// A lead says "Not OK" to what the AI accepted: the approved copy is the
	// old code again, and the case waits for a person. A tester cannot.
	notOK := fmt.Sprintf("/api/projects/CHK/code-checks/%d/not-ok", log.Checks[0].ID)
	lena.must(403, "POST", notOK, nil, nil)
	a.must(204, "POST", notOK, nil, nil)
	_, code = a.caseState(t, 1)
	if code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "not_ok" || code.Findings[0].Text != "Maya Reyes said that this change is not OK." ||
		!strings.Contains(code.ApprovedCode, "'Open the cart'") || len(a.reviews(t)) != 1 {
		t.Fatalf("after \"Not OK\": %+v, %+v", code, a.reviews(t))
	}
	a.must(409, "POST", notOK, nil, nil)
	if all := a.checks(t, ""); all.Total != 2 || all.Checks[0].Result != "not_ok" || all.Checks[0].By == nil || !all.Checks[1].Reverted || all.Checks[1].CanRevert {
		t.Fatalf("the log after \"Not OK\": %+v", all)
	}

	// "This is fine": a lead or an admin, and only for the code that the person saw.
	ok := "/api/projects/CHK/cases/1/code-ok"
	lena.must(403, "POST", ok, api.CodeAccept{ReviewRev: code.ReviewRev}, nil)
	a.must(409, "POST", ok, api.CodeAccept{ReviewRev: "an old code"}, nil)
	a.must(409, "POST", ok, api.CodeAccept{}, nil)
	if _, still := a.caseState(t, 1); still.Compare != "differs" {
		t.Fatalf("a refused \"This is fine\" changed the case: %s", still.Compare)
	}
	a.must(200, "POST", ok, api.CodeAccept{ReviewRev: code.ReviewRev}, &code)
	if code.Compare != "same" || code.CheckedHow != "member" || code.CheckedBy == nil || code.CheckedBy.Name != "Maya Reyes" || code.ApprovedCode != code.Code ||
		len(a.inbox(t, "CHK", "").Items) != 0 || a.checks(t, "member_ok").Total != 1 {
		t.Fatalf("after \"This is fine\": %+v", code)
	}
	a.must(409, "POST", ok, api.CodeAccept{ReviewRev: code.ReviewRev}, nil) // nothing waits
	// It is the same decision as the accept of the warning in the inbox: the
	// decided list names the person, and has the undo.
	if done := a.inbox(t, "CHK", "done").Items; len(done) == 0 || done[0].Type != "review" || done[0].Status != "accepted" || done[0].DecidedBy == nil ||
		done[0].UndoUntil == nil || strings.Contains(done[0].Why, "Dropped") {
		t.Fatalf("the decided warning: %+v", done)
	}

	// The AI says "does not follow": a warning waits, with the reasons of the AI.
	gh.set(checksFile, strings.Replace(checksSpec, "'Open the cart'", "'Go to the shop'", 1))
	a.sync(t)
	_, code = a.caseState(t, 1)
	rv := a.reviews(t)
	if code.Compare != "differs" || code.CheckedHow != "ai" || len(code.Findings) != 1 || code.Findings[0].Kind != "ai" ||
		code.Findings[0].Text != "Not in the test." || code.Findings[0].Step != 1 || code.Note != "The test does not do what the case says." ||
		!strings.Contains(code.ApprovedCode, "Go to the cart") || len(rv) != 1 || rv[0].Title != "Check the test of CHK-TC1 in e2e/pay.spec.ts: it does not follow the case" || rv[0].Model == "" {
		t.Fatalf("after the AI said no: %+v, %+v", code, rv)
	}
	// The warning in the inbox: no reject (the case would stay drifted), and
	// a tester cannot say "This is fine" there.
	item := fmt.Sprintf("/api/projects/CHK/inbox/%d/", rv[0].ID)
	a.must(409, "POST", item+"reject", nil, nil)
	lena.must(403, "POST", item+"accept", nil, nil)
	a.must(204, "POST", item+"accept", nil, nil)
	if _, code = a.caseState(t, 1); code.Compare != "same" || code.CheckedHow != "member" || !strings.Contains(code.ApprovedCode, "Go to the shop") {
		t.Fatalf("after \"This is fine\" in the inbox: %+v", code)
	}
	// The undo takes the OK back.
	lena.must(403, "POST", item+"undo", nil, nil)
	a.must(204, "POST", item+"undo", nil, nil)
	if _, code = a.caseState(t, 1); code.Compare != "differs" || code.Findings[0].Kind != "not_ok" || !strings.Contains(code.Findings[0].Text, `took back "This is fine"`) ||
		!strings.Contains(code.ApprovedCode, "Go to the cart") || len(a.reviews(t)) != 1 {
		t.Fatalf("after the undo: %+v", code)
	}

	// An AI tool says "This is fine" over MCP with the same rule: it must name the code that was read.
	m := connectMCP(t, a.base, a.newToken())
	if text, isErr := m.call("accept_case_code", map[string]any{"project": "CHK", "number": 1, "body": map[string]any{"review_rev": "an old code"}}); !isErr || !strings.Contains(text, "changed after you opened it") {
		t.Fatalf("accept_case_code with an old review_rev: %s", text)
	}
	var viaTool api.CaseCode
	m.must("get_case_code", map[string]any{"project": "CHK", "number": 1}, &viaTool)
	m.must("accept_case_code", map[string]any{"project": "CHK", "number": 1, "body": map[string]any{"review_rev": viaTool.ReviewRev}}, &viaTool)
	if viaTool.Compare != "same" {
		t.Fatalf("accept_case_code: %+v", viaTool)
	}
}

// With no AI answer the case stays "waiting", never green. A task that the AI
// refused is not given again for one hour, so an error does not cost a call
// at each sync.
func TestCodeCheckWaitsWhenTheAICannotWork(t *testing.T) {
	a, gh := checkApp(t)

	// The provider refuses the key: the AI is paused, and the case says so.
	a.ai.mode = "key"
	gh.set(checksFile, renamedSpec)
	a.sync(t)
	c, code := a.caseState(t, 1)
	if c.CodeCompare != "waiting" || code.Wait != "paused" || !strings.Contains(code.WaitReason, "spend limit") {
		t.Fatalf("while the AI is paused: %+v", code)
	}
	a.must(409, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	a.must(409, "POST", "/api/projects/CHK/cases/1/code-ok", api.CodeAccept{}, nil)
	// A key that works: the task that waited runs.
	a.ai.mode = ""
	a.setKey(t)
	a.srv.WorkAll(ctx)
	if _, code = a.caseState(t, 1); code.Compare != "same" || code.CheckedHow != "ai" {
		t.Fatalf("after the key works again: %+v", code)
	}

	// The provider refuses the request for another reason: the task fails.
	a.ai.mode = "bad"
	gh.set(checksFile, strings.Replace(renamedSpec, "'Go to the cart'", "'See the cart'", 1))
	a.sync(t)
	jobs := func(status string) int {
		return a.count(t, `select count(*) from ai_jobs where kind = 'check_code' and status = $1`, status)
	}
	// The case says that the check failed, and why. It does not say that the AI works on it.
	if _, code = a.caseState(t, 1); code.Compare != "waiting" || code.Wait != "failed" || code.WaitReason == "" || jobs("failed") != 1 {
		t.Fatalf("after a failed task: %+v, %d failed", code, jobs("failed"))
	}
	// The next sync in the same hour gives no new task.
	calls := a.ai.calls
	a.sync(t)
	if a.ai.calls != calls || jobs("failed") != 1 || jobs("queued") != 0 {
		t.Fatalf("a sync in the hour after a failed task: %d calls, %d failed, %d queued", a.ai.calls-calls, jobs("failed"), jobs("queued"))
	}
	// After one hour, the sync gives the task again.
	if _, err := a.pool.Exec(ctx, `update ai_jobs set finished_at = now() - interval '2 hours' where kind = 'check_code' and status = 'failed'`); err != nil {
		t.Fatal(err)
	}
	a.ai.mode = ""
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "same" || a.ai.calls != calls+1 {
		t.Fatalf("the sync after one hour: %+v, %d calls", code, a.ai.calls-calls)
	}

	// With no AI key at all, the case says that the AI is off.
	gh.set(checksFile, strings.Replace(renamedSpec, "'Go to the cart'", "'Look at the cart'", 1))
	if _, err := a.pool.Exec(ctx, `delete from settings where key = 'ai'`); err != nil {
		t.Fatal(err)
	}
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "waiting" || code.Wait != "off" {
		t.Fatalf("with no AI key: %+v", code)
	}
}

// The approved copy stays with the case when its test moves to another file,
// and when the test is gone for a time. So a check that goes away in the move
// still goes to a person.
func TestCodeCheckKeepsTheApprovedCopy(t *testing.T) {
	a, gh := checkApp(t)
	calls := a.ai.calls

	gh.set(checksFile, "")
	gh.set("e2e/checkout/pay.spec.ts", oneCheckSpec)
	a.sync(t)
	if _, code := a.caseState(t, 1); code.File != "e2e/checkout/pay.spec.ts" || code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "check_gone" {
		t.Fatalf("a test that moved with one check less: %+v", code)
	}

	// The test is gone: the warning about its code goes, and "the test is gone" comes.
	gh.set("e2e/checkout/pay.spec.ts", "")
	a.sync(t)
	if _, code := a.caseState(t, 1); code.Compare != "gone" || len(a.reviews(t)) != 0 || len(a.proposals(t)) != 1 {
		t.Fatalf("a test that is gone: %s, %+v", code.Compare, a.inbox(t, "CHK", "").Items)
	}
	// It comes back, still with one check less than the approved copy.
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	if _, code := a.caseState(t, 1); code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "check_gone" || a.ai.calls != calls {
		t.Fatalf("a test that came back with one check less: %+v, %d calls", code, a.ai.calls-calls)
	}
	// Its warning is in the AI inbox again: a drifted case never has none.
	if len(a.reviews(t)) != 1 || len(a.proposals(t)) != 0 {
		t.Fatalf("the warning of a test that came back: %+v", a.inbox(t, "CHK", "").Items)
	}

	// A person accepts "the test is gone": the case is manual, and the approved copy is gone with it.
	gh.set(checksFile, "")
	a.sync(t)
	for _, it := range a.proposals(t) {
		a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
	}
	if n := a.count(t, `select count(*) from test_cases c where number = 1 and automation = 'manual' and not exists (select 1 from case_tests t where t.case_id = c.id)`); n != 1 {
		t.Fatal("a manual case must have no approved copy")
	}
	// A new test for it starts with no approved copy: its words decide.
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	if _, code := a.caseState(t, 1); code.Compare != "same" || code.CheckedHow != "words" {
		t.Fatalf("a new test of a manual case: %+v", code)
	}
}

// A Gherkin scenario: its Then lines are its checks, and its tags can skip it.
func TestCodeCheckGherkin(t *testing.T) {
	a, gh := checkApp(t)
	const file = "features/Pay & go.feature"
	calls := a.ai.calls

	// A Then line with other words (the same count of checks): the AI reads it.
	gh.set(file, strings.Replace(payFeature, "And the balance shows", "And the balance is there, same meaning", 1))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "same" || code.CheckedHow != "ai" || a.ai.calls != calls+1 {
		t.Fatalf("a Then line with other words: %+v, %d calls", code, a.ai.calls-calls)
	}
	// A Then line is gone: a person, with no AI call.
	gh.set(file, strings.Replace(payFeature, "    And the balance shows\n", "", 1))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "check_gone" ||
		!strings.Contains(code.Findings[0].Text, "the balance is there") || a.ai.calls != calls+1 {
		t.Fatalf("a Then line that is gone: %+v, %d calls", code, a.ai.calls-calls)
	}
	// A tag that skips the scenario, or wants it to fail.
	for _, tag := range []string{"@skip", "@fixme", "@fail", "@ignore"} {
		gh.set(file, strings.Replace(strings.Replace(payFeature, "And the balance shows", "And the balance is there, same meaning", 1), "  @CHK-TC3\n", "  @CHK-TC3 "+tag+"\n", 1))
		a.sync(t)
		if _, code := a.caseState(t, 3); code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "skip" ||
			!strings.Contains(code.Findings[0].Text, "("+tag+")") || a.ai.calls != calls+1 {
			t.Fatalf("the tag %s: %+v, %d calls", tag, code, a.ai.calls-calls)
		}
	}
}

// A scenario that changed and still has the words of its case: the lines of
// a scenario are all of its code, so it is approved with no AI call. With a
// shared step in the case this is not so: one line of the scenario stands for
// the lines of the shared step, so the AI reads the scenario.
func TestCodeCheckGherkinSameWords(t *testing.T) {
	a, gh := checkApp(t)
	const file = "features/Pay & go.feature"
	calls := a.ai.calls

	gh.set(file, strings.Replace(payFeature, "  @CHK-TC3\n", "  @CHK-TC3 @smoke\n", 1))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "same" || code.CheckedHow != "words" || code.ApprovedCode != code.Code ||
		!strings.Contains(code.Code, "@smoke") || a.ai.calls != calls {
		t.Fatalf("a changed scenario with the words of its case: %+v, %d calls", code, a.ai.calls-calls)
	}

	// The first step of the case is a shared step with the words of the line. The code did not change: still approved.
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "The shopper opens the cart", Steps: []api.SharedLine{{Action: "Go to the cart"}, {Action: "Wait for the items", Expected: "The items show."}}}}, &sh)
	c, _ := a.caseState(t, 3)
	edit := c.CaseContent
	edit.Steps = append([]api.Step{}, c.Steps...)
	edit.Steps[0] = api.Step{Kind: api.StepShared, SharedNumber: &sh.Number}
	a.must(200, "PUT", "/api/projects/CHK/cases/3", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	if c.CodeCompare != "same" || a.ai.calls != calls {
		t.Fatalf("a shared step with the words of the line: %s, %d calls", c.CodeCompare, a.ai.calls-calls)
	}
	// The scenario changes again, with the same words: the AI reads it now (and says no in this test).
	gh.set(file, strings.Replace(payFeature, "  @CHK-TC3\n", "  @CHK-TC3 @regression\n", 1))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "differs" || code.Findings[0].Kind != "ai" || a.ai.calls != calls+1 ||
		!strings.Contains(a.ai.sent[len(a.ai.sent)-1], "[shared step: The shopper opens the cart]") {
		t.Fatalf("a changed scenario of a case with a shared step: %+v, %d calls", code, a.ai.calls-calls)
	}
}

// A change of the case is checked as a change of the test is: against the
// approved pair of code and case.
func TestCodeCheckOfAChangedCase(t *testing.T) {
	a, _ := checkApp(t)
	calls := a.ai.calls
	save := func(action string) api.Case {
		t.Helper()
		c, _ := a.caseState(t, 1)
		edit := c.CaseContent
		edit.Steps = append([]api.Step{}, c.Steps...)
		edit.Steps[0].Action = action
		a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
		return c
	}
	// Other words in a step: the AI reads the case and the test (and says no in this test).
	a.srv.TakeWake()
	if c := save("Open the basket."); c.CodeCompare != "waiting" {
		t.Fatalf("after a change of a step: %s", c.CodeCompare)
	}
	// The save tells the AI worker that there is work, so the case does not wait for its next round.
	if !a.srv.TakeWake() {
		t.Fatal("a save that starts a check must wake the AI worker")
	}
	a.srv.WorkAll(ctx)
	_, code := a.caseState(t, 1)
	if code.Compare != "differs" || code.Findings[0].Kind != "ai" || a.ai.calls != calls+1 || len(a.reviews(t)) != 1 ||
		!strings.Contains(a.ai.sent[len(a.ai.sent)-1], "There is no approved code yet, or the code did not change: only the guide is new.") {
		t.Fatalf("after the AI read the changed case: %+v", code)
	}
	// The step gets its old words: the approved pair again, at once, with no AI call.
	if c := save("Open the cart."); c.CodeCompare != "same" || a.ai.calls != calls+1 || len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("the approved case again: %s, %d calls, %+v", c.CodeCompare, a.ai.calls-calls, a.inbox(t, "CHK", "").Items)
	}
	// A change that the check does not read (the title, upper case, the dot at the end) asks nothing.
	c, _ := a.caseState(t, 1)
	edit := c.CaseContent
	edit.Title = "Pay with a card on file"
	edit.Steps = append([]api.Step{}, c.Steps...)
	edit.Steps[0].Action = "open the cart"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	if c.CodeCompare != "same" || a.ai.calls != calls+1 {
		t.Fatalf("a change of the title: %s, %d calls", c.CodeCompare, a.ai.calls-calls)
	}
}

// The request of the check to the AI holds the code of the test. A secret
// test data value that is in the code never goes to the model.
func TestCodeCheckSendsNoSecretToTheAI(t *testing.T) {
	a, gh := checkApp(t)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Holds a secret",
		Params: []api.Param{{Key: "word", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"word": "Order confirmed"}}}}}, nil)
	calls := a.ai.calls
	gh.set(checksFile, renamedSpec)
	a.sync(t)
	if a.ai.calls != calls+1 {
		t.Fatalf("the AI must read the renamed step: %d calls", a.ai.calls-calls)
	}
	sent := a.ai.sent[len(a.ai.sent)-1]
	if strings.Contains(sent, "Order confirmed") || strings.Count(sent, "getByText('[secret]')") != 2 || !strings.Contains(sent, "Go to the cart") {
		t.Fatalf("the approved code and the code now must go with no secret value:\n%s", sent)
	}
}

// "Raise an issue": testgem writes the issue from the findings and the case,
// and files it on GitHub. A secret test data value is never in it, and a
// viewer never gets one in a finding.
func TestCodeIssue(t *testing.T) {
	a, gh := checkApp(t)
	lena := a.tester(t)
	// The text of the check that goes away is a secret value of another case.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Holds a secret",
		Params: []api.Param{{Key: "word", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"word": "Order confirmed"}}}}}, nil)

	draftPath, issuePath := "/api/projects/CHK/cases/1/code-issue-draft", "/api/projects/CHK/cases/1/code-issue"
	a.must(409, "POST", draftPath, nil, nil) // the test follows the case
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	_, code := a.caseState(t, 1)
	if !strings.Contains(code.Findings[0].Text, "Order confirmed") {
		t.Fatalf("the admin sees the finding as it is: %+v", code.Findings)
	}

	var draft api.CodeIssue
	lena.must(200, "POST", draftPath, nil, &draft)
	if draft.Title != "The test of CHK-TC1 does not follow its test case" {
		t.Fatalf("the title of the draft: %q", draft.Title)
	}
	for _, want := range []string{"**CHK-TC1 Pay with a saved card**", "- Test: `e2e/pay.spec.ts`", "- Tag: `@CHK-TC1`", "- 1 check is gone", "getByText('[secret]')",
		"1. Open the cart.\n", "2. Select 'Pay now'.\n   - Expected: The order is confirmed.", "/p/CHK/cases/1"} {
		if !strings.Contains(draft.Body, want) {
			t.Fatalf("the draft has no %q:\n%s", want, draft.Body)
		}
	}
	if strings.Contains(draft.Body, "Order confirmed") || a.count(t, `select count(*) from ai_jobs where kind <> 'check_code'`) != 0 {
		t.Fatalf("the draft must hold no secret value and need no AI:\n%s", draft.Body)
	}

	// The person changes the text and files it. The case still waits: the test did not change.
	a.must(422, "POST", issuePath, api.CodeIssue{Title: " ", Body: draft.Body}, nil)
	draft.Title = "Put the order check back"
	lena.must(200, "POST", issuePath, draft, &code)
	if code.IssueURL != "https://github.test/acme/shop/issues/500" || code.Compare != "differs" || len(gh.created) != 1 || gh.created[0]["title"] != "Put the order check back" {
		t.Fatalf("after the issue: %+v, %+v", code, gh.created)
	}

	// A viewer gets no secret value in the findings, the inbox or the log.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	for _, path := range []string{"/api/projects/CHK/cases/1/code", "/api/projects/CHK/inbox", "/api/projects/CHK/code-checks"} {
		_, _, admin := a.get(path)
		_, _, viewer := vic.get(path)
		if !strings.Contains(string(admin), "Order confirmed") || strings.Contains(string(viewer), "Order confirmed") || !strings.Contains(string(viewer), "[secret]") {
			t.Fatalf("%s for a viewer: %s", path, viewer)
		}
	}
	vic.must(403, "POST", draftPath, nil, nil)

	// GitHub refuses, and a project with no GitHub: a message, no issue.
	gh.refuse.Store(true)
	a.must(502, "POST", issuePath, draft, nil)
	gh.refuse.Store(false)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("")}, nil)
	a.must(409, "POST", issuePath, draft, nil)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)

	// The test gets its check back: the warning and the link to the issue go.
	gh.set(checksFile, checksSpec)
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "same" || code.IssueURL != "" {
		t.Fatalf("after the test follows the case again: %+v", code)
	}
}

// At the first start with the new check, testgem takes each test that has the
// words of its case as approved, and gives each other test to the AI.
func TestCodeCheckAfterTheUpgrade(t *testing.T) {
	a, _ := codeApp(t)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
	a.sync(t)
	// The state of an install from before: results of the old compare, no approved copy, no warning.
	for _, sql := range []string{
		`update case_tests set ok_hash = '', ok_text = '', ok_steps = '[]', ok_guide = '', review_pair = '', code_findings = '[]', code_checked_how = ''`,
		`update test_cases set code_compare = 'same', sync_state = 'in_sync' where number = 1`,
		`update test_cases set code_compare = 'differs', sync_state = 'drifted' where number = 2`,
		`delete from ai_suggestions`, `delete from ai_jobs`, `delete from code_checks`,
		`delete from settings where key = 'compare_rule'`,
	} {
		if _, err := a.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	calls := a.ai.calls
	if err := a.srv.RecheckCompareRule(ctx); err != nil {
		t.Fatal(err)
	}
	_, one := a.caseState(t, 1)
	_, two := a.caseState(t, 2)
	if one.Compare != "same" || one.CheckedHow != "words" || one.ApprovedCode != one.Code || two.Compare != "waiting" || a.ai.calls != calls {
		t.Fatalf("after the start: CHK-TC1 %+v, CHK-TC2 %+v", one, two)
	}
	a.srv.WorkAll(ctx)
	if _, two = a.caseState(t, 2); two.Compare != "differs" || a.ai.calls != calls+1 || len(a.reviews(t)) != 1 {
		t.Fatalf("after the AI read CHK-TC2: %+v, %d calls", two, a.ai.calls-calls)
	}
}

// ---- The findings of the code review of 2026-12-21 ---------------------------

// An archived case is not checked, and its warning leaves the AI inbox: no
// answer works for an archived case. A restore brings the warning back.
func TestCodeCheckOfAnArchivedCase(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	if len(a.reviews(t)) != 1 {
		t.Fatalf("a test with one check less: %+v", a.inbox(t, "CHK", "").Items)
	}
	a.must(200, "PATCH", "/api/projects/CHK/cases/1", api.CaseMove{Archived: ptr(true)}, nil)
	if len(a.reviews(t)) != 0 {
		t.Fatalf("the warning of an archived case must go: %+v", a.reviews(t))
	}
	// A check of each case of the project (the switch goes off and on) leaves the archived case alone.
	calls := a.ai.calls
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{ComparePlaywright: ptr(false)}, nil)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{ComparePlaywright: ptr(true)}, nil)
	a.srv.WorkAll(ctx)
	if len(a.reviews(t)) != 0 || a.ai.calls != calls {
		t.Fatalf("an archived case must not be checked: %+v, %d calls", a.reviews(t), a.ai.calls-calls)
	}
	a.must(200, "PATCH", "/api/projects/CHK/cases/1", api.CaseMove{Archived: ptr(false)}, nil)
	if _, code := a.caseState(t, 1); code.Compare != "differs" || len(code.Findings) != 1 || len(a.reviews(t)) != 1 {
		t.Fatalf("after the restore: %+v, %+v", code, a.reviews(t))
	}
}

// The AI gets all of a test, not its first 150 lines: it must not approve a
// change that it did not see. A test that is too long for the AI goes to a
// person.
func TestCodeCheckReadsTheWholeTest(t *testing.T) {
	a, gh := checkApp(t)
	long := func(lines int, last string) string {
		filler := strings.Repeat("    await page.waitForTimeout(1)\n", lines)
		return strings.Replace(checksSpec, "    await page.getByRole('button', { name: 'Pay now' }).click()\n",
			filler+"    await page.getByRole('button', { name: 'Pay now' }).click()"+last+"\n", 1)
	}
	// A test of 200 lines. The AI says no (the fake AI needs "same meaning"), and a lead says that it is fine.
	gh.set(checksFile, long(200, ""))
	a.sync(t)
	_, code := a.caseState(t, 1)
	if code.Compare != "differs" || code.Findings[0].Kind != "ai" {
		t.Fatalf("the long test: %+v", code.Findings)
	}
	a.must(200, "POST", "/api/projects/CHK/cases/1/code-ok", api.CodeAccept{ReviewRev: code.ReviewRev}, nil)
	// A change on line 205. The AI gets that line, and says yes for it.
	calls := a.ai.calls
	gh.set(checksFile, long(200, " // same meaning"))
	a.sync(t)
	sent := a.ai.sent[len(a.ai.sent)-1]
	if _, code = a.caseState(t, 1); code.Compare != "same" || code.CheckedHow != "ai" || a.ai.calls != calls+1 ||
		strings.Count(sent, "waitForTimeout") != 400 || strings.Contains(sent, "testgem cut the code") {
		t.Fatalf("a change after line 150: %s %s, %d calls, %d filler lines sent", code.Compare, code.CheckedHow, a.ai.calls-calls, strings.Count(sent, "waitForTimeout"))
	}
	// 1,600 lines: too long for the AI. A person looks, and the AI is not asked.
	gh.set(checksFile, long(1600, " // same meaning"))
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "differs" || len(code.Findings) != 1 || code.Findings[0].Kind != "too_long" || a.ai.calls != calls+1 || len(a.reviews(t)) != 1 {
		t.Fatalf("a test of 1,600 lines: %s %+v, %d calls", code.Compare, code.Findings, a.ai.calls-calls)
	}
}

// The data table of a step is not in the words of the step, and a value in it
// can be what the step checks. So a changed scenario with a table is not
// approved by its words: the AI reads it.
func TestCodeCheckGherkinDataTable(t *testing.T) {
	a, gh := checkApp(t)
	const file = "features/Pay & go.feature"
	calls := a.ai.calls
	table := func(total string) string {
		return strings.Replace(payFeature, "    And the balance shows\n", "    And the balance shows\n      | Balance | "+total+" |\n", 1)
	}
	gh.set(file, table("$50 /* same meaning */"))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "same" || code.CheckedHow != "ai" || a.ai.calls != calls+1 {
		t.Fatalf("a scenario with a new data table: %s %s, %d calls", code.Compare, code.CheckedHow, a.ai.calls-calls)
	}
	// Another value in the table, the same words: the AI reads it again (and says no in this test).
	gh.set(file, table("$0"))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "differs" || code.Findings[0].Kind != "ai" || a.ai.calls != calls+2 ||
		!strings.Contains(a.ai.sent[len(a.ai.sent)-1], "| Balance | $0 |") {
		t.Fatalf("another value in the data table: %+v, %d calls", code, a.ai.calls-calls)
	}
}

// A report of CI names a test of the case in another file. It is one more
// test of the case: the first test keeps its code, its findings and its
// warning, and the new test is not checked before the sync reads it.
func TestCodeCheckOfATestThatAReportAdds(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	if len(a.reviews(t)) != 1 {
		t.Fatalf("a test with one check less: %+v", a.inbox(t, "CHK", "").Items)
	}
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(api.PlaywrightReport{RunKey: "moved-1", Tests: []api.PlaywrightTest{
		{Title: "new.spec.ts › pays", File: "other/new.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"}}})
	req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", &buf)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
		t.Fatalf("report: %v %v", res, err)
	}
	c, code := a.caseState(t, 1)
	if len(code.Tests) != 2 || code.Tests[1].File != "other/new.spec.ts" || code.Tests[1].Compare != "" ||
		code.File != checksFile || code.Compare != "differs" || c.CodeCompare != "differs" || len(code.Findings) != 1 || len(a.reviews(t)) != 1 {
		t.Fatalf("after the report: %+v, %+v", code, a.reviews(t))
	}
	// A save of the case before the next sync checks nothing new: testgem did not read the new test yet.
	calls := a.ai.calls
	edit := c.CaseContent
	edit.Steps = append([]api.Step{}, c.Steps...)
	edit.Steps[0].Action = "Open the basket."
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, &c)
	a.srv.WorkAll(ctx)
	var other api.CaseCode
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/1/code?test=%d", code.Tests[1].ID), nil, &other)
	if other.Compare != "" || other.Code != "" || other.TestID != code.Tests[1].ID || a.ai.calls != calls {
		t.Fatalf("a save before the sync read the new file: %+v, %d calls", other, a.ai.calls-calls)
	}
	// The approved copy of the first test stays.
	if n := a.count(t, `select count(*) from case_tests where file = 'e2e/pay.spec.ts' and ok_hash <> '' and ok_text <> ''`); n != 1 {
		t.Fatal("the approved copy of the first test must stay")
	}
}

// The undo of an accepted update from the code puts the approved copy back,
// also when the new steps have the words of the scenario (the check that a
// new version starts approves such a scenario by itself).
func TestUndoOfAnUpdatePutsTheApprovedScenarioBack(t *testing.T) {
	a, gh := checkApp(t)
	const file = "features/Pay & go.feature"
	_, first := a.caseState(t, 3)
	gh.set(file, strings.Replace(payFeature, "When the shopper opens the cart", "When the shopper goes to the cart", 1))
	a.sync(t)
	if _, code := a.caseState(t, 3); code.Compare != "differs" || code.ApprovedCode != first.Code {
		t.Fatalf("a scenario with another first line: %+v", code)
	}
	a.must(202, "POST", "/api/projects/CHK/cases/3/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	var update api.Suggestion
	for _, it := range a.proposals(t) {
		if it.Type == "update" {
			update = it
		}
	}
	if update.ID == 0 {
		t.Fatalf("no update from the code: %+v", a.inbox(t, "CHK", "").Items)
	}
	// The person gives the steps the words of the scenario.
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", update.ID), api.SuggestionEdit{
		Title: "Pay with a gift card", Preconditions: []string{"The shopper logs in."}, Steps: []api.Step{
			{Kind: api.StepInline, Action: "The shopper goes to the cart"},
			{Kind: api.StepInline, Action: "The shopper pays with a gift card", Expected: "The order is confirmed.\nThe balance shows."}}}, nil)
	_, code := a.caseState(t, 3)
	if code.Compare != "same" || code.CheckedHow != "update" || code.ApprovedCode != code.Code {
		t.Fatalf("after the accept: %+v", code)
	}
	var row *api.CodeCheck
	for _, k := range a.checks(t, "").Checks {
		if k.CaseNumber == 3 && k.Result == "update" {
			row = &k
		}
	}
	if row == nil || row.OldCode != first.Code || row.NewCode != code.Code {
		t.Fatalf("the log of the accept must keep the approved scenario of before: %+v", row)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", update.ID), nil, nil)
	a.srv.WorkAll(ctx)
	if _, code = a.caseState(t, 3); code.ApprovedCode != first.Code || code.Compare != "differs" {
		t.Fatalf("after the undo: %s, approved:\n%s", code.Compare, code.ApprovedCode)
	}
}

// An issue asks to change the test as it was. After the test changed, a new
// warning does not show that issue as its own.
func TestCodeIssueLinkGoesWithTheCode(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	a.must(200, "POST", "/api/projects/CHK/cases/1/code-issue", api.CodeIssue{Title: "Put the check back", Body: "Text"}, nil)
	if _, code := a.caseState(t, 1); code.IssueURL == "" {
		t.Fatal("the case must name the issue")
	}
	// A sync with the same code keeps the link.
	a.sync(t)
	if _, code := a.caseState(t, 1); code.IssueURL == "" {
		t.Fatal("the link must stay while the test is the same")
	}
	// The developer puts the check back: the test follows the case. Later the check goes away again.
	gh.set(checksFile, checksSpec)
	a.sync(t)
	gh.set(checksFile, oneCheckSpec)
	a.sync(t)
	if _, code := a.caseState(t, 1); code.Compare != "differs" || code.IssueURL != "" || len(a.reviews(t)) != 1 {
		t.Fatalf("a new drift must not show the old issue: %s %q", code.Compare, code.IssueURL)
	}
}

// checksSpec with a login before each test, in the same file.
func hookSpec(login string) string {
	return strings.Replace(checksSpec, "test('pays", "test.beforeEach(async ({ page }) => {\n  "+login+"\n})\n\ntest('pays", 1)
}

// The beforeEach of a file is a part of its tests: the AI gets it, the screens
// show it, and a change of it alone starts a new check.
func TestCodeCheckReadsTheCodeBeforeTheTest(t *testing.T) {
	a, gh := checkApp(t)
	calls := a.ai.calls
	gh.set(checksFile, hookSpec("await login(page) // same meaning"))
	a.sync(t)
	_, code := a.caseState(t, 1)
	first := code.Code
	if a.ai.calls != calls+1 || code.Compare != "same" || code.CheckedHow != "ai" || code.ApprovedCode != code.Code || len(code.Background) != 0 ||
		!strings.HasPrefix(code.Code, "// Before the test\ntest.beforeEach(") || !strings.Contains(code.Code, "\n\n// The test\ntest('pays") || len(code.Steps) != 2 {
		t.Fatalf("a new beforeEach: %d calls, %+v", a.ai.calls-calls, code)
	}
	if sent := a.ai.sent[len(a.ai.sent)-1]; !strings.Contains(sent, "<<<NOW\n// Before the test\ntest.beforeEach(") {
		t.Fatalf("the AI must get the beforeEach: %s", sent)
	}

	// Only the beforeEach changes: the login is gone.
	gh.set(checksFile, hookSpec("await page.goto('/')"))
	a.sync(t)
	_, code = a.caseState(t, 1)
	if a.ai.calls != calls+2 || code.Compare != "differs" || code.ApprovedCode != first || !strings.Contains(code.Code, "goto('/')") {
		t.Fatalf("a change of the beforeEach alone: %d calls, %+v", a.ai.calls-calls, code)
	}
	if sent := a.ai.sent[len(a.ai.sent)-1]; !strings.Contains(sent, "<<<APPROVED\n// Before the test\n") || !strings.Contains(sent, "await login(page)") {
		t.Fatalf("the AI must get the approved beforeEach: %s", sent)
	}
	if k := a.checks(t, "review").Checks[0]; k.OldCode != first || k.NewCode != code.Code {
		t.Fatalf("the log must show the change of the beforeEach: %+v", k)
	}

	// "The test: update the guide": the AI gets the beforeEach apart, and the
	// accept approves the test with it.
	a.must(202, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	if sent := a.ai.sent[len(a.ai.sent)-1]; !strings.Contains(sent, "<<<BEFORE\ntest.beforeEach(") || !strings.Contains(sent, "<<<CODE\ntest('pays") {
		t.Fatalf("the update of the guide: %s", sent)
	}
	for _, it := range a.proposals(t) {
		if it.Type == "update" {
			a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
		}
	}
	if _, code = a.caseState(t, 1); code.Compare != "same" || code.CheckedHow != "update" || code.ApprovedCode != code.Code {
		t.Fatalf("after the accept: %+v", code)
	}
}

// Before 2026-12-23 testgem did not read the beforeEach. After the upgrade an
// approved test and a decision of a person stay, and the AI checks again only
// a test that it said no to.
func TestTheUpgradeToTheCodeBeforeTheTestKeepsDecisions(t *testing.T) {
	a, gh := checkApp(t)
	gh.set(checksFile, hookSpec("await login(page) // same meaning"))
	a.sync(t)
	// The rows as the old version made them: a hash of the test alone.
	old := func() {
		t.Helper()
		_, code := a.caseState(t, 1)
		hash := server.OldCodeHash(code.Code[strings.Index(code.Code, "test('pays"):])
		for _, sql := range []string{
			`update code_checks set new_hash = $2 where test_id = $1 and new_hash = (select code_hash from case_tests where id = $1)`,
			`update case_tests set review_pair = replace(review_pair, code_hash, $2) where id = $1`,
			`update case_tests set ok_background = case when ok_hash = code_hash then '[]' else ok_background end, ok_hash = case when ok_hash = code_hash then $2 else ok_hash end, code_hash = $2, code_background = '[]' where id = $1`,
		} {
			if _, err := a.pool.Exec(ctx, sql, code.TestID, hash); err != nil {
				t.Fatal(err)
			}
		}
	}
	calls := a.ai.calls
	old()
	a.sync(t)
	_, code := a.caseState(t, 1)
	if code.Compare != "same" || a.ai.calls != calls || !strings.Contains(code.ApprovedCode, "login(page)") || code.ApprovedCode != code.Code {
		t.Fatalf("an approved test: %d calls, %+v", a.ai.calls-calls, code)
	}

	// A lead still can say "Not OK" to the check from before, and it stays.
	old()
	a.sync(t)
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/code-checks/%d/not-ok", a.checks(t, "ai_ok").Checks[0].ID), nil, nil)
	old()
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "differs" || code.Findings[0].Kind != "not_ok" || a.ai.calls != calls || len(a.reviews(t)) != 1 {
		t.Fatalf("a test that a lead refused: %d calls, %+v", a.ai.calls-calls, code)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", a.reviews(t)[0].ID), nil, nil)

	// The AI said no: it checks the test again.
	gh.set(checksFile, hookSpec("await page.goto('/')"))
	a.sync(t)
	calls = a.ai.calls
	old()
	a.sync(t)
	if _, code = a.caseState(t, 1); code.Compare != "differs" || a.ai.calls != calls+1 || len(a.reviews(t)) != 1 {
		t.Fatalf("a warning of the AI: %d calls, %+v", a.ai.calls-calls, code)
	}

	// An update of the guide that waits: its accept still approves the test.
	a.must(202, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	a.srv.WorkAll(ctx)
	_, code = a.caseState(t, 1)
	now := server.OldCodeHash(code.Code[strings.Index(code.Code, "test('pays"):])
	raw := dialect(`update ai_suggestions set payload = jsonb_set(payload, '{code_hash}', to_jsonb($1::text)) where payload->>'type' = 'update'`,
		`update ai_suggestions set payload = json_set(payload, '$.code_hash', $1) where payload->>'type' = 'update'`)
	if _, err := a.pool.Exec(ctx, raw, now); err != nil {
		t.Fatal(err)
	}
	old()
	a.sync(t)
	accepted := false
	for _, it := range a.proposals(t) {
		if it.Type == "update" {
			a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
			accepted = true
		}
	}
	if _, code = a.caseState(t, 1); !accepted || code.Compare != "same" || code.CheckedHow != "update" {
		t.Fatalf("an update that waited: %v, %+v", accepted, code)
	}
}
