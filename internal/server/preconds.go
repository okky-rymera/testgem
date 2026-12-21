package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// A precondition is a state that must be true before step 1, in one line.
// It can have setup steps: how a tester makes it true. A case version has a
// list, and a folder has a list for each case in it and in the folders inside it.

const (
	maxPreconds      = 50
	maxPrecondLength = 500
)

// stepRefs holds the shared step ID of each step (0 for an inline step), for
// the steps of a case and for the setup steps of each precondition.
type stepRefs struct {
	Steps []int64
	Setup [][]int64
}

func refID(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

// cleanPreconds trims the preconditions and their setup steps. A precondition
// is one line. An empty one with no setup steps goes away; an empty one with
// setup steps is refused. kept is the stored list: the limits are for new and
// changed preconditions only, so that a list that the migration of the old
// text made (a long line, many lines) can still be saved as it is.
func cleanPreconds(ctx context.Context, q querier, projectID int64, in, kept []api.Precondition) ([]api.Precondition, [][]int64, error) {
	stored := map[string]bool{}
	for _, p := range kept {
		stored[strings.Join(strings.Fields(p.Text), " ")] = true
	}
	out := []api.Precondition{}
	refs := [][]int64{}
	for _, p := range in {
		p.Text = strings.Join(strings.Fields(p.Text), " ")
		steps, ids, err := cleanStepList(ctx, q, projectID, p.Steps, "preconditions")
		if err != nil {
			return nil, nil, err
		}
		if p.SharedStep {
			// The precondition is a shared step: its text is the title.
			if len(steps) != 1 || steps[0].Kind != api.StepShared {
				return nil, nil, errField("preconditions", fmt.Sprintf("Precondition %d is a shared step, so its setup steps must be that one shared step.", len(out)+1))
			}
			if err := q.QueryRow(ctx, `select v.title from shared_steps x join shared_step_versions v on v.id = x.current_version_id where x.id = $1`,
				ids[0]).Scan(&p.Text); err != nil {
				return nil, nil, err
			}
			p.Steps = steps
			out = append(out, p)
			refs = append(refs, ids)
			continue
		}
		if p.Text == "" {
			if len(steps) > 0 {
				return nil, nil, errField("preconditions", fmt.Sprintf("Precondition %d has setup steps but no text. Write the state that the steps make true.", len(out)+1))
			}
			continue
		}
		if len([]rune(p.Text)) > maxPrecondLength && !stored[p.Text] {
			return nil, nil, errField("preconditions", fmt.Sprintf("Precondition %d is too long. Use %d characters or less.", len(out)+1, maxPrecondLength))
		}
		p.Steps = steps
		out = append(out, p)
		refs = append(refs, ids)
	}
	if len(out) > maxPreconds && len(out) > len(kept) {
		return nil, nil, errField("preconditions", fmt.Sprintf("Use %d preconditions or less.", maxPreconds))
	}
	return out, refs, nil
}

// precondTables names the tables of the preconditions of a case version or of a folder.
type precondTables struct{ list, steps, owner string }

var (
	caseVersionPreconds = precondTables{"case_version_preconds", "case_version_setup_steps", "version_id"}
	folderPreconds      = precondTables{"folder_preconds", "folder_setup_steps", "folder_id"}
)

// queuePreconds adds the inserts of a list of preconditions to the batch.
func queuePreconds(b *pgx.Batch, t precondTables, owner int64, list []api.Precondition, refs [][]int64) {
	for i, p := range list {
		b.Queue(`insert into `+t.list+` (`+t.owner+`, position, text, shared_step) values ($1, $2, $3, $4)`, owner, i, p.Text, p.SharedStep)
		for j, st := range p.Steps {
			b.Queue(`insert into `+t.steps+` (`+t.owner+`, precond, position, kind, action, expected, shared_step_id, image_id)
				values ($1, $2, $3, $4, $5, $6, $7, $8)`, owner, i, j, st.Kind, st.Action, st.Expected, refID(refs[i][j]), imageID(st.Image))
		}
	}
}

// loadPreconds reads the preconditions of a case version or of a folder, with
// the number of each shared step in the setup steps. A precondition that is a
// shared step gets the current title of the shared step as its text.
func loadPreconds(ctx context.Context, q querier, t precondTables, owner int64) ([]api.Precondition, error) {
	rows, err := q.Query(ctx, `select text, shared_step from `+t.list+` where `+t.owner+` = $1 order by position`, owner)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Precondition, error) {
		p := api.Precondition{Steps: []api.Step{}}
		return p, row.Scan(&p.Text, &p.SharedStep)
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	rows, err = q.Query(ctx, `
		select s.precond, s.kind, s.action, s.expected, x.number, sv.title, `+imageSelect+`
		from `+t.steps+` s left join shared_steps x on x.id = s.shared_step_id
		left join shared_step_versions sv on sv.id = x.current_version_id
		left join step_images im on im.id = s.image_id
		where s.`+t.owner+` = $1 order by s.precond, s.position`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var st api.Step
		var title *string
		var img imageCols
		if err := rows.Scan(append([]any{&i, &st.Kind, &st.Action, &st.Expected, &st.SharedNumber, &title}, img.dest()...)...); err != nil {
			return nil, err
		}
		st.Image = img.image()
		if i >= 0 && i < len(out) {
			if out[i].SharedStep && len(out[i].Steps) == 0 && title != nil {
				out[i].Text = *title
			}
			out[i].Steps = append(out[i].Steps, st)
		}
	}
	return out, rows.Err()
}

// attachSharedPreconds fills in the content of each shared step in the setup steps.
func attachSharedPreconds(ctx context.Context, q querier, projectID int64, list []api.Precondition) error {
	for i := range list {
		if err := attachShared(ctx, q, projectID, list[i].Steps); err != nil {
			return err
		}
	}
	return nil
}

// folderPath gives the folder and the folders above it, the top folder first.
func folderPath(ctx context.Context, q querier, folderID *int64) ([]api.Folder, error) {
	if folderID == nil {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		with recursive up (id, parent_id, name, tags, depth) as (
			select id, parent_id, name, tags, 0 from folders where id = $1
			union all
			select f.id, f.parent_id, f.name, f.tags, up.depth + 1 from folders f join up on f.id = up.parent_id where up.depth < 50
		)
		select id, name, tags from up order by depth desc`, *folderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Folder, error) {
		var f api.Folder
		return f, row.Scan(&f.ID, &f.Name, &f.Tags)
	})
}

// loadFolderPreconds gives the preconditions that a case in the folder gets,
// the ones of the top folder first. With withShared, a shared step in the
// setup steps has its content.
func loadFolderPreconds(ctx context.Context, q querier, projectID int64, folderID *int64, withShared bool) ([]api.FolderPrecondition, error) {
	out := []api.FolderPrecondition{}
	path, err := folderPath(ctx, q, folderID)
	if err != nil {
		return nil, err
	}
	for _, f := range path {
		list, err := loadPreconds(ctx, q, folderPreconds, f.ID)
		if err != nil {
			return nil, err
		}
		if withShared {
			if err := attachSharedPreconds(ctx, q, projectID, list); err != nil {
				return nil, err
			}
		}
		for _, p := range list {
			out = append(out, api.FolderPrecondition{Precondition: p, FolderID: f.ID, FolderName: f.Name})
		}
	}
	return out, nil
}

// precondTexts gives the texts of the preconditions.
func precondTexts(list []api.Precondition) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = p.Text
	}
	return out
}

// withTexts gives preconditions with the new texts. A text that one of the
// old preconditions has keeps the setup steps of that precondition, so an
// update that changes only the texts does not drop setup steps. Each old
// precondition goes to one new text only: a text that is in the old list two
// times (the same shared step two times) keeps both, in their order.
func withTexts(old []api.Precondition, texts []string) []api.Precondition {
	known := map[string][]api.Precondition{}
	for _, p := range old {
		k := strings.ToLower(strings.Join(strings.Fields(p.Text), " "))
		known[k] = append(known[k], p)
	}
	out := []api.Precondition{}
	for _, t := range texts {
		k := strings.ToLower(strings.Join(strings.Fields(t), " "))
		p := api.Precondition{Steps: []api.Step{}}
		if list := known[k]; len(list) > 0 {
			p, known[k] = list[0], list[1:]
		}
		p.Text = t
		out = append(out, p)
	}
	return out
}

// precondsForModel writes the preconditions as lines for a text to the model.
// The setup steps of a shared step show by its title only. The folder
// preconditions are named as such, so the model does not copy them into the case.
func precondsForModel(own []api.Precondition, folder []api.FolderPrecondition) string {
	var b strings.Builder
	line := func(p api.Precondition, from string) {
		if p.SharedStep {
			fmt.Fprintf(&b, "- %s (a shared step)%s\n", p.Text, from)
			return
		}
		fmt.Fprintf(&b, "- %s%s\n", p.Text, from)
		for j, st := range p.Steps {
			if st.Kind == api.StepShared {
				title := "a shared step"
				if st.Shared != nil {
					title = "the shared step " + st.Shared.Title
				} else if st.SharedNumber != nil {
					title = fmt.Sprintf("the shared step S%d", *st.SharedNumber)
				}
				fmt.Fprintf(&b, "    setup %d. %s\n", j+1, title)
				continue
			}
			fmt.Fprintf(&b, "    setup %d. %s", j+1, st.Action)
			if st.Expected != "" {
				fmt.Fprintf(&b, " -> %s", st.Expected)
			}
			b.WriteString("\n")
		}
	}
	for _, p := range own {
		line(p, "")
	}
	for _, p := range folder {
		line(p.Precondition, " (from the folder "+p.FolderName+", not a part of the case)")
	}
	if b.Len() == 0 {
		return "(none)\n"
	}
	return b.String()
}

// precondText is a precondition in words for the history: the text, then
// each setup step on its own line.
func precondText(key string, p api.Precondition) string {
	if head, ok := sharedPrecondText(key, p); ok {
		return head
	}
	var b strings.Builder
	b.WriteString(p.Text)
	for j, st := range p.Steps {
		fmt.Fprintf(&b, "\n  Setup %d: %s", j+1, stepText(key, st))
	}
	return b.String()
}

// caseFolderPreconds gives the folder preconditions of a case, with the
// content of the shared steps.
func caseFolderPreconds(ctx context.Context, q querier, projectID, caseID int64) ([]api.FolderPrecondition, error) {
	var folderID *int64
	if err := q.QueryRow(ctx, `select folder_id from test_cases where id = $1`, caseID).Scan(&folderID); err != nil {
		return nil, err
	}
	return loadFolderPreconds(ctx, q, projectID, folderID, true)
}

// casePres gives the preconditions of a case for the compare with its test:
// its own, then the ones of its folders, with the name of the folder.
func casePres(ctx context.Context, q querier, caseID int64, c api.CaseContent) ([]casePre, error) {
	var projectID int64
	if err := q.QueryRow(ctx, `select project_id from test_cases where id = $1`, caseID).Scan(&projectID); err != nil {
		return nil, err
	}
	folder, err := caseFolderPreconds(ctx, q, projectID, caseID)
	if err != nil {
		return nil, err
	}
	out := make([]casePre, 0, len(c.Preconditions)+len(folder))
	for _, p := range c.Preconditions {
		out = append(out, casePre{Text: p.Text})
	}
	for _, p := range folder {
		out = append(out, casePre{Text: p.Text, Folder: p.FolderName})
	}
	return out, nil
}

// modelPreconds gives the preconditions of a case as lines for the model:
// its own, then the ones of its folders.
func modelPreconds(ctx context.Context, q querier, projectID, caseID int64, c api.CaseContent) (string, error) {
	folder, err := caseFolderPreconds(ctx, q, projectID, caseID)
	if err != nil {
		return "", err
	}
	// A copy: the content of the shared steps is for the text only, and must
	// not go back into the case (a proposal stores the case).
	own := make([]api.Precondition, len(c.Preconditions))
	for i, p := range c.Preconditions {
		own[i] = api.Precondition{Text: p.Text, Steps: append([]api.Step{}, p.Steps...), SharedStep: p.SharedStep}
	}
	if err := attachSharedPreconds(ctx, q, projectID, own); err != nil {
		return "", err
	}
	var folderID *int64
	if err := q.QueryRow(ctx, `select folder_id from test_cases where id = $1`, caseID).Scan(&folderID); err != nil {
		return "", err
	}
	defs, err := defsForModel(ctx, q, projectID, folderID, c.Definitions)
	if err != nil {
		return "", err
	}
	return precondsForModel(own, folder) + defs, nil
}

// setFolderPreconds replaces the preconditions of a folder. A list with no
// change does nothing. A change counts up preconds_rev and is kept for the
// History tab of the cases.
func setFolderPreconds(ctx context.Context, tx pgx.Tx, p api.Project, folderID int64, folderName string, old, list []api.Precondition, author int64) error {
	list, refs, err := cleanPreconds(ctx, tx, p.ID, list, old)
	if err != nil {
		return err
	}
	// Each mention gets the current name of its definition, and its link.
	scope, err := folderScope(ctx, tx, p.ID, &folderID)
	if err != nil {
		return err
	}
	ids := map[int64]bool{}
	scope.linkPreconds(list, ids)
	if err := saveMentions(ctx, tx, ownerFolder, folderID, ids); err != nil {
		return err
	}
	if precondsEqual(old, list) {
		return nil
	}
	b := &pgx.Batch{}
	b.Queue(`delete from folder_setup_steps where folder_id = $1`, folderID)
	b.Queue(`delete from folder_preconds where folder_id = $1`, folderID)
	queuePreconds(b, folderPreconds, folderID, list, refs)
	b.Queue(`update folders set preconds_rev = preconds_rev + 1 where id = $1`, folderID)
	b.Queue(`insert into folder_precond_changes (folder_id, author_id, before, after, summary) values ($1, $2, $3, $4, $5)`,
		folderID, author, precondChangeTexts(p.Key, old), precondChangeTexts(p.Key, list), precondSummary(old, list))
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	if err := markImagesUsed(ctx, tx, precondsImageIDs(list)); err != nil {
		return err
	}
	logActivity(ctx, tx, &p.ID, &author, fmt.Sprintf("Changed the preconditions of the folder %s", folderName))
	// The compare of a test with its case counts the preconditions of the
	// folders: compare each case in the folder and in its folders again.
	return recheckFolderTree(ctx, tx, folderID)
}

// recheckFolderTree compares each automated case in the folder and in the
// folders inside it again.
func recheckFolderTree(ctx context.Context, q dbtx, folderID int64) error {
	ids, err := folderTreeCases(ctx, q, folderID)
	if err != nil {
		return err
	}
	return recheckCode(ctx, q, ids...)
}

// folderTreeCases gives the automated cases in the folder and in the folders
// inside it.
func folderTreeCases(ctx context.Context, q querier, folderID int64) ([]int64, error) {
	rows, err := q.Query(ctx, `
		with recursive tree as (
			select id from folders where id = $1
			union all select f.id from folders f join tree on f.parent_id = tree.id)
		select c.id from test_cases c where c.folder_id in (select id from tree) and c.automation = 'automated' and exists (select 1 from case_tests t where t.case_id = c.id)`, folderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// precondsEqual says if two lists have the same texts and setup steps.
func precondsEqual(a, b []api.Precondition) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Text != b[i].Text || a[i].SharedStep != b[i].SharedStep || len(a[i].Steps) != len(b[i].Steps) {
			return false
		}
		for j := range a[i].Steps {
			x, y := a[i].Steps[j], b[i].Steps[j]
			if x.Kind != y.Kind || x.Action != y.Action || x.Expected != y.Expected || !sameInt(x.SharedNumber, y.SharedNumber) || !sameImage(x.Image, y.Image) {
				return false
			}
		}
	}
	return true
}

// sharedPrecondText is a precondition that is a shared step in words, for
// the history: "Sign in (shared step CHK-S4)". ok is false for each other precondition.
func sharedPrecondText(key string, p api.Precondition) (string, bool) {
	if !p.SharedStep || len(p.Steps) != 1 || p.Steps[0].SharedNumber == nil {
		return "", false
	}
	return fmt.Sprintf("%s (shared step %s-S%d)", p.Text, key, *p.Steps[0].SharedNumber), true
}

func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// precondChangeTexts gives each precondition in words, for the history.
func precondChangeTexts(key string, list []api.Precondition) []string {
	out := make([]string, len(list))
	for i, p := range list {
		if head, ok := sharedPrecondText(key, p); ok {
			out[i] = head
			continue
		}
		var b strings.Builder
		b.WriteString(p.Text)
		for j, st := range p.Steps {
			fmt.Fprintf(&b, "\n  Setup %d: %s", j+1, stepText(key, st))
			if st.Image != nil {
				b.WriteString(" · screenshot " + st.Image.Name)
			}
		}
		out[i] = b.String()
	}
	return out
}

// precondSummary says in a few words what changed.
func precondSummary(old, cur []api.Precondition) string {
	added, removed, changed, moved := 0, 0, 0, 0
	same := func(i, j int) bool { return precondsEqual(old[i:i+1], cur[j:j+1]) }
	for _, d := range lineChanges(diffLines(len(old), len(cur), same), same) {
		switch {
		case d.Moved:
			moved++
		case d.Old < 0:
			added++
		case d.New < 0:
			removed++
		default:
			changed++
		}
	}
	parts := []string{}
	if added > 0 {
		parts = append(parts, fmt.Sprintf("added %d", added))
	}
	if changed > 0 {
		parts = append(parts, fmt.Sprintf("changed %d", changed))
	}
	if moved > 0 {
		parts = append(parts, fmt.Sprintf("moved %d", moved))
	}
	if removed > 0 {
		parts = append(parts, fmt.Sprintf("removed %d", removed))
	}
	return strings.Join(parts, ", ")
}

// lineChange is one change of a list: a line of diffLines, or a line that
// moved (Moved, with its old and its new place).
type lineChange struct {
	Old, New int
	Moved    bool
}

// lineChanges turns the lines of diffLines into changes. A line that leaves
// one place and comes back the same at another place is one moved line, not a
// removed line and an added line. The lines pair in their order, so a line
// that is in the list two times moves as two lines.
func lineChanges(diffs []lineDiff, same func(i, j int) bool) []lineChange {
	to := map[int]int{}
	taken := map[int]bool{}
	for _, a := range diffs {
		if a.Old < 0 {
			continue
		}
		for _, b := range diffs {
			if b.New >= 0 && !taken[b.New] && same(a.Old, b.New) {
				to[a.Old] = b.New
				taken[b.New] = true
				break
			}
		}
	}
	out := []lineChange{}
	for _, d := range diffs {
		o, n := d.Old, d.New
		if j, ok := to[o]; ok && o >= 0 {
			out = append(out, lineChange{Old: o, New: j, Moved: true})
			o = -1
		}
		if taken[n] {
			n = -1
		}
		if o >= 0 || n >= 0 {
			out = append(out, lineChange{Old: o, New: n})
		}
	}
	return out
}

// lineDiff is one line that differs between an old and a new list: the place
// in the old list and in the new list, -1 for a line that the list does not have.
type lineDiff struct{ Old, New int }

// diffLines gives the lines that differ between an old list of n lines and a
// new list of m lines. The lines that are the same stay in their order (the
// longest common list), as alignSteps does for the steps of a test. Between
// two such lines, the lines that differ are put together in order: a changed
// line has both places, and a line that one side has more has one. So one new
// line at the top is one added line, not a change of each line after it.
func diffLines(n, m int, same func(i, j int) bool) []lineDiff {
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if same(i, j) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := []lineDiff{}
	var onlyOld, onlyNew []int
	flush := func() {
		for k := 0; k < max(len(onlyOld), len(onlyNew)); k++ {
			d := lineDiff{-1, -1}
			if k < len(onlyOld) {
				d.Old = onlyOld[k]
			}
			if k < len(onlyNew) {
				d.New = onlyNew[k]
			}
			out = append(out, d)
		}
		onlyOld, onlyNew = nil, nil
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && same(i, j) && lcs[i][j] == lcs[i+1][j+1]+1:
			flush()
			i, j = i+1, j+1
		case j >= m || (i < n && lcs[i+1][j] >= lcs[i][j+1]):
			onlyOld = append(onlyOld, i)
			i++
		default:
			onlyNew = append(onlyNew, j)
			j++
		}
	}
	flush()
	return out
}

// folderPrecondsOf fills the own preconditions of each folder, with the
// content of the shared steps. A viewer (and each MCP call) gets the mask for
// a secret default of a shared step.
func (s *Server) folderPrecondsOf(ctx context.Context, projectID int64, role api.Role, folders []api.Folder) error {
	rows, err := s.pool.Query(ctx, `select distinct folder_id from folder_preconds where folder_id = any($1)`, folderIDs(folders))
	if err != nil {
		return err
	}
	has, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	set := map[int64]bool{}
	for _, id := range has {
		set[id] = true
	}
	for i := range folders {
		if !set[folders[i].ID] {
			continue
		}
		list, err := loadPreconds(ctx, s.pool, folderPreconds, folders[i].ID)
		if err != nil {
			return err
		}
		if err := attachSharedPreconds(ctx, s.pool, projectID, list); err != nil {
			return err
		}
		if hideSecrets(ctx, role) {
			maskPrecondShared(list)
		}
		folders[i].Preconditions = list
	}
	return nil
}

func folderIDs(folders []api.Folder) []int64 {
	out := make([]int64, len(folders))
	for i, f := range folders {
		out[i] = f.ID
	}
	return out
}

// maskPrecondShared hides the secret defaults of the shared steps in setup steps.
func maskPrecondShared(list []api.Precondition) {
	for _, pre := range list {
		for _, st := range pre.Steps {
			if st.Shared != nil {
				maskSharedParams(st.Shared.Params)
			}
		}
	}
}

// sharedInFolders gives the names of the folders whose preconditions use a
// shared step in their setup steps.
func sharedInFolders(ctx context.Context, q querier, projectID int64, number int) ([]string, error) {
	rows, err := q.Query(ctx, `
		select distinct f.name from folder_setup_steps s
		join folders f on f.id = s.folder_id
		join shared_steps x on x.id = s.shared_step_id
		where x.project_id = $1 and x.number = $2 order by f.name`, projectID, number)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// listCaseFolderChanges lists the changes of the preconditions of the folders
// that the case is in now, the newest first, since the case was made. A case
// that moved to another folder shows the changes of its new folders.
func (s *Server) listCaseFolderChanges(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	var folderID *int64
	var since time.Time
	err := s.pool.QueryRow(ctx, `
		select c.folder_id, (select min(v.created_at) from case_versions v where v.case_id = c.id)
		from test_cases c where c.project_id = $1 and c.number = $2`, p.ID, caseNumber(r)).Scan(&folderID, &since)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such test case.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	out := []api.FolderChange{}
	path, err := folderPath(ctx, s.pool, folderID)
	if err != nil {
		fail(w, r, err)
		return
	}
	if len(path) == 0 {
		writeJSON(w, http.StatusOK, out)
		return
	}
	names := map[int64]string{}
	for _, f := range path {
		names[f.ID] = f.Name
	}
	if out, err = folderPrecondChanges(ctx, s.pool, folderIDs(path), since); err != nil {
		fail(w, r, err)
		return
	}
	for i := range out {
		out[i].FolderName = names[out[i].FolderID]
	}
	writeJSON(w, http.StatusOK, out)
}

// folderPrecondChanges reads the changes of the preconditions of some folders
// since a time, the newest first. FolderName is not set.
func folderPrecondChanges(ctx context.Context, q querier, folders []int64, since time.Time) ([]api.FolderChange, error) {
	rows, err := q.Query(ctx, `
		select c.folder_id, c.before, c.after, c.summary, c.created_at, u.id, u.name
		from folder_precond_changes c left join users u on u.id = c.author_id
		where c.folder_id = any($1) and c.created_at >= $2 order by c.created_at desc, c.id desc limit 200`, folders, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.FolderChange, error) {
		var c api.FolderChange
		var before, after []string
		var uid *int64
		var uname *string
		if err := row.Scan(&c.FolderID, &before, &after, &c.Summary, &c.CreatedAt, &uid, &uname); err != nil {
			return c, err
		}
		if uid != nil {
			c.Author = &api.UserRef{ID: *uid, Name: *uname}
		}
		c.Changes = []api.FieldChange{}
		same := func(i, j int) bool { return before[i] == after[j] }
		for _, d := range lineChanges(diffLines(len(before), len(after), same), same) {
			if d.Moved {
				c.Changes = append(c.Changes, api.FieldChange{Field: fmt.Sprintf("Precondition %d → %d", d.Old+1, d.New+1), Old: before[d.Old], New: after[d.New]})
				continue
			}
			var o, n string
			place := d.New
			if d.Old >= 0 {
				o = before[d.Old]
			}
			if d.New >= 0 {
				n = after[d.New]
			} else {
				place = d.Old
			}
			c.Changes = append(c.Changes, api.FieldChange{Field: fmt.Sprintf("Precondition %d", place+1), Old: o, New: n})
		}
		return c, nil
	})
}
