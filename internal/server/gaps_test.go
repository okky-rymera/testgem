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
