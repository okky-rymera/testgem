package server

import (
	"context"
	"time"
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

// SetRepoWait makes the longest wait for GitHub in a check of a repository
// shorter, for a test of a GitHub that does not answer.
func (s *Server) SetRepoWait(d time.Duration) { s.repoWait = d }
