package server_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// runListProject makes the folders Checkout (with Cards inside) and Account,
// and a run with one case in each of them and one in no folder.
func runListProject(t *testing.T) (a *app, folders map[string]int64) {
	t.Helper()
	a = newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	folders = map[string]int64{}
	add := func(name string, parent *int64) {
		var f api.Folder
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: name, ParentID: parent, Kind: api.FolderCase}, &f)
		folders[name] = f.ID
	}
	add("Checkout", nil)
	top := folders["Checkout"]
	add("Cards", &top)
	add("Account", nil)
	add("Empty", nil)
	step := []api.Step{{Kind: api.StepInline, Action: "Pay.", Expected: "Paid."}}
	for _, c := range []struct{ title, folder string }{
		{"No folder", ""}, {"In cards", "Cards"}, {"In account", "Account"}, {"In checkout", "Checkout"},
	} {
		in := api.CaseCreate{CaseContent: api.CaseContent{Title: c.title, Steps: step}}
		if id, ok := folders[c.folder]; ok {
			in.FolderID = &id
		}
		a.must(201, "POST", "/api/projects/CHK/cases", in, nil)
	}
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "All"}, nil)
	return a, folders
}

func listTitles(l api.RunList) (items, folders []string) {
	for _, i := range l.Items {
		items = append(items, i.Title)
	}
	for _, f := range l.Folders {
		folders = append(folders, f.Name)
	}
	return items, folders
}

// The list of a run is in the order of the folder tree (by name, so Account
// before Checkout, which was made first), and follows a case
// that moves to another folder.
func TestRunListFollowsTheFolders(t *testing.T) {
	a, folders := runListProject(t)
	var l api.RunList
	a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
	items, names := listTitles(l)
	if want := []string{"In account", "In checkout", "In cards", "No folder"}; !reflect.DeepEqual(items, want) {
		t.Errorf("the cases: got %q, want %q", items, want)
	}
	if want := []string{"Account", "Checkout", "Cards"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the folders: got %q, want %q (no folder without a case)", names, want)
	}
	if l.Counts.Untested != 4 || l.Number != 1 || len(l.Items[0].Results) != 1 || l.Items[0].Results[0].Status != "untested" {
		t.Errorf("the list has the numbers of the run and the results: %+v", l)
	}

	to := folders["Checkout"]
	a.must(200, "PATCH", "/api/projects/CHK/cases/1", api.CaseMove{FolderID: &to}, nil)
	a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
	if items, _ = listTitles(l); !reflect.DeepEqual(items, []string{"In account", "No folder", "In checkout", "In cards"}) {
		t.Errorf("after a move to Checkout: %q", items)
	}
	a.must(404, "GET", "/api/projects/CHK/runs/9/items", nil, nil)
}

// One case of a run in full is the same as that case in the full run.
func TestRunItem(t *testing.T) {
	a, _ := runListProject(t)
	var run, other api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Other"}, &other)
	var it api.RunItem
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/1/items/%d", run.Items[1].ID), nil, &it)
	if !reflect.DeepEqual(it, run.Items[1]) {
		t.Errorf("got %+v, want %+v", it, run.Items[1])
	}
	// A case of another run, and 0, are not in this run.
	a.must(404, "GET", fmt.Sprintf("/api/projects/CHK/runs/1/items/%d", other.Items[0].ID), nil, nil)
	a.must(404, "GET", "/api/projects/CHK/runs/1/items/0", nil, nil)
}

// With ?answer=short, each change of a run answers with the numbers of the
// run and the changed case. Without it, the answer is the full run.
func TestShortAnswerOfARunChange(t *testing.T) {
	a, _ := runListProject(t)
	var l api.RunList
	a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
	item := l.Items[2]
	base := "/api/projects/CHK/runs/1"
	result := fmt.Sprintf("%s/results/%d", base, item.Results[0].ID)

	check := func(name, method, path string, body any, itemID int64) api.RunChange {
		t.Helper()
		var ch api.RunChange
		a.must(200, method, path+"?answer=short", body, &ch)
		if ch.Run.Number != 1 || ch.Run.Counts.Total != 4 {
			t.Errorf("%s: the run of the answer is %+v", name, ch.Run)
		}
		if itemID == 0 && ch.Item != nil || itemID != 0 && (ch.Item == nil || ch.Item.ID != itemID) {
			t.Errorf("%s: the case of the answer is %+v, want the item %d", name, ch.Item, itemID)
		}
		return ch
	}
	ch := check("a result", "PUT", result, api.ResultUpdate{Status: "failed", Actual: new("It broke.")}, item.ID)
	if ch.Run.Counts.Failed != 1 || ch.Item.Status != "failed" || len(ch.Item.Steps) != 1 {
		t.Errorf("the answer has the new numbers and the full case: %+v", ch)
	}
	ch = check("a label", "PUT", result+"/label", api.LabelRequest{Label: "test_issue"}, item.ID)
	if l := ch.Item.Results[0].FailureLabel; l == nil || *l != "test_issue" {
		t.Errorf("the label of the answer: %v", l)
	}
	check("no issue", "PUT", result+"/issue", api.IssueLinkRequest{}, item.ID)
	check("a tester", "PUT", fmt.Sprintf("%s/items/%d/assignee", base, item.ID), api.AssignRequest{}, item.ID)
	if ch = check("close", "POST", base+"/close", nil, 0); ch.Run.Status != "closed" {
		t.Errorf("the closed run of the answer: %+v", ch.Run)
	}
	check("reopen", "POST", base+"/reopen", nil, 0)

	var full api.Run
	a.must(200, "PUT", result, api.ResultUpdate{Status: "passed"}, &full)
	if len(full.Items) != 4 {
		t.Errorf("without ?answer=short the answer has %d cases, want all 4", len(full.Items))
	}
}

// The note and the tests of a result are in the list of a closed run only:
// the report shows them.
func TestRunListOfAClosedRun(t *testing.T) {
	a, _ := runListProject(t)
	_, receipt := a.report(t, "CHK", api.PlaywrightReport{Project: "CHK", RunKey: "ci-1", RunName: "Nightly", Tests: []api.PlaywrightTest{
		{Title: "pays", Tags: []string{"@CHK-TC4"}, Status: "failed", DurationMS: 1200, Error: "a long stack"},
		{Title: "pays by card", Tags: []string{"@CHK-TC1"}, Status: "passed", DurationMS: 300},
	}})
	var l api.RunList
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d/items", receipt.Run), nil, &l)
	if l.Status != "closed" || len(l.Items) != 2 {
		t.Fatalf("the run of CI: %+v", l)
	}
	for _, it := range l.Items {
		want := map[int]int{4: 1200, 1: 300}[it.CaseNumber]
		if tests := it.Results[0].Tests; len(tests) != 1 || tests[0].DurationMS != want || tests[0].Error != "" {
			t.Errorf("CHK-TC%d of a closed run has its own test (%d ms), without the error text: %+v", it.CaseNumber, want, tests)
		}
	}

	a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
	path := fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", l.Items[0].Results[0].ID)
	a.must(200, "PUT", path, api.ResultUpdate{Status: "failed", Actual: new("It broke.")}, nil)
	for _, want := range []string{"", "It broke."} {
		l = api.RunList{}
		a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
		if got := l.Items[0].Results[0].Actual; got != want {
			t.Errorf("the note in the list of the run (%s): got %q, want %q", l.Status, got, want)
		}
		a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil)
	}
}

// The list answers 304 with no content while nothing changed. A request with
// an API token gets no tag.
func TestRunListNotModified(t *testing.T) {
	a, _ := runListProject(t)
	get := func(c *http.Client, tag, token string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", a.base+"/api/projects/CHK/runs/1/items", nil)
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode, res.Header.Get("ETag")
	}
	st, tag := get(a.http, "", "")
	if st != 200 || tag == "" {
		t.Fatalf("the first answer: status %d, tag %q", st, tag)
	}
	if st, _ = get(a.http, tag, ""); st != http.StatusNotModified {
		t.Errorf("nothing changed: status %d, want 304", st)
	}
	var l api.RunList
	a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", l.Items[0].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)
	if st, _ = get(a.http, tag, ""); st != 200 {
		t.Errorf("after a result: status %d, want 200", st)
	}
	if st, tag = get(http.DefaultClient, "", a.newToken()); st != 200 || tag != "" {
		t.Errorf("with a token: status %d, tag %q, want 200 and no tag", st, tag)
	}
}

// Two testers can work on one case. A save must change only what its sender
// changed: the copy on the screen of the sender can be old.
func TestResultSaveKeepsWhatItDoesNotSend(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{1}}, &run)
	path := fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID)
	type marks = map[string]string
	for _, step := range []struct {
		name, body, status, actual string
		steps, pres                marks
	}{
		{"all fields", `{"status":"failed","actual":" Card declined. ","step_marks":{"0":"passed","1":"failed"},"pre_marks":{"0":"met"}}`, "failed", "Card declined.", marks{"0": "passed", "1": "failed"}, marks{"0": "met"}},
		{"a result only", `{"status":"passed"}`, "passed", "Card declined.", marks{"0": "passed", "1": "failed"}, marks{"0": "met"}},
		{"a note only", `{"actual":"It works now."}`, "passed", "It works now.", marks{"0": "passed", "1": "failed"}, marks{"0": "met"}},
		{"one step mark", `{"set_step_marks":{"2":"passed"}}`, "passed", "It works now.", marks{"0": "passed", "1": "failed", "2": "passed"}, marks{"0": "met"}},
		{"one step mark away", `{"set_step_marks":{"1":""}}`, "passed", "It works now.", marks{"0": "passed", "2": "passed"}, marks{"0": "met"}},
		{"one precondition mark", `{"set_pre_marks":{"1":"not_met"}}`, "passed", "It works now.", marks{"0": "passed", "2": "passed"}, marks{"0": "met", "1": "not_met"}},
		{"no note and no marks", `{"actual":"","step_marks":{},"pre_marks":{}}`, "passed", "", marks{}, marks{}},
	} {
		var got api.Run
		a.must(200, "PUT", path, json.RawMessage(step.body), &got)
		r := got.Items[0].Results[0]
		if r.Status != step.status || r.Actual != step.actual || !maps.Equal(r.StepMarks, step.steps) || !maps.Equal(r.PreMarks, step.pres) {
			t.Errorf("%s: %s %q steps %v preconditions %v", step.name, r.Status, r.Actual, r.StepMarks, r.PreMarks)
		}
	}
	// A note on a result that is not there yet gives it no tester.
	var got api.Run
	a.must(200, "PUT", path, json.RawMessage(`{"status":"untested"}`), &got)
	a.must(200, "PUT", path, json.RawMessage(`{"actual":"I look at it."}`), &got)
	if r := got.Items[0].Results[0]; r.ExecutedBy != nil || r.ExecutedAt != nil {
		t.Errorf("a note made a result: %v %v", r.ExecutedBy, r.ExecutedAt)
	}
	for _, bad := range []string{`{}`, `{"status":"great"}`, `{"set_step_marks":{"first":"passed"}}`, `{"set_pre_marks":{"01":"met"}}`} {
		a.must(422, "PUT", path, json.RawMessage(bad), nil)
	}
	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil)
	a.must(409, "PUT", path, json.RawMessage(`{"actual":"Too late."}`), nil)
}
