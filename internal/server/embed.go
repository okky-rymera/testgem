package server

// Embeddings: a list of numbers for each case that holds the meaning of its
// text. testgem uses them to find similar cases: for the search of a person
// or an AI tool (find_similar_cases), for the drafts of the AI (so that it
// sees the cases that are near the new ones), and for "AI picks cases for
// what changed" in a large project.
//
// The provider is Voyage AI or Google Gemini, or none. With none, or with a
// database that cannot store vectors, the search is off and each AI task
// works as it did before the embeddings.
//
// The worker makes the embeddings (embedPending). It reads the cases with no
// embedding or an old one, calls the provider with no transaction open, and
// writes each batch in one short transaction. So on SQLite a slow provider
// never holds the one writer.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/db"
)

// embedConfig is the settings row "embed".
type embedConfig struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	KeyEnc   string `json:"key_enc"`
	KeyHint  string `json:"key_hint"`
}

// modelName is the name of the model in the table embeddings, as
// "voyage/voyage-4".
func (c embedConfig) modelName() string { return c.Provider + "/" + c.Model }

// embedUsage is the settings row "embed_usage": the tokens of one month.
type embedUsage struct {
	Month  string  `json:"month"` // 2026-12
	Tokens int64   `json:"tokens"`
	Cost   float64 `json:"cost"`
}

const embedLock = "testgem embed settings"

// embedBatches is how many batches one pass of the worker does, so that
// the AI tasks do not wait for the embeddings of a large project.
const embedBatches = 8

func (s *Server) embedConfig(ctx context.Context, q querier) (embedConfig, aiState, error) {
	var c embedConfig
	var st aiState
	err := s.loadSetting(ctx, q, "embed", &c)
	if err == nil {
		err = s.loadSetting(ctx, q, "embed_state", &st)
	}
	if st.State == "" {
		st.State = "ok"
	}
	return c, st, err
}

// embedReady says if the search for similar cases works now.
func (s *Server) embedReady(c embedConfig, st aiState) bool {
	return c.Provider != "" && c.KeyEnc != "" && s.pool.Vectors() && st.State != "paused" && s.embedders[c.Provider] != nil
}

// The wait after a busy answer of the embedding provider, before testgem
// calls it again by itself. It doubles with each busy answer in a row.
const (
	embedRetry    = time.Minute
	embedMaxRetry = 30 * time.Minute
)

// embedWaits says if testgem must not call the provider now: it was busy,
// and the wait is not over.
func embedWaits(st aiState) bool {
	return st.State == "delayed" && st.RetryAt != nil && time.Now().Before(*st.RetryAt)
}

// setEmbedState stores the state when it changed. keyEnc is the key that
// the call used: when an admin saved another key in the meantime, the
// result says nothing about the new key, and the state does not change.
func (s *Server) setEmbedState(ctx context.Context, state, reason, keyEnc string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.pool.TxLock(ctx, tx, embedLock); err != nil {
			return err
		}
		c, st, err := s.embedConfig(ctx, tx)
		if err != nil {
			return err
		}
		if keyEnc != "" && keyEnc != c.KeyEnc {
			return nil
		}
		now := time.Now()
		if state == "delayed" {
			// Each busy answer in a row doubles the wait: 1, 2, 4 … 30 minutes.
			next := aiState{State: state, Reason: reason, Since: &now, Tries: 1}
			if st.State == "delayed" {
				next.Since, next.Tries = st.Since, st.Tries+1
			}
			wait := min(embedRetry<<min(next.Tries-1, 5), embedMaxRetry)
			at := now.Add(wait)
			next.RetryAt = &at
			return s.saveSetting(ctx, tx, "embed_state", next)
		}
		if st.State == state && st.Reason == reason {
			return nil
		}
		st = aiState{State: state, Reason: reason, Since: &now}
		if state == "ok" {
			st.Since = nil
		}
		return s.saveSetting(ctx, tx, "embed_state", st)
	})
}

// ---- Admin -------------------------------------------------------------------

func (s *Server) getEmbedSettings(w http.ResponseWriter, r *http.Request) {
	out, err := s.readEmbedSettings(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readEmbedSettings(ctx context.Context) (api.EmbedSettings, error) {
	c, st, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		return api.EmbedSettings{}, err
	}
	out := api.EmbedSettings{Provider: c.Provider, Model: c.Model, HasKey: c.KeyEnc != "", KeyHint: c.KeyHint,
		DatabaseReady: s.pool.Vectors(), State: st.State, Reason: st.Reason, Since: st.Since, Providers: []api.EmbedProvider{}}
	if c.Provider == "" || c.KeyEnc == "" {
		out.State, out.Reason, out.Since = "off", "", nil
	}
	for _, p := range ai.EmbedProviders {
		ep := api.EmbedProvider{ID: p.ID, Name: p.Name, Models: []api.EmbedModel{}}
		for _, m := range ai.EmbedModels {
			if m.Provider == p.ID {
				ep.Models = append(ep.Models, api.EmbedModel{ID: m.ID, Name: m.Name, PerMillion: m.PerMillion, Recommended: m.Recommended})
			}
		}
		out.Providers = append(out.Providers, ep)
	}
	// A database with no vector column has no embedding to count.
	embedded, refused := "0", "0"
	if s.pool.Vectors() {
		embedded = "coalesce(sum(case when e.vec is not null then 1 else 0 end), 0)"
		refused = "coalesce(sum(case when e.case_id is not null and e.vec is null then 1 else 0 end), 0)"
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*), `+embedded+`, `+refused+`
		from test_cases c left join embeddings e on e.case_id = c.id and e.model = $1 and e.version_id = c.current_version_id and not e.stale
		where c.archived_at is null and c.current_version_id is not null`, c.modelName()).Scan(&out.Total, &out.Embedded, &out.Refused); err != nil {
		return out, err
	}
	var u embedUsage
	if err := s.loadSetting(ctx, s.pool, "embed_usage", &u); err != nil {
		return out, err
	}
	if u.Month == time.Now().UTC().Format("2006-01") {
		out.TokensThisMonth, out.SpentUSD = u.Tokens, math.Round(u.Cost*100)/100
	}
	return out, nil
}

func (s *Server) updateEmbedSettings(w http.ResponseWriter, r *http.Request) {
	var in api.EmbedSettingsUpdate
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	me := currentUser(r).ID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.pool.TxLock(ctx, tx, embedLock); err != nil {
			return err
		}
		c, st, err := s.embedConfig(ctx, tx)
		if err != nil {
			return err
		}
		old := c
		if in.Provider != nil && *in.Provider != c.Provider {
			p := *in.Provider
			if p != "" && !slices.ContainsFunc(ai.EmbedProviders, func(x struct{ ID, Name string }) bool { return x.ID == p }) {
				return errField("provider", "Choose a provider from the list.")
			}
			// The key of one provider does not work at another.
			c = embedConfig{Provider: p, Model: ai.DefaultEmbedModel(p)}
			if p == "" {
				logActivity(ctx, tx, nil, &me, "Turned off the embeddings")
			} else {
				logActivity(ctx, tx, nil, &me, "Changed the embedding provider to "+embedProviderName(p))
			}
		}
		if in.Model != nil && c.Provider != "" {
			m := *in.Model
			if m == "" {
				m = ai.DefaultEmbedModel(c.Provider)
			}
			if _, ok := ai.EmbedModelOf(c.Provider, m); !ok {
				return errField("model", "Choose a model from the list.")
			}
			if m != c.Model {
				model, _ := ai.EmbedModelOf(c.Provider, m)
				logActivity(ctx, tx, nil, &me, "Changed the embedding model to "+model.Name)
			}
			c.Model = m
		}
		if in.APIKey != nil {
			if c.Provider == "" {
				return errField("api_key", "Choose a provider first.")
			}
			key := strings.TrimSpace(*in.APIKey)
			if c.KeyEnc, err = s.box.Seal(key); err != nil {
				return err
			}
			if key == "" {
				c.KeyEnc = ""
			}
			c.KeyHint = hint(key)
			if key == "" {
				logActivity(ctx, tx, nil, &me, "Removed the embedding key")
			} else {
				logActivity(ctx, tx, nil, &me, "Changed the embedding key")
			}
		}
		if c.modelName() != old.modelName() {
			// Vectors of two models cannot be compared. The worker makes all
			// embeddings again with the new model.
			if _, err := tx.Exec(ctx, `delete from embeddings`); err != nil {
				return err
			}
		}
		if c != old {
			// A new key or provider gets a new chance. The worker pauses again
			// if it fails, and it tries the refused texts again.
			st = aiState{State: "ok"}
			if s.pool.Vectors() {
				if _, err := tx.Exec(ctx, `delete from embeddings where vec is null`); err != nil {
					return err
				}
			}
		}
		if err := s.saveSetting(ctx, tx, "embed", c); err != nil {
			return err
		}
		return s.saveSetting(ctx, tx, "embed_state", st)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	s.wake()
	s.getEmbedSettings(w, r)
}

// embedProviderName gives the name of the provider that people read.
func embedProviderName(id string) string {
	for _, p := range ai.EmbedProviders {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// testEmbedKey makes the embedding of one short text with the stored key.
func (s *Server) testEmbedKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, _, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		fail(w, r, err)
		return
	}
	key, err := s.box.Unseal(c.KeyEnc)
	if err != nil || key == "" || c.Provider == "" {
		writeJSON(w, http.StatusOK, api.TestResult{Message: "There is no key to test. Choose a provider, paste a key and save it first."})
		return
	}
	res, err := s.embedders[c.Provider].Embed(ctx, key, ai.EmbedRequest{Model: c.Model, Texts: []string{"The customer signs in."}})
	if err != nil {
		if ai.KindOf(err) == ai.KeyProblem {
			_ = s.setEmbedState(ctx, "paused", err.Error(), c.KeyEnc)
		}
		writeJSON(w, http.StatusOK, api.TestResult{Message: err.Error()})
		return
	}
	s.addEmbedUsage(ctx, c.Model, res.Tokens)
	_ = s.setEmbedState(ctx, "ok", "", c.KeyEnc)
	// The key works: try the texts that the provider refused again.
	if s.pool.Vectors() {
		if _, err := s.pool.Exec(ctx, `delete from embeddings where vec is null`); err != nil {
			fail(w, r, err)
			return
		}
	}
	s.wake()
	msg := fmt.Sprintf("The key works with %s.", c.Model)
	if !s.pool.Vectors() {
		msg += " The database cannot store vectors: add the pgvector extension to it."
	}
	writeJSON(w, http.StatusOK, api.TestResult{OK: true, Message: msg})
}

// addEmbedUsage adds the tokens of one call to the count of the month. The
// lock keeps two calls at the same time from writing over each other.
func (s *Server) addEmbedUsage(ctx context.Context, model string, tokens int64) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.pool.TxLock(ctx, tx, embedLock); err != nil {
			return err
		}
		var u embedUsage
		if err := s.loadSetting(ctx, tx, "embed_usage", &u); err != nil {
			return err
		}
		if month := time.Now().UTC().Format("2006-01"); u.Month != month {
			u = embedUsage{Month: month}
		}
		u.Tokens += tokens
		u.Cost += ai.EmbedCost(model, tokens)
		return s.saveSetting(ctx, tx, "embed_usage", u)
	})
	if err != nil {
		slog.Error("embeddings: usage", "err", err)
	}
}

// ---- The worker --------------------------------------------------------------

// embedText is the text of a case for its embedding: the title, the tags,
// the own preconditions and the steps, with the shared steps written out.
// It has no test data, no folder and no key: these do not change the
// meaning, and a change of them would make a new embedding.
func embedText(ctx context.Context, q querier, projectID, versionID int64, secrets []string) (string, error) {
	c, err := loadContent(ctx, q, versionID)
	if err != nil {
		return "", err
	}
	if err := attachShared(ctx, q, projectID, c.Steps); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(c.Title)
	if len(c.Tags) > 0 {
		b.WriteString("\nTags: " + strings.Join(c.Tags, ", "))
	}
	if len(c.Preconditions) > 0 {
		b.WriteString("\nPreconditions:")
		for _, p := range c.Preconditions {
			b.WriteString("\n- " + p.Text)
		}
	}
	if steps := flatSteps(c.Steps); len(steps) > 0 {
		b.WriteString("\nSteps:")
		for i, st := range steps {
			fmt.Fprintf(&b, "\n%d. %s", i+1, st.Action)
			if st.Expected != "" {
				b.WriteString(" -> " + st.Expected)
			}
		}
	}
	return cutRunes(scrub(b.String(), secrets), ai.MaxEmbedText), nil
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// embedPending makes the embeddings that are missing or old, at most
// embedBatches batches. It gives true when more work waits.
func (s *Server) embedPending(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	c, st, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		slog.Error("embeddings: settings", "err", err)
		return false
	}
	if !s.embedReady(c, st) || embedWaits(st) {
		return false
	}
	key, err := s.box.Unseal(c.KeyEnc)
	if err != nil {
		_ = s.setEmbedState(ctx, "paused", err.Error(), c.KeyEnc)
		return false
	}
	model := c.modelName()
	secrets := map[int64][]string{}
	for range embedBatches {
		type todo struct {
			CaseID, ProjectID, VersionID int64
			OldHash                      string
			HasVec                       bool
			text, hash                   string
			// unreadable: testgem cannot make the text. The case gets a row
			// with no vector, as a refused text, so the others go on.
			unreadable bool
		}
		rows, err := s.pool.Query(ctx, `
			select c.id, c.project_id, c.current_version_id, coalesce(e.text_hash, ''), coalesce(e.model = $1 and e.vec is not null, false)
			from test_cases c left join embeddings e on e.case_id = c.id
			where c.archived_at is null and c.current_version_id is not null
			  and (e.case_id is null or e.model <> $1 or e.version_id <> c.current_version_id or e.stale)
			order by c.id limit $2`, model, ai.EmbedBatch)
		if err != nil {
			slog.Error("embeddings: read cases", "err", err)
			return false
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[todo])
		if err != nil {
			slog.Error("embeddings: read cases", "err", err)
			return false
		}
		if len(list) == 0 {
			return false
		}
		var send []*todo
		for i := range list {
			t := &list[i]
			if _, ok := secrets[t.ProjectID]; !ok {
				if secrets[t.ProjectID], err = s.secretValues(ctx, t.ProjectID); err != nil {
					slog.Error("embeddings: secret values", "err", err)
					return false
				}
			}
			if t.text, err = embedText(ctx, s.pool, t.ProjectID, t.VersionID, secrets[t.ProjectID]); err != nil {
				if ctx.Err() != nil {
					return false
				}
				slog.Error("embeddings: case text", "case", t.CaseID, "err", err)
				t.unreadable = true
				continue
			}
			t.hash = hashOf(t.text)
			// The same text as the stored embedding: keep it, with no call.
			if !(t.HasVec && t.hash == t.OldHash) {
				send = append(send, t)
			}
		}
		vecs := make([][]float32, len(send))
		var tokens int64
		var refused []string
		// stop is the state after a busy answer ("delayed") or a key error
		// ("paused") while testgem sends the texts one at a time.
		var stop, stopReason string
		if len(send) > 0 {
			texts := make([]string, len(send))
			for i, t := range send {
				texts[i] = t.text
			}
			// No transaction is open during the call.
			res, err := s.embedders[c.Provider].Embed(ctx, key, ai.EmbedRequest{Model: c.Model, Texts: texts})
			switch {
			case err == nil:
				vecs, tokens = res.Vectors, res.Tokens
			case ai.KindOf(err) == ai.KeyProblem:
				_ = s.setEmbedState(ctx, "paused", err.Error(), c.KeyEnc)
				return false
			case ai.KindOf(err) == ai.Busy:
				_ = s.setEmbedState(ctx, "delayed", err.Error(), c.KeyEnc)
				return false
			default:
				// The provider refused a text. Send each one alone, so that one
				// bad text does not stop the others. A refused case gets a row
				// with no vector: it is not tried again until it changes.
				if len(send) == 1 {
					// The batch was this one text: the answer is its answer.
					refused = append(refused, err.Error())
					break
				}
				done := 0 // the texts that have an answer: a vector or a refusal
				for i, t := range send {
					res, err := s.embedders[c.Provider].Embed(ctx, key, ai.EmbedRequest{Model: c.Model, Texts: []string{t.text}})
					if err == nil {
						vecs[i], tokens = res.Vectors[0], tokens+res.Tokens
						done = i + 1
						continue
					}
					switch ai.KindOf(err) {
					case ai.Other:
						refused = append(refused, err.Error())
						done = i + 1
						continue
					case ai.KeyProblem:
						stop, stopReason = "paused", err.Error()
					default: // ai.Busy
						stop, stopReason = "delayed", err.Error()
					}
					break
				}
				passed := done - len(refused)
				switch {
				case passed == 0 && stop != "":
					// No text passed: a refusal can be a wrong request. Store
					// nothing; the wait or the pause starts now.
					_ = s.setEmbedState(ctx, stop, stopReason, c.KeyEnc)
					return false
				case passed == 0 && len(refused) > 1:
					// Each text refused: the request is wrong, not the texts (for
					// example a provider that changed its API). Store nothing, and
					// pause until an admin saves a key or a key test passes.
					_ = s.setEmbedState(ctx, "paused", "The provider refused each text: "+refused[0], c.KeyEnc)
					return false
				}
				// A busy answer or a key error in the middle: keep the answers
				// that came before it. The other texts wait for the next pass.
				send, vecs = send[:done], vecs[:done]
			}
		}
		store := func(tx pgx.Tx, t *todo, vec []float32) error {
			var text *string
			if vec != nil {
				v := db.VectorText(vec)
				text = &v
			}
			_, err := tx.Exec(ctx, `
				insert into embeddings (case_id, project_id, model, version_id, text_hash, stale, vec)
				values ($1, $2, $3, $4, $5, false, `+s.pool.Kind().VectorParam(6)+`)
				on conflict (case_id) do update set project_id = excluded.project_id, model = excluded.model, version_id = excluded.version_id,
					text_hash = excluded.text_hash, stale = false, vec = excluded.vec, created_at = now()`,
				t.CaseID, t.ProjectID, model, t.VersionID, t.hash, text)
			return err
		}
		err = s.inTx(ctx, func(tx pgx.Tx) error {
			for i := range list {
				t := &list[i]
				if t.unreadable {
					if err := store(tx, t, nil); err != nil {
						return err
					}
					continue
				}
				if t.HasVec && t.hash == t.OldHash {
					if _, err := tx.Exec(ctx, `update embeddings set version_id = $2, stale = false where case_id = $1`, t.CaseID, t.VersionID); err != nil {
						return err
					}
				}
			}
			for i, t := range send {
				if err := store(tx, t, vecs[i]); err != nil {
					return err
				}
			}
			return nil
		})
		if errors.Is(err, context.Canceled) {
			return false
		}
		if err != nil {
			slog.Error("embeddings: store", "err", err)
			return false
		}
		if tokens > 0 {
			s.addEmbedUsage(ctx, c.Model, tokens)
		}
		if stop != "" {
			_ = s.setEmbedState(ctx, stop, stopReason, c.KeyEnc)
			return false
		}
		if len(refused) > 0 {
			_ = s.setEmbedState(ctx, "ok", "The provider refused a text: "+refused[0], c.KeyEnc)
		} else if len(send) > 0 {
			_ = s.setEmbedState(ctx, "ok", "", c.KeyEnc)
		}
	}
	return true
}

// markSharedStale makes the worker read the text of each case that uses the
// shared step again: the lines of the shared step are a part of the text.
func markSharedStale(ctx context.Context, q dbtx, sharedID int64) error {
	_, err := q.Exec(ctx, `
		update embeddings set stale = true where case_id in (
			select c.id from test_cases c join case_version_steps s on s.version_id = c.current_version_id where s.shared_step_id = $1
			union
			-- An own precondition that is the shared step has its title as its text.
			select c.id from test_cases c
			join case_version_preconds p on p.version_id = c.current_version_id and p.shared_step
			join case_version_setup_steps s on s.version_id = p.version_id and s.precond = p.position
			where s.shared_step_id = $1)`, sharedID)
	return err
}

// ---- The search ----------------------------------------------------------------

// errNoEmbeddings is the answer of a search when the embeddings are off.
var errNoEmbeddings = errStatus(http.StatusConflict, "The search for similar cases is off. An admin turns it on in Admin › AI › Embeddings.")

// embedQuery gives the embedding of a search text of a project. The secret
// values of the project are taken out first.
func (s *Server) embedQuery(ctx context.Context, projectID int64, text string) ([]float32, error) {
	c, st, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	if !s.embedReady(c, st) {
		return nil, errNoEmbeddings
	}
	if embedWaits(st) {
		return nil, &ai.Error{Kind: ai.Busy, Message: fmt.Sprintf("%s testgem tries again at %s.", st.Reason, st.RetryAt.UTC().Format("15:04 UTC"))}
	}
	key, err := s.box.Unseal(c.KeyEnc)
	if err != nil {
		return nil, err
	}
	secrets, err := s.secretValues(ctx, projectID)
	if err != nil {
		return nil, err
	}
	res, err := s.embedders[c.Provider].Embed(ctx, key, ai.EmbedRequest{Model: c.Model, Texts: []string{cutRunes(scrub(text, secrets), ai.MaxEmbedText)}, Query: true})
	if err != nil {
		switch ai.KindOf(err) {
		case ai.KeyProblem:
			_ = s.setEmbedState(ctx, "paused", err.Error(), c.KeyEnc)
		case ai.Busy:
			_ = s.setEmbedState(ctx, "delayed", err.Error(), c.KeyEnc)
		}
		return nil, err
	}
	s.addEmbedUsage(ctx, c.Model, res.Tokens)
	// The provider answers again: the wait ends, and the count of busy
	// answers in a row starts again. (A refused text of the worker keeps its
	// reason: that state is "ok".)
	if st.State == "delayed" {
		_ = s.setEmbedState(ctx, "ok", "", c.KeyEnc)
	}
	return res.Vectors[0], nil
}

// similarTo gives the cases of the project that are nearest to vec, nearest
// first. skip is a case that must not be in the list (0: none). With drafts
// false, only accepted cases.
func (s *Server) similarTo(ctx context.Context, projectID int64, vec []float32, skip int64, drafts bool, limit int) ([]api.SimilarCase, error) {
	c, _, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	k := s.pool.Kind()
	dist := k.CosineDistance("e.vec", k.VectorParam(3))
	rows, err := s.pool.Query(ctx, `
		select c.number, v.title, coalesce(f.name, ''), 1 - `+dist+` as score, c.review_state = 'draft'
		from embeddings e join test_cases c on c.id = e.case_id join case_versions v on v.id = c.current_version_id
		left join folders f on f.id = c.folder_id
		where e.project_id = $1 and e.model = $2 and e.vec is not null and c.archived_at is null and c.id <> $4
		  and ($5 or c.review_state = 'accepted')
		order by score desc, c.number limit $6`, projectID, c.modelName(), db.VectorText(vec), skip, drafts, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.SimilarCase])
	for i := range out {
		out[i].Score = math.Round(max(0, min(1, out[i].Score))*1000) / 1000
	}
	if out == nil {
		out = []api.SimilarCase{}
	}
	return out, err
}

// caseVector gives the stored embedding of a case, or nil when it has none
// of the model that is set now.
func (s *Server) caseVector(ctx context.Context, caseID int64) ([]float32, error) {
	c, _, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	asText := "e.vec::text"
	if s.pool.Kind() == db.SQLite {
		asText = "vec_to_json(e.vec)"
	}
	var text string
	err = s.pool.QueryRow(ctx, `select `+asText+` from embeddings e where e.case_id = $1 and e.model = $2 and e.vec is not null`,
		caseID, c.modelName()).Scan(&text)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var vec []float32
	return vec, json.Unmarshal([]byte(text), &vec)
}

// GET /api/projects/{key}/cases/similar?q=text or ?case=n, &limit=, &drafts=1
func (s *Server) similarCases(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	number, _ := strconv.Atoi(r.URL.Query().Get("case"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	if (q == "") == (number == 0) {
		respondErr(w, r, errField("q", "Give a text (q) or a case number (case), not both."))
		return
	}
	c, st, err := s.embedConfig(ctx, s.pool)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !s.embedReady(c, st) {
		respondErr(w, r, errNoEmbeddings)
		return
	}
	var vec []float32
	var skip int64
	if number > 0 {
		if err := s.pool.QueryRow(ctx, `select id from test_cases where project_id = $1 and number = $2`, p.ID, number).Scan(&skip); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				respondErr(w, r, errStatus(http.StatusNotFound, "No such case."))
				return
			}
			fail(w, r, err)
			return
		}
		if vec, err = s.caseVector(ctx, skip); err != nil {
			fail(w, r, err)
			return
		}
		if vec == nil {
			respondErr(w, r, errStatus(http.StatusConflict, caseKey(p.Key, number)+" has no embedding yet. testgem makes it in a few minutes."))
			return
		}
	} else {
		if utf8.RuneCountInString(q) > 2000 {
			respondErr(w, r, errField("q", "Use 2000 characters or less."))
			return
		}
		if vec, err = s.embedQuery(ctx, p.ID, q); err != nil {
			var e *ai.Error
			if errors.As(err, &e) {
				respondErr(w, r, errStatus(http.StatusBadGateway, "The embedding provider failed: "+e.Message))
				return
			}
			respondErr(w, r, err)
			return
		}
	}
	out := api.SimilarCases{}
	drafts := r.URL.Query().Get("drafts") == "1"
	if out.Cases, err = s.similarTo(ctx, p.ID, vec, skip, drafts, limit); err != nil {
		fail(w, r, err)
		return
	}
	// Missing counts the cases that the search can give, as similarTo: the
	// accepted cases, and the drafts with drafts=1.
	if err := s.pool.QueryRow(ctx, `
		select count(*) from test_cases c
		where c.project_id = $1 and c.archived_at is null and c.current_version_id is not null
		  and ($3 or c.review_state = 'accepted') and not exists (
			select 1 from embeddings e where e.case_id = c.id and e.model = $2 and e.vec is not null)`, p.ID, c.modelName(), drafts).Scan(&out.Missing); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
