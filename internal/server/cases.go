package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// querier is the part of a pool or a transaction that reads use.
type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

const secretMask = "•••"

var (
	paramKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	tagRe      = regexp.MustCompile(`:*[^a-z0-9._:-]+:*`)
)

// versionMeta says who made a version, from what, and how it was accepted.
type versionMeta struct {
	AuthorKind   string // user | ai
	AuthorID     *int64
	Source       string
	Acceptance   string // direct | accepted | auto_accepted
	AcceptedBy   *int64
	Summary      string
	Why          string
	RestoredFrom *int
}

func userEdit(userID int64, summary string) versionMeta {
	return versionMeta{AuthorKind: "user", AuthorID: &userID, Source: "edit", Acceptance: "direct", Summary: summary}
}

// ---- Clean and check the content -------------------------------------------

// checkNewOwner refuses a new owner of a case who cannot open the project. An
// owner that the case has already stays, also after the member lost the
// access: so a save, a restore or an AI change of such a case still works.
// A person changes the owner in three places: a new case, a save, and a bulk
// change. The other paths keep the owner of the case.
func (s *Server) checkNewOwner(ctx context.Context, q querier, projectID int64, owner, old *int64) error {
	if owner == nil || (old != nil && *old == *owner) {
		return nil
	}
	ok, err := s.canOpenProject(ctx, q, projectID, *owner)
	if err != nil {
		return err
	}
	if !ok {
		return errField("owner_id", "This member cannot open this project. Add the member to the project first.")
	}
	return nil
}

// cleanContent puts the content in its stored form and checks it. It returns
// the database IDs of the shared steps, in step order (0 for an inline step).
// kept is the stored list of preconditions of the case (nil for a new case):
// see cleanPreconds.
func cleanContent(ctx context.Context, q querier, projectID int64, c *api.CaseContent, kept []api.Precondition) (stepRefs, error) {
	c.Title = strings.TrimSpace(c.Title)
	if c.Title == "" {
		return stepRefs{}, errField("title", "Enter a title.")
	}
	if len(c.Title) > 300 {
		return stepRefs{}, errField("title", "Use 300 characters or less.")
	}
	if c.Priority == "" {
		c.Priority = "medium"
	}
	if !slices.Contains([]string{"high", "medium", "low"}, c.Priority) {
		return stepRefs{}, errField("priority", "Choose a priority.")
	}
	if c.OwnerID != nil {
		var ok bool
		if err := q.QueryRow(ctx, `select exists(select 1 from users where id = $1)`, *c.OwnerID).Scan(&ok); err != nil {
			return stepRefs{}, err
		}
		if !ok {
			return stepRefs{}, errField("owner_id", "This member does not exist.")
		}
	}

	c.Tags = cleanTags(c.Tags)

	// A case that uses a data set takes its parameters and rows from it.
	c.DataSetName = ""
	if c.DataSetID != nil {
		set, err := loadDataSet(ctx, q, projectID, *c.DataSetID)
		if err != nil {
			return stepRefs{}, err
		}
		c.Params, c.Rows = set.Params, set.Rows
	}

	// Parameters.
	keys := map[string]api.Param{}
	for i := range c.Params {
		p := &c.Params[i]
		p.Key = strings.TrimSpace(p.Key)
		if !paramKeyRe.MatchString(p.Key) {
			return stepRefs{}, errField("params", fmt.Sprintf("The parameter name %q is not valid. Use lower-case letters, digits and _.", p.Key))
		}
		if _, dup := keys[p.Key]; dup {
			return stepRefs{}, errField("params", fmt.Sprintf("The parameter %q is there two times.", p.Key))
		}
		opts := []string{}
		switch p.Type {
		case api.ParamText, api.ParamSecret:
		case api.ParamList:
			for _, o := range p.Options {
				if o = strings.TrimSpace(o); o != "" && !slices.Contains(opts, o) {
					opts = append(opts, o)
				}
			}
			if len(opts) == 0 {
				return stepRefs{}, errField("params", fmt.Sprintf("Give the list parameter %q one option or more.", p.Key))
			}
		default:
			return stepRefs{}, errField("params", fmt.Sprintf("The parameter %q has no valid type.", p.Key))
		}
		p.Options = opts
		keys[p.Key] = *p
	}
	if c.Params == nil {
		c.Params = []api.Param{}
	}

	// Data rows.
	if len(c.Params) == 0 {
		c.Rows = nil // rows have no meaning without parameters
	}
	seen := map[string]bool{}
	for i := range c.Rows {
		row := &c.Rows[i]
		if _, err := uuid.Parse(row.RowKey); err != nil || seen[row.RowKey] {
			row.RowKey = uuid.NewString()
		}
		seen[row.RowKey] = true
		vals := map[string]string{}
		for k, v := range row.Values {
			p, ok := keys[k]
			if !ok || v == "" {
				continue // a value of a removed parameter
			}
			if p.Type == api.ParamList && !slices.Contains(p.Options, v) {
				return stepRefs{}, errField("rows", fmt.Sprintf("Row %d: %q is not an option of %q.", i+1, v, k))
			}
			vals[k] = v
		}
		row.Values = vals
	}
	if c.Rows == nil {
		c.Rows = []api.DataRow{}
	}

	// Steps, then the preconditions with their setup steps.
	var refs stepRefs
	var err error
	if c.Steps, refs.Steps, err = cleanStepList(ctx, q, projectID, c.Steps, "steps"); err != nil {
		return refs, err
	}
	if c.Preconditions, refs.Setup, err = cleanPreconds(ctx, q, projectID, c.Preconditions, kept); err != nil {
		return refs, err
	}
	// No list keeps the stored definitions (insertVersion reads them).
	if c.Definitions != nil {
		if c.Definitions, err = cleanCaseDefs(c.Definitions); err != nil {
			return refs, err
		}
	}
	return refs, nil
}

// cleanStepList trims the steps, drops the empty ones and finds the shared
// steps. It gives the ID of the shared step of each step, 0 for an inline one.
// field names the field of an error.
func cleanStepList(ctx context.Context, q querier, projectID int64, in []api.Step, field string) ([]api.Step, []int64, error) {
	steps := []api.Step{}
	sharedIDs := []int64{}
	for _, st := range in {
		st.Shared = nil
		switch st.Kind {
		case api.StepInline, "":
			st.Kind, st.SharedNumber = api.StepInline, nil
			st.Action, st.Expected = strings.TrimSpace(st.Action), strings.TrimSpace(st.Expected)
			if st.Action == "" && st.Expected == "" && st.Image == nil {
				continue // an empty line in the editor
			}
			img, err := cleanImage(ctx, q, projectID, st.Image, field, stepWhere(field, len(steps)))
			if err != nil {
				return nil, nil, err
			}
			st.Image = img
			sharedIDs = append(sharedIDs, 0)
		case api.StepShared:
			if st.SharedNumber == nil {
				return nil, nil, errField(field, "A shared step has no number.")
			}
			var id int64
			err := q.QueryRow(ctx, `select id from shared_steps where project_id = $1 and number = $2 and archived_at is null`,
				projectID, *st.SharedNumber).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, errField(field, fmt.Sprintf("The shared step S%d does not exist in this project.", *st.SharedNumber))
			}
			if err != nil {
				return nil, nil, err
			}
			st.Action, st.Expected, st.Image = "", "", nil // a shared step has the screenshots of its lines
			sharedIDs = append(sharedIDs, id)
		default:
			return nil, nil, errField(field, "A step has no valid kind.")
		}
		steps = append(steps, st)
	}
	return steps, sharedIDs, nil
}

// ---- Read and write versions -----------------------------------------------

// insertVersion stores one immutable version and makes it the current one.
func insertVersion(ctx context.Context, tx pgx.Tx, caseID int64, version int, c api.CaseContent, refs stepRefs, m versionMeta) error {
	var vid int64
	err := tx.QueryRow(ctx, `
		insert into case_versions (case_id, version, title, priority, owner_id, tags,
			author_kind, author_id, source, acceptance, accepted_by, summary, why, restored_from, undo_until, data_set_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
			case when $10 = 'auto_accepted' then now() + interval '7 days' end, $15)
		returning id`,
		caseID, version, c.Title, c.Priority, c.OwnerID, c.Tags,
		m.AuthorKind, m.AuthorID, m.Source, m.Acceptance, m.AcceptedBy, m.Summary, m.Why, m.RestoredFrom, c.DataSetID).Scan(&vid)
	if c.DataSetID != nil && isForeignKeyViolation(err) {
		// A lead deleted the data set while this save worked.
		return errField("data_set_id", "This data set does not exist any more. Choose another one, or use own rows.")
	}
	if err != nil {
		return err
	}
	if c.Definitions == nil {
		// No list: the definitions of the version before stay.
		if c.Definitions, err = currentCaseDefsBefore(ctx, tx, caseID, vid); err != nil {
			return err
		}
	}
	// The definitions, then the links of the mentions: each mention gets the
	// current name of its definition.
	if err := linkCaseVersion(ctx, tx, caseID, vid, &c); err != nil {
		return err
	}
	if c.DataSetID != nil {
		c.Params, c.Rows = nil, nil // the data set holds them
	}
	if err := numberCaseRows(ctx, tx, caseID, c.Rows); err != nil {
		return err
	}
	b := &pgx.Batch{}
	for i, st := range c.Steps {
		b.Queue(`insert into case_version_steps (version_id, position, kind, action, expected, shared_step_id, image_id)
			values ($1, $2, $3, $4, $5, $6, $7)`, vid, i, st.Kind, st.Action, st.Expected, refID(refs.Steps[i]), imageID(st.Image))
	}
	queuePreconds(b, caseVersionPreconds, vid, c.Preconditions, refs.Setup)
	for i, p := range c.Params {
		b.Queue(`insert into case_version_params (version_id, position, key, type, options) values ($1, $2, $3, $4, $5)`,
			vid, i, p.Key, p.Type, p.Options)
	}
	for i, row := range c.Rows {
		b.Queue(`insert into case_version_rows (version_id, position, row_key, number, vals) values ($1, $2, $3, $4, $5)`,
			vid, i, row.RowKey, row.Number, row.Values)
	}
	b.Queue(`update test_cases set current_version_id = $2 where id = $1`, caseID, vid)
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	if err := markImagesUsed(ctx, tx, append(stepsImageIDs(c.Steps), precondsImageIDs(c.Preconditions)...)); err != nil {
		return err
	}
	// The steps changed: compare them with the code of the test again.
	return recheckCode(ctx, tx, caseID)
}

// loadContent reads the content of one version.
func loadContent(ctx context.Context, q querier, versionID int64) (api.CaseContent, error) {
	c := api.CaseContent{Steps: []api.Step{}, Params: []api.Param{}, Rows: []api.DataRow{}}
	err := q.QueryRow(ctx, `select title, priority, owner_id, tags, data_set_id from case_versions where id = $1`,
		versionID).Scan(&c.Title, &c.Priority, &c.OwnerID, &c.Tags, &c.DataSetID)
	if err != nil {
		return c, err
	}
	if c.Preconditions, err = loadPreconds(ctx, q, caseVersionPreconds, versionID); err != nil {
		return c, err
	}
	if c.Definitions, err = loadCaseDefs(ctx, q, versionID); err != nil {
		return c, err
	}
	rows, err := q.Query(ctx, `
		select s.kind, s.action, s.expected, x.number, `+imageSelect+`
		from case_version_steps s left join shared_steps x on x.id = s.shared_step_id
		left join step_images im on im.id = s.image_id
		where s.version_id = $1 order by s.position`, versionID)
	if err != nil {
		return c, err
	}
	if c.Steps, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Step, error) {
		var st api.Step
		var img imageCols
		err := row.Scan(append([]any{&st.Kind, &st.Action, &st.Expected, &st.SharedNumber}, img.dest()...)...)
		st.Image = img.image()
		return st, err
	}); err != nil {
		return c, err
	}
	if c.DataSetID != nil {
		// The test data is the data set as it is now.
		err := q.QueryRow(ctx, `select name, params, rows from data_sets where id = $1`, *c.DataSetID).Scan(&c.DataSetName, &c.Params, &c.Rows)
		return c, err
	}
	rows, err = q.Query(ctx, `select key, type, options from case_version_params where version_id = $1 order by position`, versionID)
	if err != nil {
		return c, err
	}
	if c.Params, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.Param]); err != nil {
		return c, err
	}
	rows, err = q.Query(ctx, `select row_key::text, number, vals from case_version_rows where version_id = $1 order by position`, versionID)
	if err != nil {
		return c, err
	}
	c.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.DataRow])
	return c, err
}

// attachShared fills in the title and lines of each shared step in the list.
func attachShared(ctx context.Context, q querier, projectID int64, steps []api.Step) error {
	for i := range steps {
		if steps[i].Kind != api.StepShared || steps[i].SharedNumber == nil {
			continue
		}
		ref := api.SharedStepRef{Number: *steps[i].SharedNumber}
		err := q.QueryRow(ctx, `
			select v.title, v.version, v.steps, v.params
			from shared_steps x join shared_step_versions v on v.id = x.current_version_id
			where x.project_id = $1 and x.number = $2`, projectID, ref.Number).Scan(&ref.Title, &ref.Version, &ref.Steps, &ref.Params)
		if err != nil {
			return err
		}
		steps[i].Shared = &ref
	}
	return nil
}

// maskSecrets hides the values of secret parameters.
func maskSecrets(c *api.CaseContent) {
	for _, p := range c.Params {
		if p.Type != api.ParamSecret {
			continue
		}
		for _, row := range c.Rows {
			if row.Values[p.Key] != "" {
				row.Values[p.Key] = secretMask
			}
		}
	}
}

// maskSharedParams hides the default of each secret parameter of a shared
// step. Only the answers for a viewer use it: a run and a save need the
// real values.
func maskSharedParams(params []api.SharedParam) {
	for i := range params {
		if params[i].Type == api.ParamSecret && params[i].Default != "" {
			params[i].Default = secretMask
		}
	}
}

// ---- Diff ------------------------------------------------------------------

func stepText(key string, st api.Step) string {
	if st.Kind == api.StepShared && st.SharedNumber != nil {
		return fmt.Sprintf("Shared step %s-S%d", key, *st.SharedNumber)
	}
	if st.Expected == "" {
		return st.Action
	}
	return st.Action + " → " + st.Expected
}

func paramText(p api.Param) string {
	if p.Type == api.ParamList {
		return fmt.Sprintf("%s (list: %s)", p.Key, strings.Join(p.Options, ", "))
	}
	return fmt.Sprintf("%s (%s)", p.Key, p.Type)
}

func rowText(params []api.Param, row api.DataRow) string {
	parts := []string{}
	for _, p := range params {
		v := row.Values[p.Key]
		if v == "" {
			continue
		}
		if p.Type == api.ParamSecret {
			v = secretMask
		}
		parts = append(parts, p.Key+" = "+v)
	}
	return strings.Join(parts, " · ")
}

// diffContent lists what changed from old to new, in words for the history
// screen. Secret values never show.
func diffContent(key string, old, cur api.CaseContent, userName func(*int64) string) []api.FieldChange {
	out := []api.FieldChange{}
	add := func(field, o, n string) {
		if o != n {
			out = append(out, api.FieldChange{Field: field, Old: o, New: n})
		}
	}
	// A step screenshot changes by its ID: two pictures can have one name.
	addImage := func(field string, o, n *api.StepImage) {
		if sameImage(o, n) {
			return
		}
		ch := api.FieldChange{Field: field, OldImage: o, NewImage: n}
		if o != nil {
			ch.Old = o.Name
		}
		if n != nil {
			ch.New = n.Name
		}
		out = append(out, ch)
	}
	add("Title", old.Title, cur.Title)
	for i := 0; i < max(len(old.Preconditions), len(cur.Preconditions)); i++ {
		var o, n api.Precondition
		if i < len(old.Preconditions) {
			o = old.Preconditions[i]
		}
		if i < len(cur.Preconditions) {
			n = cur.Preconditions[i]
		}
		var ot, nt string
		if i < len(old.Preconditions) {
			ot = precondText(key, o)
		}
		if i < len(cur.Preconditions) {
			nt = precondText(key, n)
		}
		add(fmt.Sprintf("Precondition %d", i+1), ot, nt)
		for j := 0; j < max(len(o.Steps), len(n.Steps)); j++ {
			var oi, ni *api.StepImage
			if j < len(o.Steps) {
				oi = o.Steps[j].Image
			}
			if j < len(n.Steps) {
				ni = n.Steps[j].Image
			}
			addImage(fmt.Sprintf("Precondition %d · setup step %d · screenshot", i+1, j+1), oi, ni)
		}
	}
	diffDefs(old.Definitions, cur.Definitions, add)
	add("Priority", old.Priority, cur.Priority)
	add("Owner", userName(old.OwnerID), userName(cur.OwnerID))
	add("Tags", strings.Join(old.Tags, ", "), strings.Join(cur.Tags, ", "))

	for i := 0; i < max(len(old.Steps), len(cur.Steps)); i++ {
		var o, n string
		if i < len(old.Steps) {
			o = stepText(key, old.Steps[i])
		}
		if i < len(cur.Steps) {
			n = stepText(key, cur.Steps[i])
		}
		add(fmt.Sprintf("Step %d", i+1), o, n)
		var oi, ni *api.StepImage
		if i < len(old.Steps) {
			oi = old.Steps[i].Image
		}
		if i < len(cur.Steps) {
			ni = cur.Steps[i].Image
		}
		addImage(fmt.Sprintf("Step %d · screenshot", i+1), oi, ni)
	}

	// With a data set, the change is the link. The rows of the data set are
	// not a part of the version.
	if old.DataSetID != nil || cur.DataSetID != nil {
		source := func(c api.CaseContent) string {
			if c.DataSetID != nil {
				return "Data set " + c.DataSetName
			}
			if len(c.Params) == 0 {
				return ""
			}
			return fmt.Sprintf("Own test data (%d %s)", len(c.Rows), plural(len(c.Rows), "row", "rows"))
		}
		if !sameID(old.DataSetID, cur.DataSetID) {
			add("Test data", source(old), source(cur))
		}
		return out
	}

	oldP, curP := map[string]api.Param{}, map[string]api.Param{}
	for _, p := range old.Params {
		oldP[p.Key] = p
	}
	for _, p := range cur.Params {
		curP[p.Key] = p
		if o, ok := oldP[p.Key]; ok {
			add("Parameter "+p.Key, paramText(o), paramText(p))
		} else {
			add("Parameter "+p.Key, "", paramText(p))
		}
	}
	for _, p := range old.Params {
		if _, ok := curP[p.Key]; !ok {
			add("Parameter "+p.Key, paramText(p), "")
		}
	}

	// Rows are matched by their key, so a row that moved is not a change.
	oldR := map[string]api.DataRow{}
	for _, row := range old.Rows {
		oldR[row.RowKey] = row
	}
	curKeys := map[string]bool{}
	for i, row := range cur.Rows {
		curKeys[row.RowKey] = true
		label := fmt.Sprintf("Row %d", i+1)
		if o, ok := oldR[row.RowKey]; ok {
			ot, nt := rowText(old.Params, o), rowText(cur.Params, row)
			if ot == nt && !sameValues(o.Values, row.Values) {
				// Only a secret value changed. Say so, but do not show it.
				out = append(out, api.FieldChange{Field: label, Old: ot, New: nt + " (secret value changed)"})
			} else {
				add(label, ot, nt)
			}
		} else {
			out = append(out, api.FieldChange{Field: "New " + strings.ToLower(label), New: rowText(cur.Params, row)})
		}
	}
	for i, row := range old.Rows {
		if !curKeys[row.RowKey] {
			out = append(out, api.FieldChange{Field: fmt.Sprintf("Removed row %d", i+1), Old: rowText(old.Params, row)})
		}
	}
	// A move of rows or of columns is a change: the table and the run follow
	// the order. A row shows as its number (its ID), a column as its key.
	oldOrder, curOrder := []string{}, []string{}
	for _, row := range old.Rows {
		oldOrder = append(oldOrder, row.RowKey)
	}
	for _, row := range cur.Rows {
		curOrder = append(curOrder, row.RowKey)
	}
	if o, n, moved := keptOrder(oldOrder, curOrder); moved {
		number := func(key string) string { return strconv.Itoa(oldR[key].Number) }
		out = append(out, api.FieldChange{Field: "Row order", Old: mapJoin(o, number), New: mapJoin(n, number)})
	}
	oldOrder, curOrder = []string{}, []string{}
	for _, p := range old.Params {
		oldOrder = append(oldOrder, p.Key)
	}
	for _, p := range cur.Params {
		curOrder = append(curOrder, p.Key)
	}
	if o, n, moved := keptOrder(oldOrder, curOrder); moved {
		same := func(k string) string { return k }
		out = append(out, api.FieldChange{Field: "Parameter order", Old: mapJoin(o, same), New: mapJoin(n, same)})
	}
	return out
}

// keptOrder gives the items that are in both lists, in the order of each
// list, and says if that order changed. A new or a removed item is no move.
func keptOrder(old, cur []string) (o, n []string, moved bool) {
	for _, x := range old {
		if slices.Contains(cur, x) {
			o = append(o, x)
		}
	}
	for _, x := range cur {
		if slices.Contains(old, x) {
			n = append(n, x)
		}
	}
	return o, n, !slices.Equal(o, n)
}

func mapJoin(list []string, f func(string) string) string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = f(x)
	}
	return strings.Join(out, ", ")
}

func sameID(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func sameValues(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// summarize makes the one-line text of a version from its changes.
func summarize(changes []api.FieldChange) string {
	groups := []string{}
	note := func(g string) {
		if !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	for _, ch := range changes {
		switch {
		case strings.HasPrefix(ch.Field, "Step "):
			note("steps")
		case strings.HasPrefix(ch.Field, "Parameter "):
			note("parameters")
		case strings.Contains(ch.Field, "ow "): // Row n, New row n, Removed row n
			note("test data")
		case strings.Contains(ch.Field, "efinition"): // Definition …, New definition, Removed definition
			note("definitions")
		default:
			note(strings.ToLower(ch.Field))
		}
	}
	if len(groups) == 0 {
		return "No changes"
	}
	return "Changed " + joinWords(groups)
}

func joinWords(w []string) string {
	if len(w) == 1 {
		return w[0]
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

func (s *Server) userNames(ctx context.Context) (func(*int64) string, map[int64]string, error) {
	rows, err := s.pool.Query(ctx, `select id, name from users`)
	if err != nil {
		return nil, nil, err
	}
	names := map[int64]string{}
	var id int64
	var name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[id] = name; return nil }); err != nil {
		return nil, nil, err
	}
	return func(id *int64) string {
		if id == nil {
			return ""
		}
		return names[*id]
	}, names, nil
}

func userRef(names map[int64]string, id *int64) *api.UserRef {
	if id == nil {
		return nil
	}
	if n, ok := names[*id]; ok {
		return &api.UserRef{ID: *id, Name: n}
	}
	return nil
}

// ---- Handlers --------------------------------------------------------------

func caseNumber(r *http.Request) int {
	n, _ := pathInt(r, "number")
	return int(n)
}

// cleanTags gives the tags in lower case, with letters, digits, ".", "_",
// "-" and ":" (area:checkout): "-" in place of each other sign (with a ":"
// next to it), no "-" or ":" at the start or end, each one time. An empty
// tag goes.
func cleanTags(in []string) []string {
	tags := []string{}
	for _, t := range in {
		t = strings.Trim(tagRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(t)), "-"), "-:")
		if t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	return tags
}

// listTags gives the tags of the cases and of the folders of cases.
func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		select v.tags from test_cases c join case_versions v on v.id = c.current_version_id
		where c.project_id = $1 and c.archived_at is null
		union all
		select tags from folders where project_id = $1 and kind = 'case'`, currentProject(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	lists, err := pgx.CollectRows(rows, pgx.RowTo[[]string])
	if err != nil {
		fail(w, r, err)
		return
	}
	// Each tag one time, in order. A tag is in lower case (tagRe), so the
	// byte order puts no upper case first, and it is the same on both
	// databases.
	out := []string{}
	for _, l := range lists {
		out = append(out, l...)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listCases(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	q := r.URL.Query()
	where := []string{"c.project_id = $1"}
	args := []any{p.ID}
	order := "c.number"
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if q.Get("archived") == "1" {
		where = append(where, "c.archived_at is not null")
	} else {
		where = append(where, "c.archived_at is null")
	}
	if scope := caseListScope(q.Get("folder"), arg); scope != "" {
		where = append(where, scope)
	}
	for _, f := range []struct{ name, col string }{
		{"priority", "v.priority"}, {"automation", "c.automation"},
		{"review_state", "c.review_state"}, {"sync_state", "c.sync_state"},
	} {
		if v := q.Get(f.name); v != "" {
			where = append(where, f.col+" = "+arg(v))
		}
	}
	if q.Get("sync_state") == "in_sync" {
		// A test whose check waits for the AI is not in sync yet.
		where = append(where, "("+compareCol+") <> 'waiting'")
	}
	if q.Get("flaky") == "1" {
		where = append(where, flakyCase)
	}
	if q.Get("quarantined") == "1" {
		where = append(where, "c.quarantined_at is not null")
	}
	if q.Get("ready") == "1" {
		// The manual cases that the AI rated as ready to automate.
		where = append(where, "c.automation = 'manual' and c.review_state = 'accepted' and "+rated+" and c.automation_rating = 'ready'")
	}
	// hasTag: the case has the tag, itself or through one of its folders.
	var tree *caseFolders
	hasTag := func(t string) (string, error) {
		if tree == nil {
			f, err := s.loadCaseFolders(r.Context(), p.ID)
			if err != nil {
				return "", err
			}
			tree = &f
		}
		cond := arg(t) + " = any(v.tags)"
		if ids := tree.withTags([]string{t}); len(ids) > 0 {
			cond = "(" + cond + " or c.folder_id = any(" + arg(ids) + "))"
		}
		return cond, nil
	}
	if v := q.Get("tag"); v != "" {
		cond, err := hasTag(v)
		if err != nil {
			fail(w, r, err)
			return
		}
		where = append(where, cond)
	}
	if q.Get("owner") == "none" {
		where = append(where, "v.owner_id is null")
	} else if v, err := strconv.ParseInt(q.Get("owner"), 10, 64); err == nil {
		where = append(where, "v.owner_id = "+arg(v))
	}
	// The search box can hold filters ("priority:high automated:no") and text.
	find := parseCaseSearch(q.Get("q"))
	if find.Priority != "" {
		where = append(where, "v.priority = "+arg(find.Priority))
	}
	if find.Automation != "" {
		where = append(where, "c.automation = "+arg(find.Automation))
	}
	if find.ReviewState != "" {
		where = append(where, "c.review_state = "+arg(find.ReviewState))
	}
	if find.SyncState != "" {
		where = append(where, "c.sync_state = "+arg(find.SyncState))
	}
	if find.Flaky {
		where = append(where, flakyCase)
	}
	if find.Quarantined {
		where = append(where, "c.quarantined_at is not null")
	}
	for _, t := range find.Tags {
		cond, err := hasTag(t)
		if err != nil {
			fail(w, r, err)
			return
		}
		where = append(where, cond)
	}
	switch find.Owner {
	case "":
	case "me":
		where = append(where, "v.owner_id = "+arg(currentUser(r).ID))
	case "none":
		where = append(where, "v.owner_id is null")
	default:
		where = append(where, "u.name ilike "+arg("%"+likeEscape(find.Owner)+"%"))
	}
	if text := find.Text; text != "" {
		var titleMatch string
		if fromMCP(r.Context()) == nil {
			titleMatch = "v.title ilike " + arg("%"+likeEscape(text)+"%")
		} else {
			// Over MCP a title has "[secret]" in place of each secret value
			// (scrubJSON), so the search reads that title: a tool must not
			// test a guess of a secret value.
			ids, err := s.casesTitled(r.Context(), p.ID, text)
			if err != nil {
				fail(w, r, err)
				return
			}
			titleMatch = "c.id = any(" + arg(ids) + ")"
		}
		if n, ok := caseNumberOf(text, p); ok {
			where = append(where, "(c.number = "+arg(n)+" or "+titleMatch+")")
		} else {
			where = append(where, titleMatch)
		}
	}
	if q.Get("sort") != "" || q.Get("dir") != "" {
		o, problem := caseListOrder(q.Get("sort"), q.Get("dir"))
		if problem != "" {
			writeError(w, http.StatusBadRequest, problem)
			return
		}
		order = o
	}
	limit, offset := 50, 0
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
		offset = n
	}
	from := ` from test_cases c join case_versions v on v.id = c.current_version_id
		left join users u on u.id = v.owner_id where ` + strings.Join(where, " and ")

	out := api.CaseList{Cases: []api.CaseSummary{}}
	if err := s.pool.QueryRow(r.Context(), `select count(*)`+from, args...).Scan(&out.Total); err != nil {
		fail(w, r, err)
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		select c.number, v.title, c.folder_id, v.priority, v.tags, c.automation, c.review_state, c.sync_state, `+compareCol+`,
		       c.untested_rows, u.id, u.name,
		       (select count(*) from case_version_steps s where s.version_id = v.id),
		       case when v.data_set_id is null then (select count(*) from case_version_rows x where x.version_id = v.id)
		            else (select jsonb_array_length(d.rows) from data_sets d where d.id = v.data_set_id) end,
		       v.created_at, c.quarantined_at is not null,
		       coalesce((select array_agg(st order by num) from (
		           select x.number as num, `+itemStatus+` as st from run_items i join runs x on x.id = i.run_id
		           where i.case_id = c.id order by x.number desc limit 5) last), '{}')`+from+` order by `+order+` limit `+arg(limit)+` offset `+arg(offset), args...)
	if err != nil {
		fail(w, r, err)
		return
	}
	out.Cases, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.CaseSummary, error) {
		var c api.CaseSummary
		var ownerID *int64
		var ownerName *string
		err := row.Scan(&c.Number, &c.Title, &c.FolderID, &c.Priority, &c.Tags, &c.Automation, &c.ReviewState,
			&c.SyncState, &c.CodeCompare, &c.UntestedRows, &ownerID, &ownerName, &c.StepCount, &c.RowCount, &c.UpdatedAt, &c.Quarantined, &c.LastRuns)
		if ownerID != nil {
			c.Owner = &api.UserRef{ID: *ownerID, Name: *ownerName}
		}
		return c, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// caseListScope gives the condition for the folder of the case list: a folder
// ID (the cases directly in that folder), "none" for the cases with no folder,
// or no condition for any other value ("all", empty).
func caseListScope(folder string, arg func(any) string) string {
	if folder == "none" {
		return "c.folder_id is null"
	}
	id, err := strconv.ParseInt(folder, 10, 64)
	if err != nil {
		return ""
	}
	return "c.folder_id = " + arg(id)
}

// caseListOrder gives the order of the case list for a column (sort) and a
// direction (dir), made of fixed text only. Empty sort is "id", empty dir is
// "asc". dir reverses the main key; the tie-break is always the number, so
// the pages are stable. The sort of status follows caseStatus (helpers.ts):
// the shown pill, AI draft first. Cases with no owner are last in both
// directions. problem is the message for an unknown sort or dir.
func caseListOrder(sort, dir string) (order, problem string) {
	var desc bool
	switch dir {
	case "", "asc":
	case "desc":
		desc = true
	default:
		return "", `Send dir "asc" or "desc".`
	}
	d := ""
	if desc {
		d = " desc"
	}
	switch sort {
	case "", "id":
		return "c.number" + d, ""
	case "title":
		return "lower(v.title)" + d + ", c.number", ""
	case "status":
		// The same order as caseStatus in web/src/lib/helpers.ts.
		return `case when c.review_state = 'draft' then 0 when c.sync_state = 'drifted' then 1
			when (` + compareCol + `) = 'waiting' then 2
			when c.automation = 'automated' and c.untested_rows > 0 then 3
			when c.automation = 'automated' and c.code_compare = 'same' then 4
			when c.automation = 'automated' then 5 else 6 end` + d + ", c.number", ""
	case "priority":
		return "case v.priority when 'high' then 0 when 'medium' then 1 else 2 end" + d + ", c.number", ""
	case "owner":
		return "case when u.id is null then 1 else 0 end, lower(u.name)" + d + ", c.number", ""
	}
	return "", `Send sort "id", "title", "status", "priority" or "owner".`
}

// casesTitled gives the cases of a project whose title holds text, in any
// letter case, after the secret values of the project are "[secret]".
func (s *Server) casesTitled(ctx context.Context, projectID int64, text string) ([]int64, error) {
	secrets, err := s.secretValues(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		select c.id, v.title from test_cases c join case_versions v on v.id = c.current_version_id
		where c.project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	find := strings.ToLower(text)
	ids := []int64{}
	var id int64
	var title string
	_, err = pgx.ForEachRow(rows, []any{&id, &title}, func() error {
		if strings.Contains(strings.ToLower(scrub(title, secrets)), find) {
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

// flakyCase is the SQL test for a flaky case (table alias c). A case is flaky
// when, in its last 10 runs, a Playwright test passed only after a retry, or
// the result changed between passed and failed 3 times or more.
const flakyCase = `(
	exists (select 1 from (select i.id from run_items i join runs x on x.id = i.run_id where i.case_id = c.id order by x.number desc limit 10) li
	        join run_results rr on rr.run_item_id = li.id where rr.flaky)
	or (select count(*) from (
	        select st, lag(st) over (order by num) as prev from (
	            select x.number as num, ` + itemStatus + ` as st from run_items i join runs x on x.id = i.run_id
	            where i.case_id = c.id order by x.number desc limit 10) last10
	        where st in ('passed', 'failed')) flips
	    where prev is not null and prev <> st) >= 3)`

// duplicateCase makes a copy of a case as a new case, with version 1.
func (s *Server) duplicateCase(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var number int
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		var vid int64
		// The copy goes into the folder of the case: that folder cannot be deleted in the meantime.
		if err := s.lockFolders(ctx, tx, p.ID); err != nil {
			return err
		}
		var folderID *int64
		err := tx.QueryRow(ctx, `select current_version_id, folder_id from test_cases where project_id = $1 and number = $2`,
			p.ID, caseNumber(r)).Scan(&vid, &folderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such test case.")
		}
		if err != nil {
			return err
		}
		content, err := loadContent(ctx, tx, vid)
		if err != nil {
			return err
		}
		content.Title = "Copy of " + content.Title
		for i := range content.Rows {
			content.Rows[i].RowKey = "" // the copy has its own rows
		}
		sharedIDs, err := cleanContent(ctx, tx, p.ID, &content, content.Preconditions)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			update projects set next_case_number = next_case_number + 1 where id = $1 returning next_case_number - 1`,
			p.ID).Scan(&number); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `insert into test_cases (project_id, number, folder_id, created_by) values ($1, $2, $3, $4) returning id`,
			p.ID, number, folderID, currentUser(r).ID).Scan(&id); err != nil {
			return err
		}
		return insertVersion(ctx, tx, id, 1, content, sharedIDs, userEdit(currentUser(r).ID, "Copied from "+caseKey(p.Key, caseNumber(r))))
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) caseCounts(w http.ResponseWriter, r *http.Request) {
	var out api.CaseCounts
	err := s.pool.QueryRow(r.Context(), `
		select count(*) filter (where review_state = 'draft'), count(*) filter (where sync_state = 'drifted'),
		       count(*) filter (where automation = 'manual' and review_state = 'accepted'),
		       count(*) filter (where `+flakyCase+`)
		from test_cases c where project_id = $1 and archived_at is null`, currentProject(r).ID).Scan(&out.Drafts, &out.Drifted, &out.Manual, &out.Flaky)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// readCase loads a case with its current version, ready for the screen.
func (s *Server) readCase(ctx context.Context, p api.Project, number int, viewer *api.User) (api.Case, error) {
	c := api.Case{Number: number, ProjectKey: p.Key}
	var vid int64
	var ownerName *string
	err := s.pool.QueryRow(ctx, `
		select c.folder_id, c.automation, c.review_state, c.sync_state, `+compareCol+`, c.code_file, c.code_line, c.untested_rows,
		       c.archived_at is not null, v.id, v.version, v.created_at, u.name,
		       (select count(*) from case_versions x where x.case_id = c.id), c.quarantined_at is not null
		from test_cases c join case_versions v on v.id = c.current_version_id
		left join users u on u.id = v.owner_id
		where c.project_id = $1 and c.number = $2`, p.ID, number).Scan(
		&c.FolderID, &c.Automation, &c.ReviewState, &c.SyncState, &c.CodeCompare, &c.CodeFile, &c.CodeLine, &c.UntestedRows,
		&c.Archived, &vid, &c.Version, &c.UpdatedAt, &ownerName, &c.Versions, &c.Quarantined)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errStatus(http.StatusNotFound, "No such test case.")
	}
	if err != nil {
		return c, err
	}
	if c.CaseContent, err = loadContent(ctx, s.pool, vid); err != nil {
		return c, err
	}
	if c.OwnerID != nil && ownerName != nil {
		c.Owner = &api.UserRef{ID: *c.OwnerID, Name: *ownerName}
	}
	if err := attachShared(ctx, s.pool, p.ID, c.Steps); err != nil {
		return c, err
	}
	if err := attachSharedPreconds(ctx, s.pool, p.ID, c.Preconditions); err != nil {
		return c, err
	}
	if c.FolderPreconditions, err = loadFolderPreconds(ctx, s.pool, p.ID, c.FolderID, true); err != nil {
		return c, err
	}
	if c.FolderTags, err = loadFolderTags(ctx, s.pool, c.FolderID, c.Tags); err != nil {
		return c, err
	}
	if hideSecrets(ctx, viewer.Role) {
		maskSecrets(&c.CaseContent)
		mask := func(steps []api.Step) {
			for _, st := range steps {
				if st.Shared != nil {
					maskSharedParams(st.Shared.Params)
				}
			}
		}
		mask(c.Steps)
		for _, pre := range c.Preconditions {
			mask(pre.Steps)
		}
		for _, pre := range c.FolderPreconditions {
			mask(pre.Steps)
		}
	}
	return c, nil
}

func (s *Server) getCase(w http.ResponseWriter, r *http.Request) {
	c, err := s.readCase(r.Context(), currentProject(r), caseNumber(r), currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) createCase(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.CaseCreate
	if !readJSON(w, r, &in) {
		return
	}
	var number int
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if in.FolderID != nil {
			// The folder cannot be deleted while the case goes into it.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		if err := folderInProject(ctx, tx, p.ID, api.FolderCase, in.FolderID); err != nil {
			return err
		}
		if err := keepSecrets(&in.CaseContent, api.CaseContent{}); err != nil {
			return err // a new case has no stored value to keep
		}
		sharedIDs, err := cleanContent(ctx, tx, p.ID, &in.CaseContent, nil)
		if err != nil {
			return err
		}
		if err := s.checkNewOwner(ctx, tx, p.ID, in.OwnerID, nil); err != nil {
			return err
		}
		// The update locks the project row, so two cases never get one number.
		if err := tx.QueryRow(ctx, `
			update projects set next_case_number = next_case_number + 1 where id = $1
			returning next_case_number - 1`, p.ID).Scan(&number); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `
			insert into test_cases (project_id, number, folder_id, created_by) values ($1, $2, $3, $4) returning id`,
			p.ID, number, in.FolderID, currentUser(r).ID).Scan(&id); err != nil {
			return err
		}
		return insertVersion(ctx, tx, id, 1, in.CaseContent, sharedIDs, userEdit(currentUser(r).ID, "Created the case"))
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// lockCase locks the case row and gives its ID, the current version number and
// the ID of the current version row.
func lockCase(ctx context.Context, tx pgx.Tx, projectID int64, number int) (id int64, version int, vid int64, err error) {
	err = tx.QueryRow(ctx, `
		select c.id, v.version, v.id from test_cases c join case_versions v on v.id = c.current_version_id
		where c.project_id = $1 and c.number = $2 for update of c`, projectID, number).Scan(&id, &version, &vid)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errStatus(http.StatusNotFound, "No such test case.")
	}
	return
}

// keepSecrets puts the stored secret values back where the mask came back. A
// viewer and the MCP server never get the real values, so the mask can come
// back. A mask with no stored value to keep is refused: the row is new, or the
// parameter is new or has a new name. Without this, the save would empty the
// value with no word, and a data set has no versions to get it back.
func keepSecrets(c *api.CaseContent, old api.CaseContent) error {
	if c.DataSetID != nil {
		return nil // the save keeps the rows of the data set, not these
	}
	wasSecret := map[string]bool{}
	for _, p := range old.Params {
		wasSecret[p.Key] = p.Type == api.ParamSecret
	}
	oldRows := map[string]api.DataRow{}
	for _, row := range old.Rows {
		oldRows[row.RowKey] = row
	}
	for _, p := range c.Params {
		if p.Type != api.ParamSecret {
			continue
		}
		for i, row := range c.Rows {
			if row.Values[p.Key] != secretMask {
				continue
			}
			prev, ok := oldRows[row.RowKey]
			if !ok || row.RowKey == "" || !wasSecret[p.Key] || prev.Values[p.Key] == "" {
				return errField("rows", fmt.Sprintf(
					"Row %d has %q for the secret parameter %q, but there is no stored value to keep: the row or the parameter is new, or the parameter has a new name. Type the value, or leave it empty.",
					i+1, secretMask, p.Key))
			}
			row.Values[p.Key] = prev.Values[p.Key]
		}
	}
	return nil
}

// keepSharedSecrets is keepSecrets for the defaults of the parameters of a
// shared step.
func keepSharedSecrets(params []api.SharedParam, old []api.SharedParam) error {
	for i, p := range params {
		if p.Type != api.ParamSecret || p.Default != secretMask {
			continue
		}
		j := slices.IndexFunc(old, func(o api.SharedParam) bool { return o.Key == p.Key })
		if j < 0 || old[j].Type != api.ParamSecret || old[j].Default == "" {
			return errField("params", fmt.Sprintf(
				"The secret parameter %q has the default %q, but there is no stored value to keep: the parameter is new or has a new name. Type the value, or leave it empty.",
				p.Key, secretMask))
		}
		params[i].Default = old[j].Default
	}
	return nil
}

// dropRetypedSecrets empties the values of a parameter that was a secret and is
// a text or a list now. Without this, a change of the type shows the old
// secret values to viewers, in the case and in its history.
func dropRetypedSecrets(c *api.CaseContent, old api.CaseContent) {
	wasSecret := map[string]bool{}
	for _, p := range old.Params {
		wasSecret[p.Key] = p.Type == api.ParamSecret
	}
	oldRows := map[string]api.DataRow{}
	for _, row := range old.Rows {
		oldRows[row.RowKey] = row
	}
	for _, p := range c.Params {
		if p.Type == api.ParamSecret || !wasSecret[p.Key] {
			continue
		}
		for _, row := range c.Rows {
			// A value that the person typed after the change of the type stays.
			prev, ok := oldRows[row.RowKey]
			if (ok && row.Values[p.Key] == prev.Values[p.Key]) || row.Values[p.Key] == secretMask {
				delete(row.Values, p.Key)
			}
		}
	}
}

func (s *Server) saveCase(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.CaseSave
	if !readJSON(w, r, &in) {
		return
	}
	nameOf, _, err := s.userNames(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	err = s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, version, vid, err := lockCase(ctx, tx, p.ID, number)
		if err != nil {
			return err
		}
		if in.BaseVersion != version {
			return errStatus(http.StatusConflict, fmt.Sprintf(
				"This case has a newer version (v%d). Reload the case, then make your change again.", version))
		}
		old, err := loadContent(ctx, tx, vid)
		if err != nil {
			return err
		}
		if err := s.mcpUnscrub(ctx, p.ID, &in.CaseContent, func(secrets []string) { unscrubCase(&in.CaseContent, old, secrets) }); err != nil {
			return err
		}
		if fromMCP(ctx) != nil {
			// An outside AI tool does not handle pictures: a step that keeps
			// its action keeps its screenshot.
			in.Steps = keepImages(old.Steps, in.Steps)
			in.Preconditions = keepPrecondImages(old.Preconditions, in.Preconditions)
		}
		if err := keepSecrets(&in.CaseContent, old); err != nil {
			return err
		}
		dropRetypedSecrets(&in.CaseContent, old)
		if in.Definitions == nil {
			in.Definitions = old.Definitions // no list keeps the definitions
		}
		sharedIDs, err := cleanContent(ctx, tx, p.ID, &in.CaseContent, old.Preconditions)
		if err != nil {
			return err
		}
		if err := s.checkNewOwner(ctx, tx, p.ID, in.OwnerID, old.OwnerID); err != nil {
			return err
		}
		changes := diffContent(p.Key, old, in.CaseContent, nameOf)
		if len(changes) == 0 {
			return nil // nothing changed: do not make an empty version
		}
		// After the changes: the history names what the person changed.
		if err := keepOwnMentions(ctx, tx, id, old, &in.CaseContent); err != nil {
			return err
		}
		if err := insertVersion(ctx, tx, id, version+1, in.CaseContent, sharedIDs, userEdit(currentUser(r).ID, summarize(changes))); err != nil {
			return err
		}
		return supersede(ctx, tx, p.ID, number, 0)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) moveCase(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.CaseMove
	if !readJSON(w, r, &in) {
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if in.FolderID != nil {
			// The folder cannot be deleted while the case goes into it.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		return moveCaseTx(ctx, tx, p.ID, number, in, currentUser(r).ID)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// moveCaseTx changes the folder or the archive state of one case.
func moveCaseTx(ctx context.Context, tx pgx.Tx, projectID int64, number int, in api.CaseMove, user int64) error {
	id, _, _, err := lockCase(ctx, tx, projectID, number)
	if err != nil {
		return err
	}
	if in.NoFolder || in.FolderID != nil {
		if err := folderInProject(ctx, tx, projectID, api.FolderCase, in.FolderID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update test_cases set folder_id = $2 where id = $1`, id, in.FolderID); err != nil {
			return err
		}
		// Another folder gives other preconditions: compare the test again.
		if err := recheckCode(ctx, tx, id); err != nil {
			return err
		}
	}
	if in.Archived != nil {
		if !*in.Archived {
			if err := acceptRestoredDraft(ctx, tx, projectID, id, number, user); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			update test_cases set archived_at = case when $2 then coalesce(archived_at, now()) else null end
			where id = $1`, id, *in.Archived); err != nil {
			return err
		}
		// No person answers a warning about the test of an archived case, so
		// it leaves the AI inbox. A restore checks the test again, and the
		// warning comes back when the test still does not follow the case.
		if *in.Archived {
			if err := dropCaseReviews(ctx, tx, projectID, number, "the case is archived"); err != nil {
				return err
			}
		} else if err := recheckCode(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// bulkCases makes one change to many cases of the case list. All cases change
// or none. A change to a field of the case (priority, owner, tags) makes a new
// version of each case that it changes, as a save in the editor does.
func (s *Server) bulkCases(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.CaseBulk
	if !readJSON(w, r, &in) {
		return
	}
	numbers := slices.Clone(in.Numbers)
	slices.Sort(numbers) // one lock order for all requests: no deadlock
	numbers = slices.Compact(numbers)
	if len(numbers) == 0 {
		respondErr(w, r, errField("numbers", "Select one case or more."))
		return
	}
	if len(numbers) > 200 {
		respondErr(w, r, errField("numbers", "Select 200 cases or less."))
		return
	}
	move := api.CaseMove{FolderID: in.FolderID, NoFolder: in.NoFolder, Archived: in.Archived}
	moves := move.NoFolder || move.FolderID != nil || move.Archived != nil
	edits := in.Priority != "" || in.OwnerID != nil || in.NoOwner || len(in.AddTags) > 0 || len(in.RemoveTags) > 0
	if !moves && !edits {
		respondErr(w, r, errStatus(http.StatusBadRequest, "Choose what to change."))
		return
	}
	nameOf, _, err := s.userNames(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	remove := []string{}
	for _, t := range in.RemoveTags {
		remove = append(remove, strings.ToLower(strings.TrimSpace(t)))
	}
	user := currentUser(r).ID
	out := api.CaseBulkResult{}
	err = s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if move.FolderID != nil {
			// The folder cannot be deleted while the cases go into it.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		for _, number := range numbers {
			if moves {
				if err := moveCaseTx(ctx, tx, p.ID, number, move, user); err != nil {
					return err
				}
			}
			if !edits {
				continue
			}
			id, version, vid, err := lockCase(ctx, tx, p.ID, number)
			if err != nil {
				return err
			}
			old, err := loadContent(ctx, tx, vid)
			if err != nil {
				return err
			}
			cur, err := loadContent(ctx, tx, vid)
			if err != nil {
				return err
			}
			if in.Priority != "" {
				cur.Priority = in.Priority
			}
			if in.NoOwner {
				cur.OwnerID = nil
			} else if in.OwnerID != nil {
				cur.OwnerID = in.OwnerID
			}
			cur.Tags = slices.DeleteFunc(cur.Tags, func(t string) bool { return slices.Contains(remove, t) })
			cur.Tags = append(cur.Tags, in.AddTags...)
			sharedIDs, err := cleanContent(ctx, tx, p.ID, &cur, cur.Preconditions)
			if err != nil {
				return err
			}
			if err := s.checkNewOwner(ctx, tx, p.ID, cur.OwnerID, old.OwnerID); err != nil {
				return err
			}
			changes := diffContent(p.Key, old, cur, nameOf)
			if len(changes) == 0 {
				continue // this case has the values already: no empty version
			}
			if err := insertVersion(ctx, tx, id, version+1, cur, sharedIDs, userEdit(user, summarize(changes))); err != nil {
				return err
			}
			if err := supersede(ctx, tx, p.ID, number, 0); err != nil {
				return err
			}
			out.Versions++
		}
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	out.Cases = len(numbers)
	writeJSON(w, http.StatusOK, out)
}

// acceptRestoredDraft makes a normal case of an AI draft that a person takes
// out of the archive. A reject of a draft archives it, and no proposal is
// left to accept: without this the case stays a draft, and no run takes it.
// The person who restores it accepts it. A draft whose proposal still waits
// in the AI inbox stays a draft.
func acceptRestoredDraft(ctx context.Context, tx pgx.Tx, projectID, caseID int64, number int, user int64) error {
	tag, err := tx.Exec(ctx, `
		update test_cases set review_state = 'accepted'
		where id = $1 and archived_at is not null and review_state = 'draft'
		  and not exists (select 1 from ai_suggestions g where g.project_id = $2 and g.status = 'pending'
		                  and g.payload->>'type' = 'case' and (g.payload->>'case_number')::int = $3)`,
		caseID, projectID, number)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, `
		update case_versions set acceptance = 'accepted', accepted_by = $2 where case_id = $1 and acceptance = 'pending'`,
		caseID, user); err != nil {
		return err
	}
	// A draft from a GitHub issue gets the link to its issue, as in an
	// accept. The rejected proposal holds the issue.
	var old sugPayload
	err = tx.QueryRow(ctx, `
		select payload from ai_suggestions where project_id = $1 and payload->>'type' = 'case'
		  and (payload->>'case_number')::int = $2 order by id desc limit 1`, projectID, number).Scan(&old)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if is := old.Issue; is != nil {
		if _, err := tx.Exec(ctx, `
			insert into case_issues (case_id, repo, number, title, state, url) values ($1, $2, $3, $4, 'open', $5)
			on conflict do nothing`, caseID, is.Repo, is.Number, is.Title, is.URL); err != nil {
			return err
		}
	}
	var key string
	if err := tx.QueryRow(ctx, `select key from projects where id = $1`, projectID).Scan(&key); err != nil {
		return err
	}
	logActivity(ctx, tx, &projectID, &user, fmt.Sprintf("Accepted the AI draft %s: took it out of the archive", caseKey(key, number)))
	return nil
}

func (s *Server) listCaseVersions(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	nameOf, names, err := s.userNames(ctx)
	if err != nil {
		fail(w, r, err)
		return
	}
	rows, err := s.pool.Query(ctx, `
		select v.id, v.version, v.id = c.current_version_id, v.author_kind, v.author_id, v.source, v.acceptance,
		       v.accepted_by, v.summary, v.why, v.restored_from, v.undo_until, v.created_at
		from test_cases c join case_versions v on v.case_id = c.id
		where c.project_id = $1 and c.number = $2 order by v.version`, p.ID, caseNumber(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	type item struct {
		id                   int64
		authorID, acceptedBy *int64
		v                    api.Version
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (item, error) {
		var it item
		err := row.Scan(&it.id, &it.v.Version, &it.v.Current, &it.v.AuthorKind, &it.authorID, &it.v.Source,
			&it.v.Acceptance, &it.acceptedBy, &it.v.Summary, &it.v.Why, &it.v.RestoredFrom, &it.v.UndoUntil, &it.v.CreatedAt)
		return it, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	if len(items) == 0 {
		writeError(w, http.StatusNotFound, "No such test case.")
		return
	}
	out := make([]api.Version, 0, len(items))
	var prev api.CaseContent
	for i, it := range items {
		content, err := loadContent(ctx, s.pool, it.id)
		if err != nil {
			fail(w, r, err)
			return
		}
		it.v.Author = userRef(names, it.authorID)
		it.v.AcceptedBy = userRef(names, it.acceptedBy)
		it.v.Changes = []api.FieldChange{}
		if i > 0 {
			it.v.Changes = diffContent(p.Key, prev, content, nameOf)
		}
		prev = content
		out = append(out, it.v)
	}
	slices.Reverse(out) // newest first
	writeJSON(w, http.StatusOK, out)
}

// restoreCase adds a new version with the content of an old one. No version
// is removed.
func (s *Server) restoreCase(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.RestoreRequest
	if !readJSON(w, r, &in) {
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, version, _, err := lockCase(ctx, tx, p.ID, number)
		if err != nil {
			return err
		}
		if in.Version == version {
			return errStatus(http.StatusConflict, "This version is the current one.")
		}
		var vid int64
		err = tx.QueryRow(ctx, `select id from case_versions where case_id = $1 and version = $2`, id, in.Version).Scan(&vid)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such version.")
		}
		if err != nil {
			return err
		}
		content, err := loadContent(ctx, tx, vid)
		if err != nil {
			return err
		}
		// A shared step that was archived later cannot come back in a case.
		// The preconditions of an old version were stored, so their limits
		// do not count.
		sharedIDs, err := cleanContent(ctx, tx, p.ID, &content, content.Preconditions)
		if err != nil {
			return err
		}
		m := userEdit(currentUser(r).ID, fmt.Sprintf("Restored version %d", in.Version))
		m.Source, m.RestoredFrom = "restore", &in.Version
		if err := insertVersion(ctx, tx, id, version+1, content, sharedIDs, m); err != nil {
			return err
		}
		return supersede(ctx, tx, p.ID, number, 0)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}
