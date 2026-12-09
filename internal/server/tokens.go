package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

const tokenPrefix = "tgm_"

// tokenUser finds the member of an API token.
func (s *Server) tokenUser(ctx context.Context, token string) (*api.User, error) {
	hash := sha256.Sum256([]byte(token))
	var u api.User
	if fromMCP(ctx) != nil {
		// A tool of the MCP server: /mcp checked this token and wrote the time
		// of use for this request already. Read it only.
		err := s.pool.QueryRow(ctx, `
			select u.id, u.email, u.name, u.role from api_tokens t join users u on u.id = t.user_id
			where t.token_hash = $1 and u.disabled_at is null`, hash[:]).Scan(&u.ID, &u.Email, &u.Name, &u.Role)
		return &u, err
	}
	// RETURNING names the updated table only: SQLite allows no more.
	err := s.pool.QueryRow(ctx, `
		update api_tokens set last_used_at = now()
		where token_hash = $1 and user_id in (select id from users where disabled_at is null)
		returning user_id`, hash[:]).Scan(&u.ID)
	if err != nil {
		return &u, err
	}
	err = s.pool.QueryRow(ctx, `select email, name, role from users where id = $1`, u.ID).Scan(&u.Email, &u.Name, &u.Role)
	return &u, err
}

// removeTokens deletes each API token of a member, with a line in the audit
// log that says why. A new password ends the sign-ins of the member; a token
// is a sign-in too, and a person who took over the account can have made one.
func removeTokens(ctx context.Context, tx pgx.Tx, userID int64, actor *int64, why string) (removed int, err error) {
	tag, err := tx.Exec(ctx, `delete from api_tokens where user_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	if removed = int(tag.RowsAffected()); removed > 0 {
		logActivity(ctx, tx, nil, actor, fmt.Sprintf("Removed %d API %s: %s", removed, plural(removed, "token", "tokens"), why))
	}
	return removed, nil
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select id, name, hint, last_used_at, created_at from api_tokens where user_id = $1 order by created_at desc, id desc`,
		currentUser(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Token, error) {
		var t api.Token
		return t, row.Scan(&t.ID, &t.Name, &t.Hint, &t.LastUsedAt, &t.CreatedAt)
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	// A token cannot make a token: a person who got a token could make a
	// copy that stays after the member deletes the first one.
	if viaToken(r) {
		writeError(w, http.StatusForbidden, "An API token cannot make an API token. Sign in to testgem in the browser, and make the token in Your settings.")
		return
	}
	var in api.TokenCreate
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeFieldError(w, "name", "Enter a name, for example \"GitHub Actions\".")
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		fail(w, r, err)
		return
	}
	secret := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(secret))
	t := api.Token{Name: in.Name, Hint: secret[len(secret)-4:], Secret: secret}
	if err := s.pool.QueryRow(r.Context(), `
		insert into api_tokens (user_id, name, token_hash, hint) values ($1, $2, $3, $4) returning id, created_at`,
		currentUser(r).ID, t.Name, hash[:], t.Hint).Scan(&t.ID, &t.CreatedAt); err != nil {
		fail(w, r, err)
		return
	}
	logActivity(r.Context(), s.pool, nil, &currentUser(r).ID, fmt.Sprintf("Made the API token %q", t.Name))
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	var name string
	err := s.pool.QueryRow(r.Context(), `delete from api_tokens where id = $1 and user_id = $2 returning name`, id, currentUser(r).ID).Scan(&name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(w, r, err)
		return
	}
	if err == nil {
		logActivity(r.Context(), s.pool, nil, &currentUser(r).ID, fmt.Sprintf("Deleted the API token %q", name))
	}
	w.WriteHeader(http.StatusNoContent)
}
