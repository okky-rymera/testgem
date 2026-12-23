package server

// The tests of a case (case_tests). A case can have more than one test, for
// example one test for each data row. Each test has the rows that it covers
// and its own check (code_check.go). The case holds a summary of its tests
// (refreshCase): the worst check state, the first test, and the number of its
// rows that no test covers.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// testCover is what one test says about the rows that it covers.
type testCover struct {
	// All: a tag of the whole case (@KEY-TCn).
	All bool
	// Any: a tag with a row that the code computes (@KEY-TCn-${row}). The
	// code does not say which rows: ReportRows does.
	Any bool
	// TagRows: the rows that its tags name (@KEY-TCn-2).
	TagRows []int
	// ReportRows: the rows that the Playwright reports named for this test.
	// 0 is a report with the tag of the whole case: each row.
	ReportRows []int
	// Gone: testgem cannot find the test in the code. It covers no row.
	Gone bool
}

// rowCover is what the tests of a case cover together.
type rowCover struct {
	All     bool  // a test covers each row
	Rows    []int // the rows that a test covers, when not All
	Unknown bool  // a test computes its row, and no report named its rows yet
}

// coverOf gives the rows that the tests cover together.
func coverOf(tests []testCover) rowCover {
	out := rowCover{Rows: []int{}}
	add := func(rows []int) {
		for _, r := range rows {
			if r > 0 && !slices.Contains(out.Rows, r) {
				out.Rows = append(out.Rows, r)
			}
		}
	}
	for _, t := range tests {
		if t.Gone {
			continue
		}
		if t.All || slices.Contains(t.ReportRows, 0) {
			return rowCover{All: true, Rows: []int{}}
		}
		add(t.TagRows)
		add(t.ReportRows)
		if t.Any && len(t.ReportRows) == 0 {
			out.Unknown = true
		}
	}
	slices.Sort(out.Rows)
	return out
}

// covers says if the row with this number has a test.
func (c rowCover) covers(row int) bool {
	return c.All || slices.Contains(c.Rows, row)
}

// untested gives the rows (numbers, in their order) that no test covers.
func (c rowCover) untested(rows []int) []int {
	out := []int{}
	for _, r := range rows {
		if !c.covers(r) {
			out = append(out, r)
		}
	}
	return out
}

// rows gives the rows that one test covers: nil for each row.
func (t testCover) rows() []int {
	if t.All || slices.Contains(t.ReportRows, 0) {
		return nil
	}
	out := []int{}
	for _, r := range append(slices.Clone(t.TagRows), t.ReportRows...) {
		if r > 0 && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	slices.Sort(out)
	return out
}

// caseTest is a test of a case, as the summary and the screens read it.
type caseTest struct {
	ID      int64
	CaseID  int64
	File    string
	Line    *int
	Title   string
	Kind    string
	Compare string // as the database has it
	FoundBy string
	Read    bool // testgem has the code of the test
	// Problems counts the findings, when a person must look at the test.
	Problems int
	Cover    testCover
}

// apiCompare gives the state of the check of the test as the API says it
// (see testCompareCol).
func (t caseTest) apiCompare() string {
	if t.Compare == "" && t.Kind != "" && t.Read {
		return "waiting"
	}
	return t.Compare
}

// loadCaseTests gives the tests of a case, in their order (file, line).
func loadCaseTests(ctx context.Context, q querier, caseID int64) ([]caseTest, error) {
	rows, err := q.Query(ctx, `select `+caseTestCols+` from case_tests where case_id = $1 order by file, line, id`, caseID)
	if err != nil {
		return nil, err
	}
	return scanCaseTests(rows)
}

const caseTestCols = `case_id, id, file, line, title, kind, code_compare, found_by, code_text <> '', tag_all, tag_any, tag_rows, report_rows, code_findings`

// scanCaseTests reads the rows of a query for caseTestCols.
func scanCaseTests(rows pgx.Rows) ([]caseTest, error) {
	out := []caseTest{}
	var t caseTest
	var found []api.CodeFinding
	_, err := pgx.ForEachRow(rows, []any{&t.CaseID, &t.ID, &t.File, &t.Line, &t.Title, &t.Kind, &t.Compare, &t.FoundBy, &t.Read,
		&t.Cover.All, &t.Cover.Any, &t.Cover.TagRows, &t.Cover.ReportRows, &found}, func() error {
		t.Cover.Gone = t.Compare == "gone"
		// The scan reuses t: each test gets its own copy of the lists and
		// of the line, or the next row writes over them.
		one := t
		if t.Compare == "differs" {
			one.Problems = len(found)
		}
		found = nil
		one.Cover.TagRows, one.Cover.ReportRows = orEmpty(slices.Clone(t.Cover.TagRows)), orEmpty(slices.Clone(t.Cover.ReportRows))
		if t.Line != nil {
			l := *t.Line
			one.Line = &l
		}
		out = append(out, one)
		t.Cover.TagRows, t.Cover.ReportRows, t.Line = nil, nil, nil
		return nil
	})
	return out, err
}

func coversOf(tests []caseTest) []testCover {
	out := make([]testCover, len(tests))
	for i, t := range tests {
		out[i] = t.Cover
	}
	return out
}

// caseRows gives the numbers of the data rows of a case now, in their order:
// its own rows, or the rows of its data set.
func caseRows(ctx context.Context, q querier, caseID int64) ([]int, error) {
	rows, err := q.Query(ctx, `
		select r.number from test_cases c join case_version_rows r on r.version_id = c.current_version_id
		where c.id = $1 order by r.position`, caseID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil || len(out) > 0 {
		return out, err
	}
	var set []api.DataRow
	err = q.QueryRow(ctx, `
		select d.rows from test_cases c join case_versions v on v.id = c.current_version_id join data_sets d on d.id = v.data_set_id
		where c.id = $1`, caseID).Scan(&set)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	for _, r := range set {
		out = append(out, r.Number)
	}
	return out, nil
}

// worstCompare gives the state of a case from the states of its tests: a
// test that waits for a person, then one that testgem cannot find, then one
// that waits for its check, then "same", then "off".
func worstCompare(states []string) string {
	for _, s := range []string{"differs", "gone", "", "same"} {
		if slices.Contains(states, s) {
			return s
		}
	}
	if len(states) == 0 {
		return ""
	}
	return "off"
}

// refreshCase stores the summary of the tests of a case on the case: the
// worst state of their checks (code_compare and sync_state), the first test
// (code_file, code_line, code_title, code_kind: the lists and the search show
// it), and the number of rows that no test covers (untested_rows). While a
// test computes its row and no report named its rows, testgem does not know
// which rows have no test: untested_rows is 0 then, so the case is not
// "partly automated" before the first report. It runs after each change of a
// test, and after a change of the rows of the case.
func refreshCase(ctx context.Context, q dbtx, caseID int64) error {
	tests, err := loadCaseTests(ctx, q, caseID)
	if err != nil {
		return err
	}
	if len(tests) == 0 {
		_, err := q.Exec(ctx, `update test_cases set untested_rows = 0 where id = $1 and untested_rows <> 0`, caseID)
		return err
	}
	states := make([]string, len(tests))
	for i, t := range tests {
		states[i] = t.Compare
	}
	compare := worstCompare(states)
	sync := "in_sync"
	if compare == "differs" || compare == "gone" {
		sync = "drifted"
	}
	rows, err := caseRows(ctx, q, caseID)
	if err != nil {
		return err
	}
	untested := 0
	if cover := coverOf(coversOf(tests)); !cover.Unknown {
		untested = len(cover.untested(rows))
	}
	first := tests[0]
	_, err = q.Exec(ctx, `
		update test_cases set code_compare = $2, sync_state = case when automation = 'automated' then $3 else sync_state end,
			code_file = $4, code_line = $5, code_title = $6, code_kind = $7, untested_rows = $8
		where id = $1 and (code_compare <> $2 or sync_state <> (case when automation = 'automated' then $3 else sync_state end)
			or code_file <> $4 or coalesce(code_line, -1) <> coalesce($5::int, -1) or code_title <> $6 or code_kind <> $7 or untested_rows <> $8)`,
		caseID, compare, sync, first.File, first.Line, first.Title, first.Kind, untested)
	return err
}

// isStatus says if err is a message for the person with this HTTP status.
func isStatus(err error, status int) bool {
	var he *httpError
	return errors.As(err, &he) && he.status == status
}

// unlinkGoneTest is the accept of "the test is not in the code any more":
// that test goes out of the case, and the result keeps it for the undo. The
// other tests of the case stay, also the ones that are gone (each has its own
// warning). A case with no test left becomes manual.
func unlinkGoneTest(ctx context.Context, tx pgx.Tx, projectID int64, p sugPayload, res *sugResult) error {
	var caseID int64
	err := tx.QueryRow(ctx, `select id from test_cases where project_id = $1 and number = $2 for update`, projectID, p.CaseNumber).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errStatus(http.StatusConflict, "The case is not there any more. Reject this proposal.")
	}
	if err != nil {
		return err
	}
	tests, err := loadCaseTests(ctx, tx, caseID)
	if err != nil {
		return err
	}
	// The test of the proposal: by its ID, else (a proposal from before the
	// IDs) by its file, else the first.
	at := slices.IndexFunc(tests, func(t caseTest) bool { return p.TestID != 0 && t.ID == p.TestID })
	if at < 0 && p.TestID == 0 {
		if at = slices.IndexFunc(tests, func(t caseTest) bool { return t.File == p.File }); at < 0 && len(tests) > 0 {
			at = 0
		}
	}
	res.OldFile = p.File
	left := len(tests)
	if at >= 0 {
		res.OldFile, res.OldLine = tests[at].File, tests[at].Line
		if res.Test, err = loadRemovedTest(ctx, tx, tests[at].ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from case_tests where id = $1`, tests[at].ID); err != nil {
			return err
		}
		if err := dropReview(ctx, tx, codeCase{ProjectID: projectID, TestID: tests[at].ID}, "the test is not linked to the case any more"); err != nil {
			return err
		}
		left--
	}
	if left > 0 {
		return refreshCase(ctx, tx, caseID)
	}
	if _, err := tx.Exec(ctx, `
		update test_cases set automation = 'manual', sync_state = 'none', code_file = '', code_line = null, code_title = '',
			code_kind = '', code_compare = '', code_warning = '', untested_rows = 0
		where id = $1`, caseID); err != nil {
		return err
	}
	return dropCaseReviews(ctx, tx, projectID, p.CaseNumber, "the case is manual now")
}

// removedTest is a test that the accept of "the test is gone" removed, kept in
// the result of the proposal, so that the undo puts it back as it was: with
// its ID (the proposal names it), its rows, its approved copy and its check.
type removedTest struct {
	ID             int64             `json:"id"`
	File           string            `json:"file"`
	Line           *int              `json:"line"`
	Title          string            `json:"title"`
	Kind           string            `json:"kind"`
	FoundBy        string            `json:"found_by"`
	TagAll         bool              `json:"tag_all"`
	TagAny         bool              `json:"tag_any"`
	TagRows        []int             `json:"tag_rows"`
	ReportRows     []int             `json:"report_rows"`
	CodeText       string            `json:"code_text"`
	CodeHash       string            `json:"code_hash"`
	CodeSteps      []api.CodeStep    `json:"code_steps"`
	CodeBackground []string          `json:"code_background"`
	CodeCompare    string            `json:"code_compare"`
	OkHash         string            `json:"ok_hash"`
	OkText         string            `json:"ok_text"`
	OkSteps        []api.CodeStep    `json:"ok_steps"`
	OkBackground   []string          `json:"ok_background"`
	OkGuide        string            `json:"ok_guide"`
	ReviewPair     string            `json:"review_pair"`
	CodeFindings   []api.CodeFinding `json:"code_findings"`
	CodeNote       string            `json:"code_note"`
	CheckedAt      *time.Time        `json:"code_checked_at"`
	CheckedBy      *int64            `json:"code_checked_by"`
	CheckedHow     string            `json:"code_checked_how"`
	IssueURL       string            `json:"code_issue_url"`
}

func loadRemovedTest(ctx context.Context, q querier, id int64) (*removedTest, error) {
	t := removedTest{ID: id}
	err := q.QueryRow(ctx, `
		select file, line, title, kind, found_by, tag_all, tag_any, tag_rows, report_rows, code_text, code_hash, code_steps,
		       code_background, code_compare, ok_hash, ok_text, ok_steps, ok_background, ok_guide, review_pair, code_findings,
		       code_note, code_checked_at, code_checked_by, code_checked_how, code_issue_url
		from case_tests where id = $1`, id).
		Scan(&t.File, &t.Line, &t.Title, &t.Kind, &t.FoundBy, &t.TagAll, &t.TagAny, &t.TagRows, &t.ReportRows, &t.CodeText, &t.CodeHash, &t.CodeSteps,
			&t.CodeBackground, &t.CodeCompare, &t.OkHash, &t.OkText, &t.OkSteps, &t.OkBackground, &t.OkGuide, &t.ReviewPair, &t.CodeFindings,
			&t.CodeNote, &t.CheckedAt, &t.CheckedBy, &t.CheckedHow, &t.IssueURL)
	return &t, err
}

// restore puts a removed test back into the case, with its ID.
func (t removedTest) restore(ctx context.Context, tx pgx.Tx, projectID, caseID int64) error {
	lists := []any{orEmpty(t.TagRows), orEmpty(t.ReportRows), orEmpty(t.CodeSteps), orEmpty(t.CodeBackground),
		orEmpty(t.OkSteps), orEmpty(t.OkBackground), orEmpty(t.CodeFindings)}
	js := make([][]byte, len(lists))
	for i, l := range lists {
		b, err := json.Marshal(l)
		if err != nil {
			return err
		}
		js[i] = b
	}
	_, err := tx.Exec(ctx, `
		insert into case_tests (id, project_id, case_id, file, line, title, kind, found_by, tag_all, tag_any, tag_rows, report_rows,
			code_text, code_hash, code_steps, code_background, code_compare, ok_hash, ok_text, ok_steps, ok_background, ok_guide,
			review_pair, code_findings, code_note, code_checked_at, code_checked_by, code_checked_how, code_issue_url)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26,
			(select id from users where id = $27), $28, $29)`,
		t.ID, projectID, caseID, t.File, t.Line, t.Title, t.Kind, t.FoundBy, t.TagAll, t.TagAny, js[0], js[1],
		t.CodeText, t.CodeHash, js[2], js[3], t.CodeCompare, t.OkHash, t.OkText, js[4], js[5], t.OkGuide,
		t.ReviewPair, js[6], t.CodeNote, t.CheckedAt, t.CheckedBy, t.CheckedHow, t.IssueURL)
	return err
}

// matchTests pairs the stored tests of a case with the tests that the sync
// found with a tag of the case (hits). It gives, for each hit, the index of
// its stored test, or -1 for a new test.
//
// A test keeps its row (and so its approved copy) when its line changes, when
// its title changes, and when it moves to another file: the check then
// compares the code with the approved copy, so a test that lost a check in
// the move still goes to a person. The order:
//
//  1. the same file and line;
//  2. the same file and title;
//  3. in the same file, the tests that are left, in the order of their lines;
//  4. in any file, the tests that are left, by file and line.
//
// A stored test that only a report found (its tag is not in the code, for
// example in a variable) pairs by 1 and 2 only: a guess could give it the
// approved copy of another test.
func matchTests(stored []caseTest, hits []codeHit) []int {
	out := make([]int, len(hits))
	for i := range out {
		out[i] = -1
	}
	used := make([]bool, len(stored))
	pair := func(ok func(s caseTest, h codeHit) bool) {
		for i, h := range hits {
			if out[i] >= 0 {
				continue
			}
			for j, s := range stored {
				if !used[j] && ok(s, h) {
					out[i], used[j] = j, true
					break
				}
			}
		}
	}
	line := func(s caseTest) int {
		if s.Line == nil {
			return 0
		}
		return *s.Line
	}
	pair(func(s caseTest, h codeHit) bool { return s.File == h.Path && line(s) == h.Line })
	pair(func(s caseTest, h codeHit) bool { return s.File == h.Path && s.Title != "" && s.Title == h.Title })
	pair(func(s caseTest, h codeHit) bool { return s.File == h.Path && s.FoundBy == "tag" })
	pair(func(s caseTest, h codeHit) bool { return s.FoundBy == "tag" })
	return out
}

// reportedTest is one test of a Playwright report for a case, with the row
// that it reported for (0: the whole case).
type reportedTest struct {
	Index int // the place of the test in the report
	Test  api.PlaywrightTest
	Row   int
}

// linkReported stores the tests of a report for a case, with the rows that
// they reported for, and gives what the tests of the case cover after it.
// matchReported finds the stored test of each reported test; a test that it
// does not find is a new test that only the report found.
func linkReported(ctx context.Context, tx pgx.Tx, projectID, caseID int64, reported []reportedTest) (rowCover, error) {
	stored, err := loadCaseTests(ctx, tx, caseID)
	if err != nil {
		return rowCover{}, err
	}
	type group struct {
		test api.PlaywrightTest
		rows []int
	}
	groups := []group{}
	for _, r := range reported {
		at := slices.IndexFunc(groups, func(g group) bool { return g.test.File == r.Test.File && g.test.Line == r.Test.Line })
		if at < 0 {
			groups = append(groups, group{test: r.Test})
			at = len(groups) - 1
		}
		if !slices.Contains(groups[at].rows, r.Row) {
			groups[at].rows = append(groups[at].rows, r.Row)
		}
	}
	for _, g := range groups {
		at := matchReported(stored, g.test, g.rows)
		if at < 0 {
			rows, err := json.Marshal(g.rows)
			if err != nil {
				return rowCover{}, err
			}
			var id int64
			var l *int
			if g.test.Line > 0 {
				l = &g.test.Line
			}
			if err := tx.QueryRow(ctx, `
				insert into case_tests (project_id, case_id, file, line, title, kind, found_by, report_rows)
				values ($1, $2, $3, $4, $5, $6, 'report', $7) returning id`,
				projectID, caseID, g.test.File, l, lastTitle(g.test.Title), codeKind(g.test.File), rows).Scan(&id); err != nil {
				return rowCover{}, err
			}
			stored = append(stored, caseTest{ID: id, File: g.test.File, Line: l, FoundBy: "report", Cover: testCover{ReportRows: g.rows}})
			continue
		}
		t := &stored[at]
		merged := slices.Clone(t.Cover.ReportRows)
		for _, r := range g.rows {
			if !slices.Contains(merged, r) {
				merged = append(merged, r)
			}
		}
		// A test that names rows in its tags does not have the tag of the
		// whole case. "Each row" was a guess: the upgrade of 2026-12-21 gave
		// it to each test, and a draft case gives it to its test.
		notAll := t.Cover.All && !slices.Contains(g.rows, 0)
		if len(merged) == len(t.Cover.ReportRows) && !notAll {
			continue
		}
		slices.Sort(merged)
		rows, err := json.Marshal(merged)
		if err != nil {
			return rowCover{}, err
		}
		if _, err := tx.Exec(ctx, `update case_tests set report_rows = $2, tag_all = tag_all and not $3 where id = $1`, t.ID, rows, notAll); err != nil {
			return rowCover{}, err
		}
		t.Cover.ReportRows = merged
		t.Cover.All = t.Cover.All && !notAll
	}
	if _, err := tx.Exec(ctx, `update test_cases set automation = 'automated' where id = $1 and automation <> 'automated'`, caseID); err != nil {
		return rowCover{}, err
	}
	if err := refreshCase(ctx, tx, caseID); err != nil {
		return rowCover{}, err
	}
	return coverOf(coversOf(stored)), nil
}

// matchReported gives the index of the stored test that a reported test is,
// or -1 for a test that the case does not have yet. rows are the rows that
// the report names for it (0: the tag of the whole case). In this order, in
// the file of the reported test:
//  1. the test on the same line;
//  2. the test with the same title (a test that moved);
//  3. a test whose tags or earlier reports name one of these rows, or that
//     computes its row: the nearest one that starts above it, else the first;
//  4. a test that only a report links (testgem does not know its tags): the
//     nearest one that starts above it.
//
// A test whose known tags name other rows is never the reported test: its
// rows must not count for another test (code review of 2026-12-21).
func matchReported(stored []caseTest, rep api.PlaywrightTest, rows []int) int {
	line := func(t caseTest) int {
		if t.Line == nil {
			return 0
		}
		return *t.Line
	}
	inFile := func(t caseTest) bool { return t.File == rep.File }
	if at := slices.IndexFunc(stored, func(t caseTest) bool { return inFile(t) && line(t) == rep.Line }); at >= 0 {
		return at
	}
	if title := lastTitle(rep.Title); title != "" {
		if at := slices.IndexFunc(stored, func(t caseTest) bool { return inFile(t) && t.Title == title }); at >= 0 {
			return at
		}
	}
	// The test that starts nearest above the reported line, of the tests that
	// ok allows; with first, else the first of them.
	nearest := func(ok func(caseTest) bool, first bool) int {
		at, firstAt := -1, -1
		for i, t := range stored {
			if !inFile(t) || !ok(t) {
				continue
			}
			if firstAt < 0 {
				firstAt = i
			}
			if line(t) <= rep.Line && (at < 0 || line(t) > line(stored[at])) {
				at = i
			}
		}
		if at < 0 && first {
			return firstAt
		}
		return at
	}
	names := func(t caseTest) bool {
		if t.Cover.Any || (t.Cover.All && slices.Contains(rows, 0)) {
			return true
		}
		return slices.ContainsFunc(rows, func(r int) bool { return slices.Contains(t.Cover.TagRows, r) || slices.Contains(t.Cover.ReportRows, r) })
	}
	if at := nearest(names, true); at >= 0 {
		return at
	}
	return nearest(func(t caseTest) bool { return t.FoundBy == "report" }, false)
}

// versionRowNumbers gives the numbers of the data rows of a version of a
// case, in their order: its own rows, or the rows of its data set.
func versionRowNumbers(ctx context.Context, q querier, versionID int64) ([]int, error) {
	rows, err := q.Query(ctx, `select number from case_version_rows where version_id = $1 order by position`, versionID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil || len(out) > 0 {
		return out, err
	}
	var set []api.DataRow
	err = q.QueryRow(ctx, `select d.rows from case_versions v join data_sets d on d.id = v.data_set_id where v.id = $1`, versionID).Scan(&set)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	for _, r := range set {
		out = append(out, r.Number)
	}
	return out, nil
}

// addReportedRows adds to the item of a CI run a result for each row that it
// does not have yet and that wanted says is in the run: another shard of the
// same job reported a row that the first report did not.
func addReportedRows(ctx context.Context, tx pgx.Tx, projectID, itemID, caseID, versionID int64, wanted func(int) bool) error {
	rows, err := tx.Query(ctx, `select row_number from run_results where run_item_id = $1`, itemID)
	if err != nil {
		return err
	}
	have, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil || slices.Contains(have, 0) {
		return err // a case with no data rows has one result
	}
	numbers, err := versionRowNumbers(ctx, tx, versionID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(numbers, func(n int) bool { return wanted(n) && !slices.Contains(have, n) }) {
		return nil
	}
	content, err := loadContent(ctx, tx, versionID)
	if err != nil {
		return err
	}
	var folderID *int64
	if err := tx.QueryRow(ctx, `select folder_id from test_cases where id = $1`, caseID).Scan(&folderID); err != nil {
		return err
	}
	_, all, err := runCopy(ctx, tx, projectID, folderID, versionID, nil, content, nil)
	if err != nil {
		return err
	}
	for i, row := range all {
		if !wanted(row.Number) || slices.Contains(have, row.Number) {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into run_results (run_item_id, row_position, row_number, row_key, row_values) values ($1, $2, $3, $4, $5)`,
			itemID, i, row.Number, row.RowKey, row.Values); err != nil {
			return err
		}
	}
	return nil
}

// partlyCases gives the first 200 automated cases (by number) that have data
// rows with no test, with their rows.
func partlyCases(ctx context.Context, q querier, projectID int64) ([]api.PartlyCase, error) {
	rows, err := q.Query(ctx, `
		select c.id, c.number, v.title from test_cases c join case_versions v on v.id = c.current_version_id
		where c.project_id = $1 and c.archived_at is null and c.review_state = 'accepted' and c.automation = 'automated' and c.untested_rows > 0
		order by c.number limit 200`, projectID)
	if err != nil {
		return nil, err
	}
	type one struct {
		ID     int64
		Number int
		Title  string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[one])
	if err != nil {
		return nil, err
	}
	out := []api.PartlyCase{}
	for _, c := range list {
		tests, err := loadCaseTests(ctx, q, c.ID)
		if err != nil {
			return nil, err
		}
		numbers, err := caseRows(ctx, q, c.ID)
		if err != nil {
			return nil, err
		}
		cover := coverOf(coversOf(tests))
		pc := api.PartlyCase{Number: c.Number, Title: c.Title, Tested: []int{}, Untested: cover.untested(numbers)}
		for _, n := range numbers {
			if cover.covers(n) {
				pc.Tested = append(pc.Tested, n)
			}
		}
		out = append(out, pc)
	}
	return out, nil
}

// maxClashingCases is how many cases with a clash the Automation page lists.
const maxClashingCases = 200

// rowClashes gives the data rows that more than one test covers (owner
// decision of 2026-12-23: one row, one test). The rows with the same tests
// are one group. A case with no data rows is one place: two tests with the
// tag of the case are a clash with no row numbers. rows are the numbers of
// the rows of the case, in their order.
//
// These tests do not count: a test that is gone, a test that computes its row
// before a report named it, and a test that only a report links while testgem
// did not read its code. The last one can be a test that moved: its old place
// is still in the case until the next sync.
func rowClashes(tests []caseTest, rows []int) []api.RowClash {
	type live struct {
		test caseTest
		all  bool
		rows []int
	}
	counts := []live{}
	for _, t := range tests {
		if t.Cover.Gone || (t.FoundBy == "report" && !t.Read) {
			continue
		}
		own := t.Cover.rows()
		counts = append(counts, live{test: t, all: own == nil, rows: own})
	}
	out := []api.RowClash{}
	groups := map[string]int{} // the IDs of the tests: the place in out
	add := func(row int, covers func(live) bool) {
		names := []api.ClashTest{}
		key := ""
		for _, l := range counts {
			if covers(l) {
				names = append(names, api.ClashTest{ID: l.test.ID, File: l.test.File, Line: l.test.Line, Title: l.test.Title})
				key += strconv.FormatInt(l.test.ID, 10) + ","
			}
		}
		if len(names) < 2 {
			return
		}
		at, ok := groups[key]
		if !ok {
			at = len(out)
			groups[key] = at
			out = append(out, api.RowClash{Rows: []int{}, Tests: names})
		}
		if row > 0 {
			out[at].Rows = append(out[at].Rows, row)
		}
	}
	if len(rows) == 0 {
		add(0, func(l live) bool { return l.all })
		return out
	}
	for _, n := range rows {
		add(n, func(l live) bool { return l.all || slices.Contains(l.rows, n) })
	}
	return out
}

// clashingCases gives the automated cases with a data row that more than one
// test covers: how many there are, and the first ones by number.
func clashingCases(ctx context.Context, q querier, projectID int64) (int, []api.ClashingCase, error) {
	const inPage = `c.project_id = $1 and c.archived_at is null and c.review_state = 'accepted' and c.automation = 'automated'`
	// Only a case with two tests or more can have a clash.
	const several = `c.id in (select case_id from case_tests where project_id = $1 and code_compare <> 'gone' group by case_id having count(*) > 1)`
	rows, err := q.Query(ctx, `
		select c.id, c.number, v.title from test_cases c join case_versions v on v.id = c.current_version_id
		where `+inPage+` and `+several+` order by c.number`, projectID)
	if err != nil {
		return 0, nil, err
	}
	type one struct {
		ID     int64
		Number int
		Title  string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[one])
	if err != nil || len(list) == 0 {
		return 0, []api.ClashingCase{}, err
	}
	if rows, err = q.Query(ctx, `select `+caseTestCols+` from case_tests where project_id = $1 order by case_id, file, line, id`, projectID); err != nil {
		return 0, nil, err
	}
	all, err := scanCaseTests(rows)
	if err != nil {
		return 0, nil, err
	}
	byCase := map[int64][]caseTest{}
	for _, t := range all {
		byCase[t.CaseID] = append(byCase[t.CaseID], t)
	}
	n, out := 0, []api.ClashingCase{}
	for _, c := range list {
		numbers, err := caseRows(ctx, q, c.ID)
		if err != nil {
			return 0, nil, err
		}
		clashes := rowClashes(byCase[c.ID], numbers)
		if len(clashes) == 0 {
			continue
		}
		if n++; len(out) < maxClashingCases {
			out = append(out, api.ClashingCase{Number: c.Number, Title: c.Title, Clashes: clashes})
		}
	}
	return n, out, nil
}
