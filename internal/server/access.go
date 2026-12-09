package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// Access to a project.
//
// A member has one role for the install. A project can give a member another
// role (project_members), and a project can be for its members only
// (projects.visibility). loadProject is the one place that decides: it
// refuses a member who cannot open the project, and it puts the member in the
// request with the role for that project. So each role check after it
// (requireRole, currentUser(r).Role) is a check of the project role.

// canOpen is the SQL test "the member $n can open the project p".
func canOpen(userArg string) string {
	return `(p.visibility = 'all'
		or exists (select 1 from users au where au.id = ` + userArg + ` and au.role = 'admin')
		or exists (select 1 from project_members pm where pm.project_id = p.id and pm.user_id = ` + userArg + `))`
}

// projectRole gives the role of a member in a project, and false when the
// member cannot open the project.
func projectRole(installRole api.Role, visibility string, memberRole *api.Role) (api.Role, bool) {
	switch {
	case installRole == api.RoleAdmin:
		return api.RoleAdmin, true // an admin is an admin in each project
	case memberRole != nil:
		return *memberRole, true
	case visibility == "all":
		return installRole, true
	}
	return "", false
}

// roleIn reads the role of a member in a project.
func roleIn(ctx context.Context, q querier, u *api.User, projectID int64, visibility string) (api.Role, bool, error) {
	var member *api.Role
	err := q.QueryRow(ctx, `select role from project_members where project_id = $1 and user_id = $2`, projectID, u.ID).Scan(&member)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	role, ok := projectRole(u.Role, visibility, member)
	return role, ok, nil
}

// installRole is the role of the member for the install. Inside a project
// route, currentUser(r).Role is the role for that project.
func installRole(r *http.Request) api.Role {
	if role, ok := r.Context().Value(installRoleKey).(api.Role); ok {
		return role
	}
	if u := currentUser(r); u != nil {
		return u.Role
	}
	return ""
}

// withProjectRole gives the request with the member in the role for the project.
func withProjectRole(r *http.Request, role api.Role) *http.Request {
	u := *currentUser(r)
	ctx := context.WithValue(r.Context(), installRoleKey, u.Role)
	u.Role = role
	return r.WithContext(context.WithValue(ctx, userKey, &u))
}

func (s *Server) getProjectAccess(w http.ResponseWriter, r *http.Request) {
	out, err := readAccess(r.Context(), s.pool, currentProject(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hideEmails(r, out))
}

// hideEmails takes the email addresses of other people out of the members of
// a project, for a member who is not an admin of the install. It is the rule
// of the list of members (listUsers): each member of a project can read this
// list, also a viewer, and an email address is the name of a sign-in.
func hideEmails(r *http.Request, a api.ProjectAccess) api.ProjectAccess {
	if installRole(r) == api.RoleAdmin {
		return a
	}
	me := currentUser(r).ID
	a.Members = slices.Clone(a.Members)
	for i := range a.Members {
		if a.Members[i].UserID != me {
			a.Members[i].Email = ""
		}
	}
	return a
}

func readAccess(ctx context.Context, q querier, p api.Project) (api.ProjectAccess, error) {
	out := api.ProjectAccess{Visibility: p.Visibility}
	if err := q.QueryRow(ctx, `select visibility from projects where id = $1`, p.ID).Scan(&out.Visibility); err != nil {
		return out, err
	}
	rows, err := q.Query(ctx, `
		select u.id, u.name, u.email, m.role, u.disabled_at is not null
		from project_members m join users u on u.id = m.user_id where m.project_id = $1 order by lower(u.name)`, p.ID)
	if err != nil {
		return out, err
	}
	out.Members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.ProjectMember])
	return out, err
}

// putProjectAccess replaces who can open the project and the project roles.
func (s *Server) putProjectAccess(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	me := currentUser(r)
	var in api.ProjectAccessUpdate
	if !readJSON(w, r, &in) {
		return
	}
	if in.Visibility != "all" && in.Visibility != "members" {
		respondErr(w, r, errField("visibility", "Choose who can open the project."))
		return
	}
	seen := map[int64]bool{}
	for _, m := range in.Members {
		if !slices.Contains([]api.Role{api.RoleLead, api.RoleTester, api.RoleViewer}, m.Role) {
			respondErr(w, r, errField("members", "Choose Lead, Tester or Viewer for each member of the project."))
			return
		}
		if seen[m.UserID] {
			respondErr(w, r, errField("members", "A member is in the list two times."))
			return
		}
		seen[m.UserID] = true
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// One change at a time for a project.
		if _, err := tx.Exec(ctx, `select 1 from projects where id = $1 for update`, p.ID); err != nil {
			return err
		}
		old, err := readAccess(ctx, tx, p)
		if err != nil {
			return err
		}
		// The member who makes the change must be able to manage the project after
		// it. If not, nobody but an admin can give the access back.
		if installRole(r) != api.RoleAdmin {
			mine := api.Role("")
			for _, m := range in.Members {
				if m.UserID == me.ID {
					mine = m.Role
				}
			}
			after, ok := projectRole(installRole(r), in.Visibility, rolePtr(mine))
			if !ok || after != api.RoleLead {
				return errField("members", "This change takes away your own lead role in the project. Keep yourself in the list as a lead.")
			}
		}
		if _, err := tx.Exec(ctx, `update projects set visibility = $2 where id = $1`, p.ID, in.Visibility); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from project_members where project_id = $1`, p.ID); err != nil {
			return err
		}
		for _, m := range in.Members {
			_, err := tx.Exec(ctx, `insert into project_members (project_id, user_id, role) values ($1, $2, $3)`, p.ID, m.UserID, m.Role)
			if isForeignKeyViolation(err) {
				return errField("members", "A member of the list does not exist.")
			}
			if err != nil {
				return err
			}
		}
		// The audit log says what changed.
		names := map[int64]string{}
		rows, err := tx.Query(ctx, `select id, name from users`)
		if err != nil {
			return err
		}
		var id int64
		var name string
		if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[id] = name; return nil }); err != nil {
			return err
		}
		if old.Visibility != in.Visibility {
			text := "Opened the project to all members"
			if in.Visibility == "members" {
				text = "Closed the project to its members only"
			}
			logActivity(ctx, tx, &p.ID, &me.ID, text)
		}
		before := map[int64]api.Role{}
		for _, m := range old.Members {
			before[m.UserID] = m.Role
		}
		for _, m := range in.Members {
			if was, ok := before[m.UserID]; !ok {
				logActivity(ctx, tx, &p.ID, &me.ID, fmt.Sprintf("Added %s to the project as %s", names[m.UserID], m.Role))
			} else if was != m.Role {
				logActivity(ctx, tx, &p.ID, &me.ID, fmt.Sprintf("Changed the project role of %s to %s", names[m.UserID], m.Role))
			}
			delete(before, m.UserID)
		}
		for id := range before {
			logActivity(ctx, tx, &p.ID, &me.ID, fmt.Sprintf("Removed %s from the project", names[id]))
		}
		// A member who cannot open the project any more has no cases in its open runs.
		_, err = tx.Exec(ctx, `
			update run_items i set assignee_id = null from runs x, projects p
			where i.run_id = x.id and x.project_id = p.id and p.id = $1 and x.status = 'open'
			  and i.assignee_id is not null and not `+canOpen("i.assignee_id"), p.ID)
		return err
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	out, err := readAccess(r.Context(), s.pool, p)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hideEmails(r, out))
}

func rolePtr(role api.Role) *api.Role {
	if role == "" {
		return nil
	}
	return &role
}

// canOpenProject says if a member can open a project, for the checks that
// are not inside a project route.
func (s *Server) canOpenProject(ctx context.Context, q querier, projectID int64, userID int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from projects p where p.id = $1 and `+canOpen("$2")+`)`, projectID, userID).Scan(&ok)
	return ok, err
}
