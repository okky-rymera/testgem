package server

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// getOverview gives the home page of a project: the newest run of each type,
// what needs attention, and the pass rate of the last runs.
func (s *Server) getOverview(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := api.Overview{LatestByType: []api.RunSummary{}, Attention: []api.Attention{}, Trend: []api.TrendPoint{}}
	var err error
	if out.Setup, err = s.setupSteps(ctx, p); err != nil {
		fail(w, r, err)
		return
	}
	if err := s.pool.QueryRow(ctx, `select p.setup_hidden, p.week_summary, p.week_summary_at, `+summaryWaiting+` from projects p where p.id = $1`,
		p.ID).Scan(&out.SetupHidden, &out.WeekSummary, &out.WeekSummaryAt, &out.WeekSummaryWaiting); err != nil {
		fail(w, r, err)
		return
	}

	var automated int
	if err := s.pool.QueryRow(ctx, `
		select count(*), count(*) filter (where automation = 'automated'), count(*) filter (where created_at > now() - interval '7 days')
		from test_cases where project_id = $1 and archived_at is null and review_state = 'accepted'`,
		p.ID).Scan(&out.Cases, &automated, &out.NewThisWeek); err != nil {
		fail(w, r, err)
		return
	}
	if err := s.pool.QueryRow(ctx, `select count(*)`+manualCases+` and `+rated+` and c.automation_rating = 'ready'`, p.ID).Scan(&out.ReadyToAutomate); err != nil {
		fail(w, r, err)
		return
	}
	if out.Cases > 0 {
		out.AutomatedPct = int(math.Round(float64(automated) * 100 / float64(out.Cases)))
	}

	rows, err := s.pool.Query(ctx, runSelect+`
		where r.project_id = $1 and r.number in (
		        -- The last run of each run type.
		        select max(number) from runs where project_id = $1 group by coalesce(type_name, ''))`+runGroup+` order by r.number desc`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	if out.LatestByType, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RunSummary, error) {
		_, x, err := scanRun(row)
		return x, err
	}); err != nil {
		fail(w, r, err)
		return
	}

	add := func(n int, title, text, link string) {
		if n > 0 {
			out.Attention = append(out.Attention, api.Attention{Count: n, Title: title, Text: text, Link: link})
		}
	}

	// Failures of the newest closed runs that are product bugs or have no label yet.
	var bugs, unlabelled int
	if err := s.pool.QueryRow(ctx, `
		select count(*) filter (where rr.failure_label = 'product_bug'), count(*) filter (where rr.failure_label is null)
		from run_results rr join run_items i on i.id = rr.run_item_id
		where rr.status = 'failed' and i.run_id in (
			-- The last closed run of each run type.
			select id from runs where project_id = $1 and number in (
				select max(number) from runs where project_id = $1 and status = 'closed' group by coalesce(type_name, '')))`, p.ID).Scan(&bugs, &unlabelled); err != nil {
		fail(w, r, err)
		return
	}
	add(bugs, plural(bugs, "Product bug fails", "Product bugs fail")+" in the latest runs", "A person or the AI gave these failures the label \"Product bug\".", "/runs")
	add(unlabelled, plural(unlabelled, "Failure", "Failures")+" with no cause yet", "Open the run and choose a cause, or wait for the AI labels.", "/runs")

	var waiting int
	kinds := []string{}
	rows, err = s.pool.Query(ctx, `select kind, count(*) from ai_suggestions where project_id = $1 and status = 'pending' group by kind order by 2 desc`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	var kind string
	var n int
	names := map[string]string{"draft": "case drafts", "gap": "coverage gaps", "stale": "story changes", "label": "failure labels", "dup": "duplicates", "drift": "code drift"}
	if _, err := pgx.ForEachRow(rows, []any{&kind, &n}, func() error {
		waiting += n
		kinds = append(kinds, fmt.Sprintf("%d %s", n, names[kind]))
		return nil
	}); err != nil {
		fail(w, r, err)
		return
	}
	add(waiting, plural(waiting, "AI suggestion waits", "AI suggestions wait")+" for review", strings.Join(kinds, " · "), "/inbox")

	var drifted int
	if err := s.pool.QueryRow(ctx, `select count(*) from test_cases where project_id = $1 and sync_state = 'drifted' and archived_at is null`, p.ID).Scan(&drifted); err != nil {
		fail(w, r, err)
		return
	}
	add(drifted, plural(drifted, "Case drifted", "Cases drifted")+" from code", "The test code changed, the case did not.", "/search?status=drifted")

	work, err := codeMapWorkCounts(ctx, s.pool, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	n, text := codeMapAttention(work)
	add(n, "The code map needs an update", text, "/help/code-map")

	// Manual cases with no result in the open runs, by tester.
	rows, err = s.pool.Query(ctx, `
		select coalesce(u.name, 'Unassigned'), count(*) from run_items i join runs x on x.id = i.run_id
		left join users u on u.id = i.assignee_id
		where x.project_id = $1 and x.status = 'open' and `+itemStatus+` = 'untested'
		group by 1 order by 2 desc`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	var left int
	who := []string{}
	var name string
	if _, err := pgx.ForEachRow(rows, []any{&name, &n}, func() error {
		left += n
		who = append(who, fmt.Sprintf("%s %d", name, n))
		return nil
	}); err != nil {
		fail(w, r, err)
		return
	}
	add(left, plural(left, "Case", "Cases")+" left in the open runs", strings.Join(who, ", "), "/runs")

	rows, err = s.pool.Query(ctx, runSelect+`
		where r.id in (select id from runs where project_id = $1 and status = 'closed' order by number desc limit 14)`+runGroup+` order by r.number`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	if out.Trend, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.TrendPoint, error) {
		_, x, err := scanRun(row)
		return trendPoint(x), err
	}); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// undoVersion undoes the AI change that made this version of the case. It is
// the "Undo this change" of the case history.
func (s *Server) undoVersion(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	version, _ := pathInt(r, "version")
	var id int64
	err := s.pool.QueryRow(r.Context(), `
		select id from ai_suggestions where project_id = $1 and status in ('accepted', 'auto_accepted')
		  and payload->>'type' = 'update' and (payload->>'case_number')::int = $2 and (result->>'to_version')::int = $3`,
		p.ID, number, version).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "This version has no AI change to undo. Use \"Restore this version\" on an older version.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if s.refuseTester(w, r, id) {
		return
	}
	if err := s.decide(r.Context(), p.ID, id, &currentUser(r).ID, "undo", nil); err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) listSharedVersions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select v.version, v.id = x.current_version_id, u.id, u.name, v.author_kind = 'ai', v.summary, jsonb_array_length(v.steps), v.created_at
		from shared_steps x join shared_step_versions v on v.shared_step_id = x.id left join users u on u.id = v.author_id
		where x.project_id = $1 and x.number = $2 order by v.version desc`, currentProject(r).ID, caseNumber(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.SharedVersion, error) {
		var v api.SharedVersion
		var uid *int64
		var uname *string
		err := row.Scan(&v.Version, &v.Current, &uid, &uname, &v.ByAI, &v.Summary, &v.StepCount, &v.CreatedAt)
		if uid != nil {
			v.Author = &api.UserRef{ID: *uid, Name: *uname}
		}
		return v, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// listCaseSharedChanges lists the new versions of shared steps that changed a
// case. A shared step version counts when the version of the case at that time
// used the shared step. The first version of a shared step changed no case, and
// neither did a version with the same title, steps and parameters as the one
// before (for example a new owner only).
func (s *Server) listCaseSharedChanges(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	var caseID int64
	err := s.pool.QueryRow(ctx, `select id from test_cases where project_id = $1 and number = $2`, p.ID, caseNumber(r)).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such test case.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	rows, err := s.pool.Query(ctx, `
		select x.number, sv.version, sv.title, sv.steps, sv.params, sv.author_kind = 'ai', u.id, u.name, sv.summary, sv.created_at,
		       pv.title, pv.steps, pv.params, x.archived_at is not null
		from shared_step_versions sv
		join shared_steps x on x.id = sv.shared_step_id
		join shared_step_versions pv on pv.shared_step_id = sv.shared_step_id and pv.version = sv.version - 1
		left join users u on u.id = sv.author_id
		where x.project_id = $1
		-- A version that changed only the owner changed nothing that the case shows.
		-- The defaults are part of params: a new default changes the case.
		and (sv.title, sv.steps, sv.params) is distinct from (pv.title, pv.steps, pv.params)
		and exists (
			-- A step or a setup step of a precondition.
			select 1 from (select version_id, shared_step_id from case_version_steps
			               union all select version_id, shared_step_id from case_version_setup_steps) cs
			where cs.shared_step_id = sv.shared_step_id and cs.version_id = (
				select cv.id from case_versions cv
				where cv.case_id = $2 and cv.created_at <= sv.created_at
				order by cv.version desc limit 1))
		order by sv.created_at desc, x.number`, p.ID, caseID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.SharedChange, error) {
		var c api.SharedChange
		var cur, old api.SharedContent
		var uid *int64
		var uname *string
		err := row.Scan(&c.SharedNumber, &c.Version, &cur.Title, &cur.Steps, &cur.Params, &c.ByAI, &uid, &uname, &c.Summary, &c.CreatedAt,
			&old.Title, &old.Steps, &old.Params, &c.Gone)
		if uid != nil {
			c.Author = &api.UserRef{ID: *uid, Name: *uname}
		}
		c.Title = cur.Title
		c.Changes = diffShared(fmt.Sprintf("%s-S%d", p.Key, c.SharedNumber), old, cur)
		return c, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// diffShared lists what changed between two versions of a shared step. The
// default values of the parameters are left out: a default can be a secret.
func diffShared(id string, old, cur api.SharedContent) []api.FieldChange {
	out := []api.FieldChange{}
	add := func(field, o, n string) {
		if o != n {
			out = append(out, api.FieldChange{Field: field, Old: o, New: n})
		}
	}
	add(id+" · title", old.Title, cur.Title)
	line := func(l []api.SharedLine, i int) string {
		if i >= len(l) {
			return ""
		}
		if l[i].Expected == "" {
			return l[i].Action
		}
		return l[i].Action + " → " + l[i].Expected
	}
	for i := 0; i < max(len(old.Steps), len(cur.Steps)); i++ {
		add(fmt.Sprintf("%s · step %d", id, i+1), line(old.Steps, i), line(cur.Steps, i))
		var oi, ni *api.StepImage
		if i < len(old.Steps) {
			oi = old.Steps[i].Image
		}
		if i < len(cur.Steps) {
			ni = cur.Steps[i].Image
		}
		if !sameImage(oi, ni) {
			ch := api.FieldChange{Field: fmt.Sprintf("%s · step %d · screenshot", id, i+1), OldImage: oi, NewImage: ni}
			if oi != nil {
				ch.Old = oi.Name
			}
			if ni != nil {
				ch.New = ni.Name
			}
			out = append(out, ch)
		}
	}
	params := func(ps []api.SharedParam) string {
		parts := make([]string, len(ps))
		for i, p := range ps {
			parts[i] = fmt.Sprintf("%s (%s)", p.Key, p.Type)
		}
		return strings.Join(parts, ", ")
	}
	add(id+" · parameters", params(old.Params), params(cur.Params))
	return out
}
