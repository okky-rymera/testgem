package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/testgem/testgem/internal/api"
)

// previewCase gives the draft of the case editor as a run would copy it now:
// the preconditions of the folders first, the shared steps written out, the
// mentions with their run names, and one untested result for each data row.
// It saves nothing. The draft goes through the checks of a save, but an empty
// title is allowed.
func (s *Server) previewCase(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	var in api.CasePreviewInput
	if !readJSON(w, r, &in) {
		return
	}
	it := api.RunItem{Automation: "manual", Status: "untested", LeftOutRows: []int{}}
	var caseID, versionID int64
	place := "new case"
	if in.Number != nil {
		err := s.pool.QueryRow(ctx, `
			select c.id, v.id, v.version, c.automation from test_cases c join case_versions v on v.id = c.current_version_id
			where c.project_id = $1 and c.number = $2`, p.ID, *in.Number).Scan(&caseID, &versionID, &it.CaseVersion, &it.Automation)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "No such test case.")
			return
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		it.CaseNumber = *in.Number
		place = caseKey(p.Key, *in.Number)
	}
	if in.FolderID != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `select exists(select 1 from folders where id = $1 and project_id = $2 and kind = 'case')`,
			*in.FolderID, p.ID).Scan(&ok); err != nil {
			fail(w, r, err)
			return
		}
		if !ok {
			respondErr(w, r, errField("folder_id", "This folder is not a folder of cases of this project."))
			return
		}
	}

	c := in.CaseContent
	// The stored preconditions of the case, as a save keeps them: a text that
	// was saved before a limit came in passes its checks.
	var old api.CaseContent
	if versionID != 0 {
		var err error
		if old, err = loadContent(ctx, s.pool, versionID); err != nil {
			fail(w, r, err)
			return
		}
	}
	if c.Definitions == nil && caseID != 0 {
		// No list: the definitions of the case, as a save keeps them.
		defs, err := currentCaseDefs(ctx, s.pool, caseID)
		if err != nil {
			fail(w, r, err)
			return
		}
		c.Definitions = defs
	}
	untitled := strings.TrimSpace(c.Title) == ""
	if untitled {
		c.Title = "-" // a draft with no title yet: the screen says "Untitled case"
	}
	if _, err := cleanContent(ctx, s.pool, p.ID, &c, old.Preconditions); err != nil {
		respondErr(w, r, err)
		return
	}
	if untitled {
		c.Title = ""
	}
	if c.Definitions == nil {
		c.Definitions = []api.Definition{}
	}
	if caseID != 0 {
		if err := keepOwnMentions(ctx, s.pool, caseID, old, &c); err != nil {
			fail(w, r, err)
			return
		}
	}
	dl, err := draftScope(ctx, s.pool, p.ID, caseID, in.FolderID, c.Definitions, place)
	if err != nil {
		fail(w, r, err)
		return
	}
	snap, rows, err := runCopy(ctx, s.pool, p.ID, in.FolderID, 0, dl, c, nil)
	if err != nil {
		respondErr(w, r, err)
		return
	}

	it.Title, it.Priority = c.Title, c.Priority
	it.Preconditions, it.Steps, it.Params = snap.Preconditions, snap.Steps, snap.Params
	if it.Defaults = snap.Defaults; it.Defaults == nil {
		it.Defaults = map[string]string{}
	}
	it.Definitions = snap.Definitions
	result := func(pos, number int, key *string, values map[string]string) api.RunResult {
		return api.RunResult{RowPosition: pos, RowNumber: number, RowKey: key, Values: values, Status: "untested", StepMarks: map[string]string{},
			PreMarks: map[string]string{}, Source: "manual", Attachments: []api.Attachment{}, Tests: []api.PlaywrightTest{}}
	}
	it.Results = []api.RunResult{}
	for i, row := range rows {
		key := row.RowKey
		it.Results = append(it.Results, result(i, row.Number, &key, row.Values))
	}
	if len(it.Results) == 0 {
		it.Results = append(it.Results, result(0, 0, nil, map[string]string{}))
	}
	if hideSecrets(ctx, currentUser(r).Role) {
		maskItemSecrets(&it, snap.SecretDefaults)
	}
	writeJSON(w, http.StatusOK, it)
}
