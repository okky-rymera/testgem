package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/testgem/testgem/internal/api"
)

const (
	sessionCookie = "tg_session"
	oauthCookie   = "tg_oauth"
	sessionLife   = 30 * 24 * time.Hour
	minPassword   = 10
)

type ctxKey int

const (
	userKey ctxKey = iota
	projectKey
	installRoleKey
	tokenKey
)

// viaToken says if the request signed in with an API token, not with the
// session cookie of a browser.
func viaToken(r *http.Request) bool {
	ok, _ := r.Context().Value(tokenKey).(bool)
	return ok
}

func currentUser(r *http.Request) *api.User {
	u, _ := r.Context().Value(userKey).(*api.User)
	return u
}

// loadUser reads the session cookie and puts the user in the request.
func (s *Server) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A program sends an API token. A browser sends the session cookie.
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			u, err := s.tokenUser(r.Context(), strings.TrimSpace(token))
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusUnauthorized, "The API token is not valid. Make a new token in testgem, in Your settings.")
				return
			}
			if err != nil {
				fail(w, r, err)
				return
			}
			ctx := context.WithValue(r.Context(), tokenKey, true)
			r = r.WithContext(context.WithValue(ctx, userKey, u))
			if fromMCP(r.Context()) != nil {
				// A tool of the MCP server: runTool hides the secret values.
				next.ServeHTTP(w, r)
				return
			}
			// A token never gets a secret value, on each route (token_guard.go).
			s.guardToken(w, r, next)
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		hash := sha256.Sum256([]byte(c.Value))
		var u api.User
		err = s.pool.QueryRow(r.Context(), `
			select u.id, u.email, u.name, u.role, `+photoSQL+`
			from sessions s join users u on u.id = s.user_id
			where s.token_hash = $1 and s.expires_at > now() and u.disabled_at is null`,
			hash[:]).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Photo)
		if errors.Is(err, pgx.ErrNoRows) {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, &u)))
	})
}

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil {
			writeError(w, http.StatusUnauthorized, "Sign in first.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requireRole(roles ...api.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u := currentUser(r); u == nil || !slices.Contains(roles, u.Role) {
				writeError(w, http.StatusForbidden, "Your role does not allow this.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) secureCookies() bool { return strings.HasPrefix(s.cfg.PublicURL, "https://") }

func (s *Server) startSession(ctx context.Context, w http.ResponseWriter, userID int64) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	expires := time.Now().Add(s.sessionLife(ctx))
	if _, err := s.pool.Exec(ctx,
		`insert into sessions (token_hash, user_id, expires_at) values ($1, $2, $3)`,
		hash[:], userID, expires); err != nil {
		return err
	}
	// Remove old sessions of everyone. This is cheap and needs no timer.
	_, _ = s.pool.Exec(ctx, `delete from sessions where expires_at < now()`)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (s *Server) userCount(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `select count(*) from users`).Scan(&n)
	return n, err
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	out := api.Session{User: currentUser(r), GitHubEnabled: s.cfg.GitHubEnabled(), MinPassword: s.passwordMin(r.Context())}
	if c, err := s.install(r.Context()); err == nil {
		out.InstallName = c.Name
	}
	if out.User != nil {
		var p api.Prefs
		if err := s.pool.QueryRow(r.Context(), `select time_zone, theme from users where id = $1`, out.User.ID).Scan(&p.TimeZone, &p.Theme); err != nil {
			fail(w, r, err)
			return
		}
		out.Prefs = &p
	}
	if out.User == nil {
		n, err := s.userCount(r.Context())
		if err != nil {
			fail(w, r, err)
			return
		}
		out.SetupNeeded = n == 0
	}
	writeJSON(w, http.StatusOK, out)
}

func validateAccount(name, email, password string, needPassword bool, minPassword int) error {
	if strings.TrimSpace(name) == "" {
		return errField("name", "Enter a name.")
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		return errField("email", "Enter a valid email address.")
	}
	if needPassword || password != "" {
		if len(password) < minPassword {
			return errField("password", fmt.Sprintf("Use %d characters or more.", minPassword))
		}
		if len(password) > 72 {
			return errField("password", "Use 72 characters or less.")
		}
	}
	return nil
}

const setupDone = "Setup is already done. Sign in instead."

// postSetup makes the first account. It works only while no account exists.
func (s *Server) postSetup(w http.ResponseWriter, r *http.Request) {
	var in api.SetupRequest
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Email = strings.TrimSpace(in.Name), strings.TrimSpace(in.Email)
	// A visitor needs no sign-in for this route. After the setup it must
	// answer before the slow password hash, so a flood of requests costs
	// the server nothing. The lock below decides for the first account.
	if n, err := s.userCount(r.Context()); err != nil {
		fail(w, r, err)
		return
	} else if n > 0 {
		writeError(w, http.StatusConflict, setupDone)
		return
	}
	if err := validateAccount(in.Name, in.Email, in.Password, true, s.passwordMin(r.Context())); err != nil {
		respondErr(w, r, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, r, err)
		return
	}
	var id int64
	err = s.inTx(r.Context(), func(tx pgx.Tx) error {
		// The lock stops two people from making the first account at the same time.
		if _, err := tx.Exec(r.Context(), `lock table users in exclusive mode`); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(r.Context(), `select count(*) from users`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return errStatus(http.StatusConflict, setupDone)
		}
		return tx.QueryRow(r.Context(),
			`insert into users (email, name, password_hash, role) values ($1, $2, $3, 'admin') returning id`,
			in.Email, in.Name, string(hash)).Scan(&id)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if err := s.startSession(r.Context(), w, id); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.User{ID: id, Email: in.Email, Name: in.Name, Role: api.RoleAdmin})
}

// A fixed hash to compare against when the email is unknown, so that the
// response time does not tell if an account exists.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("no such account"), bcrypt.DefaultCost)

func (s *Server) postLogin(w http.ResponseWriter, r *http.Request) {
	var in api.LoginRequest
	if !readJSON(w, r, &in) {
		return
	}
	email := strings.TrimSpace(in.Email)
	// The limit on wrong passwords (login_guard.go). A locked account is
	// refused before the password check, which is slow on purpose.
	if wait := s.logins.locked(email); wait > 0 {
		tooManyTries(w, wait)
		return
	}
	release, ok := s.logins.hashSlot(r.Context())
	if !ok {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusServiceUnavailable, "The server is busy with other sign-ins. Try again in a moment.")
		return
	}
	defer release()
	var u api.User
	var hash *string
	err := s.pool.QueryRow(r.Context(),
		`select u.id, u.email, u.name, u.role, u.password_hash, `+photoSQL+` from users u where u.email = $1 and u.disabled_at is null`,
		email).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &hash, &u.Photo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		// Before the count: an error of the database is not a wrong
		// password, and must not lock a member who typed the correct one.
		fail(w, r, err)
		return
	}
	if wait, full := s.logins.start(email); full {
		busyGuard(w)
		return
	} else if wait > 0 {
		tooManyTries(w, wait)
		return
	}
	stored := dummyHash
	if err == nil && hash != nil {
		stored = []byte(*hash)
	}
	if bcrypt.CompareHashAndPassword(stored, []byte(in.Password)) != nil || err != nil || hash == nil {
		if wait := s.logins.locked(email); wait > 0 {
			slog.Warn("sign-in: too many wrong passwords for one account", "email", email, "from", r.RemoteAddr, "wait", wait.Round(time.Second).String())
		}
		writeError(w, http.StatusUnauthorized, "The email or password is not correct.")
		return
	}
	s.logins.clear(email)
	if err := s.startSession(r.Context(), w, u.ID); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) postLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		hash := sha256.Sum256([]byte(c.Value))
		_, _ = s.pool.Exec(r.Context(), `delete from sessions where token_hash = $1`, hash[:])
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true})
	w.WriteHeader(http.StatusNoContent)
}

// ---- Continue with GitHub --------------------------------------------------
//
// There is no open sign-up. A GitHub account can sign in only when an admin
// has already added a user with the same verified email address.

func (s *Server) githubStart(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.GitHubEnabled() {
		writeError(w, http.StatusNotFound, "GitHub sign-in is not set up on this server.")
		return
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	state := base64.RawURLEncoding.EncodeToString(raw)
	http.SetCookie(w, &http.Cookie{
		Name: oauthCookie, Value: state, Path: "/api/auth/github", MaxAge: 600,
		HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
	q := url.Values{
		"client_id":    {s.cfg.GitHubClientID},
		"redirect_uri": {s.cfg.PublicURL + "/api/auth/github/callback"},
		"scope":        {"read:user user:email"},
		"state":        {state},
	}
	http.Redirect(w, r, "https://github.com/login/oauth/authorize?"+q.Encode(), http.StatusFound)
}

func (s *Server) githubCallback(w http.ResponseWriter, r *http.Request) {
	back := func(code string) {
		http.Redirect(w, r, s.cfg.PublicURL+"/login?github="+code, http.StatusFound)
	}
	if !s.cfg.GitHubEnabled() {
		back("off")
		return
	}
	c, err := r.Cookie(oauthCookie)
	if err != nil || c.Value == "" || c.Value != r.URL.Query().Get("state") {
		back("failed")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Path: "/api/auth/github", MaxAge: -1})

	ghID, emails, err := s.githubIdentity(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		back("failed")
		return
	}
	var userID int64
	err = s.pool.QueryRow(r.Context(),
		`select id from users where github_id = $1 and disabled_at is null`, ghID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(r.Context(), `
			update users set github_id = $1
			where id = (select id from users where email = any($2::citext[]) and disabled_at is null
			            and github_id is null order by id limit 1)
			returning id`, ghID, emails).Scan(&userID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		back("unknown")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if err := s.startSession(r.Context(), w, userID); err != nil {
		fail(w, r, err)
		return
	}
	http.Redirect(w, r, s.cfg.PublicURL+"/", http.StatusFound)
}

// githubIdentity changes the one-time code for the GitHub user ID and the
// verified email addresses of that user.
func (s *Server) githubIdentity(ctx context.Context, code string) (int64, []string, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	form := url.Values{
		"client_id":     {s.cfg.GitHubClientID},
		"client_secret": {s.cfg.GitHubClientSecret},
		"code":          {code},
		"redirect_uri":  {s.cfg.PublicURL + "/api/auth/github/callback"},
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := doJSON(client, req, &tok); err != nil || tok.AccessToken == "" {
		return 0, nil, fmt.Errorf("github token: %v", err)
	}
	get := func(path string, out any) error {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("Accept", "application/vnd.github+json")
		return doJSON(client, req, out)
	}
	var user struct {
		ID int64 `json:"id"`
	}
	if err := get("/user", &user); err != nil || user.ID == 0 {
		return 0, nil, fmt.Errorf("github user: %v", err)
	}
	var list []struct {
		Email    string `json:"email"`
		Verified bool   `json:"verified"`
	}
	if err := get("/user/emails", &list); err != nil {
		return 0, nil, fmt.Errorf("github emails: %w", err)
	}
	emails := []string{}
	for _, e := range list {
		if e.Verified {
			emails = append(emails, e.Email)
		}
	}
	return user.ID, emails, nil
}

func doJSON(client *http.Client, req *http.Request, out any) error {
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// ---- Members ---------------------------------------------------------------

func validRole(r api.Role) bool {
	return slices.Contains([]api.Role{api.RoleAdmin, api.RoleLead, api.RoleTester, api.RoleViewer}, r)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(),
		`select u.id, u.email, u.name, u.role, u.disabled_at is not null, `+photoSQL+` from users u order by u.name, u.id`)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.User, error) {
		var u api.User
		return u, row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Disabled, &u.Photo)
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	// Only admins see the email addresses of other people.
	if me := currentUser(r); me.Role != api.RoleAdmin {
		for i := range out {
			if out[i].ID != me.ID {
				out[i].Email = ""
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// updateProfile lets a member change the own name and password. A new
// password needs the current one.
func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	var in api.ProfileUpdate
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()

	// First check each field. A field that is not valid saves nothing, also
	// not the fields that are valid.
	var name, zone string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" {
			writeFieldError(w, "name", "Enter a name.")
			return
		}
	}
	if in.TimeZone != nil {
		zone = strings.TrimSpace(*in.TimeZone)
		// "Local" is the zone of the server: it is not a choice for a member.
		if _, err := time.LoadLocation(zone); zone != "" && (err != nil || zone == "Local") {
			writeFieldError(w, "time_zone", "Choose a time zone from the list.")
			return
		}
	}
	if in.Theme != nil && !slices.Contains([]string{"system", "light", "dark"}, *in.Theme) {
		writeFieldError(w, "theme", "Choose an appearance from the list.")
		return
	}
	var next []byte
	if in.NewPassword != "" {
		// A member who signs in with GitHub only sets a first password with
		// no current password. A token that leaked must not get a sign-in.
		if viaToken(r) {
			writeError(w, http.StatusForbidden, "An API token cannot set a password. Sign in to testgem in the browser to do this.")
			return
		}
		if min := s.passwordMin(ctx); len(in.NewPassword) < min || len(in.NewPassword) > 72 {
			writeFieldError(w, "new_password", fmt.Sprintf("Use %d to 72 characters.", min))
			return
		}
		var hash *string
		if err := s.pool.QueryRow(ctx, `select password_hash from users where id = $1`, me.ID).Scan(&hash); err != nil {
			fail(w, r, err)
			return
		}
		// A member who signs in with GitHub only has no password yet and can set one.
		if hash != nil {
			// The same limit as for the sign-in: a person at a browser that
			// the member left open must not guess the password here. The
			// count is the own one of this check (profileTries): the wrong
			// sign-ins of a stranger do not count here.
			tries := profileKey(me.ID)
			if wait, full := s.profileTries.start(tries); full {
				busyGuard(w)
				return
			} else if wait > 0 {
				tooManyTries(w, wait)
				return
			}
			if bcrypt.CompareHashAndPassword([]byte(*hash), []byte(in.CurrentPassword)) != nil {
				writeFieldError(w, "current_password", "The current password is not correct.")
				return
			}
			// The password was correct: both counts go, as after a sign-in
			// that works.
			s.profileTries.clear(tries)
			s.logins.clear(me.Email)
		}
		var err error
		if next, err = bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost); err != nil {
			fail(w, r, err)
			return
		}
	}

	// Then save all the fields together.
	tokensRemoved := 0
	err := s.inTx(ctx, func(tx pgx.Tx) (err error) {
		tokensRemoved = 0
		if in.Name != nil {
			if _, err := tx.Exec(ctx, `update users set name = $2 where id = $1`, me.ID, name); err != nil {
				return err
			}
		}
		if in.TimeZone != nil {
			if _, err := tx.Exec(ctx, `update users set time_zone = $2 where id = $1`, me.ID, zone); err != nil {
				return err
			}
		}
		if in.Theme != nil {
			if _, err := tx.Exec(ctx, `update users set theme = $2 where id = $1`, me.ID, *in.Theme); err != nil {
				return err
			}
		}
		if next != nil {
			// Sign out all other devices. This session stays.
			var keep []byte
			if c, err := r.Cookie(sessionCookie); err == nil {
				sum := sha256.Sum256([]byte(c.Value))
				keep = sum[:]
			}
			if _, err := tx.Exec(ctx, `update users set password_hash = $2 where id = $1`, me.ID, string(next)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `delete from sessions where user_id = $1 and token_hash is distinct from $2`, me.ID, keep); err != nil {
				return err
			}
			if tokensRemoved, err = removeTokens(ctx, tx, me.ID, &me.ID, "the password changed"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	if in.Name != nil {
		me.Name = name
	}
	writeJSON(w, http.StatusOK, api.ProfileSaved{User: *me, TokensRemoved: tokensRemoved})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in api.UserCreate
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Email = strings.TrimSpace(in.Name), strings.TrimSpace(in.Email)
	if err := validateAccount(in.Name, in.Email, in.Password, true, s.passwordMin(r.Context())); err != nil {
		respondErr(w, r, err)
		return
	}
	if !validRole(in.Role) {
		writeFieldError(w, "role", "Choose a role.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, r, err)
		return
	}
	u := api.User{Email: in.Email, Name: in.Name, Role: in.Role}
	err = s.pool.QueryRow(r.Context(),
		`insert into users (email, name, password_hash, role) values ($1, $2, $3, $4) returning id`,
		in.Email, in.Name, string(hash), in.Role).Scan(&u.ID)
	if isUniqueViolation(err) {
		writeFieldError(w, "email", "A member with this email exists already.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	logActivity(r.Context(), s.pool, nil, &currentUser(r).ID, fmt.Sprintf("Added the member %s as %s", u.Name, u.Role))
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "No such member.")
		return
	}
	var in api.UserUpdate
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role != nil && !validRole(*in.Role) {
		writeFieldError(w, "role", "Choose a role.")
		return
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		writeFieldError(w, "name", "Enter a name.")
		return
	}
	var hash *string
	if in.Password != nil {
		if min := s.passwordMin(r.Context()); len(*in.Password) < min || len(*in.Password) > 72 {
			writeFieldError(w, "password", fmt.Sprintf("Use %d to 72 characters.", min))
			return
		}
		h, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(w, r, err)
			return
		}
		hs := string(h)
		hash = &hs
	}
	var u api.User
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, err := tx.Exec(ctx, `lock table users in exclusive mode`); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			update users u set
				name          = coalesce($2, name),
				role          = coalesce($3, role),
				password_hash = coalesce($4, password_hash),
				disabled_at   = case when $5::bool is null then disabled_at
				                     when $5 then coalesce(disabled_at, now()) else null end
			where u.id = $1
			returning u.id, u.email, u.name, u.role, u.disabled_at is not null, `+photoSQL,
			id, in.Name, in.Role, hash, in.Disabled).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Disabled, &u.Photo)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such member.")
		}
		if err != nil {
			return err
		}
		var admins int
		if err := tx.QueryRow(ctx,
			`select count(*) from users where role = 'admin' and disabled_at is null`).Scan(&admins); err != nil {
			return err
		}
		if admins == 0 {
			return errStatus(http.StatusConflict, "There must be one active admin or more.")
		}
		if u.Disabled || hash != nil {
			// Sign the member out everywhere.
			if _, err := tx.Exec(ctx, `delete from sessions where user_id = $1`, id); err != nil {
				return err
			}
		}
		if hash != nil {
			if _, err := removeTokens(ctx, tx, id, &currentUser(r).ID, "an admin set a new password for "+u.Name); err != nil {
				return err
			}
		}
		// One line for each thing that the admin changed. A password is never in the log.
		me := currentUser(r).ID
		if in.Role != nil {
			logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the role of %s to %s", u.Name, u.Role))
		}
		if in.Disabled != nil {
			word := "Turned on"
			if *in.Disabled {
				word = "Turned off"
			}
			logActivity(ctx, tx, nil, &me, fmt.Sprintf("%s the account of %s", word, u.Name))
		}
		if hash != nil {
			logActivity(ctx, tx, nil, &me, fmt.Sprintf("Set a new password for %s", u.Name))
		}
		if in.Name != nil {
			logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the name of a member to %s", u.Name))
		}
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if hash != nil {
		// The member can sign in with the new password at once, and can
		// change it in "Your settings".
		s.logins.clear(u.Email)
		s.profileTries.clear(profileKey(u.ID))
	}
	writeJSON(w, http.StatusOK, u)
}
