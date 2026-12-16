package server_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// precondProject makes the project CHK with the shared step CHK-S1 (one
// secret parameter with a default), the folder Checkout with the folder
// Payment inside it, and the case CHK-1 in Payment.
func precondProject(t *testing.T) (a *app, checkout, payment int64) {
	t.Helper()
	a = newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps:  []api.SharedLine{{Action: "Sign in with {password}.", Expected: "The home page shows."}},
		Params: []api.SharedParam{{Key: "password", Type: api.ParamSecret, Default: "hunter2-long"}}}}, nil)
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase}, &f)
	checkout = f.ID
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, ParentID: &checkout}, &f)
	payment = f.ID
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &payment, CaseContent: api.CaseContent{Title: "Pay with a saved card",
		Preconditions: []api.Precondition{{Text: "  A card is\n saved. ", Steps: []api.Step{{Kind: api.StepInline, Action: "Add the card.", Expected: "It shows."}}}},
		Steps:         []api.Step{{Kind: api.StepInline, Action: "Pay.", Expected: "Paid."}}}}, nil)
	return a, checkout, payment
}

func one(n int) *int { return &n }

func folderOf(t *testing.T, c *client, id int64) api.Folder {
	t.Helper()
	var folders []api.Folder
	c.must(200, "GET", "/api/projects/CHK/folders", nil, &folders)
	for _, f := range folders {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no folder %d", id)
	return api.Folder{}
}

func setFolderPreconds(c *client, want int, id int64, rev int, list []api.Precondition) {
	c.t.Helper()
	c.must(want, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", id), api.FolderUpdate{Preconditions: &list, PreconditionsRev: &rev}, nil)
}

// Each case in a folder, and in the folders inside it, gets the preconditions
// of the folder, the top folder first. They are not part of the case.
func TestFolderPreconditions(t *testing.T) {
	a, checkout, payment := precondProject(t)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{
		{Text: "The shop is open.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}},
		{Text: "", Steps: []api.Step{}}, // an empty line goes away
	})
	setFolderPreconds(a.client, 204, payment, 0, []api.Precondition{{Text: "The bank page works.", Steps: []api.Step{}}})

	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if len(c.Preconditions) != 1 || c.Preconditions[0].Text != "A card is saved." || c.Preconditions[0].Steps[0].Action != "Add the card." {
		t.Fatalf("the own preconditions: %+v", c.Preconditions)
	}
	fp := c.FolderPreconditions
	if len(fp) != 2 || fp[0].Text != "The shop is open." || fp[0].FolderName != "Checkout" || fp[1].Text != "The bank page works." || fp[1].FolderName != "Payment" {
		t.Fatalf("the folder preconditions: %+v", fp)
	}
	if fp[0].Steps[0].Shared == nil || fp[0].Steps[0].Shared.Title != "Sign in" {
		t.Errorf("a shared step in the setup steps of a folder needs its content: %+v", fp[0].Steps[0])
	}

	// A save of the case ignores the folder preconditions, and keeps them out of the case.
	c.Title = "Pay with a saved Visa card"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if len(c.Preconditions) != 1 || len(c.FolderPreconditions) != 2 {
		t.Fatalf("after a save: own %+v, folder %+v", c.Preconditions, c.FolderPreconditions)
	}

	// A viewer gets the mask for the secret default of the shared step.
	viewer, _ := a.member(t, "Vic", api.RoleViewer)
	var seen api.Case
	viewer.must(200, "GET", "/api/projects/CHK/cases/1", nil, &seen)
	if d := seen.FolderPreconditions[0].Steps[0].Shared.Params[0].Default; d == "hunter2-long" {
		t.Error("a viewer gets the secret default of a shared step in a folder precondition")
	}
	if d := folderOf(t, viewer, checkout).Preconditions[0].Steps[0].Shared.Params[0].Default; d == "hunter2-long" {
		t.Error("a viewer gets the secret default in the list of folders")
	}
	viewer.must(403, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", checkout), api.FolderUpdate{}, nil)

	// The count of changes protects a save from the change of another member.
	f := folderOf(t, a.client, checkout)
	if f.PreconditionsRev != 1 {
		t.Fatalf("the count of changes is %d, want 1", f.PreconditionsRev)
	}
	setFolderPreconds(a.client, 409, checkout, 0, []api.Precondition{{Text: "Old screen.", Steps: []api.Step{}}})
	// The same list again is no change.
	setFolderPreconds(a.client, 204, checkout, 1, f.Preconditions)
	if got := folderOf(t, a.client, checkout).PreconditionsRev; got != 1 {
		t.Errorf("a save with no change counted a change: %d", got)
	}
	// The count is needed.
	list := []api.Precondition{{Text: "The shop is open.", Steps: []api.Step{}}}
	a.must(422, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", checkout), api.FolderUpdate{Preconditions: &list}, nil)
	// Setup steps with no text, and a shared step that is not there, are refused.
	setFolderPreconds(a.client, 422, checkout, 1, []api.Precondition{{Text: " ", Steps: []api.Step{{Kind: api.StepInline, Action: "Open."}}}})
	setFolderPreconds(a.client, 422, checkout, 1, []api.Precondition{{Text: "Open.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(9)}}}})
	setFolderPreconds(a.client, 422, checkout, 1, []api.Precondition{{Text: strings.Repeat("x", 501), Steps: []api.Step{}}})

	// The History tab of a case lists the changes since the case was made.
	var changes []api.FolderChange
	a.must(200, "GET", "/api/projects/CHK/cases/1/folder-changes", nil, &changes)
	if len(changes) != 2 {
		t.Fatalf("the folder changes since the case was made: %+v", changes)
	}
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &payment, CaseContent: api.CaseContent{Title: "Pay later",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay."}}}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/2/folder-changes", nil, &changes)
	if len(changes) != 0 {
		t.Errorf("a new case lists the folder changes from before it was made: %+v", changes)
	}

	// A tester changes them. The History tab of the case lists the change.
	lena := a.tester(t)
	setFolderPreconds(lena, 204, checkout, 1, []api.Precondition{{Text: "The shop is open in the EU.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}}})
	a.must(200, "GET", "/api/projects/CHK/cases/1/folder-changes", nil, &changes)
	if len(changes) != 3 || changes[0].FolderName != "Checkout" || changes[0].Author == nil || changes[0].Author.Name != "Lena" {
		t.Fatalf("the folder changes of the case: %+v", changes)
	}
	if ch := changes[0].Changes; len(ch) != 1 || ch[0].Field != "Precondition 1" || !strings.HasPrefix(ch[0].Old, "The shop is open.") ||
		!strings.HasPrefix(ch[0].New, "The shop is open in the EU.") {
		t.Errorf("the lines of the change: %+v", ch)
	}
	if changes[1].FolderName != "Payment" {
		t.Errorf("the change of the folder inside: %+v", changes[1])
	}
	// A change of the setup steps only, with the same text, is a change too.
	setFolderPreconds(lena, 204, checkout, 2, []api.Precondition{{Text: "The shop is open in the EU.", Steps: []api.Step{{Kind: api.StepInline, Action: "Open the shop.", Expected: "It is open."}}}})
	a.must(200, "GET", "/api/projects/CHK/cases/1/folder-changes", nil, &changes)
	if len(changes) != 4 {
		t.Fatalf("a change of the setup steps only is not listed: %+v", changes)
	}
	if ch := changes[0].Changes; len(ch) != 1 || ch[0].Field != "Precondition 1" || !strings.Contains(ch[0].New, "Setup 1: Open the shop.") ||
		strings.Contains(ch[0].Old, "Open the shop.") {
		t.Errorf("the lines of a change of the setup steps: %+v", ch)
	}

	// A folder of shared steps has no preconditions.
	var shared api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Logins", Kind: api.FolderShared}, &shared)
	setFolderPreconds(a.client, 422, shared.ID, 0, []api.Precondition{{Text: "Open.", Steps: []api.Step{}}})

	// A case with no folder gets none.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Browse",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Look."}}}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/3", nil, &c)
	if len(c.FolderPreconditions) != 0 || len(c.Preconditions) != 0 {
		t.Errorf("a case with no folder: %+v %+v", c.Preconditions, c.FolderPreconditions)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/3/folder-changes", nil, &changes)
	if len(changes) != 0 {
		t.Errorf("a case with no folder has folder changes: %+v", changes)
	}
}

// A run copies the preconditions of the folders (the top folder first), then
// the own ones, with the shared steps written out. A tester marks each one met or not met.
func TestRunPreconditions(t *testing.T) {
	a, checkout, payment := precondProject(t)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "The shop is open.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}}})
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
	path := fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number)
	a.must(200, "GET", path, nil, &run)
	pre := run.Items[0].Preconditions
	// The ones of the folders come first.
	if len(pre) != 2 || pre[0].Text != "The shop is open." || pre[0].Folder != "Checkout" || pre[1].Text != "A card is saved." || pre[1].Folder != "" {
		t.Fatalf("the preconditions of the run item: %+v", pre)
	}
	if s := pre[0].Steps; len(s) != 1 || s[0].Action != "Sign in with {password}." || s[0].SharedTitle != "Sign in" {
		t.Errorf("the setup steps of a folder precondition: %+v", s)
	}
	if d := run.Items[0].Defaults["password"]; d != "hunter2-long" {
		t.Errorf("the default of the shared step in a setup step: %q", d)
	}

	// An open run does not change when the folder changes.
	setFolderPreconds(a.client, 204, checkout, 1, []api.Precondition{})
	a.must(200, "GET", path, nil, &run)
	if len(run.Items[0].Preconditions) != 2 {
		t.Errorf("an open run changed with its folder: %+v", run.Items[0].Preconditions)
	}

	result := run.Items[0].Results[0].ID
	resultPath := fmt.Sprintf("%s/results/%d", path, result)
	a.must(200, "PUT", resultPath, api.ResultUpdate{Status: "blocked", PreMarks: map[string]string{"1": "not_met", "0": "met", "2": "maybe"}}, &run)
	if m := run.Items[0].Results[0].PreMarks; len(m) != 2 || m["0"] != "met" || m["1"] != "not_met" {
		t.Fatalf("the marks: %v", m)
	}
	// No marks keep the marks (a client that does not know them).
	a.must(200, "PUT", resultPath, api.ResultUpdate{Status: "failed", Actual: new("No bank page.")}, &run)
	if m := run.Items[0].Results[0].PreMarks; m["1"] != "not_met" {
		t.Errorf("a save with no marks removed them: %v", m)
	}
	// An empty map removes them.
	var cleared api.Run
	a.must(200, "PUT", resultPath, map[string]any{"status": "failed", "actual": "", "step_marks": map[string]string{}, "pre_marks": map[string]string{}}, &cleared)
	if m := cleared.Items[0].Results[0].PreMarks; len(m) != 0 {
		t.Errorf("an empty map must remove the marks: %v", m)
	}
	a.must(422, "PUT", resultPath, api.ResultUpdate{Status: "failed", PreMarks: map[string]string{"first": "met"}}, nil)
	a.must(422, "PUT", resultPath, api.ResultUpdate{Status: "failed", PreMarks: map[string]string{"01": "met"}}, nil)

	// A new run lists the top folder first, then the folder inside it, then the case.
	setFolderPreconds(a.client, 204, checkout, 2, []api.Precondition{{Text: "The shop is open."}})
	setFolderPreconds(a.client, 204, payment, 0, []api.Precondition{{Text: "The bank page is up."}})
	var second api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round 2"}, &second)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", second.Number), nil, &second)
	got := []string{}
	for _, p := range second.Items[0].Preconditions {
		got = append(got, p.Folder+": "+p.Text)
	}
	if want := []string{"Checkout: The shop is open.", "Payment: The bank page is up.", ": A card is saved."}; !slices.Equal(got, want) {
		t.Errorf("the order of the preconditions of a new run: %q, want %q", got, want)
	}
}

// A shared step in a setup step counts as a use: in the count, in "Used in",
// in the delete, and in "Convert back to steps".
func TestSharedStepInSetupSteps(t *testing.T) {
	a, checkout, _ := precondProject(t)
	// CHK-1 uses CHK-S1 in a setup step only.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	c.Preconditions[0].Steps = append(c.Preconditions[0].Steps, api.Step{Kind: api.StepShared, SharedNumber: one(1)})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)

	var x api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &x)
	if x.UsedIn != 1 {
		t.Errorf("used_in counts %d cases, want 1 (a setup step)", x.UsedIn)
	}
	var usage []api.SharedUsage
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1/usage", nil, &usage)
	if len(usage) != 1 || usage[0].Number != 1 {
		t.Errorf("Used in: %+v", usage)
	}
	a.must(409, "DELETE", "/api/projects/CHK/shared-steps/1", nil, nil)

	// A change of the shared step shows in the History tab of the case.
	x.Title = "Sign in as a customer"
	a.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: x.Version, SharedContent: x.SharedContent}, &x)
	var sharedChanges []api.SharedChange
	a.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &sharedChanges)
	if len(sharedChanges) != 1 {
		t.Errorf("the shared step changes of a case with the shared step in a setup step: %+v", sharedChanges)
	}

	// A folder that uses it blocks the delete too, also with no case.
	c.Preconditions[0].Steps = c.Preconditions[0].Steps[:1]
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "Signed in.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}}})
	var e struct{ Error string }
	if got := a.do("DELETE", "/api/projects/CHK/shared-steps/1", nil, &e); got != 409 || !strings.Contains(e.Error, "Checkout") {
		t.Errorf("a delete of a shared step that a folder uses: %d %q", got, e.Error)
	}

	// Convert back to steps writes the lines into the setup steps of the case and of the folder.
	c.Preconditions[0].Steps = append(c.Preconditions[0].Steps, api.Step{Kind: api.StepShared, SharedNumber: one(1)})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	var out api.CaseBulkResult
	a.must(200, "POST", "/api/projects/CHK/shared-steps/1/inline", nil, &out)
	if out.Cases != 1 {
		t.Errorf("inline changed %d cases, want 1", out.Cases)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if s := c.Preconditions[0].Steps; len(s) != 2 || s[1].Kind != api.StepInline || s[1].Action != "Sign in with {password}." {
		t.Errorf("the setup steps of the case after inline: %+v", s)
	}
	f := folderOf(t, a.client, checkout)
	// A folder has no parameters, and a secret default never goes into the text.
	if s := f.Preconditions[0].Steps; len(s) != 1 || s[0].Kind != api.StepInline || s[0].Action != "Sign in with {password}." {
		t.Errorf("the setup steps of the folder after inline: %+v", s)
	}
	if f.PreconditionsRev != 2 {
		t.Errorf("inline must count a change of the folder: %d", f.PreconditionsRev)
	}
}

// A project with a folder whose setup steps use a shared step can be deleted.
func TestDeleteProjectWithFolderSetupSteps(t *testing.T) {
	a, checkout, _ := precondProject(t)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "Signed in.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}}})
	a.must(204, "DELETE", "/api/projects/CHK?confirm=Checkout+Web", nil, nil)
}

// The backup has the preconditions of each folder.
func TestBackupHasFolderPreconditions(t *testing.T) {
	a, checkout, _ := precondProject(t)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "The shop is open.", Steps: []api.Step{}}})
	var b struct {
		Folders []struct {
			Name          string
			Preconditions []api.Precondition
		}
		Cases []struct {
			Versions []struct {
				Content api.CaseContent
			}
		}
	}
	a.must(200, "GET", "/api/projects/CHK/backup", nil, &b)
	found := false
	for _, f := range b.Folders {
		if f.Name == "Checkout" && len(f.Preconditions) == 1 && f.Preconditions[0].Text == "The shop is open." {
			found = true
		}
	}
	if !found {
		t.Errorf("the backup has no folder preconditions: %+v", b.Folders)
	}
}

// The model gets the preconditions of the folders, named as such, so it does
// not copy them into a case.
func TestAIGetsFolderPreconditions(t *testing.T) {
	a, _, payment := precondProject(t)
	a.setKey(t)
	setFolderPreconds(a.client, 204, payment, 0, []api.Precondition{{Text: "The bank page works.",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Open the bank test page."}}}})

	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more.", FolderID: &payment}, nil)
	a.srv.WorkAll(context.Background())
	if len(a.ai.sent) == 0 || !strings.Contains(a.ai.sent[len(a.ai.sent)-1], "- The bank page works. (from the folder Payment, not a part of the case)") {
		t.Errorf("a draft into the folder must name its preconditions: %v", a.ai.sent)
	}

	a.must(202, "POST", "/api/projects/CHK/cases/1/step-suggestions", api.StepRequest{Text: "Pay with the saved card."}, nil)
	a.srv.WorkAll(context.Background())
	last := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(last, "- A card is saved.") || !strings.Contains(last, "setup 1. Add the card. -> It shows.") ||
		!strings.Contains(last, "- The bank page works. (from the folder Payment") {
		t.Errorf("the \"/\" command must get the own and the folder preconditions: %s", last)
	}
}

// The migration makes one precondition of each line of the old text, with no
// limit. Such a case must still save: the limits are for new and changed
// preconditions only.
func TestOldPreconditionsOverTheLimits(t *testing.T) {
	a, _, _ := precondProject(t)
	ctx := context.Background()
	long := strings.Repeat("y", 600)
	// As the migration does: a long line and 55 lines in the current version.
	if _, err := a.pool.Exec(ctx, `
		insert into case_version_preconds (version_id, position, text)
		select c.current_version_id, 1, $1 from test_cases c where c.number = 1`, long); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(ctx, `
		with recursive g (n) as (select 2 union all select n + 1 from g where n < 54)
		insert into case_version_preconds (version_id, position, text)
		select c.current_version_id, g.n, 'Line ' || g.n from test_cases c, g where c.number = 1`); err != nil {
		t.Fatal(err)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if len(c.Preconditions) != 55 {
		t.Fatalf("the case needs 55 preconditions: %d", len(c.Preconditions))
	}

	// A change of a step only: the save works, and the lines stay.
	c.Steps[0].Action = "Pay now."
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if len(c.Preconditions) != 55 || c.Preconditions[1].Text != long {
		t.Fatalf("the old preconditions must stay: %d", len(c.Preconditions))
	}
	// A bulk change and a restore work too.
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1}, Priority: "high"}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/1/restore", api.RestoreRequest{Version: 1}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/1/restore", api.RestoreRequest{Version: 2}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)

	// A new long line, a changed long line, and one more line are refused.
	save := func(want int, list []api.Precondition) {
		t.Helper()
		in := c.CaseContent
		in.Preconditions = list
		a.must(want, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	}
	with := func(p ...api.Precondition) []api.Precondition {
		return append(append([]api.Precondition{}, c.Preconditions...), p...)
	}
	save(422, with(api.Precondition{Text: strings.Repeat("z", 501), Steps: []api.Step{}}))
	changed := with()
	changed[1].Text = long + "z"
	save(422, changed)
	save(422, with(api.Precondition{Text: "One more.", Steps: []api.Step{}}))
	// One line less is fine.
	save(200, c.Preconditions[:54])
}

// "Convert back to steps" writes the lines of a shared step into the setup
// steps of a folder. The text of a folder is the same for each case in it, and
// a run fills {name} from the data row of the case. So a {name} that each case
// has as test data stays, a {name} that no case has gets its default, and a
// {name} that only some cases have stops the convert: one text cannot be right
// for all of them.
func TestConvertSharedStepInFolderKeepsRowValues(t *testing.T) {
	a, checkout, _ := precondProject(t)
	var card api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Add a card",
		Steps:  []api.SharedLine{{Action: "Add the card {card}.", Expected: "It shows."}},
		Params: []api.SharedParam{{Key: "card", Type: api.ParamText, Default: "visa"}}}}, &card)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "A card is saved.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &card.Number}}}})

	// CHK-1 has the card as test data. CHK-2, in the same folder tree, does not.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	in := c.CaseContent
	in.Params = []api.Param{{Key: "card", Type: api.ParamText}}
	in.Rows = []api.DataRow{{Values: map[string]string{"card": "amex"}}, {Values: map[string]string{"card": "visa"}}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, &c)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &checkout, CaseContent: api.CaseContent{Title: "Pay later",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay later."}}}}, nil)

	path := fmt.Sprintf("/api/projects/CHK/shared-steps/%d/inline", card.Number)
	var e struct{ Error string }
	if got := a.do("POST", path, nil, &e); got != 409 || !strings.Contains(e.Error, "{card} is test data in CHK-TC1 but not in CHK-TC2") ||
		!strings.Contains(e.Error, "Checkout") {
		t.Fatalf("a {name} that only some cases have must stop the convert: %d %q", got, e.Error)
	}
	if f := folderOf(t, a.client, checkout); f.Preconditions[0].Steps[0].Kind != api.StepShared || f.PreconditionsRev != 1 {
		t.Fatalf("a refused convert changed the folder: %+v", f.Preconditions)
	}

	// Each case has the card now: the {name} stays, so each row gets its own card.
	var c2 api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c2)
	in = c2.CaseContent
	in.Params = []api.Param{{Key: "card", Type: api.ParamText}}
	in.Rows = []api.DataRow{{Values: map[string]string{"card": "mastercard"}}}
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: c2.Version, CaseContent: in}, nil)
	a.must(200, "POST", path, nil, nil)
	if s := folderOf(t, a.client, checkout).Preconditions[0].Steps; len(s) != 1 || s[0].Action != "Add the card {card}." {
		t.Fatalf("the folder must keep {card} for the rows of the cases: %+v", s)
	}

	// A folder where no case has the card gets the default, as before.
	var other api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Refunds", Kind: api.FolderCase}, &other)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Add a card again",
		Steps:  []api.SharedLine{{Action: "Add the card {card}."}},
		Params: []api.SharedParam{{Key: "card", Type: api.ParamText, Default: "visa"}}}}, &card)
	setFolderPreconds(a.client, 204, other.ID, 0, []api.Precondition{{Text: "A card is saved.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &card.Number}}}})
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &other.ID, CaseContent: api.CaseContent{Title: "Refund",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Refund."}}}}, nil)
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/shared-steps/%d/inline", card.Number), nil, nil)
	if s := folderOf(t, a.client, other.ID).Preconditions[0].Steps; len(s) != 1 || s[0].Action != "Add the card visa." {
		t.Fatalf("a folder where no case has {card} must get the default: %+v", s)
	}
}

// The History tab of a case shows the lines that changed in a folder: a new
// first line is one added line, not a change of each line after it.
func TestFolderChangeLinesMatchByText(t *testing.T) {
	a, checkout, _ := precondProject(t)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "A.", Steps: []api.Step{}}, {Text: "B.", Steps: []api.Step{}}})
	setFolderPreconds(a.client, 204, checkout, 1, []api.Precondition{{Text: "X.", Steps: []api.Step{}}, {Text: "A.", Steps: []api.Step{}}, {Text: "B.", Steps: []api.Step{}}})
	var changes []api.FolderChange
	a.must(200, "GET", "/api/projects/CHK/cases/1/folder-changes", nil, &changes)
	if len(changes) != 2 {
		t.Fatalf("the folder changes: %+v", changes)
	}
	if c := changes[0]; c.Summary != "added 1" || len(c.Changes) != 1 || c.Changes[0].Field != "Precondition 1" || c.Changes[0].Old != "" || c.Changes[0].New != "X." {
		t.Errorf("a new first line: %q %+v", c.Summary, c.Changes)
	}
	// A removed line has the place that it had.
	setFolderPreconds(a.client, 204, checkout, 2, []api.Precondition{{Text: "X.", Steps: []api.Step{}}, {Text: "B.", Steps: []api.Step{}}})
	a.must(200, "GET", "/api/projects/CHK/cases/1/folder-changes", nil, &changes)
	if c := changes[0]; c.Summary != "removed 1" || len(c.Changes) != 1 || c.Changes[0].Field != "Precondition 2" || c.Changes[0].Old != "A." || c.Changes[0].New != "" {
		t.Errorf("a removed line: %q %+v", c.Summary, c.Changes)
	}
}

// A rename and a change of the preconditions in one request: the activity log
// names the folder with its new name.
func TestFolderRenameAndPreconditionsLogNewName(t *testing.T) {
	a, checkout, _ := precondProject(t)
	name, rev := "Payment flow", 0
	list := []api.Precondition{{Text: "The shop is open.", Steps: []api.Step{}}}
	a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", checkout), api.FolderUpdate{Name: &name, Preconditions: &list, PreconditionsRev: &rev}, nil)
	if n := a.count(t, `select count(*) from activity where text = 'Changed the preconditions of the folder Payment flow'`); n != 1 {
		t.Errorf("the log must name the folder with its new name: %d", n)
	}
}

// A folder of another project is not found, and a delete with its ID reads
// nothing of that project.
func TestDeleteFolderOfAnotherProject(t *testing.T) {
	a, checkout, _ := precondProject(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	a.must(404, "DELETE", fmt.Sprintf("/api/projects/OTH/folders/%d", checkout), nil, nil)
	folderOf(t, a.client, checkout) // still there
}

// A precondition can be a shared step. It shows the current title of the
// shared step, in a case, in a folder and in a run, and "Convert back to
// steps" turns it into a plain precondition with the lines as setup steps.
func TestSharedStepPrecondition(t *testing.T) {
	a, checkout, _ := precondProject(t)
	shared := func(text string) api.Precondition {
		return api.Precondition{Text: text, SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}}
	}

	// In a case: the text that the request sends does not count; the title does.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	in := c.CaseContent
	in.Preconditions = append(in.Preconditions, shared("anything"))
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, &c)
	if p := c.Preconditions; len(p) != 2 || !p[1].SharedStep || p[1].Text != "Sign in" || len(p[1].Steps) != 1 || p[1].Steps[0].Shared == nil {
		t.Fatalf("the precondition that is a shared step: %+v", p)
	}
	version := c.Version

	// Its setup steps must be that one shared step.
	bad := []api.Precondition{
		{Text: "Sign in", SharedStep: true, Steps: []api.Step{}},
		{Text: "Sign in", SharedStep: true, Steps: []api.Step{{Kind: api.StepInline, Action: "Sign in."}}},
		{Text: "Sign in", SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}, {Kind: api.StepShared, SharedNumber: one(1)}}},
	}
	for _, p := range bad {
		in := c.CaseContent
		in.Preconditions = []api.Precondition{p}
		a.must(422, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	}

	// In a folder.
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{shared("")})
	if p := folderOf(t, a.client, checkout).Preconditions; len(p) != 1 || !p[0].SharedStep || p[0].Text != "Sign in" {
		t.Fatalf("the folder precondition that is a shared step: %+v", p)
	}

	// A new title of the shared step shows at once, with no new version of the case.
	var x api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &x)
	x.Title = "Sign in as a customer"
	a.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: x.Version, SharedContent: x.SharedContent}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != version || c.Preconditions[1].Text != "Sign in as a customer" || c.FolderPreconditions[0].Text != "Sign in as a customer" {
		t.Fatalf("after a new title: version %d (was %d), own %+v, folder %+v", c.Version, version, c.Preconditions, c.FolderPreconditions)
	}
	// A save with no change of the case makes no version, also with the new title.
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if c.Version != version {
		t.Errorf("a save with no change made version %d", c.Version)
	}

	// The shared step is in use, so it cannot be deleted.
	a.must(409, "DELETE", "/api/projects/CHK/shared-steps/1", nil, nil)

	// A run copies the title, the mark and the lines.
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	pre := run.Items[0].Preconditions
	// The one of the folder comes first, then the ones of the case.
	if len(pre) != 3 || !pre[0].SharedStep || pre[0].Folder != "Checkout" || !pre[2].SharedStep || pre[2].Text != "Sign in as a customer" || pre[2].Folder != "" ||
		len(pre[2].Steps) != 1 || pre[2].Steps[0].Action != "Sign in with {password}." {
		t.Fatalf("the preconditions of the run item: %+v", pre)
	}
	if pre[1].SharedStep {
		t.Errorf("a plain precondition has the mark in the run: %+v", pre[1])
	}

	// Convert back to steps: the precondition keeps the title as its text, and gets the lines.
	a.must(200, "POST", "/api/projects/CHK/shared-steps/1/inline", nil, nil)
	var after api.Case // a new value: a field that the answer leaves out must not keep an old value
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &after)
	if p := after.Preconditions[1]; p.SharedStep || p.Text != "Sign in as a customer" || len(p.Steps) != 1 || p.Steps[0].Kind != api.StepInline {
		t.Errorf("the case precondition after the convert: %+v", p)
	}
	if p := folderOf(t, a.client, checkout).Preconditions[0]; p.SharedStep || p.Text != "Sign in as a customer" || len(p.Steps) != 1 || p.Steps[0].Kind != api.StepInline {
		t.Errorf("the folder precondition after the convert: %+v", p)
	}
}

// A shared step that only a folder uses as a precondition cannot be deleted,
// and the refusal says what to do: the line has no setup steps to open.
func TestDeleteSharedStepOfAFolderPrecondition(t *testing.T) {
	a, checkout, _ := precondProject(t)
	var x api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Accept the cookies",
		Steps: []api.SharedLine{{Action: "Click Accept."}}}}, &x)
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &x.Number}}}})
	var refused struct{ Error string }
	a.must(409, "DELETE", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", x.Number), nil, &refused)
	if want := "The preconditions of the folder Checkout use this shared step. First delete those preconditions, or take the shared step out of their setup steps."; refused.Error != want {
		t.Fatalf("the refusal:\n got %q\nwant %q", refused.Error, want)
	}
}

// A new order of the preconditions is a change: of the case (a new version)
// and of the folder (one more change, "moved" in its history). Each line keeps
// its setup steps and its mark. An open run keeps the order that it started
// with, and its marks; a new run gets the new order.
func TestReorderPreconditions(t *testing.T) {
	a, checkout, _ := precondProject(t)
	// A stored line over the limit of 500 characters, as the migration made it: a move does not trip the limit.
	long := strings.Repeat("y", 600)
	if _, err := a.pool.Exec(context.Background(), `
		insert into case_version_preconds (version_id, position, text)
		select c.current_version_id, 1, $1 from test_cases c where c.number = 1`, long); err != nil {
		t.Fatal(err)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	in := c.CaseContent
	in.Preconditions = append(in.Preconditions, api.Precondition{Text: "Sign in", SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, &c)
	if len(c.Preconditions) != 3 {
		t.Fatalf("the case needs 3 preconditions: %+v", c.Preconditions)
	}

	// A run starts with the old order, and the tester marks the first line.
	var old api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Before"}, &old)
	oldPath := fmt.Sprintf("/api/projects/CHK/runs/%d", old.Number)
	a.must(200, "GET", oldPath, nil, &old)
	a.must(200, "PUT", fmt.Sprintf("%s/results/%d", oldPath, old.Items[0].Results[0].ID), api.ResultUpdate{Status: "blocked", PreMarks: map[string]string{"0": "not_met"}}, nil)

	// The new order: the shared step first, the line with setup steps last.
	version := c.Version
	in = c.CaseContent
	p := c.Preconditions
	in.Preconditions = []api.Precondition{p[2], p[1], p[0]}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: in}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != version+1 {
		t.Errorf("a new order must make a version: %d, was %d", c.Version, version)
	}
	got := c.Preconditions
	if len(got) != 3 || !got[0].SharedStep || got[0].Text != "Sign in" || got[0].Steps[0].Shared == nil || got[1].Text != long ||
		got[2].Text != "A card is saved." || got[2].SharedStep || len(got[2].Steps) != 1 || got[2].Steps[0].Action != "Add the card." {
		t.Fatalf("the preconditions in the new order: %+v", got)
	}

	// The open run keeps its copy, and its mark stays on its line.
	a.must(200, "GET", oldPath, nil, &old)
	if pre := old.Items[0].Preconditions; len(pre) != 3 || pre[0].Text != "A card is saved." || pre[2].Text != "Sign in" {
		t.Errorf("an open run changed with the order of the case: %+v", pre)
	}
	if m := old.Items[0].Results[0].PreMarks; m["0"] != "not_met" {
		t.Errorf("the marks of the open run: %v", m)
	}
	var cur api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "After"}, &cur)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", cur.Number), nil, &cur)
	if pre := cur.Items[0].Preconditions; len(pre) != 3 || pre[0].Text != "Sign in" || !pre[0].SharedStep || pre[2].Text != "A card is saved." {
		t.Errorf("a new run needs the new order: %+v", pre)
	}

	// A folder: the new order saves, counts as a change, and its history says "moved".
	x := api.Precondition{Text: "The shop is open.", Steps: []api.Step{{Kind: api.StepInline, Action: "Open the shop."}}}
	y := api.Precondition{Text: "Sign in", SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}}}
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{x, y})
	setFolderPreconds(a.client, 204, checkout, 1, []api.Precondition{y, x})
	f := folderOf(t, a.client, checkout)
	if f.PreconditionsRev != 2 {
		t.Errorf("a new order must count as a change: %d", f.PreconditionsRev)
	}
	if fp := f.Preconditions; len(fp) != 2 || !fp[0].SharedStep || fp[1].Text != "The shop is open." || fp[1].Steps[0].Action != "Open the shop." {
		t.Fatalf("the folder preconditions in the new order: %+v", fp)
	}
	var changes []api.FolderChange
	a.must(200, "GET", "/api/projects/CHK/cases/1/folder-changes", nil, &changes)
	if len(changes) != 2 || changes[0].Summary != "moved 1" {
		t.Fatalf("the folder change of a new order: %+v", changes)
	}
	if ch := changes[0].Changes; len(ch) != 1 || ch[0].Field != "Precondition 1 → 2" || ch[0].Old != ch[0].New || !strings.HasPrefix(ch[0].New, "The shop is open.") {
		t.Errorf("the line of a move: %+v", ch)
	}
}
