package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

const undoDays = 7

type issueRef struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

type sharedUse struct {
	CaseNumber int `json:"case_number"`
	From       int `json:"from"`  // index of the first step
	Count      int `json:"count"` // how many steps
}

// sugPayload is the proposed change of a suggestion. Type says which fields
// are in use.
type sugPayload struct {
	// Type: case (a draft case waits), label (failure labels), update (new
	// content for a case), deleted (the test of a case is gone), shared
	// (steps that repeat become a shared step), review (the changed test of
	// a case waits for a person: CodeHash is the pair of code and guide that
	// the warning is about, see code_check.go).
	Type string `json:"type"`

	CaseNumber int `json:"case_number,omitempty"`
	// TestID is the test of the case that a review, a deleted or a
	// code_drift update is about (case_tests). 0 in a proposal from before
	// a case had more than one test: its first test.
	TestID int64     `json:"test_id,omitempty"`
	Issue  *issueRef `json:"issue,omitempty"`

	RunNumber int      `json:"run_number,omitempty"`
	Label     string   `json:"label,omitempty"`
	ResultIDs []int64  `json:"result_ids,omitempty"`
	Cases     []string `json:"cases,omitempty"` // "CHK-TC12 Title", for the screen

	BaseVersion int              `json:"base_version,omitempty"`
	Content     *api.CaseContent `json:"content,omitempty"`
	CodeHash    string           `json:"code_hash,omitempty"`
	VerSource   string           `json:"ver_source,omitempty"` // code_drift | story_change

	File string `json:"file,omitempty"`

	// Redo is the job that made this proposal. When the case changes before a
	// person decides, the proposal is out of date. testgem then drops it and
	// runs the job again on the new version of the case.
	RedoKind string      `json:"redo_kind,omitempty"`
	Redo     *jobPayload `json:"redo,omitempty"`

	SharedTitle string           `json:"shared_title,omitempty"`
	Steps       []api.SharedLine `json:"steps,omitempty"`
	Uses        []sharedUse      `json:"uses,omitempty"`
}

// sugResult is what an accept changed. The undo needs it.
type sugResult struct {
	FromVersion  int    `json:"from_version,omitempty"`
	ToVersion    int    `json:"to_version,omitempty"`
	SharedNumber int    `json:"shared_number,omitempty"`
	OldFile      string `json:"old_file,omitempty"`
	OldLine      *int   `json:"old_line,omitempty"`
	// Test is the test that the accept of "the test is gone" removed, for
	// the undo. An accept from before 2026-12-21 has only OldFile and OldLine.
	Test *removedTest `json:"test,omitempty"`
	// CheckID is the row of the log of checks that the accept wrote, when it
	// approved the code of a test. The undo takes that approval back.
	CheckID int64 `json:"check_id,omitempty"`
}

type suggestion struct {
	ID         int64
	ProjectID  int64
	Kind       string
	Title      string
	Confidence *int
	Status     string
	Payload    sugPayload
	Result     sugResult
	UndoUntil  *time.Time
}

var labelNames = map[string]string{"product_bug": "Product bug", "test_issue": "Test issue", "environment": "Environment"}

// kindNames are the kinds of proposals in words.
var kindNames = map[string]string{"draft": "case drafts", "gap": "coverage gaps", "stale": "story changes", "label": "failure labels", "dup": "duplicates", "drift": "code drift"}

// ruleKind gives the name of the auto-accept rule for a proposal. The rule
// follows what the accept does, not where the proposal came from. An empty
// name means that a person always decides.
func ruleKind(p sugPayload) string {
	switch p.Type {
	case "case":
		return "draft" // a new case, also when it comes from an issue or from a test with no case
	case "label":
		return "label"
	case "shared":
		return "dup"
	case "update":
		if p.VerSource == "code_drift" {
			// An update of the case from the code says that the test is right
			// and the case is old. That approves the test, so a person
			// always decides it (owner, 2026-12-21).
			return ""
		}
		return "stale"
	}
	// "deleted": the test can have moved to another file, so a person looks.
	// "review": a warning about a changed test is for a person by its nature.
	return ""
}

// addSuggestion stores a proposal. Then it applies the auto-accept rule of
// its kind.
func (s *Server) addSuggestion(ctx context.Context, projectID int64, kind, title, why, source, sourceURL, model string, confidence *int, payload sugPayload) error {
	var id int64
	if err := s.pool.QueryRow(ctx, `
		insert into ai_suggestions (project_id, kind, title, why, source, source_url, model, confidence, payload)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9) returning id`,
		projectID, kind, title, why, source, sourceURL, model, confidence, payload).Scan(&id); err != nil {
		return err
	}
	cfg, err := s.aiConfig(ctx)
	if err != nil {
		return err
	}
	rule, ok := cfg.Rules[ruleKind(payload)]
	if !ok || rule.Locked || rule.Mode == "ask" {
		return nil
	}
	if rule.MinConfidence > 0 && (confidence == nil || *confidence < rule.MinConfidence) {
		return nil
	}
	// An auto-accept that fails is not an error of the job. The proposal
	// stays in the inbox for a person.
	if err := s.decide(ctx, projectID, id, nil, "accept", nil); err != nil {
		var he *httpError
		if !errors.As(err, &he) {
			return err
		}
		return nil
	}
	// "Accept and notify": the change is done, and a notice waits in the
	// inbox until a person marks it as seen.
	if rule.Mode == "notify" {
		_, err = s.pool.Exec(ctx, `update ai_suggestions set notice = true where id = $1 and status = 'auto_accepted'`, id)
	}
	return err
}

func loadSuggestion(ctx context.Context, tx pgx.Tx, projectID, id int64) (suggestion, error) {
	g := suggestion{ID: id, ProjectID: projectID}
	err := tx.QueryRow(ctx, `
		select kind, title, confidence, status, payload, result, undo_until from ai_suggestions
		where id = $1 and project_id = $2 for update`, id, projectID).
		Scan(&g.Kind, &g.Title, &g.Confidence, &g.Status, &g.Payload, &g.Result, &g.UndoUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errStatus(http.StatusNotFound, "No such proposal.")
	}
	return g, err
}

// decide accepts, rejects or undoes a proposal. user is nil when an
// auto-accept rule decides.
//
// edit is what a person changed in the proposal before the accept ("Edit
// first"), or nil. Only an accept of a proposal that updates a case takes it.
func (s *Server) decide(ctx context.Context, projectID, id int64, user *int64, action string, edit *api.SuggestionEdit) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		g, err := loadSuggestion(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		var key string
		if err := tx.QueryRow(ctx, `select key from projects where id = $1`, projectID).Scan(&key); err != nil {
			return err
		}
		status := ""
		switch action {
		case "accept":
			if g.Status != "pending" {
				return errStatus(http.StatusConflict, "This proposal is not waiting any more. Reload the inbox.")
			}
			if edit != nil && g.Payload.Type != "update" {
				return errStatus(http.StatusConflict, "Only a proposal that updates a case can be changed before the accept. Open the case to change it.")
			}
			if g.Result, err = applySuggestion(ctx, tx, key, g, user, edit); err != nil {
				return err
			}
			status = "accepted"
			if user == nil {
				status = "auto_accepted"
			}
		case "reject":
			if g.Status != "pending" {
				return errStatus(http.StatusConflict, "This proposal is not waiting any more. Reload the inbox.")
			}
			if g.Payload.Type == "review" {
				return errStatus(http.StatusConflict, "A warning about a test has no reject. Say that the test is fine, update the case from the code, or raise an issue to change the test.")
			}
			if g.Payload.Type == "case" {
				// The draft case leaves the lists. Its number is not used again.
				if _, err := tx.Exec(ctx, `update test_cases set archived_at = now() where project_id = $1 and number = $2`,
					projectID, g.Payload.CaseNumber); err != nil {
					return err
				}
			}
			status = "rejected"
		case "undo":
			if g.Status != "accepted" && g.Status != "auto_accepted" {
				return errStatus(http.StatusConflict, "Only an accepted proposal can be undone.")
			}
			if g.UndoUntil == nil || g.UndoUntil.Before(time.Now()) {
				return errStatus(http.StatusConflict, fmt.Sprintf("The %d days for an undo are over. Change it by hand.", undoDays))
			}
			if err := undoSuggestion(ctx, tx, key, g, user); err != nil {
				return err
			}
			status = "undone"
		default:
			return errStatus(http.StatusBadRequest, "No such action.")
		}
		if _, err := tx.Exec(ctx, `
			update ai_suggestions set status = $2, result = $3, decided_by = $4, decided_at = now(),
				undo_until = case when $2 in ('accepted', 'auto_accepted') then now() + make_interval(days => $5) else undo_until end
			where id = $1`, id, status, g.Result, user, undoDays); err != nil {
			return err
		}
		verb := map[string]string{"accepted": "accepted", "auto_accepted": "accepted automatically", "rejected": "rejected", "undone": "undid"}[status]
		text := fmt.Sprintf("%s the AI proposal: %s", strings.ToUpper(verb[:1])+verb[1:], g.Title)
		if user == nil {
			text = "An auto-accept rule accepted the AI proposal: " + g.Title
		}
		logActivity(ctx, tx, &projectID, user, text)
		return nil
	})
}

// aiMeta makes the version data for a change that the AI wrote and a person
// or a rule accepted.
func aiMeta(source, summary, why string, user *int64) versionMeta {
	m := versionMeta{AuthorKind: "ai", Source: source, Acceptance: "accepted", AcceptedBy: user, Summary: summary, Why: why}
	if user == nil {
		m.Acceptance = "auto_accepted"
	}
	return m
}

func applySuggestion(ctx context.Context, tx pgx.Tx, key string, g suggestion, user *int64, edit *api.SuggestionEdit) (sugResult, error) {
	p := g.Payload
	res := sugResult{}
	acceptance := "accepted"
	if user == nil {
		acceptance = "auto_accepted"
	}
	switch p.Type {
	case "case":
		var caseID int64
		err := tx.QueryRow(ctx, `
			update test_cases set review_state = 'accepted' where project_id = $1 and number = $2 and archived_at is null
			returning id`, g.ProjectID, p.CaseNumber).Scan(&caseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return res, errStatus(http.StatusConflict, "The draft case is not there any more. Reject this proposal.")
		}
		if err != nil {
			return res, err
		}
		if _, err := tx.Exec(ctx, `
			update case_versions set acceptance = $2, accepted_by = $3,
				undo_until = case when $2 = 'auto_accepted' then now() + make_interval(days => $4) end
			where case_id = $1 and acceptance = 'pending'`, caseID, acceptance, user, undoDays); err != nil {
			return res, err
		}
		if p.Issue != nil {
			if _, err := tx.Exec(ctx, `
				insert into case_issues (case_id, repo, number, title, state, url) values ($1, $2, $3, $4, 'open', $5)
				on conflict do nothing`, caseID, p.Issue.Repo, p.Issue.Number, p.Issue.Title, p.Issue.URL); err != nil {
				return res, err
			}
		}

	case "label":
		if _, err := tx.Exec(ctx, `
			update run_results rr set failure_label = $3 from run_items i join runs x on x.id = i.run_id
			where rr.id = any($2) and rr.run_item_id = i.id and x.project_id = $1 and rr.status = 'failed'`,
			g.ProjectID, p.ResultIDs, p.Label); err != nil {
			return res, err
		}
		if err := rejudge(ctx, tx, g.ProjectID, p.RunNumber); err != nil {
			return res, err
		}

	case "update":
		id, version, curVID, err := lockCase(ctx, tx, g.ProjectID, p.CaseNumber)
		if err != nil {
			return res, err
		}
		if version != p.BaseVersion {
			return res, errStatus(http.StatusConflict, fmt.Sprintf(
				"%s changed after the AI wrote this proposal (it is at version %d now). Reject the proposal. The next sync makes a new one.",
				caseKey(key, p.CaseNumber), version))
		}
		content := *p.Content
		summary := g.Title
		cur, err := loadContent(ctx, tx, curVID)
		if err != nil {
			return res, err
		}
		if edit != nil {
			// The person changed the text of the proposal. The test data and the
			// data set stay the ones of the case now: the screen does not send them.
			// A precondition text that the proposal or the case has keeps its setup steps.
			known := append(append([]api.Precondition{}, content.Preconditions...), cur.Preconditions...)
			content.Title, content.Preconditions, content.Steps = edit.Title, withTexts(known, edit.Preconditions), edit.Steps
			content.Params, content.Rows, content.DataSetID = cur.Params, cur.Rows, cur.DataSetID
			summary += " (a person changed the proposal before the accept)"
		} else {
			// A proposal from before the screenshots, or one whose steps the
			// model rewrote: a step that keeps its action keeps its screenshot.
			content.Steps = keepImages(cur.Steps, content.Steps)
			content.Preconditions = keepPrecondImages(cur.Preconditions, content.Preconditions)
		}
		sharedIDs, err := cleanContent(ctx, tx, g.ProjectID, &content, cur.Preconditions)
		if err != nil {
			return res, err
		}
		// The approved copy and the findings from before the new version: the
		// new version checks the test again, and a scenario with the words of
		// the new steps is approved by that check already. The log of this
		// accept must keep the old copy, so that an undo puts it back.
		var before codeCase
		var testID int64
		if p.VerSource == "code_drift" && user != nil {
			if testID, err = caseTestFor(ctx, tx, g.ProjectID, p.CaseNumber, 0); err == nil && p.TestID != 0 {
				// The test that the proposal was written for, when it is
				// still linked.
				if _, err = caseTestFor(ctx, tx, g.ProjectID, p.CaseNumber, p.TestID); err == nil {
					testID = p.TestID
				} else if isStatus(err, http.StatusNotFound) {
					testID, err = 0, nil
				}
			}
			if err != nil {
				return res, err
			}
			if before, _, err = loadCodeCase(ctx, tx, testID, true); err != nil {
				return res, err
			}
		}
		if err := insertVersion(ctx, tx, id, version+1, content, sharedIDs, aiMeta(p.VerSource, summary, "", user)); err != nil {
			return res, err
		}
		if err := supersede(ctx, tx, g.ProjectID, p.CaseNumber, g.ID); err != nil {
			return res, err
		}
		res.FromVersion, res.ToVersion = version, version+1
		if p.VerSource == "code_drift" && user != nil {
			// The person took the code as the truth: the code that the
			// proposal was written for is the approved copy now. Without
			// this, the rules would find the same lost check again.
			c, ok, err := loadCodeCase(ctx, tx, testID, true)
			if err != nil {
				return res, err
			}
			c.OkHash, c.OkText, c.OkGuide, c.OkSteps, c.OkBackground, c.Findings = before.OkHash, before.OkText, before.OkGuide, before.OkSteps, before.OkBackground, before.Findings
			if ok && c.checkable() && c.On && c.Hash == p.CodeHash {
				guide, err := loadGuide(ctx, tx, c)
				if err != nil {
					return res, err
				}
				if res.CheckID, err = approveCode(ctx, tx, c, guide.Hash, approval{How: "update", Member: user,
					Note: "A person accepted an update of the case from the code."}); err != nil {
					return res, err
				}
			}
		}

	case "review":
		c, err := lockCodeCase(ctx, tx, g.ProjectID, p.CaseNumber, p.TestID)
		if err != nil {
			return res, err
		}
		if c.ReviewPair != p.CodeHash {
			return res, errStatus(http.StatusConflict, "The test or the case changed after you opened it. Reload the page, and look at the test as it is now.")
		}
		if res.CheckID, err = acceptAsFine(ctx, tx, c, user, g.ID); err != nil {
			return res, err
		}

	case "deleted":
		if err := unlinkGoneTest(ctx, tx, g.ProjectID, p, &res); err != nil {
			return res, err
		}

	case "shared":
		n, err := applyShared(ctx, tx, key, g, user)
		if err != nil {
			return res, err
		}
		res.SharedNumber = n

	default:
		return res, fmt.Errorf("unknown suggestion type %q", p.Type)
	}
	return res, nil
}

// applyShared makes the shared step and puts it in each case, in place of
// the steps that repeat.
func applyShared(ctx context.Context, tx pgx.Tx, key string, g suggestion, user *int64) (int, error) {
	p := g.Payload
	var number int
	if err := tx.QueryRow(ctx, `
		update projects set next_shared_number = next_shared_number + 1 where id = $1 returning next_shared_number - 1`,
		g.ProjectID).Scan(&number); err != nil {
		return 0, err
	}
	var sharedID int64
	if err := tx.QueryRow(ctx, `insert into shared_steps (project_id, number) values ($1, $2) returning id`, g.ProjectID, number).Scan(&sharedID); err != nil {
		return 0, err
	}
	content := api.SharedContent{Title: p.SharedTitle, Steps: append([]api.SharedLine{}, p.Steps...), Params: []api.SharedParam{}}
	// A line gets the screenshot of the same step in the first case that has
	// one, so the screenshots of the steps do not go away.
	for _, use := range p.Uses {
		var vid int64
		if err := tx.QueryRow(ctx, `select current_version_id from test_cases where project_id = $1 and number = $2`,
			g.ProjectID, use.CaseNumber).Scan(&vid); err != nil {
			continue // the check below says that the case changed
		}
		c, err := loadContent(ctx, tx, vid)
		if err != nil {
			return 0, err
		}
		for i := range content.Steps {
			if j := use.From + i; content.Steps[i].Image == nil && use.From >= 0 && j < len(c.Steps) {
				content.Steps[i].Image = c.Steps[j].Image
			}
		}
	}
	m := aiMeta("duplicate", "Created from steps that repeat", "", user)
	if err := insertSharedVersion(ctx, tx, sharedID, 1, content, m); err != nil {
		return 0, err
	}
	for _, use := range p.Uses {
		id, version, vid, err := lockCase(ctx, tx, g.ProjectID, use.CaseNumber)
		if err != nil {
			return 0, err
		}
		c, err := loadContent(ctx, tx, vid)
		if err != nil {
			return 0, err
		}
		// The steps must still be the ones that the proposal saw.
		ok := use.From >= 0 && use.From+use.Count <= len(c.Steps) && use.Count == len(p.Steps)
		for i := 0; ok && i < use.Count; i++ {
			st := c.Steps[use.From+i]
			ok = st.Kind == api.StepInline && normStep(st.Action, st.Expected) == normStep(p.Steps[i].Action, p.Steps[i].Expected)
		}
		if !ok {
			return 0, errStatus(http.StatusConflict, fmt.Sprintf(
				"%s changed after testgem made this proposal. Reject the proposal. The next sync makes a new one.", caseKey(key, use.CaseNumber)))
		}
		// The steps of this case that had a screenshot that the shared step does not have.
		var lost []string
		for i := 0; i < use.Count; i++ {
			if img := c.Steps[use.From+i].Image; img != nil && !sameImage(img, content.Steps[i].Image) {
				lost = append(lost, strconv.Itoa(use.From+i+1))
			}
		}
		steps := append([]api.Step{}, c.Steps[:use.From]...)
		steps = append(steps, api.Step{Kind: api.StepShared, SharedNumber: &number})
		c.Steps = append(steps, c.Steps[use.From+use.Count:]...)
		sharedIDs, err := cleanContent(ctx, tx, g.ProjectID, &c, c.Preconditions)
		if err != nil {
			return 0, err
		}
		summary := fmt.Sprintf("Steps replaced with the shared step %s-S%d", key, number)
		switch len(lost) {
		case 0:
		case 1:
			summary += fmt.Sprintf(". The shared step has another screenshot for step %s: the screenshot of this case is in the older versions", lost[0])
		default:
			summary += fmt.Sprintf(". The shared step has other screenshots for steps %s and %s: the screenshots of this case are in the older versions",
				strings.Join(lost[:len(lost)-1], ", "), lost[len(lost)-1])
		}
		if err := insertVersion(ctx, tx, id, version+1, c, sharedIDs, aiMeta("shared_step", summary, "", user)); err != nil {
			return 0, err
		}
		if err := supersede(ctx, tx, g.ProjectID, use.CaseNumber, 0); err != nil {
			return 0, err
		}
	}
	return number, nil
}

func normStep(action, expected string) string {
	return strings.ToLower(strings.Join(strings.Fields(action), " ")) + "\x00" + strings.ToLower(strings.Join(strings.Fields(expected), " "))
}

func undoSuggestion(ctx context.Context, tx pgx.Tx, key string, g suggestion, user *int64) error {
	p := g.Payload
	switch p.Type {
	case "case":
		_, err := tx.Exec(ctx, `update test_cases set archived_at = now() where project_id = $1 and number = $2`, g.ProjectID, p.CaseNumber)
		return err
	case "label":
		if _, err := tx.Exec(ctx, `
			update run_results rr set failure_label = null from run_items i join runs x on x.id = i.run_id
			where rr.id = any($2) and rr.run_item_id = i.id and x.project_id = $1 and rr.failure_label = $3`,
			g.ProjectID, p.ResultIDs, p.Label); err != nil {
			return err
		}
		return rejudge(ctx, tx, g.ProjectID, p.RunNumber)
	case "update":
		id, version, _, err := lockCase(ctx, tx, g.ProjectID, p.CaseNumber)
		if err != nil {
			return err
		}
		// The undo puts the content of the old version back. A version that
		// someone saved after the AI change would lose its changes.
		if version != g.Result.ToVersion {
			return errStatus(http.StatusConflict, fmt.Sprintf(
				"%s has newer changes (it is at version %d now). An undo would remove them. To go back anyway, restore version %d in the case history.",
				caseKey(key, p.CaseNumber), version, g.Result.FromVersion))
		}
		if g.Result.CheckID != 0 {
			// The accept approved the code of the test. Take that back first,
			// so that the check of the new version (insertVersion) compares
			// the code with the copy that was approved before.
			if err := unapprove(ctx, tx, g.Result.CheckID, id); err != nil {
				return err
			}
		}
		var vid int64
		if err := tx.QueryRow(ctx, `select id from case_versions where case_id = $1 and version = $2`, id, g.Result.FromVersion).Scan(&vid); err != nil {
			return err
		}
		content, err := loadContent(ctx, tx, vid)
		if err != nil {
			return err
		}
		sharedIDs, err := cleanContent(ctx, tx, g.ProjectID, &content, content.Preconditions)
		if err != nil {
			return err
		}
		m := versionMeta{AuthorKind: "user", AuthorID: user, Source: "undo", Acceptance: "direct",
			Summary: fmt.Sprintf("Undid the AI change of version %d", g.Result.ToVersion), RestoredFrom: &g.Result.FromVersion}
		if user == nil {
			m.AuthorKind = "ai"
		}
		if err := insertVersion(ctx, tx, id, version+1, content, sharedIDs, m); err != nil {
			return err
		}
		if err := supersede(ctx, tx, g.ProjectID, p.CaseNumber, 0); err != nil {
			return err
		}
		// The new version compared the steps with the code again
		// (insertVersion): an undo of an "Update from the code" shows the
		// case as different from its code again.
		return nil
	case "deleted":
		// The test is still not in the code: the next sync says so again.
		var caseID int64
		err := tx.QueryRow(ctx, `select id from test_cases where project_id = $1 and number = $2 for update`, g.ProjectID, p.CaseNumber).Scan(&caseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusConflict, "The case is not there any more, so its test cannot come back.")
		}
		if err != nil {
			return err
		}
		if g.Result.Test != nil {
			err = g.Result.Test.restore(ctx, tx, g.ProjectID, caseID)
		} else {
			_, err = tx.Exec(ctx, `
				insert into case_tests (project_id, case_id, file, line, kind, code_compare, tag_all) values ($1, $2, $3, $4, $5, 'gone', true)`,
				g.ProjectID, caseID, g.Result.OldFile, g.Result.OldLine, codeKind(g.Result.OldFile))
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update test_cases set automation = 'automated' where id = $1`, caseID); err != nil {
			return err
		}
		return refreshCase(ctx, tx, caseID)
	case "review":
		// The undo of "This is fine": the test waits for a person again.
		name := "A rule"
		if user != nil {
			if err := tx.QueryRow(ctx, `select name from users where id = $1`, *user).Scan(&name); err != nil {
				return err
			}
		}
		return revertCheck(ctx, tx, g.ProjectID, g.Result.CheckID, user, name+" took back \"This is fine\".")
	}
	return errStatus(http.StatusConflict, "This kind of proposal has no undo. Change it by hand.")
}

// supersede drops the proposals that were written for an older version of the
// case, and asks the AI again. except is the proposal that makes the new
// version, or 0.
func supersede(ctx context.Context, tx pgx.Tx, projectID int64, caseNumber int, except int64) error {
	rows, err := tx.Query(ctx, `
		update ai_suggestions set status = 'rejected', decided_at = now(),
			why = why || ' (Dropped: the case changed before someone decided. The AI checks the new version.)'
		where project_id = $1 and status = 'pending' and id <> $3
		  and payload->>'type' = 'update' and (payload->>'case_number')::int = $2
		returning payload`, projectID, caseNumber, except)
	if err != nil {
		return err
	}
	old, err := pgx.CollectRows(rows, pgx.RowTo[sugPayload])
	if err != nil {
		return err
	}
	for _, p := range old {
		if p.Redo == nil || p.RedoKind == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into ai_jobs (kind, project_id, payload) values ($1, $2, $3)`, p.RedoKind, projectID, p.Redo); err != nil {
			return err
		}
	}
	return nil
}

// rejudge judges a closed run again after its failure labels changed.
func rejudge(ctx context.Context, tx pgx.Tx, projectID int64, runNumber int) error {
	var id int64
	var status string
	err := tx.QueryRow(ctx, `select id, status from runs where project_id = $1 and number = $2 for update`, projectID, runNumber).Scan(&id, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "closed") {
		return nil
	}
	if err != nil {
		return err
	}
	met, err := ruleMet(ctx, tx, id)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update runs set rule_met = $2 where id = $1`, id, met)
	return err
}

// ---- What the inbox shows --------------------------------------------------

func caseLines(op string, c api.CaseContent, key string) []api.ChangeLine {
	out := []api.ChangeLine{}
	for i, p := range c.Preconditions {
		out = append(out, api.ChangeLine{Op: op, Text: fmt.Sprintf("Precondition %d: %s", i+1, precondText(key, p))})
	}
	for i, st := range c.Steps {
		out = append(out, api.ChangeLine{Op: op, Text: fmt.Sprintf("%d. %s", i+1, stepText(key, st))})
	}
	if len(c.Params) > 0 {
		keys := []string{}
		for _, p := range c.Params {
			keys = append(keys, p.Key)
		}
		out = append(out, api.ChangeLine{Op: op, Text: fmt.Sprintf("Test data: %s · %d rows", strings.Join(keys, ", "), len(c.Rows))})
	}
	return out
}

// present fills the parts of a suggestion that the screen shows.
func (s *Server) present(ctx context.Context, key string, projectID int64, g *api.Suggestion, p sugPayload) error {
	g.Change = []api.ChangeLine{}
	g.Type = p.Type
	switch p.Type {
	case "case":
		g.CaseNumber = &p.CaseNumber
		g.AcceptLabel = "Accept case"
		var vid int64
		var automation string
		err := s.pool.QueryRow(ctx, `select current_version_id, automation from test_cases where project_id = $1 and number = $2`,
			projectID, p.CaseNumber).Scan(&vid, &automation)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		c, err := loadContent(ctx, s.pool, vid)
		if err != nil {
			return err
		}
		head := fmt.Sprintf("New case %s · %s priority", caseKey(key, p.CaseNumber), c.Priority)
		if len(c.Tags) > 0 {
			head += " · " + strings.Join(c.Tags, ", ")
		}
		g.Change = append([]api.ChangeLine{{Op: "ctx", Text: head}}, caseLines("add", c, key)...)
		switch {
		case automation == "automated":
			g.After = fmt.Sprintf("Adds the case as Automated. Add the tag %s to the test, so that its results go to this case.", caseTag(key, p.CaseNumber))
		case p.Issue != nil:
			g.After = fmt.Sprintf("Adds the case as Manual and links it to #%d.", p.Issue.Number)
		default:
			g.After = "Adds the case as Manual. You can automate it later."
		}
	case "label":
		g.RunNumber = &p.RunNumber
		g.AcceptLabel = "Apply labels"
		for _, c := range p.Cases {
			g.Change = append(g.Change, api.ChangeLine{Op: "add", Text: c + " → " + labelNames[p.Label]})
		}
		g.After = "Labels the results. It does not change cases or code."
		if p.Label == "environment" {
			g.After = "Labels the results. They do not count against the pass rule of the run."
		}
	case "update":
		g.CaseNumber = &p.CaseNumber
		g.AcceptLabel = "Update case"
		var vid int64
		err := s.pool.QueryRow(ctx, `
			select v.id from test_cases c join case_versions v on v.case_id = c.id
			where c.project_id = $1 and c.number = $2 and v.version = $3`, projectID, p.CaseNumber, p.BaseVersion).Scan(&vid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		old, err := loadContent(ctx, s.pool, vid)
		if err != nil {
			return err
		}
		for _, ch := range diffContent(key, old, *p.Content, func(*int64) string { return "" }) {
			g.Change = append(g.Change, api.ChangeLine{Op: "ctx", Text: ch.Field})
			if ch.Old != "" {
				g.Change = append(g.Change, api.ChangeLine{Op: "del", Text: ch.Old})
			}
			if ch.New != "" {
				g.Change = append(g.Change, api.ChangeLine{Op: "add", Text: ch.New})
			}
		}
		g.After = fmt.Sprintf("Updates %s. The old version stays in the case history.", caseKey(key, p.CaseNumber))
		if g.Status == "pending" {
			steps := append([]api.Step{}, p.Content.Steps...)
			if err := attachShared(ctx, s.pool, projectID, steps); err != nil {
				return err
			}
			g.Editable = &api.SuggestionEdit{Title: p.Content.Title, Preconditions: precondTexts(p.Content.Preconditions), Steps: steps}
		}
	case "review":
		g.CaseNumber = &p.CaseNumber
		if p.TestID != 0 {
			g.TestID = &p.TestID
		}
		g.AcceptLabel = "This is fine"
		var findings []api.CodeFinding
		var pair string
		err := s.pool.QueryRow(ctx, `
			select t.code_findings, t.review_pair from case_tests t join test_cases c on c.id = t.case_id
			where c.project_id = $1 and c.number = $2 and ($3::bigint = 0 or t.id = $3) order by t.review_pair = $4 desc, t.id limit 1`,
			projectID, p.CaseNumber, p.TestID, p.CodeHash).Scan(&findings, &pair)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// The findings of the case now, while the warning is about them.
		if g.Status == "pending" && pair == p.CodeHash {
			for _, f := range findings {
				// A finding is a fact about the test, not a line that goes away.
				g.Change = append(g.Change, api.ChangeLine{Op: "ctx", Text: findingLine(f)})
			}
		}
		g.After = "Says that the test is right as it is. testgem takes this code as the approved test, and compares the next change with it. To change the case or the test in place of this, open the case."
	case "deleted":
		g.CaseNumber = &p.CaseNumber
		if p.TestID != 0 {
			g.TestID = &p.TestID
		}
		g.AcceptLabel = "Mark manual"
		g.Change = append(g.Change, api.ChangeLine{Op: "del", Text: p.File})
		g.After = "Marks the case as Manual. Reject if the test moved to another file; the next report links it again."
		// A case with other tests keeps them: only this test goes.
		var others bool
		if err := s.pool.QueryRow(ctx, `
			select exists(select 1 from case_tests t join test_cases c on c.id = t.case_id
			              where c.project_id = $1 and c.number = $2 and t.id <> $3 and t.code_compare <> 'gone')`,
			projectID, p.CaseNumber, p.TestID).Scan(&others); err != nil {
			return err
		}
		if others && p.TestID != 0 {
			g.AcceptLabel = "Remove the test"
			g.After = "Takes this test out of the case. The case keeps its other tests, and the rows of this test show as not automated. Reject if the test moved; the next sync or report links it again."
		}
	case "shared":
		g.AcceptLabel = "Create shared step"
		g.Change = append(g.Change, api.ChangeLine{Op: "ctx", Text: "New shared step: " + p.SharedTitle})
		for i, st := range p.Steps {
			text := st.Action
			if st.Expected != "" {
				text += " → " + st.Expected
			}
			g.Change = append(g.Change, api.ChangeLine{Op: "add", Text: fmt.Sprintf("%d. %s", i+1, text)})
		}
		for _, u := range p.Uses {
			g.Change = append(g.Change, api.ChangeLine{Op: "ctx", Text: fmt.Sprintf("%s: steps %d to %d use the shared step", caseKey(key, u.CaseNumber), u.From+1, u.From+u.Count)})
		}
		g.After = fmt.Sprintf("%d cases will use the shared step. Each case gets a new version.", len(p.Uses))
	}
	return nil
}

func (s *Server) getInbox(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := api.Inbox{Items: []api.Suggestion{}, Counts: map[string]int{}}

	// The waiting list has the proposals that need a decision, and the
	// notices of "Accept and notify" that no one marked as seen.
	// "done" shows what was decided in the last 7 days, so that an undo is possible.
	where := "(g.status = 'pending' or (g.notice and g.seen_at is null and g.status = 'auto_accepted'))"
	if r.URL.Query().Get("show") == "done" {
		where = fmt.Sprintf("g.status <> 'pending' and g.decided_at > now() - interval '%d days'", undoDays)
	}
	// "case=12" gives the waiting proposals for one case: the ones that change
	// it, and the "shared step" proposals that use its steps. The case editor
	// shows them.
	args := []any{p.ID}
	caseNumber, err := strconv.Atoi(r.URL.Query().Get("case"))
	ofCase := err == nil
	if ofCase {
		args = append(args, caseNumber)
		where = `g.status = 'pending' and ((g.payload->>'case_number')::int = $2
			or exists (select 1 from jsonb_array_elements(case when jsonb_typeof(g.payload->'uses') = 'array' then g.payload->'uses' else '[]' end) as u(value)
			           where (u.value->>'case_number')::int = $2))`
	}
	// "kind=dup" gives the proposals of one kind, so that many proposals of
	// another kind do not take their place in the list.
	if kind := r.URL.Query().Get("kind"); kind != "" {
		if kindNames[kind] == "" {
			respondErr(w, r, errField("kind", "Choose draft, gap, stale, label, dup or drift."))
			return
		}
		args = append(args, kind)
		where = fmt.Sprintf("(%s) and g.kind = $%d", where, len(args))
	}
	// The newest 200. The decided list also has each older proposal that a
	// person can still undo: a "Reject all" must not push it out.
	newest := `g.id in (select g.id from ai_suggestions g where g.project_id = $1 and ` + where + ` order by g.id desc limit 200)`
	if r.URL.Query().Get("show") == "done" && !ofCase {
		newest = `(` + newest + ` or (g.status in ('accepted', 'auto_accepted') and g.undo_until > now()))`
	}
	rows, err := s.pool.Query(ctx, `
		select g.id, g.kind, g.title, g.why, g.source, g.source_url, g.model, g.confidence, g.status, g.payload,
		       g.decided_by, g.decided_at, g.undo_until, g.created_at, g.notice and g.seen_at is null
		from ai_suggestions g where g.project_id = $1 and `+where+` and `+newest+` order by g.id desc`, args...)
	if err != nil {
		fail(w, r, err)
		return
	}
	_, names, err := s.userNames(ctx)
	if err != nil {
		fail(w, r, err)
		return
	}
	type row struct {
		g api.Suggestion
		p sugPayload
	}
	list, err := pgx.CollectRows(rows, func(rw pgx.CollectableRow) (row, error) {
		var x row
		var by *int64
		err := rw.Scan(&x.g.ID, &x.g.Kind, &x.g.Title, &x.g.Why, &x.g.Source, &x.g.SourceURL, &x.g.Model, &x.g.Confidence,
			&x.g.Status, &x.p, &by, &x.g.DecidedAt, &x.g.UndoUntil, &x.g.CreatedAt, &x.g.Notice)
		x.g.DecidedBy = userRef(names, by)
		return x, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	var secrets []string
	for _, x := range list {
		if err := s.present(ctx, p.Key, p.ID, &x.g, x.p); err != nil {
			fail(w, r, err)
			return
		}
		// A warning about a changed test quotes lines of the test. A viewer
		// never gets a secret test data value, also not inside them.
		if x.p.Type == "review" && hideSecrets(ctx, currentUser(r).Role) {
			if secrets == nil {
				if secrets, err = s.secretValues(ctx, p.ID); err != nil {
					fail(w, r, err)
					return
				}
				secrets = orEmpty(secrets)
			}
			x.g.Why = scrub(x.g.Why, secrets)
			for i := range x.g.Change {
				x.g.Change[i].Text = scrub(x.g.Change[i].Text, secrets)
			}
		}
		out.Items = append(out.Items, x.g)
	}

	rows, err = s.pool.Query(ctx, `select kind, count(*) from ai_suggestions where project_id = $1 and status = 'pending' group by kind`, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	var kind string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&kind, &n}, func() error { out.Counts[kind] = n; return nil }); err != nil {
		fail(w, r, err)
		return
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*) from ai_suggestions where project_id = $1 and status = 'auto_accepted' and decided_at >= current_date`,
		p.ID).Scan(&out.AutoToday); err != nil {
		fail(w, r, err)
		return
	}
	if out.Failed, err = s.failedJobs(ctx, p.ID, 2); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) decideSuggestion(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	action := urlParam(r, "action")
	me := currentUser(r)

	// A tester decides drafts of new cases and failure labels. The other
	// proposals change existing cases or many cases, so a lead or an admin
	// decides. What counts is what the accept does, not where the proposal
	// came from: a draft for a Playwright test with no case is a draft too.
	if s.refuseTester(w, r, id) {
		return
	}
	// "Edit first": an accept can come with the text that the person changed.
	// A body with no text in it ({} or null) is a plain accept, as before
	// "Edit first" was there: API clients send such a body.
	var edit *api.SuggestionEdit
	if action == "accept" {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if lateBody(r, err) {
			slowBody(w)
			return
		}
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "The request is too large. The limit is 4 MB.")
			return
		}
		if text := bytes.TrimSpace(raw); len(text) > 0 && !bytes.Equal(text, []byte("null")) {
			e := &api.SuggestionEdit{}
			dec := json.NewDecoder(bytes.NewReader(text))
			dec.DisallowUnknownFields()
			if err := dec.Decode(e); err != nil {
				writeError(w, http.StatusBadRequest, "The request data is not valid: "+err.Error())
				return
			}
			if e.Title != "" || len(e.Preconditions) > 0 || len(e.Steps) > 0 {
				edit = e
			}
		}
	}
	if err := s.decide(r.Context(), p.ID, id, &me.ID, action, edit); err != nil {
		respondErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rejectSuggestions rejects many waiting proposals in one step: the ones of a
// list, or all of one kind. All of them change or none, and the activity log
// gets one line. There is no "accept many": an accept can change many cases,
// so a person decides each one.
func (s *Server) rejectSuggestions(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	me := currentUser(r)
	var in api.InboxReject
	if !readJSON(w, r, &in) {
		return
	}
	switch {
	case (in.Kind == "") == (len(in.IDs) == 0):
		respondErr(w, r, errStatus(http.StatusBadRequest, "Give the kind of the proposals, or their IDs."))
		return
	case in.Kind == "drift":
		respondErr(w, r, errField("kind", "The proposals about test code need a decision for each one."))
		return
	case in.Kind != "" && kindNames[in.Kind] == "":
		respondErr(w, r, errField("kind", "Choose draft, gap, stale, label or dup."))
		return
	case len(in.IDs) > maxRejectIDs:
		respondErr(w, r, errField("ids", fmt.Sprintf("Give %d proposals or less.", maxRejectIDs)))
		return
	}
	where, args := `id = any($2)`, []any{p.ID, in.IDs}
	if in.Kind != "" {
		where, args = `kind = $2 and ($3::bigint = 0 or id <= $3::bigint)`, []any{p.ID, in.Kind, in.UpTo}
	}
	out := api.InboxRejected{}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// One lock order for all requests: no deadlock.
		rows, err := tx.Query(ctx, `select id, kind, payload from ai_suggestions where project_id = $1 and status = 'pending' and `+where+` order by id for update`, args...)
		if err != nil {
			return err
		}
		ids := []int64{}
		drafts := []int{}
		list, err := pgx.CollectRows(rows, func(rw pgx.CollectableRow) (suggestion, error) {
			var g suggestion
			err := rw.Scan(&g.ID, &g.Kind, &g.Payload)
			return g, err
		})
		if err != nil {
			return err
		}
		for _, g := range list {
			if g.Kind == "drift" {
				return errStatus(http.StatusConflict, "The proposals about test code need a decision for each one. Take them out of the list.")
			}
			if me.Role == api.RoleTester && !testerDecides(g.Payload) {
				return errStatus(http.StatusForbidden, "A lead or an admin must decide this kind of proposal.")
			}
			ids = append(ids, g.ID)
			if g.Payload.Type == "case" {
				drafts = append(drafts, g.Payload.CaseNumber)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		// The draft cases leave the lists, as with one reject.
		if len(drafts) > 0 {
			if _, err := tx.Exec(ctx, `update test_cases set archived_at = now() where project_id = $1 and number = any($2)`, p.ID, drafts); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update ai_suggestions set status = 'rejected', decided_by = $2, decided_at = now() where id = any($1)`, ids, me.ID); err != nil {
			return err
		}
		out.Rejected = len(ids)
		text := fmt.Sprintf("Rejected %d AI %s", len(ids), plural(len(ids), "proposal", "proposals"))
		if in.Kind != "" {
			text += " (" + kindNames[in.Kind] + ")"
		}
		logActivity(ctx, tx, &p.ID, &me.ID, text)
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// maxRejectIDs is how many proposals one request can name.
const maxRejectIDs = 500

// testerDecides says if a tester can decide a proposal: a draft of a new case
// or a failure label.
func testerDecides(p sugPayload) bool {
	rule := ruleKind(p)
	return rule == "draft" || rule == "label"
}

// refuseTester answers 403 and gives true when the member is a tester and the
// proposal is of a kind that a lead or an admin must decide. Each handler
// that calls decide for a person calls this first.
func (s *Server) refuseTester(w http.ResponseWriter, r *http.Request, id int64) bool {
	if currentUser(r).Role != api.RoleTester {
		return false
	}
	var payload sugPayload
	err := s.pool.QueryRow(r.Context(), `select payload from ai_suggestions where id = $1 and project_id = $2`, id, currentProject(r).ID).Scan(&payload)
	if err == nil && !testerDecides(payload) {
		writeError(w, http.StatusForbidden, "A lead or an admin must decide this kind of proposal.")
		return true
	}
	return false
}

// markSeen removes the notice of a change that a rule accepted.
func (s *Server) markSeen(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	if _, err := s.pool.Exec(r.Context(), `update ai_suggestions set seen_at = now() where id = $1 and project_id = $2 and seen_at is null`,
		id, currentProject(r).ID); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func jsonInto(raw []byte, out any) bool { return json.Unmarshal(raw, out) == nil }
