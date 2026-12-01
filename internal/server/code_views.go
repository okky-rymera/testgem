package server

// The Automation tab of a case, and "Update from the code".

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/github"
)

// githubFileURL gives the address of a file of the repository on GitHub, on
// the branch (empty: the default branch), or "" when the project has no
// GitHub repository.
func githubFileURL(repoURL, branch, file string, line *int) string {
	repo, ok := github.ParseRepo(repoURL)
	if !ok || file == "" {
		return ""
	}
	ref := "HEAD"
	if branch != "" {
		ref = branch
	}
	// Each part of the path is escaped: a file name can have spaces, "&" or "#".
	parts := strings.Split(strings.Trim(file, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	refParts := strings.Split(ref, "/")
	for i, p := range refParts {
		refParts[i] = url.PathEscape(p)
	}
	u := "https://github.com/" + repo + "/blob/" + strings.Join(refParts, "/") + "/" + strings.Join(parts, "/")
	if line != nil && *line > 0 {
		u += "#L" + strconv.Itoa(*line)
	}
	return u
}

func (s *Server) caseCode(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := api.CaseCode{Rows: []api.CodeRow{}}
	var steps []api.CodeStep
	var vid int64
	var branch string
	err := s.pool.QueryRow(ctx, `
		select c.code_file, c.code_line, c.code_title, c.code_kind, c.code_text, c.sync_state, c.code_compare, c.code_warning,
		       c.code_steps, c.current_version_id, pr.code_branch
		from test_cases c join projects pr on pr.id = c.project_id where c.project_id = $1 and c.number = $2`,
		p.ID, caseNumber(r)).Scan(&out.File, &out.Line, &out.Title, &out.Kind, &out.Code, &out.SyncState, &out.Compare, &out.Warning,
		&steps, &vid, &branch)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	out.URL = githubFileURL(p.RepoURL, branch, out.File, out.Line)
	if out.Code != "" && len(steps) > 0 {
		content, err := loadContent(ctx, s.pool, vid)
		if err == nil {
			err = attachShared(ctx, s.pool, p.ID, content.Steps)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Rows, _ = compareSteps(out.Kind, flatSteps(content.Steps), steps)
		if out.Compare == "off" {
			// The steps show side by side, but they are not compared.
			for i := range out.Rows {
				out.Rows[i].Same = false
			}
		}
	}
	if hideSecrets(ctx, currentUser(r).Role) && out.Code != "" {
		// A viewer never gets a secret test data value, also not inside the
		// code or its step names.
		secrets, err := s.secretValues(ctx, p.ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Code = scrub(out.Code, secrets)
		for i := range out.Rows {
			for _, st := range []*api.CodeStep{out.Rows[i].Case, out.Rows[i].Code} {
				if st != nil {
					st.Action, st.Expected = scrub(st.Action, secrets), scrub(st.Expected, secrets)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// postCodeUpdate asks the AI to change the case so that it says what its test
// does. The result is a proposal in the AI inbox.
func (s *Server) postCodeUpdate(w http.ResponseWriter, r *http.Request) {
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
	var caseID int64
	var number int
	var code, compare, review, automation, file string
	err = s.pool.QueryRow(ctx, `
		select id, number, code_text, code_compare, review_state, automation, code_file from test_cases
		where project_id = $1 and number = $2 and archived_at is null`, p.ID, caseNumber(r)).Scan(&caseID, &number, &code, &compare, &review, &automation, &file)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such test case.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	switch {
	case review == "draft":
		writeError(w, http.StatusConflict, "This case is an AI draft. Accept it first.")
		return
	case code == "" || compare == "gone" || automation != "automated" || file == "":
		// A manual case can still hold the code of a test that is gone.
		writeError(w, http.StatusConflict, "testgem has no code of the test of this case. Add the tag of the case to its test, then sync the project.")
		return
	case compare == "same":
		writeError(w, http.StatusConflict, "The steps of the case follow its code already.")
		return
	}
	busy, err := s.hasOpenWork(ctx, p.ID, "drift_case", "case_id", caseID,
		`payload->>'type' = 'update' and payload->>'ver_source' = 'code_drift' and (payload->>'case_number')::int = $5`, number)
	if err != nil {
		fail(w, r, err)
		return
	}
	if busy {
		writeError(w, http.StatusConflict, "An update from the code for this case waits already. See the AI inbox.")
		return
	}
	me := currentUser(r).ID
	if err := s.enqueue(ctx, "drift_case", p.ID, &me, jobPayload{CaseID: caseID}); err != nil {
		fail(w, r, err)
		return
	}
	msg := "The AI reads the code now. Its proposal comes to the AI inbox and to the AI panel of this case."
	if st.State == "paused" {
		msg = "The request waits. The AI is paused until an admin fixes the AI key."
	}
	writeJSON(w, http.StatusAccepted, api.Queued{Message: msg})
}
