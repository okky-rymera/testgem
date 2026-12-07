package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// "Fill with AI": the AI suggests data rows for a case. The AI gets the rows
// that the case has, without the values of the secret parameters. A
// suggestion changes nothing: a person adds the row to the case in the
// editor, and saves the case.

// maxRowSuggestions is how many rows one request can give.
const maxRowSuggestions = 5

// rowsWaiting says if the AI still works on rows for the case.
const rowsWaiting = `exists (select 1 from ai_jobs j where j.kind = 'suggest_rows' and j.status in ('queued', 'running')
	and (j.payload->>'case_id')::bigint = c.id)`

func (s *Server) listRowSuggestions(w http.ResponseWriter, r *http.Request) {
	out, err := s.readRowSuggestions(r.Context(), currentProject(r).ID, caseNumber(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readRowSuggestions(ctx context.Context, projectID int64, number int) (api.RowSuggestions, error) {
	out := api.RowSuggestions{Rows: []api.RowSuggestion{}}
	var caseID int64
	err := s.pool.QueryRow(ctx, `select c.id, `+rowsWaiting+` from test_cases c where c.project_id = $1 and c.number = $2`,
		projectID, number).Scan(&caseID, &out.Waiting)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, errStatus(http.StatusNotFound, "No such test case.")
	}
	if err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `select id, vals, why from row_suggestions where case_id = $1 and status = 'pending' order by id`, caseID)
	if err != nil {
		return out, err
	}
	out.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.RowSuggestion])
	return out, err
}

// postRowSuggestions asks the AI for rows. The answer comes later, from the worker.
func (s *Server) postRowSuggestions(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	st, err := s.aiStatus(ctx, 0)
	if err != nil {
		fail(w, r, err)
		return
	}
	if st.State == "off" {
		writeError(w, http.StatusConflict, "The AI is off. An admin must add an AI key in Admin › AI.")
		return
	}
	var caseID, vid int64
	var waiting bool
	err = s.pool.QueryRow(ctx, `
		select c.id, c.current_version_id, `+rowsWaiting+` from test_cases c
		where c.project_id = $1 and c.number = $2 and c.archived_at is null`, p.ID, caseNumber(r)).Scan(&caseID, &vid, &waiting)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such test case.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	content, err := loadContent(ctx, s.pool, vid)
	if err != nil {
		fail(w, r, err)
		return
	}
	switch {
	case content.DataSetID != nil:
		// The rows of a data set belong to each case that uses it.
		writeError(w, http.StatusConflict, "This case uses a data set. The AI suggests rows only for the own test data of a case.")
		return
	case !slices.ContainsFunc(content.Params, func(p api.Param) bool { return p.Type != api.ParamSecret }):
		writeError(w, http.StatusConflict, "Add a parameter that is not a secret first, and save the case. The AI fills the values of the parameters.")
		return
	}
	if !waiting {
		me := currentUser(r).ID
		if err := s.enqueue(ctx, "suggest_rows", p.ID, &me, jobPayload{CaseID: caseID}); err != nil {
			fail(w, r, err)
			return
		}
	}
	msg := "The AI looks for rows now. They show below the test data in about a minute."
	if st.State == "paused" {
		msg = "The request waits. The AI is paused until an admin fixes the AI key."
	}
	writeJSON(w, http.StatusAccepted, api.Queued{Message: msg})
}

// decideRowSuggestion marks a suggested row as added to the case, or as
// dismissed. The row itself goes into the case with the next save of the case.
func (s *Server) decideRowSuggestion(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	var in api.RowSuggestionDecide
	if !readJSON(w, r, &in) {
		return
	}
	if in.Status != "added" && in.Status != "dismissed" {
		respondErr(w, r, errField("status", "Choose to add the row or to dismiss it."))
		return
	}
	tag, err := s.pool.Exec(r.Context(), `
		update row_suggestions g set status = $4 from test_cases c
		where g.id = $3 and g.case_id = c.id and c.project_id = $1 and c.number = $2 and g.status = 'pending'`,
		p.ID, caseNumber(r), id, in.Status)
	if err != nil {
		fail(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "This suggestion is not there any more.")
		return
	}
	out, err := s.readRowSuggestions(r.Context(), p.ID, caseNumber(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// rowsForModel writes the test data of a case as text for the model. A
// secret parameter shows as a name only: its values never go to the model.
func rowsForModel(c api.CaseContent) string {
	var b strings.Builder
	b.WriteString("Parameters:\n")
	for _, p := range c.Params {
		switch p.Type {
		case api.ParamSecret:
			fmt.Fprintf(&b, "- %s (secret: do not give a value for it)\n", p.Key)
		case api.ParamList:
			fmt.Fprintf(&b, "- %s (one of: %s)\n", p.Key, strings.Join(p.Options, " | "))
		default:
			fmt.Fprintf(&b, "- %s\n", p.Key)
		}
	}
	b.WriteString("\nRows that the case has now:\n")
	if len(c.Rows) == 0 {
		b.WriteString("(none)\n")
	}
	for i, row := range c.Rows {
		parts := []string{}
		for _, p := range c.Params {
			if p.Type != api.ParamSecret {
				parts = append(parts, fmt.Sprintf("%s = %q", p.Key, row.Values[p.Key]))
			}
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, strings.Join(parts, ", "))
	}
	return b.String()
}

type aiRows struct {
	Rows []struct {
		Values []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"values"`
		Why string `json:"why"`
	} `json:"rows"`
}

var rowsSc = obj([]string{"rows"}, map[string]any{
	"rows": map[string]any{"type": "array", "items": obj([]string{"values", "why"}, map[string]any{
		"values": map[string]any{"type": "array", "items": obj([]string{"name", "value"}, map[string]any{"name": str, "value": str})},
		"why":    str,
	})},
})

// cleanSuggestedRows keeps what the case can use of the rows of the model: a
// value for a parameter of the case that is not a secret, and that is an
// option when the parameter is a list. A row with no value, or with the
// values of a row that the case has already, is left out.
func cleanSuggestedRows(c api.CaseContent, in aiRows) []api.RowSuggestion {
	params := map[string]api.Param{}
	for _, p := range c.Params {
		params[p.Key] = p
	}
	same := func(a, b map[string]string) bool {
		for _, p := range c.Params {
			if p.Type != api.ParamSecret && a[p.Key] != b[p.Key] {
				return false
			}
		}
		return true
	}
	out := []api.RowSuggestion{}
	for _, row := range in.Rows {
		vals := map[string]string{}
		for _, v := range row.Values {
			p, ok := params[v.Name]
			value := strings.TrimSpace(v.Value)
			if !ok || p.Type == api.ParamSecret || value == "" || (p.Type == api.ParamList && !slices.Contains(p.Options, value)) {
				continue
			}
			vals[v.Name] = cut(value, 500)
		}
		dup := len(vals) == 0
		for _, have := range c.Rows {
			dup = dup || same(have.Values, vals)
		}
		for _, have := range out {
			dup = dup || same(have.Values, vals)
		}
		if !dup && len(out) < maxRowSuggestions {
			out = append(out, api.RowSuggestion{Values: vals, Why: cut(strings.TrimSpace(row.Why), 300)})
		}
	}
	return out
}

func (s *Server) jobSuggestRows(ctx context.Context, j job, call *aiCall) error {
	var vid int64
	var key string
	var number int
	err := s.pool.QueryRow(ctx, `
		select c.current_version_id, c.number, p.key from test_cases c join projects p on p.id = c.project_id
		where c.id = $1 and c.archived_at is null`, j.Payload.CaseID).Scan(&vid, &number, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the case is gone
	}
	if err != nil {
		return err
	}
	c, err := loadContent(ctx, s.pool, vid)
	if err != nil {
		return err
	}
	if c.DataSetID != nil || len(c.Params) == 0 {
		return nil // the case changed after the request
	}
	if err := attachShared(ctx, s.pool, j.ProjectID, c.Steps); err != nil {
		return err
	}
	var steps strings.Builder
	n := 0
	for _, st := range c.Steps {
		lines := []api.SharedLine{{Action: st.Action, Expected: st.Expected}}
		if st.Shared != nil {
			lines = st.Shared.Steps
		}
		for _, l := range lines {
			n++
			fmt.Fprintf(&steps, "%d. %s -> %s\n", n, l.Action, orNone(l.Expected))
		}
	}
	system := `You help a tester to find test data for one manual test case. The case runs one time for each data row.
Suggest up to ` + fmt.Sprint(maxRowSuggestions) + ` new rows that test something that the rows of the case do not test yet: a boundary value, a negative path, another type of input.
Give a value for each parameter that is not a secret. For a list parameter, use one of its options. Do not repeat a row that the case has.
"why" is one short sentence that says what the row tests. Give no rows when the case has enough.`
	pre, err := modelPreconds(ctx, s.pool, j.ProjectID, j.Payload.CaseID, c)
	if err != nil {
		return err
	}
	user := fmt.Sprintf("Case %s: %s\nPreconditions:\n%s\nSteps:\n%s\n%s", caseKey(key, number), c.Title, pre, steps.String(), rowsForModel(c))
	var out aiRows
	if err := call.ask(ctx, system, user, rowsSc, &out); err != nil {
		return err
	}
	rows := cleanSuggestedRows(c, out)
	return s.inTx(ctx, func(tx pgx.Tx) error {
		// The new answer replaces the suggestions that nobody decided.
		if _, err := tx.Exec(ctx, `delete from row_suggestions where case_id = $1 and status = 'pending'`, j.Payload.CaseID); err != nil {
			return err
		}
		for _, row := range rows {
			if _, err := tx.Exec(ctx, `insert into row_suggestions (case_id, vals, why) values ($1, $2, $3)`, j.Payload.CaseID, row.Values, row.Why); err != nil {
				return err
			}
		}
		logActivity(ctx, tx, &j.ProjectID, nil, fmt.Sprintf("Suggested %d data %s for %s", len(rows), plural(len(rows), "row", "rows"), caseKey(key, number)))
		return nil
	})
}
