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
	"regexp"
	"slices"
	"strconv"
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

// codeTagRe finds the tags of the cases: @KEY-TCn and @KEY-TCn:row, and the
// old form @KEY-n, in any letter case, for the key of the project and its old
// keys. A tag starts the line or comes after a character that is not a letter,
// a digit or "_", so an email address such as qa@chk-2.test is no tag. The
// number takes all its digits (\d+ is greedy), so @KEY-1 is not in @KEY-12.
func codeTagRe(key string, oldKeys []string) *regexp.Regexp {
	keys := []string{regexp.QuoteMeta(key)}
	for _, k := range oldKeys {
		keys = append(keys, regexp.QuoteMeta(k))
	}
	return regexp.MustCompile(`(?i)(?:^|[^A-Z0-9_])@(?:` + strings.Join(keys, "|") + `)-(?:TC)?(\d+)(:\d+)?`)
}

// codeHit is one test with the tag of a case.
type codeHit struct {
	Kind, Path string
	Line       int // where the test starts (1-based)
	Title      string
	Row        bool // the tag has a data row (@KEY-TCn:2)
}

// findHits gives the tests with a tag of a case, for each case number.
func findHits(kind, file, text string, re *regexp.Regexp) map[int][]codeHit {
	out := map[int][]codeHit{}
	add := func(n int, h codeHit) {
		for i := range out[n] {
			if out[n][i].Path == h.Path && out[n][i].Line == h.Line {
				out[n][i].Row = out[n][i].Row && h.Row // a tag with no row makes it a test for the whole case
				return
			}
		}
		out[n] = append(out[n], h)
	}
	if kind == "gherkin" {
		for _, sc := range parseGherkin(text) {
			for _, tag := range sc.Tags {
				for _, m := range re.FindAllStringSubmatch(tag+" ", -1) {
					n, _ := strconv.Atoi(m[1])
					add(n, codeHit{Kind: kind, Path: file, Line: sc.Line, Title: sc.Title, Row: m[2] != ""})
				}
			}
		}
		return out
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		for _, m := range re.FindAllStringSubmatch(l, -1) {
			start := 0
			for j := i; j >= 0 && j >= i-6; j-- {
				if testStartRe.MatchString(lines[j]) {
					start = j + 1
					break
				}
			}
			if start == 0 {
				continue // a tag that is not at a test, for example in a comment at the top
			}
			start = firstTestIn(text, start) // a tag on a group links its first test
			n, _ := strconv.Atoi(m[1])
			add(n, codeHit{Kind: kind, Path: file, Line: start, Title: testTitle(text, start), Row: m[2] != ""})
		}
	}
	return out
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
	File       string
	Line       int
	Title      string
	Kind       string
	Compare    string
	Warning    string
	Hash       string // the code hash of the last read; set also by versions before 0026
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
		select id, number, automation, code_file, coalesce(code_line, 0), code_title, code_kind, code_compare, code_warning, code_hash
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
	// each linked case (a Playwright report can link a file outside them).
	want := map[string]string{}
	for p, k := range scan {
		want[p] = k
	}
	for _, c := range cases {
		if c.File != "" && c.Automation == "automated" {
			want[c.File] = codeKind(c.File)
		}
	}
	files, missing, readMsgs, err := s.readCodeFiles(ctx, projectID, gh, repo, want, inTree)
	if err != nil {
		return nil, 0, err
	}
	msgs = append(msgs, readMsgs...)

	// 1. Link each case to the test with its tag.
	re := codeTagRe(key, oldKeys)
	hits := map[int][]codeHit{}
	for p := range want {
		if files[p] == "" {
			continue
		}
		for n, hs := range findHits(want[p], p, files[p], re) {
			hits[n] = append(hits[n], hs...)
		}
	}
	nowAutomated := 0
	for i := range cases {
		c := &cases[i]
		hs := hits[c.Number]
		if len(hs) == 0 {
			if c.Warning != "" {
				if _, err := s.pool.Exec(ctx, `update test_cases set code_warning = '' where id = $1`, c.ID); err != nil {
					return nil, 0, err
				}
			}
			continue
		}
		// A fixed order, so that the sync and a Playwright report choose the
		// same test: the file that the case has now, then by file and line.
		slices.SortFunc(hs, func(a, b codeHit) int {
			if a.Path != b.Path {
				return strings.Compare(a.Path, b.Path)
			}
			return a.Line - b.Line
		})
		pick := hs[0]
		for _, h := range hs {
			if h.Path == c.File {
				pick = h
				break
			}
		}
		warning := ""
		allRows := !slices.ContainsFunc(hs, func(h codeHit) bool { return !h.Row })
		if len(hs) > 1 && !allRows {
			places := []string{}
			for i, h := range hs {
				if i == 5 {
					places = append(places, fmt.Sprintf("and %d more", len(hs)-5))
					break
				}
				places = append(places, fmt.Sprintf("%s:%d", h.Path, h.Line))
			}
			warning = fmt.Sprintf("The tag of %s is in %d tests: %s. testgem shows the test in %s:%d. Keep the tag in one test.",
				caseKey(key, c.Number), len(hs), strings.Join(places, ", "), pick.Path, pick.Line)
		}
		if c.Automation == "automated" && c.File == pick.Path && c.Line == pick.Line && c.Title == pick.Title && c.Kind == pick.Kind && c.Warning == warning {
			continue
		}
		if c.Automation != "automated" {
			nowAutomated++
		}
		if _, err := s.pool.Exec(ctx, `
			update test_cases set automation = 'automated', code_file = $2, code_line = $3, code_title = $4, code_kind = $5, code_warning = $6,
				-- A test in another file is another test: compare from new.
				code_hash = case when code_file = $2 then code_hash else '' end
			where id = $1`, c.ID, pick.Path, pick.Line, pick.Title, pick.Kind, warning); err != nil {
			return nil, 0, err
		}
		c.Automation, c.File, c.Line, c.Title, c.Kind, c.Warning = "automated", pick.Path, pick.Line, pick.Title, pick.Kind, warning
	}
	if nowAutomated > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s automated now: testgem found %s tags in the code.", nowAutomated, plural(nowAutomated, "case is", "cases are"), plural(nowAutomated, "its", "their")))
	}

	// 2. Read the test of each automated case, and compare it.
	linked := []linkedCase{}
	for _, c := range cases {
		if c.Automation == "automated" && c.File != "" {
			linked = append(linked, c)
		}
	}
	// When no test file at all is in the repository, the cause is the setup
	// (a wrong repository, branch or paths), not that every test was removed.
	found, everFound := 0, false
	for _, c := range linked {
		if files[c.File] != "" {
			found++
		}
		// code_hash: the migration to the compare set code_compare to '', but
		// a case with a hash was read before.
		everFound = everFound || c.Compare != "" || c.Hash != ""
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

	removed, differs := 0, 0
	for _, c := range linked {
		if missing[c.File] {
			if !setupFault {
				waits, err := s.testGone(ctx, projectID, key, c, "The file "+c.File+" is not in the repository.")
				if err != nil {
					return nil, 0, err
				}
				if waits {
					removed++
				}
			}
			continue
		}
		text := files[c.File]
		if text == "" {
			continue // GitHub did not answer for this file; try at the next sync
		}
		tags := caseTags(key, oldKeys, c.Number)
		kind := codeKind(c.File)
		var line int
		var code string
		var steps []api.CodeStep
		background := []string{}
		var ok bool
		if kind == "gherkin" {
			var sc gherkinScenario
			if sc, ok = findScenario(text, tags, c.Title); ok {
				line, code, steps, background = sc.Line, sc.Code, sc.Steps, sc.Background
			}
		} else if line, ok = findTest(text, tags, c.Title, c.Line); ok {
			code = testCode(text, line)
			steps = playwrightSteps(code)
		}
		if !ok {
			waits, err := s.testGone(ctx, projectID, key, c, fmt.Sprintf("testgem cannot find a test with the tag %s or the title \"%s\" in %s.", tags[0], c.Title, c.File))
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
			where project_id = $1 and status = 'pending' and payload->>'type' = 'deleted' and (payload->>'case_number')::int = $2`,
			projectID, c.Number); err != nil {
			return nil, 0, err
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
			update test_cases set code_line = $2, code_text = $3, code_hash = $4, code_steps = $5, code_kind = $6, code_background = $7,
				code_compare = case when code_compare = 'gone' then '' else code_compare end
			where id = $1`, c.ID, line, code, hashOf(code), stepsJSON, kind, bgJSON); err != nil {
			return nil, 0, err
		}
		before := c.Compare
		if err := recheckCode(ctx, s.pool, c.ID); err != nil {
			return nil, 0, err
		}
		var after string
		if err := s.pool.QueryRow(ctx, `select code_compare from test_cases where id = $1`, c.ID).Scan(&after); err != nil {
			return nil, 0, err
		}
		if after == "differs" && before != "differs" {
			differs++
		}
	}
	if removed > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s not in the code any more. See the AI inbox.", removed, plural(removed, "test is", "tests are")))
	}
	if differs > 0 {
		msgs = append(msgs, fmt.Sprintf("The code of %d %s not follow the steps of %s. See the cases with the status \"Drifted\".",
			differs, plural(differs, "test does", "tests do"), plural(differs, "its case", "their cases")))
	}
	return msgs, len(linked), nil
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

// testGone proposes to make the case manual. It gives true when a proposal
// waits in the inbox after the call.
func (s *Server) testGone(ctx context.Context, projectID int64, key string, c linkedCase, why string) (bool, error) {
	// The case shows that its test is gone, also when no proposal comes (one
	// waits already, or a person rejected it): an old "same" must not stay.
	if _, err := s.pool.Exec(ctx, `update test_cases set sync_state = 'drifted', code_compare = 'gone' where id = $1`, c.ID); err != nil {
		return false, err
	}
	busy, err := s.hasOpenWork(ctx, projectID, "-", "-", "", `payload->>'type' = 'deleted' and (payload->>'case_number')::int = $5`, c.Number)
	if err != nil || busy {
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
		projectID, c.Number, c.File, c.ID).Scan(&rejected); err != nil || rejected {
		return false, err
	}
	title := fmt.Sprintf("The test of %s is not in the code any more", caseKey(key, c.Number))
	return true, s.addSuggestion(ctx, projectID, "drift", title, why, c.File, "", "", nil, sugPayload{Type: "deleted", CaseNumber: c.Number, File: c.File})
}

// dbtx is a pool or a transaction.
type dbtx interface {
	querier
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// recheckCode compares the steps of the code of each case with the steps of
// its current version, and stores the result. It runs after each change of
// either side: a sync, a new version of the case, a new version of a shared
// step that the case uses, and a change of the compare switches.
func recheckCode(ctx context.Context, q dbtx, caseIDs ...int64) error {
	for _, id := range caseIDs {
		var kind, compare, automation string
		var steps []api.CodeStep
		var background []string
		var vid, projectID int64
		var onPW, onGherkin, hasCode bool
		err := q.QueryRow(ctx, `
			select c.code_kind, c.code_compare, c.code_steps, c.code_background, c.current_version_id, c.project_id, c.automation, c.code_text <> '',
			       p.compare_playwright, p.compare_gherkin
			from test_cases c join projects p on p.id = c.project_id where c.id = $1`, id).
			Scan(&kind, &compare, &steps, &background, &vid, &projectID, &automation, &hasCode, &onPW, &onGherkin)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		// A test that testgem did not read yet, or cannot find, has nothing to
		// compare. The sync sets it.
		if kind == "" || compare == "gone" || automation != "automated" || !hasCode {
			continue
		}
		content, err := loadContent(ctx, q, vid)
		if err != nil {
			return err
		}
		if err := attachShared(ctx, q, projectID, content.Steps); err != nil {
			return err
		}
		on := onPW
		if kind == "gherkin" {
			on = onGherkin
		}
		pre, err := casePres(ctx, q, id, content)
		if err != nil {
			return err
		}
		state := compareState(kind, on, pre, compareSteps(content.Steps), background, steps)
		if _, err := q.Exec(ctx, `
			update test_cases set code_compare = $2, sync_state = case when $2 = 'differs' then 'drifted' else 'in_sync' end
			where id = $1 and (code_compare <> $2 or sync_state <> case when $2 = 'differs' then 'drifted' else 'in_sync' end)`, id, state); err != nil {
			return err
		}
	}
	return nil
}

// compareRule is the version of the rules of the compare. After a change of
// the rules, the stored result of each case is old until the next sync, so
// RecheckCompareRule compares each case again one time at start.
// 2 (2026-12-09): a shared step counts as one step, its title.
// 3 (2026-12-14): the brackets of a mention of a definition do not count.
// 4 (2026-12-17): a colon before a space does not count (the category of a mention).
const compareRule = 4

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
	rows, err := q.Query(ctx, `select id from test_cases where project_id = $1 and automation = 'automated' and code_kind <> ''`, projectID)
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
		where s.shared_step_id = $1 and c.automation = 'automated' and c.code_kind <> ''
		union
		select c.id from test_cases c
		join case_version_preconds p on p.version_id = c.current_version_id and p.shared_step
		join case_version_setup_steps s on s.version_id = p.version_id and s.precond = p.position
		where s.shared_step_id = $1 and c.automation = 'automated' and c.code_kind <> ''`, sharedID)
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
