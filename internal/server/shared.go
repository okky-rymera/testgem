package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

func cleanShared(ctx context.Context, q querier, projectID int64, c *api.SharedContent) error {
	c.Title = strings.TrimSpace(c.Title)
	if c.Title == "" {
		return errField("title", "Enter a title.")
	}
	if c.OwnerID != nil {
		var ok bool
		if err := q.QueryRow(ctx, `select exists(select 1 from users where id = $1)`, *c.OwnerID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errField("owner_id", "This member does not exist.")
		}
	}
	steps := []api.SharedLine{}
	for _, st := range c.Steps {
		st.Action, st.Expected = strings.TrimSpace(st.Action), strings.TrimSpace(st.Expected)
		if st.Action == "" && st.Expected == "" && st.Image == nil {
			continue
		}
		img, err := cleanImage(ctx, q, projectID, st.Image, "steps", fmt.Sprintf("Step %d", len(steps)+1))
		if err != nil {
			return err
		}
		st.Image = img
		steps = append(steps, st)
	}
	if len(steps) == 0 {
		return errField("steps", "Add one step or more.")
	}
	c.Steps = steps
	seen := []string{}
	for i := range c.Params {
		p := &c.Params[i]
		if !paramKeyRe.MatchString(p.Key) || slices.Contains(seen, p.Key) {
			return errField("params", fmt.Sprintf("The parameter name %q is not valid, or it is there two times.", p.Key))
		}
		seen = append(seen, p.Key)
		if !slices.Contains([]api.ParamType{api.ParamText, api.ParamList, api.ParamSecret}, p.Type) {
			return errField("params", fmt.Sprintf("The parameter %q has no valid type.", p.Key))
		}
		if p.Options == nil {
			p.Options = []string{}
		}
	}
	if c.Params == nil {
		c.Params = []api.SharedParam{}
	}
	return nil
}

func insertSharedVersion(ctx context.Context, tx pgx.Tx, id int64, version int, c api.SharedContent, m versionMeta) error {
	// A shared step is for the whole project: its lines mention the
	// definitions of the project.
	var projectID int64
	if err := tx.QueryRow(ctx, `select project_id from shared_steps where id = $1`, id).Scan(&projectID); err != nil {
		return err
	}
	scope, err := projectScope(ctx, tx, projectID)
	if err != nil {
		return err
	}
	ids := map[int64]bool{}
	c.Steps, c.Params = slices.Clone(c.Steps), slices.Clone(c.Params)
	scope.linkLines(c.Steps, ids)
	scope.linkDefaults(c.Params, ids)
	var vid int64
	err = tx.QueryRow(ctx, `
		insert into shared_step_versions (shared_step_id, version, title, owner_id, steps, params,
			author_kind, author_id, source, acceptance, accepted_by, summary, why)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) returning id`,
		id, version, c.Title, c.OwnerID, c.Steps, c.Params,
		m.AuthorKind, m.AuthorID, m.Source, m.Acceptance, m.AcceptedBy, m.Summary, m.Why).Scan(&vid)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `update shared_steps set current_version_id = $2 where id = $1`, id, vid); err != nil {
		return err
	}
	if err := saveMentions(ctx, tx, ownerShared, vid, ids); err != nil {
		return err
	}
	if err := markImagesUsed(ctx, tx, linesImageIDs(c.Steps)); err != nil {
		return err
	}
	// Each case that uses the shared step has other steps now.
	if err := markSharedStale(ctx, tx, id); err != nil {
		return err
	}
	return recheckShared(ctx, tx, id)
}

// sameLines says if two lists of lines have the same texts and screenshots.
func sameLines(a, b []api.SharedLine) bool {
	return slices.EqualFunc(a, b, func(x, y api.SharedLine) bool {
		return x.Action == y.Action && x.Expected == y.Expected && sameImage(x.Image, y.Image)
	})
}

// usedIn counts the cases whose current version uses the shared step, in a
// step or in a setup step of a precondition.
const usedIn = `(select count(distinct c.id) from test_cases c
	where c.archived_at is null and c.current_version_id in (
		select s.version_id from case_version_steps s where s.shared_step_id = x.id
		union select s.version_id from case_version_setup_steps s where s.shared_step_id = x.id))`

func (s *Server) listShared(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select x.number, v.title, x.folder_id, x.review_state, jsonb_array_length(v.steps), `+usedIn+`, u.id, u.name,
		       v.params,
		       v.created_at, v.author_kind = 'ai', a.id, a.name
		from shared_steps x join shared_step_versions v on v.id = x.current_version_id
		left join users u on u.id = v.owner_id
		left join users a on a.id = v.author_id
		where x.project_id = $1 and x.archived_at is null order by x.number`, currentProject(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.SharedSummary, error) {
		var x api.SharedSummary
		var ownerID, authorID *int64
		var ownerName, authorName *string
		var params []struct {
			Key string `json:"key"`
		}
		err := row.Scan(&x.Number, &x.Title, &x.FolderID, &x.ReviewState, &x.StepCount, &x.UsedIn, &ownerID, &ownerName,
			&params, &x.UpdatedAt, &x.ByAI, &authorID, &authorName)
		// The names of the parameters, in their order.
		x.Params = make([]string, len(params))
		for i, p := range params {
			x.Params[i] = p.Key
		}
		if ownerID != nil {
			x.Owner = &api.UserRef{ID: *ownerID, Name: *ownerName}
		}
		if authorID != nil && !x.ByAI {
			x.UpdatedBy = &api.UserRef{ID: *authorID, Name: *authorName}
		}
		return x, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readShared(ctx context.Context, p api.Project, number int) (api.SharedStep, error) {
	return readSharedIn(ctx, s.pool, p, number)
}

// readSharedIn is readShared inside a transaction (or with another querier).
func readSharedIn(ctx context.Context, q querier, p api.Project, number int) (api.SharedStep, error) {
	x := api.SharedStep{Number: number, ProjectKey: p.Key}
	var ownerName *string
	err := q.QueryRow(ctx, `
		select x.folder_id, x.review_state, v.version, v.created_at, v.title, v.owner_id, v.steps, v.params, u.name, `+usedIn+`
		from shared_steps x join shared_step_versions v on v.id = x.current_version_id
		left join users u on u.id = v.owner_id
		where x.project_id = $1 and x.number = $2 and x.archived_at is null`, p.ID, number).Scan(
		&x.FolderID, &x.ReviewState, &x.Version, &x.UpdatedAt, &x.Title, &x.OwnerID, &x.Steps, &x.Params, &ownerName, &x.UsedIn)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, errStatus(http.StatusNotFound, "No such shared step.")
	}
	if x.OwnerID != nil && ownerName != nil {
		x.Owner = &api.UserRef{ID: *x.OwnerID, Name: *ownerName}
	}
	return x, err
}

func (s *Server) getShared(w http.ResponseWriter, r *http.Request) {
	x, err := s.readShared(r.Context(), currentProject(r), caseNumber(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if hideSecrets(r.Context(), currentUser(r).Role) {
		maskSharedParams(x.Params)
	}
	writeJSON(w, http.StatusOK, x)
}

// writeShared writes a shared step as the answer of a change. A viewer and the
// MCP server get the mask for a secret default, as from getShared.
func writeShared(w http.ResponseWriter, r *http.Request, status int, x api.SharedStep) {
	if hideSecrets(r.Context(), currentUser(r).Role) {
		maskSharedParams(x.Params)
	}
	writeJSON(w, status, x)
}

func (s *Server) createShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.SharedCreate
	if !readJSON(w, r, &in) {
		return
	}
	var number int
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if in.FolderID != nil {
			// The folder cannot be deleted while the shared step goes into it.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		if err := folderInProject(ctx, tx, p.ID, api.FolderShared, in.FolderID); err != nil {
			return err
		}
		if err := keepSharedSecrets(in.Params, nil); err != nil {
			return err // a new shared step has no stored value to keep
		}
		if err := cleanShared(ctx, tx, p.ID, &in.SharedContent); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			update projects set next_shared_number = next_shared_number + 1 where id = $1
			returning next_shared_number - 1`, p.ID).Scan(&number); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `insert into shared_steps (project_id, number, folder_id) values ($1, $2, $3) returning id`,
			p.ID, number, in.FolderID).Scan(&id); err != nil {
			return err
		}
		return insertSharedVersion(ctx, tx, id, 1, in.SharedContent, userEdit(currentUser(r).ID, "Created the shared step"))
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	x, err := s.readShared(r.Context(), p, number)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeShared(w, r, http.StatusCreated, x)
}

// saveShared makes a new version. Each case that uses the shared step shows
// the new version at once, because a case stores a pointer and not a copy.
func (s *Server) saveShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.SharedSave
	if !readJSON(w, r, &in) {
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		var id int64
		var version int
		var oldTitle string
		var oldOwner *int64
		var oldSteps, oldParams json.RawMessage
		err := tx.QueryRow(ctx, `
			select x.id, v.version, v.title, v.owner_id, v.steps, v.params
			from shared_steps x join shared_step_versions v on v.id = x.current_version_id
			where x.project_id = $1 and x.number = $2 and x.archived_at is null for update of x`,
			p.ID, number).Scan(&id, &version, &oldTitle, &oldOwner, &oldSteps, &oldParams)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such shared step.")
		}
		if err != nil {
			return err
		}
		if in.BaseVersion != version {
			return errStatus(http.StatusConflict, fmt.Sprintf(
				"This shared step has a newer version (v%d). Reload it, then make your change again.", version))
		}
		var old api.SharedContent
		if err := json.Unmarshal(oldSteps, &old.Steps); err != nil {
			return err
		}
		if err := json.Unmarshal(oldParams, &old.Params); err != nil {
			return err
		}
		if err := s.mcpUnscrub(ctx, p.ID, &in.SharedContent, func(secrets []string) { unscrubShared(&in.SharedContent, old, oldTitle, secrets) }); err != nil {
			return err
		}
		if fromMCP(ctx) != nil {
			in.Steps = keepLineImages(old.Steps, in.Steps) // see saveCase
		}
		// A viewer and the MCP server get the mask for a secret default.
		if err := keepSharedSecrets(in.Params, old.Params); err != nil {
			return err
		}
		if err := cleanShared(ctx, tx, p.ID, &in.SharedContent); err != nil {
			return err
		}
		parts := []string{}
		if oldTitle != in.Title {
			parts = append(parts, "title")
		}
		if !sameLines(old.Steps, in.Steps) {
			parts = append(parts, "steps")
		}
		if !slices.EqualFunc(old.Params, in.Params, func(a, b api.SharedParam) bool {
			return a.Key == b.Key && a.Type == b.Type && a.Default == b.Default && slices.Equal(a.Options, b.Options)
		}) {
			parts = append(parts, "parameters")
		}
		if (oldOwner == nil) != (in.OwnerID == nil) || (oldOwner != nil && *oldOwner != *in.OwnerID) {
			parts = append(parts, "owner")
		}
		if len(parts) == 0 {
			return nil
		}
		return insertSharedVersion(ctx, tx, id, version+1, in.SharedContent,
			userEdit(currentUser(r).ID, "Changed "+joinWords(parts)))
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	x, err := s.readShared(r.Context(), p, number)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeShared(w, r, http.StatusOK, x)
}

func (s *Server) sharedUsage(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select distinct c.number, v.title,
		       coalesce((select `+itemStatus+` from run_items i join runs r on r.id = i.run_id
		                 where i.case_id = c.id order by r.number desc limit 1), '')
		from shared_steps x
		join (select version_id, shared_step_id from case_version_steps
		      union select version_id, shared_step_id from case_version_setup_steps) s on s.shared_step_id = x.id
		join test_cases c on c.current_version_id = s.version_id and c.archived_at is null
		join case_versions v on v.id = c.current_version_id
		where x.project_id = $1 and x.number = $2 order by c.number`, currentProject(r).ID, caseNumber(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.SharedUsage])
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteShared takes a shared step out of the lists. It is refused while a
// case uses the shared step.
func (s *Server) deleteShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	x, err := s.readShared(r.Context(), p, caseNumber(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if x.UsedIn > 0 {
		writeError(w, http.StatusConflict, fmt.Sprintf("%d %s this shared step. Take it out of those cases first.", x.UsedIn, plural(x.UsedIn, "case uses", "cases use")))
		return
	}
	// A folder can use it as a precondition, or in the setup steps of one.
	folders, err := sharedInFolders(r.Context(), s.pool, p.ID, x.Number)
	if err != nil {
		fail(w, r, err)
		return
	}
	if len(folders) > 0 {
		writeError(w, http.StatusConflict, fmt.Sprintf("The preconditions of the %s %s use this shared step. First delete those preconditions, or take the shared step out of their setup steps.",
			plural(len(folders), "folder", "folders"), strings.Join(folders, ", ")))
		return
	}
	if _, err := s.pool.Exec(r.Context(), `update shared_steps set archived_at = now() where project_id = $1 and number = $2`, p.ID, x.Number); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
