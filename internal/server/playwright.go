package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// A Playwright test points to its case with a tag like @CHK-TC128. For a case
// with data rows, @CHK-TC128:2 points to data row 2. The old form @CHK-128
// still works, and the letter case does not count (@chk-tc128): a tag that
// does not match would lose its results with no word. A tag starts the text or
// comes after a character that is not a letter, a digit or "_" (a space, a
// quote, a bracket), so an email address such as qa@shop-2.test is no tag.
var caseTagRe = regexp.MustCompile(`(?i)(?:^|[^A-Z0-9_])@([A-Z][A-Z0-9]{1,5})-(?:TC)?(\d+)(?::(\d+))?\b`)

// caseNumbers finds the cases of this project that a test points to, in its
// tags and in its title. An old project key works too. The value is the data
// rows (1-based) that the tags name, or one 0 when the test is for the whole
// case. One test can name more than one row of a case.
func caseNumbers(t api.PlaywrightTest, keys []string) map[int][]int {
	out := map[int][]int{}
	for _, text := range append(slices.Clone(t.Tags), t.Title) {
		for _, m := range caseTagRe.FindAllStringSubmatch(text, -1) {
			n, err := strconv.Atoi(m[2])
			if err != nil || !slices.Contains(keys, strings.ToUpper(m[1])) {
				continue
			}
			row, _ := strconv.Atoi(m[3])
			if _, ok := out[n]; !ok {
				out[n] = []int{}
			}
			// The same tag can be in the tags and in the title.
			if row > 0 && !slices.Contains(out[n], row) {
				out[n] = append(out[n], row)
			}
		}
	}
	for n, rows := range out {
		if len(rows) == 0 {
			out[n] = []int{0}
		}
	}
	return out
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
			row   int // data row (1-based), or 0 for the whole case
		}
		byCase := map[int][]hit{}
		unlinked := []api.PlaywrightTest{}
		isUnlinked := map[int]bool{} // by place in the report: a test goes in the list one time
		for i, t := range in.Tests {
			nums := caseNumbers(t, keys)
			if len(nums) == 0 {
				unlinked = append(unlinked, t)
				isUnlinked[i] = true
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
					if !isUnlinked[h.index] { // the tag names a case that is not there
						unlinked = append(unlinked, h.test)
						isUnlinked[h.index] = true
					}
				}
				continue
			}
			if err != nil {
				return err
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
					code_hash = case when code_file = $2 then code_hash else '' end
				where id = $1`, caseID, first.File, first.Line, lastTitle(first.Title), codeKind(first.File)); err != nil {
				return err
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
					_, err = tx.Exec(ctx, `insert into run_results (run_item_id, row_position, row_key, row_values) values ($1, $2, $3, $4)`,
						itemID, i, row.RowKey, row.Values)
				}
			}
			if err != nil {
				return err
			}

			type result struct {
				ID     int64
				Pos    int
				Before []api.PlaywrightTest
			}
			rrows, err := tx.Query(ctx, `select id, row_position, tests from run_results where run_item_id = $1 order by row_position`, itemID)
			if err != nil {
				return err
			}
			results, err := pgx.CollectRows(rrows, pgx.RowToStructByPos[result])
			if err != nil {
				return err
			}
			for _, res := range results {
				// A test with a row number (@KEY-TCn:2) reports for that row.
				// A test with no row number, or with a row that the case does
				// not have, reports for each row.
				fresh := []api.PlaywrightTest{}
				seen := map[int]bool{}
				for _, h := range hits {
					if (h.row == 0 || h.row > len(results) || h.row-1 == res.Pos) && !seen[h.index] {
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
			// "128" is the case (its first row). "128:2" is data row 2.
			out.Results[strconv.Itoa(n)] = results[0].ID
			for _, res := range results {
				out.Results[fmt.Sprintf("%d:%d", n, res.Pos+1)] = res.ID
			}
			out.Linked++
		}

		batch := &pgx.Batch{}
		// The old row of the same test in the same browser goes first, for a
		// job that runs again. The rows of other browsers and shards stay.
		for _, t := range unlinked {
			batch.Queue(`delete from run_unlinked where run_id = $1 and title = $2 and file = $3 and browser = $4`, runID, t.Title, t.File, t.Browser)
		}
		for _, t := range unlinked {
			batch.Queue(`insert into run_unlinked (run_id, title, file, line, status, duration_ms, error, browser) values ($1, $2, $3, $4, $5, $6, $7, $8)`,
				runID, t.Title, t.File, t.Line, t.Status, t.DurationMS, t.Error, t.Browser)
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
		rows, err := s.pool.Query(ctx, `select distinct title, file, line, status from run_unlinked where run_id = $1 order by file, line, title`, id)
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
