package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/testgem/testgem/internal/api"
)

// The state of the GitHub connection: the screens warn when GitHub is not
// connected, when GitHub refused the token, and when the token cannot see
// the repository of a project, before a person clicks "Sync now".
func TestGitHubConnectionState(t *testing.T) {
	gh := &fakeGitHub{files: map[string]string{}}
	ghServer := httptest.NewServer(gh.handler())
	defer ghServer.Close()
	a := newFullApp(t, ghServer.URL)
	a.setup()

	project := func() *api.RepoAccess {
		t.Helper()
		var p api.Project
		a.must(200, "GET", "/api/projects/CHK", nil, &p)
		return p.RepoAccess
	}
	repoDone := func() bool {
		t.Helper()
		var o api.Overview
		a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
		for _, s := range o.Setup {
			if s.ID == "repository" {
				return s.Done
			}
		}
		t.Fatal("no repository step")
		return false
	}
	check := func(addr string) string {
		t.Helper()
		var ra api.RepoAccess
		a.must(200, "GET", "/api/github/repo-check?repo="+url.QueryEscape(addr), nil, &ra)
		return ra.State
	}
	settings := func() api.GitHubSettings {
		t.Helper()
		var s api.GitHubSettings
		a.must(200, "GET", "/api/admin/github", nil, &s)
		return s
	}

	// No repository: no access to tell.
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Mobile", Key: "MOB"}, nil)
	var mob api.Project
	a.must(200, "GET", "/api/projects/MOB", nil, &mob)
	if mob.RepoAccess != nil {
		t.Fatalf("a project with no repository: %+v", mob.RepoAccess)
	}

	// A repository and no token: the project is made, with "no_token".
	var made api.Project
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, &made)
	if made.RepoAccess == nil || made.RepoAccess.State != "no_token" || made.RepoAccess.Repo != "acme/shop" {
		t.Fatalf("create with no token: %+v", made.RepoAccess)
	}
	if repoDone() {
		t.Fatal("the repository step is done while GitHub is not connected")
	}
	if got := check("github.com/acme/shop"); got != "no_token" {
		t.Fatalf("repo check with no token: %s", got)
	}
	if got := check("github.com/acme"); got != "bad_address" {
		t.Fatalf("repo check of an owner: %s", got)
	}
	if s := settings(); len(s.Projects) != 1 || s.Projects[0].Key != "CHK" || s.Projects[0].State != "no_token" {
		t.Fatalf("projects that wait for GitHub: %+v", s.Projects)
	}

	// A good token: testgem checks each repository at once.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)
	if ra := project(); ra.State != "ok" {
		t.Fatalf("after the token: %+v", ra)
	}
	if !repoDone() {
		t.Fatal("the repository step is not done when testgem can read it")
	}

	// Another address that the token cannot see. The save works.
	var upd api.Project
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{RepoURL: ptr("github.com/acme/secret")}, &upd)
	if upd.RepoAccess.State != "unseen" || upd.RepoAccess.Repo != "acme/secret" {
		t.Fatalf("a repository that the token cannot see: %+v", upd.RepoAccess)
	}
	if repoDone() {
		t.Fatal("the repository step is done while the token cannot see it")
	}
	if s := settings(); s.Projects[0].State != "unseen" {
		t.Fatalf("settings: %+v", s.Projects)
	}
	if got := check("acme/secret"); got != "unseen" {
		t.Fatalf("repo check of an unseen repository: %s", got)
	}
	if got := check("https://github.com/acme/shop"); got != "ok" {
		t.Fatalf("repo check of a readable repository: %s", got)
	}
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{RepoURL: ptr("github.com/acme/shop")}, nil)
	if ra := project(); ra.State != "ok" {
		t.Fatalf("back to the readable repository: %+v", ra)
	}

	// GitHub starts to refuse the token (it expired). The sync stores it, with
	// the words of GitHub, so each screen can warn.
	gh.refuse.Store(true)
	var rep api.SyncReport
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	if !strings.Contains(strings.Join(rep.Messages, " "), "GitHub refused the token") {
		t.Fatalf("sync with a refused token: %v", rep.Messages)
	}
	s := settings()
	if !s.Refused || s.RefusedAt == nil || s.Reason != "401 · Bad credentials" || s.Projects[0].State != "refused" {
		t.Fatalf("settings after a refusal: %+v", s)
	}
	if ra := project(); ra.State != "refused" || ra.RefusedAt == nil {
		t.Fatalf("project after a refusal: %+v", ra)
	}
	if repoDone() {
		t.Fatal("the repository step is done while GitHub refuses the token")
	}
	// "Test token" asks again; GitHub still refuses.
	a.must(200, "POST", "/api/admin/github/test", nil, &s)
	if !s.Refused {
		t.Fatal("test token: the refusal went away while GitHub still refuses")
	}
	// A refusal of an old token says nothing about the token that is stored now.
	a.srv.NoteGitHubAuth(context.Background(), "an old token", "", true, "")
	if !settings().Refused {
		t.Fatal("an answer for an old token changed the state")
	}
	// GitHub accepts the token again: "Test token" clears the refusal.
	gh.refuse.Store(false)
	a.must(200, "POST", "/api/admin/github/test", nil, &s)
	if s.Refused || s.Projects[0].State != "ok" {
		t.Fatalf("test token after GitHub accepts it again: %+v", s)
	}
	// Any answer that accepts the token also clears a refusal.
	gh.refuse.Store(true)
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	if !settings().Refused {
		t.Fatal("no refusal after the second 401")
	}
	gh.refuse.Store(false)
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	if settings().Refused {
		t.Fatal("the refusal stays after a sync that GitHub accepted")
	}

	// Only a lead or an admin of the install checks an address; only an
	// admin tests the token.
	tester, _ := a.member(t, "Tess", api.RoleTester)
	tester.must(403, "GET", "/api/github/repo-check?repo=acme/shop", nil, nil)
	lead, _ := a.member(t, "Lee", api.RoleLead)
	lead.must(200, "GET", "/api/github/repo-check?repo=acme/shop", nil, nil)
	lead.must(403, "POST", "/api/admin/github/test", nil, nil)

	// No token any more: each project says so.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("")}, nil)
	if ra := project(); ra.State != "no_token" {
		t.Fatalf("after the disconnect: %+v", ra)
	}
	a.must(409, "POST", "/api/admin/github/test", nil, nil)
}

// The fixes of the code review of 2026-12-09: a save that worked answers
// with the change, an answer from the old GitHub server changes nothing, a
// new address forgets the old states, and a slow GitHub does not hold the
// save of a token for each project.
func TestGitHubStateEdges(t *testing.T) {
	ctx := context.Background()
	gh := &fakeGitHub{files: map[string]string{}}
	ghServer := httptest.NewServer(gh.handler())
	defer ghServer.Close()
	a := newFullApp(t, ghServer.URL)
	a.setup()
	state := func(key string) string {
		t.Helper()
		var p api.Project
		a.must(200, "GET", "/api/projects/"+key, nil, &p)
		return p.RepoAccess.State
	}
	refused := func() bool {
		t.Helper()
		var s api.GitHubSettings
		a.must(200, "GET", "/api/admin/github", nil, &s)
		return s.Refused
	}
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	if got := state("CHK"); got != "ok" {
		t.Fatalf("state with a good token: %s", got)
	}

	// An answer from the old API address says nothing after an admin set
	// another one, also with the same token.
	var tokenEnc string
	if err := a.pool.QueryRow(ctx, `select value->>'token_enc' from settings where key = 'github'`).Scan(&tokenEnc); err != nil {
		t.Fatal(err)
	}
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr(ghServer.URL)}, nil)
	a.srv.NoteGitHubAuth(ctx, tokenEnc, "", false, "Bad credentials")
	if refused() {
		t.Fatal("a 401 from the old API address marked the token as refused")
	}
	a.srv.NoteGitHubAuth(ctx, tokenEnc, ghServer.URL, false, "Bad credentials")
	if !refused() {
		t.Fatal("a 401 with the stored token and address did not mark the token as refused")
	}
	a.must(200, "POST", "/api/admin/github/test", nil, nil)
	if refused() || state("CHK") != "ok" {
		t.Fatal("test token did not clear the refusal")
	}

	// Another API address: the state of the old server says nothing about
	// the new one, and the stored token does not go there (it is removed,
	// see TestGitHubAddressChangeRemovesToken).
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr("http://127.0.0.1:1")}, nil)
	if got := state("CHK"); got != "no_token" {
		t.Fatalf("state after a change of the API address: %s, want no_token", got)
	}
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr(""), Token: ptr("ghp_good")}, nil)
	if got := state("CHK"); got != "ok" {
		t.Fatalf("state back on the first address: %s", got)
	}

	// A GitHub that does not answer about repositories: the save of a token
	// waits for one check only, not for one check for each project.
	var repoCalls atomic.Int32
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			w.Write([]byte(`{"login":"maya"}`))
			return
		}
		repoCalls.Add(1)
		<-r.Context().Done()
	}))
	defer slow.Close()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Mobile", Key: "MOB", RepoURL: "github.com/acme/mobile"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Admin app", Key: "ADM", RepoURL: "github.com/acme/admin"}, nil)
	a.srv.SetRepoWait(200 * time.Millisecond)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_other_token"), APIURL: ptr(slow.URL)}, nil)
	if got := repoCalls.Load(); got != 1 {
		t.Fatalf("checks of repositories while GitHub does not answer: %d, want 1", got)
	}

	// The stored token cannot be read (another encryption key): the check of
	// the repository fails, but the project is made and saved, and the answer
	// says so.
	if _, err := a.pool.Exec(ctx, dialect(`update settings set value = jsonb_set(value, '{token_enc}', '"not a sealed token"') where key = 'github'`,
		`update settings set value = json_set(value, '$.token_enc', 'not a sealed token') where key = 'github'`)); err != nil {
		t.Fatal(err)
	}
	var made api.Project
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Web shop", Key: "WEB", RepoURL: "github.com/acme/web"}, &made)
	if made.Key != "WEB" || made.RepoAccess == nil {
		t.Fatalf("create while the token cannot be read: %+v", made)
	}
	a.must(200, "PATCH", "/api/projects/WEB", api.ProjectUpdate{RepoURL: ptr("github.com/acme/web2")}, nil)
}
