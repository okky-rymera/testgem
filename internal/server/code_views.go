package server

// The Automation tab of a case, and "Update from the code".

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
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
	out := api.CaseCode{Tests: []api.CaseTest{}, Rows: api.CaseTestRows{Numbers: []int{}, Untested: []int{}}, Clashes: []api.RowClash{},
		Background: []string{}, Steps: []api.CodeStep{}, PreDiffs: []api.CodeRow{}, StepDiffs: []api.CodeRow{}, Findings: []api.CodeFinding{}, Guide: []api.CodeStep{}}
	var vid, caseID int64
	var branch, automation string
	err := s.pool.QueryRow(ctx, `
		select c.id, c.sync_state, c.code_warning, c.current_version_id, pr.code_branch, c.automation
		from test_cases c join projects pr on pr.id = c.project_id
		where c.project_id = $1 and c.number = $2`,
		p.ID, caseNumber(r)).Scan(&caseID, &out.SyncState, &out.Warning, &vid, &branch, &automation)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	// The tests and the rows that they cover. A manual case shows none: its
	// tests (if a person made it manual) do not run in CI.
	tests := []caseTest{}
	if automation == "automated" {
		if tests, err = loadCaseTests(ctx, s.pool, caseID); err != nil {
			fail(w, r, err)
			return
		}
	}
	rows, err := caseRows(ctx, s.pool, caseID)
	if err != nil {
		fail(w, r, err)
		return
	}
	cover := coverOf(coversOf(tests))
	out.Rows.Total, out.Rows.Numbers, out.Rows.Unknown = len(rows), orEmpty(rows), cover.Unknown
	if len(tests) > 0 {
		out.Rows.Untested = cover.untested(rows)
		out.Clashes = rowClashes(tests, rows)
	}
	for _, t := range tests {
		ct := api.CaseTest{ID: t.ID, File: t.File, Line: t.Line, Title: t.Title, Kind: t.Kind, Compare: t.apiCompare(), Problems: t.Problems,
			Rows: []int{}, URL: githubFileURL(p.RepoURL, branch, t.File, t.Line)}
		if own := t.Cover.rows(); own == nil {
			ct.AllRows = true
		} else {
			ct.Rows = own
			ct.RowsUnknown = t.Cover.Any && len(t.Cover.ReportRows) == 0
		}
		out.Tests = append(out.Tests, ct)
	}
	// One test with its steps and its check.
	want := testParam(r)
	if want != 0 && !slices.ContainsFunc(tests, func(t caseTest) bool { return t.ID == want }) {
		respondErr(w, r, errStatus(http.StatusNotFound, "This case has no such test. Reload the page."))
		return
	}
	// From the tests above, not caseTestFor: a case in the archive shows its tests too.
	out.TestID = pickTest(tests, want)
	var byID *int64
	var byName *string
	var hash, okHash string
	var okBackground []string
	if out.TestID != 0 {
		err = s.pool.QueryRow(ctx, `
			select t.file, t.line, t.title, t.kind, t.code_text, `+testCompareCol+`, t.code_steps, t.code_background,
			       t.code_findings, t.code_note, t.code_checked_how, t.code_checked_at, u.id, u.name, t.ok_text, t.code_issue_url, t.review_pair,
			       t.code_hash, t.ok_hash, t.ok_background
			from case_tests t left join users u on u.id = t.code_checked_by where t.id = $1`, out.TestID).
			Scan(&out.File, &out.Line, &out.Title, &out.Kind, &out.Code, &out.Compare, &out.Steps, &out.Background,
				&out.Findings, &out.Note, &out.CheckedHow, &out.CheckedAt, &byID, &byName, &out.ApprovedCode, &out.IssueURL, &out.ReviewRev,
				&hash, &okHash, &okBackground)
		if err != nil {
			fail(w, r, err)
			return
		}
	}
	// The code before a Playwright test shows with the test. Only the
	// Background of a Gherkin scenario is a list of lines.
	out.Code, out.ApprovedCode = wholeTest(hash, out.Background, out.Code), wholeTest(okHash, okBackground, out.ApprovedCode)
	if out.Kind != "gherkin" {
		out.Background = []string{}
	}
	out.Findings = orEmpty(out.Findings)
	if byID != nil && byName != nil {
		out.CheckedBy = &api.UserRef{ID: *byID, Name: *byName}
	}
	if out.Compare != "differs" {
		out.Findings, out.IssueURL, out.ReviewRev = []api.CodeFinding{}, "", ""
	}
	if out.Compare == "waiting" {
		// Why the check waits: the AI works on it, or the AI cannot work.
		st, err := s.aiStatus(ctx, 0)
		if err != nil {
			fail(w, r, err)
			return
		}
		switch st.State {
		case "off":
			out.Wait = "off"
		case "paused":
			out.Wait, out.WaitReason = "paused", st.Reason
		default:
			out.Wait = "ai"
			// No task waits or runs: the last one failed, and testgem gives
			// a new one at a sync, 1 hour after the failure (waitForAI).
			var busy bool
			var failed string
			if err := s.pool.QueryRow(ctx, `
				select exists(select 1 from ai_jobs where project_id = $1 and kind = 'check_code' and payload->>'test_id' = $2::text and status in ('queued', 'running')),
				       coalesce((select error from ai_jobs where project_id = $1 and kind = 'check_code' and payload->>'test_id' = $2::text and status = 'failed'
				                 order by id desc limit 1), '')`,
				p.ID, strconv.FormatInt(out.TestID, 10)).Scan(&busy, &failed); err != nil {
				fail(w, r, err)
				return
			}
			if !busy {
				out.Wait, out.WaitReason = "failed", failed
			}
		}
	}
	out.URL = githubFileURL(p.RepoURL, branch, out.File, out.Line)
	// The differences show only when the compare is on and the code has steps.
	// The rows whose words differ. They are facts for a reader: other words
	// are no drift by themselves (the AI reads the meaning).
	if out.TestID != 0 {
		content, err := loadContent(ctx, s.pool, vid)
		if err == nil {
			err = attachShared(ctx, s.pool, p.ID, content.Steps)
		}
		var pre []casePre
		if err == nil {
			pre, err = casePres(ctx, s.pool, caseID, content)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Guide = compareSteps(content.Steps)
		if out.Code != "" && len(out.Steps) > 0 && out.Compare != "off" && out.Compare != "gone" {
			preRows, stepRows := codeDiff(out.Kind, pre, out.Guide, out.Background, out.Steps)
			out.PreDiffs, out.StepDiffs = diffsOnly(preRows, &out.SameRows), diffsOnly(stepRows, &out.SameRows)
		}
	}
	if hideSecrets(ctx, currentUser(r).Role) {
		// A viewer never gets a secret test data value, also not inside the
		// code, its step names, the lines of its Background or the guide. The
		// guide shows also when testgem did not read the code yet.
		secrets, err := s.secretValues(ctx, p.ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Code, out.ApprovedCode, out.Note = scrub(out.Code, secrets), scrub(out.ApprovedCode, secrets), scrub(out.Note, secrets)
		out.WaitReason = scrub(out.WaitReason, secrets)
		for i := range out.Findings {
			out.Findings[i].Text = scrub(out.Findings[i].Text, secrets)
		}
		for i, l := range out.Background {
			out.Background[i] = scrub(l, secrets)
		}
		scrubStep := func(st *api.CodeStep) {
			if st == nil {
				return
			}
			st.Action, st.Expected = scrub(st.Action, secrets), scrub(st.Expected, secrets)
			for i, l := range st.Lines {
				st.Lines[i] = scrub(l, secrets)
			}
		}
		for i := range out.Steps {
			scrubStep(&out.Steps[i])
		}
		for i := range out.Guide {
			scrubStep(&out.Guide[i])
		}
		for _, list := range [][]api.CodeRow{out.PreDiffs, out.StepDiffs} {
			for i := range list {
				scrubStep(list[i].Case)
				scrubStep(list[i].Code)
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// diffsOnly gives the rows that differ, each with its own copy of its steps
// (with no code lines), and counts the rows that are the same.
func diffsOnly(rows []api.CodeRow, same *int) []api.CodeRow {
	out := []api.CodeRow{}
	cp := func(st *api.CodeStep) *api.CodeStep {
		if st == nil {
			return nil
		}
		return &api.CodeStep{Action: st.Action, Expected: st.Expected, SharedNumber: st.SharedNumber}
	}
	for _, r := range rows {
		if r.Same {
			*same++
			continue
		}
		r.Case, r.Code = cp(r.Case), cp(r.Code)
		out = append(out, r)
	}
	return out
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
	testID, err := caseTestFor(ctx, s.pool, p.ID, caseNumber(r), testParam(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	var caseID, vid int64
	var number int
	var code, compare, review, automation, file, kind string
	var codeSteps []api.CodeStep
	var background []string
	err = s.pool.QueryRow(ctx, `
		select c.id, c.number, coalesce(t.code_text, ''), coalesce(t.code_compare, ''), c.review_state, c.automation, coalesce(t.file, ''),
		       coalesce(t.kind, ''), coalesce(t.code_steps, '[]'), coalesce(t.code_background, '[]'), c.current_version_id
		from test_cases c left join case_tests t on t.case_id = c.id and t.id = $3
		where c.project_id = $1 and c.number = $2 and c.archived_at is null`, p.ID, caseNumber(r), testID).
		Scan(&caseID, &number, &code, &compare, &review, &automation, &file, &kind, &codeSteps, &background, &vid)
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
		writeError(w, http.StatusConflict, "The test follows the case already.")
		return
	case kind == "":
		// After the upgrade, a scenario waits for the sync to read its Background.
		writeError(w, http.StatusConflict, "testgem did not compare this case with its code yet. Sync the project, then try again.")
		return
	case compare == "":
		writeError(w, http.StatusConflict, "The check of this test waits for the AI. Try again when the case shows its result.")
		return
	case compare == "off":
		writeError(w, http.StatusConflict, "The check of this kind of test is off in the project settings.")
		return
	}
	// A precondition of a folder that the Background does not have is the
	// only difference: the update cannot change a folder, so say it now.
	content, err := loadContent(ctx, s.pool, vid)
	var pres []casePre
	if err == nil {
		err = attachShared(ctx, s.pool, p.ID, content.Steps)
	}
	if err == nil {
		pres, err = casePres(ctx, s.pool, caseID, content)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	preRows, stepRows := codeDiff(kind, pres, compareSteps(content.Steps), background, codeSteps)
	if gaps := folderPreGaps(preRows); len(gaps) > 0 && allSame(stepRows) && !ownPreDiffers(preRows) {
		writeError(w, http.StatusConflict, folderOnlyMessage(gaps))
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
	if err := s.enqueue(ctx, "drift_case", p.ID, &me, jobPayload{CaseID: caseID, TestID: testID}); err != nil {
		fail(w, r, err)
		return
	}
	msg := "The AI reads the code now. Its proposal comes to the AI inbox and to the AI panel of this case."
	if st.State == "paused" {
		msg = "The request waits. The AI is paused until an admin fixes the AI key."
	}
	writeJSON(w, http.StatusAccepted, api.Queued{Message: msg})
}
