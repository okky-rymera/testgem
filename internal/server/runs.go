package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// ---- Run types -------------------------------------------------------------

// scopeWhere gives the SQL condition for the cases of a run type. The case
// table is c and its current version is v. Drafts and archived cases never
// go in a run.
//
// always are the tags that a run of the type always includes: a case with
// one of them is in, also when the scope does not have it.
//
// A case has a tag also when one of its folders has it (tree).
func scopeWhere(kind string, tags []string, folders []int64, always []string, tree caseFolders, args *[]any) string {
	base := "c.archived_at is null and c.review_state = 'accepted'"
	add := func(v any) string {
		*args = append(*args, v)
		return fmt.Sprintf("$%d", len(*args))
	}
	// hasTag: the case has one of the tags. One test for each tag, so that
	// PostgreSQL and SQLite run the same SQL.
	hasTag := func(list []string) string {
		if len(list) == 0 {
			return "false"
		}
		parts := make([]string, len(list))
		for i, t := range list {
			parts[i] = add(t) + " = any(v.tags)"
		}
		if ids := tree.withTags(list); len(ids) > 0 {
			parts = append(parts, "c.folder_id = any("+add(ids)+"::bigint[])")
		}
		return "(" + strings.Join(parts, " or ") + ")"
	}
	scope := ""
	switch kind {
	case "tags":
		scope = hasTag(tags)
	case "folders":
		scope = `c.folder_id in (
			with recursive tree as (
				select id from folders where id = any(` + add(folders) + `::bigint[])
				union all select f.id from folders f join tree on f.parent_id = tree.id)
			select id from tree)`
	default:
		return base // all cases: the tags add nothing
	}
	if len(always) > 0 {
		scope = "(" + scope + " or " + hasTag(always) + ")"
	}
	return base + " and " + scope
}

func (s *Server) listRunTypes(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	rows, err := s.pool.Query(r.Context(), `
		select t.id, t.name, t.scope_kind, t.scope_tags, t.scope_folder_ids, t.pass_rule, t.pass_share, t.fail_on_high,
		       (select count(*) from runs x where x.run_type_id = t.id), t.started_by, t.branch, t.always_tags
		from run_types t where t.project_id = $1 and t.deleted_at is null order by t.position, t.id`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RunType, error) {
		var t api.RunType
		return t, row.Scan(&t.ID, &t.Name, &t.ScopeKind, &t.ScopeTags, &t.ScopeFolderIDs, &t.PassRule, &t.PassShare, &t.FailOnHigh, &t.RunCount, &t.StartedBy, &t.Branch, &t.AlwaysTags)
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	tree, err := s.loadCaseFolders(r.Context(), p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	for i := range out {
		if out[i].ScopeKind == "ai" {
			continue // the AI picks the cases for each run: there is no count for today
		}
		args := []any{p.ID}
		where := scopeWhere(out[i].ScopeKind, out[i].ScopeTags, out[i].ScopeFolderIDs, out[i].AlwaysTags, tree, &args)
		if err := s.pool.QueryRow(r.Context(), `
			select count(*) from test_cases c join case_versions v on v.id = c.current_version_id
			where c.project_id = $1 and `+where, args...).Scan(&out[i].CaseCount); err != nil {
			fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func cleanRunType(in *api.RunTypeInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return errField("name", "Enter a name.")
	}
	if !slices.Contains([]string{"all", "tags", "folders", "ai"}, in.ScopeKind) {
		return errField("scope_kind", "Choose which cases the run gets.")
	}
	tags := []string{}
	for _, t := range in.ScopeTags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	in.ScopeTags = tags
	if in.ScopeFolderIDs == nil {
		in.ScopeFolderIDs = []int64{}
	}
	if in.ScopeKind == "tags" && len(tags) == 0 {
		return errField("scope_tags", "Add one tag or more.")
	}
	if in.ScopeKind == "folders" && len(in.ScopeFolderIDs) == 0 {
		return errField("scope_folder_ids", "Choose one folder or more.")
	}
	if !slices.Contains([]string{"all_pass", "min_share", "no_new_failures"}, in.PassRule) {
		return errField("pass_rule", "Choose a pass rule.")
	}
	if in.StartedBy == "" {
		in.StartedBy = "person"
	}
	if !slices.Contains([]string{"person", "ci_schedule", "ci_pr", "ci_deploy"}, in.StartedBy) {
		return errField("started_by", "Choose how a run of this type starts.")
	}
	if in.ScopeKind == "ai" && in.StartedBy != "person" {
		// CI decides which tests CI runs. The AI picks for a run that a person starts.
		return errField("scope_kind", "The AI can pick the cases only for a run that a person starts.")
	}
	in.Branch = strings.TrimSpace(in.Branch)
	if in.StartedBy == "person" {
		in.Branch = "" // a person starts the run: no report finds it by its branch
	}
	if len(in.Branch) > 200 {
		return errField("branch", "Use 200 characters or less.")
	}
	always := []string{}
	for _, t := range in.AlwaysTags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" && !slices.Contains(always, t) {
			always = append(always, t)
		}
	}
	in.AlwaysTags = always
	if in.PassRule != "min_share" {
		in.PassShare = 98
	} else if in.PassShare < 1 || in.PassShare > 100 {
		return errField("pass_share", "Use a number from 1 to 100.")
	}
	return nil
}

func (s *Server) createRunType(w http.ResponseWriter, r *http.Request) {
	s.writeRunType(w, r, 0)
}

func (s *Server) updateRunType(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	s.writeRunType(w, r, id)
}

func (s *Server) writeRunType(w http.ResponseWriter, r *http.Request, id int64) {
	p := currentProject(r)
	var in api.RunTypeInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := cleanRunType(&in); err != nil {
		respondErr(w, r, err)
		return
	}
	var err error
	if id == 0 {
		err = s.pool.QueryRow(r.Context(), `
			insert into run_types (project_id, name, scope_kind, scope_tags, scope_folder_ids, pass_rule, pass_share, fail_on_high, position, started_by, branch, always_tags)
			values ($1, $2, $3, $4, $5, $6, $7, $8, (select coalesce(max(position), 0) + 1 from run_types where project_id = $1), $9, $10, $11)
			returning id`, p.ID, in.Name, in.ScopeKind, in.ScopeTags, in.ScopeFolderIDs, in.PassRule, in.PassShare, in.FailOnHigh, in.StartedBy, in.Branch, in.AlwaysTags).Scan(&id)
	} else {
		// A change applies to new runs only. A run keeps its own copy of the rule.
		err = s.pool.QueryRow(r.Context(), `
			update run_types set name = $3, scope_kind = $4, scope_tags = $5, scope_folder_ids = $6,
				pass_rule = $7, pass_share = $8, fail_on_high = $9, started_by = $10, branch = $11, always_tags = $12
			where id = $1 and project_id = $2 and deleted_at is null returning id`,
			id, p.ID, in.Name, in.ScopeKind, in.ScopeTags, in.ScopeFolderIDs, in.PassRule, in.PassShare, in.FailOnHigh, in.StartedBy, in.Branch, in.AlwaysTags).Scan(&id)
	}
	switch {
	case isUniqueViolation(err):
		writeFieldError(w, "name", "A run type with this name exists already.")
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "No such run type.")
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, api.RunType{ID: id, Name: in.Name, ScopeKind: in.ScopeKind, ScopeTags: in.ScopeTags,
			ScopeFolderIDs: in.ScopeFolderIDs, PassRule: in.PassRule, PassShare: in.PassShare, FailOnHigh: in.FailOnHigh,
			StartedBy: in.StartedBy, Branch: in.Branch, AlwaysTags: in.AlwaysTags})
	}
}

// deleteRunType hides the run type. Past runs keep their results and the name.
func (s *Server) deleteRunType(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	if _, err := s.pool.Exec(r.Context(), `update run_types set deleted_at = now() where id = $1 and project_id = $2 and deleted_at is null`,
		id, currentProject(r).ID); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// seedRunTypes gives a new project three run types to start with.
func seedRunTypes(ctx context.Context, tx pgx.Tx, projectID int64) error {
	_, err := tx.Exec(ctx, `
		insert into run_types (project_id, name, scope_kind, scope_tags, pass_rule, pass_share, fail_on_high, position) values
			($1, 'Smoke',      'tags', $2, 'all_pass',  98, false, 1),
			($1, 'Regression', 'tags', $3, 'min_share', 98, true,  2),
			($1, 'Full',       'all',  $4, 'all_pass',  98, false, 3)`, projectID, []string{"smoke"}, []string{"regression"}, []string{})
	return err
}

// ---- Counts ----------------------------------------------------------------

// itemStatus is the SQL for the one result of a run item: its worst row.
// A failed row wins, then blocked, then a row that is not tested yet.
const itemStatus = `(select case
		when bool_or(rr.status = 'failed')   then 'failed'
		when bool_or(rr.status = 'blocked')  then 'blocked'
		when bool_or(rr.status = 'untested') then 'untested'
		when bool_or(rr.status = 'passed')   then 'passed'
		else 'skipped' end
	from run_results rr where rr.run_item_id = i.id)`

// itemStatusRule is itemStatus for the pass rule. A failure that has the label
// "environment" is not a fault of the product or the test, so it does not
// count against the run. It counts like a skipped row.
//
// A quarantined case counts like a skipped case too: see quarantine.go.
const itemStatusRule = `(case when i.quarantined then 'skipped' else (select case
		when bool_or(rr.status = 'failed' and rr.failure_label is distinct from 'environment') then 'failed'
		when bool_or(rr.status = 'blocked')  then 'blocked'
		when bool_or(rr.status = 'untested') then 'untested'
		when bool_or(rr.status = 'passed')   then 'passed'
		else 'skipped' end
	from run_results rr where rr.run_item_id = i.id) end)`

const runSelect = `
	select r.id, r.number, r.name, r.type_name, r.status, r.rule_met, r.pass_rule, r.pass_share, r.fail_on_high,
	       r.environment, r.build, r.source, r.branch, r.commit_sha, u.id, u.name, r.created_at, r.closed_at, r.data_set_name,
	       count(s.st), count(*) filter (where s.st = 'passed'), count(*) filter (where s.st = 'failed'),
	       count(*) filter (where s.st = 'blocked'), count(*) filter (where s.st = 'skipped'),
	       count(*) filter (where s.st = 'untested')
	from runs r
	left join users u on u.id = r.started_by
	left join (select i.run_id, ` + itemStatus + ` as st from run_items i) s on s.run_id = r.id`

const runGroup = ` group by r.id, u.id`

func scanRun(row pgx.Row) (int64, api.RunSummary, error) {
	var id int64
	var x api.RunSummary
	var uid *int64
	var uname *string
	err := row.Scan(&id, &x.Number, &x.Name, &x.TypeName, &x.Status, &x.RuleMet, &x.PassRule, &x.PassShare, &x.FailOnHigh,
		&x.Environment, &x.Build, &x.Source, &x.Branch, &x.Commit, &uid, &uname, &x.CreatedAt, &x.ClosedAt, &x.DataSetName,
		&x.Counts.Total, &x.Counts.Passed, &x.Counts.Failed, &x.Counts.Blocked, &x.Counts.Skipped, &x.Counts.Untested)
	if uid != nil {
		x.StartedBy = &api.UserRef{ID: *uid, Name: *uname}
	}
	return id, x, err
}

// ---- Runs ------------------------------------------------------------------

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	where := "r.project_id = $1"
	switch r.URL.Query().Get("status") {
	case "open":
		where += " and r.status = 'open'"
	case "closed":
		where += " and r.status = 'closed'"
	}
	rows, err := s.pool.Query(r.Context(), runSelect+` where `+where+runGroup+` order by r.number desc limit 200`, currentProject(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RunSummary, error) {
		_, x, err := scanRun(row)
		return x, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type runContent struct {
	// Preconditions: the ones of its folders (top folder first), then the ones
	// of the case. A run made before 2026-12-15 has the ones of the case first.
	Preconditions []api.RunPrecondition `json:"preconditions"`
	Steps         []api.RunStep         `json:"steps"`
	Params        []api.Param           `json:"params"`
	// Defaults of the shared step parameters, and which of them are secret.
	Defaults       map[string]string `json:"defaults,omitempty"`
	SecretDefaults []string          `json:"secret_defaults,omitempty"`
	// Definitions that the texts mention, with the name that the run shows.
	Definitions []api.RunDefinition `json:"definitions,omitempty"`
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.RunCreate
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeFieldError(w, "name", "Enter a run name.")
		return
	}
	var number int
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		typeName, rule, share, failHigh := "", "all_pass", 98, false
		scopeKind, scopeTags, scopeFolders, alwaysTags := "all", []string{}, []int64{}, []string{}
		if in.RunTypeID != nil {
			err := tx.QueryRow(ctx, `
				select name, pass_rule, pass_share, fail_on_high, scope_kind, scope_tags, scope_folder_ids, always_tags
				from run_types where id = $1 and project_id = $2 and deleted_at is null`, *in.RunTypeID, p.ID).
				Scan(&typeName, &rule, &share, &failHigh, &scopeKind, &scopeTags, &scopeFolders, &alwaysTags)
			if errors.Is(err, pgx.ErrNoRows) {
				return errField("run_type_id", "This run type does not exist.")
			}
			if err != nil {
				return err
			}
		}
		testers := in.SplitBetween
		if len(testers) == 0 && in.AssigneeID != nil {
			testers = []int64{*in.AssigneeID}
		}
		for _, id := range testers {
			var ok bool
			if err := tx.QueryRow(ctx, `select exists(select 1 from users where id = $1 and disabled_at is null)`, id).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return errField("assignee_id", "This member does not exist.")
			}
			if ok, err := s.canOpenProject(ctx, tx, p.ID, id); err != nil {
				return err
			} else if !ok {
				return errField("assignee_id", "A tester of the list cannot open this project. Add the member to the project first.")
			}
		}

		// A data set for this run only.
		var override *api.DataSet
		if in.DataSetID != nil {
			set, err := loadDataSet(ctx, tx, p.ID, *in.DataSetID)
			if err != nil {
				return err
			}
			override = &set
		}

		// Which cases.
		args := []any{p.ID}
		var where string
		switch {
		case in.RepeatRun != nil:
			args = append(args, *in.RepeatRun, in.RepeatOnlyFailed)
			where = `c.archived_at is null and c.id in (
				select i.case_id from run_items i join runs x on x.id = i.run_id
				where x.project_id = $1 and x.number = $2 and (not $3 or ` + itemStatus + ` in ('failed', 'blocked')))`
			// A repeat keeps the type of the earlier run.
			err := tx.QueryRow(ctx, `select run_type_id, type_name, pass_rule, pass_share, fail_on_high from runs where project_id = $1 and number = $2`,
				p.ID, *in.RepeatRun).Scan(&in.RunTypeID, &typeName, &rule, &share, &failHigh)
			if errors.Is(err, pgx.ErrNoRows) {
				return errField("repeat_run", "This run does not exist.")
			}
			if err != nil {
				return err
			}
		case len(in.CaseNumbers) > 0:
			args = append(args, in.CaseNumbers)
			where = `c.archived_at is null and c.review_state = 'accepted' and c.number = any($2::int[])`
		case scopeKind == "ai":
			// The AI picks the cases of this run type, in "New run". A request with no cases has no pick.
			return errField("case_numbers", "This run type lets the AI pick its cases. Ask the AI in \"New run\", or pick the cases by hand.")
		default:
			tree, err := caseFoldersOf(ctx, tx, p.ID)
			if err != nil {
				return err
			}
			where = scopeWhere(scopeKind, scopeTags, scopeFolders, alwaysTags, tree, &args)
		}
		rows, err := tx.Query(ctx, `
			select c.id, v.id, c.automation from test_cases c join case_versions v on v.id = c.current_version_id
			where c.project_id = $1 and `+where+` order by c.number`, args...)
		if err != nil {
			return err
		}
		type picked struct {
			CaseID, VersionID int64
			Automation        string
		}
		cases, err := pgx.CollectRows(rows, pgx.RowToStructByPos[picked])
		if err != nil {
			return err
		}
		if len(cases) == 0 {
			return errStatus(http.StatusUnprocessableEntity, "No test cases match. A run needs one case or more.")
		}

		if err := tx.QueryRow(ctx, `
			update projects set next_run_number = next_run_number + 1 where id = $1 returning next_run_number - 1`,
			p.ID).Scan(&number); err != nil {
			return err
		}
		var runID int64
		if err := tx.QueryRow(ctx, `
			insert into runs (project_id, number, name, run_type_id, type_name, pass_rule, pass_share, fail_on_high, environment, build, started_by, data_set_name)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) returning id`,
			p.ID, number, in.Name, in.RunTypeID, typeName, rule, share, failHigh,
			strings.TrimSpace(in.Environment), strings.TrimSpace(in.Build), currentUser(r).ID, dataSetName(override)).Scan(&runID); err != nil {
			return err
		}

		// Copy each case into the run, with the shared steps written out.
		batch := &pgx.Batch{}
		for pos, c := range cases {
			// With more than one tester, the cases go to them in turn.
			var tester *int64
			if len(testers) > 0 {
				tester = &testers[pos%len(testers)]
			}
			itemID, rows, err := addRunItem(ctx, tx, p.ID, runID, c.CaseID, c.VersionID, c.Automation, pos, tester, override)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				batch.Queue(`insert into run_results (run_item_id) values ($1)`, itemID)
			}
			for i, row := range rows {
				batch.Queue(`insert into run_results (run_item_id, row_position, row_number, row_key, row_values) values ($1, $2, $3, $4, $5)`,
					itemID, i, row.Number, row.RowKey, row.Values)
			}
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		if in.PickID != nil {
			return usePick(ctx, tx, p.ID, runID, in.RunTypeID, *in.PickID)
		}
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	s.answerRun(w, r, http.StatusCreated, p, number, 0)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	n, _ := pathInt(r, "number")
	s.writeRun(w, r, http.StatusOK, currentProject(r), int(n))
}

// answerRun answers a change of a run. With ?answer=short, the answer is a
// RunChange: a screen that has the run needs only the case that changed. Else
// it is the full run. itemID is the case that changed, 0 for the whole run.
func (s *Server) answerRun(w http.ResponseWriter, r *http.Request, status int, p api.Project, number int, itemID int64) {
	if r.URL.Query().Get("answer") != "short" {
		s.writeRun(w, r, status, p, number)
		return
	}
	id, run, err := s.runHead(r.Context(), p, number)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	out := api.RunChange{Run: run.RunSummary}
	if itemID != 0 {
		items, err := s.runItems(r.Context(), id, itemID, currentUser(r).Role)
		if err != nil {
			fail(w, r, err)
			return
		}
		if len(items) > 0 {
			out.Item = &items[0]
		}
	}
	writeJSON(w, status, out)
}

// answerResult is answerRun for a change of one result.
func (s *Server) answerResult(w http.ResponseWriter, r *http.Request, p api.Project, number int, resultID int64) {
	var itemID int64
	if err := s.pool.QueryRow(r.Context(), `select run_item_id from run_results where id = $1`, resultID).Scan(&itemID); err != nil {
		fail(w, r, err)
		return
	}
	s.answerRun(w, r, http.StatusOK, p, number, itemID)
}

func (s *Server) writeRun(w http.ResponseWriter, r *http.Request, status int, p api.Project, number int) {
	id, out, err := s.runHead(r.Context(), p, number)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if out.Items, err = s.runItems(r.Context(), id, 0, currentUser(r).Role); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, status, out)
}

// runHead gives a run with no cases, and its ID in the database.
func (s *Server) runHead(ctx context.Context, p api.Project, number int) (int64, api.Run, error) {
	id, sum, err := scanRun(s.pool.QueryRow(ctx, runSelect+` where r.project_id = $1 and r.number = $2`+runGroup, p.ID, number))
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, api.Run{}, errStatus(http.StatusNotFound, "No such run.")
	}
	if err != nil {
		return 0, api.Run{}, err
	}
	out := api.Run{RunSummary: sum, ProjectKey: p.Key, Items: []api.RunItem{}}
	err = s.pool.QueryRow(ctx, `select ai_summary from runs where id = $1`, id).Scan(&out.AISummary)
	return id, out, err
}

// runItems gives the cases of a run in full, or only the one with itemID when
// it is not 0. It hides the secret values from a role that cannot see them.
func (s *Server) runItems(ctx context.Context, runID, itemID int64, role api.Role) ([]api.RunItem, error) {
	where, args := `i.run_id = $1`, []any{runID}
	if itemID != 0 {
		where, args = where+` and i.id = $2`, append(args, itemID)
	}
	_, names, err := s.userNames(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		select i.id, c.number, v.version, i.title, i.priority, i.automation, i.assignee_id, i.content, `+itemStatus+`, i.quarantined, i.pick_reason
		from run_items i join test_cases c on c.id = i.case_id join case_versions v on v.id = i.case_version_id
		where `+where+` order by i.position`, args...)
	if err != nil {
		return nil, err
	}
	index := map[int64]int{}
	secretDefaults := map[int64][]string{}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RunItem, error) {
		var it api.RunItem
		var assignee *int64
		var content runContent
		err := row.Scan(&it.ID, &it.CaseNumber, &it.CaseVersion, &it.Title, &it.Priority, &it.Automation, &assignee, &content, &it.Status, &it.Quarantined, &it.PickReason)
		it.Assignee = userRef(names, assignee)
		it.Preconditions, it.Steps, it.Params = content.Preconditions, content.Steps, content.Params
		it.Defaults = content.Defaults
		if it.Definitions = content.Definitions; it.Definitions == nil {
			it.Definitions = []api.RunDefinition{}
		}
		if it.Defaults == nil {
			it.Defaults = map[string]string{}
		}
		secretDefaults[it.ID] = content.SecretDefaults
		it.Results = []api.RunResult{}
		return it, err
	})
	if err != nil {
		return nil, err
	}
	for i, it := range items {
		index[it.ID] = i
	}

	rows, err = s.pool.Query(ctx, `
		select rr.run_item_id, rr.id, rr.row_position, rr.row_number, rr.row_key::text, rr.row_values, rr.status, rr.actual, rr.step_marks,
		       rr.pre_marks, rr.source, rr.failure_label, rr.flaky, rr.tests, rr.issue_url, rr.executed_by, rr.executed_at
		from run_results rr join run_items i on i.id = rr.run_item_id
		where `+where+` order by rr.run_item_id, rr.row_position`, args...)
	if err != nil {
		return nil, err
	}
	files := map[int64][]api.Attachment{}
	arows, err := s.pool.Query(ctx, `
		select a.result_id, a.id::text, a.name, a.content_type, a.size, a.step, a.created_at, u.id, u.name
		from run_attachments a join run_results rr on rr.id = a.result_id join run_items i on i.id = rr.run_item_id
		left join users u on u.id = a.created_by
		where `+where+` order by a.created_at, a.id`, args...)
	if err != nil {
		return nil, err
	}
	var fileOf int64
	var att api.Attachment
	var byID *int64
	var byName *string
	if _, err := pgx.ForEachRow(arows, []any{&fileOf, &att.ID, &att.Name, &att.ContentType, &att.Size, &att.Step, &att.CreatedAt, &byID, &byName}, func() error {
		att.CreatedBy = nil
		if byID != nil && byName != nil {
			att.CreatedBy = &api.UserRef{ID: *byID, Name: *byName}
		}
		files[fileOf] = append(files[fileOf], att)
		att.Step = nil // the next row scans into a new pointer
		return nil
	}); err != nil {
		return nil, err
	}
	var ofItem int64
	var res api.RunResult
	var by *int64
	_, err = pgx.ForEachRow(rows, []any{&ofItem, &res.ID, &res.RowPosition, &res.RowNumber, &res.RowKey, &res.Values, &res.Status, &res.Actual,
		&res.StepMarks, &res.PreMarks, &res.Source, &res.FailureLabel, &res.Flaky, &res.Tests, &res.IssueURL, &by, &res.ExecutedAt}, func() error {
		it := &items[index[ofItem]]
		x := res
		x.ExecutedBy = userRef(names, by)
		if x.Attachments = files[x.ID]; x.Attachments == nil {
			x.Attachments = []api.Attachment{}
		}
		it.Results = append(it.Results, x)
		// The scan targets are used again for the next row.
		res.Values, res.StepMarks, res.PreMarks, res.Tests = nil, nil, nil, nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := leftOutRows(ctx, s.pool, runID, where, args, items, index); err != nil {
		return nil, err
	}
	if hideSecrets(ctx, role) {
		for i := range items {
			maskItemSecrets(&items[i], secretDefaults[items[i].ID])
		}
	}
	return items, nil
}

// leftOutRows sets RunItem.LeftOutRows: the rows of the version of an
// automated case of a CI run that have no result. CI leaves out the rows that
// no test covers (owner decision of 2026-12-21).
func leftOutRows(ctx context.Context, q querier, runID int64, where string, args []any, items []api.RunItem, index map[int64]int) error {
	for i := range items {
		items[i].LeftOutRows = []int{}
	}
	var source string
	if err := q.QueryRow(ctx, `select source from runs where id = $1`, runID).Scan(&source); err != nil || source != "ci" {
		return err
	}
	all := map[int64][]int{}
	rows, err := q.Query(ctx, `
		select i.id, r.number from run_items i join case_version_rows r on r.version_id = i.case_version_id
		where `+where+` and i.automation = 'automated' order by i.id, r.position`, args...)
	if err != nil {
		return err
	}
	var id int64
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error {
		all[id] = append(all[id], n)
		return nil
	}); err != nil {
		return err
	}
	rows, err = q.Query(ctx, `
		select i.id, d.rows from run_items i join case_versions v on v.id = i.case_version_id join data_sets d on d.id = v.data_set_id
		where `+where+` and i.automation = 'automated'`, args...)
	if err != nil {
		return err
	}
	var set []api.DataRow
	if _, err := pgx.ForEachRow(rows, []any{&id, &set}, func() error {
		if len(all[id]) == 0 {
			for _, r := range set {
				all[id] = append(all[id], r.Number)
			}
		}
		set = nil
		return nil
	}); err != nil {
		return err
	}
	for id, numbers := range all {
		at, ok := index[id]
		if !ok {
			continue
		}
		it := &items[at]
		for _, n := range numbers {
			if !slices.ContainsFunc(it.Results, func(r api.RunResult) bool { return r.RowNumber == n }) {
				it.LeftOutRows = append(it.LeftOutRows, n)
			}
		}
	}
	return nil
}

// maskItemSecrets hides the secret values of a run item: the values of the
// secret parameters in its rows, and the secret defaults of its shared steps.
func maskItemSecrets(it *api.RunItem, secretDefaults []string) {
	for _, k := range secretDefaults {
		if _, ok := it.Defaults[k]; ok {
			it.Defaults[k] = secretMask
		}
	}
	for _, x := range it.Results {
		for _, prm := range it.Params {
			if prm.Type == api.ParamSecret && x.Values[prm.Key] != "" {
				x.Values[prm.Key] = secretMask
			}
		}
	}
}

var resultStatuses = []string{"untested", "passed", "failed", "blocked", "skipped"}

// newMarks gives the marks of a result after a save: all replaces the stored
// marks (nil keeps them), then set changes single marks ("" removes one). A
// mark with another value than the two allowed ones does not count.
func newMarks(stored, all, set map[string]string, allowed ...string) map[string]string {
	if all != nil {
		stored = all
	}
	out := map[string]string{}
	for k, v := range stored {
		if slices.Contains(allowed, v) {
			out[k] = v
		}
	}
	for k, v := range set {
		if slices.Contains(allowed, v) {
			out[k] = v
		} else if v == "" {
			delete(out, k)
		}
	}
	return out
}

// isPlace is true for a key that is a place in a list: 0, 1, 2 …
func isPlace(k string) bool {
	n, err := strconv.Atoi(k)
	return err == nil && n >= 0 && strconv.Itoa(n) == k
}

// putResult changes the result of one data row of one case in an open run. It
// keeps each field that the request does not have.
func (s *Server) putResult(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	resultID, _ := pathInt(r, "result")
	var in api.ResultUpdate
	if !readJSON(w, r, &in) {
		return
	}
	nothing := in.Actual == nil && in.StepMarks == nil && in.PreMarks == nil && in.SetStepMarks == nil && in.SetPreMarks == nil
	if in.Status == "" && nothing || in.Status != "" && !slices.Contains(resultStatuses, in.Status) {
		writeFieldError(w, "status", "Choose a result.")
		return
	}
	for field, marks := range map[string]map[string]string{"pre_marks": in.PreMarks, "set_pre_marks": in.SetPreMarks} {
		for k := range marks {
			if !isPlace(k) {
				writeFieldError(w, field, "Use the place of a precondition (0, 1, 2 …) as the key.")
				return
			}
		}
	}
	for k := range in.SetStepMarks {
		if !isPlace(k) {
			writeFieldError(w, "set_step_marks", "Use the place of a step (0, 1, 2 …) as the key.")
			return
		}
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		var status, actual string
		var stepMarks, preMarks map[string]string
		// The lock makes two saves of one result go one after the other, so each one starts from the save before it.
		err := tx.QueryRow(r.Context(), `
			select rr.status, rr.actual, rr.step_marks, rr.pre_marks
			from run_results rr join run_items i on i.id = rr.run_item_id join runs x on x.id = i.run_id
			where rr.id = $3 and x.project_id = $1 and x.number = $2 and x.status = 'open' for update of rr`,
			p.ID, number, resultID).Scan(&status, &actual, &stepMarks, &preMarks)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusConflict, "This run is closed, or the result does not exist. Reload the page.")
		}
		if err != nil {
			return err
		}
		if in.Status != "" {
			status = in.Status
		}
		if in.Actual != nil {
			actual = strings.TrimSpace(*in.Actual)
		}
		var by *int64
		var at *time.Time
		if status != "untested" {
			now := time.Now()
			by, at = &currentUser(r).ID, &now
		}
		_, err = tx.Exec(r.Context(), `
			update run_results set status = $2, actual = $3, step_marks = $4, pre_marks = $5, executed_by = $6, executed_at = $7, source = 'manual',
				-- A failure label and a linked issue belong to one failure.
				failure_label = case when $2 = 'failed' then failure_label end,
				issue_url = case when $2 = 'failed' then issue_url else '' end
			where id = $1`,
			resultID, status, actual, newMarks(stepMarks, in.StepMarks, in.SetStepMarks, "passed", "failed"),
			newMarks(preMarks, in.PreMarks, in.SetPreMarks, "met", "not_met"), by, at)
		return err
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	s.answerResult(w, r, p, int(number), resultID)
}

func (s *Server) assignItem(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	itemID, _ := pathInt(r, "item")
	var in api.AssignRequest
	if !readJSON(w, r, &in) {
		return
	}
	if in.AssigneeID != nil {
		if ok, err := s.canOpenProject(r.Context(), s.pool, p.ID, *in.AssigneeID); err != nil {
			fail(w, r, err)
			return
		} else if !ok {
			writeFieldError(w, "assignee_id", "This member cannot open this project. Add the member to the project first.")
			return
		}
	}
	_, err := s.pool.Exec(r.Context(), `
		update run_items i set assignee_id = $4 from runs x
		where i.id = $3 and i.run_id = x.id and x.project_id = $1 and x.number = $2`, p.ID, number, itemID, in.AssigneeID)
	if isForeignKeyViolation(err) {
		writeFieldError(w, "assignee_id", "This member does not exist.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	s.answerRun(w, r, http.StatusOK, p, int(number), itemID)
}

// ruleMet judges a run by its own copy of the pass rule.
func ruleMet(ctx context.Context, tx pgx.Tx, runID int64) (bool, error) {
	var rule string
	var share int
	var failHigh bool
	var typeID *int64
	var projectID int64
	var number int
	if err := tx.QueryRow(ctx, `select pass_rule, pass_share, fail_on_high, run_type_id, project_id, number from runs where id = $1`,
		runID).Scan(&rule, &share, &failHigh, &typeID, &projectID, &number); err != nil {
		return false, err
	}
	var total, passed, skipped, highFailed, open int
	if err := tx.QueryRow(ctx, `
		select count(*), count(*) filter (where st = 'passed'), count(*) filter (where st = 'skipped'),
		       count(*) filter (where st = 'failed' and priority = 'high'),
		       count(*) filter (where st in ('untested', 'blocked'))
		from (select i.priority, `+itemStatusRule+` as st from run_items i where i.run_id = $1) x`,
		runID).Scan(&total, &passed, &skipped, &highFailed, &open); err != nil {
		return false, err
	}
	if failHigh && highFailed > 0 {
		return false, nil
	}
	counted := total - skipped // a skipped case does not count for or against the run
	switch rule {
	case "min_share":
		return counted > 0 && passed*100 >= share*counted, nil
	case "no_new_failures":
		// A case with no result and a blocked case are not passed, as for
		// the other rules. A run with no case that counts does not pass.
		if counted == 0 || open > 0 {
			return false, nil
		}
		// Compare with the last closed run of the same type before this one.
		var newFailures int
		err := tx.QueryRow(ctx, `
			with prev as (
				select id from runs where project_id = $2 and run_type_id is not distinct from $3
					and status = 'closed' and number < $4 order by number desc limit 1)
			select count(*) from run_items i
			where i.run_id = $1 and `+itemStatusRule+` = 'failed'
			  and not exists (select 1 from run_items i2 join prev on prev.id = i2.run_id
			                  where i2.case_id = i.case_id and (select bool_or(rr.status = 'failed')
			                        from run_results rr where rr.run_item_id = i2.id))`,
			runID, projectID, typeID, number).Scan(&newFailures)
		return newFailures == 0, err
	}
	return counted > 0 && passed == counted, nil
}

func (s *Server) closeRun(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		var id int64
		var status string
		err := tx.QueryRow(ctx, `select id, status from runs where project_id = $1 and number = $2 for update`, p.ID, number).Scan(&id, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such run.")
		}
		if err != nil {
			return err
		}
		if status == "closed" {
			return nil
		}
		met, err := ruleMet(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update runs set status = 'closed', rule_met = $2, closed_at = now(), closed_by = $3 where id = $1`,
			id, met, currentUser(r).ID)
		return err
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	logActivity(r.Context(), s.pool, &p.ID, &currentUser(r).ID, fmt.Sprintf("Closed RUN-%d", number))
	s.afterRunClosed(r.Context(), p.ID, int(number))
	s.answerRun(w, r, http.StatusOK, p, int(number), 0)
}

func (s *Server) reopenRun(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	if _, err := s.pool.Exec(r.Context(), `
		update runs set status = 'open', rule_met = null, closed_at = null, closed_by = null
		where project_id = $1 and number = $2`, p.ID, number); err != nil {
		fail(w, r, err)
		return
	}
	logActivity(r.Context(), s.pool, &p.ID, &currentUser(r).ID, fmt.Sprintf("Opened RUN-%d again", number))
	s.answerRun(w, r, http.StatusOK, p, int(number), 0)
}

// addRunItem copies one case into a run: the content of the version, with the
// shared steps written out. It gives the data rows of the case back.
//
// override is a data set for this run only, or nil. See useDataSet.
func addRunItem(ctx context.Context, tx pgx.Tx, projectID, runID, caseID, versionID int64, automation string, pos int, assignee *int64, override *api.DataSet) (int64, []api.DataRow, error) {
	content, err := loadContent(ctx, tx, versionID)
	if err != nil {
		return 0, nil, err
	}
	var folderID *int64
	if err := tx.QueryRow(ctx, `select folder_id from test_cases where id = $1`, caseID).Scan(&folderID); err != nil {
		return 0, nil, err
	}
	snap, rows, err := runCopy(ctx, tx, projectID, folderID, versionID, nil, content, override)
	if err != nil {
		return 0, nil, err
	}
	var itemID int64
	err = tx.QueryRow(ctx, `
		insert into run_items (run_id, case_id, case_version_id, position, title, priority, automation, content, assignee_id, quarantined)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, (select quarantined_at is not null from test_cases where id = $2)) returning id`,
		runID, caseID, versionID, pos, content.Title, content.Priority, automation, snap, assignee).Scan(&itemID)
	return itemID, rows, err
}

// runCopy gives the copy of a case that a run item holds, and the data rows
// that the case runs with. The case is in the folder folderID. The mentions of
// the texts of the case take the stored links of the version versionID, or,
// with a draft, the links that a save of the draft would make (the preview of
// the case editor).
func runCopy(ctx context.Context, q querier, projectID int64, folderID *int64, versionID int64, draft *draftLinks, content api.CaseContent, override *api.DataSet) (runContent, []api.DataRow, error) {
	if override != nil {
		uses := content.DataSetID != nil && *content.DataSetID == override.ID
		content.Params, content.Rows = useDataSet(content.Params, content.Rows, *override, uses)
	}
	if err := attachShared(ctx, q, projectID, content.Steps); err != nil {
		return runContent{}, nil, err
	}
	if err := attachSharedPreconds(ctx, q, projectID, content.Preconditions); err != nil {
		return runContent{}, nil, err
	}
	folder, err := loadFolderPreconds(ctx, q, projectID, folderID, true)
	if err != nil {
		return runContent{}, nil, err
	}
	snap := runContent{Preconditions: []api.RunPrecondition{}, Params: content.Params, Steps: []api.RunStep{}}

	// The definitions that the texts mention. Each text names them with the
	// links of its owner: the case version, a folder, a shared step version or
	// the data set of the rows.
	var key string
	if err := q.QueryRow(ctx, `select key from projects where id = $1`, projectID).Scan(&key); err != nil {
		return runContent{}, nil, err
	}
	sharedVersion := map[int]int64{}
	owners := map[string][]int64{}
	if draft == nil {
		owners[ownerCaseVersion] = []int64{versionID}
	} else {
		versionID = 0 // the owner of the texts of the draft (addDraft)
	}
	addShared := func(steps []api.Step) error {
		for _, st := range steps {
			if st.Shared == nil {
				continue
			}
			if _, ok := sharedVersion[st.Shared.Number]; ok {
				continue
			}
			var svid int64
			if err := q.QueryRow(ctx, `select current_version_id from shared_steps where project_id = $1 and number = $2`,
				projectID, st.Shared.Number).Scan(&svid); err != nil {
				return err
			}
			sharedVersion[st.Shared.Number] = svid
			owners[ownerShared] = append(owners[ownerShared], svid)
		}
		return nil
	}
	if err := addShared(content.Steps); err != nil {
		return runContent{}, nil, err
	}
	for _, p := range content.Preconditions {
		if err := addShared(p.Steps); err != nil {
			return runContent{}, nil, err
		}
	}
	for _, p := range folder {
		owners[ownerFolder] = append(owners[ownerFolder], p.FolderID)
		if err := addShared(p.Steps); err != nil {
			return runContent{}, nil, err
		}
	}
	// The rows come from the case version, from the data set of the case, or
	// from the data set of the run (useDataSet): a mention in a row takes the
	// link of the first of them that has one.
	type rowSource struct {
		col string
		id  int64
	}
	rowSources := []rowSource{}
	for _, set := range []*int64{content.DataSetID, overrideID(override)} {
		if set != nil {
			owners[ownerDataSet] = append(owners[ownerDataSet], *set)
			rowSources = append(rowSources, rowSource{ownerDataSet, *set})
		}
	}
	rowSources = append(rowSources, rowSource{ownerCaseVersion, versionID})
	rd, err := newRunDefs(ctx, q, key, owners)
	if err != nil {
		return runContent{}, nil, err
	}
	if draft != nil {
		if err := rd.addDraft(ctx, q, draft, &content); err != nil {
			return runContent{}, nil, err
		}
	}

	// writeOut gives the steps with the lines of each shared step, and keeps
	// the defaults of the parameters of the shared steps. col and owner are the
	// owner of the inline steps.
	writeOut := func(steps []api.Step, col string, owner int64) []api.RunStep {
		out := []api.RunStep{}
		for _, st := range steps {
			if st.Shared == nil {
				out = append(out, api.RunStep{Action: rd.name(col, owner, st.Action), Expected: rd.name(col, owner, st.Expected), Image: st.Image})
				continue
			}
			sv := sharedVersion[st.Shared.Number]
			for _, line := range st.Shared.Steps {
				out = append(out, api.RunStep{Action: rd.name(ownerShared, sv, line.Action), Expected: rd.name(ownerShared, sv, line.Expected),
					SharedTitle: st.Shared.Title, Image: line.Image})
			}
			for _, prm := range st.Shared.Params {
				if prm.Default == "" {
					continue
				}
				if snap.Defaults == nil {
					snap.Defaults = map[string]string{}
				}
				snap.Defaults[prm.Key] = rd.name(ownerShared, sv, prm.Default)
				if prm.Type == api.ParamSecret && !slices.Contains(snap.SecretDefaults, prm.Key) {
					snap.SecretDefaults = append(snap.SecretDefaults, prm.Key)
				}
			}
		}
		return out
	}
	// The preconditions of the folders come first, the top folder first: they are true before the ones of the case.
	for _, p := range folder {
		text := p.Text
		if !p.SharedStep {
			text = rd.name(ownerFolder, p.FolderID, text)
		}
		snap.Preconditions = append(snap.Preconditions, api.RunPrecondition{Text: text, Folder: p.FolderName, Steps: writeOut(p.Steps, ownerFolder, p.FolderID), SharedStep: p.SharedStep})
	}
	for _, p := range content.Preconditions {
		text := p.Text
		if !p.SharedStep {
			text = rd.name(ownerCaseVersion, versionID, text)
		}
		snap.Preconditions = append(snap.Preconditions, api.RunPrecondition{Text: text, Steps: writeOut(p.Steps, ownerCaseVersion, versionID), SharedStep: p.SharedStep})
	}
	snap.Steps = writeOut(content.Steps, ownerCaseVersion, versionID)
	for _, row := range content.Rows {
		for k, v := range row.Values {
			for _, src := range rowSources {
				if nv := rd.name(src.col, src.id, v); nv != v {
					v = nv
					break
				}
			}
			row.Values[k] = v
		}
	}
	snap.Definitions = rd.list()
	return snap, content.Rows, nil
}

func overrideID(d *api.DataSet) *int64 {
	if d == nil || d.ID == 0 {
		return nil
	}
	return &d.ID
}

func dataSetName(d *api.DataSet) string {
	if d == nil {
		return ""
	}
	return d.Name
}

// useDataSet gives the parameters and rows that a case runs with when the run
// has its own data set. The case takes the rows of the data set when the data
// set has each parameter of the case. A case with no parameters, or with a
// parameter that the data set does not have, keeps its own rows.
//
// The rows of the data set have no row ID of the case (number 0), so a row tag
// @KEY-TCn-2 of a test does not report for another row with the number 2. When
// the case itself uses that data set (keepNumbers), the numbers are its row IDs.
func useDataSet(params []api.Param, rows []api.DataRow, set api.DataSet, keepNumbers bool) ([]api.Param, []api.DataRow) {
	inSet := map[string]api.Param{}
	for _, p := range set.Params {
		inSet[p.Key] = p
	}
	if len(params) == 0 || len(set.Rows) == 0 {
		return params, rows
	}
	outParams := make([]api.Param, 0, len(params))
	for _, p := range params {
		sp, ok := inSet[p.Key]
		if !ok {
			return params, rows
		}
		outParams = append(outParams, sp) // the type of the data set: a secret stays a secret
	}
	outRows := make([]api.DataRow, 0, len(set.Rows))
	for _, row := range set.Rows {
		vals := map[string]string{}
		for _, p := range outParams {
			if v := row.Values[p.Key]; v != "" {
				vals[p.Key] = v
			}
		}
		number := 0
		if keepNumbers {
			number = row.Number
		}
		outRows = append(outRows, api.DataRow{RowKey: row.RowKey, Number: number, Values: vals})
	}
	return outParams, outRows
}

// runTrend gives the pass rate of the last 14 closed runs of the same run
// type, up to this run, oldest first. A run with no type is compared with the
// other runs with no type.
func (s *Server) runTrend(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	rows, err := s.pool.Query(r.Context(), runSelect+`
		where r.id in (
			select x.id from runs x join runs me on me.project_id = x.project_id and me.number = $2
			where x.project_id = $1 and x.status = 'closed' and x.type_name = me.type_name and x.number <= me.number
			order by x.number desc limit 14)`+runGroup+` order by r.number`, p.ID, number)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.TrendPoint, error) {
		_, x, err := scanRun(row)
		return trendPoint(x), err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func trendPoint(x api.RunSummary) api.TrendPoint {
	t := api.TrendPoint{Run: x.Number, Name: x.Name, RuleMet: x.RuleMet != nil && *x.RuleMet}
	if counted := x.Counts.Total - x.Counts.Skipped; counted > 0 {
		t.PassRate = math.Round(float64(x.Counts.Passed)*1000/float64(counted)) / 10
	}
	return t
}

// resultHistory gives the results of the same case in the runs before this
// one, newest first. For a case with data rows it follows the same row.
func (s *Server) resultHistory(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	resultID, _ := pathInt(r, "result")
	rows, err := s.pool.Query(r.Context(), `
		select x2.number, x2.name, rr2.status, x2.created_at
		from run_results rr join run_items i on i.id = rr.run_item_id join runs x on x.id = i.run_id
		join run_items i2 on i2.case_id = i.case_id
		join runs x2 on x2.id = i2.run_id and x2.number < x.number
		join run_results rr2 on rr2.run_item_id = i2.id
		     and ((rr.row_key is not null and rr2.row_key = rr.row_key) or (rr.row_key is null and rr2.row_position = rr.row_position))
		where rr.id = $3 and x.project_id = $1 and x.number = $2 and rr2.status <> 'untested'
		order by x2.number desc limit 5`, p.ID, number, resultID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.RowHistory])
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
