package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// More actions for a shared step: move to a folder, duplicate, read and
// restore an old version, and write the steps back into the cases.

func (s *Server) moveShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.SharedMove
	if !readJSON(w, r, &in) {
		return
	}
	if !in.NoFolder && in.FolderID == nil {
		respondErr(w, r, errStatus(http.StatusBadRequest, "Choose a folder."))
		return
	}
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
		tag, err := tx.Exec(ctx, `update shared_steps set folder_id = $3 where project_id = $1 and number = $2 and archived_at is null`,
			p.ID, number, in.FolderID)
		if err == nil && tag.RowsAffected() == 0 {
			return errStatus(http.StatusNotFound, "No such shared step.")
		}
		return err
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

// sharedVersionContent reads the content of one version of a shared step.
func sharedVersionContent(r *http.Request, q querier, projectID int64, number, version int) (id int64, current int, c api.SharedContent, err error) {
	err = q.QueryRow(r.Context(), `
		select x.id, cur.version, v.title, v.owner_id, v.steps, v.params
		from shared_steps x join shared_step_versions cur on cur.id = x.current_version_id
		join shared_step_versions v on v.shared_step_id = x.id and v.version = $3
		where x.project_id = $1 and x.number = $2 and x.archived_at is null`, projectID, number, version).
		Scan(&id, &current, &c.Title, &c.OwnerID, &c.Steps, &c.Params)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errStatus(http.StatusNotFound, "No such version of this shared step.")
	}
	return
}

// getSharedVersion gives the content of one version, to compare it with
// another version.
func (s *Server) getSharedVersion(w http.ResponseWriter, r *http.Request) {
	version, _ := pathInt(r, "version")
	_, _, c, err := sharedVersionContent(r, s.pool, currentProject(r).ID, caseNumber(r), int(version))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if hideSecrets(r.Context(), currentUser(r).Role) {
		maskSharedParams(c.Params)
	}
	writeJSON(w, http.StatusOK, c)
}

// restoreShared adds a new version with the content of an old one. Each case
// that uses the shared step shows the restored steps at once.
func (s *Server) restoreShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.RestoreRequest
	if !readJSON(w, r, &in) {
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// The lock makes two restores at the same time take two version numbers.
		if _, err := tx.Exec(ctx, `select 1 from shared_steps where project_id = $1 and number = $2 for update`, p.ID, number); err != nil {
			return err
		}
		id, current, c, err := sharedVersionContent(r, tx, p.ID, number, in.Version)
		if err != nil {
			return err
		}
		if in.Version == current {
			return errStatus(http.StatusConflict, "This is the current version already.")
		}
		if err := cleanShared(ctx, tx, p.ID, &c); err != nil {
			return err
		}
		m := userEdit(currentUser(r).ID, fmt.Sprintf("Restored version %d", in.Version))
		m.Source = "restore"
		return insertSharedVersion(ctx, tx, id, current+1, c, m)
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

// duplicateShared makes a copy of a shared step as a new one, with version 1.
// No case uses the copy.
func (s *Server) duplicateShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	src, err := s.readShared(r.Context(), p, caseNumber(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	var number int
	err = s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// The copy goes into the folder of the shared step: that folder cannot be deleted in the
		// meantime. Read the folder again under the lock: it can be gone since the read above.
		folderID := src.FolderID
		if folderID != nil {
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `select folder_id from shared_steps where project_id = $1 and number = $2`, p.ID, src.Number).Scan(&folderID); err != nil {
				return err
			}
		}
		c := src.SharedContent
		c.Title = "Copy of " + c.Title
		if err := cleanShared(ctx, tx, p.ID, &c); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			update projects set next_shared_number = next_shared_number + 1 where id = $1
			returning next_shared_number - 1`, p.ID).Scan(&number); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `insert into shared_steps (project_id, number, folder_id) values ($1, $2, $3) returning id`,
			p.ID, number, folderID).Scan(&id); err != nil {
			return err
		}
		m := userEdit(currentUser(r).ID, fmt.Sprintf("Copied from %s-S%d", p.Key, src.Number))
		m.Source = "duplicate"
		return insertSharedVersion(ctx, tx, id, 1, c, m)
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

// writeOut gives the lines of a shared step as steps of a case. A parameter
// of the shared step that the case does not have gets its default value in
// the text. A secret default never goes into the text: its {name} stays.
func writeOut(x api.SharedStep, caseParams []api.Param) []api.Step {
	has := map[string]bool{}
	for _, p := range caseParams {
		has[p.Key] = true
	}
	pairs := []string{}
	for _, p := range x.Params {
		if !has[p.Key] && p.Default != "" && p.Type != api.ParamSecret {
			pairs = append(pairs, "{"+p.Key+"}", p.Default)
		}
	}
	fill := strings.NewReplacer(pairs...)
	out := make([]api.Step, 0, len(x.Steps))
	for _, line := range x.Steps {
		out = append(out, api.Step{Kind: api.StepInline, Action: fill.Replace(line.Action), Expected: fill.Replace(line.Expected), Image: line.Image})
	}
	return out
}

// folderWriteOutParams says which parameters of the shared step x keep their
// {name} when x is written out in the setup steps of a folder. The text of a
// folder is the same for each case in it, and a run fills {name} from the data
// row of the case. So a parameter keeps its {name} when each case in the folder
// (and in the folders inside it) has it as test data, and gets its default
// when no case has it. When only some cases have it, one text cannot be right
// for all cases, and the convert is refused. A secret parameter, or one with no
// default, always keeps its {name} (writeOut).
func folderWriteOutParams(ctx context.Context, tx pgx.Tx, key string, folderID int64, folderName string, x api.SharedStep) ([]api.Param, error) {
	rows, err := tx.Query(ctx, `
		with recursive tree as (
			select id from folders where id = $1
			union all select f.id from folders f join tree on f.parent_id = tree.id)
		select c.number, c.current_version_id from test_cases c where c.folder_id in (select id from tree) order by c.number`, folderID)
	if err != nil {
		return nil, err
	}
	type caseRef struct {
		number int
		vid    int64
	}
	cases, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (caseRef, error) {
		var c caseRef
		return c, row.Scan(&c.number, &c.vid)
	})
	if err != nil {
		return nil, err
	}
	has := make([]map[string]bool, len(cases))
	for i, c := range cases {
		content, err := loadContent(ctx, tx, c.vid)
		if err != nil {
			return nil, err
		}
		has[i] = map[string]bool{}
		for _, prm := range content.Params {
			has[i][prm.Key] = true
		}
	}
	keep := []api.Param{}
	for _, prm := range x.Params {
		with, without := 0, 0
		for i := range cases {
			if has[i][prm.Key] {
				with = i + 1
			} else {
				without = i + 1
			}
		}
		switch {
		case with == 0:
			// No case has it: the default goes into the text.
		case without == 0:
			keep = append(keep, api.Param{Key: prm.Key})
		case prm.Type != api.ParamSecret && prm.Default != "":
			return nil, errStatus(http.StatusConflict, fmt.Sprintf(
				"The folder %s uses this shared step, and {%s} is test data in %s but not in %s. One text in the folder cannot be right for both. Add %s to the test data of %s, or change the setup steps of the folder first.",
				folderName, prm.Key, caseKey(key, cases[with-1].number), caseKey(key, cases[without-1].number), prm.Key, caseKey(key, cases[without-1].number)))
		}
	}
	return keep, nil
}

// writeOutPrecond writes the shared step x out in the setup steps of a
// precondition. A precondition that was the shared step x becomes a plain
// precondition: its text (the title) with the lines as its setup steps.
func writeOutPrecond(p api.Precondition, x api.SharedStep, params []api.Param) api.Precondition {
	steps := replaceShared(p.Steps, x, params)
	return api.Precondition{Text: p.Text, Steps: steps, SharedStep: p.SharedStep && len(steps) == 1 && steps[0].Kind == api.StepShared}
}

// replaceShared writes out each use of the shared step x in a list of steps.
func replaceShared(in []api.Step, x api.SharedStep, params []api.Param) []api.Step {
	out := []api.Step{}
	for _, st := range in {
		if st.Kind == api.StepShared && st.SharedNumber != nil && *st.SharedNumber == x.Number {
			out = append(out, writeOut(x, params)...)
		} else {
			out = append(out, st)
		}
	}
	return out
}

// inlineShared converts a shared step back to steps: each case that uses it
// gets the steps written out, as a new version of the case. Then the shared
// step goes out of the lists. All cases change, or none.
func (s *Server) inlineShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	out := api.CaseBulkResult{}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// Lock the shared step first, as a save of the shared step does, and read
		// it after the lock: a save that works now ends first, and its lines are
		// the lines that go into the cases.
		if _, err := tx.Exec(ctx, `select 1 from shared_steps where project_id = $1 and number = $2 and archived_at is null for update`,
			p.ID, caseNumber(r)); err != nil {
			return err
		}
		x, err := readSharedIn(ctx, tx, p, caseNumber(r))
		if err != nil {
			return err
		}
		// Archived cases too: a case that comes out of the archive must not
		// point to a shared step that is gone.
		rows, err := tx.Query(ctx, `
			select distinct c.number from shared_steps x
			join (select version_id, shared_step_id from case_version_steps
			      union select version_id, shared_step_id from case_version_setup_steps) s on s.shared_step_id = x.id
			join test_cases c on c.current_version_id = s.version_id
			where x.project_id = $1 and x.number = $2 order by c.number`, p.ID, x.Number)
		if err != nil {
			return err
		}
		numbers, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return err
		}
		for _, number := range numbers {
			id, version, vid, err := lockCase(ctx, tx, p.ID, number)
			if err != nil {
				return err
			}
			c, err := loadContent(ctx, tx, vid)
			if err != nil {
				return err
			}
			c.Steps = replaceShared(c.Steps, x, c.Params)
			for i := range c.Preconditions {
				c.Preconditions[i] = writeOutPrecond(c.Preconditions[i], x, c.Params)
			}
			sharedIDs, err := cleanContent(ctx, tx, p.ID, &c, c.Preconditions)
			if err != nil {
				return err
			}
			summary := fmt.Sprintf("Wrote out the shared step %s-S%d", p.Key, x.Number)
			if err := insertVersion(ctx, tx, id, version+1, c, sharedIDs, userEdit(currentUser(r).ID, summary)); err != nil {
				return err
			}
			if err := supersede(ctx, tx, p.ID, number, 0); err != nil {
				return err
			}
			out.Versions++
		}
		out.Cases = len(numbers)
		// The setup steps of the preconditions of a folder get the lines too.
		// A folder has no parameters of its own: see folderWriteOutParams.
		rows, err = tx.Query(ctx, `
			select f.id, f.name from folders f where f.project_id = $1 and f.id in (
				select s.folder_id from folder_setup_steps s join shared_steps x on x.id = s.shared_step_id
				where x.project_id = $1 and x.number = $2)
			order by f.id for update`, p.ID, x.Number)
		if err != nil {
			return err
		}
		type folderRef struct {
			id   int64
			name string
		}
		folders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (folderRef, error) {
			var f folderRef
			return f, row.Scan(&f.id, &f.name)
		})
		if err != nil {
			return err
		}
		for _, f := range folders {
			old, err := loadPreconds(ctx, tx, folderPreconds, f.id)
			if err != nil {
				return err
			}
			keep, err := folderWriteOutParams(ctx, tx, p.Key, f.id, f.name, x)
			if err != nil {
				return err
			}
			list := make([]api.Precondition, len(old))
			for i, pre := range old {
				list[i] = writeOutPrecond(pre, x, keep)
			}
			if err := setFolderPreconds(ctx, tx, p, f.id, f.name, old, list, currentUser(r).ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update shared_steps set archived_at = now() where project_id = $1 and number = $2`, p.ID, x.Number); err != nil {
			return err
		}
		where := fmt.Sprintf("%d %s", len(numbers), plural(len(numbers), "case", "cases"))
		if len(folders) > 0 {
			where += fmt.Sprintf(" and %d %s", len(folders), plural(len(folders), "folder", "folders"))
		}
		logActivity(ctx, tx, &p.ID, &currentUser(r).ID, fmt.Sprintf("Converted the shared step %s-S%d back to steps in %s",
			p.Key, x.Number, where))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
