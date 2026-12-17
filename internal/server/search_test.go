package server_test

// API tests of the search of a project (the search page and the quick search
// of the sidebar), and of the case list with the folders inside a folder.

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// searchProject makes folders and cases where the word "variable" is in a
// folder name, a folder description, a case title, and only in the folder of
// a case.
//
//	Wholesale Price                  (description: none)
//	  Variable products              case 2 "Customer picks a size", case 3 (title has the word)
//	    Range                        case 4 "Shop shows the range"
//	  Wholesale price text           description has "variable"; case 5
//	Payment gateways
//	  Variable subscriptions         (no case)
//	case 1 "Variable price column" with no folder, high, owner Lena, tag column
func searchProject(t *testing.T) (*app, map[string]int64) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Wholesale", Key: "CHK"}, nil)
	a.tester(t) // Lena
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	var lena int64
	for _, u := range users {
		if u.Name == "Lena" {
			lena = u.ID
		}
	}
	ids := map[string]int64{}
	folder := func(name, desc, parent string) {
		in := api.FolderInput{Name: name, Kind: api.FolderCase}
		if parent != "" {
			p := ids[parent]
			in.ParentID = &p
		}
		var f api.Folder
		a.must(201, "POST", "/api/projects/CHK/folders", in, &f)
		if desc != "" {
			a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID), map[string]any{"description": desc}, nil)
		}
		ids[name] = f.ID
	}
	folder("Wholesale Price", "", "")
	folder("Variable products", "", "Wholesale Price")
	folder("Range", "", "Variable products")
	folder("Wholesale price text", "The text before the price, on simple and variable products.", "Wholesale Price")
	folder("Payment gateways", "", "")
	folder("Variable subscriptions", "", "Payment gateways")
	newCase := func(title, priority, folder string, tags []string, owner *int64) {
		c := api.CaseContent{Title: title, Priority: priority, Tags: tags, OwnerID: owner,
			Steps: []api.Step{{Kind: api.StepInline, Action: "Do it.", Expected: "It works."}}}
		in := api.CaseCreate{CaseContent: c}
		if folder != "" {
			id := ids[folder]
			in.FolderID = &id
		}
		a.must(201, "POST", "/api/projects/CHK/cases", in, nil)
	}
	newCase("Variable price column", "high", "", []string{"column"}, &lena)
	newCase("Customer picks a size", "high", "Variable products", []string{"variations"}, nil)
	newCase("Customer picks a variable item", "medium", "Variable products", []string{"variations"}, nil)
	newCase("Shop shows the range", "low", "Range", nil, nil)
	newCase("Text shows before the price", "high", "Wholesale price text", nil, nil)
	return a, ids
}

// results gives each result as "F:name" or "C:number", in the order of the answer.
func results(r api.SearchResult) []string {
	out := []string{}
	for _, it := range r.Items {
		if it.Kind == "folder" {
			out = append(out, "F:"+it.Folder.Name)
		} else {
			out = append(out, fmt.Sprintf("C:%d", it.Case.Number))
		}
	}
	return out
}

func facet(r api.SearchResult, name string) map[string]int {
	out := map[string]int{}
	for _, f := range r.Facets {
		if f.Name == name {
			for _, o := range f.Options {
				out[o.Label] = o.Count
			}
		}
	}
	return out
}

func TestProjectSearchFindsFoldersAndCases(t *testing.T) {
	a, ids := searchProject(t)
	search := func(query string) api.SearchResult {
		t.Helper()
		var r api.SearchResult
		a.must(200, "GET", "/api/projects/CHK/search?"+query, nil, &r)
		return r
	}

	// Best match: titles and names first (folders before cases), then the
	// description, then the cases that only their folder names.
	r := search("q=variable")
	want := []string{"F:Variable products", "F:Variable subscriptions", "C:1", "C:3", "F:Wholesale price text", "C:2", "C:4"}
	if got := results(r); !reflect.DeepEqual(got, want) {
		t.Errorf("q=variable: %v, want %v", got, want)
	}
	if r.Folders != 3 || r.Cases != 4 {
		t.Errorf("q=variable: %d folders and %d cases, want 3 and 4", r.Folders, r.Cases)
	}
	for _, it := range r.Items {
		if it.Kind != "folder" {
			continue
		}
		switch it.Folder.Name {
		case "Variable products":
			// The count takes in the cases of the folder inside it.
			if it.Folder.CaseCount != 3 || it.Folder.FolderCount != 1 || it.Folder.DescriptionMatch {
				t.Errorf("Variable products: %+v", *it.Folder)
			}
		case "Wholesale price text":
			if !it.Folder.DescriptionMatch {
				t.Errorf("Wholesale price text is found by its description: %+v", *it.Folder)
			}
		}
	}
	if got := facet(r, "priority"); !reflect.DeepEqual(got, map[string]int{"High": 2, "Medium": 1, "Low": 1}) {
		t.Errorf("priority counts: %v", got)
	}

	// The ID of a folder, as the folder heading shows it, finds the folder first.
	for _, q := range []string{fmt.Sprintf("CHK-F%d", ids["Range"]), fmt.Sprintf("f%d", ids["Range"])} {
		if got := results(search("q=" + q)); len(got) == 0 || got[0] != "F:Range" {
			t.Errorf("q=%s: %v, want the folder Range first", q, got)
		}
	}

	// One kind: the list has only that kind, the counts stay for both.
	r = search("q=variable&kind=cases")
	if got := results(r); !reflect.DeepEqual(got, []string{"C:1", "C:3", "C:2", "C:4"}) || r.Folders != 3 {
		t.Errorf("kind=cases: %v (folders %d)", got, r.Folders)
	}
	r = search("q=variable&kind=folders&limit=2")
	if got := results(r); !reflect.DeepEqual(got, []string{"F:Variable products", "F:Variable subscriptions"}) {
		t.Errorf("kind=folders&limit=2: %v", got)
	}

	// A filter of cases hides the folders. The options of a group are "or",
	// and the count of a group does not use its own choice.
	r = search("q=variable&priority=high,low")
	if got := results(r); !reflect.DeepEqual(got, []string{"C:1", "C:2", "C:4"}) || r.Folders != 0 {
		t.Errorf("priority=high,low: %v (folders %d)", got, r.Folders)
	}
	if got := facet(r, "priority"); got["Medium"] != 1 || got["High"] != 2 {
		t.Errorf("the priority counts must not use the priority choice: %v", got)
	}
	r = search("q=variable&priority=high&tag=variations")
	if got := results(r); !reflect.DeepEqual(got, []string{"C:2"}) {
		t.Errorf("priority=high&tag=variations: %v", got)
	}
	if got := facet(r, "tag"); got["variations"] != 1 || got["column"] != 1 {
		t.Errorf("tag counts with priority high: %v", got)
	}
	r = search("q=variable&owner=none&status=manual")
	if got := results(r); !reflect.DeepEqual(got, []string{"C:3", "C:2", "C:4"}) {
		t.Errorf("owner=none: %v", got)
	}
	if got := facet(r, "owner"); got["Lena"] != 1 || got["No owner"] != 3 {
		t.Errorf("owner counts: %v", got)
	}
	// A chosen owner with no case in the results keeps the name of the member, not the ID.
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	for _, u := range users {
		if u.Name != "Lena" {
			continue
		}
		r = search(fmt.Sprintf("q=shop&owner=%d", u.ID))
		if got, ok := facet(r, "owner")["Lena"]; !ok || got != 0 {
			t.Errorf("chosen owner with no case: %v", facet(r, "owner"))
		}
	}

	// folder_limit: the most folders in the results; the cases fill the rest.
	kinds := func(r api.SearchResult) (folders, cases int) {
		for _, it := range r.Items {
			if it.Kind == "folder" {
				folders++
			} else {
				cases++
			}
		}
		return
	}
	if f, c := kinds(search("q=variable&folder_limit=1&limit=4")); f != 1 || c != 3 {
		t.Errorf("folder_limit=1&limit=4: %d folders, %d cases", f, c)
	}
	a.must(400, "GET", "/api/projects/CHK/search?q=x&folder_limit=201", nil, nil)

	// The folder filter takes in the folders inside it, and not the folder itself.
	r = search(fmt.Sprintf("q=variable&folder=%d", ids["Wholesale Price"]))
	if got := results(r); !reflect.DeepEqual(got, []string{"F:Variable products", "C:3", "F:Wholesale price text", "C:2", "C:4"}) {
		t.Errorf("folder=Wholesale Price: %v", got)
	}
	// Filters with no words: the cases, no folders.
	r = search(fmt.Sprintf("folder=%d", ids["Variable products"]))
	if got := results(r); !reflect.DeepEqual(got, []string{"C:2", "C:3", "C:4"}) {
		t.Errorf("folder only: %v", got)
	}
	r = search("folder=none")
	if got := results(r); !reflect.DeepEqual(got, []string{"C:1"}) {
		t.Errorf("folder=none: %v", got)
	}
	// The words take the filters of the search box, and a case ID.
	if got := results(search("q=" + url.QueryEscape("priority:low variable"))); !reflect.DeepEqual(got, []string{"C:4"}) {
		t.Errorf("priority:low variable: %v", got)
	}
	if got := results(search("q=CHK-TC4")); !reflect.DeepEqual(got, []string{"C:4"}) {
		t.Errorf("q=CHK-TC4: %v", got)
	}
	// Other orders.
	if got := results(search("q=variable&kind=cases&sort=id")); !reflect.DeepEqual(got, []string{"C:1", "C:2", "C:3", "C:4"}) {
		t.Errorf("sort=id: %v", got)
	}
	if got := results(search("q=variable&kind=cases&sort=title")); !reflect.DeepEqual(got, []string{"C:2", "C:3", "C:4", "C:1"}) {
		t.Errorf("sort=title: %v", got)
	}

	// With no words and no filter, nothing.
	r = search("")
	if len(r.Items) != 0 || r.Cases != 0 || r.Folders != 0 {
		t.Errorf("no words: %+v", r)
	}
	// An archived case is not found.
	yes := true
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1}, Archived: &yes}, nil)
	if got := results(search("q=variable&kind=cases")); !reflect.DeepEqual(got, []string{"C:3", "C:2", "C:4"}) {
		t.Errorf("after the archive: %v", got)
	}
	// Bad input gets a message.
	a.must(400, "GET", "/api/projects/CHK/search?q=x&kind=steps", nil, nil)
	a.must(400, "GET", "/api/projects/CHK/search?q=x&sort=size", nil, nil)
	a.must(400, "GET", "/api/projects/CHK/search?folder=999999", nil, nil)
}

// A folder of the case list holds only the cases directly in it. The owner
// removed "Include subfolders" on 2026-12-17: an old subfolders=1 is ignored.
func TestCaseListFolderOwnCasesOnly(t *testing.T) {
	a, ids := searchProject(t)
	numbers := func(query string) []int {
		var list api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?"+query, nil, &list)
		out := []int{}
		for _, c := range list.Cases {
			out = append(out, c.Number)
		}
		if list.Total != len(out) {
			t.Fatalf("%s: total %d, but %d cases", query, list.Total, len(out))
		}
		return out
	}
	top := ids["Wholesale Price"]
	for _, query := range []string{"folder=%d", "folder=%d&subfolders=1", "folder=%d&subfolders=1&sort=title"} {
		if got := numbers(fmt.Sprintf(query, top)); len(got) != 0 {
			t.Errorf("%s: %v, want no case", query, got)
		}
		if got := numbers(fmt.Sprintf(query, ids["Range"])); !reflect.DeepEqual(got, []int{4}) {
			t.Errorf("%s, Range: %v, want [4]", query, got)
		}
	}
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{5}, FolderID: &top}, nil)
	if got := numbers(fmt.Sprintf("folder=%d&subfolders=1", top)); !reflect.DeepEqual(got, []int{5}) {
		t.Errorf("a moved case: %v, want [5]", got)
	}
}

// The case list sorts by a column (sort) in a direction (dir), with the
// number as the tie-break.
//
//	1 "beta"  high   Zoe  manual
//	2 "Alpha" low    ann  AI draft
//	3 "gamma" medium -    automated, follows its steps
//	4 "alpha" high   Zoe  drifted
//	5 "Delta" low    -    automated
func TestCaseListSort(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	_, zoe := a.member(t, "Zoe", api.RoleTester)
	_, ann := a.member(t, "ann", api.RoleTester)
	for _, c := range []struct {
		title, priority string
		owner           *int64
	}{
		{"beta", "high", &zoe}, {"Alpha", "low", &ann}, {"gamma", "medium", nil}, {"alpha", "high", &zoe}, {"Delta", "low", nil},
	} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{
			Title: c.title, Priority: c.priority, OwnerID: c.owner,
			Steps: []api.Step{{Kind: api.StepInline, Action: "Do it.", Expected: "It works."}}}}, nil)
	}
	for _, q := range []string{
		`update test_cases set review_state = 'draft' where number = 2`,
		`update test_cases set automation = 'automated', code_compare = 'same' where number = 3`,
		`update test_cases set automation = 'automated', sync_state = 'drifted' where number = 4`,
		`update test_cases set automation = 'automated' where number = 5`,
	} {
		if _, err := a.pool.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	numbers := func(query string) []int {
		t.Helper()
		var list api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?"+query, nil, &list)
		out := []int{}
		for _, c := range list.Cases {
			out = append(out, c.Number)
		}
		return out
	}
	for _, c := range []struct {
		query string
		want  []int
	}{
		{"", []int{1, 2, 3, 4, 5}},
		{"sort=id", []int{1, 2, 3, 4, 5}},
		{"sort=id&dir=desc", []int{5, 4, 3, 2, 1}},
		{"dir=desc", []int{5, 4, 3, 2, 1}},
		// Letter case does not count; the same title goes by number.
		{"sort=title", []int{2, 4, 1, 5, 3}},
		{"sort=title&dir=desc", []int{3, 5, 1, 2, 4}},
		// The shown pill: AI draft, drifted, follows steps, automated, manual.
		{"sort=status", []int{2, 4, 3, 5, 1}},
		{"sort=status&dir=desc", []int{1, 5, 3, 4, 2}},
		// By rank, not by name.
		{"sort=priority", []int{1, 4, 3, 2, 5}},
		{"sort=priority&dir=desc", []int{2, 5, 3, 1, 4}},
		// By name in any letter case; no owner last in both directions.
		{"sort=owner", []int{2, 1, 4, 3, 5}},
		{"sort=owner&dir=desc", []int{1, 4, 2, 3, 5}},
		// The next page goes on in the same order.
		{"sort=title&limit=2&offset=2", []int{1, 5}},
	} {
		if got := numbers(c.query); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.query, got, c.want)
		}
	}
	for query, msg := range map[string]string{
		"sort=bogus": `Send sort "id", "title", "status", "priority" or "owner".`,
		"sort=" + url.QueryEscape("title; drop table"): `Send sort "id", "title", "status", "priority" or "owner".`,
		"sort=title&dir=up":                            `Send dir "asc" or "desc".`,
	} {
		var e api.Error
		a.must(400, "GET", "/api/projects/CHK/cases?"+query, nil, &e)
		if e.Error != msg {
			t.Errorf("%q: message %q", query, e.Error)
		}
	}

	// The MCP tool passes the sort on.
	m := connectMCP(t, a.base, a.newToken())
	var list api.CaseList
	m.must("list_cases", map[string]any{"project": "CHK", "sort": "priority", "dir": "desc"}, &list)
	got := []int{}
	for _, c := range list.Cases {
		got = append(got, c.Number)
	}
	if !reflect.DeepEqual(got, []int{2, 5, 3, 1, 4}) {
		t.Errorf("list_cases by priority down: %v", got)
	}
}

// Over MCP the search reads the text with "[secret]" in place of each secret
// value, so a tool cannot find a case by a guess of a secret value.
func TestProjectSearchOverMCPHidesSecrets(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{
		Title:  "Log in as hunter22",
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "hunter22"}}},
	}}, nil)
	var r api.SearchResult
	a.must(200, "GET", "/api/projects/CHK/search?q=hunter22", nil, &r)
	if r.Cases != 1 {
		t.Fatalf("the search of a member in the browser: %+v", r)
	}
	m := connectMCP(t, a.base, a.newToken())
	for _, q := range []string{"hunter22", "HUNTER", "as hunt"} {
		text := m.must("search_project", map[string]any{"project": "CHK", "q": q}, &r)
		if r.Cases != 0 {
			t.Fatalf("search_project %q over MCP found a secret value: %s", q, text)
		}
	}
	m.must("search_project", map[string]any{"project": "CHK", "q": "log in"}, &r)
	if r.Cases != 1 {
		t.Fatalf("search_project finds the words that are not secret: %+v", r)
	}
}

// The Overview line of the drifted cases opens the search page with the filter of drifted cases.
func TestOverviewDriftedLinksToSearch(t *testing.T) {
	a, _ := searchProject(t)
	if _, err := a.pool.Exec(context.Background(), `update test_cases set sync_state = 'drifted' where number = 2`); err != nil {
		t.Fatal(err)
	}
	var o api.Overview
	a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
	found := false
	for _, it := range o.Attention {
		if it.Title == "Case drifted from code" {
			found = true
			if it.Link != "/search?status=drifted" {
				t.Errorf("link: %q", it.Link)
			}
		}
	}
	if !found {
		t.Errorf("no line for the drifted case: %+v", o.Attention)
	}
	var r api.SearchResult
	a.must(200, "GET", "/api/projects/CHK/search?status=drifted", nil, &r)
	if got := results(r); !reflect.DeepEqual(got, []string{"C:2"}) {
		t.Errorf("status=drifted: %v", got)
	}
}

// A long description shows only the part with the words, and the search still reads all of it.
func TestProjectSearchCutsLongFolderDescription(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	desc := strings.Repeat("Other text. ", 400) + "Pay with a **saved card** here. " + strings.Repeat("More text. ", 300)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, Description: &desc}, nil)
	var r api.SearchResult
	a.must(200, "GET", "/api/projects/CHK/search?q=saved+card", nil, &r)
	if len(r.Items) != 1 || r.Items[0].Folder == nil || !r.Items[0].Folder.DescriptionMatch {
		t.Fatalf("the search: %+v", r)
	}
	got := r.Items[0].Folder.DescriptionExcerpt
	if !strings.Contains(got, "Pay with a saved card here.") || !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") || len([]rune(got)) > 242 {
		t.Errorf("the description of the folder found: %q", got)
	}
}

// A folder description is Markdown: the search matches the words without the
// marks, and the result shows the text without them.
func TestProjectSearchFolderDescriptionWithoutMarkdown(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout", Key: "CHK"}, nil)
	desc := "## Scope\nPay with a **saved** card, see [the docs](https://example.com)."
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, Description: &desc}, nil)
	var r api.SearchResult
	a.must(200, "GET", "/api/projects/CHK/search?q="+url.QueryEscape("saved card"), nil, &r)
	if len(r.Items) != 1 || r.Items[0].Folder == nil {
		t.Fatalf("q=saved card: %v, want the folder Payment", results(r))
	}
	f := r.Items[0].Folder
	if want := "Scope Pay with a saved card, see the docs."; !f.DescriptionMatch || f.DescriptionExcerpt != want {
		t.Errorf("the folder found: match %v, description %q, want %q", f.DescriptionMatch, f.DescriptionExcerpt, want)
	}
	// The address of a link is not a word of the text.
	a.must(200, "GET", "/api/projects/CHK/search?q=example.com", nil, &r)
	if len(r.Items) != 0 {
		t.Errorf("q=example.com: %v, want nothing", results(r))
	}
}
