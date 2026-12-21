package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// caseNumbers finds the cases of this project that a test points to, in its
// tags and in its title (see caseTagRe): @CHK-TC128 for the case, @CHK-TC128-2
// for its data row with the number 2. An old key of the project works too,
// and the letter case does not count. The value is the numbers of the data
// rows that the tags name, or one 0 when the test is for the whole case. One
// test can name more than one row of a case. A row tag wins over the tag of
// the whole case: a test with @CHK-TC128 and @CHK-TC128-2 is for row 2 (a
// Gherkin scenario gets the tags of its outline and of its Examples).
//
// old gives each tag in a form that testgem does not read any more
// (@CHK-128, @CHK-TC128:2). Such a tag links nothing: a guess could put the
// result on the wrong row.
func caseNumbers(t api.PlaywrightTest, keys []string) (cases map[int][]int, old []caseTagHit) {
	cases = map[int][]int{}
	old = []caseTagHit{}
	for _, text := range append(slices.Clone(t.Tags), t.Title) {
		for _, h := range findCaseTags(text, keys) {
			if h.Old {
				if !slices.Contains(old, h) {
					old = append(old, h)
				}
				continue
			}
			if _, ok := cases[h.Number]; !ok {
				cases[h.Number] = []int{}
			}
			// The same tag can be in the tags and in the title.
			if h.Row > 0 && !slices.Contains(cases[h.Number], h.Row) {
				cases[h.Number] = append(cases[h.Number], h.Row)
			}
		}
	}
	for n, rows := range cases {
		if len(rows) == 0 {
			cases[n] = []int{0}
		}
	}
	return cases, old
}

// pickReported gives the test of a case that the report links: a test in the
// file that the case has now, else the first by file and line.
func pickReported(tests []api.PlaywrightTest, curFile string) api.PlaywrightTest {
	tests = slices.Clone(tests)
	slices.SortStableFunc(tests, func(a, b api.PlaywrightTest) int {
		if a.File != b.File {
			return strings.Compare(a.File, b.File)
		}
		return a.Line - b.Line
	})
	for _, t := range tests {
		if t.File == curFile {
			return t
		}
	}
	return tests[0]
}

// sameTest says if two entries are the same Playwright test in the same
// browser. A CI job that runs again reports the same tests again.
func sameTest(a, b api.PlaywrightTest) bool {
	return a.File == b.File && a.Title == b.Title && a.Browser == b.Browser
}

// worst gives the one result of all Playwright tests of a case.
func worst(tests []api.PlaywrightTest) (status string, flaky bool) {
	status = "skipped"
	for _, t := range tests {
		switch t.Status {
		case "failed":
			status = "failed"
		case "flaky":
			flaky = true
			if status != "failed" {
				status = "passed"
			}
		case "passed":
			if status != "failed" {
				status = "passed"
			}
		}
	}
	return status, flaky
}

func cleanTests(in []api.PlaywrightTest) []api.PlaywrightTest {
	for i := range in {
		t := &in[i]
		switch t.Status {
		case "passed", "skipped", "flaky":
		default: // failed, timedOut, interrupted
			t.Status = "failed"
		}
		if len(t.Error) > 8000 {
			t.Error = cutBytes(t.Error, 8000) + "\n… (cut)"
		}
		if t.Tags == nil {
			t.Tags = []string{}
		}
	}
	return in
}

// receivePlaywright takes the report of one Playwright process. All shards of
// one CI job go in one run. When the last shard reports, the run closes and
// testgem judges it by its pass rule.
func (s *Server) receivePlaywright(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.PlaywrightReport
	// A big test suite with many failures makes a big report.
	if !readJSONLimit(w, r, &in, 128<<20) {
		return
	}
	in.RunKey = strings.TrimSpace(in.RunKey)
	if in.RunKey == "" {
		writeFieldError(w, "run_key", "The report has no run key.")
		return
	}
	if in.ShardTotal < 1 {
		in.ShardTotal = 1
	}
	if in.Shard < 1 || in.Shard > in.ShardTotal {
		in.Shard = 1
	}
	in.Tests = cleanTests(in.Tests)
	keys := append([]string{p.Key}, p.OldKeys...)

	out := api.PlaywrightReceipt{Keys: keys}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// The lock makes the shards of one job wait for each other.
		if _, err := tx.Exec(ctx, `select 1 from projects where id = $1 for update`, p.ID); err != nil {
			return err
		}

		// Find the run of this CI job, or start it.
		var runID int64
		var wasClosed bool // the CI job runs again after its run closed
		err := tx.QueryRow(ctx, `select id, number, status = 'closed' from runs where project_id = $1 and ci_key = $2`, p.ID, in.RunKey).Scan(&runID, &out.Run, &wasClosed)
		if errors.Is(err, pgx.ErrNoRows) {
			runID, out.Run, err = startCIRun(ctx, tx, p.ID, currentUser(r).ID, in)
		}
		if err != nil {
			return err
		}

		// Group the tests by case.
		type hit struct {
			test  api.PlaywrightTest
			index int // place of the test in the report
			row   int // the number of the data row, or 0 for the whole case
		}
		byCase := map[int][]hit{}
		// The tests with no case. A test goes in the list one time; the
		// reasons of its tags (an old form, a row that is not there) add up.
		type unlinkedTest struct {
			test    api.PlaywrightTest
			reasons []string
		}
		unlinked := []unlinkedTest{}
		unlinkedAt := map[int]int{} // place in the report -> place in unlinked
		addUnlinked := func(i int, reason string) {
			at, ok := unlinkedAt[i]
			if !ok {
				at = len(unlinked)
				unlinkedAt[i] = at
				unlinked = append(unlinked, unlinkedTest{test: in.Tests[i], reasons: []string{}})
			}
			if reason != "" && !slices.Contains(unlinked[at].reasons, reason) {
				unlinked[at].reasons = append(unlinked[at].reasons, reason)
			}
		}
		// The rows of the cases now, for the reason of an old row tag: it
		// names the row at a place, and the new tag needs its number.
		var rowNumbers map[int][]int
		for i, t := range in.Tests {
			nums, old := caseNumbers(t, keys)
			if len(nums) == 0 {
				addUnlinked(i, "")
			}
			for _, h := range old {
				if rowNumbers == nil {
					if rowNumbers, err = currentRowNumbers(ctx, tx, p.ID); err != nil {
						return err
					}
				}
				addUnlinked(i, oldTagReason(p.Key, h, rowNumbers[h.Number], true))
			}
			for n, rows := range nums {
				for _, row := range rows {
					byCase[n] = append(byCase[n], hit{t, i, row})
				}
			}
		}
		numbers := make([]int, 0, len(byCase))
		for n := range byCase {
			numbers = append(numbers, n)
		}
		slices.Sort(numbers)

		var pos int
		if err := tx.QueryRow(ctx, `select coalesce(max(position) + 1, 0) from run_items where run_id = $1`, runID).Scan(&pos); err != nil {
			return err
		}
		out.Results = map[string]int64{}
		for _, n := range numbers {
			hits := byCase[n]
			var caseID, versionID int64
			var draft bool
			err := tx.QueryRow(ctx, `
				select id, current_version_id, review_state = 'draft' from test_cases
				where project_id = $1 and number = $2 and archived_at is null`,
				p.ID, n).Scan(&caseID, &versionID, &draft)
			if err == nil && draft {
				// An AI draft is not in a run until a person accepts it. The
				// tag is ignored: no result, and the draft stays as it is.
				// The test is also not "a test with no case", or the AI
				// drafts a second case for it. The first report after the
				// accept counts the test.
				continue
			}
			if errors.Is(err, pgx.ErrNoRows) {
				for _, h := range hits {
					addUnlinked(h.index, "") // the tag names a case that is not there
				}
				continue
			}
			if err != nil {
				return err
			}
			// A tag for a row that the case does not have reports for no row:
			// the result of another row would be a false pass or fail. Such a
			// test does not link the case either. The rows are the ones of the
			// case in this run, or, when the case is not in the run yet, the
			// rows that it gets (its rows now).
			if slices.ContainsFunc(hits, func(h hit) bool { return h.row > 0 }) {
				var avail []int
				rr, err := tx.Query(ctx, `
					select r.row_number from run_results r join run_items i on i.id = r.run_item_id
					where i.run_id = $1 and i.case_id = $2`, runID, caseID)
				if err != nil {
					return err
				}
				var inRun bool
				var num int
				if _, err := pgx.ForEachRow(rr, []any{&num}, func() error {
					inRun = true
					avail = append(avail, num)
					return nil
				}); err != nil {
					return err
				}
				if !inRun {
					if rowNumbers == nil {
						if rowNumbers, err = currentRowNumbers(ctx, tx, p.ID); err != nil {
							return err
						}
					}
					avail = rowNumbers[n]
				}
				kept := []hit{}
				for _, h := range hits {
					if h.row > 0 && !slices.Contains(avail, h.row) {
						addUnlinked(h.index, missingRowReason(p.Key, n, h.row))
						continue
					}
					kept = append(kept, h)
				}
				if len(kept) == 0 {
					continue
				}
				hits = kept
			}
			// The case has a Playwright test now. Remember where the test is.
			// The order is the one of the code sync, so that the two do not
			// change the link back and forth: the file that the case has now,
			// then by file and line.
			var curFile string
			if err := tx.QueryRow(ctx, `select code_file from test_cases where id = $1`, caseID).Scan(&curFile); err != nil {
				return err
			}
			reported := make([]api.PlaywrightTest, len(hits))
			for i, h := range hits {
				reported[i] = h.test
			}
			first := pickReported(reported, curFile)
			if _, err := tx.Exec(ctx, `
				update test_cases set automation = 'automated', code_file = $2, code_line = $3, code_title = $4, code_kind = $5,
					-- A test in another file is another test: compare from new.
					sync_state = case when code_file = $2 then sync_state else 'in_sync' end,
					code_compare = case when code_file = $2 then code_compare else '' end,
					code_steps = case when code_file = $2 then code_steps else '[]' end,
					code_background = case when code_file = $2 then code_background else '[]' end,
					code_hash = case when code_file = $2 then code_hash else '' end,
					-- The code, the warning and the issue were for the test of the old file.
					-- The approved copy stays: a test that moves keeps it.
					code_text = case when code_file = $2 then code_text else '' end,
					review_pair = case when code_file = $2 then review_pair else '' end,
					code_findings = case when code_file = $2 then code_findings else '[]' end,
					code_note = case when code_file = $2 then code_note else '' end,
					code_issue_url = case when code_file = $2 then code_issue_url else '' end
				where id = $1`, caseID, first.File, first.Line, lastTitle(first.Title), codeKind(first.File)); err != nil {
				return err
			}
			if curFile != "" && curFile != first.File {
				if _, err := tx.Exec(ctx, `
					update ai_suggestions set status = 'rejected', decided_at = now(), why = why || ' (Dropped: a report linked the case to a test in another file.)'
					where project_id = $1 and status = 'pending' and payload->>'type' = 'review' and (payload->>'case_number')::int = $2`,
					p.ID, n); err != nil {
					return err
				}
			}

			var itemID int64
			err = tx.QueryRow(ctx, `select id from run_items where run_id = $1 and case_id = $2`, runID, caseID).Scan(&itemID)
			if errors.Is(err, pgx.ErrNoRows) {
				// One result for each data row of the case, as in a manual run.
				var rows []api.DataRow
				if itemID, rows, err = addRunItem(ctx, tx, p.ID, runID, caseID, versionID, "automated", pos, nil, nil); err != nil {
					return err
				}
				pos++
				if len(rows) == 0 {
					_, err = tx.Exec(ctx, `insert into run_results (run_item_id) values ($1)`, itemID)
				}
				for i, row := range rows {
					if err != nil {
						break
					}
					_, err = tx.Exec(ctx, `insert into run_results (run_item_id, row_position, row_number, row_key, row_values) values ($1, $2, $3, $4, $5)`,
						itemID, i, row.Number, row.RowKey, row.Values)
				}
			}
			if err != nil {
				return err
			}

			type result struct {
				ID     int64
				Pos    int
				Number int // of the data row, 0 for a case with no rows
				Before []api.PlaywrightTest
			}
			rrows, err := tx.Query(ctx, `select id, row_position, row_number, tests from run_results where run_item_id = $1 order by row_position`, itemID)
			if err != nil {
				return err
			}
			results, err := pgx.CollectRows(rrows, pgx.RowToStructByPos[result])
			if err != nil {
				return err
			}
			for _, res := range results {
				// A test with a row tag (@KEY-TCn-2) reports for the row with
				// that number. A test with the tag of the case reports for
				// each row.
				fresh := []api.PlaywrightTest{}
				seen := map[int]bool{}
				for _, h := range hits {
					if (h.row == 0 || (res.Number > 0 && h.row == res.Number)) && !seen[h.index] {
						fresh = append(fresh, h.test)
						seen[h.index] = true
					}
				}
				if len(fresh) == 0 {
					continue
				}
				// A CI job that runs again sends the same run key. The new
				// result of a test replaces its old one. The results of the
				// other tests (other shards, other browsers) stay.
				all := []api.PlaywrightTest{}
				for _, old := range res.Before {
					if !slices.ContainsFunc(fresh, func(t api.PlaywrightTest) bool { return sameTest(old, t) }) {
						all = append(all, old)
					}
				}
				all = append(all, fresh...)
				status, flaky := worst(all)
				var ms int
				for _, t := range all {
					ms += t.DurationMS
				}
				// A failure label and a linked issue belong to one failure.
				if _, err := tx.Exec(ctx, `
					update run_results set status = $2, flaky = $3, tests = $4, duration_ms = $5, source = 'playwright',
						executed_by = $6, executed_at = now(),
						failure_label = case when $2 = 'failed' then failure_label end,
						issue_url = case when $2 = 'failed' then issue_url else '' end
					where id = $1`, res.ID, status, flaky, all, ms, currentUser(r).ID); err != nil {
					return err
				}
			}
			// "128" is the case (its first row). "128-2" is the data row
			// with the number 2.
			out.Results[strconv.Itoa(n)] = results[0].ID
			for _, res := range results {
				if res.Number > 0 {
					out.Results[fmt.Sprintf("%d-%d", n, res.Number)] = res.ID
				}
			}
			out.Linked++
		}

		batch := &pgx.Batch{}
		// The old row of the same test in the same browser goes first, for a
		// job that runs again. The rows of other browsers and shards stay.
		for _, u := range unlinked {
			t := u.test
			batch.Queue(`delete from run_unlinked where run_id = $1 and title = $2 and file = $3 and browser = $4`, runID, t.Title, t.File, t.Browser)
		}
		for _, u := range unlinked {
			t := u.test
			batch.Queue(`insert into run_unlinked (run_id, title, file, line, status, duration_ms, error, browser, reason) values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				runID, t.Title, t.File, t.Line, t.Status, t.DurationMS, t.Error, t.Browser, strings.Join(u.reasons, " "))
		}
		out.Unlinked = len(unlinked)
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}

		// Note the shard. When all shards are in, close and judge the run.
		var total int
		var shards []int
		if err := tx.QueryRow(ctx, `select shard_total, shards_done from runs where id = $1 for update`, runID).Scan(&total, &shards); err != nil {
			return err
		}
		total = max(total, in.ShardTotal)
		if !slices.Contains(shards, in.Shard) {
			shards = append(shards, in.Shard)
			slices.Sort(shards)
		}
		if _, err := tx.Exec(ctx, `update runs set shard_total = $2, shards_done = $3 where id = $1`, runID, total, shards); err != nil {
			return err
		}
		if len(shards) >= total {
			met, err := ruleMet(ctx, tx, runID)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update runs set status = 'closed', rule_met = $2, closed_at = now() where id = $1`, runID, met); err != nil {
				return err
			}
			if wasClosed {
				// The AI wrote its summary and its label proposals for the
				// results of the first try. They are out of date. The AI
				// looks again when failures are left (afterRunClosed).
				if _, err := tx.Exec(ctx, `update runs set ai_summary = '' where id = $1`, runID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					update ai_suggestions set status = 'rejected', decided_at = now(),
						why = why || ' (Dropped: the CI job ran again. The AI checks the new results.)'
					where project_id = $1 and status = 'pending' and payload->>'type' = 'label' and (payload->>'run_number')::int = $2`,
					p.ID, out.Run); err != nil {
					return err
				}
			}
			out.Closed = true
		}
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if out.Closed {
		s.afterRunClosed(r.Context(), p.ID, out.Run)
		s.draftUnlinked(r.Context(), p.ID, out.Run)
	}
	writeJSON(w, http.StatusOK, out)
}

func startCIRun(ctx context.Context, tx pgx.Tx, projectID, userID int64, in api.PlaywrightReport) (id int64, number int, err error) {
	// The reporter names the run type. A name that testgem does not know
	// gives a run with no type and the rule "every case passes".
	var typeID *int64
	typeName, rule, share, failHigh := "", "all_pass", 98, false
	if name := strings.TrimSpace(in.RunType); name != "" {
		err = tx.QueryRow(ctx, `
			select id, name, pass_rule, pass_share, fail_on_high from run_types
			where project_id = $1 and lower(name) = lower($2) and deleted_at is null`, projectID, name).
			Scan(&typeID, &typeName, &rule, &share, &failHigh)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, err
		}
	} else if branch := strings.TrimSpace(in.Branch); branch != "" {
		// A report with no run type name gets the run type of its branch, when
		// exactly one run type that CI starts has that branch. With two, testgem
		// cannot choose, and the run has no type.
		err = tx.QueryRow(ctx, `
			select id, name, pass_rule, pass_share, fail_on_high from run_types t
			where project_id = $1 and deleted_at is null and started_by <> 'person' and branch = $2
			  and (select count(*) from run_types x where x.project_id = $1 and x.deleted_at is null
			       and x.started_by <> 'person' and x.branch = $2) = 1`, projectID, branch).
			Scan(&typeID, &typeName, &rule, &share, &failHigh)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, err
		}
	}
	short := cutBytes(in.Commit, 7)
	build := strings.Trim(in.Branch+" @ "+short, " @")
	name := strings.TrimSpace(in.RunName)
	if name == "" {
		name = "Playwright"
		if typeName != "" {
			name = typeName
		}
		if in.Branch != "" {
			name += " · " + in.Branch
		}
	}
	if err = tx.QueryRow(ctx, `update projects set next_run_number = next_run_number + 1 where id = $1 returning next_run_number - 1`,
		projectID).Scan(&number); err != nil {
		return 0, 0, err
	}
	err = tx.QueryRow(ctx, `
		insert into runs (project_id, number, name, run_type_id, type_name, pass_rule, pass_share, fail_on_high,
			environment, build, source, started_by, ci_key, branch, commit_sha, shard_total)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'ci', $11, $12, $13, $14, $15) returning id`,
		projectID, number, name, typeID, typeName, rule, share, failHigh,
		in.Environment, build, userID, in.RunKey, in.Branch, in.Commit, in.ShardTotal).Scan(&id)
	return id, number, err
}

// getAutomation gives the Playwright view of the project: how many cases have
// a test, and which tests of the last CI run have no case.
func (s *Server) getAutomation(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := api.Automation{Unlinked: []api.UnlinkedTest{}, AutoQuarantine: p.AutoQuarantine}
	if err := s.pool.QueryRow(ctx, `
		select count(*) filter (where automation = 'automated'), count(*) filter (where automation = 'manual')
		from test_cases where project_id = $1 and archived_at is null and review_state = 'accepted'`,
		p.ID).Scan(&out.Automated, &out.Manual); err != nil {
		fail(w, r, err)
		return
	}
	if err := s.pool.QueryRow(ctx, `select count(*) from test_cases c where c.project_id = $1 and c.archived_at is null and `+flakyCase,
		p.ID).Scan(&out.Flaky); err != nil {
		fail(w, r, err)
		return
	}
	var err error
	if out.Quarantined, err = s.quarantined(ctx, p.ID); err != nil {
		fail(w, r, err)
		return
	}
	if out.Pipelines, err = s.pipelines(ctx, p.ID); err != nil {
		fail(w, r, err)
		return
	}
	id, last, err := scanRun(s.pool.QueryRow(ctx, runSelect+`
		where r.id = (select id from runs where project_id = $1 and source = 'ci' order by number desc limit 1)`+runGroup, p.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(w, r, err)
		return
	}
	if err == nil {
		out.LastRun = &last
		rows, err := s.pool.Query(ctx, `select distinct title, file, line, status, reason from run_unlinked where run_id = $1 order by file, line, title`, id)
		if err != nil {
			fail(w, r, err)
			return
		}
		if out.Unlinked, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.UnlinkedTest]); err != nil {
			fail(w, r, fmt.Errorf("unlinked tests: %w", err))
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}
