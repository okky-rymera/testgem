package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// SetMaxPickCases changes how many cases the model gets in a pick, for a
// test. It gives the function that puts the old value back.
func SetMaxPickCases(n int) (restore func()) {
	old := maxPickCases
	maxPickCases = n
	return func() { maxPickCases = old }
}

// MCPRoutes gives the route ("METHOD /api/route") of each tool of the MCP
// server, and the routes that are not tools.
func MCPRoutes() (tools map[string]string, notOffered map[string]string) {
	tools = map[string]string{}
	for _, t := range mcpTools {
		tools[t.method+" /api"+t.path] = t.name
	}
	return tools, mcpNotOffered
}

// CleanStepImages runs the cleanup of the step screenshots that no save used.
func (s *Server) CleanStepImages(ctx context.Context) { s.cleanStepImages(ctx) }

// FilePath gives the place of a stored file in the data folder.
func (s *Server) FilePath(id string) string { return s.attachmentPath(id) }

// SetUploadLinkLife changes how long a screenshot upload link works, for a
// test. It gives the function that puts the old value back.
func SetUploadLinkLife(d time.Duration) (restore func()) {
	old := uploadLinkLife
	uploadLinkLife = d
	return func() { uploadLinkLife = old }
}

// NoteGitHubAuth stores what an answer of GitHub said about a token: the
// path of each GitHub call, for a test of the rule about an old token.
func (s *Server) NoteGitHubAuth(ctx context.Context, tokenEnc, apiURL string, accepted bool, message string) {
	s.noteGitHubAuth(ctx, tokenEnc, apiURL, accepted, message)
}

// StaleGitHubSave saves another GitHub API address as the settings route
// does, with the settings that it read before another save: between runs
// after the read and before the save.
func (s *Server) StaleGitHubSave(ctx context.Context, apiURL string, between func()) (removed bool, err error) {
	var c githubConfig
	if err := s.loadSetting(ctx, s.pool, "github", &c); err != nil {
		return false, err
	}
	c.APIURL = apiURL
	between()
	_, removed, err = s.saveGitHubSettings(ctx, c, false)
	return removed, err
}

// SetRepoWait makes the longest wait for GitHub in a check of a repository
// shorter, for a test of a GitHub that does not answer.
func (s *Server) SetRepoWait(d time.Duration) { s.repoWait = d }

// SetLoginClock gives the limit on wrong passwords another clock, for a test
// of the waits.
func (s *Server) SetLoginClock(now func() time.Time) { s.logins.now, s.profileTries.now = now, now }

// TokenRuleRoutes gives the routes that have a rule for a request with an
// API token (tokenRules).
func TokenRuleRoutes() map[string]bool {
	out := map[string]bool{}
	for route := range tokenRules {
		out[route] = true
	}
	return out
}

// FailGuardReads makes the next n reads of secret values of the token guard
// fail, as a database that does not answer after the route saved its change.
func (s *Server) FailGuardReads(n int64) { s.failGuardReads.Store(n) }

// SetAuditScan changes how many entries one search of a token reads in the
// audit log, for a test. It gives the function that puts the old value back.
func SetAuditScan(n int) (restore func()) {
	old := auditScan
	auditScan = n
	return func() { auditScan = old }
}

// SetTransferWaits makes the time limits of a request shorter, for a test:
// for the body, for the answer, and both for a route that takes or gives a
// file.
func (s *Server) SetTransferWaits(body, answer, file time.Duration) {
	s.bodyWait, s.answerWait, s.fileWait = body, answer, file
}

// LimitTime gives h the time limits of a request, as each route has them.
func (s *Server) LimitTime(h http.Handler) http.Handler { return s.limitTime(h) }

// BigTransfer gives h the limits of a route that takes or gives a file.
func (s *Server) BigTransfer(h http.Handler) http.Handler { return s.bigTransfer(h) }

// AdminRoute says if the token guard takes the secret values of all projects
// out of each answer of the route.
func AdminRoute(route string) bool { return adminRoute(route) }

// FillLoginGuard fills the limit on wrong passwords with accounts that used
// their free tries just now, so that it has no room for one more account.
func (s *Server) FillLoginGuard() { fillGuard(s.logins) }

// FillProfileGuard does the same for the count of the "current password"
// check of "Your settings".
func (s *Server) FillProfileGuard() { fillGuard(s.profileTries) }

func fillGuard(g *loginGuard) {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := 0; len(g.tries) < loginMaxEntries; i++ {
		g.tries[fmt.Sprintf("filler-%d@example.test", i)] = &loginTry{tries: loginFreeTries, last: now, until: now.Add(loginFirstWait)}
	}
}

// SetAfterCodeMapRead runs f in the sync after it reads the files of the code
// map. An error of f is an error of that check. It gives the function that
// takes f away.
func SetAfterCodeMapRead(f func() error) (restore func()) {
	afterCodeMapRead = f
	return func() { afterCodeMapRead = nil }
}

// TakeWake says if the AI worker was told that there is new work, and clears
// that signal.
func (s *Server) TakeWake() bool {
	select {
	case <-s.wakeCh:
		return true
	default:
		return false
	}
}

// OldGuideHash is the hash of the guide of a test as compareRule 6 or 8
// made it, or as it is made now.
func (s *Server) OldGuideHash(ctx context.Context, testID int64, rule int) (hash string, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		c, _, err := loadCodeCase(ctx, tx, testID, false)
		if err != nil {
			return err
		}
		g, err := loadGuide(ctx, tx, c)
		switch rule {
		case 6:
			hash = g.OldHash
		case 8:
			hash = g.RowsTextHash
		default:
			hash = g.Hash
		}
		return err
	})
	return hash, err
}

// OldCodeHash is the hash of a Playwright test as testgem made it before it
// read the code that runs before the test.
func OldCodeHash(code string) string { return hashOf(code) }
