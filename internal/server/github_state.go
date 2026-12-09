package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/github"
)

// The state of the GitHub connection: whether GitHub accepts the token of the
// install (the settings row github_state), and whether the token can read the
// repository of each project (projects.repo_state). The screens warn with it
// before a person clicks "Sync now".

type githubState struct {
	Refused bool       `json:"refused"`
	Since   *time.Time `json:"since"`
	Reason  string     `json:"reason"` // the words of GitHub, for example "401 · Bad credentials"
}

// repoCheckWait is the longest wait for GitHub in a check of a repository
// that a person waits for (a save, the field of a screen). Server.repoWait
// holds it; a test makes it shorter.
const repoCheckWait = 10 * time.Second

// repoRecheckBudget is the longest time that a check of all repositories
// (after a token save or "Test token") takes. The sync checks the others.
const repoRecheckBudget = 30 * time.Second

func (s *Server) githubStateNow(ctx context.Context, q querier) (githubState, error) {
	var st githubState
	err := s.loadSetting(ctx, q, "github_state", &st)
	return st, err
}

// lockGitHubSettings locks the row of the token and gives the stored
// settings.
func (s *Server) lockGitHubSettings(ctx context.Context, tx pgx.Tx) (githubConfig, error) {
	// The row must be there, or there is nothing to lock.
	if _, err := tx.Exec(ctx, `insert into settings (key, value) values ('github', '{}') on conflict (key) do nothing`); err != nil {
		return githubConfig{}, err
	}
	if _, err := tx.Exec(ctx, `select key from settings where key = 'github' for update`); err != nil {
		return githubConfig{}, err
	}
	var c githubConfig
	err := s.loadSetting(ctx, tx, "github", &c)
	return c, err
}

// noteGitHubAuth stores what an answer of GitHub says about the token, when
// that changes the state. tokenEnc and apiURL are the stored token and API
// address that the call used: when an admin saved another token or another
// address in the meantime, the answer says nothing about the new settings,
// and the state does not change (as setAIState).
func (s *Server) noteGitHubAuth(ctx context.Context, tokenEnc, apiURL string, accepted bool, message string) {
	ctx = context.WithoutCancel(ctx)
	// Most answers change nothing: one read, no write.
	if st, err := s.githubStateNow(ctx, s.pool); err == nil && st.Refused != accepted {
		return
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		stored, err := s.lockGitHubSettings(ctx, tx)
		if err != nil || stored.TokenEnc != tokenEnc || stored.APIURL != apiURL {
			return err
		}
		st, err := s.githubStateNow(ctx, tx)
		if err != nil || st.Refused != accepted {
			return err
		}
		if accepted {
			return s.saveSetting(ctx, tx, "github_state", githubState{})
		}
		now := time.Now()
		reason := "401"
		if message = strings.TrimSpace(message); message != "" {
			reason += " · " + message
		}
		return s.saveSetting(ctx, tx, "github_state", githubState{Refused: true, Since: &now, Reason: reason})
	})
	if err != nil {
		slog.Warn("store the state of the GitHub token", "err", err)
	}
}

// saveGitHubSettings stores the settings of the token. A new token, no
// token, or another API address makes the old states say nothing: it forgets
// a refusal and the state of each repository, in the same transaction, so an
// answer to a call with the old settings cannot come in between.
//
// The token goes to the API address with each call. So a token stays only
// when the address stays, or when this save sets the token (tokenSet: the
// admin typed one, or removed it): an admin who names a server sends it the
// token that the admin holds. Else a change of the address removes the stored
// token (removed), and an admin must add it again. Without this rule, a
// person with the session or the API token of an admin could set the address
// of an own server and get the stored token there.
//
// A save that does not set the token takes the token from the stored row,
// under the lock of the settings, never from c: the route read c before the
// lock, and a save that ran in between can have removed that token. (Code
// review, 2026-12-09: two saves of a new address at the same time put the
// token back next to the new address.) saved is what the row holds now.
func (s *Server) saveGitHubSettings(ctx context.Context, c githubConfig, tokenSet bool) (saved githubConfig, removed bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		removed = false
		old, err := s.lockGitHubSettings(ctx, tx)
		if err != nil {
			return err
		}
		if !tokenSet {
			c.TokenEnc, c.TokenHint, c.Login = old.TokenEnc, old.TokenHint, old.Login
			if c.TokenEnc != "" && s.githubAPI(old.APIURL) != s.githubAPI(c.APIURL) {
				c.TokenEnc, c.TokenHint, c.Login = "", "", ""
				removed = true
			}
		}
		saved = c
		if err := s.saveSetting(ctx, tx, "github", c); err != nil {
			return err
		}
		if old.TokenEnc == c.TokenEnc && old.APIURL == c.APIURL {
			return nil
		}
		if err := s.saveSetting(ctx, tx, "github_state", githubState{}); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update projects set repo_state = '' where repo_state <> ''`)
		return err
	})
	return saved, removed, err
}

// githubAPI gives the API address that the calls use for a stored address:
// the stored one, else the one of the environment, else github.com.
func (s *Server) githubAPI(stored string) string {
	for _, a := range []string{stored, s.cfg.GitHubAPI} {
		if a = strings.TrimRight(strings.TrimSpace(a), "/"); a != "" {
			return a
		}
	}
	return github.DefaultAPI
}

// githubFacts is what the access of each repository depends on, apart from
// its own state: is a token stored, and did GitHub refuse it?
type githubFacts struct {
	hasToken bool
	state    githubState
}

func (s *Server) loadGitHubFacts(ctx context.Context) (githubFacts, error) {
	var c githubConfig
	if err := s.loadSetting(ctx, s.pool, "github", &c); err != nil {
		return githubFacts{}, err
	}
	st, err := s.githubStateNow(ctx, s.pool)
	return githubFacts{hasToken: c.TokenEnc != "", state: st}, err
}

// access says if testgem can read the repository at the address. repoState
// is projects.repo_state. It gives nil for an empty address.
func (f githubFacts) access(addr, repoState string) *api.RepoAccess {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}
	repo, ok := github.ParseRepo(addr)
	if !ok {
		return &api.RepoAccess{Repo: addr, State: "bad_address"}
	}
	out := &api.RepoAccess{Repo: repo}
	switch {
	case !f.hasToken:
		out.State = "no_token"
	case f.state.Refused:
		out.State, out.RefusedAt = "refused", f.state.Since
	case repoState == "ok" || repoState == "unseen":
		out.State = repoState
	default:
		out.State = "unknown"
	}
	return out
}

// repoAccess is access with the stored facts.
func (s *Server) repoAccess(ctx context.Context, addr, repoState string) (*api.RepoAccess, error) {
	f, err := s.loadGitHubFacts(ctx)
	if err != nil {
		return nil, err
	}
	return f.access(addr, repoState), nil
}

// checkRepo asks GitHub if the token can read the repository (owner/name).
// It gives "ok" or "unseen", or "" when the answer says nothing about the
// repository: no token, a refused token (noteGitHubAuth stores that), or no
// answer.
func checkRepo(ctx context.Context, gh *github.Client, repo string) string {
	if gh == nil {
		return ""
	}
	err := gh.CanRead(ctx, repo)
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, github.ErrNotFound):
		return "unseen"
	}
	return ""
}

// storeRepoState keeps the result of a check, while the project still has the
// address that was checked. An empty state keeps the stored one.
func (s *Server) storeRepoState(ctx context.Context, projectID int64, addr, state string) error {
	if state == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `update projects set repo_state = $3 where id = $1 and repo_url = $2 and repo_state <> $3`, projectID, addr, state)
	return err
}

// recheckProjectRepo checks the repository of one project now, and stores
// the result. A failed check keeps the old state.
func (s *Server) recheckProjectRepo(ctx context.Context, projectID int64) error {
	gh, err := s.githubClient(ctx)
	if err != nil || gh == nil {
		return err
	}
	_, err = s.checkProjectRepo(ctx, gh, projectID)
	return err
}

// checkProjectRepo checks the repository of one project with gh, and stores
// the result. It gives the state, or "" when GitHub gave no answer about the
// repository (also for an address that is not a repository).
func (s *Server) checkProjectRepo(ctx context.Context, gh *github.Client, projectID int64) (string, error) {
	var addr string
	if err := s.pool.QueryRow(ctx, `select repo_url from projects where id = $1`, projectID).Scan(&addr); err != nil {
		return "", err
	}
	repo, ok := github.ParseRepo(addr)
	if !ok {
		return "", nil
	}
	cctx, cancel := context.WithTimeout(ctx, s.repoWait)
	defer cancel()
	state := checkRepo(cctx, gh, repo)
	return state, s.storeRepoState(ctx, projectID, addr, state)
}

// recheckAllRepos checks the repository of each project that is not archived,
// for example after an admin saved a new token. A person waits for it, so it
// stops at the first refusal of the token (the other answers would be the
// same), at the first check with no answer (GitHub is slow or down), and
// after repoRecheckBudget. The sync checks the rest.
func (s *Server) recheckAllRepos(ctx context.Context) error {
	gh, err := s.githubClient(ctx)
	if err != nil || gh == nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `select id from projects where archived_at is null and repo_url <> '' order by id`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	end := time.Now().Add(repoRecheckBudget)
	for _, id := range ids {
		if time.Now().After(end) {
			return nil
		}
		var addr string
		if err := s.pool.QueryRow(ctx, `select repo_url from projects where id = $1`, id).Scan(&addr); err != nil {
			return err
		}
		if _, ok := github.ParseRepo(addr); !ok {
			continue // no call: says nothing about GitHub
		}
		state, err := s.checkProjectRepo(ctx, gh, id)
		if err != nil || state == "" {
			return err
		}
		if st, err := s.githubStateNow(ctx, s.pool); err != nil || st.Refused {
			return err
		}
	}
	return nil
}

// githubProjects lists the projects that are not archived and have a
// repository, each with what testgem knows about its access.
func (s *Server) githubProjects(ctx context.Context) ([]api.GitHubProject, error) {
	rows, err := s.pool.Query(ctx, `select key, name, repo_url, repo_state from projects where archived_at is null and repo_url <> '' order by name, key`)
	if err != nil {
		return nil, err
	}
	type row struct{ Key, Name, Addr, State string }
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return nil, err
	}
	f, err := s.loadGitHubFacts(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.GitHubProject{}
	for _, p := range list {
		a := f.access(p.Addr, p.State)
		out = append(out, api.GitHubProject{Key: p.Key, Name: p.Name, Repo: a.Repo, State: a.State})
	}
	return out, nil
}

// withRepoAccess adds the access to the repository to the answer about one project.
func (s *Server) withRepoAccess(ctx context.Context, p *api.Project) error {
	var state string
	if err := s.pool.QueryRow(ctx, `select repo_state from projects where id = $1`, p.ID).Scan(&state); err != nil {
		return err
	}
	a, err := s.repoAccess(ctx, p.RepoURL, state)
	p.RepoAccess = a
	return err
}

// checkRepoAddress answers GET /api/github/repo-check?repo=…: can testgem read
// the repository at this address now? It is for the Repository field of the
// screens, before a save. It stores nothing.
func (s *Server) checkRepoAddress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	addr := strings.TrimSpace(r.URL.Query().Get("repo"))
	if addr == "" {
		writeFieldError(w, "repo", "Enter the address of a repository.")
		return
	}
	a, err := s.repoAccess(ctx, addr, "")
	if err != nil {
		fail(w, r, err)
		return
	}
	if a.State == "unknown" {
		gh, err := s.githubClient(ctx)
		if err != nil {
			fail(w, r, err)
			return
		}
		cctx, cancel := context.WithTimeout(ctx, s.repoWait)
		defer cancel()
		if state := checkRepo(cctx, gh, a.Repo); state != "" {
			a.State = state
		} else if a, err = s.repoAccess(ctx, addr, ""); err != nil { // GitHub may have refused the token just now
			fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, a)
}

// testGitHub answers POST /api/admin/github/test: an admin asks GitHub again
// if the saved token works, and testgem checks the repository of each project.
func (s *Server) testGitHub(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	gh, err := s.githubClient(ctx)
	if err != nil {
		fail(w, r, err)
		return
	}
	if gh == nil {
		writeError(w, http.StatusConflict, "GitHub is not connected. Save a token first.")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, s.repoWait)
	defer cancel()
	_, err = gh.Login(cctx)
	if err != nil && !errors.Is(err, github.ErrAuth) {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err == nil {
		s.recheckReposAfterSave(ctx)
	}
	s.getGitHubSettings(w, r)
}

// recheckReposAfterSave checks the repositories after a change that is
// stored already. An error goes to the log: the change worked, and the sync
// checks again.
func (s *Server) recheckReposAfterSave(ctx context.Context) {
	if err := s.recheckAllRepos(ctx); err != nil {
		slog.Warn("check the repositories of the projects", "err", err)
	}
}

// recheckRepoAfterSave is recheckReposAfterSave for one project.
func (s *Server) recheckRepoAfterSave(ctx context.Context, projectID int64) {
	if err := s.recheckProjectRepo(ctx, projectID); err != nil {
		slog.Warn("check the repository of a project", "project", projectID, "err", err)
	}
}
