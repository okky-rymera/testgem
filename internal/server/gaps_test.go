package server_test

// API tests of the parts that were added after version one to close the gaps
// between the app and the design.

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// found gives the numbers of the cases that a search finds.
func (c *client) found(search string) []int {
	c.t.Helper()
	var list api.CaseList
	c.must(200, "GET", "/api/projects/CHK/cases?q="+url.QueryEscape(search), nil, &list)
	out := []int{}
	for _, x := range list.Cases {
		out = append(out, x.Number)
	}
	return out
}

func threeCases(t *testing.T) (*app, *client) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	lena := a.tester(t)
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	var lenaID int64
	for _, u := range users {
		if u.Name == "Lena" {
			lenaID = u.ID
		}
	}
	for _, c := range []api.CaseContent{
		{Title: "Pay with a saved card", Priority: "high", Tags: []string{"smoke", "payment"}, OwnerID: &lenaID},
		{Title: "Pay with a new card", Priority: "low", Tags: []string{"payment"}},
		{Title: "Note: priority:high is urgent", Priority: "medium"},
	} {
		c.Steps = []api.Step{{Kind: api.StepInline, Action: "Do it.", Expected: "It works."}}
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: c}, nil)
	}
	return a, lena
}

// The search box takes filters as "name:value" together with text.
func TestCaseSearchLanguage(t *testing.T) {
	a, lena := threeCases(t)
	for search, want := range map[string][]int{
		"":                          {1, 2, 3},
		"pay":                       {1, 2},
		"priority:high":             {1},
		"priority:low pay":          {2},
		"tag:payment":               {1, 2},
		"tag:payment tag:smoke":     {1},
		"owner:lena":                {1},
		"owner:none":                {2, 3},
		`owner:"Maya Reyes"`:        {},
		"automated:no priority:low": {2},
		"automated:yes":             {},
		"status:manual saved":       {1},
		"CHK-2":                     {2},
		"3":                         {3},
		// Not a valid value: the word stays text, and no title has it.
		"priority:urgent": {},
	} {
		if got := a.found(search); !reflect.DeepEqual(got, want) {
			t.Errorf("search %q: cases %v, want %v", search, got, want)
		}
	}
	// "owner:me" is the member who searches.
	if got := lena.found("owner:me"); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("owner:me for Lena: %v", got)
	}
	if got := a.found("owner:me"); len(got) != 0 {
		t.Errorf("owner:me for the admin: %v", got)
	}
	// The owner filter of the screen sends the ID, or "none".
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?owner=none", nil, &list)
	if list.Total != 2 {
		t.Errorf("owner=none: %d cases, want 2", list.Total)
	}
}

func TestBulkCases(t *testing.T) {
	a, lena := threeCases(t)
	var folder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase}, &folder)

	// A change of fields makes one new version for each case that changes.
	var res api.CaseBulkResult
	lena.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{
		Numbers: []int{2, 1, 1}, Priority: "high", AddTags: []string{"Regression"}, RemoveTags: []string{"smoke"}, FolderID: &folder.ID}, &res)
	if res.Cases != 2 || res.Versions != 2 {
		t.Fatalf("bulk result: %+v", res)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 2 || c.Priority != "high" || !reflect.DeepEqual(c.Tags, []string{"payment", "regression"}) || c.FolderID == nil || *c.FolderID != folder.ID {
		t.Fatalf("case 1 after the bulk change: %+v", c)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/3", nil, &c)
	if c.Version != 1 || c.FolderID != nil {
		t.Fatalf("case 3 was not selected, and changed: %+v", c)
	}
	var versions []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/2/versions", nil, &versions)
	if len(versions) != 2 || versions[0].Author == nil || versions[0].Author.Name != "Lena" {
		t.Fatalf("the history of case 2 must name Lena: %+v", versions)
	}

	// The same change again makes no empty version.
	lena.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1, 2}, Priority: "high"}, &res)
	if res.Versions != 0 {
		t.Fatalf("a bulk change with no effect made %d versions", res.Versions)
	}

	// Owner, then no owner.
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{2, 3}, OwnerID: &users[0].ID}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/3", nil, &c)
	if c.Owner == nil || c.Owner.ID != users[0].ID {
		t.Fatalf("owner of case 3: %+v", c.Owner)
	}
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{3}, NoOwner: true}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/3", nil, &c)
	if c.Owner != nil {
		t.Fatalf("case 3 must have no owner: %+v", c.Owner)
	}

	// All or none: a case that does not exist stops the whole change.
	yes := true
	a.must(404, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1, 99}, Archived: &yes}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Archived {
		t.Fatal("case 1 was archived by a bulk change that failed")
	}
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1, 2}, Archived: &yes}, nil)
	if got := a.found(""); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("after the archive the list has %v", got)
	}

	// Bad requests, and a viewer.
	a.must(422, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Priority: "high"}, nil)
	a.must(400, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{3}}, nil)
	a.must(422, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{3}, Priority: "urgent"}, nil)
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	vic.must(403, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{3}, Priority: "high"}, nil)
}

// "2 of 3" and the previous and next case are for the folder of the case.
func TestCaseNeighbors(t *testing.T) {
	a, _ := threeCases(t)
	var folder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase}, &folder)
	get := func(number int) api.CaseNeighbors {
		t.Helper()
		var n api.CaseNeighbors
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/neighbors", number), nil, &n)
		return n
	}
	num := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	if n := get(2); n.Position != 2 || n.Total != 3 || num(n.Prev) != 1 || num(n.Next) != 3 {
		t.Fatalf("case 2 of 3: %+v", n)
	}
	if n := get(1); n.Position != 1 || n.Prev != nil || num(n.Next) != 2 {
		t.Fatalf("the first case has no previous case: %+v", n)
	}
	// Case 2 goes to a folder: cases 1 and 3 are neighbors now.
	a.must(200, "PATCH", "/api/projects/CHK/cases/2", api.CaseMove{FolderID: &folder.ID}, nil)
	if n := get(1); n.Total != 2 || num(n.Next) != 3 {
		t.Fatalf("case 1 after the move of case 2: %+v", n)
	}
	if n := get(2); n.Position != 1 || n.Total != 1 || n.Prev != nil || n.Next != nil {
		t.Fatalf("the only case of a folder: %+v", n)
	}
	// An archived case is not in the list, and the others do not count it.
	yes := true
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{Archived: &yes}, nil)
	if n := get(3); n.Position != 0 || n.Total != 1 {
		t.Fatalf("an archived case: %+v", n)
	}
	if n := get(1); n.Total != 1 || n.Next != nil {
		t.Fatalf("case 1 after the archive of case 3: %+v", n)
	}
	a.must(404, "GET", "/api/projects/CHK/cases/99/neighbors", nil, nil)
}

// The Code tab shows the test code that the sync read.
func TestCaseCode(t *testing.T) {
	a, _ := driftApp(t)
	var code api.CaseCode
	a.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if code.File != "tests/checkout.spec.ts" || !strings.Contains(code.Code, "Pay now") || code.SyncState != "in_sync" ||
		!strings.HasPrefix(code.URL, "https://github.com/acme/shop/blob/HEAD/tests/checkout.spec.ts") {
		t.Fatalf("code of the case: %+v", code)
	}
	if strings.Contains(code.Code, "test('other'") {
		t.Fatalf("the code must be the one test of the case, not the file: %s", code.Code)
	}
	// A viewer does not get a secret test data value inside the code.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Holds a secret",
		Params: []api.Param{{Key: "word", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"word": "Pay now"}}}}}, nil)
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	vic.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if strings.Contains(code.Code, "Pay now") || !strings.Contains(code.Code, "[secret]") {
		t.Fatalf("a viewer got the secret value in the code: %s", code.Code)
	}
	// A manual case has no code.
	a.must(200, "GET", "/api/projects/CHK/cases/2/code", nil, &code)
	if code.File != "" || code.Code != "" || code.URL != "" {
		t.Fatalf("a manual case has no code: %+v", code)
	}
}

// The Results tab shows the case in each run, newest first, with its rows.
func TestCaseResults(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Pay with {card}."}},
		Params: []api.Param{{Key: "card", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Visa"}}, {Values: map[string]string{"card": "Amex"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Refund"}}, nil)

	var results []api.CaseRunResult
	a.must(200, "GET", "/api/projects/CHK/cases/1/results", nil, &results)
	if len(results) != 0 {
		t.Fatalf("a case with no run has no results: %+v", results)
	}
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "First", Environment: "staging"}, &run)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[1].ID), api.ResultUpdate{Status: "failed"}, nil)
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Second"}, &run)

	a.must(200, "GET", "/api/projects/CHK/cases/1/results", nil, &results)
	if len(results) != 2 || results[0].Run != 2 || results[0].Status != "untested" || results[1].RunName != "First" ||
		results[1].Status != "failed" || results[1].Environment != "staging" || results[1].Version != 1 {
		t.Fatalf("results of case 1: %+v", results)
	}
	rows := results[1].Rows
	if len(rows) != 2 || rows[0].Position != 0 || rows[1].Position != 1 || rows[0].Status != "passed" || rows[1].Status != "failed" || rows[0].RowKey == "" {
		t.Fatalf("rows of the first run: %+v", rows)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/2/results", nil, &results)
	if len(results) != 2 || len(results[0].Rows) != 1 || results[0].Rows[0].RowKey != "" {
		t.Fatalf("a case with no data rows has one result for each run: %+v", results)
	}
	a.must(404, "GET", "/api/projects/CHK/cases/9/results", nil, nil)
}

// A secret parameter that becomes a text loses its values: a viewer and the
// history must never show them.
func TestSecretParameterToText(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {cvc}."}},
		Params: []api.Param{{Key: "cvc", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"cvc": "9731"}}}}}, &c)
	content := c.CaseContent
	content.Params = []api.Param{{Key: "cvc", Type: api.ParamText}}
	var saved api.Case // a new value: a decode into c keeps the old map of values
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: content}, &saved)
	if saved.Version != 2 || saved.Rows[0].Values["cvc"] != "" {
		t.Fatalf("the old secret value must be gone: version %d, rows %+v", saved.Version, saved.Rows)
	}
	var raw []map[string]any
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &raw)
	if text := fmt.Sprint(raw[0]["changes"], raw[0]["summary"]); strings.Contains(text, "9731") {
		t.Fatalf("the history shows the old secret value: %s", text)
	}
}

// A data set is test data that more than one case uses.
func TestDataSets(t *testing.T) {
	a, gh := driftApp(t) // project CHK with case 1, its test code holds "Pay now"
	_ = gh
	lena := a.tester(t)
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)

	in := api.DataSetInput{Name: " Saved cards ",
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "word", Type: api.ParamSecret}},
		Rows: []api.DataRow{
			{Values: map[string]string{"card": "Visa", "word": "Pay now"}},
			{Values: map[string]string{"card": "Amex", "word": "9999"}},
		}}
	var set api.DataSet
	lena.must(201, "POST", "/api/projects/CHK/data-sets", in, &set)
	if set.Name != "Saved cards" || len(set.Rows) != 2 || set.Rows[0].RowKey == "" || set.UsedIn != 0 {
		t.Fatalf("new data set: %+v", set)
	}
	lena.must(422, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "saved CARDS", Params: in.Params}, nil)
	lena.must(422, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Empty"}, nil)
	lena.must(422, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "", Params: in.Params}, nil)
	vic.must(403, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Mine", Params: in.Params}, nil)

	// Two cases use the set. What they send as their own rows is ignored.
	mk := func(title string) api.Case {
		t.Helper()
		var c api.Case
		lena.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, DataSetID: &set.ID,
			Steps:  []api.Step{{Kind: api.StepInline, Action: "Pay with {card}."}},
			Params: []api.Param{{Key: "ignored", Type: api.ParamText}}}}, &c)
		return c
	}
	two, three := mk("Pay"), mk("Refund")
	if two.DataSetName != "Saved cards" || len(two.Params) != 2 || two.Params[0].Key != "card" || len(two.Rows) != 2 || two.Rows[1].Values["word"] != "9999" {
		t.Fatalf("a case with a data set: %+v", two.CaseContent)
	}
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?q=refund", nil, &list)
	if list.Cases[0].RowCount != 2 {
		t.Fatalf("the case list must count the rows of the data set: %d", list.Cases[0].RowCount)
	}
	var sets []api.DataSet
	a.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if len(sets) != 1 || sets[0].UsedIn != 2 {
		t.Fatalf("data sets: %+v", sets)
	}

	// A viewer gets a mask: in the list of data sets, in the case, and in test code.
	vic.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if sets[0].Rows[0].Values["word"] == "Pay now" || sets[0].Rows[0].Values["card"] != "Visa" {
		t.Fatalf("a viewer must get a mask for the secret value: %+v", sets[0].Rows[0])
	}
	var seen api.Case
	vic.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", two.Number), nil, &seen)
	if seen.Rows[0].Values["word"] == "Pay now" {
		t.Fatalf("a viewer got the secret value of a data set in the case")
	}
	var code api.CaseCode
	vic.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if strings.Contains(code.Code, "Pay now") {
		t.Fatalf("a secret value of a data set is not removed from texts: %s", code.Code)
	}

	// A change to the set changes each case, and makes no version. A row keeps its key.
	// A mask for the secret value keeps the stored value.
	in.Name = "Saved cards"
	in.Rows = []api.DataRow{
		{RowKey: set.Rows[0].RowKey, Values: map[string]string{"card": "Visa Gold", "word": "•••"}},
		{Values: map[string]string{"card": "JCB"}},
	}
	var changed api.DataSet
	lena.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID), in, &changed)
	if changed.Rows[0].RowKey != set.Rows[0].RowKey || changed.Rows[0].Values["word"] != "Pay now" || changed.UsedIn != 2 {
		t.Fatalf("data set after the change: %+v", changed)
	}
	var c api.Case
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", three.Number), nil, &c)
	if c.Version != 1 || c.Rows[0].Values["card"] != "Visa Gold" || c.Rows[1].Values["card"] != "JCB" {
		t.Fatalf("the case must show the changed data set, with no new version: v%d %+v", c.Version, c.Rows)
	}

	// A run copies the rows when it starts.
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round", CaseNumbers: []int{three.Number}}, &run)
	if len(run.Items[0].Results) != 2 || run.Items[0].Results[1].Values["card"] != "JCB" {
		t.Fatalf("the run must have one result for each row of the data set: %+v", run.Items[0].Results)
	}

	// The case stops to use the set and keeps its own copy. The history says so.
	own := api.CaseContent{Title: "Refund", Steps: c.Steps, Params: c.Params, Rows: []api.DataRow{{Values: map[string]string{"card": "Visa Gold"}}}}
	var saved api.Case
	lena.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", three.Number), api.CaseSave{BaseVersion: 1, CaseContent: own}, &saved)
	if saved.Version != 2 || saved.DataSetID != nil || len(saved.Rows) != 1 {
		t.Fatalf("the case with its own rows: %+v", saved.CaseContent)
	}
	var versions []api.Version
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/versions", three.Number), nil, &versions)
	ch := versions[0].Changes
	if len(ch) != 1 || ch[0].Field != "Test data" || ch[0].Old != "Data set Saved cards" || ch[0].New != "Own test data (1 row)" {
		t.Fatalf("history of the unlink: %+v", ch)
	}

	// A data set that a case uses cannot be deleted. Only a lead or an admin deletes.
	a.must(409, "DELETE", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID), nil, nil)
	own.Title, own.Rows = "Pay", nil
	lena.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", two.Number), api.CaseSave{BaseVersion: 1, CaseContent: own}, nil)
	lena.must(403, "DELETE", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID), nil, nil)
	a.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID), nil, nil)
	a.must(404, "DELETE", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID), nil, nil)
	// The old version that used the set still loads.
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/versions", two.Number), nil, &versions)

	// A data set of another project is refused.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	var other api.DataSet
	a.must(201, "POST", "/api/projects/OTH/data-sets", api.DataSetInput{Name: "Theirs", Params: []api.Param{{Key: "x", Type: api.ParamText}}}, &other)
	a.must(422, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Wrong set", DataSetID: &other.ID}}, nil)
}
