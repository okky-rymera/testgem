package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/github"
)

// aiConfig is the "ai" row of the settings table: what an admin sets.
type aiConfig struct {
	KeyEnc       string                `json:"key_enc"`
	KeyHint      string                `json:"key_hint"`
	Model        string                `json:"model"`
	TaskModels   map[string]string     `json:"task_models"`
	MonthlyLimit float64               `json:"monthly_limit"`
	Rules        map[string]api.AIRule `json:"rules"`
	// SendScreenshots lets the failure triage send the screenshots of a
	// failed result to the model.
	SendScreenshots bool `json:"send_screenshots"`
	// The state is not a part of the "ai" row. aiConfig reads it from its
	// own row, and only setAIState and updateAISettings write it.
	aiState `json:"-"`
}

// aiState is the "ai_state" row of the settings table: what the worker found.
// It has its own row so that the worker never writes the row with the key.
// A worker that stores a pause must not put an old key back.
type aiState struct {
	// State is ok, delayed or paused. Reason and Since tell an admin why.
	State  string     `json:"state"`
	Reason string     `json:"reason"`
	Since  *time.Time `json:"since"`
	// The embeddings only: while delayed, testgem calls the provider again
	// at RetryAt. Tries counts the busy answers in a row.
	RetryAt *time.Time `json:"retry_at,omitempty"`
	Tries   int        `json:"tries,omitempty"`
}

// The tasks that can have a model of their own.
var aiTasks = []string{"triage", "draft"}

func defaultRules() map[string]api.AIRule {
	return map[string]api.AIRule{
		// Labels do not change cases or code, so the default is automatic.
		"label": {Mode: "auto", MinConfidence: 90},
		// An update of a case from the code approves the test, so a person
		// always decides it (owner, 2026-12-21). Before, the default was
		// "Accept and notify".
		"drift": {Mode: "ask", Locked: true},
		"draft": {Mode: "ask"},
		"stale": {Mode: "ask"},
		// One shared step changes many cases, so a person always reviews it.
		"dup": {Mode: "ask", Locked: true},
	}
}

func (c *aiConfig) fill() {
	if c.Model == "" {
		c.Model = "claude-sonnet-5-5"
	}
	if c.TaskModels == nil {
		c.TaskModels = map[string]string{"triage": "claude-haiku-5-5"}
	}
	rules := defaultRules()
	for kind, r := range c.Rules {
		if def, ok := rules[kind]; ok && !def.Locked {
			rules[kind] = r
		}
	}
	c.Rules = rules
	if c.State == "" {
		c.State = "ok"
	}
}

// modelFor gives the model of a task.
func (c *aiConfig) modelFor(task string) string {
	if m := c.TaskModels[task]; m != "" {
		return m
	}
	return c.Model
}

type githubConfig struct {
	TokenEnc  string `json:"token_enc"`
	TokenHint string `json:"token_hint"`
	Login     string `json:"login"`
	APIURL    string `json:"api_url"`
}

func (s *Server) loadSetting(ctx context.Context, q querier, key string, out any) error {
	var raw []byte
	err := q.QueryRow(ctx, `select value from settings where key = $1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (s *Server) saveSetting(ctx context.Context, q execer, key string, value any) error {
	_, err := q.Exec(ctx, `
		insert into settings (key, value) values ($1, $2)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, key, value)
	return err
}

func (s *Server) aiConfig(ctx context.Context) (aiConfig, error) {
	return s.aiConfigFrom(ctx, s.pool)
}

func (s *Server) aiConfigFrom(ctx context.Context, q querier) (aiConfig, error) {
	var c aiConfig
	err := s.loadSetting(ctx, q, "ai", &c)
	if err == nil {
		err = s.loadSetting(ctx, q, "ai_state", &c.aiState)
	}
	c.fill()
	return c, err
}

// lockAISettings makes each change of the AI settings and of the AI state
// wait for the one before it. It gives the stored (encrypted) key.
func lockAISettings(ctx context.Context, tx pgx.Tx) (keyEnc string, err error) {
	// The row must be there, or there is nothing to lock.
	if _, err := tx.Exec(ctx, `insert into settings (key, value) values ('ai', '{}') on conflict (key) do nothing`); err != nil {
		return "", err
	}
	err = tx.QueryRow(ctx, `select coalesce(value->>'key_enc', '') from settings where key = 'ai' for update`).Scan(&keyEnc)
	return keyEnc, err
}

// setAIState stores the state of the AI when it changed.
//
// keyEnc is the stored key that the caller used when the state is the result
// of a model call. When an admin saved another key in the meantime, the
// result says nothing about the new key, and the state does not change. A
// caller with a state that is not about a key (the monthly limit) gives "".
func (s *Server) setAIState(ctx context.Context, state, reason, keyEnc string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		stored, err := lockAISettings(ctx, tx)
		if err != nil {
			return err
		}
		if keyEnc != "" && keyEnc != stored {
			return nil
		}
		var st aiState
		if err := s.loadSetting(ctx, tx, "ai_state", &st); err != nil {
			return err
		}
		if st.State == "" {
			st.State = "ok"
		}
		if st.State == state && st.Reason == reason {
			return nil
		}
		now := time.Now()
		st = aiState{State: state, Reason: reason, Since: &now}
		if state == "ok" {
			st.Since = nil
		}
		return s.saveSetting(ctx, tx, "ai_state", st)
	})
}

// githubClient gives a client with the stored token, or nil when GitHub is
// not connected.
func (s *Server) githubClient(ctx context.Context) (*github.Client, error) {
	var c githubConfig
	if err := s.loadSetting(ctx, s.pool, "github", &c); err != nil {
		return nil, err
	}
	if c.TokenEnc == "" {
		return nil, nil
	}
	token, err := s.box.Unseal(c.TokenEnc)
	if err != nil {
		return nil, err
	}
	api := c.APIURL
	if api == "" {
		api = s.cfg.GitHubAPI
	}
	gh := github.New(api, token)
	enc := c.TokenEnc
	addr := c.APIURL
	gh.OnAuth = func(accepted bool, message string) { s.noteGitHubAuth(ctx, enc, addr, accepted, message) }
	return gh, nil
}

func hint(secret string) string {
	if len(secret) < 8 {
		return ""
	}
	return secret[len(secret)-4:]
}

func logActivity(ctx context.Context, q execer, projectID *int64, user *int64, text string) {
	kind := "ai"
	if user != nil {
		kind = "user"
	}
	_, _ = q.Exec(ctx, `insert into activity (project_id, actor_kind, actor_id, text) values ($1, $2, $3, $4)`, projectID, kind, user, text)
}

// ---- AI status and spend ---------------------------------------------------

var jobNames = map[string]string{
	"draft_text":      "case draft",
	"draft_issue":     "case draft from an issue",
	"draft_test":      "case draft from a Playwright test",
	"triage_run":      "failure labels",
	"drift_case":      "update from the code",
	"check_code":      "check of a changed test",
	"stale_case":      "story change check",
	"suggest_rows":    "data rows",
	"check_criteria":  "acceptance check", // old jobs only
	"write_steps":     "steps for a case",
	"week_summary":    "weekly summary",
	"rate_automation": "automation rating",
	"pick_cases":      "case pick for a run",
}

// aiStatus is the state that every member can see. The waiting tasks are the
// ones of the projects that the member can open. viewer 0: all projects.
func (s *Server) aiStatus(ctx context.Context, viewer int64) (api.AIStatus, error) {
	c, err := s.aiConfig(ctx)
	if err != nil {
		return api.AIStatus{}, err
	}
	out := api.AIStatus{State: c.State, Reason: c.Reason, Since: c.Since, Waiting: []string{}}
	ec, est, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		return out, err
	}
	out.Embeddings = s.embedReady(ec, est)
	if c.KeyEnc == "" {
		out.State, out.Reason, out.Since = "off", "", nil
	} else {
		out.Model = c.Model
	}
	rows, err := s.pool.Query(ctx, `
		select j.kind, coalesce(p.key, '') from ai_jobs j left join projects p on p.id = j.project_id
		where j.status = 'queued' and ($1 = 0 or p.id is null or `+canOpen("$1")+`) order by j.id limit 20`, viewer)
	if err != nil {
		return out, err
	}
	var kind, key string
	_, err = pgx.ForEachRow(rows, []any{&kind, &key}, func() error {
		name := jobNames[kind]
		if name == "" {
			name = kind
		}
		if key != "" {
			name += " for " + key
		}
		out.Waiting = append(out.Waiting, name)
		return nil
	})
	return out, err
}

// failedJobs lists the AI tasks that failed. projectID 0 means all projects.
func (s *Server) failedJobs(ctx context.Context, projectID int64, days int) ([]api.FailedJob, error) {
	rows, err := s.pool.Query(ctx, `
		select j.id, j.kind, coalesce(p.key, ''), j.error, j.created_at
		from ai_jobs j left join projects p on p.id = j.project_id
		where j.status = 'failed' and j.finished_at > now() - make_interval(days => $2) and ($1 = 0 or j.project_id = $1)
		order by j.id desc limit 20`, projectID, days)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.FailedJob, error) {
		var f api.FailedJob
		var kind string
		err := row.Scan(&f.ID, &kind, &f.Project, &f.Error, &f.CreatedAt)
		if f.What = jobNames[kind]; f.What == "" {
			f.What = kind
		}
		return f, err
	})
}

// retryJob puts a failed AI task back in the queue.
func (s *Server) retryJob(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	tag, err := s.pool.Exec(r.Context(), `
		update ai_jobs set status = 'queued', attempts = 0, error = '', run_after = now(), finished_at = null
		where id = $1 and status = 'failed'`, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "This task is not in the failed state any more.")
		return
	}
	s.wake()
	s.getAISettings(w, r)
}

func (s *Server) getAIStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.aiStatus(r.Context(), currentUser(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// monthStart is the start of the calendar month of t, in UTC.
func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// spentThisMonth gives the AI cost of this calendar month, in total and by task.
func (s *Server) spentThisMonth(ctx context.Context) (float64, map[string]float64, error) {
	rows, err := s.pool.Query(ctx, `
		select case when kind = 'triage_run' then 'triage' else 'draft' end, sum(cost_usd)::float8
		from ai_jobs where created_at >= $1 group by 1`, monthStart(time.Now()))
	if err != nil {
		return 0, nil, err
	}
	by := map[string]float64{}
	var task string
	var cost, total float64
	_, err = pgx.ForEachRow(rows, []any{&task, &cost}, func() error {
		by[task] = math.Round(cost*100) / 100
		total += cost
		return nil
	})
	return total, by, err
}

// ---- Admin: AI -------------------------------------------------------------

func (s *Server) getAISettings(w http.ResponseWriter, r *http.Request) {
	out, err := s.readAISettings(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readAISettings(ctx context.Context) (api.AISettings, error) {
	c, err := s.aiConfig(ctx)
	if err != nil {
		return api.AISettings{}, err
	}
	out := api.AISettings{Provider: "anthropic", HasKey: c.KeyEnc != "", KeyHint: c.KeyHint, Model: c.Model,
		TaskModels: c.TaskModels, MonthlyLimitUSD: c.MonthlyLimit, Rules: c.Rules, SendScreenshots: c.SendScreenshots}
	for _, m := range ai.Models {
		out.Models = append(out.Models, api.AIModel{ID: m.ID, Name: m.Name, Recommended: m.Recommended})
	}
	var total float64
	if total, out.SpentByTask, err = s.spentThisMonth(ctx); err != nil {
		return out, err
	}
	out.SpentUSD = math.Round(total*100) / 100
	if out.Status, err = s.aiStatus(ctx, 0); err != nil {
		return out, err
	}
	out.Failed, err = s.failedJobs(ctx, 0, 7)
	return out, err
}

func (s *Server) updateAISettings(w http.ResponseWriter, r *http.Request) {
	var in api.AISettingsUpdate
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	me := currentUser(r).ID
	// One transaction with a lock: a save does not lose the change of
	// another admin, and the worker cannot store the result of the old key
	// after the new key is in.
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := lockAISettings(ctx, tx); err != nil {
			return err
		}
		c, err := s.aiConfigFrom(ctx, tx)
		if err != nil {
			return err
		}
		state := c.aiState
		if in.APIKey != nil {
			key := strings.TrimSpace(*in.APIKey)
			if c.KeyEnc, err = s.box.Seal(key); err != nil {
				return err
			}
			c.KeyHint = hint(key)
			// A new key gets a new chance. The worker pauses again if it fails.
			state = aiState{State: "ok"}
			if key == "" {
				logActivity(ctx, tx, nil, &me, "Removed the AI key")
			} else {
				logActivity(ctx, tx, nil, &me, "Changed the AI key")
			}
		}
		if in.Model != nil {
			if !ai.KnownModel(*in.Model) {
				return errField("model", "Choose a model from the list.")
			}
			if c.Model != *in.Model {
				logActivity(ctx, tx, nil, &me, "Changed the AI model to "+*in.Model)
			}
			c.Model = *in.Model
		}
		if in.TaskModels != nil {
			c.TaskModels = map[string]string{}
			for task, m := range in.TaskModels {
				if !slices.Contains(aiTasks, task) || (m != "" && !ai.KnownModel(m)) {
					return errField("task_models", "Choose a model from the list.")
				}
				if m != "" && m != c.Model {
					c.TaskModels[task] = m
				}
			}
		}
		if in.MonthlyLimitUSD != nil {
			if *in.MonthlyLimitUSD < 0 || *in.MonthlyLimitUSD > 1e6 {
				return errField("monthly_limit_usd", "Enter 0 for no limit, or a limit in US dollars.")
			}
			if c.MonthlyLimit != *in.MonthlyLimitUSD {
				logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the monthly AI limit to $%g", *in.MonthlyLimitUSD))
			}
			c.MonthlyLimit = *in.MonthlyLimitUSD
			if state.State == "paused" && strings.HasPrefix(state.Reason, "The monthly limit") {
				state = aiState{State: "ok"}
			}
		}
		if in.SendScreenshots != nil && c.SendScreenshots != *in.SendScreenshots {
			c.SendScreenshots = *in.SendScreenshots
			word := "Turned off"
			if c.SendScreenshots {
				word = "Turned on"
			}
			logActivity(ctx, tx, nil, &me, word+" \"Send screenshots to the model\"")
		}
		for kind, rule := range in.Rules {
			def, ok := defaultRules()[kind]
			if !ok || !slices.Contains([]string{"ask", "notify", "auto"}, rule.Mode) || rule.MinConfidence < 0 || rule.MinConfidence > 100 {
				return errField("rules", "This auto-accept rule is not valid.")
			}
			if def.Locked {
				continue
			}
			if old := c.Rules[kind]; old.Mode != rule.Mode || old.MinConfidence != rule.MinConfidence {
				logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the auto-accept rule %q to %q", kind, rule.Mode))
			}
			c.Rules[kind] = api.AIRule{Mode: rule.Mode, MinConfidence: rule.MinConfidence}
		}
		if err := s.saveSetting(ctx, tx, "ai", c); err != nil {
			return err
		}
		return s.saveSetting(ctx, tx, "ai_state", state)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	s.wake()
	s.getAISettings(w, r)
}

// testAIKey sends one very small request with the stored key.
func (s *Server) testAIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.aiConfig(ctx)
	if err != nil {
		fail(w, r, err)
		return
	}
	key, err := s.box.Unseal(c.KeyEnc)
	if err != nil || key == "" {
		writeJSON(w, http.StatusOK, api.TestResult{Message: "There is no key to test. Paste a key and save it first."})
		return
	}
	_, err = s.provider.Complete(ctx, key, ai.Request{
		Model: c.Model,
		User:  `Answer with {"ok": true}.`,
		Schema: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"ok"},
			"properties": map[string]any{"ok": map[string]any{"type": "boolean"}}},
	})
	if err != nil {
		if ai.KindOf(err) == ai.KeyProblem {
			_ = s.setAIState(ctx, "paused", err.Error(), c.KeyEnc)
		}
		writeJSON(w, http.StatusOK, api.TestResult{Message: err.Error()})
		return
	}
	_ = s.setAIState(ctx, "ok", "", c.KeyEnc)
	s.wake()
	writeJSON(w, http.StatusOK, api.TestResult{OK: true, Message: fmt.Sprintf("The key works with %s.", c.Model)})
}

// ---- Admin: GitHub ---------------------------------------------------------

func (s *Server) getGitHubSettings(w http.ResponseWriter, r *http.Request) {
	var c githubConfig
	if err := s.loadSetting(r.Context(), s.pool, "github", &c); err != nil {
		fail(w, r, err)
		return
	}
	out := api.GitHubSettings{HasToken: c.TokenEnc != "", TokenHint: c.TokenHint, Login: c.Login, APIURL: c.APIURL}
	if out.HasToken {
		st, err := s.githubStateNow(r.Context(), s.pool)
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Refused, out.RefusedAt, out.Reason = st.Refused, st.Since, st.Reason
	}
	projects, err := s.githubProjects(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	out.Projects = projects
	writeJSON(w, http.StatusOK, out)
}

// githubAddressByToken answers an API token that sends a GitHub API address.
const githubAddressByToken = "An API token cannot change the GitHub API address. Set TESTGEM_GITHUB_API on the server, or change the address with a browser sign-in."

// updateGitHubSettings stores the token. It tests the token first, so that a
// wrong token is never saved.
func (s *Server) updateGitHubSettings(w http.ResponseWriter, r *http.Request) {
	var in api.GitHubSettingsUpdate
	if !readJSON(w, r, &in) {
		return
	}
	// An API token cannot change the address that testgem sends the GitHub
	// token to, also not together with a token: no screen shows that
	// address. (Code review, 2026-12-09: a leaked admin token set the address
	// of its own server. testgem removed the stored token, the admin typed
	// the token again, and the check of the new token sent it to that
	// server.) The check is here, before each call to GitHub.
	if in.APIURL != nil && viaToken(r) {
		writeError(w, http.StatusForbidden, githubAddressByToken)
		return
	}
	ctx := r.Context()
	var c githubConfig
	if err := s.loadSetting(ctx, s.pool, "github", &c); err != nil {
		fail(w, r, err)
		return
	}
	if in.APIURL != nil {
		c.APIURL = strings.TrimRight(strings.TrimSpace(*in.APIURL), "/")
		if c.APIURL != "" && !strings.HasPrefix(c.APIURL, "https://") && !strings.HasPrefix(c.APIURL, "http://") {
			writeFieldError(w, "api_url", "Enter an address that starts with https://.")
			return
		}
	}
	me := currentUser(r).ID
	if in.Token != nil {
		token := strings.TrimSpace(*in.Token)
		if token == "" {
			c.TokenEnc, c.TokenHint, c.Login = "", "", ""
			logActivity(ctx, s.pool, nil, &me, "Disconnected GitHub")
		} else {
			apiURL := c.APIURL
			if apiURL == "" {
				apiURL = s.cfg.GitHubAPI
			}
			login, err := github.New(apiURL, token).Login(ctx)
			if errors.Is(err, github.ErrAuth) {
				writeFieldError(w, "token", "GitHub refused this token. Check that you copied all of it and that it has not expired.")
				return
			}
			if err != nil {
				writeFieldError(w, "token", err.Error())
				return
			}
			if c.TokenEnc, err = s.box.Seal(token); err != nil {
				fail(w, r, err)
				return
			}
			c.TokenHint, c.Login = hint(token), login
			logActivity(ctx, s.pool, nil, &me, "Connected GitHub as "+login)
		}
	}
	saved, removed, err := s.saveGitHubSettings(ctx, c, in.Token != nil)
	if err != nil {
		fail(w, r, err)
		return
	}
	if removed {
		// The stored token must not go to a server that the admin did not
		// give it to (saveGitHubSettings).
		logActivity(ctx, s.pool, nil, &me, "Changed the GitHub API address. testgem removed the stored token: add the token again")
	}
	if (in.Token != nil || in.APIURL != nil) && saved.TokenEnc != "" {
		// A new token or another GitHub server can see other repositories.
		s.recheckReposAfterSave(ctx)
	}
	s.getGitHubSettings(w, r)
}

// auditPage is how many entries one page of the audit log has.
const auditPage = 50

// activityRows reads entries of the activity log, newest first. The filters
// come from the address: project (a key, or "none" for the entries of the
// install), actor ("ai", or the ID of a member), q (a part of the text) and
// before (an entry ID: only older entries).
//
// For an API token, q looks in the text that the token gets, with "[secret]"
// in place of each secret value. Else the count of the entries tells if a
// guess of a secret value is correct. That search is in Go, so one request
// reads auditScan entries at most. stopped is then the ID of the last entry
// that it read, when older entries can be left: the search goes on from
// there (before = stopped). Else stopped is 0.
func (s *Server) activityRows(r *http.Request, limit int) (out []api.Activity, stopped int64, err error) {
	q := r.URL.Query()
	where := []string{"true"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if v := strings.ToUpper(strings.TrimSpace(q.Get("project"))); v == "NONE" {
		where = append(where, "a.project_id is null")
	} else if v != "" {
		// An old key of the project works too, as in the other routes.
		k := arg(v)
		where = append(where, "(p.key = "+k+" or a.project_id = (select x.project_id from project_key_aliases x where x.key = "+k+"))")
	}
	if v := q.Get("actor"); v == "ai" {
		where = append(where, "a.actor_kind = 'ai'")
	} else if id, err := strconv.ParseInt(v, 10, 64); err == nil {
		where = append(where, "a.actor_kind = 'user' and a.actor_id = "+arg(id))
	}
	find := strings.TrimSpace(q.Get("q"))
	afterScrub := find != "" && fromMCP(r.Context()) != nil
	if find != "" && !afterScrub {
		where = append(where, "a.text ilike "+arg("%"+likeEscape(find)+"%"))
	}
	if id, err := strconv.ParseInt(q.Get("before"), 10, 64); err == nil {
		where = append(where, "a.id < "+arg(id))
	}
	// page reads up to n entries that are older than the entry "before" (0: from the newest).
	page := func(before int64, n int) ([]api.Activity, error) {
		w, a := slices.Clone(where), slices.Clone(args)
		if before > 0 {
			a = append(a, before)
			w = append(w, "a.id < $"+strconv.Itoa(len(a)))
		}
		a = append(a, n)
		rows, err := s.pool.Query(r.Context(), `
			select a.id, a.actor_kind, u.id, u.name, a.text, coalesce(p.key, ''), a.created_at
			from activity a left join users u on u.id = a.actor_id left join projects p on p.id = a.project_id
			where `+strings.Join(w, " and ")+` order by a.id desc limit $`+strconv.Itoa(len(a)), a...)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Activity, error) {
			var a api.Activity
			var uid *int64
			var uname *string
			err := row.Scan(&a.ID, &a.ActorKind, &uid, &uname, &a.Text, &a.Project, &a.CreatedAt)
			if uid != nil {
				a.Actor = &api.UserRef{ID: *uid, Name: *uname}
			}
			return a, err
		})
	}
	if !afterScrub {
		out, err = page(0, limit)
		return out, 0, err
	}
	secrets, err := s.allSecretValues(r.Context())
	if err != nil {
		return nil, 0, err
	}
	find = strings.ToLower(find)
	out = []api.Activity{}
	for before, read := int64(0), 0; ; {
		batch := min(500, auditScan-read)
		rows, err := page(before, batch)
		if err != nil {
			return nil, 0, err
		}
		for _, a := range rows {
			// The match is on the text that the token gets. The entry keeps
			// its stored text: the token guard takes the secret values out
			// of the answer (each user of this search is a route of Admin,
			// adminRoute). A second replace would change the mark itself
			// when a secret value is a part of it: "[[secret]]" for the
			// value "secret". (Code review, 2026-12-09.)
			if strings.Contains(strings.ToLower(scrub(a.Text, secrets)), find) {
				if out = append(out, a); len(out) == limit {
					return out, 0, nil
				}
			}
		}
		if len(rows) < batch {
			return out, 0, nil
		}
		before = rows[len(rows)-1].ID
		if read += len(rows); read >= auditScan {
			return out, before, nil
		}
	}
}

// auditScan is how many entries one search of a token reads at most
// (activityRows). Without a limit, a search for a text that no entry has
// read the whole table, and took the secret values out of each entry. (Code
// review, 2026-12-09.)
var auditScan = 10000

// listActivity gives the newest entries, for "Recent activity".
func (s *Server) listActivity(w http.ResponseWriter, r *http.Request) {
	out, _, err := s.activityRows(r, auditPage)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// listAudit gives one page of the audit log, with the filters of the address.
func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	rows, stopped, err := s.activityRows(r, auditPage+1) // one more: is there a next page?
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.AuditPage{Entries: rows}
	switch {
	case len(rows) > auditPage:
		out.Entries, out.More = rows[:auditPage], true
	case stopped != 0:
		// The search of a token stopped at its limit, with this page not full.
		out.More, out.Before = true, stopped
	}
	writeJSON(w, http.StatusOK, out)
}

// actorName is who made an entry of the activity log, as text.
func actorName(a api.Activity) string {
	switch {
	case a.ActorKind == "ai":
		return "testgem AI"
	case a.Actor != nil:
		return a.Actor.Name
	}
	return "A removed member"
}

// exportAudit gives the audit log as a CSV file, with the same filters, up to
// 10,000 entries.
func (s *Server) exportAudit(w http.ResponseWriter, r *http.Request) {
	rows, _, err := s.activityRows(r, 10000)
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="testgem-audit-log.csv"`)
	out := csv.NewWriter(w)
	_ = out.Write([]string{"time", "who", "project", "what"})
	for _, a := range rows {
		_ = out.Write([]string{a.CreatedAt.UTC().Format(time.RFC3339), csvSafe(actorName(a)), csvSafe(a.Project), csvSafe(a.Text)})
	}
	out.Flush()
}

// csvSafe stops a spreadsheet program from reading a text as a formula.
func csvSafe(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
