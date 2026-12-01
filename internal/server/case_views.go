package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/github"
)

// The read-only views of one case: its place in the folder, its test code and
// its results in the runs.

func (s *Server) caseNeighbors(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var out api.CaseNeighbors
	var archived bool
	// The cases of the same folder (or with no folder), not archived.
	err := s.pool.QueryRow(r.Context(), `
		with me as (select folder_id, archived_at is not null as archived from test_cases where project_id = $1 and number = $2),
		     list as (select c.number from test_cases c, me
		              where c.project_id = $1 and c.archived_at is null and c.folder_id is not distinct from me.folder_id)
		select me.archived,
		       (select count(*) from list where number <= $2),
		       (select count(*) from list),
		       (select max(number) from list where number < $2),
		       (select min(number) from list where number > $2)
		from me`, p.ID, number).Scan(&archived, &out.Position, &out.Total, &out.Prev, &out.Next)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if archived {
		out.Position = 0 // an archived case is not in the list
	}
	writeJSON(w, http.StatusOK, out)
}

// githubFileURL gives the address of a file of the repository on GitHub, or
// "" when the project has no GitHub repository.
func githubFileURL(repoURL, file string, line *int) string {
	repo, ok := github.ParseRepo(repoURL)
	if !ok || file == "" {
		return ""
	}
	u := "https://github.com/" + repo + "/blob/HEAD/" + strings.TrimPrefix(file, "/")
	if line != nil && *line > 0 {
		u += "#L" + strconv.Itoa(*line)
	}
	return u
}

func (s *Server) caseCode(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var out api.CaseCode
	err := s.pool.QueryRow(r.Context(), `
		select code_file, code_line, code_title, code_text, sync_state from test_cases where project_id = $1 and number = $2`,
		p.ID, caseNumber(r)).Scan(&out.File, &out.Line, &out.Title, &out.Code, &out.SyncState)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	out.URL = githubFileURL(p.RepoURL, out.File, out.Line)
	if hideSecrets(r.Context(), currentUser(r).Role) && out.Code != "" {
		// A viewer never gets a secret test data value, also not inside the code.
		secrets, err := s.secretValues(r.Context(), p.ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Code = scrub(out.Code, secrets)
	}
	writeJSON(w, http.StatusOK, out)
}

// caseResults gives the results of a case in its last 50 runs, newest first.
func (s *Server) caseResults(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	var caseID int64
	err := s.pool.QueryRow(ctx, `select id from test_cases where project_id = $1 and number = $2`, p.ID, caseNumber(r)).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	rows, err := s.pool.Query(ctx, `
		select i.id, x.number, x.name, x.type_name, x.source, x.status, x.environment, x.created_at, v.version, `+itemStatus+`
		from run_items i join runs x on x.id = i.run_id join case_versions v on v.id = i.case_version_id
		where i.case_id = $1 order by x.number desc limit 50`, caseID)
	if err != nil {
		fail(w, r, err)
		return
	}
	ids := []int64{}
	at := map[int64]int{}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.CaseRunResult, error) {
		res := api.CaseRunResult{Rows: []api.CaseRowResult{}}
		var id int64
		err := row.Scan(&id, &res.Run, &res.RunName, &res.TypeName, &res.Source, &res.RunStatus, &res.Environment, &res.CreatedAt, &res.Version, &res.Status)
		at[id] = len(ids)
		ids = append(ids, id)
		return res, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	rows, err = s.pool.Query(ctx, `
		select run_item_id, row_position, coalesce(row_key::text, ''), status, coalesce(failure_label, ''), duration_ms
		from run_results where run_item_id = any($1) order by run_item_id, row_position`, ids)
	if err != nil {
		fail(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item int64
		var rr api.CaseRowResult
		if err := rows.Scan(&item, &rr.Position, &rr.RowKey, &rr.Status, &rr.FailureLabel, &rr.DurationMS); err != nil {
			fail(w, r, err)
			return
		}
		out[at[item]].Rows = append(out[at[item]].Rows, rr)
	}
	if err := rows.Err(); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
