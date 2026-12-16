package server

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// The read-only views of one case: its place in the list, its test code and
// its results in the runs.

// caseNeighbors gives the place of a case in the case list, for "2 of 24" and
// the previous and next links. It takes the folder, subfolders, sort and dir of
// the list; with none, the list is the folder of the case, by number.
func (s *Server) caseNeighbors(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	number := caseNumber(r)
	q := r.URL.Query()
	var out api.CaseNeighbors
	var folderID *int64
	err := s.pool.QueryRow(ctx, `select folder_id from test_cases where project_id = $1 and number = $2`,
		p.ID, number).Scan(&folderID)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	// The list is the one of the case list: the folder of the request ("all" for all
	// folders), or the folder of the case; the sort of the request, or by number.
	own := "none"
	if folderID != nil {
		own = strconv.FormatInt(*folderID, 10)
	}
	folder := q.Get("folder")
	if _, perr := strconv.ParseInt(folder, 10, 64); folder != "" && folder != "none" && folder != "all" && perr != nil {
		writeError(w, http.StatusBadRequest, `Send folder as a folder ID, "none" or "all".`)
		return
	}
	if folder == "" {
		folder = own
	}
	var order string
	if q.Get("sort") != "" || q.Get("dir") != "" {
		o, problem := caseListOrder(q.Get("sort"), q.Get("dir"))
		if problem != "" {
			writeError(w, http.StatusBadRequest, problem)
			return
		}
		order = o
	}
	list := func(folder string, subfolders bool) ([]int, error) {
		args := []any{p.ID}
		arg := func(v any) string {
			args = append(args, v)
			return "$" + strconv.Itoa(len(args))
		}
		where := "c.project_id = $1 and c.archived_at is null"
		scope, scopeOrder, err := s.caseScope(ctx, p.ID, folder, subfolders, arg)
		if err != nil {
			return nil, err
		}
		if scope != "" {
			where += " and " + scope
		}
		by := order
		if by == "" {
			by = cmp.Or(scopeOrder, "c.number")
		}
		rows, err := s.pool.Query(ctx, `select c.number from test_cases c join case_versions v on v.id = c.current_version_id
			left join users u on u.id = v.owner_id where `+where+` order by `+by, args...)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[int])
	}
	subfolders := q.Get("subfolders") == "1"
	numbers, err := list(folder, subfolders)
	if err != nil {
		fail(w, r, err)
		return
	}
	at := slices.Index(numbers, number)
	if at < 0 && (folder != own || subfolders) {
		// The case is not in that list (it moved to another folder): its own folder.
		// An archived case is in no list: position 0.
		if numbers, err = list(own, false); err != nil {
			fail(w, r, err)
			return
		}
		at = slices.Index(numbers, number)
	}
	out.Total = len(numbers)
	if at >= 0 {
		out.Position = at + 1
		if at > 0 {
			out.Prev = &numbers[at-1]
		}
		if at < len(numbers)-1 {
			out.Next = &numbers[at+1]
		}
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
