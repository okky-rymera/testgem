package server_test

// API tests of the parts that were added after version one to close the gaps
// between the app and the design.

import (
	"net/url"
	"reflect"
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
