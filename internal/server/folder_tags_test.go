package server_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

func setFolderTags(c *client, want int, id int64, tags []string) {
	c.t.Helper()
	c.must(want, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", id), api.FolderUpdate{Tags: &tags}, nil)
}

// tagLines gives the lines of the activity log about the tags of folders.
func tagLines(a *app) []string {
	var acts []api.Activity
	a.must(200, "GET", "/api/admin/activity", nil, &acts)
	var out []string
	for _, x := range acts {
		if strings.HasPrefix(x.Text, "Changed the tags of the folder") {
			out = append(out, x.Text)
		}
	}
	return out
}

// A folder of cases has tags. A save replaces the list, cleaned as the tags
// of a case are, and logs the change.
func TestFolderTags(t *testing.T) {
	a, checkout, _ := precondProject(t)
	if got := folderOf(t, a.client, checkout).Tags; got == nil || len(got) != 0 {
		t.Fatalf("a new folder has the tags %#v, want []", got)
	}
	setFolderTags(a.client, 204, checkout, []string{"Smoke", "smoke", " ui test "})
	if got := folderOf(t, a.client, checkout).Tags; !reflect.DeepEqual(got, []string{"smoke", "ui-test"}) {
		t.Fatalf("the tags of the folder: %v", got)
	}
	if lines := tagLines(a); len(lines) != 1 || lines[0] != "Changed the tags of the folder Checkout: added smoke, ui-test" {
		t.Fatalf("the activity log: %v", lines)
	}
	// The same list again is no change, and no line.
	setFolderTags(a.client, 204, checkout, []string{"smoke", "ui-test"})
	if lines := tagLines(a); len(lines) != 1 {
		t.Errorf("a save with no change wrote a line: %v", lines)
	}
	// A rename, or a save with no tags, keeps them.
	name := "Checkout flow"
	a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", checkout), api.FolderUpdate{Name: &name}, nil)
	if got := folderOf(t, a.client, checkout).Tags; !reflect.DeepEqual(got, []string{"smoke", "ui-test"}) {
		t.Fatalf("a rename changed the tags: %v", got)
	}
	// A tester changes them; the log names the folder as it is now.
	setFolderTags(a.tester(t), 204, checkout, []string{"smoke", "pay"})
	if lines := tagLines(a); len(lines) != 2 || lines[0] != "Changed the tags of the folder Checkout flow: added pay; removed ui-test" {
		t.Fatalf("the activity log: %v", lines)
	}
	// [] removes all.
	setFolderTags(a.client, 204, checkout, []string{})
	if got := folderOf(t, a.client, checkout).Tags; len(got) != 0 {
		t.Fatalf("[] kept the tags %v", got)
	}

	// The limits.
	many := []string{}
	for i := range 51 {
		many = append(many, fmt.Sprintf("t%d", i))
	}
	setFolderTags(a.client, 422, checkout, many)
	setFolderTags(a.client, 422, checkout, []string{strings.Repeat("x", 101)})
	setFolderTags(a.client, 204, checkout, many[:50])

	// A folder of shared steps has no tags.
	var shared api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Sign in", Kind: api.FolderShared}, &shared)
	setFolderTags(a.client, 422, shared.ID, []string{"smoke"})

	// A viewer cannot change them.
	viewer, _ := a.member(t, "Vic", api.RoleViewer)
	setFolderTags(viewer, 403, checkout, []string{"smoke"})
}

// Each case in a folder, and in the folders inside it, counts as having the
// tags of the folder: run types, the search, the case list, the tag
// suggestions and the case itself.
func TestFolderTagsInherited(t *testing.T) {
	// Checkout > Payment, with CHK-TC1 in Payment, and CHK-TC2 with no folder.
	a, checkout, payment := precondProject(t)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Search the shop",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Search."}}}}, nil)
	setFolderTags(a.client, 204, checkout, []string{"checkout"})

	var byTag, always api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Checkout", ScopeKind: "tags",
		ScopeTags: []string{"checkout"}, PassRule: "all_pass"}, &byTag)
	var other api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Search", Kind: api.FolderCase}, &other)
	a.must(200, "PATCH", "/api/projects/CHK/cases/2", api.CaseMove{FolderID: &other.ID}, nil)
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Search", ScopeKind: "folders",
		ScopeFolderIDs: []int64{other.ID}, AlwaysTags: []string{"checkout"}, PassRule: "all_pass"}, &always)

	counts := func() map[string]int {
		var types []api.RunType
		a.must(200, "GET", "/api/projects/CHK/run-types", nil, &types)
		out := map[string]int{}
		for _, rt := range types {
			out[rt.Name] = rt.CaseCount
		}
		return out
	}
	runCases := func(id int64) []int {
		var run api.Run
		a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round", RunTypeID: &id}, &run)
		out := []int{}
		for _, it := range run.Items {
			out = append(out, it.CaseNumber)
		}
		slices.Sort(out)
		return out
	}
	searchTag := func() (cases []int, count int) {
		var r api.SearchResult
		a.must(200, "GET", "/api/projects/CHK/search?tag=checkout", nil, &r)
		for _, it := range r.Items {
			if it.Case != nil {
				cases = append(cases, it.Case.Number)
			}
		}
		for _, f := range r.Facets {
			for _, o := range f.Options {
				if f.Name == "tag" && o.Value == "checkout" {
					count = o.Count
				}
			}
		}
		return cases, count
	}
	listTag := func(query string) []int {
		var l api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?"+query, nil, &l)
		out := []int{}
		for _, c := range l.Cases {
			out = append(out, c.Number)
		}
		return out
	}

	if got := counts(); got["Checkout"] != 1 || got["Search"] != 2 {
		t.Errorf("the case counts of the run types: %v, want Checkout 1 and Search 2", got)
	}
	if got := runCases(byTag.ID); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("a run of the tag scope has %v, want [1]", got)
	}
	if got := runCases(always.ID); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Errorf("a run with the always tag has %v, want [1 2]", got)
	}
	if got, n := searchTag(); !reflect.DeepEqual(got, []int{1}) || n != 1 {
		t.Errorf("the search with the tag: %v (count %d), want [1] (count 1)", got, n)
	}
	if got := listTag("tag=checkout"); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("the case list with ?tag: %v", got)
	}
	if got := listTag("q=tag:checkout"); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("the case list with tag: in the words: %v", got)
	}
	var tags []string
	a.must(200, "GET", "/api/projects/CHK/tags", nil, &tags)
	if !slices.Contains(tags, "checkout") {
		t.Errorf("the tag suggestions: %v", tags)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if want := []api.FolderTag{{Tag: "checkout", FolderID: checkout, FolderName: "Checkout"}}; !reflect.DeepEqual(c.FolderTags, want) {
		t.Errorf("the folder tags of the case: %+v", c.FolderTags)
	}
	if len(c.Tags) != 0 {
		t.Errorf("the folder tags went into the own tags of the case: %v", c.Tags)
	}
	// A tag of the subfolder that the top folder has too shows one time, from the top.
	setFolderTags(a.client, 204, payment, []string{"checkout", "cards"})
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if len(c.FolderTags) != 2 || c.FolderTags[0].FolderName != "Checkout" || c.FolderTags[1].Tag != "cards" || c.FolderTags[1].FolderName != "Payment" {
		t.Errorf("the folder tags of the case: %+v", c.FolderTags)
	}
	setFolderTags(a.client, 204, payment, []string{})

	// When the case leaves the folder, it loses the tag everywhere.
	a.must(200, "PATCH", "/api/projects/CHK/cases/1", api.CaseMove{NoFolder: true}, nil)
	if got := counts(); got["Checkout"] != 0 || got["Search"] != 1 {
		t.Errorf("after the move, the case counts: %v", got)
	}
	if got, n := searchTag(); len(got) != 0 || n != 0 {
		t.Errorf("after the move, the search with the tag: %v (count %d)", got, n)
	}
	if got := listTag("tag=checkout"); len(got) != 0 {
		t.Errorf("after the move, the case list with ?tag: %v", got)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if len(c.FolderTags) != 0 {
		t.Errorf("after the move, the folder tags of the case: %+v", c.FolderTags)
	}
}

// The backup has the tags of each folder.
func TestBackupHasFolderTags(t *testing.T) {
	a, checkout, _ := precondProject(t)
	setFolderTags(a.client, 204, checkout, []string{"smoke"})
	var b struct {
		Folders []struct {
			Name string
			Tags []string
		}
	}
	a.must(200, "GET", "/api/projects/CHK/backup", nil, &b)
	for _, f := range b.Folders {
		if f.Name == "Checkout" && reflect.DeepEqual(f.Tags, []string{"smoke"}) {
			return
		}
	}
	t.Errorf("the backup has no folder tags: %+v", b.Folders)
}

// Over MCP, update_folder changes the tags, and get_case shows the folder tags.
func TestMCPFolderTags(t *testing.T) {
	a, checkout, _ := precondProject(t)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())
	m.must("update_folder", map[string]any{"project": "CHK", "id": checkout, "body": map[string]any{"tags": []string{"api"}}}, nil)
	var c api.Case
	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	if len(c.FolderTags) != 1 || c.FolderTags[0].Tag != "api" {
		t.Errorf("get_case over MCP: %+v", c.FolderTags)
	}
}

// An AI pick counts the tags of the folders of a case: the "always" tags pick
// by them, and the model reads them in the line of the case.
func TestAIPicksFolderTags(t *testing.T) {
	a, gh := driftApp(t) // CHK-1
	var top, sub api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Accounts", Kind: api.FolderCase}, &top)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Email", Kind: api.FolderCase, ParentID: &top.ID}, &sub)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in by email",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Sign in."}}}}, nil) // CHK-2, no tag of its own
	a.must(200, "PATCH", "/api/projects/CHK/cases/2", api.CaseMove{FolderID: &sub.ID}, nil)
	setFolderTags(a.client, 204, top.ID, []string{"smoke"})

	var typ api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Changed", ScopeKind: "ai", PassRule: "all_pass", AlwaysTags: []string{"smoke"}}, &typ)
	path := fmt.Sprintf("/api/projects/CHK/run-types/%d/pick", typ.ID)
	pick := func() *api.CasePick {
		t.Helper()
		a.must(202, "POST", path, nil, nil)
		a.srv.WorkAll(t.Context())
		var s api.PickState
		a.must(200, "GET", path, nil, &s)
		if s.Pick == nil {
			t.Fatalf("no pick: %+v", s)
		}
		return s.Pick
	}
	gh.mu.Lock()
	gh.head = "aaa111"
	gh.mu.Unlock()
	first := pick()
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "First", RunTypeID: &typ.ID, CaseNumbers: []int{1}, PickID: &first.ID}, &run)

	// No new commit: only the cases of the "always" tags, here by the tag of the folder.
	same := pick()
	if len(same.Cases) != 1 || same.Cases[0].Number != 2 || !strings.Contains(same.Cases[0].Why, `"smoke"`) {
		t.Fatalf("a pick with no new commit: %+v", same.Cases)
	}

	// A new commit: the model reads the tag of the folder in the line of the case.
	gh.mu.Lock()
	gh.head, gh.changed = "bbb222", []string{"src/pages/cart.tsx"}
	gh.mu.Unlock()
	pick()
	if sent := a.ai.sent[len(a.ai.sent)-1]; !strings.Contains(sent, "2 | Sign in by email | smoke |") {
		t.Fatalf("what went to the model: %s", sent)
	}
}

// A tag can have a colon (area:checkout), in a case, a folder and a bulk
// change, and the filter tag: takes all text after its first colon.
func TestTagsWithColon(t *testing.T) {
	// Checkout > Payment, with CHK-TC1 in Payment, and CHK-TC2 with no folder.
	a, checkout, _ := precondProject(t)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Search the shop",
		Tags: []string{"Area:Checkout", ":smoke"}, Steps: []api.Step{{Kind: api.StepInline, Action: "Search."}}}}, nil)
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	if !reflect.DeepEqual(c.Tags, []string{"area:checkout", "smoke"}) {
		t.Fatalf("the tags of the case: %v", c.Tags)
	}
	setFolderTags(a.client, 204, checkout, []string{"Env:Staging"})
	if got := folderOf(t, a.client, checkout).Tags; !reflect.DeepEqual(got, []string{"env:staging"}) {
		t.Fatalf("the tags of the folder: %v", got)
	}

	listQ := func(q string) []int {
		var l api.CaseList
		a.must(200, "GET", "/api/projects/CHK/cases?q="+q, nil, &l)
		out := []int{}
		for _, c := range l.Cases {
			out = append(out, c.Number)
		}
		return out
	}
	if got := listQ("tag:area:checkout"); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("the case list with tag:area:checkout: %v, want [2]", got)
	}
	if got := listQ("tag:env:staging"); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("the case list with tag:env:staging: %v, want [1] (from the folder)", got)
	}
	var r api.SearchResult
	a.must(200, "GET", "/api/projects/CHK/search?q=tag:area:checkout", nil, &r)
	if len(r.Items) != 1 || r.Items[0].Case == nil || r.Items[0].Case.Number != 2 {
		t.Errorf("the search with tag:area:checkout: %+v", r.Items)
	}
	var tags []string
	a.must(200, "GET", "/api/projects/CHK/tags", nil, &tags)
	if !slices.Contains(tags, "area:checkout") || !slices.Contains(tags, "env:staging") {
		t.Errorf("the tag suggestions: %v", tags)
	}

	// A bulk change adds and removes a tag with a colon.
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1}, AddTags: []string{"Team:Payments"}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if !reflect.DeepEqual(c.Tags, []string{"team:payments"}) {
		t.Fatalf("the tags after the bulk add: %v", c.Tags)
	}
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1}, RemoveTags: []string{"team:payments"}}, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if len(c.Tags) != 0 {
		t.Errorf("the tags after the bulk remove: %v", c.Tags)
	}
}
