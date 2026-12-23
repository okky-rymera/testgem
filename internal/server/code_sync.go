package server

// The sync of the test code: testgem reads the test files of the project from
// GitHub, on the branch of the project settings. It finds the @KEY-TCn tags in
// the Playwright folders and the Gherkin folders, links each case to its
// test, and compares the steps of the test with the steps of the case.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/github"
)

const (
	// maxScanFiles is the most test files that one sync reads from the folders.
	maxScanFiles = 2000
	// maxCodeFileBytes: a larger file is not a test file that testgem reads.
	maxCodeFileBytes = 1 << 20
)

var playwrightExts = []string{".ts", ".js", ".mjs", ".cjs", ".tsx", ".jsx", ".mts", ".cts"}

// codeKind gives the kind of test of a file by its name.
func codeKind(file string) string {
	if strings.HasSuffix(strings.ToLower(file), ".feature") {
		return "gherkin"
	}
	return "playwright"
}

// inDir says if the file is in the folder or in a folder below it. The folder
// "." or "/" is the whole repository.
func inDir(file, dir string) bool {
	dir = strings.Trim(dir, "/")
	if dir == "" || dir == "." {
		return true
	}
	return strings.HasPrefix(file, dir+"/")
}

// cleanDirs gives the folders as testgem stores them: no spaces or slashes at
// the ends, no empty or repeated entries.
func cleanDirs(dirs []string) ([]string, error) {
	out := []string{}
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d != "/" && d != "." {
			d = strings.Trim(d, "/")
		}
		if d == "" || slices.Contains(out, d) {
			continue
		}
		if strings.Contains(d, "..") || strings.ContainsAny(d, "*?\\") {
			return nil, fmt.Errorf("%q is not a folder of the repository. Give a path such as tests/e2e, with no * and no ..", d)
		}
		out = append(out, d)
	}
	if len(out) > 20 {
		return nil, errors.New("Use 20 folders or less.")
	}
	return out, nil
}

// codeHit is one test with the tag of a case.
type codeHit struct {
	Kind, Path string
	Line       int // where the test starts (1-based)
	Title      string
	Valid      bool         // a tag in a form that testgem reads links the test
	Row        bool         // a tag names a data row (@KEY-TCn-2, or a row that the code computes)
	AnyRow     bool         // a tag names a row that the code computes (@KEY-TCn-${row})
	Rows       []int        // the numbers of the data rows that the tags name
	Old        []caseTagHit // the tags in an old form (@KEY-n, @KEY-TCn:2)
}

// findHits gives the tests with a tag of a case, for each case number. keys
// are the key of the project and its old keys (upper case); the first is the
// key now.
func findHits(kind, file, text string, keys []string) map[int][]codeHit {
	out := map[int][]codeHit{}
	add := func(n int, h codeHit, t caseTagHit) {
		if t.Old {
			h.Old = []caseTagHit{t}
		} else {
			h.Valid = true
			h.Row = t.Row > 0 || t.AnyRow
			h.AnyRow = t.AnyRow
			if t.Row > 0 {
				h.Rows = []int{t.Row}
			}
		}
		for i := range out[n] {
			o := &out[n][i]
			if o.Path == h.Path && o.Line == h.Line {
				// A row tag wins over the tag of the whole case, as in a report.
				o.Valid = o.Valid || h.Valid
				o.Row = o.Row || h.Row
				o.AnyRow = o.AnyRow || h.AnyRow
				for _, r := range h.Rows {
					if !slices.Contains(o.Rows, r) {
						o.Rows = append(o.Rows, r)
					}
				}
				for _, t := range h.Old {
					if !slices.Contains(o.Old, t) {
						o.Old = append(o.Old, t)
					}
				}
				return
			}
		}
		out[n] = append(out[n], h)
	}
	if kind == "gherkin" {
		for _, sc := range parseGherkin(text) {
			for _, tag := range sc.Tags {
				for _, t := range findCaseTags(tag, keys) {
					add(t.Number, codeHit{Kind: kind, Path: file, Line: sc.Line, Title: sc.Title}, t)
				}
			}
		}
		return out
	}
	lines := strings.Split(text, "\n")
	pairs := jsBrackets(text)
	off := 0
	for i, l := range lines {
		lineStart := off
		off += len(l) + 1
		for _, t := range findCaseTags(l, keys) {
			start := 0
			for j := i; j >= 0 && j >= i-6; j-- {
				if testStartRe.MatchString(lines[j]) {
					start = j + 1
					break
				}
			}
			if start == 0 || !inTestHead(text, lines, start, lineStart, pairs) {
				continue // a tag that is not at a test, for example in a comment at the top or in a table
			}
			start = firstTestIn(text, start) // a tag on a group links its first test
			add(t.Number, codeHit{Kind: kind, Path: file, Line: start, Title: testTitle(text, start)}, t)
		}
	}
	// The tags that a test takes from a variable: a field of the rows of the
	// table of its loop, or a const (code_tags.go).
	byLine := varTags(text, lines, pairs)
	starts := make([]int, 0, len(byLine))
	for line := range byLine {
		starts = append(starts, line)
	}
	slices.Sort(starts)
	for _, line := range starts {
		start := firstTestIn(text, line)
		hit := codeHit{Kind: kind, Path: file, Line: start, Title: testTitle(text, start)}
		for n, th := range tableHits(byLine[line], keys) {
			// A row tag in the test itself wins in each test of the loop.
			literalRows := false
			for _, o := range out[n] {
				literalRows = literalRows || (o.Path == file && o.Line == start && o.Valid && o.Row)
			}
			ts := slices.Clone(th.old)
			switch {
			case literalRows:
				ts = append(ts, th.rows...)
			case th.whole != nil:
				ts = append(ts, *th.whole)
			default:
				ts = append(ts, th.rows...)
			}
			for _, t := range ts {
				add(n, hit, t)
			}
		}
	}
	return out
}

// tableTags are the case tags of one case in the tests that a loop makes at
// one line: the tag of the whole case when a test has it and no row tag of
// the case (in each test a row tag wins, as in a report), the row tags of all
// tests, and the old tags (for their warnings).
type tableTags struct {
	whole *caseTagHit
	rows  []caseTagHit
	old   []caseTagHit
}

// tableHits gives the tableTags of each case number, for the tags of each
// test that a loop makes at one line.
func tableHits(tests [][]string, keys []string) map[int]*tableTags {
	out := map[int]*tableTags{}
	get := func(n int) *tableTags {
		if out[n] == nil {
			out[n] = &tableTags{}
		}
		return out[n]
	}
	for _, tags := range tests {
		inTest := map[int][]caseTagHit{}
		for _, tag := range tags {
			for _, t := range findCaseTags(tag, keys) {
				if t.Old {
					if g := get(t.Number); !slices.Contains(g.old, t) {
						g.old = append(g.old, t)
					}
					continue
				}
				inTest[t.Number] = append(inTest[t.Number], t)
			}
		}
		for n, ts := range inTest {
			g, hasRow := get(n), false
			for _, t := range ts {
				if t.Row > 0 || t.AnyRow {
					hasRow = true
					g.rows = append(g.rows, t)
				}
			}
			if !hasRow && g.whole == nil {
				t := ts[0]
				g.whole = &t
			}
		}
	}
	return out
}

// inTestHead says if a tag on the line that starts at the index tagAt belongs
// to the test (or group) that starts at the line start (1-based): it is
// inside the call of a test, or in the title or the options of a group. A tag
// after the end of a short test, or in a table in the body of a group, belongs
// to no test there. When testgem cannot read the call, the tag counts.
func inTestHead(text string, lines []string, start, tagAt int, pairs map[int]int) bool {
	m := testStartRe.FindStringIndex(lines[start-1])
	off := lineOffset(text, start)
	if m == nil || off < 0 {
		return true
	}
	open := off + m[1] - 1
	close, ok := pairs[open]
	if !ok {
		return true
	}
	if groupStartRe.MatchString(lines[start-1]) {
		return tagAt < callHead(text, open, pairs)
	}
	return tagAt < close
}

// tagWarnings are the warnings of the tags of a case that link nothing: a tag
// in an old form, and a tag for a data row that the case does not have
// (rows: the numbers of its rows now, in their order).
func tagWarnings(key string, n int, hs []codeHit, rows []int) []string {
	out := []string{}
	for _, h := range hs {
		for _, t := range h.Old {
			out = append(out, fmt.Sprintf("%s (%s:%d)", oldTagReason(key, t, rows, true), h.Path, h.Line))
		}
		for _, row := range h.Rows {
			if !slices.Contains(rows, row) {
				out = append(out, fmt.Sprintf("%s (%s:%d)", missingRowReason(key, n, row), h.Path, h.Line))
			}
		}
	}
	return out
}

// rowsThere says if a test with a valid tag links the case: a tag of the whole
// case, a row that the code computes, or a row tag of a row that the case has
// (rows). A test whose row tags name only rows that are not there reports for
// no row, so it links nothing, as in a report.
func rowsThere(h codeHit, rows []int) bool {
	return !h.Row || h.AnyRow || slices.ContainsFunc(h.Rows, func(r int) bool { return slices.Contains(rows, r) })
}

// currentRowNumbers gives the numbers of the data rows of each case of the
// project now, by case number, in the order of the rows: its own rows, or the
// rows of its data set.
func currentRowNumbers(ctx context.Context, q querier, projectID int64) (map[int][]int, error) {
	out := map[int][]int{}
	rows, err := q.Query(ctx, `
		select c.number, r.number from test_cases c join case_version_rows r on r.version_id = c.current_version_id
		where c.project_id = $1 order by c.number, r.position`, projectID)
	if err != nil {
		return nil, err
	}
	var n, row int
	if _, err := pgx.ForEachRow(rows, []any{&n, &row}, func() error {
		out[n] = append(out[n], row)
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `
		select c.number, d.rows from test_cases c join case_versions v on v.id = c.current_version_id
		join data_sets d on d.id = v.data_set_id
		where c.project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	var set []api.DataRow
	if _, err := pgx.ForEachRow(rows, []any{&n, &set}, func() error {
		for _, r := range set {
			out[n] = append(out[n], r.Number)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// findScenario gives the scenario of a case in a .feature file: by its tag,
// else by its title.
func findScenario(text string, tags []string, title string) (gherkinScenario, bool) {
	all := parseGherkin(text)
	for _, sc := range all {
		for _, t := range sc.Tags {
			for _, tag := range tags {
				if hasTag(t, tag) {
					return sc, true
				}
			}
		}
	}
	if title != "" {
		for _, sc := range all {
			if sc.Title == title {
				return sc, true
			}
		}
	}
	return gherkinScenario{}, false
}

type codeSettings struct {
	Branch                  string
	PlaywrightDirs          []string
	GherkinDirs             []string
	ComparePW, CompareGherk bool
}

// syncCode reads the test code of the project and compares it with the
// cases. It gives the messages for the person and the number of automated
// cases that it checked.
func (s *Server) syncCode(ctx context.Context, projectID int64, gh *github.Client, repo, key string, oldKeys []string) ([]string, int, error) {
	msgs := []string{}
	var cs codeSettings
	if err := s.pool.QueryRow(ctx, `
		select code_branch, playwright_dirs, gherkin_dirs, compare_playwright, compare_gherkin from projects where id = $1`,
		projectID).Scan(&cs.Branch, &cs.PlaywrightDirs, &cs.GherkinDirs, &cs.ComparePW, &cs.CompareGherk); err != nil {
		return nil, 0, err
	}
	// Nothing to read: no folders, no case with a linked test, and no code
	// map. No call to GitHub, so a token that can read issues only gives no
	// message.
	tests := len(cs.PlaywrightDirs)+len(cs.GherkinDirs) > 0
	if !tests {
		if err := s.pool.QueryRow(ctx, `
			select exists(select 1 from test_cases where project_id = $1 and automation = 'automated' and code_file <> ''
			              and review_state = 'accepted' and archived_at is null)`, projectID).Scan(&tests); err != nil {
			return nil, 0, err
		}
	}
	hasMap, err := hasCodeMap(ctx, s.pool, projectID)
	if err != nil {
		return nil, 0, err
	}
	if !tests && !hasMap {
		return msgs, 0, nil
	}
	branchName := "the default branch"
	if cs.Branch != "" {
		branchName = "the branch " + cs.Branch
	}
	head, err := gh.Head(ctx, repo, cs.Branch)
	if err == nil {
		var tree []github.TreeEntry
		var truncated bool
		if tree, truncated, err = gh.Tree(ctx, repo, head); err == nil {
			// The code map: the files that changed (no more GitHub calls).
			mapMsgs, err := s.checkCodeMap(ctx, projectID, tree, truncated)
			if !tests {
				return mapMsgs, 0, err
			}
			if err != nil {
				// The compare of the test code does not need the map.
				slog.Error("code map check failed", "project", projectID, "err", err)
				mapMsgs = []string{"testgem could not check the files of the code map. It tries again at the next sync."}
			}
			out, n, err := s.syncTree(ctx, projectID, gh, repo, key, oldKeys, cs, branchName, tree, truncated)
			return append(out, mapMsgs...), n, err
		}
	}
	// No file is gone when testgem cannot read the list of files.
	if errors.Is(err, github.ErrNotFound) {
		if cs.Branch != "" {
			return append(msgs, fmt.Sprintf("testgem cannot find the branch %s in %s. Check the branch in the project settings.", cs.Branch, repo)), 0, nil
		}
		return append(msgs, fmt.Sprintf("testgem cannot read the code of %s: the repository has no commits.", repo)), 0, nil
	}
	return append(msgs, "testgem cannot read the code: "+err.Error()), 0, nil
}

// linkedCase is a case as the code sync reads it.
type linkedCase struct {
	ID         int64
	Number     int
	Automation string
	Warning    string
}

func (s *Server) syncTree(ctx context.Context, projectID int64, gh *github.Client, repo, key string, oldKeys []string,
	cs codeSettings, branchName string, tree []github.TreeEntry, truncated bool) ([]string, int, error) {
	msgs := []string{}
	inTree := map[string]github.TreeEntry{}
	for _, e := range tree {
		inTree[e.Path] = e
	}

	// The files in the folders.
	scan := map[string]string{} // path -> kind
	for _, e := range tree {
		ext := strings.ToLower(path.Ext(e.Path))
		switch {
		case ext == ".feature" && slices.ContainsFunc(cs.GherkinDirs, func(d string) bool { return inDir(e.Path, d) }):
			scan[e.Path] = "gherkin"
		case slices.Contains(playwrightExts, ext) && slices.ContainsFunc(cs.PlaywrightDirs, func(d string) bool { return inDir(e.Path, d) }):
			scan[e.Path] = "playwright"
		}
	}
	if len(scan) > maxScanFiles {
		paths := make([]string, 0, len(scan))
		for p := range scan {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		for _, p := range paths[maxScanFiles:] {
			delete(scan, p)
		}
		msgs = append(msgs, fmt.Sprintf("The folders hold more than %d test files. testgem read the first %d. Choose smaller folders in the project settings.", maxScanFiles, maxScanFiles))
	}
	if len(cs.PlaywrightDirs)+len(cs.GherkinDirs) > 0 && len(scan) == 0 {
		msgs = append(msgs, fmt.Sprintf("testgem found no test files in the folders of the project settings, on %s of %s.", branchName, repo))
	}

	rows, err := s.pool.Query(ctx, `
		select id, number, automation, code_warning
		from test_cases
		where project_id = $1 and review_state = 'accepted' and archived_at is null
		order by number`, projectID)
	if err != nil {
		return nil, 0, err
	}
	cases, err := pgx.CollectRows(rows, pgx.RowToStructByPos[linkedCase])
	if err != nil {
		return nil, 0, err
	}

	// The files that testgem reads: the files in the folders, and the file of
	// each linked test (a Playwright report can link a file outside them).
	want := map[string]string{}
	for p, k := range scan {
		want[p] = k
	}
	known, err := s.linkedTests(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}
	for _, t := range known {
		want[t.File] = codeKind(t.File)
	}
	files, missing, readMsgs, err := s.readCodeFiles(ctx, projectID, gh, repo, want, inTree)
	if err != nil {
		return nil, 0, err
	}
	msgs = append(msgs, readMsgs...)

	// 1. Link each case to the tests with its tags. A case can have more
	// than one test, for example one for each data row.
	keys := []string{strings.ToUpper(key)}
	for _, k := range oldKeys {
		keys = append(keys, strings.ToUpper(k))
	}
	hits := map[int][]codeHit{}
	for p := range want {
		if files[p] == "" {
			continue
		}
		for n, hs := range findHits(want[p], p, files[p], keys) {
			hits[n] = append(hits[n], hs...)
		}
	}
	rowNumbers, err := currentRowNumbers(ctx, s.pool, projectID)
	if err != nil {
		return nil, 0, err
	}
	// The line of each test that a tag found in this sync, by its ID: its
	// code starts there.
	foundAt := map[int64]codeHit{}
	nowAutomated := 0
	for i := range cases {
		c := &cases[i]
		all := hits[c.Number]
		// The tags that link nothing (an old form, a row that is not there)
		// give a warning on the case. They do not link a test.
		warnings := tagWarnings(key, c.Number, all, rowNumbers[c.Number])
		if warning := strings.Join(warnings, " "); c.Warning != warning {
			if _, err := s.pool.Exec(ctx, `update test_cases set code_warning = $2 where id = $1`, c.ID, warning); err != nil {
				return nil, 0, err
			}
			c.Warning = warning
		}
		hs := []codeHit{}
		for _, h := range all {
			if h.Valid && rowsThere(h, rowNumbers[c.Number]) {
				hs = append(hs, h)
			}
		}
		if len(hs) == 0 {
			continue
		}
		// A fixed order, so that each sync pairs the same tests.
		slices.SortFunc(hs, func(a, b codeHit) int {
			if a.Path != b.Path {
				return strings.Compare(a.Path, b.Path)
			}
			return a.Line - b.Line
		})
		stored, err := loadCaseTests(ctx, s.pool, c.ID)
		if err != nil {
			return nil, 0, err
		}
		for i, at := range matchTests(stored, hs) {
			h := hs[i]
			rowsJSON, err := json.Marshal(orEmpty(h.Rows))
			if err != nil {
				return nil, 0, err
			}
			var id int64
			if at < 0 {
				if err := s.pool.QueryRow(ctx, `
					insert into case_tests (project_id, case_id, file, line, title, kind, tag_all, tag_any, tag_rows)
					values ($1, $2, $3, $4, $5, $6, $7, $8, $9) returning id`,
					projectID, c.ID, h.Path, h.Line, h.Title, h.Kind, !h.Row, h.AnyRow, rowsJSON).Scan(&id); err != nil {
					return nil, 0, err
				}
			} else {
				id = stored[at].ID
				if _, err := s.pool.Exec(ctx, `
					update case_tests set file = $2, line = $3, title = $4, kind = $5, found_by = 'tag', tag_all = $6, tag_any = $7, tag_rows = $8,
						-- A test in another file is read from new. The approved copy
						-- (ok_*) stays: a test that moves must not lose checks unseen.
						code_hash = case when file = $2 then code_hash else '' end
					where id = $1`, id, h.Path, h.Line, h.Title, h.Kind, !h.Row, h.AnyRow, rowsJSON); err != nil {
					return nil, 0, err
				}
			}
			foundAt[id] = h
		}
		if c.Automation != "automated" {
			nowAutomated++
			if _, err := s.pool.Exec(ctx, `update test_cases set automation = 'automated' where id = $1`, c.ID); err != nil {
				return nil, 0, err
			}
		}
	}
	if nowAutomated > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s automated now: testgem found %s tags in the code.", nowAutomated, plural(nowAutomated, "case is", "cases are"), plural(nowAutomated, "its", "their")))
	}

	// 2. Read the code of each test, and check it.
	linked, err := s.linkedTests(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}
	// When no test file at all is in the repository, the cause is the setup
	// (a wrong repository, branch or paths), not that every test was removed.
	found, everFound := 0, false
	for _, t := range linked {
		if files[t.File] != "" {
			found++
		}
		// code_hash: the migration to the compare set code_compare to '', but
		// a test with a hash was read before.
		everFound = everFound || t.Compare != "" || t.Hash != ""
	}
	setupFault := truncated || (found == 0 && len(missing) > 0 && !everFound)
	if truncated {
		msgs = append(msgs, fmt.Sprintf("The repository %s is too big for one list of files. testgem read a part of it, so it does not say that a test is gone.", repo))
	} else if setupFault {
		var one string
		for f := range missing {
			one = f
			break
		}
		msgs = append(msgs, fmt.Sprintf("testgem found none of the %d test files in %s on %s (for example %s). Check the repository and the branch in the project settings, and that the reporter is version 0.2 or newer: it sends paths from the top folder of the repository.", len(missing), repo, branchName, one))
	}

	removed, differs, waits := 0, 0, 0
	checked := []int64{}
	for _, t := range linked {
		if !slices.Contains(checked, t.CaseID) {
			checked = append(checked, t.CaseID)
		}
		if missing[t.File] {
			if !setupFault {
				waits, err := s.testGone(ctx, projectID, key, t, "The file "+t.File+" is not in the repository.")
				if err != nil {
					return nil, 0, err
				}
				if waits {
					removed++
				}
			}
			continue
		}
		text := files[t.File]
		if text == "" {
			continue // GitHub did not answer for this file; try at the next sync
		}
		kind := codeKind(t.File)
		var line int
		var code string
		var steps []api.CodeStep
		background := []string{}
		ok := false
		// A test that a tag found starts at that line. Another test (a
		// report linked it, or its tag went away) is found by its title.
		h, tagged := foundAt[t.ID]
		if kind == "gherkin" {
			for _, sc := range parseGherkin(text) {
				if (tagged && sc.Line == h.Line) || (!tagged && t.Title != "" && sc.Title == t.Title) {
					line, code, steps, background, ok = sc.Line, sc.Code, sc.Steps, sc.Background, true
					break
				}
			}
		} else {
			if tagged {
				line, ok = h.Line, true
			} else {
				line, ok = findTest(text, nil, t.Title, t.Line)
			}
			if ok {
				code = testCode(text, line)
				steps = playwrightSteps(code)
				background = setupCode(text, line)
			}
		}
		if !ok {
			tag := caseTag(key, t.Number)
			why := fmt.Sprintf("testgem cannot find a test with the tag %s or the title \"%s\" in %s.", tag, t.Title, t.File)
			// A tag of the case in that file that links nothing (an old form,
			// a row that is not there) is often the cause: say how to fix it.
			inFile := []codeHit{}
			for _, h := range hits[t.Number] {
				if h.Path == t.File {
					inFile = append(inFile, h)
				}
			}
			if w := tagWarnings(key, t.Number, inFile, rowNumbers[t.Number]); len(w) > 0 {
				why += " " + strings.Join(w, " ")
			}
			waits, err := s.testGone(ctx, projectID, key, t, why)
			if err != nil {
				return nil, 0, err
			}
			if waits {
				removed++
			}
			continue
		}
		// The test is in the code. A "the test is gone" proposal that waits
		// is out of date. testgem drops it (no decided_by), so it is not a
		// reject by a person and it can come again.
		if _, err := s.pool.Exec(ctx, `
			update ai_suggestions set status = 'rejected', decided_at = now(),
				why = why || ' (Dropped: testgem found the test in the code again.)'
			where project_id = $1 and status = 'pending' and payload->>'type' = 'deleted' and (payload->>'case_number')::int = $2
			  and coalesce((payload->>'test_id')::bigint, 0) in (0, $3)`,
			projectID, t.Number, t.ID); err != nil {
			return nil, 0, err
		}
		hash := codeHash(kind, code, background)
		if kind == "playwright" && t.Hash == hashOf(code) {
			if err := s.takeSetup(ctx, t.ID, hash, background); err != nil {
				return nil, 0, err
			}
			t.Hash = hash
		}
		stepsJSON, err := json.Marshal(steps)
		if err != nil {
			return nil, 0, err
		}
		bgJSON, err := json.Marshal(background)
		if err != nil {
			return nil, 0, err
		}
		if _, err := s.pool.Exec(ctx, `
			update case_tests set line = $2, code_text = $3, code_hash = $4, code_steps = $5, kind = $6, code_background = $7,
				code_compare = case when code_compare = 'gone' then '' else code_compare end,
				-- An issue asked to change the test as it was. The test changed: the link is not for the test now.
				code_issue_url = case when code_hash = $4 then code_issue_url else '' end,
				-- The rows of the reports were for the old code: its tags can be
				-- others now (a tag of the whole case that became a row tag). The
				-- sync reads the tags of a test that it found by tag; for a test
				-- that only a report links, the reports are the one source.
				-- A change of the code before the test changes no tag.
				report_rows = case when code_text = $3 or found_by <> 'tag' then report_rows else '[]' end
			where id = $1`, t.ID, line, code, hash, stepsJSON, kind, bgJSON); err != nil {
			return nil, 0, err
		}
		before := t.Compare
		if err := recheckTest(ctx, s.pool, t.ID); err != nil {
			return nil, 0, err
		}
		var after string
		if err := s.pool.QueryRow(ctx, `select code_compare from case_tests where id = $1`, t.ID).Scan(&after); err != nil {
			return nil, 0, err
		}
		if after == "differs" && before != "differs" {
			differs++
		}
		if after == "" && (before != "" || t.Hash != hash) {
			waits++
		}
	}
	for _, id := range checked {
		if err := refreshCase(ctx, s.pool, id); err != nil {
			return nil, 0, err
		}
	}
	if waits > 0 {
		// The AI task of each such test is in the queue (waitForAI).
		s.wake()
		msgs = append(msgs, fmt.Sprintf("%d %s new or changed. The AI checks if %s the case. Until then the case shows \"Not checked\".",
			waits, plural(waits, "test is", "tests are"), plural(waits, "it still follows", "they still follow")))
	}
	if removed > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s not in the code any more. See the AI inbox.", removed, plural(removed, "test is", "tests are")))
	}
	if differs > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s for a person: %s fewer checks or steps, or a skip. See the AI inbox and the cases with the status \"Drifted\".",
			differs, plural(differs, "test waits", "tests wait"), plural(differs, "it has", "they have")))
	}
	return msgs, len(checked), nil
}

// linkedTest is a test of an automated case, as the sync reads it.
type linkedTest struct {
	ID, CaseID int64
	Number     int
	File       string
	Line       int
	Title      string
	Compare    string
	Hash       string
}

// linkedTests gives the tests of the automated cases of the project that the
// sync reads, by case number, file and line.
func (s *Server) linkedTests(ctx context.Context, projectID int64) ([]linkedTest, error) {
	rows, err := s.pool.Query(ctx, `
		select t.id, c.id, c.number, t.file, coalesce(t.line, 0), t.title, t.code_compare, t.code_hash
		from case_tests t join test_cases c on c.id = t.case_id
		where c.project_id = $1 and c.automation = 'automated' and c.review_state = 'accepted' and c.archived_at is null and t.file <> ''
		order by c.number, t.file, t.line, t.id`, projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[linkedTest])
}

// readCodeFiles gives the text of each wanted file. A file with the same
// content hash as the stored copy is not read again from GitHub. A file that
// GitHub did not give has the text "" and is not in missing.
func (s *Server) readCodeFiles(ctx context.Context, projectID int64, gh *github.Client, repo string,
	want map[string]string, inTree map[string]github.TreeEntry) (map[string]string, map[string]bool, []string, error) {
	msgs := []string{}
	type cached struct{ SHA, Content string }
	stored := map[string]cached{}
	rows, err := s.pool.Query(ctx, `select path, sha, content from code_files where project_id = $1`, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var p string
		var c cached
		if err := rows.Scan(&p, &c.SHA, &c.Content); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		stored[p] = c
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	files := map[string]string{}
	missing := map[string]bool{}
	paths := make([]string, 0, len(want))
	for p := range want {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	failed := 0
	for _, p := range paths {
		e, ok := inTree[p]
		switch {
		case !ok:
			missing[p] = true
			continue
		case e.Size > maxCodeFileBytes:
			msgs = append(msgs, fmt.Sprintf("testgem does not read %s: it is larger than 1 MB.", p))
			files[p] = ""
			continue
		}
		if c, ok := stored[p]; ok && c.SHA == e.SHA {
			files[p] = c.Content
			continue
		}
		text, err := gh.Blob(ctx, repo, e.SHA)
		if err != nil {
			// Not "gone": GitHub did not answer. Skip this file in this sync.
			if failed++; failed <= 3 {
				msgs = append(msgs, fmt.Sprintf("testgem cannot read %s: %v", p, err))
			}
			files[p] = ""
			continue
		}
		files[p] = text
		if _, err := s.pool.Exec(ctx, `
			insert into code_files (project_id, path, sha, content) values ($1, $2, $3, $4)
			on conflict (project_id, path) do update set sha = excluded.sha, content = excluded.content`,
			projectID, p, e.SHA, text); err != nil {
			return nil, nil, nil, err
		}
	}
	if failed > 3 {
		msgs = append(msgs, fmt.Sprintf("testgem cannot read %d more files.", failed-3))
	}
	// Drop the copies that the project does not need any more.
	keep := []string{}
	for p := range files {
		keep = append(keep, p)
	}
	if _, err := s.pool.Exec(ctx, `delete from code_files where project_id = $1 and not (path = any($2))`, projectID, keep); err != nil {
		return nil, nil, nil, err
	}
	return files, missing, msgs, nil
}

// testGone says that testgem cannot find a test of a case in the code, and
// proposes to take it out of the case (the case becomes manual when it has no
// other test). It gives true when a proposal waits in the inbox after the call.
func (s *Server) testGone(ctx context.Context, projectID int64, key string, t linkedTest, why string) (bool, error) {
	// The test shows that it is gone, also when no proposal comes (one waits
	// already, or a person rejected it): an old "same" must not stay.
	if _, err := s.pool.Exec(ctx, `update case_tests set code_compare = 'gone' where id = $1`, t.ID); err != nil {
		return false, err
	}
	if err := refreshCase(ctx, s.pool, t.CaseID); err != nil {
		return false, err
	}
	// A warning about the code of the test is out of date: there is no test.
	// The approved copy stays, for a test that comes back.
	if err := dropReview(ctx, s.pool, codeCase{ProjectID: projectID, TestID: t.ID}, "the test is not in the code any more"); err != nil {
		return false, err
	}
	var busy bool
	if err := s.pool.QueryRow(ctx, `
		select exists(select 1 from ai_suggestions where project_id = $1 and status = 'pending' and payload->>'type' = 'deleted'
		              and (payload->>'case_number')::int = $2 and coalesce((payload->>'test_id')::bigint, 0) in (0, $3))`,
		projectID, t.Number, t.ID).Scan(&busy); err != nil || busy {
		return busy, err
	}
	// A person rejected this proposal for this file (the test moved, or the
	// next report links it again). It stays rejected until a newer Playwright
	// result says that the test is there again.
	var rejected bool
	if err := s.pool.QueryRow(ctx, `
		select exists(select 1 from ai_suggestions g where g.project_id = $1 and g.status = 'rejected' and g.decided_by is not null
		              and g.payload->>'type' = 'deleted' and (g.payload->>'case_number')::int = $2 and g.payload->>'file' = $3
		              and not exists (select 1 from run_results rr join run_items i on i.id = rr.run_item_id
		                              where i.case_id = $4 and rr.source = 'playwright' and rr.executed_at > g.decided_at))`,
		projectID, t.Number, t.File, t.CaseID).Scan(&rejected); err != nil || rejected {
		return false, err
	}
	title := fmt.Sprintf("The test of %s is not in the code any more", caseKey(key, t.Number))
	return true, s.addSuggestion(ctx, projectID, "drift", title, why, t.File, "", "", nil, sugPayload{Type: "deleted", CaseNumber: t.Number, TestID: t.ID, File: t.File})
}

// dbtx is a pool or a transaction.
type dbtx interface {
	querier
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// compareRule is the version of the rules of the compare. After a change of
// the rules, the stored result of each case is old until the next sync, so
// RecheckCompareRule compares each case again one time at start.
// 2 (2026-12-09): a shared step counts as one step, its title.
// 3 (2026-12-14): the brackets of a mention of a definition do not count.
// 4 (2026-12-17): a colon before a space does not count (the category of a mention).
// 5 (2026-12-21): the check of code_check.go: an approved copy of each test, the
// rules for fewer checks and steps, and the AI for each other change. Other
// words than the case are no drift by themselves any more.
// 6 (2026-12-21): each test of a case has its own check (case_tests), and the
// case counts its rows with no test. Each case is checked again one time, so
// that the count is there after the upgrade.
// 7 (2026-12-23): the AI gets the data rows of the test and answers for each
// step of the guide. An approved test and a decision of a person stay
// (keepDecision); the AI checks again each test that it said no to.
// 8 (2026-12-23): the code before a Playwright test (beforeAll, beforeEach) is
// a part of the test. testgem reads it at the next sync, so the new check of a
// test starts there (takeSetup). An approved test and a decision of a person stay.
// 9 (2026-12-23): the order of the data rows and the rows of the CI reports do
// not count any more, and each row counts, also after the 30th (rowsKey).
// Each approved test and each warning stays.
const compareRule = 9

type compareRuleSetting struct {
	Version int `json:"version"`
}

// RecheckCompareRule compares each automated case again with the stored test
// code, when the stored results come from an older compareRule. It makes no
// GitHub call. Each project has its own short transaction.
func (s *Server) RecheckCompareRule(ctx context.Context) error {
	var c compareRuleSetting
	if err := s.loadSetting(ctx, s.pool, "compare_rule", &c); err != nil {
		return err
	}
	if c.Version == compareRule {
		return nil
	}
	rows, err := s.pool.Query(ctx, `select id from projects order by id`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.inTx(ctx, func(tx pgx.Tx) error { return recheckProject(ctx, tx, id) }); err != nil {
			return err
		}
	}
	return s.saveSetting(ctx, s.pool, "compare_rule", compareRuleSetting{Version: compareRule})
}

// recheckProject compares each automated case of the project again.
func recheckProject(ctx context.Context, q dbtx, projectID int64) error {
	rows, err := q.Query(ctx, `select c.id from test_cases c where c.project_id = $1 and c.automation = 'automated' and exists (select 1 from case_tests t where t.case_id = c.id)`, projectID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	return recheckCode(ctx, q, ids...)
}

// recheckShared compares each case that uses the shared step again.
func recheckShared(ctx context.Context, q dbtx, sharedID int64) error {
	// The cases that use it in their steps, or as an own precondition: the
	// text of such a precondition is the title of the shared step.
	rows, err := q.Query(ctx, `
		select c.id from test_cases c join case_version_steps s on s.version_id = c.current_version_id
		where s.shared_step_id = $1 and c.automation = 'automated' and exists (select 1 from case_tests t where t.case_id = c.id)
		union
		select c.id from test_cases c
		join case_version_preconds p on p.version_id = c.current_version_id and p.shared_step
		join case_version_setup_steps s on s.version_id = p.version_id and s.precond = p.position
		where s.shared_step_id = $1 and c.automation = 'automated' and exists (select 1 from case_tests t where t.case_id = c.id)`, sharedID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	// The folders that have it as a precondition: each case in them and in
	// the folders inside them gets that precondition.
	rows, err = q.Query(ctx, `
		select distinct p.folder_id from folder_preconds p
		join folder_setup_steps s on s.folder_id = p.folder_id and s.precond = p.position
		where s.shared_step_id = $1 and p.shared_step`, sharedID)
	if err != nil {
		return err
	}
	folders, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, f := range folders {
		more, err := folderTreeCases(ctx, q, f)
		if err != nil {
			return err
		}
		ids = append(ids, more...)
	}
	slices.Sort(ids)
	return recheckCode(ctx, q, slices.Compact(ids)...)
}
