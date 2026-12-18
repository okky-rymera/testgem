package server_test

// API tests of the parts that were added after version one to close the gaps
// between the app and the design.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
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

// A folder shows its own cases. The cases of a folder inside it stay in that
// folder, so that the list agrees with the counts of the folder list.
func TestCaseListFolderHasOwnCasesOnly(t *testing.T) {
	a, _ := threeCases(t)
	var parent, child api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase}, &parent)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Cards", ParentID: &parent.ID, Kind: api.FolderCase}, &child)
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1}, FolderID: &parent.ID}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{2}, FolderID: &child.ID}, nil)
	// An archived case in the folder counts in neither the list nor the folder list.
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{3}, FolderID: &parent.ID}, nil)
	yes := true
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{3}, Archived: &yes}, nil)

	numbers := func(folder int64) []int {
		var list api.CaseList
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases?folder=%d", folder), nil, &list)
		out := []int{}
		for _, c := range list.Cases {
			out = append(out, c.Number)
		}
		if list.Total != len(out) {
			t.Fatalf("folder %d: total %d, but %d cases", folder, list.Total, len(out))
		}
		return out
	}
	if got := numbers(parent.ID); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("the parent folder lists %v, want only its own case [1]", got)
	}
	if got := numbers(child.ID); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("the child folder lists %v, want [2]", got)
	}

	// The counts of the folder list say the same.
	var folders []api.Folder
	a.must(200, "GET", "/api/projects/CHK/folders?kind=case", nil, &folders)
	for _, f := range folders {
		if f.Count != 1 {
			t.Errorf("folder %s counts %d cases, want 1", f.Name, f.Count)
		}
	}

	// A run type with the parent folder still takes the cases of the folders
	// inside it (owner decision of 2026-12-01).
	var rt api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Checkout", ScopeKind: "folders",
		ScopeFolderIDs: []int64{parent.ID}, PassRule: "all_pass"}, &rt)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Checkout", RunTypeID: &rt.ID}, &run)
	got := []int{}
	for _, it := range run.Items {
		got = append(got, it.CaseNumber)
	}
	slices.Sort(got)
	if !reflect.DeepEqual(got, []int{1, 2}) {
		t.Errorf("the run of the folder Checkout has the cases %v, want [1 2]", got)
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

// A folder can have a description. A rename with no description keeps it.
func TestFolderDescription(t *testing.T) {
	a, lena := threeCases(t)
	text := func(s string) *string { return &s }
	description := func(kind api.FolderKind, id int64) string {
		t.Helper()
		var folders []api.Folder
		a.must(200, "GET", "/api/projects/CHK/folders?kind="+string(kind), nil, &folders)
		for _, f := range folders {
			if f.ID == id {
				return f.Description
			}
		}
		t.Fatalf("no folder %d", id)
		return ""
	}

	// A new folder: the spaces at the start and the end go away.
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase,
		Description: text("  The cases of the payment page.\nCards only.  ")}, &f)
	want := "The cases of the payment page.\nCards only."
	if f.Description != want || description(api.FolderCase, f.ID) != want {
		t.Fatalf("new folder: %q, list %q", f.Description, description(api.FolderCase, f.ID))
	}
	// A folder with no description has "".
	var plain api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Account", Kind: api.FolderCase}, &plain)
	if description(api.FolderCase, plain.ID) != "" {
		t.Error("a folder with no description must have an empty one")
	}

	// A rename with no description keeps it (an older screen or an MCP client).
	path := fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID)
	a.must(204, "PATCH", path, api.FolderUpdate{Name: text("Payment")}, nil)
	if got := description(api.FolderCase, f.ID); got != want {
		t.Errorf("a rename with no description changed it to %q", got)
	}
	// A tester changes it; "" removes it.
	lena.must(204, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: text("Saved cards.")}, nil)
	if got := description(api.FolderCase, f.ID); got != "Saved cards." {
		t.Errorf("after the change: %q", got)
	}
	a.must(204, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: text("")}, nil)
	if got := description(api.FolderCase, f.ID); got != "" {
		t.Errorf("an empty description must remove it: %q", got)
	}

	// A save of the description sends no name. So it keeps a name that another member
	// saved after this member read the folder.
	lena.must(204, "PATCH", path, api.FolderUpdate{Name: text("Saved cards")}, nil)
	a.must(204, "PATCH", path, api.FolderUpdate{Description: text("Cards only.")}, nil)
	var folders []api.Folder
	a.must(200, "GET", "/api/projects/CHK/folders", nil, &folders)
	for _, x := range folders {
		if x.ID == f.ID && (x.Name != "Saved cards" || x.Description != "Cards only.") {
			t.Errorf("a save of the description only: name %q, description %q", x.Name, x.Description)
		}
	}
	// A name that is sent must not be empty.
	a.must(422, "PATCH", path, api.FolderUpdate{Name: text("  ")}, nil)
	a.must(204, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: text("")}, nil)

	// 10000 characters are allowed (ü is one character, two bytes); 10001 are not.
	long := strings.Repeat("ü", 10000)
	a.must(204, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: &long}, nil)
	a.must(422, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: text(long + "x")}, nil)
	a.must(422, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Too long", Kind: api.FolderCase, Description: text(long + "x")}, nil)
	if got := description(api.FolderCase, f.ID); got != long {
		t.Error("a refused change must keep the old description")
	}
	// One folder has its full description. The short list has the start of it, the full list all of it.
	var one api.Folder
	a.must(200, "GET", path, nil, &one)
	if one.ID != f.ID || one.Name != "Payment" || one.Description != long {
		t.Errorf("one folder: ID %d, name %q, %d characters", one.ID, one.Name, len([]rune(one.Description)))
	}
	var short []api.ShortFolder
	a.must(200, "GET", "/api/projects/CHK/folders?description=short", nil, &short)
	for _, x := range short {
		if x.ID == f.ID && (x.DescriptionStart != strings.Repeat("ü", 200)+"…" || x.Description != nil) {
			t.Errorf("the short list: start %q, description %v", x.DescriptionStart, x.Description)
		}
		if x.ID == plain.ID && (x.DescriptionStart != "" || x.Description == nil || *x.Description != "") {
			t.Errorf("a folder with no description in the short list: start %q, description %v", x.DescriptionStart, x.Description)
		}
	}
	// A folder of another project is not there.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	a.must(404, "GET", fmt.Sprintf("/api/projects/OTH/folders/%d", f.ID), nil, nil)

	// A folder of shared steps has a description too.
	var sf api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Sign in", Kind: api.FolderShared, Description: text("Steps to sign in.")}, &sf)
	if got := description(api.FolderShared, sf.ID); got != "Steps to sign in." {
		t.Errorf("shared folder: %q", got)
	}
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/folders/%d", sf.ID), nil, &one)
	if one.Name != "Sign in" || one.Description != "Steps to sign in." {
		t.Errorf("one shared folder: %+v", one)
	}

	// A viewer cannot change it.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	vic.must(403, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: text("No.")}, nil)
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

// "2 of 5" and the previous and next case follow the case list: its sort
// (with the number as the tie-break) and its folder.
//
//	1 "beta"  high   Zoe  in Payment
//	2 "Alpha" low    ann  in Payment
//	3 "gamma" medium -    in Payment
//	4 "alpha" high   Zoe  in Payment
//	5 "Delta" low    -    in Payment
//	6 "Zeta"  high   -    in Payment › Cards
//	7 "Eta"   low    -    no folder
func TestCaseNeighborsFollowTheList(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	_, zoe := a.member(t, "Zoe", api.RoleTester)
	_, ann := a.member(t, "ann", api.RoleTester)
	var payment, cards api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase}, &payment)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Cards", Kind: api.FolderCase, ParentID: &payment.ID}, &cards)
	for _, c := range []struct {
		title, priority string
		owner           *int64
		folder          *int64
	}{
		{"beta", "high", &zoe, &payment.ID}, {"Alpha", "low", &ann, &payment.ID}, {"gamma", "medium", nil, &payment.ID},
		{"alpha", "high", &zoe, &payment.ID}, {"Delta", "low", nil, &payment.ID}, {"Zeta", "high", nil, &cards.ID},
		{"Eta", "low", nil, nil},
	} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: c.folder, CaseContent: api.CaseContent{
			Title: c.title, Priority: c.priority, OwnerID: c.owner,
			Steps: []api.Step{{Kind: api.StepInline, Action: "Do it.", Expected: "It works."}}}}, nil)
	}
	get := func(number int, query string) api.CaseNeighbors {
		t.Helper()
		var n api.CaseNeighbors
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/neighbors?%s", number, query), nil, &n)
		return n
	}
	// walk goes from the first case of the list to the last with next, and back
	// with prev, and checks the position and the total of each case.
	walk := func(first int, query string) []int {
		t.Helper()
		out := []int{}
		var total int
		for at := &first; at != nil; {
			n := get(*at, query)
			if n.Position != len(out)+1 {
				t.Fatalf("%q: case %d at %d, want %d", query, *at, n.Position, len(out)+1)
			}
			total = n.Total
			out = append(out, *at)
			at = n.Next
			if len(out) > 10 {
				t.Fatalf("%q: no end: %v", query, out)
			}
		}
		if total != len(out) {
			t.Errorf("%q: total %d for %v", query, total, out)
		}
		back := []int{}
		for at := &out[len(out)-1]; at != nil; at = get(*at, query).Prev {
			back = append([]int{*at}, back...)
		}
		if !reflect.DeepEqual(back, out) {
			t.Errorf("%q: back %v, forth %v", query, back, out)
		}
		return out
	}
	list := func(query string) []int {
		t.Helper()
		var l api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?"+query, nil, &l)
		out := []int{}
		for _, c := range l.Cases {
			out = append(out, c.Number)
		}
		return out
	}
	p := fmt.Sprintf("folder=%d", payment.ID)
	for _, c := range []struct {
		query string
		want  []int
	}{
		// Letter case does not count; the same title goes by number in both directions.
		{p + "&sort=title", []int{2, 4, 1, 5, 3}},
		{p + "&sort=title&dir=desc", []int{3, 5, 1, 2, 4}},
		{p + "&sort=priority", []int{1, 4, 3, 2, 5}},
		{p + "&sort=owner", []int{2, 1, 4, 3, 5}},
		{p + "&sort=owner&dir=desc", []int{1, 4, 2, 3, 5}},
		{p + "&sort=id&dir=desc", []int{5, 4, 3, 2, 1}},
		{p + "&sort=status", nil},
		{"folder=all&sort=title", []int{2, 4, 1, 5, 7, 3, 6}},
		{"folder=none&sort=title", []int{7}},
	} {
		want := list(c.query)
		if c.want != nil && !reflect.DeepEqual(want, c.want) {
			t.Fatalf("%q: the list is %v, want %v", c.query, want, c.want)
		}
		if got := walk(want[0], c.query); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want the order of the list %v", c.query, got, want)
		}
	}
	// With no folder, the folder of the case; with no sort, by number.
	if got := walk(2, "sort=title"); !reflect.DeepEqual(got, []int{2, 4, 1, 5, 3}) {
		t.Errorf("the own folder by title: %v", got)
	}
	if got := walk(1, ""); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 5}) {
		t.Errorf("the own folder by number: %v", got)
	}
	// A folder that does not hold the case: its own folder, in the same order.
	if n := get(7, p+"&sort=title"); n.Position != 1 || n.Total != 1 || n.Prev != nil || n.Next != nil {
		t.Errorf("case 7 in a list of another folder: %+v", n)
	}
	if n := get(6, p+"&sort=title&dir=desc"); n.Position != 1 || n.Total != 1 {
		t.Errorf("case 6 in Payment without subfolders: %+v", n)
	}
	// An old subfolders=1 is ignored: case 6 is in a folder inside Payment, so its own folder.
	if n := get(6, p+"&subfolders=1&sort=title"); n.Position != 1 || n.Total != 1 {
		t.Errorf("case 6 with an old subfolders=1: %+v", n)
	}
	// An archived case is in no list.
	yes := true
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{Archived: &yes}, nil)
	if n := get(3, p+"&sort=title"); n.Position != 0 || n.Total != 4 {
		t.Errorf("an archived case: %+v", n)
	}
	for query, msg := range map[string]string{
		"sort=size":         `Send sort "id", "title", "status", "priority" or "owner".`,
		"sort=title&dir=up": `Send dir "asc" or "desc".`,
		"folder=abc":        `Send folder as a folder ID, "none" or "all".`,
	} {
		var e api.Error
		a.must(400, "GET", "/api/projects/CHK/cases/1/neighbors?"+query, nil, &e)
		if e.Error != msg {
			t.Errorf("%q: message %q", query, e.Error)
		}
	}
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

// A value of a data row keeps its new lines: in a case, in a data set and in a run.
func TestDataRowValueKeepsNewLines(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	const value = "12 Main St\nFlat 3\r\nBack door"
	params := []api.Param{{Key: "address", Type: api.ParamText}}
	rows := []api.DataRow{{Values: map[string]string{"address": value}}}

	var made api.Case
	c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Ship to an address",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Enter {address}."}}, Params: params, Rows: rows}}, &made)
	var got api.Case
	c.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", made.Number), nil, &got)
	if len(got.Rows) != 1 || got.Rows[0].Values["address"] != value {
		t.Fatalf("the case must keep the new lines of a value: %+v", got.Rows)
	}

	var set api.DataSet
	c.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Addresses", Params: params, Rows: rows}, &set)
	var sets []api.DataSet
	c.must(200, "GET", "/api/projects/CHK/data-sets", nil, &sets)
	if len(sets) != 1 || len(sets[0].Rows) != 1 || sets[0].Rows[0].Values["address"] != value {
		t.Fatalf("the data set must keep the new lines of a value: %+v", sets)
	}

	var run api.Run
	c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round", CaseNumbers: []int{made.Number}}, &run)
	c.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if len(run.Items) != 1 || len(run.Items[0].Results) != 1 || run.Items[0].Results[0].Values["address"] != value {
		t.Fatalf("the run must keep the new lines of a value: %+v", run.Items)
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

// The environment names of a project, a data set for one run, and the trend
// of a run type.
func TestRunExtras(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	var p api.Project
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Environments: &[]string{" staging ", "production", "staging", ""}}, &p)
	if !reflect.DeepEqual(p.Environments, []string{"staging", "production"}) {
		t.Fatalf("environments: %v", p.Environments)
	}
	lena := a.tester(t)
	lena.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Environments: &[]string{"x"}}, nil)

	step := []api.Step{{Kind: api.StepInline, Action: "Pay with {card}."}}
	// Case 1: its parameter is in the data set. Case 2: one parameter is not. Case 3: no parameters.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay", Steps: step,
		Params: []api.Param{{Key: "card", Type: api.ParamText}}, Rows: []api.DataRow{{Values: map[string]string{"card": "Own card"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay abroad", Steps: step,
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "country", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Own card", "country": "DE"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Refund", Steps: step}}, nil)
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Staging cards",
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "cvc", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Test Visa", "cvc": "111"}}, {Values: map[string]string{"card": "Test Amex", "cvc": "2222"}}}}, &set)

	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "With staging data", DataSetID: &set.ID}, &run)
	if run.DataSetName != "Staging cards" || len(run.Items) != 3 {
		t.Fatalf("run with a data set: %+v", run.RunSummary)
	}
	one, two, three := run.Items[0], run.Items[1], run.Items[2]
	if len(one.Results) != 2 || one.Results[1].Values["card"] != "Test Amex" || one.Results[1].Values["cvc"] != "" {
		t.Fatalf("case 1 must run with the rows of the data set, and only with its own parameter: %+v", one.Results)
	}
	if len(two.Results) != 1 || two.Results[0].Values["card"] != "Own card" || len(three.Results) != 1 {
		t.Fatalf("cases 2 and 3 keep their own data: %+v / %+v", two.Results, three.Results)
	}
	// The case itself does not change.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 1 || c.Rows[0].Values["card"] != "Own card" || c.DataSetID != nil {
		t.Fatalf("a run with a data set changed the case: %+v", c.CaseContent)
	}
	bad := int64(999)
	a.must(422, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "No such set", DataSetID: &bad}, nil)

	// The trend: the closed runs of the same type, up to the run, oldest first.
	finish := func(n int, statuses ...string) {
		t.Helper()
		var x api.Run
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", n), nil, &x)
		for i, st := range statuses {
			for _, res := range x.Items[i].Results {
				a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", n, res.ID), api.ResultUpdate{Status: st}, nil)
			}
		}
		a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", n), nil, nil)
	}
	finish(1, "passed", "passed", "failed")
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Second"}, nil)
	finish(2, "passed", "passed", "passed")
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Third, still open"}, nil)
	var trend []api.TrendPoint
	a.must(200, "GET", "/api/projects/CHK/runs/2/trend", nil, &trend)
	if len(trend) != 2 || trend[0].Run != 1 || trend[0].PassRate != 66.7 || trend[1].PassRate != 100 || !trend[1].RuleMet || trend[0].RuleMet {
		t.Fatalf("trend of run 2: %+v", trend)
	}
	a.must(200, "GET", "/api/projects/CHK/runs/1/trend", nil, &trend)
	if len(trend) != 1 {
		t.Fatalf("the trend of run 1 must not have later runs: %+v", trend)
	}
	a.must(200, "GET", "/api/projects/CHK/runs/3/trend", nil, &trend)
	if len(trend) != 2 {
		t.Fatalf("an open run is not a point of the trend: %+v", trend)
	}
}

// The cards of the list of projects: star, "my projects", the last closed run and the health.
func TestProjectCards(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Storefront", Key: "STO"}, nil)
	lena := a.tester(t)

	card := func(c *client, key string) api.ProjectCard {
		t.Helper()
		var list []api.Project
		c.must(200, "GET", "/api/projects", nil, &list)
		for _, p := range list {
			if p.Key == key {
				if p.Card == nil {
					t.Fatalf("project %s has no card", key)
				}
				return *p.Card
			}
		}
		t.Fatalf("no project %s", key)
		return api.ProjectCard{}
	}
	// A new project: no run, no health. It is "mine" for the member who made it only.
	if c := card(a.client, "CHK"); c.Health != "" || c.LastRun != nil || !c.Mine || c.Starred || c.Automated != 0 {
		t.Fatalf("card of a new project for its maker: %+v", c)
	}
	if c := card(lena, "CHK"); c.Mine {
		t.Fatalf("Lena did nothing in CHK, and it is hers: %+v", c)
	}

	// A star is for one member.
	lena.must(204, "PUT", "/api/projects/CHK/star", nil, nil)
	lena.must(204, "PUT", "/api/projects/CHK/star", nil, nil) // two times is not an error
	if !card(lena, "CHK").Starred || card(a.client, "CHK").Starred || card(lena, "STO").Starred {
		t.Fatal("the star must be for Lena and for CHK only")
	}
	lena.must(204, "DELETE", "/api/projects/CHK/star", nil, nil)
	if card(lena, "CHK").Starred {
		t.Fatal("the star is still there after its delete")
	}

	// Lena owns a case of STO: it is one of her projects.
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	var lenaID int64
	for _, u := range users {
		if u.Name == "Lena" {
			lenaID = u.ID
		}
	}
	a.must(201, "POST", "/api/projects/STO/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Search", OwnerID: &lenaID}}, nil)
	if !card(lena, "STO").Mine {
		t.Fatal("STO must be one of Lena's projects: she owns a case")
	}

	// The last closed run gives the pass rate and the health.
	for _, title := range []string{"Pay", "Refund"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title}}, nil)
	}
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "First", AssigneeID: &lenaID}, &run)
	if !card(lena, "CHK").Mine {
		t.Fatal("CHK must be one of Lena's projects: she has cases in an open run")
	}
	if c := card(a.client, "CHK"); c.LastRun != nil || c.Health != "" {
		t.Fatalf("an open run is not the last closed run: %+v", c)
	}
	failed := run.Items[1].Results[0].ID
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", failed), api.ResultUpdate{Status: "failed"}, nil)
	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil)
	c := card(a.client, "CHK")
	if c.Health != "needs_triage" || c.LastRun == nil || c.LastRun.Number != 1 || c.LastRun.PassRate != 50 || c.LastRun.RuleMet {
		t.Fatalf("a failure with no cause needs triage: %+v %+v", c, c.LastRun)
	}
	// With a cause for each failure, the pass rule decides.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d/label", failed), api.LabelRequest{Label: "product_bug"}, nil)
	if c := card(a.client, "CHK"); c.Health != "failing" {
		t.Fatalf("a run that did not meet its rule: %+v", c)
	}
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d/label", failed), api.LabelRequest{Label: "environment"}, nil)
	if c := card(a.client, "CHK"); c.Health != "healthy" || !c.LastRun.RuleMet {
		t.Fatalf("an environment failure does not count against the rule: %+v %+v", c, c.LastRun)
	}
	// One project of the list does not get the numbers of another.
	if c := card(a.client, "STO"); c.LastRun != nil || c.Health != "" {
		t.Fatalf("STO has no run: %+v", c)
	}
}

// A shared step: folder, copy, old versions, and back to steps.
func TestSharedStepActions(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	lena := a.tester(t)

	var shared api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in",
		Steps: []api.SharedLine{{Action: "Open {base_url}/login.", Expected: "The form shows."}, {Action: "Sign in as {email} with {password}.", Expected: "{email} is signed in."}},
		Params: []api.SharedParam{
			{Key: "base_url", Type: api.ParamText, Default: "https://staging.acme.dev"},
			{Key: "email", Type: api.ParamText, Default: "default@example.test"},
			{Key: "password", Type: api.ParamSecret, Default: "hunter22"},
		},
	}}, &shared)
	one := shared.Number

	// Folder: a folder for shared steps only.
	var folder, caseFolder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Account", Kind: api.FolderShared}, &folder)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Cases", Kind: api.FolderCase}, &caseFolder)
	lena.must(200, "PATCH", "/api/projects/CHK/shared-steps/1", api.SharedMove{FolderID: &folder.ID}, &shared)
	if shared.FolderID == nil || *shared.FolderID != folder.ID || shared.Version != 1 {
		t.Fatalf("after the move: %+v", shared)
	}
	lena.must(422, "PATCH", "/api/projects/CHK/shared-steps/1", api.SharedMove{FolderID: &caseFolder.ID}, nil)
	lena.must(400, "PATCH", "/api/projects/CHK/shared-steps/1", api.SharedMove{}, nil)

	// Copy: a new shared step in the same folder, that no case uses.
	var dup api.SharedStep
	lena.must(201, "POST", "/api/projects/CHK/shared-steps/1/duplicate", nil, &dup)
	if dup.Number != 2 || dup.Title != "Copy of Sign in" || dup.Version != 1 || len(dup.Steps) != 2 || dup.UsedIn != 0 || dup.FolderID == nil {
		t.Fatalf("the copy: %+v", dup)
	}

	// Two cases use the shared step. One has its own "email" parameter.
	mk := func(title string, params []api.Param, rows []api.DataRow) {
		t.Helper()
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Params: params, Rows: rows,
			Steps: []api.Step{{Kind: api.StepInline, Action: "Start."}, {Kind: api.StepShared, SharedNumber: &one}, {Kind: api.StepInline, Action: "End."}}}}, nil)
	}
	mk("Default user", nil, nil)
	mk("Own user", []api.Param{{Key: "email", Type: api.ParamText}}, []api.DataRow{{Values: map[string]string{"email": "vip@example.test"}}})

	// Versions: change, read the old one, restore it.
	content := shared.SharedContent
	content.Steps = []api.SharedLine{{Action: "Changed."}}
	lena.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 1, SharedContent: content}, &shared)
	var old api.SharedContent
	lena.must(200, "GET", "/api/projects/CHK/shared-steps/1/versions/1", nil, &old)
	if len(old.Steps) != 2 || old.Steps[0].Action != "Open {base_url}/login." || old.Params[2].Default != "hunter22" {
		t.Fatalf("version 1: %+v", old)
	}
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	var masked api.SharedContent
	vic.must(200, "GET", "/api/projects/CHK/shared-steps/1/versions/1", nil, &masked)
	if masked.Params[2].Default == "hunter22" || masked.Params[0].Default != "https://staging.acme.dev" {
		t.Fatalf("a viewer must get a mask for the secret default of an old version: %+v", masked.Params)
	}
	lena.must(404, "GET", "/api/projects/CHK/shared-steps/1/versions/9", nil, nil)
	lena.must(409, "POST", "/api/projects/CHK/shared-steps/1/restore", api.RestoreRequest{Version: 2}, nil)
	vic.must(403, "POST", "/api/projects/CHK/shared-steps/1/restore", api.RestoreRequest{Version: 1}, nil)
	var restored api.SharedStep
	lena.must(200, "POST", "/api/projects/CHK/shared-steps/1/restore", api.RestoreRequest{Version: 1}, &restored)
	if restored.Version != 3 || len(restored.Steps) != 2 || restored.UsedIn != 2 {
		t.Fatalf("after the restore: %+v", restored)
	}
	var versions []api.SharedVersion
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1/versions", nil, &versions)
	if len(versions) != 3 || versions[0].Summary != "Restored version 1" || !versions[0].Current {
		t.Fatalf("versions: %+v", versions)
	}

	// Back to steps: a lead or an admin only. Each case gets the lines, and the shared step is gone.
	lena.must(403, "POST", "/api/projects/CHK/shared-steps/1/inline", nil, nil)
	var res api.CaseBulkResult
	a.must(200, "POST", "/api/projects/CHK/shared-steps/1/inline", nil, &res)
	if res.Cases != 2 || res.Versions != 2 {
		t.Fatalf("result of the convert: %+v", res)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	want := []string{"Start.", "Open https://staging.acme.dev/login.", "Sign in as default@example.test with {password}.", "End."}
	got := []string{}
	for _, st := range c.Steps {
		if st.Kind != api.StepInline {
			t.Fatalf("case 1 still has a shared step: %+v", st)
		}
		got = append(got, st.Action)
	}
	if !reflect.DeepEqual(got, want) || c.Version != 2 || c.Steps[2].Expected != "default@example.test is signed in." {
		t.Fatalf("case 1 after the convert: v%d %v", c.Version, got)
	}
	// The case with its own "email" keeps the name: its test data gives the value.
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	if c.Steps[2].Action != "Sign in as {email} with {password}." {
		t.Fatalf("case 2 has the parameter, so the name must stay: %q", c.Steps[2].Action)
	}
	a.must(404, "GET", "/api/projects/CHK/shared-steps/1", nil, nil)
	var list []api.SharedSummary
	a.must(200, "GET", "/api/projects/CHK/shared-steps", nil, &list)
	if len(list) != 1 || list[0].Number != 2 {
		t.Fatalf("only the copy must stay: %+v", list)
	}
	// The history of the case still loads, with the old version that used the shared step.
	var history []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &history)
	if len(history) != 2 || !strings.Contains(history[0].Summary, "Wrote out the shared step CHK-S1") {
		t.Fatalf("history of case 1: %+v", history)
	}
}

// The audit log: who did what, with filters, pages and a CSV file.
func TestAuditLog(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Gone Soon", Key: "GONE"}, nil)
	lena := a.tester(t) // "Added the member Lena as tester"
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	var lenaID int64
	for _, u := range users {
		if u.Name == "Lena" {
			lenaID = u.ID
		}
	}
	lead := api.RoleLead
	pw := "a new password 1"
	a.must(200, "PATCH", fmt.Sprintf("/api/users/%d", lenaID), api.UserUpdate{Role: &lead, Password: &pw}, nil)
	lena.must(401, "GET", "/api/projects", nil, nil) // a new password signs the member out
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: pw}, nil)
	var tok api.Token
	lena.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	lena.must(204, "DELETE", fmt.Sprintf("/api/tokens/%d", tok.ID), nil, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, nil)
	lena.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil)
	a.must(204, "DELETE", "/api/projects/GONE?confirm=Gone+Soon", nil, nil)

	texts := func(c *client, query string) []string {
		t.Helper()
		var page api.AuditPage
		c.must(200, "GET", "/api/admin/audit"+query, nil, &page)
		out := []string{}
		for _, e := range page.Entries {
			out = append(out, e.Text)
		}
		return out
	}
	all := texts(a.client, "")
	for _, want := range []string{
		"Made the project Checkout Web (CHK)", "Added the member Lena as tester", "Changed the role of Lena to lead",
		"Set a new password for Lena", `Made the API token "CI"`, `Deleted the API token "CI"`, "Closed RUN-1", "Deleted the project Gone Soon (GONE)",
	} {
		if !slices.Contains(all, want) {
			t.Errorf("the audit log has no entry %q: %v", want, all)
		}
	}
	// The newest entry is first. A password is never in the log.
	if all[0] != "Deleted the project Gone Soon (GONE)" {
		t.Errorf("the newest entry must be first: %v", all)
	}
	if strings.Contains(strings.Join(all, "\n"), pw) {
		t.Error("the audit log holds a password")
	}

	// Filters.
	if got := texts(a.client, "?project=CHK"); !reflect.DeepEqual(got, []string{"Closed RUN-1", "Made the project Checkout Web (CHK)"}) {
		t.Errorf("entries of CHK: %v", got)
	}
	if got := texts(a.client, fmt.Sprintf("?actor=%d", lenaID)); !reflect.DeepEqual(got, []string{"Closed RUN-1", `Deleted the API token "CI"`, `Made the API token "CI"`}) {
		t.Errorf("entries of Lena: %v", got)
	}
	if got := texts(a.client, "?q=api+token&project=none"); len(got) != 2 {
		t.Errorf("search for 'api token' in the entries with no project: %v", got)
	}
	if got := texts(a.client, "?actor=ai"); len(got) != 0 {
		t.Errorf("the AI did nothing: %v", got)
	}

	// Pages: 50 entries, then the older ones.
	for i := 0; i < auditPageSize; i++ {
		a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: fmt.Sprintf("T%d", i)}, nil)
	}
	var first, second api.AuditPage
	a.must(200, "GET", "/api/admin/audit", nil, &first)
	if len(first.Entries) != auditPageSize || !first.More {
		t.Fatalf("first page: %d entries, more = %v", len(first.Entries), first.More)
	}
	a.must(200, "GET", fmt.Sprintf("/api/admin/audit?before=%d", first.Entries[auditPageSize-1].ID), nil, &second)
	if len(second.Entries) != len(all) || second.More || second.Entries[0].Text != "Deleted the project Gone Soon (GONE)" {
		t.Fatalf("second page: %d entries, more = %v", len(second.Entries), second.More)
	}

	// Only an admin reads the audit log. The CSV file has the same entries.
	lena.must(403, "GET", "/api/admin/audit", nil, nil)
	lena.must(403, "GET", "/api/admin/audit.csv", nil, nil)
	res, err := a.http.Get(a.base + "/api/admin/audit.csv?project=CHK")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") || len(lines) != 3 ||
		lines[0] != "time,who,project,what" || !strings.HasSuffix(lines[1], ",Lena,CHK,Closed RUN-1") {
		t.Fatalf("CSV file: status %d, %q", res.StatusCode, body)
	}

	// Each member can change the own name. A name that a spreadsheet program
	// reads as a formula gets a "'" in front, as the text of an entry does.
	lena.must(200, "PATCH", "/api/me", api.ProfileUpdate{Name: ptr("=1+1")}, nil)
	res, err = a.http.Get(a.base + fmt.Sprintf("/api/admin/audit.csv?actor=%d", lenaID))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ = io.ReadAll(res.Body)
	if !strings.Contains(string(body), ",'=1+1,") || strings.Contains(string(body), ",=1+1,") {
		t.Fatalf("a name that is a formula: %q", body)
	}

	// After a change of the key, the old key still filters: a saved link or
	// a bookmark keeps working, as the other routes of a project do.
	shop := "SHOP"
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &shop}, nil)
	byNew, byOld := texts(a.client, "?project=SHOP"), texts(a.client, "?project=chk")
	if !slices.Contains(byNew, "Closed RUN-1") || !reflect.DeepEqual(byOld, byNew) {
		t.Errorf("entries by the old key %v, by the new key %v", byOld, byNew)
	}
}

const auditPageSize = 50

// "Fill with AI": the AI suggests data rows. It gets the rows of the case
// without the secret values, and a person adds a row to the case.
func TestFillWithAI(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	content := api.CaseContent{Title: "Pay with a card",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay with {card} of {brand} and {cvc}.", Expected: "The order is confirmed."}},
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "brand", Type: api.ParamList, Options: []string{"Visa", "Amex"}},
			{Key: "cvc", Type: api.ParamSecret}},
		Rows: []api.DataRow{{Values: map[string]string{"card": "Visa", "brand": "Visa", "cvc": "7421"}}}}
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: content}, nil)

	// With no AI key there is nothing to ask.
	a.must(409, "POST", "/api/projects/CHK/cases/1/row-suggestions", nil, nil)
	a.setKey(t)
	a.ai.sent = nil
	var q api.Queued
	a.must(202, "POST", "/api/projects/CHK/cases/1/row-suggestions", nil, &q)
	a.must(202, "POST", "/api/projects/CHK/cases/1/row-suggestions", nil, nil) // a second request while the first waits makes no second task
	var sug api.RowSuggestions
	a.must(200, "GET", "/api/projects/CHK/cases/1/row-suggestions", nil, &sug)
	if !sug.Waiting || len(sug.Rows) != 0 {
		t.Fatalf("before the AI answers: %+v", sug)
	}
	a.srv.WorkAll(t.Context())
	if len(a.ai.sent) != 1 {
		t.Fatalf("two requests must make one task: %d calls to the model", len(a.ai.sent))
	}
	// The model got the row, without the secret value.
	sent := a.ai.sent[0]
	if !strings.Contains(sent, `card = "Visa"`) || !strings.Contains(sent, "cvc (secret") || strings.Contains(sent, "7421") {
		t.Fatalf("what went to the model: %s", sent)
	}
	// The row has no place for the secret parameter at all. This does not lean on
	// the general scrub of secret values, which would also hide the value.
	if strings.Contains(sent, "cvc =") {
		t.Fatalf("the rows for the model have a value for the secret parameter: %s", sent)
	}

	// Of the four rows of the model, two stay. A row that the case has, and a row with a value for the
	// secret only, are left out. No row has a value for the secret, for a name that is not a parameter,
	// or for a list value that is not an option.
	a.must(200, "GET", "/api/projects/CHK/cases/1/row-suggestions", nil, &sug)
	if sug.Waiting || len(sug.Rows) != 2 || !reflect.DeepEqual(sug.Rows[0].Values, map[string]string{"card": "Visa expired", "brand": "Visa"}) ||
		sug.Rows[0].Why != "An expired card must be refused." || !reflect.DeepEqual(sug.Rows[1].Values, map[string]string{"card": "Diners"}) {
		t.Fatalf("suggestions: %+v", sug)
	}
	// A suggestion changes nothing in the case.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 1 || len(c.Rows) != 1 {
		t.Fatalf("a suggestion changed the case: v%d, %d rows", c.Version, len(c.Rows))
	}

	// A viewer cannot ask or decide. A tester can.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	vic.must(403, "POST", "/api/projects/CHK/cases/1/row-suggestions", nil, nil)
	path := fmt.Sprintf("/api/projects/CHK/cases/1/row-suggestions/%d", sug.Rows[0].ID)
	vic.must(403, "POST", path, api.RowSuggestionDecide{Status: "added"}, nil)
	lena := a.tester(t)
	lena.must(422, "POST", path, api.RowSuggestionDecide{Status: "maybe"}, nil)
	lena.must(200, "POST", path, api.RowSuggestionDecide{Status: "dismissed"}, &sug)
	if len(sug.Rows) != 1 || sug.Rows[0].Values["card"] != "Diners" {
		t.Fatalf("a dismissed row still shows: %+v", sug.Rows)
	}
	lena.must(404, "POST", path, api.RowSuggestionDecide{Status: "added"}, nil)

	// The row of another case cannot be decided through this case.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: content}, nil)
	a.must(202, "POST", "/api/projects/CHK/cases/2/row-suggestions", nil, nil)
	a.srv.WorkAll(t.Context())
	a.must(200, "GET", "/api/projects/CHK/cases/2/row-suggestions", nil, &sug)
	lena.must(404, "POST", fmt.Sprintf("/api/projects/CHK/cases/1/row-suggestions/%d", sug.Rows[0].ID), api.RowSuggestionDecide{Status: "added"}, nil)

	// A case with only secret parameters, and a case that uses a data set, are refused.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Only a secret",
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}}}}, nil)
	a.must(409, "POST", "/api/projects/CHK/cases/3/row-suggestions", nil, nil)
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Cards", Params: []api.Param{{Key: "card", Type: api.ParamText}}}, &set)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "With a set", DataSetID: &set.ID}}, nil)
	a.must(409, "POST", "/api/projects/CHK/cases/4/row-suggestions", nil, nil)
}

// "Send screenshots to the model": off on a new install. When an admin turns
// it on, the failure triage gets the pictures of the failed results.
func TestScreenshotsForTriage(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for _, title := range []string{"Pay", "Refund", "Search"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title}}, nil)
	}
	var settings api.AISettings
	a.must(200, "GET", "/api/admin/ai", nil, &settings)
	if settings.SendScreenshots {
		t.Fatal("a new install must not send screenshots")
	}

	// closed starts a run, fails cases 1 and 2 with files, passes case 3 with a picture, and closes it.
	closed := func(name string) []int64 {
		t.Helper()
		var run api.Run
		a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: name}, &run)
		ids := []int64{}
		for i, status := range []string{"failed", "failed", "passed"} {
			id := run.Items[i].Results[0].ID
			ids = append(ids, id)
			a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, id), api.ResultUpdate{Status: status, Actual: new("The page stayed empty.")}, nil)
		}
		a.upload(t, "CHK", run.Number, ids[0], "one.png", pngBytes)
		a.upload(t, "CHK", run.Number, ids[0], "two.png", pngBytes)
		a.upload(t, "CHK", run.Number, ids[0], "three.png", pngBytes) // more than 2 for one failure
		// The second failure has a text file, and a picture that was uploaded as a
		// text file. The bytes decide: the picture goes, the text does not.
		a.upload(t, "CHK", run.Number, ids[1], "log.txt", []byte("a log, not a picture"))
		a.upload(t, "CHK", run.Number, ids[1], "shot.txt", pngBytes)
		a.upload(t, "CHK", run.Number, ids[2], "passed.png", pngBytes) // the result passed
		a.ai.pictures = nil
		a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", run.Number), nil, nil)
		a.srv.WorkAll(t.Context())
		return ids
	}

	closed("Switch off")
	if len(a.ai.pictures) != 1 || len(a.ai.pictures[0]) != 0 {
		t.Fatalf("with the switch off the model must get no picture: %d requests, %v", len(a.ai.pictures), a.ai.pictures)
	}

	yes := true
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{SendScreenshots: &yes}, &settings)
	if !settings.SendScreenshots {
		t.Fatal("the switch did not stay on")
	}
	ids := closed("Switch on")
	if len(a.ai.pictures) != 1 {
		t.Fatalf("the triage must be one request: %d", len(a.ai.pictures))
	}
	got := a.ai.pictures[0]
	// Two pictures of the first failure, not the third. The picture of the second failure with the wrong
	// type goes as a PNG. Not the text file, not the picture of the passed result.
	if len(got) != 3 || got[0].MediaType != "image/png" || !bytes.Equal(got[0].Data, pngBytes) ||
		got[0].Caption != fmt.Sprintf("Screenshot of failure %d (one.png):", ids[0]) || !strings.Contains(got[1].Caption, "two.png") ||
		got[2].Caption != fmt.Sprintf("Screenshot of failure %d (shot.txt):", ids[1]) || got[2].MediaType != "image/png" {
		t.Fatalf("pictures for the model: %d, captions %q", len(got), captions(got))
	}
	if !strings.Contains(a.ai.sent[len(a.ai.sent)-1], "Some failures have a screenshot") {
		t.Error("the instructions do not say that pictures come with the failures")
	}

	// Only an admin changes the switch, and the audit log has the change.
	lena := a.tester(t)
	lena.must(403, "PATCH", "/api/admin/ai", api.AISettingsUpdate{SendScreenshots: &yes}, nil)
	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?q=screenshots", nil, &page)
	if len(page.Entries) != 1 || page.Entries[0].Text != `Turned on "Send screenshots to the model"` {
		t.Fatalf("audit log: %+v", page.Entries)
	}
}

func captions(images []ai.Image) []string {
	out := []string{}
	for _, img := range images {
		out = append(out, img.Caption)
	}
	return out
}

// The backup of a project: one JSON file for an admin, with no secret value.
func TestProjectBackup(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var folder api.Folder
	payDesc := "Cases for the payment page."
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, Description: &payDesc}, &folder)
	var shared api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps: []api.SharedLine{{Action: "Sign in with {password}."}}, Params: []api.SharedParam{{Key: "password", Type: api.ParamSecret, Default: "hunter22"}}}}, &shared)
	one := shared.Number
	content := api.CaseContent{Title: "Pay",
		Steps:  []api.Step{{Kind: api.StepShared, SharedNumber: &one}, {Kind: api.StepInline, Action: "Pay with {card} and {cvc}."}},
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "cvc", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Visa", "cvc": "7421"}}}}
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: content}, &c)
	next := c.CaseContent
	next.Title = "Pay with a card"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: next}, nil)
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Cards",
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}}, Rows: []api.DataRow{{Values: map[string]string{"pin": "9034"}}}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round", Environment: "staging"}, &run)
	res := run.Items[0].Results[0].ID
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", res), api.ResultUpdate{Status: "failed", Actual: new("The page stayed empty.")}, nil)
	a.upload(t, "CHK", 1, res, "shot.png", pngBytes)
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "PR checks", ScopeKind: "tags", ScopeTags: []string{"checkout"},
		PassRule: "all_pass", StartedBy: "ci_pr", Branch: "main", AlwaysTags: []string{"smoke"}}, nil)
	// Another project must not be in the file.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Storefront", Key: "STO"}, nil)
	a.must(201, "POST", "/api/projects/STO/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "A case of another project"}}, nil)

	lena := a.tester(t)
	lena.must(403, "GET", "/api/projects/CHK/backup", nil, nil)

	resp, err := a.http.Get(a.base + "/api/projects/CHK/backup")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), `filename="testgem-CHK-backup.json"`) {
		t.Fatalf("backup: status %d, %s", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	text := string(raw)
	for _, secret := range []string{"7421", "hunter22", "9034"} {
		if strings.Contains(text, secret) {
			t.Errorf("the backup holds the secret value %s", secret)
		}
	}
	if strings.Contains(text, "A case of another project") {
		t.Error("the backup holds a case of another project")
	}
	var file struct {
		Format  string `json:"format"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
		Folders []struct {
			Name, Kind, Description string
		} `json:"folders"`
		Cases []struct {
			Number   int
			FolderID *int64 `json:"folder_id"`
			Versions []struct {
				Version int
				Author  string
				Content api.CaseContent
			}
		} `json:"cases"`
		Shared []struct {
			Number   int
			Versions []struct{ Content api.SharedContent }
		} `json:"shared_steps"`
		DataSets []api.DataSet `json:"data_sets"`
		RunTypes []api.RunType `json:"run_types"`
		Runs     []struct {
			Number      int
			Environment string
			Items       []struct {
				CaseNumber int `json:"case_number"`
				Steps      []api.RunStep
				Results    []struct {
					Status    string
					Actual    string
					RowValues map[string]string `json:"row_values"`
					Files     []struct{ Name string }
				}
			}
		} `json:"runs"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("the backup is not JSON: %v", err)
	}
	if file.Format != "testgem-backup-1" || file.Project.Key != "CHK" || len(file.Folders) != 1 || file.Folders[0].Kind != "case" ||
		file.Folders[0].Description != payDesc {
		t.Fatalf("head of the backup: %+v %+v", file.Project, file.Folders)
	}
	if len(file.Cases) != 1 || len(file.Cases[0].Versions) != 2 || file.Cases[0].FolderID == nil {
		t.Fatalf("cases: %+v", file.Cases)
	}
	v1, v2 := file.Cases[0].Versions[0], file.Cases[0].Versions[1]
	if v1.Content.Title != "Pay" || v2.Content.Title != "Pay with a card" || v2.Author != "Maya Reyes" || len(v2.Content.Steps) != 2 ||
		v2.Content.Rows[0].Values["card"] != "Visa" || v2.Content.Rows[0].Values["cvc"] != "•••" {
		t.Fatalf("versions of the case: %+v / %+v", v1.Content, v2.Content)
	}
	if len(file.Shared) != 1 || file.Shared[0].Versions[0].Content.Title != "Sign in" || file.Shared[0].Versions[0].Content.Params[0].Default == "" {
		t.Fatalf("shared steps: %+v", file.Shared)
	}
	if len(file.DataSets) != 1 || file.DataSets[0].Name != "Cards" || len(file.RunTypes) != 4 {
		t.Fatalf("data sets and run types: %+v, %d run types", file.DataSets, len(file.RunTypes))
	}
	// A run type keeps how it starts, its branch and its "always" tags.
	if pr := file.RunTypes[3]; pr.Name != "PR checks" || pr.StartedBy != "ci_pr" || pr.Branch != "main" || !slices.Equal(pr.AlwaysTags, []string{"smoke"}) {
		t.Fatalf("the run type in the backup: %+v", pr)
	}
	if len(file.Runs) != 1 || file.Runs[0].Environment != "staging" || len(file.Runs[0].Items) != 1 {
		t.Fatalf("runs: %+v", file.Runs)
	}
	item := file.Runs[0].Items[0]
	if item.CaseNumber != 1 || len(item.Steps) != 2 || item.Steps[0].SharedTitle != "Sign in" || len(item.Results) != 1 {
		t.Fatalf("run item: %+v", item)
	}
	got := item.Results[0]
	if got.Status != "failed" || got.Actual != "The page stayed empty." || got.RowValues["card"] != "Visa" || got.RowValues["cvc"] != "•••" ||
		len(got.Files) != 1 || got.Files[0].Name != "shot.png" {
		t.Fatalf("result: %+v", got)
	}
	// The download is in the audit log.
	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?q=backup", nil, &page)
	if len(page.Entries) != 1 {
		t.Fatalf("audit log: %+v", page.Entries)
	}
}

// A quarantined case does not count for the pass rule. testgem can put a
// flaky case in quarantine by itself.
func TestQuarantine(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for _, title := range []string{"Stable", "Flaky"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title}}, nil)
	}
	lena := a.tester(t)

	// round starts a run with the two cases, gives each a result and closes it.
	round := func(second string) api.Run {
		t.Helper()
		var run api.Run
		a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
		for i, status := range []string{"passed", second} {
			a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, run.Items[i].Results[0].ID), api.ResultUpdate{Status: status}, nil)
		}
		a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", run.Number), nil, &run)
		return run
	}
	met := func(run api.Run) bool { return run.RuleMet != nil && *run.RuleMet }

	if run := round("failed"); met(run) || run.Items[1].Quarantined {
		t.Fatalf("a failed case fails the run: %+v", run.RunSummary)
	}

	// Only a lead or an admin changes the quarantine.
	lena.must(403, "PUT", "/api/projects/CHK/cases/2/quarantine", api.QuarantineRequest{On: true}, nil)
	var c api.Case
	a.must(200, "PUT", "/api/projects/CHK/cases/2/quarantine", api.QuarantineRequest{On: true}, &c)
	if !c.Quarantined || c.Version != 1 {
		t.Fatalf("case after the quarantine: quarantined %v, version %d", c.Quarantined, c.Version)
	}
	// The case still runs and still shows its failure. It does not count for the rule.
	run := round("failed")
	if !met(run) || !run.Items[1].Quarantined || run.Items[1].Status != "failed" || run.Counts.Failed != 1 {
		t.Fatalf("a run with a quarantined failure: rule met %v, item %+v, counts %+v", met(run), run.Items[1].Quarantined, run.Counts)
	}
	if got := a.found("status:quarantined"); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("search status:quarantined: %v", got)
	}
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?quarantined=1", nil, &list)
	if list.Total != 1 || !list.Cases[0].Quarantined {
		t.Errorf("filter quarantined=1: %+v", list)
	}

	// An open run follows the change of the quarantine. A closed run does not.
	var open api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Open"}, &open)
	a.must(200, "PUT", "/api/projects/CHK/cases/2/quarantine", api.QuarantineRequest{On: false}, nil)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", open.Number), nil, &open)
	if open.Items[1].Quarantined {
		t.Error("the open run still has the case in quarantine")
	}
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if !run.Items[1].Quarantined || !met(run) {
		t.Error("a closed run changed with the quarantine of the case")
	}
	for i := range open.Items {
		a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", open.Number, open.Items[i].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)
	}
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", open.Number), nil, nil)

	// Automatic: case 2 changed between failed and passed 3 times (failed, failed, passed, failed, passed), so it is flaky.
	var auto api.Automation
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	if auto.AutoQuarantine || len(auto.Quarantined) != 0 {
		t.Fatalf("before the switch: %+v", auto)
	}
	round("failed")
	round("passed")
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	if auto.Flaky != 1 || len(auto.Quarantined) != 0 {
		t.Fatalf("the case must be flaky, and with the switch off not in quarantine: flaky %d, %+v", auto.Flaky, auto.Quarantined)
	}
	yes := true
	lena.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{AutoQuarantine: &yes}, nil)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{AutoQuarantine: &yes}, nil)
	// The next run that closes puts the flaky case in quarantine. That run itself is judged before it.
	if run := round("failed"); met(run) {
		t.Fatal("the automatic quarantine must not change the run that just closed")
	}
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	if !auto.AutoQuarantine || len(auto.Quarantined) != 1 || auto.Quarantined[0].Number != 2 || !strings.Contains(auto.Quarantined[0].Reason, "automatic") {
		t.Fatalf("after the automatic quarantine: %+v", auto.Quarantined)
	}
	if run := round("failed"); !met(run) {
		t.Fatal("the next run must pass: its only failure is in quarantine")
	}
	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?actor=ai&q=quarantine", nil, &page)
	if len(page.Entries) != 1 || page.Entries[0].Text != "Put CHK-TC2 in quarantine: it is flaky" {
		t.Fatalf("audit log: %+v", page.Entries)
	}
}

// The CI pipelines of a project: the runs that CI reported, by run type and branch.
func TestPipelines(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "By hand"}, nil) // not a CI run
	send := func(key, runType, branch, status string) {
		t.Helper()
		if code, _ := a.report(t, "CHK", api.PlaywrightReport{RunKey: key, RunType: runType, Branch: branch, Shard: 1, ShardTotal: 1,
			Tests: []api.PlaywrightTest{{Title: "pays", File: "pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: status}}}); code != 200 {
			t.Fatalf("report %s: status %d", key, code)
		}
	}
	send("gh-1", "Smoke", "main", "passed")
	send("gh-2", "Smoke", "main", "failed")
	send("gh-3", "Smoke", "feature/pay", "passed")
	send("gh-4", "", "main", "passed")

	var auto api.Automation
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	if len(auto.Pipelines) != 3 {
		t.Fatalf("pipelines: %+v", auto.Pipelines)
	}
	// Newest first.
	p := auto.Pipelines
	if p[0].TypeName != "" || p[0].Branch != "main" || p[0].Runs7d != 1 {
		t.Errorf("the pipeline with no run type: %+v", p[0])
	}
	if p[1].TypeName != "Smoke" || p[1].Branch != "feature/pay" || p[1].RuleMet == nil || !*p[1].RuleMet {
		t.Errorf("Smoke on the feature branch: %+v", p[1])
	}
	if p[2].TypeName != "Smoke" || p[2].Branch != "main" || p[2].Runs7d != 2 || p[2].LastStatus != "closed" || p[2].RuleMet == nil || *p[2].RuleMet {
		t.Errorf("Smoke on main: the last run failed: %+v", p[2])
	}
}

// Admin › General and Security: the name of the install, the password and
// sign-in rules, "sign out on all devices", and the list of all API tokens.
func TestInstallSettings(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	var c api.InstallSettings
	a.must(200, "GET", "/api/admin/install", nil, &c)
	if c.Name != "" || c.MinPassword != 10 || c.SessionDays != 30 {
		t.Fatalf("settings of a new install: %+v", c)
	}
	name, min, days := " Acme QA ", 14, 7
	a.must(200, "PATCH", "/api/admin/install", api.InstallUpdate{Name: &name, MinPassword: &min, SessionDays: &days}, &c)
	if c.Name != "Acme QA" || c.MinPassword != 14 || c.SessionDays != 7 {
		t.Fatalf("after the change: %+v", c)
	}
	// One field at a time keeps the others.
	other := "QA"
	a.must(200, "PATCH", "/api/admin/install", api.InstallUpdate{Name: &other}, &c)
	if c.Name != "QA" || c.MinPassword != 14 {
		t.Fatalf("a change of the name must keep the other fields: %+v", c)
	}
	for _, bad := range []api.InstallUpdate{{MinPassword: ptr(7)}, {MinPassword: ptr(65)}, {SessionDays: ptr(0)}, {SessionDays: ptr(91)}, {Name: ptr(strings.Repeat("x", 61))}} {
		a.must(422, "PATCH", "/api/admin/install", bad, nil)
	}

	// Each visitor gets the name and the password rule, also before the sign-in.
	var session api.Session
	newClient(t, a.base).must(200, "GET", "/api/session", nil, &session)
	if session.InstallName != "QA" || session.MinPassword != 14 || session.User != nil {
		t.Fatalf("session of a visitor: %+v", session)
	}

	// The password rule is for each new password. An old, shorter password still signs in.
	a.must(422, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "13 characters"}, nil)
	var lenaUser api.User
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "14 characters."}, &lenaUser)
	a.must(422, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "correct horse", NewPassword: "too short 123"}, nil)
	short := "thirteen char"
	a.must(422, "PATCH", fmt.Sprintf("/api/users/%d", lenaUser.ID), api.UserUpdate{Password: &short}, nil)
	newClient(t, a.base).must(200, "POST", "/api/login", api.LoginRequest{Email: "maya@example.test", Password: "correct horse"}, nil)

	// A sign-in lasts the days of the setting.
	lena := newClient(t, a.base)
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "14 characters."}, nil)
	if n := a.count(t, `select count(*) from sessions where user_id = $1 and expires_at between now() + interval '6 days 23 hours' and now() + interval '7 days 1 hour'`, lenaUser.ID); n != 1 {
		t.Fatal("the sign-in of Lena must end in 7 days")
	}
	// A shorter time also ends the older sign-ins (the admin signed in with 30 days).
	one := 1
	a.must(200, "PATCH", "/api/admin/install", api.InstallUpdate{SessionDays: &one}, nil)
	if n := a.count(t, `select count(*) from sessions where expires_at > now() + interval '1 day 1 hour'`); n != 0 {
		t.Fatalf("%d sign-ins last longer than the new time", n)
	}

	// Sign a member out on all devices.
	phone := newClient(t, a.base)
	phone.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "14 characters."}, nil)
	var out api.SignedOut
	lena.must(403, "POST", fmt.Sprintf("/api/admin/users/%d/sign-out", lenaUser.ID), nil, nil)
	a.must(200, "POST", fmt.Sprintf("/api/admin/users/%d/sign-out", lenaUser.ID), nil, &out)
	if out.Sessions != 2 {
		t.Fatalf("Lena had 2 sign-ins: %+v", out)
	}
	lena.must(401, "GET", "/api/projects", nil, nil)
	phone.must(401, "GET", "/api/projects", nil, nil)
	a.must(404, "POST", "/api/admin/users/999/sign-out", nil, nil)

	// The list of all API tokens, and the delete of the token of another member.
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "14 characters."}, nil)
	var tok api.Token
	lena.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "Lena CI"}, &tok)
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "Admin CI"}, nil)
	lena.must(403, "GET", "/api/admin/tokens", nil, nil)
	var all []api.MemberToken
	a.must(200, "GET", "/api/admin/tokens", nil, &all)
	if len(all) != 2 || all[1].Name != "Lena CI" || all[1].Member.Name != "Lena" || all[1].Hint == "" {
		t.Fatalf("all tokens: %+v", all)
	}
	raw, _ := json.Marshal(all)
	if strings.Contains(string(raw), tok.Secret) {
		t.Fatal("the list of all tokens holds a token itself")
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/admin/tokens/%d", all[1].ID), nil, nil)
	a.must(404, "DELETE", fmt.Sprintf("/api/admin/tokens/%d", all[1].ID), nil, nil)
	req, _ := http.NewRequest("GET", a.base+"/api/projects", nil)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatalf("a deleted token still works: status %d", res.StatusCode)
	}

	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?project=none", nil, &page)
	texts := []string{}
	for _, e := range page.Entries {
		texts = append(texts, e.Text)
	}
	for _, want := range []string{`Changed the name of the install to "QA"`, "Changed the shortest password to 14 characters", "Changed the time that a sign-in lasts to 1 days",
		"Signed Lena out on all devices", `Deleted the API token "Lena CI" of Lena`} {
		if !slices.Contains(texts, want) {
			t.Errorf("the audit log has no entry %q: %v", want, texts)
		}
	}
}

// "Your settings": a member chooses a time zone and an appearance.
func TestUserPrefs(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	var session api.Session
	a.must(200, "GET", "/api/session", nil, &session)
	if session.Prefs == nil || session.Prefs.TimeZone != "" || session.Prefs.Theme != "system" {
		t.Fatalf("choices of a new member: %+v", session.Prefs)
	}
	a.must(200, "PATCH", "/api/me", api.ProfileUpdate{TimeZone: ptr("Asia/Makassar"), Theme: ptr("dark")}, nil)
	a.must(200, "GET", "/api/session", nil, &session)
	if session.Prefs.TimeZone != "Asia/Makassar" || session.Prefs.Theme != "dark" {
		t.Fatalf("after the change: %+v", session.Prefs)
	}
	// One field at a time keeps the other. An empty time zone is the time zone of the browser.
	a.must(200, "PATCH", "/api/me", api.ProfileUpdate{TimeZone: ptr("")}, nil)
	a.must(200, "GET", "/api/session", nil, &session)
	if session.Prefs.TimeZone != "" || session.Prefs.Theme != "dark" {
		t.Fatalf("after the empty time zone: %+v", session.Prefs)
	}
	for _, bad := range []api.ProfileUpdate{{TimeZone: ptr("Mars/Olympus")}, {TimeZone: ptr("Local")}, {Theme: ptr("pink")}} {
		a.must(422, "PATCH", "/api/me", bad, nil)
	}
	// The choices are for one member.
	lena := a.tester(t)
	lena.must(200, "GET", "/api/session", nil, &session)
	if session.Prefs.Theme != "system" {
		t.Fatalf("the choice of the admin changed Lena: %+v", session.Prefs)
	}
	// A visitor has no choices.
	newClient(t, a.base).must(200, "GET", "/api/session", nil, &session)
	if session.Prefs != nil {
		t.Fatalf("a visitor has choices: %+v", session.Prefs)
	}
	// Each member sees which model the install uses, and nothing with no key.
	var st api.AIStatus
	lena.must(200, "GET", "/api/ai/status", nil, &st)
	if st.Model != "" || st.State != "off" {
		t.Fatalf("AI status with no key: %+v", st)
	}
	a.setKey(t)
	lena.must(200, "GET", "/api/ai/status", nil, &st)
	if st.Model != "claude-sonnet-5-5" {
		t.Fatalf("AI status with a key: %+v", st)
	}
}

// The setup checklist of a project comes from facts, and the sample project
// is a real project with cases and runs.
func TestSetupAndSample(t *testing.T) {
	gh := &fakeGitHub{files: map[string]string{}}
	ghServer := httptest.NewServer(gh.handler())
	defer ghServer.Close()
	a := newFullApp(t, ghServer.URL)
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	steps := func() map[string]bool {
		t.Helper()
		var o api.Overview
		a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
		out := map[string]bool{}
		for _, st := range o.Setup {
			out[st.ID] = st.Done
		}
		if len(o.Setup) != 6 || !o.Setup[4].Optional || o.Setup[2].Optional {
			t.Fatalf("steps: %+v", o.Setup)
		}
		return out
	}
	if got := steps(); !reflect.DeepEqual(got, map[string]bool{"project": true, "ai_key": false, "cases": false, "playwright": false, "repository": false, "team": false}) {
		t.Fatalf("checklist of a new project: %v", got)
	}
	// Each step follows its own fact: one step at a time becomes done.
	only := func(done ...string) {
		t.Helper()
		got := steps()
		for id, isDone := range got {
			if want := id == "project" || slices.Contains(done, id); isDone != want {
				t.Fatalf("step %q: done = %v, want %v (all steps: %v)", id, isDone, want, got)
			}
		}
	}
	a.setKey(t)
	only("ai_key")
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	only("ai_key", "cases")
	a.mustReport(t, "CHK", "gh-1", api.PlaywrightTest{Title: "pays", File: "pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"})
	only("ai_key", "cases", "playwright")
	repo := "acme/shop"
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{RepoURL: &repo}, nil)
	// The repository counts when testgem can read it: not while GitHub is not connected.
	only("ai_key", "cases", "playwright")
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)
	only("ai_key", "cases", "playwright", "repository")
	lena := a.tester(t)
	if got := steps(); !reflect.DeepEqual(got, map[string]bool{"project": true, "ai_key": true, "cases": true, "playwright": true, "repository": true, "team": true}) {
		t.Fatalf("checklist when all is done: %v", got)
	}
	// A lead or an admin hides the checklist.
	yes := true
	lena.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{SetupHidden: &yes}, nil)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{SetupHidden: &yes}, nil)
	var o api.Overview
	a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
	if !o.SetupHidden {
		t.Fatal("the checklist is not hidden")
	}

	// The sample project. A tester cannot make a project, so not the sample either.
	lena.must(403, "POST", "/api/sample-project", nil, nil)
	var p api.Project
	a.must(201, "POST", "/api/sample-project", nil, &p)
	if p.Key != "DEMO" || p.Name != "Sample project" || p.CaseCount != 6 {
		t.Fatalf("sample project: %+v", p)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/DEMO/cases/1", nil, &c)
	if len(c.Rows) != 3 || c.Steps[0].Shared == nil || c.Steps[0].Shared.Title != "Sign in as a returning customer" {
		t.Fatalf("the first case of the sample: %d rows, steps %+v", len(c.Rows), c.Steps)
	}
	var runs []api.RunSummary
	a.must(200, "GET", "/api/projects/DEMO/runs?status=all", nil, &runs)
	if len(runs) != 3 || runs[0].Status != "open" || runs[0].Counts.Untested != 1 {
		t.Fatalf("runs of the sample: %+v", runs)
	}
	week1, week2 := runs[2], runs[1]
	if week1.RuleMet == nil || *week1.RuleMet || week1.Counts.Failed != 1 || week1.Counts.Skipped != 1 || week2.RuleMet == nil || !*week2.RuleMet {
		t.Fatalf("the two closed runs: %+v / %+v", week1, week2)
	}
	a.must(200, "GET", "/api/projects/DEMO/overview", nil, &o)
	if len(o.Trend) != 2 || o.Trend[1].PassRate != 100 {
		t.Fatalf("trend of the sample: %+v", o.Trend)
	}
	// The sample makes no AI work: each failure has a cause already.
	if n := a.count(t, `select count(*) from ai_jobs j join projects p on p.id = j.project_id where p.key = 'DEMO'`); n != 0 {
		t.Fatalf("the sample made %d AI tasks", n)
	}
	// A second request gives the same project, and makes no second one.
	a.must(200, "POST", "/api/sample-project", nil, &p)
	if p.Key != "DEMO" || a.count(t, `select count(*) from projects`) != 2 {
		t.Fatalf("second request: %+v", p)
	}
	// When another project has the key DEMO, the sample takes DEMO2.
	a.must(204, "DELETE", "/api/projects/DEMO?confirm=Sample+project", nil, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "A real demo", Key: "DEMO"}, nil)
	a.must(201, "POST", "/api/sample-project", nil, &p)
	if p.Key != "DEMO2" {
		t.Fatalf("the sample must take the next free key: %+v", p)
	}
}

// A run type says how it starts. A CI report finds its run type by the name,
// or by the branch. A run type can always include the cases with a tag.
func TestRunTypeStartAndAlwaysTags(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for title, tags := range map[string][]string{"A smoke case": {"smoke"}, "B payment case": {"payment"}, "C other case": {"other"}} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Tags: tags}}, nil)
	}
	numberOf := func(title string) int {
		t.Helper()
		var list api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?q="+url.QueryEscape(title), nil, &list)
		return list.Cases[0].Number
	}

	// "Payment" has the cases with the tag payment, and always the smoke cases.
	in := api.RunTypeInput{Name: "Payment", ScopeKind: "tags", ScopeTags: []string{"payment"}, PassRule: "all_pass", AlwaysTags: []string{" Smoke ", "smoke"}}
	var rt api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", in, &rt)
	if rt.StartedBy != "person" || !reflect.DeepEqual(rt.AlwaysTags, []string{"smoke"}) {
		t.Fatalf("new run type: %+v", rt)
	}
	var types []api.RunType
	a.must(200, "GET", "/api/projects/CHK/run-types", nil, &types)
	var payment api.RunType
	for _, x := range types {
		if x.Name == "Payment" {
			payment = x
		}
	}
	if payment.CaseCount != 2 {
		t.Fatalf("the run type must count the payment case and the smoke case: %d", payment.CaseCount)
	}
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Payment round", RunTypeID: &rt.ID}, &run)
	got := []int{}
	for _, it := range run.Items {
		got = append(got, it.CaseNumber)
	}
	want := []int{numberOf("A smoke case"), numberOf("B payment case")}
	slices.Sort(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cases of the run: %v, want %v", got, want)
	}

	// How it starts. A branch is only for a run type that CI starts.
	in.StartedBy, in.Branch = "person", "main"
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/run-types/%d", rt.ID), in, &rt)
	if rt.Branch != "" {
		t.Fatalf("a run type that a person starts has no branch: %+v", rt)
	}
	in.StartedBy = "by magic"
	a.must(422, "PUT", fmt.Sprintf("/api/projects/CHK/run-types/%d", rt.ID), in, nil)
	in.StartedBy, in.Branch = "ci_schedule", " main "
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/run-types/%d", rt.ID), in, &rt)
	if rt.StartedBy != "ci_schedule" || rt.Branch != "main" {
		t.Fatalf("run type that CI starts: %+v", rt)
	}

	// A report with no run type name finds the run type of its branch.
	send := func(key, runType, branch string) api.RunSummary {
		t.Helper()
		if code, _ := a.report(t, "CHK", api.PlaywrightReport{RunKey: key, RunType: runType, Branch: branch, Shard: 1, ShardTotal: 1,
			Tests: []api.PlaywrightTest{{Title: "smoke", File: "s.spec.ts", Line: 1, Tags: []string{"@CHK-TC1"}, Status: "passed"}}}); code != 200 {
			t.Fatalf("report %s: status %d", key, code)
		}
		var runs []api.RunSummary
		a.must(200, "GET", "/api/projects/CHK/runs?status=all", nil, &runs)
		return runs[0]
	}
	if r := send("gh-1", "", "main"); r.TypeName != "Payment" {
		t.Fatalf("a report from main must get the run type of main: %q", r.TypeName)
	}
	if r := send("gh-2", "", "feature/x"); r.TypeName != "" {
		t.Fatalf("a report from another branch has no run type: %q", r.TypeName)
	}
	// The name in the report wins over the branch.
	if r := send("gh-3", "smoke", "main"); r.TypeName != "Smoke" {
		t.Fatalf("the name of the report must win: %q", r.TypeName)
	}
	// With two run types for one branch, testgem cannot choose.
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Nightly", ScopeKind: "all", PassRule: "all_pass", StartedBy: "ci_pr", Branch: "main"}, nil)
	if r := send("gh-4", "", "main"); r.TypeName != "" {
		t.Fatalf("two run types for one branch: the run must have no type, got %q", r.TypeName)
	}
}

// "Edit first": a person changes the text of a proposed update, then accepts.
func TestEditFirst(t *testing.T) {
	a, gh := driftApp(t) // CHK-1 "Pay with a saved card", with a Playwright test
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"drift": {Mode: "ask"}}}, nil)
	// The case gets test data with a secret, and a data set is there too.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	content := c.CaseContent
	content.Params = []api.Param{{Key: "cvc", Type: api.ParamSecret}}
	content.Rows = []api.DataRow{{Values: map[string]string{"cvc": "7421"}}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: content}, &c)

	gh.set("tests/checkout.spec.ts", specSteps)
	a.sync(t)
	a.codeUpdate(t)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].Type != "update" || in.Items[0].Editable == nil {
		t.Fatalf("the proposal must wait, with text to edit: %+v", in.Items)
	}
	g := in.Items[0]
	if len(g.Editable.Steps) != 1 || g.Editable.Steps[0].Action != "Select Pay now and wait for the payment frame." || g.Editable.Title != "Pay with a saved card" {
		t.Fatalf("text to edit: %+v", g.Editable)
	}
	path := fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", g.ID)

	// A tester cannot decide an update, with or without changes. A change with no title is refused.
	edit := *g.Editable
	edit.Steps = []api.Step{{Kind: api.StepInline, Action: "Select Pay now.", Expected: "The payment frame shows."}, {Kind: api.StepInline, Action: "Wait for the frame.", Expected: "The order is confirmed."}}
	lena := a.tester(t)
	lena.must(403, "POST", path, edit, nil)
	bad := edit
	bad.Title = " "
	a.must(422, "POST", path, bad, nil)

	a.must(204, "POST", path, edit, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 3 || len(c.Steps) != 2 || c.Steps[1].Action != "Wait for the frame." {
		t.Fatalf("the case must have the text of the person: v%d %+v", c.Version, c.Steps)
	}
	// The test data of the case stays, with its secret value. The screen did not send it.
	if len(c.Rows) != 1 || c.Rows[0].Values["cvc"] != "7421" {
		t.Fatalf("the test data of the case changed: %+v", c.Rows)
	}
	// The accept does what a normal accept does: the steps are compared with
	// the code again, and the history says who did what. The person wrote 2
	// steps, and the code has 1 step name: the code does not follow the case.
	if c.SyncState != "drifted" {
		t.Fatalf("after the accept of 2 steps for 1 step name the case must be drifted: %s", c.SyncState)
	}
	var versions []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &versions)
	v := versions[0]
	if v.AuthorKind != "ai" || v.AcceptedBy == nil || v.AcceptedBy.Name != "Maya Reyes" || !strings.Contains(v.Summary, "a person changed the proposal before the accept") {
		t.Fatalf("version of the accept: %+v", v)
	}
	// The undo of the inbox still works for it.
	done := a.inbox(t, "CHK", "done")
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", done.Items[0].ID), nil, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 4 || len(c.Steps) != 1 {
		t.Fatalf("after the undo: v%d %+v", c.Version, c.Steps)
	}

	// A proposal of another kind takes no changed text.
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(t.Context())
	for _, item := range a.inbox(t, "CHK", "").Items {
		if item.Type == "case" {
			if item.Editable != nil {
				t.Fatal("a case draft has no text to edit in the inbox: the person opens the case")
			}
			a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", item.ID), edit, nil)
		}
	}
}

// The AI panel of a case gets the waiting proposals of that case only.
func TestProposalsOfOneCase(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "A case with no proposal"}}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(t.Context())
	all := a.inbox(t, "CHK", "")
	if len(all.Items) != 2 {
		t.Fatalf("the AI must draft 2 cases: %+v", all.Items)
	}
	forCase := func(n int) []api.Suggestion {
		t.Helper()
		var in api.Inbox
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/inbox?case=%d", n), nil, &in)
		return in.Items
	}
	if got := forCase(1); len(got) != 0 {
		t.Fatalf("case 1 has no proposal: %+v", got)
	}
	got := forCase(2)
	if len(got) != 1 || got[0].CaseNumber == nil || *got[0].CaseNumber != 2 || got[0].Type != "case" {
		t.Fatalf("proposals of case 2: %+v", got)
	}
	// A proposal that is decided is not in the panel any more.
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", got[0].ID), nil, nil)
	if got := forCase(2); len(got) != 0 {
		t.Fatalf("an accepted proposal still shows for the case: %+v", got)
	}
	if got := forCase(3); len(got) != 1 {
		t.Fatalf("the proposal of case 3 must still wait: %+v", got)
	}
}

// The acceptance check: the AI says which step of a case covers each
// acceptance criterion of a linked issue.
func TestAcceptanceCheck(t *testing.T) {
	a, gh := driftApp(t) // CHK-1 has one step
	gh.mu.Lock()
	gh.issues[12] = issue(12, "Pay with a saved card", "The default saved card is selected. An expired saved card cannot be used.", "")
	gh.mu.Unlock()
	a.must(200, "POST", "/api/projects/CHK/cases/1/issues", api.IssueLinkRequest{Issue: "#12"}, nil)
	issues := func() []api.CaseIssue {
		t.Helper()
		var out []api.CaseIssue
		a.must(200, "GET", "/api/projects/CHK/cases/1/issues", nil, &out)
		return out
	}
	if got := issues(); len(got) != 1 || got[0].Criteria != nil || got[0].Stale || got[0].Checking {
		t.Fatalf("a linked issue with no check: %+v", got)
	}

	// A viewer cannot ask. An issue that is not linked has no check.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	vic.must(403, "POST", "/api/projects/CHK/cases/1/issues/12/check", nil, nil)
	a.must(404, "POST", "/api/projects/CHK/cases/1/issues/99/check", nil, nil)

	calls := a.ai.calls
	a.must(202, "POST", "/api/projects/CHK/cases/1/issues/12/check", nil, nil)
	a.must(202, "POST", "/api/projects/CHK/cases/1/issues/12/check", nil, nil) // one task for two requests
	if got := issues(); !got[0].Checking {
		t.Fatal("the check must show as running")
	}
	a.srv.WorkAll(t.Context())
	if a.ai.calls != calls+1 {
		t.Fatalf("the check must be one model call: %d", a.ai.calls-calls)
	}
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "An expired saved card cannot be used.") || !strings.Contains(sent, "1. Select Pay now.") {
		t.Fatalf("the model must get the issue and the steps: %s", sent)
	}
	got := issues()[0]
	want := []api.Criterion{
		{Text: "The default saved card is selected.", Step: 1, Note: "Step 1 selects the card."},
		{Text: "An expired saved card cannot be used.", Step: 0, Note: "No step uses an expired card."},
		// The case has one step: a step number that it does not have is "no step".
		{Text: "The order email is sent.", Step: 0, Note: "A step number that the case does not have."},
	}
	if !reflect.DeepEqual(got.Criteria, want) || got.Stale || got.Checking || got.CheckedAt == nil {
		t.Fatalf("result of the check: %+v", got)
	}
	// The check changes no case and makes no proposal.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 1 || len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("the check changed the case or made a proposal: version %d", c.Version)
	}

	// A new version of the case makes the check old.
	content := c.CaseContent
	content.Steps = append(content.Steps, api.Step{Kind: api.StepInline, Action: "Use an expired card.", Expected: "The page refuses the card."})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: content}, nil)
	if got := issues()[0]; !got.Stale || len(got.Criteria) != 3 {
		t.Fatalf("after a change of the case the check must be old: %+v", got)
	}
	a.must(202, "POST", "/api/projects/CHK/cases/1/issues/12/check", nil, nil)
	a.srv.WorkAll(t.Context())
	if got := issues()[0]; got.Stale {
		t.Fatalf("a new check is not old: %+v", got)
	}
	// A change of the issue text, that the sync finds, makes the check old too.
	gh.mu.Lock()
	gh.issues[12]["body"] = "The default saved card is selected. A refund goes to the saved card."
	gh.issues[12]["updated_at"] = "2099-01-01T00:00:00Z"
	gh.mu.Unlock()
	a.sync(t)
	if got := issues()[0]; !got.Stale {
		t.Fatalf("after a change of the issue the check must be old: %+v", got)
	}

	// The case also has #12 of another repository: the project had that
	// repository before. The check reads the issue of the link that the
	// person chose, from the repository of that link.
	gh.mu.Lock()
	gh.webIssues = map[int]map[string]any{12: issue(12, "Dark mode", "The page has a dark mode switch.", "")}
	gh.mu.Unlock()
	if _, err := a.pool.Exec(t.Context(), `
		insert into case_issues (case_id, repo, number, title, state, url)
		select id, 'acme/web', 12, 'Dark mode', 'open', 'https://github.test/acme/web/issues/12' from test_cases where number = 1`); err != nil {
		t.Fatal(err)
	}
	link := func(repo string) api.CaseIssue {
		t.Helper()
		for _, i := range issues() {
			if i.Repo == repo {
				return i
			}
		}
		t.Fatalf("no link to %s", repo)
		return api.CaseIssue{}
	}
	a.must(409, "POST", "/api/projects/CHK/cases/1/issues/12/check", nil, nil) // which #12?
	a.must(404, "POST", "/api/projects/CHK/cases/1/issues/12/check?repo=acme/other", nil, nil)
	shopAt := link("acme/shop").CheckedAt
	a.must(202, "POST", "/api/projects/CHK/cases/1/issues/12/check?repo=acme/web", nil, nil)
	if !link("acme/web").Checking || link("acme/shop").Checking {
		t.Fatal("only the check of the chosen link runs")
	}
	a.srv.WorkAll(t.Context())
	sent = a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "The page has a dark mode switch.") || strings.Contains(sent, "saved card is selected") {
		t.Fatalf("the model must get the issue of acme/web: %s", sent)
	}
	if link("acme/web").CheckedAt == nil || !link("acme/shop").CheckedAt.Equal(*shopAt) {
		t.Fatal("the result must be on the link of acme/web only")
	}
	// The remove takes away the chosen link only.
	a.must(409, "DELETE", "/api/projects/CHK/cases/1/issues/12", nil, nil)
	a.must(200, "DELETE", "/api/projects/CHK/cases/1/issues/12?repo=acme/web", nil, nil)
	if got := issues(); len(got) != 1 || got[0].Repo != "acme/shop" {
		t.Fatalf("after the remove of the acme/web link: %+v", got)
	}
	a.must(200, "DELETE", "/api/projects/CHK/cases/1/issues/12", nil, nil) // one link: no repository needed
	if got := issues(); len(got) != 0 {
		t.Fatalf("after the remove of the last link: %+v", got)
	}
}

// The "/" command: a member asks the AI to write steps for a case.
func TestAskAIForSteps(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a card",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Pay with {card} and {cvc}.", Expected: "The order is confirmed."}},
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "cvc", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Visa Gold 4242", "cvc": "7421"}}}}}, nil)
	ask := api.StepRequest{Text: "the customer pays with an expired card"}

	a.must(409, "POST", "/api/projects/CHK/cases/1/step-suggestions", ask, nil) // no AI key
	a.setKey(t)
	a.must(422, "POST", "/api/projects/CHK/cases/1/step-suggestions", api.StepRequest{Text: " ab "}, nil)
	a.must(404, "POST", "/api/projects/CHK/cases/9/step-suggestions", ask, nil)
	a.ai.sent = nil
	a.must(202, "POST", "/api/projects/CHK/cases/1/step-suggestions", ask, nil)
	var sug api.StepSuggestions
	a.must(200, "GET", "/api/projects/CHK/cases/1/step-suggestions", nil, &sug)
	if !sug.Waiting || len(sug.Items) != 0 {
		t.Fatalf("before the AI answers: %+v", sug)
	}
	a.srv.WorkAll(t.Context())

	// The model got the steps, the request and the names of the parameters. It got no data row.
	sent := a.ai.sent[0]
	if !strings.Contains(sent, "the customer pays with an expired card") || !strings.Contains(sent, "{card}, {cvc}") || !strings.Contains(sent, "1. Pay with {card} and {cvc}.") {
		t.Fatalf("what went to the model: %s", sent)
	}
	if strings.Contains(sent, "Visa Gold 4242") || strings.Contains(sent, "7421") {
		t.Fatalf("a value of a data row went to the model: %s", sent)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/1/step-suggestions", nil, &sug)
	want := []api.SharedLine{
		{Action: "Enter an expired card and select Pay now.", Expected: "The page says that the card is expired."},
		{Action: "Select another card.", Expected: "The order is confirmed."},
	}
	if sug.Waiting || len(sug.Items) != 1 || sug.Items[0].Request != ask.Text || !reflect.DeepEqual(sug.Items[0].Steps, want) {
		t.Fatalf("suggestion: %+v", sug)
	}
	// A suggestion changes nothing in the case.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 1 || len(c.Steps) != 1 {
		t.Fatalf("a suggestion changed the case: v%d, %d steps", c.Version, len(c.Steps))
	}

	// A viewer cannot ask or decide. A tester can.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	vic.must(403, "POST", "/api/projects/CHK/cases/1/step-suggestions", ask, nil)
	path := fmt.Sprintf("/api/projects/CHK/cases/1/step-suggestions/%d", sug.Items[0].ID)
	vic.must(403, "POST", path, api.RowSuggestionDecide{Status: "added"}, nil)
	lena := a.tester(t)
	lena.must(200, "POST", path, api.RowSuggestionDecide{Status: "added"}, &sug)
	if len(sug.Items) != 0 {
		t.Fatalf("a decided suggestion still shows: %+v", sug.Items)
	}
	lena.must(404, "POST", path, api.RowSuggestionDecide{Status: "dismissed"}, nil)

	// An answer with no steps makes no suggestion. The task shows as failed, with a reason.
	a.must(202, "POST", "/api/projects/CHK/cases/1/step-suggestions", api.StepRequest{Text: "write nothing please"}, nil)
	a.srv.WorkAll(t.Context())
	a.must(200, "GET", "/api/projects/CHK/cases/1/step-suggestions", nil, &sug)
	if sug.Waiting || len(sug.Items) != 0 {
		t.Fatalf("an empty answer: %+v", sug)
	}
	if in := a.inbox(t, "CHK", ""); len(in.Failed) != 1 || !strings.Contains(in.Failed[0].Error, "The AI wrote no steps") {
		t.Fatalf("the failed task: %+v", in.Failed)
	}
}

// The weekly summary of a project: the AI gets counts and names only.
func TestWeekSummary(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "No Runs", Key: "NOR"}, nil)
	for _, title := range []string{"Pay with a saved card", "Refund an order"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title,
			Steps: []api.Step{{Kind: api.StepInline, Action: "A secret step text that the summary must not get.", Expected: "It works."}}}}, nil)
	}
	overview := func() api.Overview {
		t.Helper()
		var o api.Overview
		a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
		return o
	}

	a.must(409, "POST", "/api/projects/CHK/summary", nil, nil) // the AI is off
	a.setKey(t)
	a.must(409, "POST", "/api/projects/CHK/summary", nil, nil) // no run in the last 7 days
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Weekly regression"}, &run)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)
	failed := run.Items[1].Results[0].ID
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", failed), api.ResultUpdate{Status: "failed", Actual: new("A note of the tester that the summary must not get.")}, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d/label", failed), api.LabelRequest{Label: "product_bug"}, nil)
	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil)
	a.srv.WorkAll(t.Context())

	// A tester cannot ask. A lead or an admin can. Two requests make one task.
	lena := a.tester(t)
	lena.must(403, "POST", "/api/projects/CHK/summary", nil, nil)
	calls := a.ai.calls
	a.must(202, "POST", "/api/projects/CHK/summary", nil, nil)
	a.must(202, "POST", "/api/projects/CHK/summary", nil, nil)
	if o := overview(); !o.WeekSummaryWaiting || o.WeekSummary != "" {
		t.Fatalf("before the AI answers: %+v", o)
	}
	a.srv.WorkAll(t.Context())
	if a.ai.calls != calls+1 {
		t.Fatalf("the summary must be one model call: %d", a.ai.calls-calls)
	}
	o := overview()
	if o.WeekSummary != "One of two runs met its pass rule. One product bug in Pay is open." || o.WeekSummaryAt == nil || o.WeekSummaryWaiting {
		t.Fatalf("summary on the overview: %q", o.WeekSummary)
	}
	// The model got the run, the counts and the names of the failed cases. It got no step text and no note.
	sent := a.ai.sent[len(a.ai.sent)-1]
	for _, want := range []string{`RUN-1 "Weekly regression"`, "50% passed", "the pass rule was not met", "product bug: 1 (cases: Refund an order)", "Test cases: 2 (2 new in the last 7 days)"} {
		if !strings.Contains(sent, want) {
			t.Errorf("the facts for the model have no %q: %s", want, sent)
		}
	}
	for _, never := range []string{"A secret step text", "A note of the tester"} {
		if strings.Contains(sent, never) {
			t.Errorf("the model got %q", never)
		}
	}

	// The worker asks one time each week, only for a project with a closed run of that week.
	jobs := func() int { return a.count(t, `select count(*) from ai_jobs where kind = 'week_summary'`) }
	before := jobs()
	a.srv.QueueWeekSummaries(t.Context())
	if jobs() != before {
		t.Fatal("a summary of today must not be written again by the worker, and a project with no run gets none")
	}
	if _, err := a.pool.Exec(t.Context(), `update projects set week_summary_at = now() - interval '8 days' where key = 'CHK'`); err != nil {
		t.Fatal(err)
	}
	a.srv.QueueWeekSummaries(t.Context())
	a.srv.QueueWeekSummaries(t.Context()) // a task that waits is not added a second time
	if jobs() != before+1 {
		t.Fatalf("an old summary must get one new task: %d new", jobs()-before)
	}
	if n := a.count(t, `select count(*) from ai_jobs j join projects p on p.id = j.project_id where j.kind = 'week_summary' and p.key = 'NOR'`); n != 0 {
		t.Fatal("a project with no run got a summary task")
	}

	// A failed summary is not asked for again by the worker for 24 hours. Each
	// try is a paid model call, and the worker looks every 15 minutes.
	exec := func(sql string) {
		t.Helper()
		if _, err := a.pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update ai_jobs set status = 'failed', error = 'The AI wrote an empty summary.', finished_at = now() where kind = 'week_summary' and status = 'queued'`)
	a.srv.QueueWeekSummaries(t.Context())
	if jobs() != before+1 {
		t.Fatal("the worker asked again right after a failed summary")
	}
	exec(`update ai_jobs set finished_at = now() - interval '25 hours' where kind = 'week_summary' and status = 'failed'`)
	a.srv.QueueWeekSummaries(t.Context())
	if jobs() != before+2 {
		t.Fatalf("after 24 hours the worker must ask again: %d new", jobs()-before)
	}
	// A person can ask at once after a failure.
	exec(`update ai_jobs set status = 'failed', finished_at = now() where kind = 'week_summary' and status = 'queued'`)
	a.must(202, "POST", "/api/projects/CHK/summary", nil, nil)
	if jobs() != before+3 {
		t.Fatal("'Write again' after a failed summary must add a task")
	}
	a.srv.WorkAll(t.Context())

	// A run that started more than 7 days ago and closed this week is in the
	// summary. Without it the worker found a project to sum up, the task found
	// no run, and the worker asked again every 15 minutes.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Long Run", Key: "LNG"}, nil)
	a.must(201, "POST", "/api/projects/LNG/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in"}}, nil)
	var long api.Run
	a.must(201, "POST", "/api/projects/LNG/runs", api.RunCreate{Name: "Slow regression"}, &long)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/LNG/runs/1/results/%d", long.Items[0].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)
	a.must(200, "POST", "/api/projects/LNG/runs/1/close", nil, nil)
	exec(`update runs set created_at = now() - interval '9 days', closed_at = now() - interval '1 day' where project_id = (select id from projects where key = 'LNG')`)
	lngJobs := func() int {
		return a.count(t, `select count(*) from ai_jobs j join projects p on p.id = j.project_id where j.kind = 'week_summary' and p.key = 'LNG'`)
	}
	a.srv.QueueWeekSummaries(t.Context())
	a.srv.WorkAll(t.Context())
	var lo api.Overview
	a.must(200, "GET", "/api/projects/LNG/overview", nil, &lo)
	if lo.WeekSummary == "" || !strings.Contains(a.ai.sent[len(a.ai.sent)-1], `RUN-1 "Slow regression"`) {
		t.Fatalf("a run that closed this week must be in the summary: %q", lo.WeekSummary)
	}
	a.srv.QueueWeekSummaries(t.Context())
	if n := lngJobs(); n != 1 {
		t.Fatalf("the worker must ask one time: %d tasks", n)
	}
}

// "Ready to automate": the AI rates the manual cases, when a lead asks.
func TestAutomationRating(t *testing.T) {
	a, _ := driftApp(t) // CHK-1 is automated: a rating is for manual cases only
	mk := func(title string) {
		t.Helper()
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title,
			Steps:  []api.Step{{Kind: api.StepInline, Action: "Do the thing with {cvc}.", Expected: "It works."}},
			Params: []api.Param{{Key: "cvc", Type: api.ParamSecret}},
			Rows:   []api.DataRow{{Values: map[string]string{"cvc": "7421"}}}}}, nil)
	}
	mk("Apply a discount code")      // CHK-2
	mk("Check the look of the cart") // CHK-3: the fake AI says "not ready"
	rating := func() api.AutomationRating {
		t.Helper()
		var out api.AutomationRating
		a.must(200, "GET", "/api/projects/CHK/automation/rating", nil, &out)
		return out
	}
	if r := rating(); r.Unrated != 2 || r.ReadyCount != 0 || r.Waiting {
		t.Fatalf("before the rating: %+v", r)
	}
	lena := a.tester(t)
	lena.must(403, "POST", "/api/projects/CHK/automation/rating", nil, nil)

	calls := a.ai.calls
	a.must(202, "POST", "/api/projects/CHK/automation/rating", nil, nil)
	a.must(202, "POST", "/api/projects/CHK/automation/rating", nil, nil) // one task for two requests
	if !rating().Waiting {
		t.Fatal("the rating must show as running")
	}
	a.srv.WorkAll(t.Context())
	if a.ai.calls != calls+1 {
		t.Fatalf("2 cases must be one model call: %d", a.ai.calls-calls)
	}
	// The model got the two manual cases with their steps. It got no data row, and not the automated case.
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "Case 2: Apply a discount code") || !strings.Contains(sent, "1. Do the thing with {cvc}.") ||
		strings.Contains(sent, "Case 1:") || strings.Contains(sent, "7421") {
		t.Fatalf("what went to the model: %s", sent)
	}
	r := rating()
	if r.ReadyCount != 1 || r.NotReadyCount != 1 || r.Unrated != 0 || r.Waiting || len(r.Ready) != 1 ||
		r.Ready[0].Number != 2 || r.Ready[0].Reason != "Each step is exact and each result shows on the page." {
		t.Fatalf("after the rating: %+v", r)
	}
	var o api.Overview
	a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
	if o.ReadyToAutomate != 1 {
		t.Fatalf("the overview must count 1 case as ready: %d", o.ReadyToAutomate)
	}
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?ready=1", nil, &list)
	if list.Total != 1 || list.Cases[0].Number != 2 {
		t.Fatalf("the filter for the ready cases: %+v", list)
	}
	// Each case has a rating: there is nothing to rate.
	a.must(409, "POST", "/api/projects/CHK/automation/rating", nil, nil)

	// A new version of a case has no rating. Only that case is rated again.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	content := c.CaseContent
	content.Title = "Apply a discount code at the checkout"
	a.must(200, "PUT", "/api/projects/CHK/cases/2", api.CaseSave{BaseVersion: 1, CaseContent: content}, nil)
	if r := rating(); r.ReadyCount != 0 || r.Unrated != 1 || r.NotReadyCount != 1 {
		t.Fatalf("after a change of case 2: %+v", r)
	}
	a.must(202, "POST", "/api/projects/CHK/automation/rating", nil, nil)
	a.srv.WorkAll(t.Context())
	sent = a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "Case 2:") || strings.Contains(sent, "Case 3:") {
		t.Fatalf("only the case with no rating goes to the model again: %s", sent)
	}
	if r := rating(); r.ReadyCount != 1 || r.Unrated != 0 {
		t.Fatalf("after the second rating: %+v", r)
	}
}

// "AI picks cases for what changed": a run type whose cases the AI chooses
// from the files that changed in the repository since its last run.
func TestAIPicksCases(t *testing.T) {
	a, gh := driftApp(t) // CHK-1 "Pay with a saved card"
	mk := func(title string, tags ...string) {
		t.Helper()
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Tags: tags,
			Steps:  []api.Step{{Kind: api.StepInline, Action: "Do the thing with {cvc}.", Expected: "It works."}},
			Params: []api.Param{{Key: "cvc", Type: api.ParamSecret}},
			Rows:   []api.DataRow{{Values: map[string]string{"cvc": "7421"}}}}}, nil)
	}
	mk("Add a product to the cart")  // CHK-2
	mk("Search for a product")       // CHK-3
	mk("Sign in", "smoke")           // CHK-4: always in a run of the type
	mk("Remove a product from cart") // CHK-5

	// The AI picks only for a run that a person starts.
	a.must(422, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "PR", ScopeKind: "ai", PassRule: "all_pass", StartedBy: "ci_pr"}, nil)
	var typ, other api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Changed", ScopeKind: "ai", PassRule: "all_pass", AlwaysTags: []string{"smoke"}}, &typ)
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Everything", ScopeKind: "all", PassRule: "all_pass"}, &other)
	path := fmt.Sprintf("/api/projects/CHK/run-types/%d/pick", typ.ID)
	state := func() api.PickState {
		t.Helper()
		var out api.PickState
		a.must(200, "GET", path, nil, &out)
		return out
	}
	numbers := func(p *api.CasePick) []int {
		out := []int{}
		for _, c := range p.Cases {
			out = append(out, c.Number)
		}
		return out
	}
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/run-types/%d/pick", other.ID), nil, nil) // not a type for the AI
	// A run of the type with no list of cases has nothing to run.
	a.must(422, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "No pick", RunTypeID: &typ.ID}, nil)
	if s := state(); s.Waiting || s.Pick != nil || s.Error != "" {
		t.Fatalf("before a pick: %+v", s)
	}

	// GitHub has no commit to give: the request fails, and the member reads why.
	gh.mu.Lock()
	gh.noCommits = true
	gh.mu.Unlock()
	a.must(202, "POST", path, nil, nil)
	a.srv.WorkAll(t.Context())
	if s := state(); s.Waiting || s.Pick != nil || !strings.Contains(s.Error, "newest commit") {
		t.Fatalf("a pick that failed: %+v", s)
	}
	gh.mu.Lock()
	gh.noCommits = false
	gh.mu.Unlock()

	// The first run of the type: no commit to compare with, so all cases and no model call.
	gh.mu.Lock()
	gh.head = "aaa111"
	gh.mu.Unlock()
	calls := a.ai.calls
	lena := a.tester(t)
	lena.must(202, "POST", path, nil, nil) // a tester can start a run, so a tester can ask
	a.must(202, "POST", path, nil, nil)    // one task for two requests
	if !state().Waiting {
		t.Fatal("the pick must show as running")
	}
	a.srv.WorkAll(t.Context())
	first := state()
	if first.Waiting || first.Error != "" || first.Pick == nil || !slices.Equal(numbers(first.Pick), []int{1, 2, 3, 4, 5}) ||
		first.Pick.BaseSHA != "" || first.Pick.HeadSHA != "aaa111" || a.ai.calls != calls ||
		a.count(t, `select count(*) from case_picks`) != 1 {
		t.Fatalf("the first pick: %+v, model calls %d", first.Pick, a.ai.calls-calls)
	}

	// The run keeps the commit of the pick and the reason for each case.
	// The person took CHK-1 and CHK-2 from the list.
	var run api.Run
	a.must(422, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Wrong type", RunTypeID: &other.ID, CaseNumbers: []int{1}, PickID: &first.Pick.ID}, nil)
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "First", RunTypeID: &typ.ID, CaseNumbers: []int{1, 2}, PickID: &first.Pick.ID}, &run)
	if len(run.Items) != 2 || !strings.Contains(run.Items[0].PickReason, "No earlier commit") {
		t.Fatalf("the items of the first run: %+v", run.Items)
	}
	if a.count(t, `select count(*) from runs where number = $1 and commit_sha = 'aaa111'`, run.Number) != 1 {
		t.Fatal("the run must keep the commit of the pick")
	}

	// No new commit: only the cases that the type always includes, and no model call.
	a.must(202, "POST", path, nil, nil)
	a.srv.WorkAll(t.Context())
	same := state()
	if !slices.Equal(numbers(same.Pick), []int{4}) || !strings.Contains(same.Pick.Note, "no new commit") ||
		!strings.Contains(same.Pick.Cases[0].Why, `"smoke"`) || a.ai.calls != calls {
		t.Fatalf("a pick with no new commit: %+v", same.Pick)
	}

	// A new commit changed the cart: the AI picks the two cart cases, and "smoke" comes with them.
	gh.mu.Lock()
	gh.head, gh.changed = "bbb222", []string{"src/pages/cart.tsx", "README.md"}
	gh.mu.Unlock()
	a.must(202, "POST", path, nil, nil)
	a.srv.WorkAll(t.Context())
	pick := state().Pick
	if a.ai.calls != calls+1 || !slices.Equal(gh.compared, []string{"aaa111...bbb222"}) {
		t.Fatalf("model calls %d, compares %v", a.ai.calls-calls, gh.compared)
	}
	// The fake AI also gives each case two times and a case that does not exist: testgem drops them.
	if !slices.Equal(numbers(pick), []int{2, 5, 4}) || pick.Files != 2 || pick.BaseSHA != "aaa111" || pick.HeadSHA != "bbb222" ||
		pick.Cases[0].Why != "src/pages/cart.tsx changed." || pick.Cases[0].Title != "Add a product to the cart" ||
		!strings.Contains(pick.Note, "2 files changed since RUN-") {
		t.Fatalf("the pick for a change: %+v", pick)
	}
	// The model got the files and the cases: no step, and no data row.
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "- src/pages/cart.tsx (modified)") || !strings.Contains(sent, "2 | Add a product to the cart") ||
		!strings.Contains(sent, "tests/checkout.spec.ts") || strings.Contains(sent, "Do the thing") || strings.Contains(sent, "7421") {
		t.Fatalf("what went to the model: %s", sent)
	}

	// A case that is archived after the pick leaves the list.
	a.must(200, "PATCH", "/api/projects/CHK/cases/5", api.CaseMove{Archived: ptr(true)}, nil)
	if got := numbers(state().Pick); !slices.Equal(got, []int{2, 4}) {
		t.Fatalf("the list after an archive: %v", got)
	}
	// The person adds CHK-3 by hand. The run says which case the AI picked and which not.
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Second", RunTypeID: &typ.ID, CaseNumbers: []int{2, 3, 4}, PickID: &pick.ID}, &run)
	why := map[int]string{}
	for _, it := range run.Items {
		why[it.CaseNumber] = it.PickReason
	}
	if why[2] != "src/pages/cart.tsx changed." || !strings.Contains(why[3], "A person added") || !strings.Contains(why[4], "smoke") {
		t.Fatalf("the reasons in the run: %v", why)
	}
	// A run with no pick has no reasons.
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "By hand", RunTypeID: &typ.ID, CaseNumbers: []int{2}}, &run)
	if run.Items[0].PickReason != "" {
		t.Fatalf("a run with no pick: %q", run.Items[0].PickReason)
	}

	// A run that CI reported with the name of the type is not the base of the next pick.
	if _, err := a.pool.Exec(ctx, `
		insert into runs (project_id, number, name, run_type_id, type_name, pass_rule, source, commit_sha)
		select project_id, 900, 'CI', run_type_id, type_name, pass_rule, 'ci', 'ccc333' from runs where commit_sha = 'bbb222'`); err != nil {
		t.Fatal(err)
	}
	gh.mu.Lock()
	gh.head, gh.compared = "ddd444", nil
	gh.mu.Unlock()
	a.must(202, "POST", path, nil, nil)
	a.srv.WorkAll(t.Context())
	if !slices.Equal(gh.compared, []string{"bbb222...ddd444"}) {
		t.Fatalf("the base after a CI run: %v", gh.compared)
	}

	// GitHub does not have the commit of the last run any more (another
	// repository, or a changed history): the list has all cases, as for a first run.
	gh.mu.Lock()
	gh.lostBase = true
	gh.mu.Unlock()
	calls = a.ai.calls
	a.must(202, "POST", path, nil, nil)
	a.srv.WorkAll(t.Context())
	if lost := state(); lost.Error != "" || !slices.Equal(numbers(lost.Pick), []int{1, 2, 3, 4}) || lost.Pick.BaseSHA != "" ||
		!strings.Contains(lost.Pick.Note, "does not have the commit of RUN-") || a.ai.calls != calls {
		t.Fatalf("a pick when the old commit is gone: %+v", lost)
	}

	// A viewer reads the pick and cannot ask for one.
	vera, _ := a.member(t, "Vera", api.RoleViewer)
	vera.must(200, "GET", path, nil, nil)
	vera.must(403, "POST", path, nil, nil)

	// No GitHub token: testgem says so at once.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("")}, nil)
	a.must(409, "POST", path, nil, nil)
}

// A project with more cases than the model gets: the "always" cases and the
// list of a first run come from all cases, not from the cases of the model.
func TestAIPicksPastTheLimit(t *testing.T) {
	t.Cleanup(server.SetMaxPickCases(2)) // the model gets CHK-1 and CHK-2
	a, gh := driftApp(t)                 // CHK-1
	for _, c := range []api.CaseContent{{Title: "Add a product to the cart"}, {Title: "Search for a product"}, {Title: "Sign in", Tags: []string{"smoke"}}} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: c}, nil) // CHK-2, CHK-3, CHK-4
	}
	var typ api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Changed", ScopeKind: "ai", PassRule: "all_pass", AlwaysTags: []string{"smoke"}}, &typ)
	path := fmt.Sprintf("/api/projects/CHK/run-types/%d/pick", typ.ID)
	pick := func() *api.CasePick {
		t.Helper()
		a.must(202, "POST", path, nil, nil)
		a.srv.WorkAll(t.Context())
		var out api.PickState
		a.must(200, "GET", path, nil, &out)
		if out.Pick == nil {
			t.Fatalf("no pick: %+v", out)
		}
		return out.Pick
	}
	numbers := func(p *api.CasePick) []int {
		out := []int{}
		for _, c := range p.Cases {
			out = append(out, c.Number)
		}
		return out
	}

	// The first run of the type takes all cases, also past the limit of the model.
	gh.mu.Lock()
	gh.head = "aaa111"
	gh.mu.Unlock()
	first := pick()
	if got := numbers(first); !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Fatalf("the first pick must have all cases: %v", got)
	}
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "First", RunTypeID: &typ.ID, CaseNumbers: numbers(first), PickID: &first.ID}, nil)

	// A change of the cart: the model gets CHK-1 and CHK-2 and picks CHK-2.
	// CHK-4 has the tag "smoke": it comes with the pick, also past the limit.
	gh.mu.Lock()
	gh.head, gh.changed = "bbb222", []string{"src/pages/cart.tsx"}
	gh.mu.Unlock()
	next := pick()
	sent := a.ai.sent[len(a.ai.sent)-1]
	if got := numbers(next); !slices.Equal(got, []int{2, 4}) || !strings.Contains(next.Cases[1].Why, `"smoke"`) {
		t.Fatalf("the pick past the limit: %+v", next.Cases)
	}
	if strings.Contains(sent, "3 | Search") || !strings.Contains(next.Note, "the AI read the first 2") {
		t.Fatalf("the model must get 2 cases, and the note must say so: %q\n%s", next.Note, sent)
	}
}

// sendPhoto sends a file as the photo of the member. It gives the status and the member.
func (c *client) sendPhoto(data []byte) (int, api.User) {
	c.t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", "me.png")
	if err != nil {
		c.t.Fatal(err)
	}
	part.Write(data)
	form.Close()
	req, _ := http.NewRequest("PUT", c.base+"/api/me/photo", &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var u api.User
	json.NewDecoder(res.Body).Decode(&u)
	return res.StatusCode, u
}

// "Change photo": a member sets the own photo, and each member sees it.
func TestMemberPhoto(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	lena := a.tester(t)
	me := func(c *client) api.User {
		t.Helper()
		var s api.Session
		c.must(200, "GET", "/api/session", nil, &s)
		return *s.User
	}
	if me(lena).Photo != "" {
		t.Fatal("a new member has no photo")
	}

	// Only a picture is a photo. The name and the type that the browser sends do not count.
	if st, _ := lena.sendPhoto([]byte("<html><script>alert(1)</script></html>")); st != 415 {
		t.Fatalf("a file that is no picture: status %d", st)
	}
	if st, _ := lena.sendPhoto(append(slices.Clone(pngBytes), make([]byte, 1<<20)...)); st != 413 {
		t.Fatalf("a picture of more than 1 MB: status %d", st)
	}
	if me(lena).Photo != "" {
		t.Fatal("a refused file must not be the photo")
	}

	st, u := lena.sendPhoto(pngBytes)
	if st != 200 || !strings.HasPrefix(u.Photo, fmt.Sprintf("/api/users/%d/photo?v=", u.ID)) || me(lena).Photo != u.Photo {
		t.Fatalf("the photo after the upload: status %d, %+v", st, u)
	}
	// The other members get the address in the list of members, and the bytes.
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	for _, x := range users {
		if (x.ID == u.ID) != (x.Photo != "") {
			t.Fatalf("the photos in the list of members: %+v", users)
		}
	}
	res, err := a.http.Get(a.base + u.Photo)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Equal(got, pngBytes) || res.Header.Get("Content-Type") != "image/png" ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("the photo: status %d, type %q, %d bytes", res.StatusCode, res.Header.Get("Content-Type"), len(got))
	}
	// A visitor who is not signed in gets no photo.
	out, err := http.Get(a.base + u.Photo)
	if err != nil {
		t.Fatal(err)
	}
	out.Body.Close()
	if out.StatusCode != 401 {
		t.Fatalf("a photo with no sign-in: status %d", out.StatusCode)
	}

	// A new photo has a new address, so that a browser does not show the old one.
	_, u2 := lena.sendPhoto(pngBytes)
	if u2.Photo == u.Photo || u2.Photo == "" {
		t.Fatalf("the address of the second photo: %q, the first: %q", u2.Photo, u.Photo)
	}
	// The member removes the photo.
	var gone api.User
	lena.must(200, "DELETE", "/api/me/photo", nil, &gone)
	if gone.Photo != "" || me(lena).Photo != "" {
		t.Fatal("the photo must be gone")
	}
	a.must(404, "GET", u2.Photo, nil, nil)
}

// The sample project from the review: an old key counts as used, two requests
// at the same time give one sample, and a sample that fails halfway goes away
// with all that it made.
func TestSampleProjectEdges(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()

	// A project had the key DEMO before: the sample takes DEMO2, with no error.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Shop", Key: "DEMO"}, nil)
	a.must(200, "PATCH", "/api/projects/DEMO", api.ProjectUpdate{Key: ptr("SHOP")}, nil)
	var p api.Project
	a.must(201, "POST", "/api/sample-project", nil, &p)
	if p.Key != "DEMO2" {
		t.Fatalf("the sample next to an old key: %+v", p)
	}
	a.must(204, "DELETE", "/api/projects/DEMO2?confirm=Sample+project", nil, nil)

	// The sample fails while it makes its runs. Cases, a shared step and test
	// data exist already. They must all go away, and the next request makes a full sample.
	if _, err := a.pool.Exec(ctx, dialect(`
		create function no_runs() returns trigger language plpgsql as $$ begin raise exception 'no runs today'; end $$;
		create trigger no_runs before insert on runs for each row execute function no_runs()`, `
		create trigger no_runs before insert on runs begin select raise(abort, 'no runs today'); end`)); err != nil {
		t.Fatal(err)
	}
	a.must(500, "POST", "/api/sample-project", nil, nil)
	if n := a.count(t, `select count(*) from projects where name = 'Sample project'`); n != 0 {
		t.Fatalf("%d half-made samples stay", n)
	}
	if n := a.count(t, `select count(*) from test_cases c join projects p on p.id = c.project_id where p.name <> 'Shop'`); n != 0 {
		t.Fatalf("%d cases of the half-made sample stay", n)
	}
	if _, err := a.pool.Exec(ctx, dialect(`drop trigger no_runs on runs; drop function no_runs()`, `drop trigger no_runs`)); err != nil {
		t.Fatal(err)
	}
	a.must(201, "POST", "/api/sample-project", nil, &p)
	if p.Key != "DEMO2" || p.CaseCount != 6 {
		t.Fatalf("the sample after a failed one: %+v", p)
	}
	a.must(204, "DELETE", "/api/projects/DEMO2?confirm=Sample+project", nil, nil)

	// Two requests at the same time: one makes the sample, the other gives it.
	// A short wait on each new project makes sure that the two requests overlap.
	if _, err := a.pool.Exec(ctx, dialect(`
		create function slow() returns trigger language plpgsql as $$ begin perform pg_sleep(0.3); return new; end $$;
		create trigger slow before insert on projects for each row execute function slow()`, `
		create trigger slow before insert on projects begin select tg_sleep(0.3); end`)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	status := make([]int, 2)
	keys := make([]string, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out api.Project
			status[i] = a.do("POST", "/api/sample-project", nil, &out)
			keys[i] = out.Key
		}()
	}
	wg.Wait()
	slices.Sort(status)
	if !slices.Equal(status, []int{200, 201}) || keys[0] != "DEMO2" || keys[1] != "DEMO2" {
		t.Fatalf("two requests at once: status %v, keys %v", status, keys)
	}
	if n := a.count(t, `select count(*) from test_cases c join projects p on p.id = c.project_id where p.key = 'DEMO2'`); n != 6 {
		t.Fatalf("the sample after two requests has %d cases", n)
	}
}

// An API client that accepts a proposal with an empty body ({} or null) makes
// a plain accept, as before "Edit first" was there.
func TestAcceptWithEmptyBody(t *testing.T) {
	a, gh := driftApp(t)
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"drift": {Mode: "ask"}}}, nil)
	gh.set("tests/checkout.spec.ts", specSteps)
	a.sync(t)
	a.codeUpdate(t)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].Type != "update" {
		t.Fatalf("one update must wait: %+v", in.Items)
	}
	path := fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[0].ID)
	a.must(400, "POST", path, map[string]any{"nope": 1}, nil) // unknown fields are still refused
	a.must(204, "POST", path, map[string]any{}, nil)
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Steps[0].Action != "Select Pay now and wait for the payment frame." {
		t.Fatalf("the accept must take the steps of the AI: %+v", c.Steps)
	}
	// "null" is a plain accept too: the proposal is decided, so the answer is 409, not 400 or 422.
	a.must(409, "POST", path, json.RawMessage("null"), nil)
}

// A data set delete and a case save that links the data set at the same
// moment: the delete must see the link, or the case loses its test data.
func TestDataSetDeleteWaitsForASave(t *testing.T) {
	a, _ := driftApp(t) // case CHK-1
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Cards",
		Params: []api.Param{{Key: "card", Type: api.ParamText}}, Rows: []api.DataRow{{Values: map[string]string{"card": "Visa"}}}}, &set)

	// A save works now and links the data set. Its transaction is not done yet.
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `update case_versions v set data_set_id = $1 from test_cases c
		where c.current_version_id = v.id and c.number = 1`, set.ID); err != nil {
		t.Fatal(err)
	}
	// The delete starts while the save works, and the save ends after it.
	done := make(chan int, 1)
	go func() { done <- a.do("DELETE", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID), nil, nil) }()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if st := <-done; st != 409 {
		t.Fatalf("the delete of a data set that a case uses now: status %d", st)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.DataSetID == nil || *c.DataSetID != set.ID || len(c.Rows) != 1 {
		t.Fatalf("the case lost its data set: %+v", c.DataSetID)
	}
}

// The other order: the delete ends first, while a save that links the data
// set works. The save gets a message that a person can read, not a server error.
func TestSaveAfterDataSetDelete(t *testing.T) {
	a, _ := driftApp(t)
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Cards",
		Params: []api.Param{{Key: "card", Type: api.ParamText}}, Rows: []api.DataRow{{Values: map[string]string{"card": "Visa"}}}}, &set)
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)

	tx, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from data_sets where id = $1`, set.ID); err != nil {
		t.Fatal(err)
	}
	content := c.CaseContent
	content.DataSetID = &set.ID
	var out struct {
		Error string `json:"error"`
		Field string `json:"field"`
	}
	done := make(chan int, 1)
	go func() {
		done <- a.do("PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: content}, &out)
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if st := <-done; st != 422 || out.Field != "data_set_id" {
		t.Fatalf("a save with a data set that was just deleted: status %d, %+v", st, out)
	}
}

// "Convert back to steps" while a save of the shared step works: the convert
// waits for the save, and the cases get the lines of the save.
func TestConvertWaitsForASharedSave(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var x api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps: []api.SharedLine{{Action: "Old line.", Expected: "Old result."}}}}, &x)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &x.Number}}}}, nil)

	// A save of the shared step works now, as the save does: it locks the shared step, then changes it.
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		with x as (select id, current_version_id from shared_steps where number = $1 for update)
		update shared_step_versions v set steps = '[{"action": "New line.", "expected": "New result."}]' from x where v.id = x.current_version_id`, x.Number); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		done <- a.do("POST", fmt.Sprintf("/api/projects/CHK/shared-steps/%d/inline", x.Number), nil, nil)
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if st := <-done; st != 200 {
		t.Fatalf("the convert: status %d", st)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if len(c.Steps) != 1 || c.Steps[0].Action != "New line." {
		t.Fatalf("the case must get the lines of the save: %+v", c.Steps)
	}
}

// "Your settings" saves all fields or none: a field that is not valid also
// stops the fields that are valid.
func TestProfileSavesAllOrNothing(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	lena := a.tester(t)
	prefs := func() api.Prefs {
		t.Helper()
		var s api.Session
		lena.must(200, "GET", "/api/session", nil, &s)
		return *s.Prefs
	}
	before := prefs()
	lena.must(422, "PATCH", "/api/me", api.ProfileUpdate{Name: ptr("Lena B"), TimeZone: ptr("Europe/Berlin"), Theme: ptr("dark"),
		CurrentPassword: "tester pass 1", NewPassword: "short"}, nil)
	lena.must(422, "PATCH", "/api/me", api.ProfileUpdate{TimeZone: ptr("Europe/Berlin"), Theme: ptr("pink")}, nil)
	if got := prefs(); got != before {
		t.Fatalf("a refused save changed the settings: %+v, before %+v", got, before)
	}
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	for _, u := range users {
		if u.Name == "Lena B" {
			t.Fatal("a refused save changed the name")
		}
	}
	lena.must(200, "PATCH", "/api/me", api.ProfileUpdate{TimeZone: ptr("Europe/Berlin"), Theme: ptr("dark")}, nil)
	if got := prefs(); got.TimeZone != "Europe/Berlin" || got.Theme != "dark" {
		t.Fatalf("a valid save: %+v", got)
	}
}

// A new version of a shared step shows in the history of each case that used
// the shared step at that time, and only there. It is not a version of the case.
func TestCaseSharedChanges(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	var shared api.SharedStep
	c.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title:  "Sign in",
		Steps:  []api.SharedLine{{Action: "Enter {email} and {password}.", Expected: "The account page shows."}},
		Params: []api.SharedParam{{Key: "email", Type: api.ParamText}, {Key: "password", Type: api.ParamSecret, Default: "hunter2"}},
	}}, &shared)
	one := shared.Number
	uses := api.CaseContent{Title: "Pay with a saved card", Priority: "high",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one}, {Kind: api.StepInline, Action: "Pay."}}}
	var user, other api.Case
	c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: uses}, &user)
	c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Search", Priority: "low",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Search."}}}}, &other)

	var changes []api.SharedChange
	c.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &changes)
	if len(changes) != 0 {
		t.Fatalf("the first version of a shared step changed no case: %+v", changes)
	}

	// Version 2 of the shared step changes case 1.
	sc := shared.SharedContent
	sc.Steps = []api.SharedLine{{Action: "Enter {email}, then {password} on the next screen.", Expected: "The account page shows."}}
	sc.Params[1].Default = "hunter3"
	c.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 1, SharedContent: sc}, &shared)

	c.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &changes)
	if len(changes) != 1 || changes[0].SharedNumber != 1 || changes[0].Version != 2 || changes[0].Title != "Sign in" || changes[0].Author == nil {
		t.Fatalf("after version 2 of the shared step: %+v", changes)
	}
	want := api.FieldChange{Field: "CHK-S1 · step 1",
		Old: "Enter {email} and {password}. → The account page shows.",
		New: "Enter {email}, then {password} on the next screen. → The account page shows."}
	if len(changes[0].Changes) != 1 || changes[0].Changes[0] != want {
		t.Fatalf("the changes: %+v", changes[0].Changes)
	}
	// It is not a version of the case.
	var versions []api.Version
	c.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &versions)
	if len(versions) != 1 {
		t.Fatalf("a shared step change made a case version: %d versions", len(versions))
	}
	// A case that does not use the shared step has no line.
	c.must(200, "GET", "/api/projects/CHK/cases/2/shared-changes", nil, &changes)
	if len(changes) != 0 {
		t.Fatalf("a case that does not use the shared step: %+v", changes)
	}

	// Version 3 changes only the owner: the case shows nothing new, so it has no line.
	var users []api.User
	c.must(200, "GET", "/api/users", nil, &users)
	sc.OwnerID = &users[0].ID
	c.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 2, SharedContent: sc}, &shared)
	if shared.Version != 3 {
		t.Fatalf("a new owner must make version 3, got %d", shared.Version)
	}
	c.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &changes)
	if len(changes) != 1 || changes[0].Version != 2 {
		t.Fatalf("a version with a new owner only must give no line: %+v", changes)
	}
	// Version 4 changes only a default: the case runs with the new value, so it has a line
	// with no field changes (a default can be a secret).
	sc.Params[1].Default = "hunter4"
	c.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 3, SharedContent: sc}, nil)
	c.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &changes)
	if len(changes) != 2 || changes[0].Version != 4 || len(changes[0].Changes) != 0 {
		t.Fatalf("a version with a new default must give a line: %+v", changes)
	}

	// Case 1 stops using the shared step. Version 5 of the shared step does not change it.
	inline := user.CaseContent
	inline.Steps = []api.Step{{Kind: api.StepInline, Action: "Sign in."}, {Kind: api.StepInline, Action: "Pay."}}
	c.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: inline}, nil)
	sc.Title = "Sign in as a returning customer"
	c.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 4, SharedContent: sc}, nil)
	c.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &changes)
	if len(changes) != 2 || changes[0].Version != 4 {
		t.Fatalf("a change after the case stopped using the shared step: %+v", changes)
	}

	// The list of shared steps gives the parameter names and the last change.
	var list []api.SharedSummary
	c.must(200, "GET", "/api/projects/CHK/shared-steps", nil, &list)
	if len(list) != 1 || strings.Join(list[0].Params, ",") != "email,password" || list[0].UpdatedBy == nil || list[0].ByAI || list[0].UpdatedAt.IsZero() {
		t.Fatalf("the list of shared steps: %+v", list)
	}
	if changes[0].Gone {
		t.Fatal("a shared step that is still there must not be gone")
	}
	// After "Convert back to steps" the lines stay in the history of the case, marked as
	// gone: the page and the history of the shared step do not open any more.
	c.must(200, "POST", "/api/projects/CHK/shared-steps/1/inline", nil, nil)
	c.must(404, "GET", "/api/projects/CHK/shared-steps/1", nil, nil)
	c.must(200, "GET", "/api/projects/CHK/cases/1/shared-changes", nil, &changes)
	if len(changes) != 2 || !changes[0].Gone || !changes[1].Gone {
		t.Fatalf("the lines of a converted shared step: %+v", changes)
	}

	c.must(404, "GET", "/api/projects/CHK/cases/99/shared-changes", nil, nil)
}

func TestSharedUsageLastRun(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var shared api.SharedStep
	c.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in", Steps: []api.SharedLine{{Action: "Sign in.", Expected: "The account page shows."}}}}, &shared)
	one := shared.Number
	for _, title := range []string{"Pay with a saved card", "Pay with a new card"} {
		c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Priority: "high",
			Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one}}}}, nil)
	}
	result := func(status string) {
		t.Helper()
		var run api.Run
		c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Smoke", CaseNumbers: []int{1}}, &run)
		c.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, run.Items[0].Results[0].ID), api.ResultUpdate{Status: status}, nil)
	}
	usage := func() string {
		t.Helper()
		var out []api.SharedUsage
		c.must(200, "GET", "/api/projects/CHK/shared-steps/1/usage", nil, &out)
		var parts []string
		for _, u := range out {
			parts = append(parts, fmt.Sprintf("%d:%s", u.Number, u.LastRun))
		}
		return strings.Join(parts, ",")
	}
	if got := usage(); got != "1:,2:" {
		t.Fatalf("before a run: %s", got)
	}
	// The newest run counts, not the worst one.
	result("failed")
	if got := usage(); got != "1:failed,2:" {
		t.Fatalf("after a failed run: %s", got)
	}
	result("passed")
	if got := usage(); got != "1:passed,2:" {
		t.Fatalf("after a passed run: %s", got)
	}
}

func TestSearchSharedSteps(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var cart api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Cart", Kind: api.FolderShared}, &cart)
	mk := func(title string, folder *int64, lines []api.SharedLine, params []api.SharedParam) {
		t.Helper()
		a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{FolderID: folder, SharedContent: api.SharedContent{
			Title: title, Steps: lines, Params: params}}, nil)
	}
	mk("Sign in as returning customer", nil, []api.SharedLine{
		{Action: "Open {base_url}/login.", Expected: "The form shows."},
		{Action: "Enter {email} and {password}, then select Sign in.", Expected: "The account page shows."},
	}, []api.SharedParam{{Key: "base_url", Type: api.ParamText, Default: "https://shop.test"}, {Key: "password", Type: api.ParamSecret, Default: "hunter22"}})
	mk("Reset the password", nil, []api.SharedLine{{Action: "Open the reset page."}}, nil)
	mk("Apply a coupon", &cart.ID, []api.SharedLine{{Action: "Open the cart."}, {Action: "Go back to the sign-in page.", Expected: "The form shows."}}, nil)
	for i := 4; i <= 30; i++ {
		mk(fmt.Sprintf("Filler %d", i), nil, []api.SharedLine{{Action: "Wait."}}, nil)
	}
	// A case uses the first one, so "used in" counts it.
	one := 1
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one}}}}, nil)

	search := func(c *client, query string) api.SharedPickList {
		t.Helper()
		var out api.SharedPickList
		c.must(200, "GET", "/api/projects/CHK/shared-steps/search?"+query, nil, &out)
		return out
	}
	numbers := func(l api.SharedPickList) string {
		var parts []string
		for _, x := range l.Shared {
			parts = append(parts, fmt.Sprintf("%d:%d", x.Number, x.MatchStep))
		}
		return strings.Join(parts, ",")
	}

	// No search: 25 at a time, in the order of the numbers, with the lines.
	first := search(a.client, "")
	if first.Total != 30 || len(first.Shared) != 25 || first.Shared[0].Number != 1 || first.Shared[24].Number != 25 {
		t.Fatalf("the first part: total %d, %s", first.Total, numbers(first))
	}
	s1 := first.Shared[0]
	if s1.Version != 1 || s1.UsedIn != 1 || len(s1.Steps) != 2 || s1.Steps[1].Expected != "The account page shows." || s1.Params[1].Default != "hunter22" {
		t.Fatalf("the first shared step: %+v", s1)
	}
	if got := numbers(search(a.client, "offset=25")); got != "26:0,27:0,28:0,29:0,30:0" {
		t.Fatalf("the next part: %s", got)
	}
	// A limit over 100 gives 100, not the default.
	if got := search(a.client, "limit=500"); got.Total != 30 || len(got.Shared) != 30 {
		t.Fatalf("limit=500: total %d, %d shared steps", got.Total, len(got.Shared))
	}
	// A folder that is not an ID is refused: it must not give all folders.
	a.must(422, "GET", "/api/projects/CHK/shared-steps/search?folder=Cart", nil, nil)

	// The title matches come first, then the line matches with the place of the line.
	if got := numbers(search(a.client, "q=password")); got != "2:0,1:2" {
		t.Fatalf("password: %s", got)
	}
	// Punctuation does not count, and the letter case does not count.
	if got := numbers(search(a.client, "q=SIGN+in")); got != "1:0,3:2" {
		t.Fatalf("sign in: %s", got)
	}
	// A parameter default is never searched: it can be secret.
	if got := search(a.client, "q=hunter22"); got.Total != 0 || len(got.Shared) != 0 {
		t.Fatalf("a default must not match: %+v", got)
	}
	if got := numbers(search(a.client, "q=shop.test")); got != "" {
		t.Fatalf("a default must not match: %s", got)
	}
	// The ID, in each form, comes first. "3" also finds the titles with a 3.
	for _, q := range []string{"CHK-S3", "chk-s3", "S3", "3"} {
		got := search(a.client, "q="+q)
		if len(got.Shared) == 0 || got.Shared[0].Number != 3 {
			t.Fatalf("%s: %s", q, numbers(got))
		}
	}
	if got := numbers(search(a.client, "q=3")); got != "3:0,13:0,23:0,30:0" {
		t.Fatalf("3: %s", got)
	}
	// "CHK-3" is the old form of a case ID: it finds no shared step by its ID.
	if got := numbers(search(a.client, "q=CHK-3")); got != "" {
		t.Fatalf("CHK-3: %s", got)
	}

	// The folder filter.
	if got := numbers(search(a.client, fmt.Sprintf("folder=%d", cart.ID))); got != "3:0" {
		t.Fatalf("the folder Cart: %s", got)
	}
	if got := search(a.client, "folder=none&q=coupon"); got.Total != 0 {
		t.Fatalf("no folder: %+v", got)
	}

	// The old key of the project still finds the ID.
	newKey := "SHOP"
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &newKey}, nil)
	var moved api.SharedPickList
	a.must(200, "GET", "/api/projects/SHOP/shared-steps/search?q=chk-s2", nil, &moved)
	if len(moved.Shared) == 0 || moved.Shared[0].Number != 2 {
		t.Fatalf("the old key: %+v", moved)
	}
	a.must(200, "PATCH", "/api/projects/SHOP", api.ProjectUpdate{Key: ptr("CHK")}, nil)

	// A deleted shared step is not in the list.
	a.must(204, "DELETE", "/api/projects/CHK/shared-steps/30", nil, nil)
	if got := search(a.client, ""); got.Total != 29 {
		t.Fatalf("after a delete: %d", got.Total)
	}

	// A viewer gets the mask for a secret default.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Vic", Email: "vic@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	vic := newClient(t, a.base)
	vic.must(200, "POST", "/api/login", api.LoginRequest{Email: "vic@example.test", Password: "viewer pass 1"}, nil)
	if got := search(vic, "q=S1").Shared[0].Params; got[1].Default == "hunter22" || got[0].Default != "https://shop.test" {
		t.Fatalf("a viewer must get the mask: %+v", got)
	}
}
