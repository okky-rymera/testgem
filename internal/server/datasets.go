package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// Data sets: test data with a name, that more than one case can use. A change
// to a data set changes each case that uses it, and makes no version of the
// case. A run copies the rows when it starts, so an open run does not change.

// loadDataSet reads a data set of the project.
func loadDataSet(ctx context.Context, q querier, projectID, id int64) (api.DataSet, error) {
	d := api.DataSet{ID: id}
	err := q.QueryRow(ctx, `
		select name, params, rows, updated_at,
		       (select count(*) from test_cases c join case_versions v on v.id = c.current_version_id where v.data_set_id = d.id)
		from data_sets d where project_id = $1 and id = $2`, projectID, id).Scan(&d.Name, &d.Params, &d.Rows, &d.UpdatedAt, &d.UsedIn)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, errField("data_set_id", "This data set does not exist.")
	}
	return d, err
}

// writeDataSet writes a data set as the answer of a change. A viewer and the
// MCP server get the mask for the secret values, as from listDataSets.
func writeDataSet(w http.ResponseWriter, r *http.Request, status int, d api.DataSet) {
	if hideSecrets(r.Context(), currentUser(r).Role) {
		maskDataSet(&d)
	}
	writeJSON(w, status, d)
}

func maskDataSet(d *api.DataSet) {
	c := api.CaseContent{Params: d.Params, Rows: d.Rows}
	maskSecrets(&c)
}

func (s *Server) listDataSets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select d.id, d.name, d.params, d.rows,
		       (select count(*) from test_cases c join case_versions v on v.id = c.current_version_id where v.data_set_id = d.id),
		       d.updated_at
		from data_sets d where d.project_id = $1 order by lower(d.name)`, currentProject(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.DataSet])
	if err != nil {
		fail(w, r, err)
		return
	}
	if hideSecrets(r.Context(), currentUser(r).Role) {
		for i := range out {
			maskDataSet(&out[i])
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// cleanDataSet checks the name, the parameters and the rows. The rules for
// the parameters and the rows are the rules of a case.
func cleanDataSet(ctx context.Context, q querier, projectID int64, in *api.DataSetInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return errField("name", "Enter a name.")
	}
	if len(in.Name) > 120 {
		return errField("name", "Use 120 characters or less.")
	}
	c := api.CaseContent{Title: in.Name, Params: in.Params, Rows: in.Rows}
	if _, err := cleanContent(ctx, q, projectID, &c, nil); err != nil {
		return err
	}
	if len(c.Params) == 0 {
		return errField("params", "A data set needs one parameter or more.")
	}
	in.Params, in.Rows = c.Params, c.Rows
	return nil
}

// nameTaken changes the database error for a name that exists into a message.
func nameTaken(err error) error {
	if isUniqueViolation(err) {
		return errField("name", "A data set with this name exists already.")
	}
	return err
}

func (s *Server) createDataSet(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.DataSetInput
	if !readJSON(w, r, &in) {
		return
	}
	var id int64
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// A new data set has no stored value to keep.
		if err := keepSecrets(&api.CaseContent{Params: in.Params, Rows: in.Rows}, api.CaseContent{}); err != nil {
			return err
		}
		if err := cleanDataSet(ctx, tx, p.ID, &in); err != nil {
			return err
		}
		ids, err := linkDataSetRows(ctx, tx, p.ID, in.Rows)
		if err != nil {
			return err
		}
		// "Make reusable" sends the rows of a case: they keep their numbers.
		rowSeq := numberDataSetRows(in.Rows, nil, 0)
		err = tx.QueryRow(ctx, `insert into data_sets (project_id, name, params, rows, row_seq, created_by) values ($1, $2, $3, $4, $5, $6) returning id`,
			p.ID, in.Name, in.Params, in.Rows, rowSeq, currentUser(r).ID).Scan(&id)
		if err != nil {
			return nameTaken(err)
		}
		if err := saveMentions(ctx, tx, ownerDataSet, id, ids); err != nil {
			return err
		}
		logActivity(ctx, tx, &p.ID, &currentUser(r).ID, fmt.Sprintf("Made the data set %q", in.Name))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	d, err := loadDataSet(r.Context(), s.pool, p.ID, id)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeDataSet(w, r, http.StatusCreated, d)
}

func (s *Server) saveDataSet(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	var in api.DataSetInput
	if !readJSON(w, r, &in) {
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		var old api.CaseContent
		var oldName string
		var rowSeq int
		err := tx.QueryRow(ctx, `select name, params, rows, row_seq from data_sets where project_id = $1 and id = $2 for update`, p.ID, id).Scan(&oldName, &old.Params, &old.Rows, &rowSeq)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such data set.")
		}
		if err != nil {
			return err
		}
		if err := s.mcpUnscrub(ctx, p.ID, &in, func(secrets []string) {
			in.Name = unscrub(in.Name, oldName, secrets)
			unscrubCase(&api.CaseContent{Params: in.Params, Rows: in.Rows}, old, secrets)
		}); err != nil {
			return err
		}
		// The same rules for secret values as in a case.
		cur := api.CaseContent{Params: in.Params, Rows: in.Rows}
		if err := keepSecrets(&cur, old); err != nil {
			return err
		}
		dropRetypedSecrets(&cur, old)
		in.Params, in.Rows = cur.Params, cur.Rows
		if err := cleanDataSet(ctx, tx, p.ID, &in); err != nil {
			return err
		}
		ids, err := linkDataSetRows(ctx, tx, p.ID, in.Rows)
		if err != nil {
			return err
		}
		rowSeq = numberDataSetRows(in.Rows, old.Rows, rowSeq)
		if _, err := tx.Exec(ctx, `update data_sets set name = $3, params = $4, rows = $5, row_seq = $6, updated_at = now() where project_id = $1 and id = $2`,
			p.ID, id, in.Name, in.Params, in.Rows, rowSeq); err != nil {
			return nameTaken(err)
		}
		if err := saveMentions(ctx, tx, ownerDataSet, id, ids); err != nil {
			return err
		}
		// Other rows: the count of the rows with no test of each automated
		// case that uses the data set changes, and the check of its tests
		// reads the values.
		rows, err := tx.Query(ctx, `
			select c.id from test_cases c join case_versions v on v.id = c.current_version_id
			where v.data_set_id = $1 and c.automation = 'automated'`, id)
		if err != nil {
			return err
		}
		cases, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if err := recheckCode(ctx, tx, cases...); err != nil {
			return err
		}
		logActivity(ctx, tx, &p.ID, &currentUser(r).ID, fmt.Sprintf("Changed the data set %q", in.Name))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	d, err := loadDataSet(r.Context(), s.pool, p.ID, id)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeDataSet(w, r, http.StatusOK, d)
}

func (s *Server) deleteDataSet(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// The lock waits for a case save that links the data set now, and it
		// stops a new link until the delete is done. So the check below sees
		// each case that uses the data set.
		if _, err := tx.Exec(ctx, `select 1 from data_sets where project_id = $1 and id = $2 for update`, p.ID, id); err != nil {
			return err
		}
		d, err := loadDataSet(ctx, tx, p.ID, id)
		if err != nil {
			return errStatus(http.StatusNotFound, "No such data set.")
		}
		if d.UsedIn > 0 {
			return errStatus(http.StatusConflict, fmt.Sprintf("%d %s this data set. Take it out of those cases first.", d.UsedIn, plural(d.UsedIn, "case uses", "cases use")))
		}
		if _, err := tx.Exec(ctx, `delete from data_sets where project_id = $1 and id = $2`, p.ID, id); err != nil {
			return err
		}
		logActivity(ctx, tx, &p.ID, &currentUser(r).ID, fmt.Sprintf("Deleted the data set %q", d.Name))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
