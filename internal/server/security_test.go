package server_test

// Tests of the fixes of the security review of 2026-12-09: the limit on
// wrong passwords, the rules for API tokens, and the GitHub API address.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/testgem/testgem/internal/api"
)

// signIn tries a sign-in as a new visitor. It gives the status, the message
// and the Retry-After header.
func signIn(t *testing.T, base, email, password string) (int, string, string) {
	t.Helper()
	body, _ := json.Marshal(api.LoginRequest{Email: email, Password: password})
	res, err := http.Post(base+"/api/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var e api.Error
	_ = json.NewDecoder(res.Body).Decode(&e)
	return res.StatusCode, e.Error, res.Header.Get("Retry-After")
}

func TestWrongPasswordLimit(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	var lena api.User
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Password: "lena's password", Role: api.RoleTester}, &lena)
	now := time.Now()
	a.srv.SetLoginClock(func() time.Time { return now })

	wrong := func(email string, want int) (string, string) {
		t.Helper()
		got, msg, retry := signIn(t, a.base, email, "not the password")
		if got != want {
			t.Fatalf("wrong password for %s: status %d, want %d (%s)", email, got, want, msg)
		}
		return msg, retry
	}
	right := func(want int) {
		t.Helper()
		if got, msg, _ := signIn(t, a.base, "lena@example.test", "lena's password"); got != want {
			t.Fatalf("correct password: status %d, want %d (%s)", got, want, msg)
		}
	}

	// 5 wrong passwords get the normal answer. The email has no letter case.
	for i := range 5 {
		email := "lena@example.test"
		if i%2 == 1 {
			email = "Lena@Example.TEST"
		}
		if msg, _ := wrong(email, 401); msg != "The email or password is not correct." {
			t.Fatalf("try %d: %q", i+1, msg)
		}
	}
	// Then the account waits, also for the correct password.
	msg, retry := wrong("lena@example.test", 429)
	if msg != "Too many wrong passwords. Try again in 1 minute." || retry != "60" {
		t.Fatalf("locked account: %q, Retry-After %q", msg, retry)
	}
	right(429)
	// Another account is not locked, and an email with no account counts in
	// the same way as a real one.
	if got, _, _ := signIn(t, a.base, "maya@example.test", "correct horse"); got != 200 {
		t.Fatalf("the admin during the lock of another account: status %d", got)
	}
	for range 5 {
		wrong("nobody@example.test", 401)
	}
	wrong("nobody@example.test", 429)

	// After the wait, one try. A wrong one doubles the wait.
	now = now.Add(61 * time.Second)
	wrong("lena@example.test", 401)
	if msg, _ := wrong("lena@example.test", 429); msg != "Too many wrong passwords. Try again in 2 minutes." {
		t.Fatalf("second lock: %q", msg)
	}
	now = now.Add(90 * time.Second)
	right(429)
	now = now.Add(31 * time.Second)
	// The correct password after the wait signs in and clears the count.
	right(200)
	for range 5 {
		wrong("lena@example.test", 401)
	}
	wrong("lena@example.test", 429)

	// A new password from an admin ends the wait.
	a.must(200, "PATCH", "/api/users/"+fmt.Sprint(lena.ID), api.UserUpdate{Password: ptr("a new password 1")}, nil)
	if got, msg, _ := signIn(t, a.base, "lena@example.test", "a new password 1"); got != 200 {
		t.Fatalf("sign-in after an admin set a new password: status %d (%s)", got, msg)
	}

	// The wait has an upper limit of 15 minutes.
	for range 30 {
		now = now.Add(16 * time.Minute)
		wrong("lena@example.test", 401)
	}
	if msg, retry := wrong("lena@example.test", 429); msg != "Too many wrong passwords. Try again in 15 minutes." || retry != "900" {
		t.Fatalf("longest wait: %q, Retry-After %q", msg, retry)
	}
	// One hour with no try: the count starts again.
	now = now.Add(61 * time.Minute)
	for range 5 {
		wrong("lena@example.test", 401)
	}
}

// The current password in "Your settings" has the same limit: a person at a
// browser that the member left open must not guess it there.
func TestCurrentPasswordLimit(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	for range 5 {
		c.must(422, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "a wrong guess", NewPassword: "another password"}, nil)
	}
	c.must(429, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "correct horse", NewPassword: "another password"}, nil)
}

// The current password of "Your settings" has its own count of wrong tries.
// (Code review, 2026-12-09: it used the count of the sign-in, so a stranger
// who knew the email of a member made wrong sign-ins, and the member could
// not change the password in a session that was open.)
func TestCurrentPasswordHasItsOwnCount(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	var lena api.User
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Password: "lena's password", Role: api.RoleTester}, &lena)
	l := newClient(t, a.base)
	l.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "lena's password"}, nil)

	// A stranger locks the sign-in of Lena. A sign-in that names the ID of
	// Lena in place of an email does not reach the other count.
	for range 6 {
		signIn(t, a.base, "lena@example.test", "a guess")
		signIn(t, a.base, fmt.Sprint(lena.ID), "a guess")
	}
	if got, _, _ := signIn(t, a.base, "lena@example.test", "lena's password"); got != 429 {
		t.Fatalf("the test needs a locked sign-in: status %d", got)
	}
	// Lena still changes the password in the session that is open.
	var e api.Error
	if st := l.do("PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "lena's password", NewPassword: "lena's second password"}, &e); st != 200 {
		t.Fatalf("a new password while the sign-in is locked: status %d (%s)", st, e.Error)
	}
	// The correct current password cleared the count of the sign-in too.
	if got, msg, _ := signIn(t, a.base, "lena@example.test", "lena's second password"); got != 200 {
		t.Fatalf("a sign-in after the new password: status %d (%s)", got, msg)
	}

	// The other direction: wrong current passwords do not lock the sign-in.
	for range 5 {
		l.must(422, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "a guess", NewPassword: "lena's third password"}, nil)
	}
	l.must(429, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "lena's second password", NewPassword: "lena's third password"}, nil)
	if got, msg, _ := signIn(t, a.base, "lena@example.test", "lena's second password"); got != 200 {
		t.Fatalf("a sign-in after 5 wrong current passwords: status %d (%s)", got, msg)
	}
	// A sign-in that works does not clear the count of the current password:
	// the person at the open browser does not get new tries from it.
	l.must(429, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "lena's second password", NewPassword: "lena's third password"}, nil)

	// A new password from an admin clears it. That save signs Lena out.
	a.must(200, "PATCH", fmt.Sprintf("/api/users/%d", lena.ID), api.UserUpdate{Password: ptr("from the admin 1")}, nil)
	l = newClient(t, a.base)
	l.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "from the admin 1"}, nil)
	if st := l.do("PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "from the admin 1", NewPassword: "lena's third password"}, &e); st != 200 {
		t.Fatalf("a new password after the admin set one: status %d (%s)", st, e.Error)
	}
}

// After the setup, /api/setup answers before it checks or hashes anything:
// a visitor must not make the server hash passwords.
func TestSetupIsClosedBeforeTheHash(t *testing.T) {
	c, base := newApp(t)
	c.setup()
	visitor := newClient(t, base)
	visitor.must(409, "POST", "/api/setup", api.SetupRequest{Name: "", Email: "not an email", Password: "x"}, nil)
}

func tokenClient(t *testing.T, base, token string) *client {
	return &client{t: t, base: base, http: &http.Client{Transport: bearer{token}}}
}

func TestTokenCannotMakeToken(t *testing.T) {
	c, base := newApp(t)
	c.setup()
	tok := tokenClient(t, base, c.newToken())
	tok.must(200, "GET", "/api/projects", nil, nil) // the token works
	var e api.Error
	tok.must(403, "POST", "/api/tokens", api.TokenCreate{Name: "a copy"}, &e)
	if !strings.Contains(e.Error, "cannot make an API token") {
		t.Fatalf("message: %q", e.Error)
	}
	var list []api.Token
	c.must(200, "GET", "/api/tokens", nil, &list)
	if len(list) != 1 {
		t.Fatalf("tokens: %d, want 1", len(list))
	}
	// A token can still delete a token: that takes access away.
	tok.must(204, "DELETE", "/api/tokens/"+fmt.Sprint(list[0].ID), nil, nil)
}

// A token that leaked must not give a sign-in in the browser: it cannot add
// a member, change a member (password, role, on or off), sign a
// member out, change the settings of the install, or set its own password.
func TestTokenCannotChangeMembers(t *testing.T) {
	c, base := newApp(t)
	c.setup()
	var lena api.User
	c.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena Tester", Email: "lena@example.test", Role: api.RoleTester, Password: "tester pass 1"}, &lena)
	tok := tokenClient(t, base, c.newToken())
	tok.must(200, "GET", "/api/users", nil, nil) // the admin token works, and it can read

	refused := func(method, path string, body any) {
		t.Helper()
		var e api.Error
		tok.must(403, method, path, body, &e)
		if !strings.Contains(e.Error, "Sign in to testgem in the browser") {
			t.Fatalf("%s %s: message %q", method, path, e.Error)
		}
	}
	member := fmt.Sprintf("/api/users/%d", lena.ID)
	refused("POST", "/api/users", api.UserCreate{Name: "Eve", Email: "eve@example.test", Role: api.RoleAdmin, Password: "the password of eve"})
	refused("PATCH", member, api.UserUpdate{Password: ptr("a password from a token")})
	refused("PATCH", member, api.UserUpdate{Role: ptr(api.RoleAdmin)})
	refused("POST", fmt.Sprintf("/api/admin/users/%d/sign-out", lena.ID), nil)
	refused("PATCH", "/api/admin/install", api.InstallUpdate{MinPassword: ptr(8)})
	refused("PATCH", "/api/me", api.ProfileUpdate{NewPassword: "a password from a token", CurrentPassword: "correct horse"})

	// A path that the router reads in another way than the guard does not skip the rule.
	for _, path := range []string{"/api/users/", "/api//users", "/api/%75sers", "/api/users?x=1"} {
		st := tok.do("POST", path, api.UserCreate{Name: "Eve", Email: "eve@example.test", Role: api.RoleAdmin, Password: "the password of eve"}, nil)
		if st == 200 || st == 201 {
			t.Fatalf("POST %s with a token: status %d", path, st)
		}
	}
	for _, path := range []string{member + "/", "/api/users/%32"} {
		if st := tok.do("PATCH", path, api.UserUpdate{Password: ptr("a password from a token")}, nil); st == 200 {
			t.Fatalf("PATCH %s with a token: status %d", path, st)
		}
	}

	// Nothing changed: no new member, the old role and password, the old settings.
	var users []api.User
	c.must(200, "GET", "/api/users", nil, &users)
	if len(users) != 2 {
		t.Fatalf("members: %d, want 2", len(users))
	}
	for _, u := range users {
		if u.ID == lena.ID && u.Role != api.RoleTester {
			t.Fatalf("the role of the member: %s", u.Role)
		}
	}
	if st, _, _ := signIn(t, base, "lena@example.test", "tester pass 1"); st != 200 {
		t.Fatalf("the old password of the member: status %d", st)
	}
	if st, _, _ := signIn(t, base, "lena@example.test", "a password from a token"); st == 200 {
		t.Fatal("the password from the token works")
	}
	var install api.InstallSettings
	c.must(200, "GET", "/api/admin/install", nil, &install)
	if install.MinPassword != 10 {
		t.Fatalf("the shortest password: %d, want 10", install.MinPassword)
	}

	// The token still changes the other fields of its own profile.
	tok.must(200, "PATCH", "/api/me", api.ProfileUpdate{Name: ptr("Maya R.")}, nil)
	// The same changes work for the admin in the browser.
	c.must(200, "PATCH", member, api.UserUpdate{Role: ptr(api.RoleLead)}, nil)
	c.must(200, "PATCH", "/api/admin/install", api.InstallUpdate{MinPassword: ptr(12)}, nil)
}

func TestNewPasswordRemovesTokens(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	var lena api.User
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Password: "lena's password", Role: api.RoleTester}, &lena)
	l := newClient(t, a.base)
	l.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "lena's password"}, nil)
	adminTok := tokenClient(t, a.base, a.newToken())
	lenaTok := tokenClient(t, a.base, l.newToken())
	lenaTok2 := tokenClient(t, a.base, l.newToken())

	// A change of the name removes nothing.
	var saved api.ProfileSaved
	l.must(200, "PATCH", "/api/me", api.ProfileUpdate{Name: ptr("Lena Park")}, &saved)
	if saved.Name != "Lena Park" || saved.TokensRemoved != 0 {
		t.Fatalf("a change of the name: %+v", saved)
	}
	lenaTok.must(200, "GET", "/api/projects", nil, nil)

	// The member sets a new password: each token of the member stops, and
	// the answer says how many, so that the screen does not need its own count.
	l.must(200, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "lena's password", NewPassword: "lena's new password"}, &saved)
	if saved.TokensRemoved != 2 || saved.ID != lena.ID {
		t.Fatalf("a new password: %+v, want 2 removed tokens", saved)
	}
	lenaTok.must(401, "GET", "/api/projects", nil, nil)
	lenaTok2.must(401, "GET", "/api/projects", nil, nil)
	adminTok.must(200, "GET", "/api/projects", nil, nil)
	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?q=API+tokens", nil, &page)
	if len(page.Entries) != 1 || page.Entries[0].Text != "Removed 2 API tokens: the password changed" || page.Entries[0].Actor.ID != lena.ID {
		t.Fatalf("audit log: %+v", page.Entries)
	}

	// An admin sets a new password for the member: the same.
	lenaTok = tokenClient(t, a.base, l.newToken())
	a.must(200, "PATCH", "/api/users/"+fmt.Sprint(lena.ID), api.UserUpdate{Password: ptr("from the admin 1")}, nil)
	lenaTok.must(401, "GET", "/api/projects", nil, nil)
	adminTok.must(200, "GET", "/api/projects", nil, nil)
	a.must(200, "GET", "/api/admin/audit?q=API+token", nil, &page)
	if page.Entries[0].Text != "Removed 1 API token: an admin set a new password for Lena Park" {
		t.Fatalf("audit log: %q", page.Entries[0].Text)
	}
	// A change of the role removes nothing.
	lenaTok = tokenClient(t, a.base, func() string {
		l2 := newClient(t, a.base)
		l2.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "from the admin 1"}, nil)
		return l2.newToken()
	}())
	a.must(200, "PATCH", "/api/users/"+fmt.Sprint(lena.ID), api.UserUpdate{Role: ptr(api.RoleLead)}, nil)
	lenaTok.must(200, "GET", "/api/projects", nil, nil)
}

// githubSpy is a GitHub that accepts each token and keeps what it got.
type githubSpy struct {
	mu   sync.Mutex
	auth []string
	*httptest.Server
}

func newGitHubSpy(t *testing.T) *githubSpy {
	g := &githubSpy{}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.auth = append(g.auth, r.Header.Get("Authorization"))
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/user" {
			w.Write([]byte(`{"login":"maya"}`))
			return
		}
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *githubSpy) got() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string{}, g.auth...)
}

// An API token cannot change the address that testgem sends the GitHub token
// to. (Code review, 2026-12-09: a leaked admin token set the address of its
// own server, testgem removed the stored token, and the admin typed the
// token again: the check of the new token sent it to that server. No screen
// shows the address.)
func TestTokenCannotChangeTheGitHubAddress(t *testing.T) {
	first, other := newGitHubSpy(t), newGitHubSpy(t)
	a := newFullApp(t, first.URL)
	a.setup()
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_the_real_token")}, nil)
	tok := tokenClient(t, a.base, a.newToken())

	for name, in := range map[string]api.GitHubSettingsUpdate{
		"the address alone":        {APIURL: ptr(other.URL)},
		"the address with a token": {APIURL: ptr(other.URL), Token: ptr("ghp_from_the_api_token")},
		"the stored address again": {APIURL: ptr("")},
	} {
		var e api.Error
		if st := tok.do("PATCH", "/api/admin/github", in, &e); st != 403 || !strings.Contains(e.Error, "cannot change the GitHub API address") {
			t.Errorf("%s, with an API token: status %d (%s), want 403", name, st, e.Error)
		}
	}
	var now api.GitHubSettings
	a.must(200, "GET", "/api/admin/github", nil, &now)
	if !now.HasToken || now.APIURL != "" || now.TokenHint != "oken" {
		t.Errorf("after the refused saves: %+v", now)
	}
	if got := other.got(); len(got) != 0 {
		t.Errorf("the address of the API token got calls: %v", got)
	}
	// The admin types the token again in the screen (it sends no address):
	// the token goes to the address that was there before.
	n := len(first.got())
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_typed_again")}, nil)
	if got := first.got(); len(got) <= n || got[len(got)-1] != "Bearer ghp_typed_again" || len(other.got()) != 0 {
		t.Errorf("a token that the admin typed: calls to the first address %v, to the other %v", got[n:], other.got())
	}
	// A token can still save the GitHub token, and an admin in the browser
	// can still change the address.
	tok.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_from_the_api_token")}, nil)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr(other.URL)}, &now)
	if now.APIURL != other.URL {
		t.Errorf("an admin in the browser: the address is %q", now.APIURL)
	}
}

// A change of the GitHub API address alone must not send the stored token
// to the new address.
func TestGitHubAddressChangeRemovesToken(t *testing.T) {
	first, other := newGitHubSpy(t), newGitHubSpy(t)
	a := newFullApp(t, first.URL)
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	settings := func() api.GitHubSettings {
		t.Helper()
		var s api.GitHubSettings
		a.must(200, "GET", "/api/admin/github", nil, &s)
		return s
	}
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_the_real_token")}, nil)
	if !settings().HasToken || len(first.got()) == 0 {
		t.Fatal("the token was not saved")
	}

	// The same address in other words keeps the token: the address of the
	// environment as a stored value, and with a "/" at the end.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr(first.URL + "/")}, nil)
	if !settings().HasToken {
		t.Fatal("the same address removed the token")
	}

	// Another address with no token: the stored token goes away, and the
	// new server gets no call with it, also not from "Test token" or a sync.
	var out api.GitHubSettings
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr(other.URL)}, &out)
	if out.HasToken || out.TokenHint != "" || out.Login != "" || out.APIURL != other.URL {
		t.Fatalf("after a change of the address: %+v", out)
	}
	a.do("POST", "/api/admin/github/test", nil, nil)
	a.do("POST", "/api/projects/CHK/sync", nil, nil)
	a.do("GET", "/api/github/repo-check?repo=acme/shop", nil, nil)
	if got := other.got(); len(got) != 0 {
		t.Fatalf("the new address got calls: %v", got)
	}
	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?q=API+address", nil, &page)
	if len(page.Entries) != 1 || !strings.Contains(page.Entries[0].Text, "removed the stored token") {
		t.Fatalf("audit log: %+v", page.Entries)
	}

	// An admin who types the token with the address sends it there.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_typed_again"), APIURL: ptr(other.URL)}, nil)
	if got := other.got(); len(got) == 0 || got[0] != "Bearer ghp_typed_again" || !settings().HasToken {
		t.Fatalf("a token that the admin typed for the new address: calls %v", got)
	}
	// Back to the address of the environment (an empty value): a change too.
	n := len(first.got())
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr("")}, nil)
	a.do("POST", "/api/admin/github/test", nil, nil)
	if settings().HasToken || len(first.got()) != n {
		t.Fatal("the token went back to the first address with no word of the admin")
	}
}

// Two saves of another GitHub API address at the same time. The second save
// read the settings before the first save removed the token. It must not put
// its copy of the token back next to the new address. (Code review,
// 2026-12-09.)
func TestGitHubAddressChangeAtTheSameTime(t *testing.T) {
	first, other := newGitHubSpy(t), newGitHubSpy(t)
	a := newFullApp(t, first.URL)
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_the_real_token")}, nil)

	removed, err := a.srv.StaleGitHubSave(context.Background(), other.URL, func() {
		// The first save: it removes the token.
		var out api.GitHubSettings
		a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{APIURL: ptr(other.URL)}, &out)
		if out.HasToken {
			t.Fatal("the first save kept the token")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if removed {
		t.Error("the second save says that it removed a token: the first save did")
	}
	var now api.GitHubSettings
	a.must(200, "GET", "/api/admin/github", nil, &now)
	if now.HasToken || now.TokenHint != "" || now.Login != "" || now.APIURL != other.URL {
		t.Fatalf("after two saves of a new address the token is back: %+v", now)
	}
	a.do("POST", "/api/admin/github/test", nil, nil)
	a.do("POST", "/api/projects/CHK/sync", nil, nil)
	if got := other.got(); len(got) != 0 {
		t.Fatalf("the new address got calls with the token: %v", got)
	}

	// The other way: a save that keeps the address, with a copy from before
	// an admin disconnected GitHub, must not bring the token back.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_typed_again"), APIURL: ptr(first.URL)}, nil)
	if _, err := a.srv.StaleGitHubSave(context.Background(), first.URL, func() {
		a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("")}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	a.must(200, "GET", "/api/admin/github", nil, &now)
	if now.HasToken {
		t.Fatalf("a save with an old copy brought back a token that an admin removed: %+v", now)
	}
}

// An error of the database during a sign-in is not a wrong password: it
// must not lock a member who typed the correct one. (Code review, 2026-12-09.)
func TestDatabaseErrorIsNoWrongPassword(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Password: "lena's password", Role: api.RoleTester}, nil)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `alter table users rename column password_hash to password_hash_away`); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		if got, msg, _ := signIn(t, a.base, "lena@example.test", "lena's password"); got != 500 {
			t.Fatalf("sign-in %d while the database fails: status %d (%s), want 500", i+1, got, msg)
		}
	}
	if _, err := a.pool.Exec(ctx, `alter table users rename column password_hash_away to password_hash`); err != nil {
		t.Fatal(err)
	}
	if got, msg, _ := signIn(t, a.base, "lena@example.test", "lena's password"); got != 200 {
		t.Fatalf("the correct password after the database is back: status %d (%s)", got, msg)
	}
}

// The limit on wrong passwords has no room for one more account: each of
// its entries used its free tries. A try for an account that it does not
// know is refused, because a try with no count is a try with no limit.
func TestFullSignInLimitRefusesNewAccounts(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Password: "lena's password", Role: api.RoleTester}, nil)
	l := newClient(t, a.base)
	l.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "lena's password"}, nil)
	now := time.Now()
	a.srv.SetLoginClock(func() time.Time { return now })
	a.srv.FillLoginGuard()

	for _, password := range []string{"not the password", "lena's password"} {
		got, msg, retry := signIn(t, a.base, "lena@example.test", password)
		if got != 503 || retry != "60" || !strings.Contains(msg, "busy with other sign-ins") {
			t.Errorf("a sign-in with %q while the limit is full: status %d, Retry-After %q (%s)", password, got, retry, msg)
		}
	}
	// The current password of "Your settings" has its own count: the full
	// list of the sign-in does not stop it. The session works on.
	var e api.Error
	if st := l.do("PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "lena's password", NewPassword: "lena's new password"}, &e); st != 200 {
		t.Errorf("a new password while the limit of the sign-in is full: status %d (%s)", st, e.Error)
	}
	l.must(200, "GET", "/api/projects", nil, nil)
	// That count has the same rule when it is full.
	a.srv.FillProfileGuard()
	if st := l.do("PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "lena's new password", NewPassword: "lena's third password"}, &e); st != 503 {
		t.Errorf("a new password while the count of the current password is full: status %d (%s)", st, e.Error)
	}

	// After the hour, the entries are old enough to forget.
	now = now.Add(time.Hour)
	if got, msg, _ := signIn(t, a.base, "lena@example.test", "lena's new password"); got != 200 {
		t.Errorf("a sign-in after the hour: status %d (%s)", got, msg)
	}
}
