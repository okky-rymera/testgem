// Package server holds the HTTP API of testgem.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/config"
	"github.com/testgem/testgem/internal/db"
	"github.com/testgem/testgem/internal/secret"
)

type Server struct {
	cfg      config.Config
	pool     db.DB
	web      fs.FS // the built screens; nil in dev mode
	box      *secret.Box
	provider ai.Provider
	// embedders are the embedding providers by name (voyage, google).
	embedders map[string]ai.Embedder
	wakeCh    chan struct{} // tells the AI worker that there is new work
	// repoWait is the longest wait for GitHub in a check of a repository
	// that a person waits for (repoCheckWait).
	repoWait time.Duration
	// logins limits the wrong passwords for each account (login_guard.go).
	logins *loginGuard
	// profileTries limits the wrong "current password" tries of "Your
	// settings", for each member (the key is the ID of the member). It is
	// apart from logins: a stranger who makes wrong sign-ins with the email
	// of a member must not stop that member from a change of the password in
	// a session that is open. (Code review, 2026-12-09.)
	profileTries *loginGuard
	// failGuardReads makes that many reads of secret values of the token
	// guard fail, for a test (guardSecrets). It is 0 outside a test.
	failGuardReads atomic.Int64
	// The time limits of a request (hardening.go).
	bodyWait, answerWait, fileWait time.Duration

	// The MCP server (mcp.go) and the router that its tools call. Both are
	// made at the first request to /mcp.
	mcpOnce sync.Once
	mcp     http.Handler
	apiOnce sync.Once
	api     http.Handler
}

func New(cfg config.Config, pool db.DB, web fs.FS, box *secret.Box, provider ai.Provider) *Server {
	return &Server{cfg: cfg, pool: pool, web: web, box: box, provider: provider, wakeCh: make(chan struct{}, 1), repoWait: repoCheckWait, logins: newLoginGuard(), profileTries: newLoginGuard(),
		bodyWait: bodyWait, answerWait: answerWait, fileWait: fileWait,
		embedders: map[string]ai.Embedder{
			"voyage": ai.Voyage{BaseURL: cfg.VoyageBaseURL},
			"google": ai.Google{BaseURL: cfg.GeminiBaseURL},
		}}
}

// WithEmbedder puts e in place of the embedding provider with that name.
// Tests use it for a fake provider.
func (s *Server) WithEmbedder(name string, e ai.Embedder) *Server {
	s.embedders[name] = e
	return s
}

// WithScreens sets the built screen files that the server gives to browsers.
func (s *Server) WithScreens(web fs.FS) *Server {
	s.web = web
	return s
}

// wake tells the AI worker to look for work now.
func (s *Server) wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(s.limitTime)

	// Refuses state-changing requests that come from another site. This is the
	// protection against cross-site request forgery for the session cookie.
	csrf := http.NewCrossOriginProtection()

	// The MCP server for AI tools. It takes an API token only, never the
	// session cookie, so it needs no protection against cross-site requests.
	r.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mcpHandler().ServeHTTP(w, r)
	}))

	r.Route("/api", func(r chi.Router) {
		r.Use(csrf.Handler)
		r.Use(s.loadUser)

		r.Get("/session", s.getSession)
		r.Post("/setup", s.postSetup)
		r.Post("/login", s.postLogin)
		r.Post("/logout", s.postLogout)
		r.Get("/auth/github/start", s.githubStart)
		r.Get("/auth/github/callback", s.githubCallback)
		// The link is the sign-in of this route (step_images.go).
		r.With(s.bigTransfer).Post("/step-image-uploads/{token}", s.postStepImageUpload)

		r.Group(func(r chi.Router) {
			r.Use(requireUser)

			r.Patch("/me", s.updateProfile)
			r.Put("/me/photo", s.putPhoto)
			r.Delete("/me/photo", s.deletePhoto)
			r.Get("/users/{id}/photo", s.getPhoto)
			r.Get("/users", s.listUsers)
			r.With(requireRole(api.RoleAdmin), browserOnly).Post("/users", s.createUser)
			r.With(requireRole(api.RoleAdmin), browserOnly).Patch("/users/{id}", s.updateUser)

			r.With(s.bigTransfer).Get("/attachments/{id}", s.getAttachment)
			r.Delete("/attachments/{id}", s.deleteAttachment) // the handler checks the role in the project of the file
			r.Get("/tokens", s.listTokens)
			r.Post("/tokens", s.createToken)
			r.Delete("/tokens/{id}", s.deleteToken)

			r.Get("/ai/status", s.getAIStatus)
			r.Route("/admin", func(r chi.Router) {
				r.Use(requireRole(api.RoleAdmin))
				r.Get("/ai", s.getAISettings)
				r.Patch("/ai", s.updateAISettings)
				r.Post("/ai/test", s.testAIKey)
				r.Post("/ai/jobs/{id}/retry", s.retryJob)
				r.Get("/embeddings", s.getEmbedSettings)
				r.Patch("/embeddings", s.updateEmbedSettings)
				r.Post("/embeddings/test", s.testEmbedKey)
				r.Get("/github", s.getGitHubSettings)
				r.Patch("/github", s.updateGitHubSettings)
				r.Post("/github/test", s.testGitHub)
				r.Get("/activity", s.listActivity)
				r.Get("/install", s.getInstall)
				r.With(browserOnly).Patch("/install", s.updateInstall)
				r.Get("/tokens", s.listAllTokens)
				r.Delete("/tokens/{id}", s.deleteAnyToken)
				r.With(browserOnly).Post("/users/{id}/sign-out", s.signOutUser)
				r.Get("/audit", s.listAudit)
				r.With(s.bigTransfer).Get("/audit.csv", s.exportAudit)
			})

			manage := requireRole(api.RoleAdmin, api.RoleLead)
			write := requireRole(api.RoleAdmin, api.RoleLead, api.RoleTester)

			r.Get("/groups", s.listGroups)
			r.With(manage).Post("/groups", s.createGroup)
			r.With(manage).Patch("/groups/{id}", s.updateGroup)
			r.With(manage).Delete("/groups/{id}", s.deleteGroup)

			r.Get("/key-check", s.keyCheck)
			r.Get("/projects", s.listProjects)
			r.With(manage).Post("/projects", s.createProject)
			r.With(manage).Get("/github/repo-check", s.checkRepoAddress)
			r.With(manage).Post("/sample-project", s.createSample)

			r.Route("/projects/{key}", func(r chi.Router) {
				r.Use(s.loadProject)
				r.Get("/", s.getProject)
				r.With(manage).Patch("/", s.updateProject)
				r.With(requireRole(api.RoleAdmin)).Delete("/", s.deleteProject)
				r.With(requireRole(api.RoleAdmin), s.bigTransfer).Get("/backup", s.backupProject)

				r.Get("/access", s.getProjectAccess)
				r.With(manage).Put("/access", s.putProjectAccess)
				r.With(manage).Post("/summary", s.postWeekSummary)
				r.Get("/automation/rating", s.getRating)
				r.With(manage).Post("/automation/rating", s.postRating)
				r.Put("/star", s.starProject)
				r.Delete("/star", s.starProject)

				r.Get("/folders", s.listFolders)
				r.Get("/folders/{id}", s.getFolder)
				r.Get("/folders/{id}/changes", s.listFolderChanges)
				r.Get("/folders/{id}/changes/{change}", s.getFolderChange)
				r.With(write).Post("/folders/{id}/changes/{change}/restore", s.restoreFolderChange)
				r.With(write).Post("/folders", s.createFolder)
				r.With(write).Patch("/folders/{id}", s.updateFolder)
				r.With(write).Delete("/folders/{id}", s.deleteFolder)

				r.Get("/tags", s.listTags)
				r.Get("/data-sets", s.listDataSets)
				r.With(write).Post("/data-sets", s.createDataSet)
				r.With(write).Put("/data-sets/{id}", s.saveDataSet)
				r.With(manage).Delete("/data-sets/{id}", s.deleteDataSet)
				r.Get("/definitions", s.listDefinitions)
				r.With(write).Post("/definitions", s.createDefinition)
				r.Get("/definitions/{id}", s.getDefinition)
				r.With(write).Put("/definitions/{id}", s.saveDefinition)
				r.With(write).Delete("/definitions/{id}", s.deleteDefinition)
				r.Get("/case-counts", s.caseCounts)
				r.With(write).Post("/cases/{number}/duplicate", s.duplicateCase)
				r.With(manage).Put("/cases/{number}/quarantine", s.putQuarantine)
				r.With(manage).Delete("/shared-steps/{number}", s.deleteShared)
				r.Get("/runs/{number}/results/{result}/history", s.resultHistory)
				r.Get("/runs/{number}/trend", s.runTrend)
				r.With(write).Put("/runs/{number}/results/{result}/issue", s.putResultIssue)
				r.Get("/cases", s.listCases)
				r.Get("/search", s.searchProject)
				r.Get("/cases/similar", s.similarCases)
				r.With(write).Post("/cases", s.createCase)
				r.With(write).Post("/cases/bulk", s.bulkCases)
				r.Post("/cases/preview", s.previewCase)
				r.Get("/cases/{number}", s.getCase)
				r.With(write).Put("/cases/{number}", s.saveCase)
				r.With(write).Patch("/cases/{number}", s.moveCase)
				r.Get("/cases/{number}/versions", s.listCaseVersions)
				r.Get("/cases/{number}/shared-changes", s.listCaseSharedChanges)
				r.Get("/cases/{number}/folder-changes", s.listCaseFolderChanges)
				r.Get("/cases/{number}/neighbors", s.caseNeighbors)
				r.Get("/cases/{number}/code", s.caseCode)
				r.With(write).Post("/cases/{number}/code-update", s.postCodeUpdate)
				r.With(manage).Post("/cases/{number}/code-ok", s.postCodeOK)
				r.With(write).Post("/cases/{number}/code-issue-draft", s.postCodeIssueDraft)
				r.With(write).Post("/cases/{number}/code-issue", s.postCodeIssue)
				r.Get("/code-checks", s.getCodeChecks)
				r.With(manage).Post("/code-checks/{id}/not-ok", s.postCheckNotOK)
				r.Get("/cases/{number}/results", s.caseResults)
				r.Get("/cases/{number}/step-suggestions", s.listStepSuggestions)
				r.With(write).Post("/cases/{number}/step-suggestions", s.postStepSuggestion)
				r.With(write).Post("/cases/{number}/step-suggestions/{id}", s.decideStepSuggestion)
				r.Get("/cases/{number}/row-suggestions", s.listRowSuggestions)
				r.With(write).Post("/cases/{number}/row-suggestions", s.postRowSuggestions)
				r.With(write).Post("/cases/{number}/row-suggestions/{id}", s.decideRowSuggestion)
				r.With(write).Post("/cases/{number}/restore", s.restoreCase)

				r.Get("/run-types", s.listRunTypes)
				r.With(manage).Post("/run-types", s.createRunType)
				r.With(manage).Put("/run-types/{id}", s.updateRunType)
				r.With(manage).Delete("/run-types/{id}", s.deleteRunType)
				r.Get("/run-types/{id}/pick", s.getPick)
				r.With(write).Post("/run-types/{id}/pick", s.postPick)

				r.Get("/runs", s.listRuns)
				r.With(write).Post("/runs", s.createRun)
				r.Get("/runs/{number}", s.getRun)
				r.Get("/runs/{number}/items", s.getRunList)
				r.Get("/runs/{number}/items/{item}", s.getRunItem)
				r.With(write).Put("/runs/{number}/results/{result}", s.putResult)
				r.With(write).Put("/runs/{number}/items/{item}/assignee", s.assignItem)
				r.With(write).Post("/runs/{number}/close", s.closeRun)
				r.With(write).Post("/runs/{number}/reopen", s.reopenRun)

				r.Get("/overview", s.getOverview)
				r.With(write).Post("/cases/{number}/versions/{version}/undo", s.undoVersion)
				r.Get("/shared-steps/{number}/versions", s.listSharedVersions)
				r.Get("/inbox", s.getInbox)
				r.With(write).Post("/inbox/{id}/{action}", s.decideSuggestion)
				r.With(write).Post("/inbox-seen/{id}", s.markSeen)
				r.With(write).Post("/ai/draft", s.postDraft)
				r.With(manage).Post("/sync", s.postSync)
				r.Get("/cases/{number}/issues", s.listCaseIssues)
				r.With(write).Post("/cases/{number}/issues", s.linkCaseIssue)
				r.With(write).Delete("/cases/{number}/issues/{issue}", s.unlinkCaseIssue)
				r.With(write).Post("/cases/{number}/issues/{issue}/check", s.postCriteriaCheck)
				r.With(write, s.bigTransfer).Post("/runs/{number}/results/{result}/attachments", s.postAttachment)
				r.With(write, s.bigTransfer).Post("/step-images", s.postStepImage)
				r.With(write).Post("/step-images/links", s.postStepImageLink)
				r.With(s.bigTransfer).Get("/step-images/{id}", s.getStepImage)
				r.With(write).Put("/runs/{number}/results/{result}/label", s.putLabel)
				r.With(write).Post("/runs/{number}/results/{result}/bug-draft", s.postBugDraft)
				r.With(write).Post("/runs/{number}/results/{result}/bug", s.postBug)

				r.Get("/automation", s.getAutomation)
				r.Get("/code-map", s.getCodeMap)
				r.With(write).Post("/code-map", s.saveCodeMap)
				r.With(write).Post("/code-map/check", s.checkCodeMapFiles)
				r.Get("/code-map/work", s.getCodeMapWork)
				r.Get("/cases/{number}/code-map", s.getCaseCodeMap)
				r.With(write, s.bigTransfer).Post("/playwright", s.receivePlaywright)

				r.Get("/shared-steps", s.listShared)
				r.Get("/shared-steps/search", s.searchShared)
				r.With(write).Post("/shared-steps", s.createShared)
				r.Get("/shared-steps/{number}", s.getShared)
				r.With(write).Put("/shared-steps/{number}", s.saveShared)
				r.Get("/shared-steps/{number}/usage", s.sharedUsage)
				r.With(write).Patch("/shared-steps/{number}", s.moveShared)
				r.With(write).Post("/shared-steps/{number}/duplicate", s.duplicateShared)
				r.Get("/shared-steps/{number}/versions/{version}", s.getSharedVersion)
				r.With(write).Post("/shared-steps/{number}/restore", s.restoreShared)
				r.With(manage).Post("/shared-steps/{number}/inline", s.inlineShared)
			})
		})

		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "No such API address.")
		})
	})

	if s.web != nil {
		r.NotFound(s.serveWeb)
	}
	return r
}

// serveWeb gives the built screen files. Any address that is not a file gets
// index.html, because the screen app does its own routing in the browser.
func (s *Server) serveWeb(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", pagePolicy)
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if f, err := s.web.Open(path); err == nil {
		st, _ := f.Stat()
		f.Close()
		if st != nil && !st.IsDir() {
			if strings.HasPrefix(path, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.web, path)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.web, "index.html")
}

// ---- helpers ---------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, api.Error{Error: msg})
}

func writeFieldError(w http.ResponseWriter, field, msg string) {
	writeJSON(w, http.StatusUnprocessableEntity, api.Error{Error: msg, Field: field})
}

// fail reports an error the person cannot fix. The detail goes to the log only.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "Something went wrong on the server.")
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONLimit(w, r, v, 4<<20)
}

// readJSONLimit is readJSON with another size limit, in bytes.
func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("The request is too large. The limit is %d MB.", limit>>20))
			return false
		}
		if errors.Is(err, errSlowBody) {
			writeError(w, http.StatusRequestTimeout, slowBodyText)
			return false
		}
		writeError(w, http.StatusBadRequest, "The request data is not valid: "+err.Error())
		return false
	}
	return true
}

func pathInt(r *http.Request, name string) (int64, bool) {
	n, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return n, err == nil && n > 0
}

func isUniqueViolation(err error) bool     { return db.IsUniqueViolation(err) }
func isForeignKeyViolation(err error) bool { return db.IsForeignKeyViolation(err) }

// inTx runs fn in one database transaction.
func (s *Server) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// A change gave the AI a check of a test (waitForAI): the worker starts
	// it now, and does not wait for its next round.
	if checkQueued.Swap(false) {
		s.wake()
	}
	return nil
}

// httpError is an error with a message that is safe to show to the person.
type httpError struct {
	status int
	field  string
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func errStatus(status int, msg string) error { return &httpError{status: status, msg: msg} }
func errField(field, msg string) error {
	return &httpError{status: http.StatusUnprocessableEntity, field: field, msg: msg}
}

// respondErr writes err as the response. It shows the message of an httpError
// and hides all other errors.
func respondErr(w http.ResponseWriter, r *http.Request, err error) {
	var he *httpError
	if errors.As(err, &he) {
		writeJSON(w, he.status, api.Error{Error: he.msg, Field: he.field})
		return
	}
	fail(w, r, err)
}
