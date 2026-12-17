package server

// The history of a folder: each change of its name, its description and its
// preconditions, and the restore of an old name or description.
//
// Also here: the code of a description (description_rev). A save of a
// description replaces all of it, and the list of folders and the search give
// an AI tool only a part of a long one. So a save over MCP or with an API token
// must send the code of the full text, which only an answer with the full text
// has.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

const (
	folderFieldName     = "name"
	folderFieldDesc     = "description"
	folderFieldPreconds = "preconditions"
)

// maxFolderHistory is how many changes the history of a folder shows.
const maxFolderHistory = 200

// descriptionRev is the code of a description. shown is the text as the reader
// got it, with "[secret]" in place of a secret value: a code of the stored text
// would let a program try values until the code fits.
func descriptionRev(shown string) string {
	sum := sha256.Sum256([]byte(shown))
	return hex.EncodeToString(sum[:8])
}

// checkDescriptionRev refuses a save of a description by a program that did not
// read the full text that the save replaces. shown is the stored text as the
// program reads it. An empty description has nothing to lose.
func checkDescriptionRev(sent *string, shown string) error {
	const how = "Read the folder (get_folder), make your change in its full description, and send its description_rev with it."
	switch {
	case shown == "":
		return nil
	case sent == nil || *sent == "":
		return errField("description_rev", "A new description replaces all of the old one, so send description_rev: the code of the full text. The list of folders and the search do not have it. "+how)
	case *sent != descriptionRev(shown):
		return errStatus(http.StatusConflict, "This description_rev is not the code of the description that the folder has now. Another member changed it after you read it, or the code is wrong. "+how)
	}
	return nil
}

// plainLines gives a text with plain line ends. A program can save Windows line
// ends, and a browser sends the same text with plain ones: no line changed.
func plainLines(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// setFolderText saves the name or the description of a folder, and keeps the
// change for its history. A text with no change does nothing. shownName is the
// name of the folder for the activity log.
func setFolderText(ctx context.Context, tx pgx.Tx, projectID, folderID int64, field, shownName, before, after string, author int64, restored bool) error {
	if plainLines(before) == plainLines(after) {
		return nil
	}
	set := `update folders set name = $3 where id = $1 and project_id = $2`
	if field == folderFieldDesc {
		set = `update folders set description = $3 where id = $1 and project_id = $2`
	}
	if _, err := tx.Exec(ctx, set, folderID, projectID, after); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into folder_text_changes (folder_id, author_id, field, before, after, summary) values ($1, $2, $3, $4, $5, $6)`,
		folderID, author, field, before, after, folderTextSummary(field, before, after, restored)); err != nil {
		return err
	}
	text := fmt.Sprintf("Changed the description of the folder %s", shownName)
	if field == folderFieldName {
		text = fmt.Sprintf("Renamed the folder %s to %s", before, after)
	} else if restored {
		text = fmt.Sprintf("Restored an old description of the folder %s", shownName)
	}
	logActivity(ctx, tx, &projectID, &author, text)
	return nil
}

// folderTextSummary says in a few words what a change did.
func folderTextSummary(field, before, after string, restored bool) string {
	if field == folderFieldName {
		if restored {
			return "Restored the old name"
		}
		return "Changed the name"
	}
	if restored {
		return "Restored an old description"
	}
	if before == "" {
		return "Added the description"
	}
	if after == "" {
		return "Removed the description"
	}
	added, removed := 0, 0
	for _, l := range textDiff(before, after) {
		switch l.Op {
		case api.LineAdded:
			added++
		case api.LineRemoved:
			removed++
		}
	}
	return fmt.Sprintf("Changed the description: %s added, %s removed", lineCount(added), lineCount(removed))
}

func lineCount(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

// maxDiffCells limits the memory of one compare (diffLines keeps a number for
// each pair of lines). A description of 10,000 characters can have 10,000 lines.
const maxDiffCells = 1_000_000

// textDiff gives the lines of two texts: the ones that stay, and the ones that
// the new text removed and added, in the order of the text.
func textDiff(before, after string) []api.TextLine {
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		return strings.Split(plainLines(s), "\n")
	}
	a, b := split(before), split(after)
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	out := []api.TextLine{}
	add := func(op string, lines ...string) {
		for _, l := range lines {
			out = append(out, api.TextLine{Op: op, Text: l})
		}
	}
	add(api.LineSame, a[:start]...)
	oldPart, newPart := a[start:len(a)-end], b[start:len(b)-end]
	if len(oldPart)*len(newPart) > maxDiffCells {
		add(api.LineRemoved, oldPart...)
		add(api.LineAdded, newPart...)
	} else {
		oldGone, newCame := map[int]bool{}, map[int]bool{}
		for _, d := range diffLines(len(oldPart), len(newPart), func(i, j int) bool { return oldPart[i] == newPart[j] }) {
			if d.Old >= 0 {
				oldGone[d.Old] = true
			}
			if d.New >= 0 {
				newCame[d.New] = true
			}
		}
		i, j := 0, 0
		for i < len(oldPart) || j < len(newPart) {
			switch {
			case i < len(oldPart) && oldGone[i]:
				add(api.LineRemoved, oldPart[i])
				i++
			case j < len(newPart) && newCame[j]:
				add(api.LineAdded, newPart[j])
				j++
			default:
				add(api.LineSame, oldPart[i])
				i, j = i+1, j+1
			}
		}
	}
	add(api.LineSame, a[len(a)-end:]...)
	return out
}

// listFolderChanges gives the history of a folder, the newest change first. The
// text of a description is not in it: getFolderChange gives its lines.
func (s *Server) listFolderChanges(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := pathInt(r, "id")
	var found bool
	if err := s.pool.QueryRow(ctx, `select exists(select 1 from folders where id = $1 and project_id = $2)`, id, currentProject(r).ID).Scan(&found); err != nil {
		fail(w, r, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "No such folder.")
		return
	}
	// The old text of a change that is the text of now needs no restore.
	rows, err := s.pool.Query(ctx, `
		select c.id, c.field, c.summary, c.created_at, u.id, u.name,
		       case when c.field = 'name' then c.before else '' end,
		       case when c.field = 'name' then c.after else '' end,
		       case when c.field = 'name' then c.before <> f.name else replace(c.before, $3, $4) <> replace(f.description, $3, $4) end
		from folder_text_changes c
		join folders f on f.id = c.folder_id
		left join users u on u.id = c.author_id
		where c.folder_id = $1 order by c.id desc limit $2`, id, maxFolderHistory, "\r\n", "\n")
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.FolderHistoryItem, error) {
		c := api.FolderHistoryItem{Changes: []api.FieldChange{}}
		var uid *int64
		var uname *string
		var before, after string
		if err := row.Scan(&c.ID, &c.Kind, &c.Summary, &c.CreatedAt, &uid, &uname, &before, &after, &c.CanRestore); err != nil {
			return c, err
		}
		if uid != nil {
			c.Author = &api.UserRef{ID: *uid, Name: *uname}
		}
		if c.Kind == folderFieldName {
			c.Changes = append(c.Changes, api.FieldChange{Field: "Name", Old: before, New: after})
		}
		return c, nil
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	preconds, err := folderPrecondChanges(ctx, s.pool, []int64{id}, time.Time{})
	if err != nil {
		fail(w, r, err)
		return
	}
	for _, c := range preconds {
		summary := "Changed the preconditions"
		if c.Summary != "" {
			summary += ": " + c.Summary
		}
		out = append(out, api.FolderHistoryItem{Kind: folderFieldPreconds, Author: c.Author, Summary: summary, CreatedAt: c.CreatedAt, Changes: c.Changes})
	}
	slices.SortStableFunc(out, func(a, b api.FolderHistoryItem) int { return b.CreatedAt.Compare(a.CreatedAt) })
	if len(out) > maxFolderHistory {
		out = out[:maxFolderHistory]
	}
	writeJSON(w, http.StatusOK, out)
}

// folderTextChange reads one change of the name or the description of a folder
// of the project.
func folderTextChange(ctx context.Context, q querier, projectID, folderID, changeID int64) (field, before, after string, err error) {
	err = q.QueryRow(ctx, `
		select c.field, c.before, c.after from folder_text_changes c
		join folders f on f.id = c.folder_id
		where c.id = $1 and c.folder_id = $2 and f.project_id = $3`, changeID, folderID, projectID).Scan(&field, &before, &after)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errStatus(http.StatusNotFound, "No such change of this folder.")
	}
	return field, before, after, err
}

// getFolderChange gives the lines of one change of a name or a description.
func (s *Server) getFolderChange(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	changeID, _ := pathInt(r, "change")
	field, before, after, err := folderTextChange(ctx, s.pool, p.ID, id, changeID)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	// The secret values go before the texts are cut in lines.
	plain, err := s.hideSecretText(ctx, p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.FolderTextChange{ID: changeID, Kind: field, Lines: textDiff(plain(before), plain(after))})
}

// restoreFolderChange puts back the name or the description from before a
// change. The restore is a new change, so it can be undone in the same way.
func (s *Server) restoreFolderChange(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	changeID, _ := pathInt(r, "change")
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		var name, desc string
		err := tx.QueryRow(ctx, `select name, description from folders where id = $1 and project_id = $2 for update`, id, p.ID).Scan(&name, &desc)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such folder.")
		}
		if err != nil {
			return err
		}
		field, before, _, err := folderTextChange(ctx, tx, p.ID, id, changeID)
		if err != nil {
			return err
		}
		now := desc
		if field == folderFieldName {
			now = name
		}
		return setFolderText(ctx, tx, p.ID, id, field, name, now, before, currentUser(r).ID, true)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
