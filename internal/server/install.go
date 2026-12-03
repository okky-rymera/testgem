package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/testgem/testgem/internal/api"
)

// The settings of the install that are not about the AI or GitHub: its name
// (Admin › General) and the rules for sign-in (Admin › Security). They are
// the "install" row of the settings table.

type installSettings struct {
	Name        string `json:"name"`
	MinPassword int    `json:"min_password"`
	SessionDays int    `json:"session_days"`
}

// Limits for the security settings. A password of less than 8 characters is
// never allowed. bcrypt reads 72 bytes of a password at most.
const (
	minPasswordFloor = 8
	minPasswordTop   = 64
	maxSessionDays   = 90
)

func (s *Server) install(ctx context.Context) (installSettings, error) {
	c := installSettings{MinPassword: minPassword, SessionDays: int(sessionLife / (24 * time.Hour))}
	err := s.loadSetting(ctx, s.pool, "install", &c)
	return c, err
}

// passwordMin gives the shortest password that the install allows. When the
// setting cannot be read, it gives the default: a sign-in must not break.
func (s *Server) passwordMin(ctx context.Context) int {
	c, err := s.install(ctx)
	if err != nil || c.MinPassword < minPasswordFloor {
		return minPassword
	}
	return c.MinPassword
}

func (s *Server) sessionLife(ctx context.Context) time.Duration {
	c, err := s.install(ctx)
	if err != nil || c.SessionDays < 1 {
		return sessionLife
	}
	return time.Duration(c.SessionDays) * 24 * time.Hour
}

func (s *Server) getInstall(w http.ResponseWriter, r *http.Request) {
	c, err := s.install(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.InstallSettings{Name: c.Name, MinPassword: c.MinPassword, SessionDays: c.SessionDays})
}

func (s *Server) updateInstall(w http.ResponseWriter, r *http.Request) {
	var in api.InstallUpdate
	if !readJSON(w, r, &in) {
		return
	}
	me := currentUser(r).ID
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		c := installSettings{MinPassword: minPassword, SessionDays: int(sessionLife / (24 * time.Hour))}
		if err := s.pool.TxLock(ctx, tx, "testgem install settings"); err != nil {
			return err
		}
		if err := s.loadSetting(ctx, tx, "install", &c); err != nil {
			return err
		}
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if len(name) > 60 {
				return errField("name", "Use 60 characters or less.")
			}
			if name != c.Name {
				logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the name of the install to %q", name))
			}
			c.Name = name
		}
		if in.MinPassword != nil {
			if *in.MinPassword < minPasswordFloor || *in.MinPassword > minPasswordTop {
				return errField("min_password", fmt.Sprintf("Use a number from %d to %d.", minPasswordFloor, minPasswordTop))
			}
			if *in.MinPassword != c.MinPassword {
				logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the shortest password to %d characters", *in.MinPassword))
			}
			c.MinPassword = *in.MinPassword
		}
		if in.SessionDays != nil {
			if *in.SessionDays < 1 || *in.SessionDays > maxSessionDays {
				return errField("session_days", fmt.Sprintf("Use a number from 1 to %d.", maxSessionDays))
			}
			if *in.SessionDays != c.SessionDays {
				logActivity(ctx, tx, nil, &me, fmt.Sprintf("Changed the time that a sign-in lasts to %d days", *in.SessionDays))
				// A shorter time also ends the sign-ins that are older than it.
				if _, err := tx.Exec(ctx, `update sessions set expires_at = least(expires_at, created_at + make_interval(days => $1))`, *in.SessionDays); err != nil {
					return err
				}
			}
			c.SessionDays = *in.SessionDays
		}
		return s.saveSetting(ctx, tx, "install", c)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	s.getInstall(w, r)
}

// signOutUser ends all sign-ins of one member, on all devices. The API tokens
// of the member stay: delete them in the list of tokens.
func (s *Server) signOutUser(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	var name string
	err := s.pool.QueryRow(r.Context(), `select name from users where id = $1`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such member.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	tag, err := s.pool.Exec(r.Context(), `delete from sessions where user_id = $1`, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	logActivity(r.Context(), s.pool, nil, &currentUser(r).ID, fmt.Sprintf("Signed %s out on all devices", name))
	writeJSON(w, http.StatusOK, api.SignedOut{Sessions: int(tag.RowsAffected())})
}

// listAllTokens gives the API tokens of all members, for an admin.
func (s *Server) listAllTokens(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select t.id, t.name, t.hint, t.last_used_at, t.created_at, u.id, u.name, u.disabled_at is not null
		from api_tokens t join users u on u.id = t.user_id order by t.created_at desc, t.id desc`)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.MemberToken, error) {
		var t api.MemberToken
		return t, row.Scan(&t.ID, &t.Name, &t.Hint, &t.LastUsedAt, &t.CreatedAt, &t.Member.ID, &t.Member.Name, &t.MemberDisabled)
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteAnyToken deletes the API token of a member, for an admin.
func (s *Server) deleteAnyToken(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	var token, member string
	err := s.pool.QueryRow(r.Context(), `
		select t.name, u.name from api_tokens t join users u on u.id = t.user_id where t.id = $1`, id).Scan(&token, &member)
	if err == nil {
		var tag pgconn.CommandTag
		tag, err = s.pool.Exec(r.Context(), `delete from api_tokens where id = $1`, id)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such API token.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	logActivity(r.Context(), s.pool, nil, &currentUser(r).ID, fmt.Sprintf("Deleted the API token %q of %s", token, member))
	w.WriteHeader(http.StatusNoContent)
}
