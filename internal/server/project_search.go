package server

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// The search of a project (the search page and the quick search of the
// sidebar). It finds folders by name and description, and cases by ID, title
// and the names of their folders, so a feature that is a folder and a feature
// that is in the words of a case are both found. A project has a few thousand
// cases at most, so the filters, the counts and the order are made in Go, the
// same on both databases.

// searchStatuses are the options of the status filter, in the order of the screen.
var searchStatuses = []struct{ value, label string }{
	{"manual", "Manual"}, {"automated", "Automated"}, {"draft", "AI draft"}, {"drifted", "Drifted"},
	{"flaky", "Flaky"}, {"quarantined", "Quarantined"}, {"ready", "Ready to automate"}, {"partly", "Partly automated"},
}

// searchCase is a case with the facts that the filters read.
type searchCase struct {
	api.SearchCase
	flaky, ready bool
	ownerName    string
	score        int
	// allTags are the own tags with the tags of the folders. The filters
	// and the counts read them; the list shows the own tags.
	allTags []string
}

func (c searchCase) hasStatus(v string) bool {
	switch v {
	case "manual", "automated":
		return c.Automation == v
	case "partly":
		// Some data rows have no test (an automated case is also "automated").
		return c.Automation == "automated" && c.UntestedRows > 0
	case "draft":
		return c.ReviewState == "draft"
	case "drifted":
		return c.SyncState == "drifted"
	case "flaky":
		return c.flaky
	case "quarantined":
		return c.Quarantined
	case "ready":
		return c.ready
	}
	return false
}

func (c searchCase) ownerValue() string {
	if c.Owner == nil {
		return "none"
	}
	return strconv.FormatInt(c.Owner.ID, 10)
}

// searchFacets are the filter groups of the search page. Each takes a comma
// list: the options of one group are joined with "or", the groups with "and".
var searchFacets = []string{"status", "priority", "owner", "tag"}

func facetHas(name string, c searchCase, values []string) bool {
	switch name {
	case "status":
		return slices.ContainsFunc(values, c.hasStatus)
	case "priority":
		return slices.Contains(values, c.Priority)
	case "owner":
		return slices.Contains(values, c.ownerValue())
	case "tag":
		return slices.ContainsFunc(values, func(t string) bool { return slices.Contains(c.allTags, t) })
	}
	return false
}

func commaList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// caseNumberOf reads a case ID from a search text: "CHK-TC128", "TC128",
// "128", the tag "@CHK-TC128" and the old form "CHK-128", in any letter case,
// with the key of the project or an old key.
func caseNumberOf(text string, p api.Project) (int, bool) {
	num := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(text)), "@")
	for _, k := range append([]string{p.Key}, p.OldKeys...) {
		if rest, ok := strings.CutPrefix(num, k+"-"); ok {
			num = rest
			break
		}
	}
	n, err := strconv.Atoi(strings.TrimPrefix(num, "TC"))
	return n, err == nil
}

// caseFolders are the folders of cases of a project.
type caseFolders struct {
	list     []api.SearchFolder
	byID     map[int64]*api.SearchFolder
	children map[int64][]int64
	tags     map[int64][]string // the own tags of each folder
}

func (s *Server) loadCaseFolders(ctx context.Context, projectID int64) (caseFolders, error) {
	return caseFoldersOf(ctx, s.pool, projectID)
}

func caseFoldersOf(ctx context.Context, q querier, projectID int64) (caseFolders, error) {
	tags := map[int64][]string{}
	rows, err := q.Query(ctx, `
		select f.id, f.parent_id, f.name, f.description,
		       (select count(*) from test_cases c where c.folder_id = f.id and c.archived_at is null), f.tags
		from folders f where f.project_id = $1 and f.kind = 'case' order by f.id`, projectID)
	if err != nil {
		return caseFolders{}, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.SearchFolder, error) {
		var f api.SearchFolder
		var t []string
		err := row.Scan(&f.ID, &f.ParentID, &f.Name, &f.DescriptionExcerpt, &f.CaseCount, &t)
		if len(t) > 0 {
			tags[f.ID] = t
		}
		return f, err
	})
	if err != nil {
		return caseFolders{}, err
	}
	list = sortFolderTree(list, func(f api.SearchFolder) (int64, *int64, string) { return f.ID, f.ParentID, f.Name })
	return newCaseFolders(list, tags), nil
}

// newCaseFolders makes the tree of the folders, and counts the cases of each
// folder with the folders inside it.
func newCaseFolders(list []api.SearchFolder, tags map[int64][]string) caseFolders {
	out := caseFolders{list: list, byID: map[int64]*api.SearchFolder{}, children: map[int64][]int64{}, tags: tags}
	for i := range out.list {
		f := &out.list[i]
		out.byID[f.ID] = f
		if f.ParentID != nil {
			out.children[*f.ParentID] = append(out.children[*f.ParentID], f.ID)
		}
	}
	// The case count of a folder takes in the folders inside it. A folder
	// counts its children first; a broken loop of parents counts nothing more.
	var total func(id int64, seen map[int64]bool) int
	own := map[int64]int{}
	for _, f := range out.list {
		own[f.ID] = f.CaseCount
	}
	total = func(id int64, seen map[int64]bool) int {
		if seen[id] {
			return 0
		}
		seen[id] = true
		n := own[id]
		for _, c := range out.children[id] {
			n += total(c, seen)
		}
		return n
	}
	for i := range out.list {
		f := &out.list[i]
		f.CaseCount = total(f.ID, map[int64]bool{})
		f.FolderCount = len(out.children[f.ID])
	}
	return out
}

// up gives the folder and the folders above it, top first. A broken loop of
// parents stops the walk.
func (f caseFolders) up(id int64) []*api.SearchFolder {
	var out []*api.SearchFolder
	seen := map[int64]bool{}
	for cur := f.byID[id]; cur != nil && !seen[cur.ID]; {
		seen[cur.ID] = true
		out = append([]*api.SearchFolder{cur}, out...)
		if cur.ParentID == nil {
			break
		}
		cur = f.byID[*cur.ParentID]
	}
	return out
}

// tagsFrom gives the tags that a case in the folder gets from the folder and
// the folders above it, the top folder first, each tag one time. No folder
// gives none.
func (f caseFolders) tagsFrom(folderID *int64) []api.FolderTag {
	out := []api.FolderTag{}
	if folderID == nil {
		return out
	}
	seen := map[string]bool{}
	for _, x := range f.up(*folderID) {
		for _, t := range f.tags[x.ID] {
			if !seen[t] {
				seen[t] = true
				out = append(out, api.FolderTag{Tag: t, FolderID: x.ID, FolderName: x.Name})
			}
		}
	}
	return out
}

// withTags gives each folder that has one of the tags, itself or through a
// folder above it. A case in one of these folders counts as having the tag.
func (f caseFolders) withTags(tags []string) []int64 {
	out := []int64{}
	for _, x := range f.list {
		if slices.ContainsFunc(f.tagsFrom(&x.ID), func(t api.FolderTag) bool { return slices.Contains(tags, t.Tag) }) {
			out = append(out, x.ID)
		}
	}
	return out
}

// caseTags gives the own tags of a case together with the tags of its
// folders.
func (f caseFolders) caseTags(own []string, folderID *int64) []string {
	out := slices.Clone(own)
	for _, t := range f.tagsFrom(folderID) {
		if !slices.Contains(out, t.Tag) {
			out = append(out, t.Tag)
		}
	}
	return out
}

// inside gives the folder and all folders inside it.
func (f caseFolders) inside(id int64) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	var walk func(int64)
	walk = func(x int64) {
		if seen[x] {
			return
		}
		seen[x] = true
		out = append(out, x)
		for _, c := range f.children[x] {
			walk(c)
		}
	}
	walk(id)
	return out
}

// path gives the names of a folder and the folders above it, top first.
func (f caseFolders) path(id int64) []string {
	var names []string
	for _, x := range f.up(id) {
		names = append(names, x.Name)
	}
	return names
}

func (s *Server) searchProject(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	q := r.URL.Query()
	ctx := r.Context()
	out := api.SearchResult{Items: []api.SearchItem{}, Facets: []api.SearchFacet{}}

	find := parseCaseSearch(q.Get("q"))
	text := strings.TrimSpace(find.Text)
	textFilter := find.Priority != "" || find.Automation != "" || find.ReviewState != "" || find.SyncState != "" ||
		find.Flaky || find.Quarantined || len(find.Tags) > 0 || find.Owner != ""
	picked := map[string][]string{}
	for _, name := range searchFacets {
		if v := commaList(q.Get(name)); len(v) > 0 {
			picked[name] = v
		}
	}
	folderParam := q.Get("folder")
	kind := q.Get("kind")
	if kind == "" {
		kind = "all"
	}
	if kind != "all" && kind != "folders" && kind != "cases" {
		writeError(w, http.StatusBadRequest, `Send kind "all", "folders" or "cases".`)
		return
	}
	sortBy := q.Get("sort")
	if sortBy == "" {
		sortBy = "best"
	}
	if !slices.Contains([]string{"best", "id", "title", "updated"}, sortBy) {
		writeError(w, http.StatusBadRequest, `Send sort "best", "id", "title" or "updated".`)
		return
	}
	limit, offset := 50, 0
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
		offset = n
	}
	// folder_limit: the most folders in the items. The quick search asks for a few folders and
	// a few cases in one request.
	folderLimit := -1
	if v := q.Get("folder_limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 200 {
			writeError(w, http.StatusBadRequest, "Send a folder_limit from 0 to 200.")
			return
		}
		folderLimit = n
	}
	// With no words and no filter, the page waits for one.
	if text == "" && !textFilter && len(picked) == 0 && folderParam == "" {
		writeJSON(w, http.StatusOK, out)
		return
	}

	folders, err := s.loadCaseFolders(ctx, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	// The folder filter takes the folders inside it too.
	var scope map[int64]bool
	noFolder := false
	switch {
	case folderParam == "":
	case folderParam == "none":
		noFolder = true
	default:
		id, err := strconv.ParseInt(folderParam, 10, 64)
		if err != nil || folders.byID[id] == nil {
			writeError(w, http.StatusBadRequest, "The folder is not in this project.")
			return
		}
		scope = map[int64]bool{}
		for _, x := range folders.inside(id) {
			scope[x] = true
		}
	}

	// Over MCP a name or title has "[secret]" in place of each secret value
	// (scrubJSON), so the search reads that text: a tool must not test a
	// guess of a secret value.
	plain, err := s.hideSecretText(ctx, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	low := strings.ToLower(text)
	has := func(s string) bool { return strings.Contains(strings.ToLower(plain(s)), low) }
	// pathHit: the words are in the name of the folder of a case, or of a folder above it.
	pathHit := map[int64]bool{}
	if text != "" {
		for _, f := range folders.list {
			for _, name := range folders.path(f.ID) {
				if has(name) {
					pathHit[f.ID] = true
					break
				}
			}
		}
	}

	rows, err := s.pool.Query(ctx, `
		select c.number, v.title, c.folder_id, v.priority, v.tags, c.automation, c.review_state, c.sync_state,
		       `+compareCol+`, c.untested_rows, c.quarantined_at is not null, v.created_at, u.id, u.name,
		       (c.automation = 'manual' and c.review_state = 'accepted' and `+rated+` and c.automation_rating = 'ready'),
		       `+flakyCase+`
		from test_cases c join case_versions v on v.id = c.current_version_id
		left join users u on u.id = v.owner_id
		where c.project_id = $1 and c.archived_at is null`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (searchCase, error) {
		var c searchCase
		var ownerID *int64
		var ownerName *string
		var updated time.Time
		err := row.Scan(&c.Number, &c.Title, &c.FolderID, &c.Priority, &c.Tags, &c.Automation, &c.ReviewState,
			&c.SyncState, &c.CodeCompare, &c.UntestedRows, &c.Quarantined, &updated, &ownerID, &ownerName, &c.ready, &c.flaky)
		c.UpdatedAt = updated
		if ownerID != nil {
			c.Owner = &api.UserRef{ID: *ownerID, Name: *ownerName}
			c.ownerName = *ownerName
		}
		if c.Tags == nil {
			c.Tags = []string{}
		}
		c.allTags = folders.caseTags(c.Tags, c.FolderID)
		return c, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}

	number, isNumber := caseNumberOf(text, p)
	me := currentUser(r).ID
	// base: the cases that the words, the filters in the words and the folder give.
	var base []searchCase
	for _, c := range all {
		if noFolder && c.FolderID != nil {
			continue
		}
		if scope != nil && (c.FolderID == nil || !scope[*c.FolderID]) {
			continue
		}
		if !matchesTextFilters(c, find, me) {
			continue
		}
		if text != "" {
			switch {
			case isNumber && c.Number == number:
				c.score = 100
			case has(c.Title):
				c.score = 3
			case c.FolderID != nil && pathHit[*c.FolderID]:
				c.score = 1
			default:
				continue
			}
		}
		base = append(base, c)
	}

	// The counts of a group come from the cases that the other groups give.
	passes := func(c searchCase, except string) bool {
		for name, values := range picked {
			if name != except && !facetHas(name, c, values) {
				return false
			}
		}
		return true
	}
	var cases []searchCase
	for _, c := range base {
		if passes(c, "") {
			cases = append(cases, c)
		}
	}
	// A chosen owner with no case in the results still shows with the name of the member.
	ownerNames := map[string]string{}
	var ownerIDs []int64
	for _, v := range picked["owner"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			ownerIDs = append(ownerIDs, id)
		}
	}
	if len(ownerIDs) > 0 {
		rows, err := s.pool.Query(ctx, `select id, name from users where id = any($1)`, ownerIDs)
		if err != nil {
			fail(w, r, err)
			return
		}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				fail(w, r, err)
				return
			}
			ownerNames[strconv.FormatInt(id, 10)] = name
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			fail(w, r, err)
			return
		}
	}
	out.Facets = searchFacetCounts(base, picked, passes, ownerNames)

	// Folders show for words, with no filter of cases: a filter of status,
	// priority, owner or tag is about cases only.
	var found []api.SearchFolder
	folderID, isFolderID := folderIDOf(text, p)
	if text != "" && !textFilter && len(picked) == 0 && !noFolder {
		for _, f := range folders.list {
			if scope != nil && (!scope[f.ID] || f.ID == mustParse(folderParam)) {
				continue
			}
			// A description is Markdown: the words match, and show, without its marks.
			// The secret values go first (plain), so a secret with a Markdown
			// character in it stays hidden, and its stripped form is no guess.
			f.DescriptionExcerpt = markdownText(plain(f.DescriptionExcerpt))
			switch {
			case isFolderID && f.ID == folderID:
			case has(f.Name):
			case has(f.DescriptionExcerpt):
				f.DescriptionMatch = true
			default:
				continue
			}
			f.DescriptionExcerpt = textAround(f.DescriptionExcerpt, text)
			found = append(found, f)
		}
	}
	out.Folders, out.Cases = len(found), len(cases)

	items := make([]searchEntry, 0, len(found)+len(cases))
	if kind != "cases" {
		for i := range found {
			f := found[i]
			score := 3
			if isFolderID && f.ID == folderID {
				score = 100
			} else if f.DescriptionMatch {
				score = 2
			}
			items = append(items, searchEntry{score: score, name: f.Name, folder: &f})
		}
	}
	if kind != "folders" {
		for i := range cases {
			c := cases[i]
			items = append(items, searchEntry{score: c.score, name: c.Title, number: c.Number, updated: c.UpdatedAt, sc: &c.SearchCase})
		}
	}
	slices.SortStableFunc(items, func(a, b searchEntry) int { return compareEntries(a, b, sortBy) })
	if folderLimit >= 0 {
		kept, n := items[:0], 0
		for _, e := range items {
			if e.folder != nil {
				if n == folderLimit {
					continue
				}
				n++
			}
			kept = append(kept, e)
		}
		items = kept
	}
	if offset < len(items) {
		items = items[offset:min(len(items), offset+limit)]
	} else {
		items = nil
	}
	for _, e := range items {
		if e.folder != nil {
			out.Items = append(out.Items, api.SearchItem{Kind: "folder", Folder: e.folder})
		} else {
			out.Items = append(out.Items, api.SearchItem{Kind: "case", Case: e.sc})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// searchTextLength is how many characters of a description the search gives.
const searchTextLength = 240

// textAround gives the part of a long text that has the words, with some words before them,
// and "…" where it cut the text. With no match it gives the start of the text.
func textAround(s, words string) string {
	r := []rune(s)
	if len(r) <= searchTextLength {
		return s
	}
	// ToLower changes one character into one character, so a place in low is the same place in r.
	low := strings.ToLower(s)
	start := 0
	if at := strings.Index(low, strings.ToLower(words)); at > 0 {
		start = utf8.RuneCountInString(low[:at]) - 60
	}
	start = max(0, min(start, len(r)-searchTextLength))
	for i := start; start > 0 && i < start+40; i++ {
		if unicode.IsSpace(r[i]) {
			start = i + 1
			break
		}
	}
	end := min(len(r), start+searchTextLength)
	out := ""
	if start > 0 {
		out = "…"
	}
	if end == len(r) {
		return out + string(r[start:])
	}
	return out + strings.TrimSpace(string(r[start:wordBefore(r, end)])) + "…"
}

func mustParse(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// matchesTextFilters applies the filters that the words hold ("priority:high").
func matchesTextFilters(c searchCase, find caseSearch, me int64) bool {
	if find.Priority != "" && c.Priority != find.Priority {
		return false
	}
	if find.Automation != "" && c.Automation != find.Automation {
		return false
	}
	if find.ReviewState != "" && c.ReviewState != find.ReviewState {
		return false
	}
	if find.SyncState != "" && c.SyncState != find.SyncState {
		return false
	}
	if find.Flaky && !c.flaky {
		return false
	}
	if find.Quarantined && !c.Quarantined {
		return false
	}
	for _, t := range find.Tags {
		if !slices.Contains(c.allTags, t) {
			return false
		}
	}
	switch find.Owner {
	case "":
	case "me":
		return c.Owner != nil && c.Owner.ID == me
	case "none":
		return c.Owner == nil
	default:
		return strings.Contains(strings.ToLower(c.ownerName), strings.ToLower(find.Owner))
	}
	return true
}

// searchFacetCounts gives the options of each filter group with their counts.
// An option with no case shows only when it is picked, so that it can be
// taken off. Status and priority keep their order; owners and tags go by
// count, then by name.
func searchFacetCounts(base []searchCase, picked map[string][]string, passes func(searchCase, string) bool, ownerNames map[string]string) []api.SearchFacet {
	out := []api.SearchFacet{}
	for _, name := range searchFacets {
		counts := map[string]int{}
		labels := map[string]string{}
		if name == "owner" {
			maps.Copy(labels, ownerNames)
		}
		for _, c := range base {
			if !passes(c, name) {
				continue
			}
			switch name {
			case "status":
				for _, st := range searchStatuses {
					if c.hasStatus(st.value) {
						counts[st.value]++
					}
				}
			case "priority":
				counts[c.Priority]++
			case "owner":
				counts[c.ownerValue()]++
				if c.Owner != nil {
					labels[c.ownerValue()] = c.Owner.Name
				}
			case "tag":
				for _, t := range c.allTags {
					counts[t]++
				}
			}
		}
		var opts []api.SearchOption
		add := func(value, label string) {
			if counts[value] > 0 || slices.Contains(picked[name], value) {
				opts = append(opts, api.SearchOption{Value: value, Label: label, Count: counts[value]})
			}
		}
		switch name {
		case "status":
			for _, st := range searchStatuses {
				add(st.value, st.label)
			}
		case "priority":
			for _, v := range []string{"high", "medium", "low"} {
				add(v, priorityLabel(v))
			}
		default:
			values := []string{}
			for v := range counts {
				values = append(values, v)
			}
			for _, v := range picked[name] {
				if _, ok := counts[v]; !ok {
					values = append(values, v)
				}
			}
			label := func(v string) string {
				if name == "owner" && v == "none" {
					return "No owner"
				}
				if l, ok := labels[v]; ok {
					return l
				}
				return v
			}
			slices.SortFunc(values, func(a, b string) int {
				return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(strings.ToLower(label(a)), strings.ToLower(label(b))))
			})
			for _, v := range values {
				add(v, label(v))
			}
		}
		if opts == nil {
			opts = []api.SearchOption{}
		}
		out = append(out, api.SearchFacet{Name: name, Options: opts})
	}
	return out
}

func priorityLabel(v string) string {
	switch v {
	case "high":
		return "High"
	case "medium":
		return "Medium"
	case "low":
		return "Low"
	}
	return v
}

type searchEntry struct {
	score   int
	name    string
	number  int
	updated time.Time
	folder  *api.SearchFolder
	sc      *api.SearchCase
}

// compareEntries orders the results. Best match: the case with the ID, then
// the names and titles with the words, then the descriptions, then the cases
// whose folder has the words; folders before cases, then by name or number.
func compareEntries(a, b searchEntry, sortBy string) int {
	isCase := func(e searchEntry) int {
		if e.folder != nil {
			return 0
		}
		return 1
	}
	byName := func() int { return cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) }
	switch sortBy {
	case "title":
		return cmp.Or(byName(), cmp.Compare(isCase(a), isCase(b)), cmp.Compare(a.number, b.number))
	case "updated":
		// Folders have no date: they come first, by name.
		return cmp.Or(cmp.Compare(isCase(a), isCase(b)), b.updated.Compare(a.updated), cmp.Compare(a.number, b.number), byName())
	case "id":
		return cmp.Or(cmp.Compare(isCase(a), isCase(b)), cmp.Compare(a.number, b.number), byName())
	}
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(isCase(a), isCase(b)), cmp.Compare(a.number, b.number), byName())
}

// folderIDOf reads the ID of a folder from the words: CHK-F12 or F12, in any
// letter case. An old key of the project works too.
func folderIDOf(text string, p api.Project) (int64, bool) {
	t := strings.ToUpper(strings.TrimSpace(text))
	for _, k := range append([]string{p.Key}, p.OldKeys...) {
		if rest, ok := strings.CutPrefix(t, strings.ToUpper(k)+"-"); ok {
			t = rest
			break
		}
	}
	if len(t) < 2 || t[0] != 'F' {
		return 0, false
	}
	n, err := strconv.ParseInt(t[1:], 10, 64)
	return n, err == nil && n > 0
}
