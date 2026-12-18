package server

// The list of a run page. A run can have more than 1000 cases, and the full
// run (GET /runs/{number}) has the steps of each one. The run page asks for
// the cases with a short line each (getRunList), and for the steps of the
// case that is open (getRunItem).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

func (s *Server) getRunList(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	id, run, err := s.runHead(r.Context(), p, int(number))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	out := api.RunList{RunSummary: run.RunSummary, ProjectKey: run.ProjectKey, AISummary: run.AISummary}
	if out.Items, err = s.runListItems(r.Context(), id, run.Status == "closed"); err != nil {
		fail(w, r, err)
		return
	}
	tree, err := s.loadCaseFolders(r.Context(), p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out.Folders = sortByFolder(out.Items, tree)
	writeFresh(w, r, out)
}

func (s *Server) getRunItem(w http.ResponseWriter, r *http.Request) {
	number, _ := pathInt(r, "number")
	itemID, _ := pathInt(r, "item")
	var id int64
	err := s.pool.QueryRow(r.Context(), `select id from runs where project_id = $1 and number = $2`, currentProject(r).ID, number).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such run.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	var items []api.RunItem
	if itemID != 0 { // 0 is "all cases" for runItems
		if items, err = s.runItems(r.Context(), id, itemID, currentUser(r).Role); err != nil {
			fail(w, r, err)
			return
		}
	}
	if len(items) == 0 {
		writeError(w, http.StatusNotFound, "This case is not in the run.")
		return
	}
	writeJSON(w, http.StatusOK, items[0])
}

// runListItems gives the cases of a run with their results, by position.
// report adds what the report of a closed run shows: the notes and the tests.
func (s *Server) runListItems(ctx context.Context, runID int64, report bool) ([]api.RunListItem, error) {
	_, names, err := s.userNames(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		select i.id, c.number, i.title, c.folder_id, i.assignee_id, `+itemStatus+`, i.quarantined
		from run_items i join test_cases c on c.id = i.case_id
		where i.run_id = $1 order by i.position`, runID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RunListItem, error) {
		it := api.RunListItem{Results: []api.RunListResult{}}
		var assignee *int64
		err := row.Scan(&it.ID, &it.CaseNumber, &it.Title, &it.FolderID, &assignee, &it.Status, &it.Quarantined)
		it.Assignee = userRef(names, assignee)
		return it, err
	})
	if err != nil {
		return nil, err
	}
	index := map[int64]int{}
	for i, it := range items {
		index[it.ID] = i
	}

	var itemID int64
	var res api.RunListResult
	columns := `rr.run_item_id, rr.id, rr.row_position, rr.row_number, rr.status, rr.source, rr.flaky, rr.failure_label, rr.issue_url`
	into := []any{&itemID, &res.ID, &res.RowPosition, &res.RowNumber, &res.Status, &res.Source, &res.Flaky, &res.FailureLabel, &res.IssueURL}
	if report {
		columns += `, rr.actual, rr.tests`
		into = append(into, &res.Actual, &res.Tests)
	}
	rows, err = s.pool.Query(ctx, `
		select `+columns+` from run_results rr join run_items i on i.id = rr.run_item_id
		where i.run_id = $1 order by rr.run_item_id, rr.row_position`, runID)
	if err != nil {
		return nil, err
	}
	_, err = pgx.ForEachRow(rows, into, func() error {
		for i := range res.Tests {
			res.Tests[i].Error = ""
		}
		it := &items[index[itemID]]
		it.Results = append(it.Results, res)
		// The scan targets are used again for the next row.
		res.FailureLabel, res.Tests = nil, nil
		return nil
	})
	return items, err
}

// sortByFolder puts the cases in the order of the folder tree: the own cases
// of a folder, then the ones of the folders inside it, and the cases with no
// folder last. The cases of one folder keep their order. It gives the folders
// that have a case, with the folders above them, in the same order.
func sortByFolder(items []api.RunListItem, tree caseFolders) []api.RunFolder {
	has := map[int64]bool{}
	for _, it := range items {
		// The check of has also ends a broken loop of parents.
		for id := it.FolderID; id != nil && !has[*id]; {
			f := tree.byID[*id]
			if f == nil {
				break
			}
			has[*id] = true
			id = f.ParentID
		}
	}
	out := []api.RunFolder{}
	place := map[int64]int{}
	var walk func(f *api.SearchFolder)
	walk = func(f *api.SearchFolder) {
		if _, seen := place[f.ID]; seen || !has[f.ID] {
			return
		}
		place[f.ID] = len(out)
		out = append(out, api.RunFolder{ID: f.ID, ParentID: f.ParentID, Name: f.Name})
		for _, id := range tree.children[f.ID] {
			walk(tree.byID[id])
		}
	}
	for i := range tree.list {
		if tree.list[i].ParentID == nil {
			walk(&tree.list[i])
		}
	}
	at := func(it api.RunListItem) int {
		if it.FolderID != nil {
			if n, ok := place[*it.FolderID]; ok {
				return n
			}
		}
		return len(out)
	}
	sort.SliceStable(items, func(a, b int) bool { return at(items[a]) < at(items[b]) })
	return out
}

// writeFresh writes v with a tag of its content (ETag). A browser that asks
// again with the tag gets 304 and no content when nothing changed. A request
// with an API token gets no tag: guardToken changes the content after this.
func writeFresh(w http.ResponseWriter, r *http.Request, v any) {
	if fromMCP(r.Context()) != nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		fail(w, r, err)
		return
	}
	sum := sha256.Sum256(raw)
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	// Weak (W/): a proxy that compresses the answer keeps a weak tag.
	w.Header().Set("ETag", "W/"+tag)
	// The browser keeps no copy: the run page keeps the last answer itself.
	w.Header().Set("Cache-Control", "no-store")
	if strings.TrimPrefix(r.Header.Get("If-None-Match"), "W/") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}
