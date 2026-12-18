package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// A definition is a named description of an object that the tests need, for
// example a product with its prices. A text mentions one with [[name]]: the
// steps and preconditions of a case, the setup steps, the data rows, the
// lines of a shared step, the rows of a data set and the preconditions of a
// folder. A definition belongs to the project, to a folder of cases (for each
// case in it and in the folders inside it) or to one case.
//
// The text keeps the name. definition_mentions links each text to the IDs of
// the definitions that it mentions, at each save. So:
//   - a rename of a definition of the project or of a folder writes the new
//     name in each text that is linked to it (renameMentions);
//   - a run shows each mention with the definition of its link;
//   - a definition that a text mentions now cannot be deleted.
//
// A save finds the definition of each mention by its name, from the place of
// the text: the case, then its folders (the nearest first), then the project.
// So a definition of a case with the name of a definition of the project
// takes its place in that case. A former name of a definition still finds it,
// and the save writes the current name.
//
// A definition can have a category. Its name in a text (its label) is then
// "Category: name": [[Product: Simple product]]. A stored mention that is
// linked always has the label, so a change of the category is a rename of the
// label. The name alone finds the definition too, and the save writes the
// label. Two definitions with one name and other categories have other labels,
// so the nearer one does not take the place of the farther one.

const (
	maxDefName     = 120
	maxDefCategory = 40
	maxDefText     = 10000
	maxCaseDefs    = 50
	defNameProblem = "Use 120 characters or less, with no [ or ] and no line break."
	defCatProblem  = "Use 40 characters or less, with no [, ] or : and no line break."
)

// mentionRe finds the mentions in a text: [[name]].
var mentionRe = regexp.MustCompile(`\[\[([^\[\]\n]{1,300})\]\]`)

// splitMention splits the text of a mention into the name of a definition and
// a path into the JSON of its text: "Order.items.0.price" is the definition
// "Order" and the path ".items.0.price". has says if a definition has the
// name. The whole text as a name comes first, so a name with a dot ("v2.0
// plan") still finds its definition. Else the longest name before a dot. The
// path stays as it is written: JSON keys are case-sensitive. ok is false when
// no part of the text is a name.
func splitMention(text string, has func(name string) bool) (name, path string, ok bool) {
	if has(text) {
		return text, "", true
	}
	for i := strings.LastIndexByte(text, '.'); i > 0; i = strings.LastIndexByte(text[:i], '.') {
		if has(text[:i]) {
			return text[:i], text[i:], true
		}
	}
	return "", "", false
}

// defKey is the form of a name that two names are compared in: any letter
// case, and each run of spaces as one space.
func defKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// cleanDefName trims a name and checks it.
func cleanDefName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", errField("name", "Enter a name.")
	}
	if len([]rune(name)) > maxDefName || strings.ContainsAny(name, "[]") {
		return "", errField("name", defNameProblem)
	}
	return name, nil
}

// cleanDefCategory trims a category and checks it. A colon ends the category in
// a label, so a category has none.
func cleanDefCategory(category string) (string, error) {
	category = strings.Join(strings.Fields(category), " ")
	if len([]rune(category)) > maxDefCategory || strings.ContainsAny(category, "[]:") {
		return "", errField("category", defCatProblem)
	}
	return category, nil
}

// defLabel is the name of a definition in a text: "Category: name", or the
// name alone when it has no category.
func defLabel(category, name string) string {
	if category == "" {
		return name
	}
	return category + ": " + name
}

// cleanDefText trims the text of a definition and checks it. The text keeps
// its line breaks and the spaces at the start of each line.
func cleanDefText(text string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	text = strings.Trim(strings.Join(lines, "\n"), "\n")
	if len([]rune(text)) > maxDefText {
		return "", errField("text", fmt.Sprintf("Use %d characters or less.", maxDefText))
	}
	return text, nil
}

// folderKey is the ID of a folder that people see: CHK-F12.
func folderKey(key string, id int64) string {
	return key + "-F" + strconv.FormatInt(id, 10)
}

// ---- The names that a text can mention ---------------------------------------

// defRef is a definition and its label.
type defRef struct {
	id    int64
	label string
}

// mentionScope holds the definitions that a text can mention: the nearest
// first. A text finds the first definition with that label; else the first one
// with that name alone (byName holds the ones with a category); else, for a
// former label or name (old), the definition that had it.
//
// The label comes first in all places: a linked text has the label, so its next
// save finds the same definition, also when a nearer one has the name alone.
type mentionScope struct {
	byKey  map[string]defRef
	byName map[string]defRef
	old    map[string]defRef
	ids    []int64
	// only: link changes only these texts. nil: each text.
	only map[string]bool
}

func newScope() *mentionScope {
	return &mentionScope{byKey: map[string]defRef{}, byName: map[string]defRef{}, old: map[string]defRef{}}
}

func addFirst(to map[string]defRef, key string, d defRef) {
	if _, ok := to[defKey(key)]; !ok {
		to[defKey(key)] = d
	}
}

func (m *mentionScope) add(id int64, category, name string) {
	d := defRef{id, defLabel(category, name)}
	addFirst(m.byKey, d.label, d)
	// A nearer definition can have this label: then the name alone must not find this one, because the next save of
	// the label would find the nearer one.
	if category != "" && m.byKey[defKey(d.label)].id == id {
		addFirst(m.byName, name, d)
	}
	m.ids = append(m.ids, id)
}

func (m *mentionScope) addOld(id int64, category, name string) {
	d := defRef{id, defLabel(category, name)}
	addFirst(m.old, d.label, d)
	if category != "" {
		addFirst(m.old, name, d)
	}
}

func (m *mentionScope) find(text string) (defRef, bool) {
	k := defKey(text)
	if d, ok := m.byKey[k]; ok {
		return d, true
	}
	if d, ok := m.byName[k]; ok {
		return d, true
	}
	if d, ok := m.old[k]; ok {
		// The current label of that definition. A nearer definition can have that label: then the old one is not found.
		for _, cur := range m.byKey {
			if cur.id == d.id {
				return cur, true
			}
		}
	}
	return defRef{}, false
}

// link writes the current label in each mention of *text that the scope knows,
// and adds the ID of each one to ids. A mention that it does not know stays.
func (m *mentionScope) link(text *string, ids map[int64]bool) {
	if !strings.Contains(*text, "[[") || (m.only != nil && !m.only[*text]) {
		return
	}
	// The labels first, then the names alone, then the former ones: each with a path too.
	tiers := []func(string) bool{
		func(n string) bool { _, ok := m.byKey[defKey(n)]; return ok },
		func(n string) bool { _, ok := m.byName[defKey(n)]; return ok },
		func(n string) bool { _, ok := m.find(n); return ok },
	}
	*text = mentionRe.ReplaceAllStringFunc(*text, func(s string) string {
		for _, has := range tiers {
			if name, path, ok := splitMention(s[2:len(s)-2], has); ok {
				d, _ := m.find(name)
				ids[d.id] = true
				return "[[" + d.label + path + "]]"
			}
		}
		return s
	})
}

func (m *mentionScope) linkSteps(steps []api.Step, ids map[int64]bool) {
	for i := range steps {
		if steps[i].Kind == api.StepShared {
			continue // the shared step has its own links
		}
		m.link(&steps[i].Action, ids)
		m.link(&steps[i].Expected, ids)
	}
}

func (m *mentionScope) linkPreconds(list []api.Precondition, ids map[int64]bool) {
	for i := range list {
		if !list[i].SharedStep {
			m.link(&list[i].Text, ids)
		}
		m.linkSteps(list[i].Steps, ids)
	}
}

func (m *mentionScope) linkRows(rows []api.DataRow, ids map[int64]bool) {
	for _, row := range rows {
		for k, v := range row.Values {
			m.link(&v, ids)
			row.Values[k] = v
		}
	}
}

func (m *mentionScope) linkLines(lines []api.SharedLine, ids map[int64]bool) {
	for i := range lines {
		m.link(&lines[i].Action, ids)
		m.link(&lines[i].Expected, ids)
	}
}

// linkDefaults links the default values of the parameters of a shared step:
// a run shows them as mentions, as the lines.
func (m *mentionScope) linkDefaults(params []api.SharedParam, ids map[int64]bool) {
	for i := range params {
		m.link(&params[i].Default, ids)
	}
}

// addProject adds the definitions of the project.
func (m *mentionScope) addProject(ctx context.Context, q querier, projectID int64) error {
	return m.addRows(ctx, q, `select id, category, name from definitions where project_id = $1 and folder_id is null and case_id is null order by id`, projectID)
}

// addFolders adds the definitions of the folder and of the folders above it,
// the nearest first.
func (m *mentionScope) addFolders(ctx context.Context, q querier, folderID *int64) error {
	path, err := folderPath(ctx, q, folderID)
	if err != nil {
		return err
	}
	for i := len(path) - 1; i >= 0; i-- {
		if err := m.addRows(ctx, q, `select id, category, name from definitions where folder_id = $1 order by id`, path[i].ID); err != nil {
			return err
		}
	}
	return nil
}

func (m *mentionScope) addRows(ctx context.Context, q querier, sql string, arg any) error {
	rows, err := q.Query(ctx, sql, arg)
	if err != nil {
		return err
	}
	var id int64
	var category, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &category, &name}, func() error {
		m.add(id, category, name)
		return nil
	})
	return err
}

// addOldNames adds the former names and categories of the definitions of the scope, from
// their changes and from the earlier versions of the case (caseID, 0 for none).
func (m *mentionScope) addOldNames(ctx context.Context, q querier, caseID int64) error {
	if len(m.ids) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `select definition_id, category, name from definition_changes where definition_id = any($1) order by id desc`, m.ids)
	if err != nil {
		return err
	}
	var id int64
	var category, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &category, &name}, func() error {
		m.addOld(id, category, name)
		return nil
	}); err != nil {
		return err
	}
	if caseID == 0 {
		return nil
	}
	rows, err = q.Query(ctx, `select d.definition_id, d.category, d.name from case_version_defs d join case_versions v on v.id = d.version_id
		where v.case_id = $1 order by v.version desc`, caseID)
	if err != nil {
		return err
	}
	_, err = pgx.ForEachRow(rows, []any{&id, &category, &name}, func() error {
		m.addOld(id, category, name)
		return nil
	})
	return err
}

// projectScope is the scope of a shared step and of a data set: the
// definitions of the project.
func projectScope(ctx context.Context, q querier, projectID int64) (*mentionScope, error) {
	m := newScope()
	if err := m.addProject(ctx, q, projectID); err != nil {
		return nil, err
	}
	return m, m.addOldNames(ctx, q, 0)
}

// folderScope is the scope of the preconditions of a folder.
func folderScope(ctx context.Context, q querier, projectID int64, folderID *int64) (*mentionScope, error) {
	m := newScope()
	if err := m.addFolders(ctx, q, folderID); err != nil {
		return nil, err
	}
	if err := m.addProject(ctx, q, projectID); err != nil {
		return nil, err
	}
	return m, m.addOldNames(ctx, q, 0)
}

// caseScope is the scope of a case: its own definitions (defs, with their
// IDs), then the ones of its folders and of the project.
func caseScope(ctx context.Context, q querier, caseID int64, defs []api.Definition) (*mentionScope, error) {
	var projectID int64
	var folderID *int64
	if err := q.QueryRow(ctx, `select project_id, folder_id from test_cases where id = $1`, caseID).Scan(&projectID, &folderID); err != nil {
		return nil, err
	}
	m := newScope()
	for _, d := range defs {
		m.add(d.ID, d.Category, d.Name)
	}
	if err := m.addFolders(ctx, q, folderID); err != nil {
		return nil, err
	}
	if err := m.addProject(ctx, q, projectID); err != nil {
		return nil, err
	}
	return m, m.addOldNames(ctx, q, caseID)
}

// The owners of a text that mentions definitions: the columns of definition_mentions.
const (
	ownerCaseVersion = "case_version_id"
	ownerFolder      = "folder_id"
	ownerShared      = "shared_version_id"
	ownerDataSet     = "data_set_id"
)

// saveMentions replaces the links of one owner.
func saveMentions(ctx context.Context, q dbtx, owner string, ownerID int64, ids map[int64]bool) error {
	if _, err := q.Exec(ctx, `delete from definition_mentions where `+owner+` = $1`, ownerID); err != nil {
		return err
	}
	list := make([]int64, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	slices.Sort(list)
	for _, id := range list {
		if _, err := q.Exec(ctx, `insert into definition_mentions (definition_id, `+owner+`) values ($1, $2)`, id, ownerID); err != nil {
			return err
		}
	}
	return nil
}

// ---- The definitions of a case ----------------------------------------------

// cleanCaseDefs trims the definitions of a case and checks them.
func cleanCaseDefs(in []api.Definition) ([]api.Definition, error) {
	out := []api.Definition{}
	seen := map[string]bool{}
	// A second definition with the ID of one before it is a new definition:
	// else both would write the same row, and one text would be lost.
	seenID := map[int64]bool{}
	for i, d := range in {
		if strings.TrimSpace(d.Name) == "" && strings.TrimSpace(d.Text) == "" {
			continue
		}
		name, err := cleanDefName(d.Name)
		if err != nil {
			var he *httpError
			if errors.As(err, &he) {
				return nil, errField("definitions", fmt.Sprintf("Definition %d: %s", i+1, he.msg))
			}
			return nil, err
		}
		category, err := cleanDefCategory(d.Category)
		if err != nil {
			return nil, errField("definitions", fmt.Sprintf("Definition %q, category: %s", name, defCatProblem))
		}
		// One name once, and one label once: "A: B" is also the label of "B" in the category "A".
		if seen[defKey(name)] || seen[defKey(defLabel(category, name))] {
			return nil, errField("definitions", fmt.Sprintf("The case has two definitions with the name %q. Give each one its own name.", name))
		}
		seen[defKey(name)], seen[defKey(defLabel(category, name))] = true, true
		text, err := cleanDefText(d.Text)
		if err != nil {
			return nil, errField("definitions", fmt.Sprintf("Definition %q: use %d characters or less.", name, maxDefText))
		}
		if seenID[d.ID] {
			d.ID = 0
		}
		seenID[d.ID] = true
		out = append(out, api.Definition{ID: d.ID, Name: name, Category: category, Text: text})
	}
	if len(out) > maxCaseDefs {
		return nil, errField("definitions", fmt.Sprintf("Use %d definitions or less in a case.", maxCaseDefs))
	}
	return out, nil
}

// saveCaseDefs stores the definitions of a new version of a case. A
// definition keeps its ID when the ID is one of this case; any other one gets
// a new ID (a new definition, or the copy of a case).
func saveCaseDefs(ctx context.Context, tx pgx.Tx, caseID, versionID int64, defs []api.Definition) ([]api.Definition, error) {
	var projectID int64
	if err := tx.QueryRow(ctx, `select project_id from test_cases where id = $1`, caseID).Scan(&projectID); err != nil {
		return nil, err
	}
	out := make([]api.Definition, len(defs))
	for i, d := range defs {
		var mine bool
		if d.ID != 0 {
			if err := tx.QueryRow(ctx, `select exists(select 1 from definitions where id = $1 and case_id = $2)`, d.ID, caseID).Scan(&mine); err != nil {
				return nil, err
			}
		}
		if mine {
			if _, err := tx.Exec(ctx, `update definitions set name = $2, body = $3, category = $4, updated_at = now()
				where id = $1 and (name <> $2 or body <> $3 or category <> $4)`, d.ID, d.Name, d.Text, d.Category); err != nil {
				return nil, err
			}
		} else if err := tx.QueryRow(ctx, `insert into definitions (project_id, case_id, name, body, category) values ($1, $2, $3, $4, $5) returning id`,
			projectID, caseID, d.Name, d.Text, d.Category).Scan(&d.ID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `insert into case_version_defs (version_id, position, definition_id, name, body, category) values ($1, $2, $3, $4, $5, $6)`,
			versionID, i, d.ID, d.Name, d.Text, d.Category); err != nil {
			return nil, err
		}
		out[i] = d
	}
	return out, nil
}

// loadCaseDefs reads the definitions of a case version.
func loadCaseDefs(ctx context.Context, q querier, versionID int64) ([]api.Definition, error) {
	rows, err := q.Query(ctx, `select definition_id, name, category, body from case_version_defs where version_id = $1 order by position`, versionID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[api.Definition])
}

// currentCaseDefs reads the definitions of the current version of a case.
func currentCaseDefs(ctx context.Context, q querier, caseID int64) ([]api.Definition, error) {
	var vid *int64
	if err := q.QueryRow(ctx, `select current_version_id from test_cases where id = $1`, caseID).Scan(&vid); err != nil {
		return nil, err
	}
	if vid == nil {
		return []api.Definition{}, nil
	}
	return loadCaseDefs(ctx, q, *vid)
}

// linkTexts links each text of a case.
func (m *mentionScope) linkTexts(c *api.CaseContent, ids map[int64]bool) {
	m.linkSteps(c.Steps, ids)
	m.linkPreconds(c.Preconditions, ids)
	if c.DataSetID == nil {
		m.linkRows(c.Rows, ids)
	}
}

// keepOwnMentions keeps the mentions of the own definitions of a case that
// get a new name or category in the save in. A text that the save sends back as
// it was has the old label, and that label can be the one of a definition of
// the project now: with no change here, the text would link to it. A text that
// changed is the choice of the person (the case editor writes the new labels).
func keepOwnMentions(ctx context.Context, q querier, caseID int64, old api.CaseContent, in *api.CaseContent) error {
	labels := map[int64]string{}
	for _, o := range old.Definitions {
		for _, d := range in.Definitions {
			if d.ID == o.ID && defLabel(d.Category, d.Name) != defLabel(o.Category, o.Name) {
				labels[o.ID] = defLabel(d.Category, d.Name)
			}
		}
	}
	if len(labels) == 0 {
		return nil
	}
	// What each text meant before the save, with the new labels.
	m, err := caseScope(ctx, q, caseID, old.Definitions)
	if err != nil {
		return err
	}
	for k, d := range m.byKey {
		if to, ok := labels[d.id]; ok {
			m.byKey[k] = defRef{d.id, to}
		}
	}
	m.byName, m.old = map[string]defRef{}, map[string]defRef{} // a stored mention has the label
	m.only = map[string]bool{}
	note := func(texts ...string) {
		for _, t := range texts {
			m.only[t] = true
		}
	}
	steps := func(list []api.Step) {
		for _, s := range list {
			note(s.Action, s.Expected)
		}
	}
	steps(old.Steps)
	for _, p := range old.Preconditions {
		note(p.Text)
		steps(p.Steps)
	}
	for _, r := range old.Rows {
		for _, v := range r.Values {
			note(v)
		}
	}
	m.linkTexts(in, map[int64]bool{})
	return nil
}

// linkCaseVersion stores the definitions of a new case version and links its
// texts: it writes the current name in each mention that it finds. c is the
// content that the version stores; its texts change in place.
func linkCaseVersion(ctx context.Context, tx pgx.Tx, caseID, versionID int64, c *api.CaseContent) error {
	defs, err := saveCaseDefs(ctx, tx, caseID, versionID, c.Definitions)
	if err != nil {
		return err
	}
	c.Definitions = defs
	m, err := caseScope(ctx, tx, caseID, defs)
	if err != nil {
		return err
	}
	ids := map[int64]bool{}
	m.linkTexts(c, ids)
	return saveMentions(ctx, tx, ownerCaseVersion, versionID, ids)
}

// ---- The routes ---------------------------------------------------------------

const defSelect = `
	select d.id, d.name, d.category, d.body, d.folder_id, coalesce(f.name, ''), c.number, d.updated_at, u.id, u.name
	from definitions d left join folders f on f.id = d.folder_id left join test_cases c on c.id = d.case_id
	left join users u on u.id = d.updated_by`

func scanDef(row pgx.CollectableRow) (api.DefinitionEntry, error) {
	var e api.DefinitionEntry
	var uid *int64
	var uname *string
	err := row.Scan(&e.ID, &e.Name, &e.Category, &e.Text, &e.FolderID, &e.FolderName, &e.CaseNumber, &e.UpdatedAt, &uid, &uname)
	switch {
	case e.CaseNumber != nil:
		e.Level = api.DefinitionCase
	case e.FolderID != nil:
		e.Level = api.DefinitionFolder
	default:
		e.Level = api.DefinitionProject
	}
	if uid != nil && uname != nil {
		e.UpdatedBy = &api.UserRef{ID: *uid, Name: *uname}
	}
	return e, err
}

func queryDefs(ctx context.Context, q querier, where string, args ...any) ([]api.DefinitionEntry, error) {
	rows, err := q.Query(ctx, defSelect+` where `+where+` order by lower(d.name), d.id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanDef)
}

// visibleDefs gives the definitions that a text in the folder can mention:
// the ones of the folder and of the folders above it (the nearest folder
// first), then the ones of the project.
func visibleDefs(ctx context.Context, q querier, projectID int64, folderID *int64) ([]api.DefinitionEntry, error) {
	out := []api.DefinitionEntry{}
	path, err := folderPath(ctx, q, folderID)
	if err != nil {
		return nil, err
	}
	for i := len(path) - 1; i >= 0; i-- {
		list, err := queryDefs(ctx, q, `d.folder_id = $1`, path[i].ID)
		if err != nil {
			return nil, err
		}
		out = append(out, list...)
	}
	list, err := queryDefs(ctx, q, `d.project_id = $1 and d.folder_id is null and d.case_id is null`, projectID)
	if err != nil {
		return nil, err
	}
	return append(out, list...), nil
}

// listDefinitions gives the definitions of the project. With "folder", the
// ones that a case in that folder can mention (the folder, the folders above
// it, the project). With "case", the ones that the case can mention: its own
// definitions first.
func (s *Server) listDefinitions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	var folderID *int64
	out := []api.DefinitionEntry{}
	switch {
	case r.URL.Query().Get("all") == "true":
		// Each definition of the project and of its folders: the ones of the project first.
		list, err := queryDefs(ctx, s.pool, `d.project_id = $1 and d.case_id is null`, p.ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].FolderID == nil && list[j].FolderID != nil })
		writeJSON(w, http.StatusOK, list)
		return
	case r.URL.Query().Get("case") != "":
		n, err := strconv.Atoi(r.URL.Query().Get("case"))
		if err != nil || n <= 0 {
			writeFieldError(w, "case", "Give the number of a case.")
			return
		}
		var caseID int64
		err = s.pool.QueryRow(ctx, `select id, folder_id from test_cases where project_id = $1 and number = $2`, p.ID, n).Scan(&caseID, &folderID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "No such case.")
			return
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		own, err := currentCaseDefs(ctx, s.pool, caseID)
		if err != nil {
			fail(w, r, err)
			return
		}
		list, err := queryDefs(ctx, s.pool, `d.case_id = $1`, caseID)
		if err != nil {
			fail(w, r, err)
			return
		}
		// The definitions of the current version, in their order.
		for _, d := range own {
			for _, e := range list {
				if e.ID == d.ID {
					out = append(out, e)
				}
			}
		}
	case r.URL.Query().Get("folder") != "":
		id, err := strconv.ParseInt(r.URL.Query().Get("folder"), 10, 64)
		if err != nil || id <= 0 {
			writeFieldError(w, "folder", "Give the ID of a folder.")
			return
		}
		if err := caseFolderOf(ctx, s.pool, p.ID, id); err != nil {
			respondErr(w, r, err)
			return
		}
		folderID = &id
	}
	list, err := visibleDefs(ctx, s.pool, p.ID, folderID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, append(out, list...))
}

// caseFolderOf checks that the folder is a folder of cases of the project.
func caseFolderOf(ctx context.Context, q querier, projectID, folderID int64) error {
	var ok bool
	if err := q.QueryRow(ctx, `select exists(select 1 from folders where id = $1 and project_id = $2 and kind = 'case')`,
		folderID, projectID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errStatus(http.StatusNotFound, "No such folder of cases.")
	}
	return nil
}

// loadDef reads one definition of the project.
func loadDef(ctx context.Context, q querier, projectID, id int64) (api.DefinitionEntry, error) {
	list, err := queryDefs(ctx, q, `d.project_id = $1 and d.id = $2`, projectID, id)
	if err != nil {
		return api.DefinitionEntry{}, err
	}
	if len(list) == 0 {
		return api.DefinitionEntry{}, errStatus(http.StatusNotFound, "No such definition.")
	}
	return list[0], nil
}

// defUses gives the places whose text mentions the definition now.
func defUses(ctx context.Context, q querier, id int64) ([]api.DefinitionUse, error) {
	rows, err := q.Query(ctx, `
		select 'case', c.number, 0, v.title from definition_mentions m
		join test_cases c on c.current_version_id = m.case_version_id join case_versions v on v.id = c.current_version_id
		where m.definition_id = $1
		union all
		select 'shared_step', x.number, 0, v.title from definition_mentions m
		join shared_steps x on x.current_version_id = m.shared_version_id join shared_step_versions v on v.id = x.current_version_id
		where m.definition_id = $1 and x.archived_at is null
		union all
		select 'folder', 0, f.id, f.name from definition_mentions m join folders f on f.id = m.folder_id where m.definition_id = $1
		union all
		select 'data_set', 0, d.id, d.name from definition_mentions m join data_sets d on d.id = m.data_set_id where m.definition_id = $1`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.DefinitionUse])
	if err != nil {
		return nil, err
	}
	order := map[string]int{"case": 0, "shared_step": 1, "folder": 2, "data_set": 3}
	slices.SortStableFunc(out, func(a, b api.DefinitionUse) int {
		if order[a.Kind] != order[b.Kind] {
			return order[a.Kind] - order[b.Kind]
		}
		if a.Number != b.Number {
			return a.Number - b.Number
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out, nil
}

// defHistory gives the changes of a definition, newest first.
func defHistory(ctx context.Context, q querier, id int64) ([]api.DefinitionChange, error) {
	rows, err := q.Query(ctx, `select c.at, u.id, u.name, c.name, c.category, c.body from definition_changes c left join users u on u.id = c.user_id
		where c.definition_id = $1 order by c.id`, id)
	if err != nil {
		return nil, err
	}
	out := []api.DefinitionChange{}
	var at time.Time
	var uid *int64
	var uname *string
	var name, category, body string
	prev := -1
	var pname, pcategory, pbody string
	_, err = pgx.ForEachRow(rows, []any{&at, &uid, &uname, &name, &category, &body}, func() error {
		ch := api.DefinitionChange{At: at}
		if uid != nil && uname != nil {
			ch.By = &api.UserRef{ID: *uid, Name: *uname}
		}
		parts := []string{}
		if prev < 0 {
			parts = append(parts, "Created")
		} else {
			if name != pname {
				parts = append(parts, fmt.Sprintf("Renamed from “%s”", pname))
			}
			switch {
			case category == pcategory:
			case category == "":
				parts = append(parts, fmt.Sprintf("Removed the category “%s”", pcategory))
			case pcategory == "":
				parts = append(parts, fmt.Sprintf("Added the category “%s”", category))
			default:
				parts = append(parts, fmt.Sprintf("Changed the category from “%s” to “%s”", pcategory, category))
			}
			if body != pbody {
				parts = append(parts, "Changed the text")
			}
		}
		ch.Summary = strings.Join(parts, ". ")
		if ch.Summary != "" {
			out = append(out, ch)
		}
		prev++
		pname, pcategory, pbody = name, category, body
		return nil
	})
	slices.Reverse(out)
	return out, err
}

func (s *Server) getDefinition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	e, err := loadDef(ctx, s.pool, p.ID, id)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	out := api.DefinitionDetail{DefinitionEntry: e}
	if out.UsedIn, err = defUses(ctx, s.pool, id); err != nil {
		fail(w, r, err)
		return
	}
	if out.History, err = defHistory(ctx, s.pool, id); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// defNameTaken changes the database error for a name that exists into a message.
func defNameTaken(err error, folder bool) error {
	if isUniqueViolation(err) || errors.Is(err, errNameUsed) {
		if folder {
			return errField("name", "This folder has a definition with this name. Choose another name.")
		}
		return errField("name", "The project has a definition with this name. Choose another name.")
	}
	return err
}

// defNameUsed refuses a name that another definition of the project (or of
// the same folder) has, compared as a mention compares names. The unique
// index compares lower(name), and SQLite makes only the letters A to Z small:
// so "Über" and "über" would both go in, and a mention would find one of them.
// Two definitions of one place cannot have one label either: "A: B" is also
// the label of "B" in the category "A". id is the definition that changes, or 0
// for a new one.
func defNameUsed(ctx context.Context, tx pgx.Tx, projectID int64, folderID *int64, id int64, category, name string) error {
	q := `select category, name from definitions where project_id = $1 and case_id is null and folder_id is null and id <> $2`
	args := []any{projectID, id}
	if folderID != nil {
		q = `select category, name from definitions where project_id = $1 and folder_id = $3 and id <> $2`
		args = append(args, *folderID)
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return err
	}
	var c, n string
	used := false
	if _, err := pgx.ForEachRow(rows, []any{&c, &n}, func() error {
		used = used || defKey(n) == defKey(name) || defKey(defLabel(c, n)) == defKey(defLabel(category, name))
		return nil
	}); err != nil {
		return err
	}
	if used {
		return defNameTaken(errNameUsed, folderID != nil)
	}
	return nil
}

// sameCategory gives the category as another definition of the project or of
// its folders has it: "product" is "Product" when the project has that one. So
// one word makes one group. id is the definition that changes, or 0.
func sameCategory(ctx context.Context, tx pgx.Tx, projectID, id int64, category string) (string, error) {
	if category == "" {
		return "", nil
	}
	rows, err := tx.Query(ctx, `select category from definitions where project_id = $1 and case_id is null and id <> $2 and category <> '' order by id`, projectID, id)
	if err != nil {
		return "", err
	}
	used, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	for _, c := range used {
		if defKey(c) == defKey(category) {
			return c, nil
		}
	}
	return category, nil
}

// errNameUsed is the error of defNameUsed before defNameTaken gives it a message.
var errNameUsed = errors.New("definition name used")

func (s *Server) createDefinition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	var in api.DefinitionInput
	if !readJSON(w, r, &in) {
		return
	}
	name, err := cleanDefName(in.Name)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	text, err := cleanDefText(in.Text)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	category := ""
	if in.Category != nil {
		if category, err = cleanDefCategory(*in.Category); err != nil {
			respondErr(w, r, err)
			return
		}
	}
	user := currentUser(r).ID
	var id int64
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if in.FolderID != nil {
			// The folder cannot be deleted while the definition goes into it.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
			if err := caseFolderOf(ctx, tx, p.ID, *in.FolderID); err != nil {
				return err
			}
		}
		var err error
		if category, err = sameCategory(ctx, tx, p.ID, 0, category); err != nil {
			return err
		}
		if err := defNameUsed(ctx, tx, p.ID, in.FolderID, 0, category, name); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `insert into definitions (project_id, folder_id, name, body, created_by, updated_by, category) values ($1, $2, $3, $4, $5, $5, $6) returning id`,
			p.ID, in.FolderID, name, text, user, category).Scan(&id)
		if err != nil {
			return defNameTaken(err, in.FolderID != nil)
		}
		if _, err := tx.Exec(ctx, `insert into definition_changes (definition_id, user_id, name, body, category) values ($1, $2, $3, $4, $5)`, id, user, name, text, category); err != nil {
			return err
		}
		logActivity(ctx, tx, &p.ID, &user, fmt.Sprintf("Made the definition %q", name))
		return takeOverMentions(ctx, tx, p.ID, id, in.FolderID, defLabel(category, name))
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	e, err := loadDef(ctx, s.pool, p.ID, id)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, api.DefinitionDetail{DefinitionEntry: e, UsedIn: []api.DefinitionUse{}, History: []api.DefinitionChange{{At: e.UpdatedAt, By: e.UpdatedBy, Summary: "Created"}}})
}

// lockDef reads a definition of the project or of a folder for a change.
func lockDef(ctx context.Context, tx pgx.Tx, projectID, id int64) (d api.DefinitionEntry, err error) {
	var caseID *int64
	err = tx.QueryRow(ctx, `select name, category, body, folder_id, case_id from definitions where project_id = $1 and id = $2 for update`,
		projectID, id).Scan(&d.Name, &d.Category, &d.Text, &d.FolderID, &caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, errStatus(http.StatusNotFound, "No such definition.")
	}
	if err == nil && caseID != nil {
		err = errStatus(http.StatusConflict, "This definition belongs to a case. Change it in the case.")
	}
	return d, err
}

func (s *Server) saveDefinition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	var in api.DefinitionInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.FolderID != nil {
		writeFieldError(w, "folder_id", "A definition cannot move to another folder. Make a new one there.")
		return
	}
	name, err := cleanDefName(in.Name)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	var category *string // nil: the definition keeps its category
	if in.Category != nil {
		c, err := cleanDefCategory(*in.Category)
		if err != nil {
			respondErr(w, r, err)
			return
		}
		category = &c
	}
	user := currentUser(r).ID
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		old, err := lockDef(ctx, tx, p.ID, id)
		if err != nil {
			return err
		}
		cat := old.Category
		if category != nil {
			cat = *category
			// A person can change the letters of the category of this definition ("product" to "Product").
			if defKey(cat) != defKey(old.Category) {
				if cat, err = sameCategory(ctx, tx, p.ID, id, cat); err != nil {
					return err
				}
			}
		}
		if err := s.mcpUnscrub(ctx, p.ID, &in, func(secrets []string) {
			in.Text = unscrub(in.Text, old.Text, secrets)
		}); err != nil {
			return err
		}
		text, err := cleanDefText(in.Text)
		if err != nil {
			return err
		}
		if name == old.Name && text == old.Text && cat == old.Category {
			return nil
		}
		if err := defNameUsed(ctx, tx, p.ID, old.FolderID, id, cat, name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update definitions set name = $2, body = $3, updated_by = $4, category = $5, updated_at = now() where id = $1`,
			id, name, text, user, cat); err != nil {
			return defNameTaken(err, old.FolderID != nil)
		}
		if _, err := tx.Exec(ctx, `insert into definition_changes (definition_id, user_id, name, body, category) values ($1, $2, $3, $4, $5)`, id, user, name, text, cat); err != nil {
			return err
		}
		// A new category is a new name for the texts too.
		if from, to := defLabel(old.Category, old.Name), defLabel(cat, name); from != to {
			if err := renameCollision(ctx, tx, p, id, to, name != old.Name); err != nil {
				return err
			}
			if err := renameMentions(ctx, tx, id, from, to); err != nil {
				return err
			}
			if err := takeOverMentions(ctx, tx, p.ID, id, old.FolderID, to); err != nil {
				return err
			}
		}
		logActivity(ctx, tx, &p.ID, &user, fmt.Sprintf("Changed the definition %q", name))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	s.getDefinition(w, r)
}

func (s *Server) deleteDefinition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := currentProject(r)
	id, _ := pathInt(r, "id")
	user := currentUser(r).ID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		d, err := lockDef(ctx, tx, p.ID, id)
		if err != nil {
			return err
		}
		// A definition of the project needs a lead or an admin, as a shared step.
		if role := currentUser(r).Role; d.FolderID == nil && role != api.RoleAdmin && role != api.RoleLead {
			return errStatus(http.StatusForbidden, "Only a lead or an admin can delete a definition of the project.")
		}
		uses, err := defUses(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(uses) > 0 {
			return errStatus(http.StatusConflict, fmt.Sprintf("%s mentions this definition. Remove the mentions first.", useNames(p.Key, uses)))
		}
		if _, err := tx.Exec(ctx, `delete from definitions where id = $1`, id); err != nil {
			return err
		}
		logActivity(ctx, tx, &p.ID, &user, fmt.Sprintf("Deleted the definition %q", d.Name))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// useNames names the places of a list of uses, for a message: the first 3.
func useNames(key string, uses []api.DefinitionUse) string {
	names := []string{}
	for _, u := range uses {
		switch u.Kind {
		case "case":
			names = append(names, caseKey(key, u.Number))
		case "shared_step":
			names = append(names, fmt.Sprintf("%s-S%d", key, u.Number))
		case "folder":
			names = append(names, fmt.Sprintf("the folder %q", u.Title))
		default:
			names = append(names, fmt.Sprintf("the data set %q", u.Title))
		}
	}
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
	return joinWords(names)
}

// ---- Rename -------------------------------------------------------------------

// The names here are labels (defLabel): a change of the category is a rename too.

// renameMention writes newName in each mention of oldName in the text, and
// keeps the path of a mention of a part of its JSON: [[Old.price]] becomes
// [[New.price]]. others are the keys of the names of the other definitions
// that the text mentions. A mention finds its definition as a save does, with
// these names too: [[Old.note]] and [[Old.note.x]] stay when the text mentions
// a definition "Old.note".
func renameMention(text, oldName, newName string, others map[string]bool) string {
	if !strings.Contains(text, "[[") {
		return text
	}
	old := defKey(oldName)
	has := func(n string) bool { return defKey(n) == old || others[defKey(n)] }
	return mentionRe.ReplaceAllStringFunc(text, func(s string) string {
		if name, path, ok := splitMention(s[2:len(s)-2], has); ok && defKey(name) == old {
			return "[[" + newName + path + "]]"
		}
		return s
	})
}

// renameMentions writes the new name of a definition in each text that is
// linked to it: each version of a case, each folder, each version of a
// shared step and each data set. The versions keep their number: only the
// name of the mention changes. Then the cases whose current text changed are
// compared with their code again, and their search text is made again.
func renameMentions(ctx context.Context, tx pgx.Tx, defID int64, oldName, newName string) error {
	// rnFor gives the rename of the texts of one owner.
	rnFor := func(col string, owner int64) (func(string) string, error) {
		rows, err := tx.Query(ctx, `select d.category, d.name from definition_mentions m join definitions d on d.id = m.definition_id
			where m.`+col+` = $1 and d.id <> $2`, owner, defID)
		if err != nil {
			return nil, err
		}
		others := map[string]bool{}
		var category, name string
		if _, err := pgx.ForEachRow(rows, []any{&category, &name}, func() error {
			others[defKey(defLabel(category, name))] = true
			return nil
		}); err != nil {
			return nil, err
		}
		return func(s string) string { return renameMention(s, oldName, newName, others) }, nil
	}
	owners := func(col string) ([]int64, error) {
		rows, err := tx.Query(ctx, `select `+col+` from definition_mentions where definition_id = $1 and `+col+` is not null`, defID)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[int64])
	}

	versions, err := owners(ownerCaseVersion)
	if err != nil {
		return err
	}
	for _, vid := range versions {
		rn, err := rnFor(ownerCaseVersion, vid)
		if err != nil {
			return err
		}
		if err := renameStepRows(ctx, tx, `case_version_steps`, `version_id = $1`, []string{"position"}, vid, rn); err != nil {
			return err
		}
		if err := renameStepRows(ctx, tx, `case_version_setup_steps`, `version_id = $1`, []string{"precond", "position"}, vid, rn); err != nil {
			return err
		}
		if err := renamePrecondRows(ctx, tx, `case_version_preconds`, `version_id`, vid, rn); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select position, vals from case_version_rows where version_id = $1`, vid)
		if err != nil {
			return err
		}
		type valRow struct {
			pos  int
			vals map[string]string
		}
		list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (valRow, error) {
			var x valRow
			return x, row.Scan(&x.pos, &x.vals)
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			changed := false
			for k, v := range x.vals {
				if nv := rn(v); nv != v {
					x.vals[k], changed = nv, true
				}
			}
			if changed {
				if _, err := tx.Exec(ctx, `update case_version_rows set vals = $3 where version_id = $1 and position = $2`, vid, x.pos, x.vals); err != nil {
					return err
				}
			}
		}
	}
	if len(versions) > 0 {
		rows, err := tx.Query(ctx, `select id from test_cases where current_version_id = any($1)`, versions)
		if err != nil {
			return err
		}
		cases, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(cases) > 0 {
			if _, err := tx.Exec(ctx, `update embeddings set stale = true where case_id = any($1)`, cases); err != nil {
				return err
			}
			if err := recheckCode(ctx, tx, cases...); err != nil {
				return err
			}
		}
	}

	folders, err := owners(ownerFolder)
	if err != nil {
		return err
	}
	for _, fid := range folders {
		rn, err := rnFor(ownerFolder, fid)
		if err != nil {
			return err
		}
		if err := renameStepRows(ctx, tx, `folder_setup_steps`, `folder_id = $1`, []string{"precond", "position"}, fid, rn); err != nil {
			return err
		}
		if err := renamePrecondRows(ctx, tx, `folder_preconds`, `folder_id`, fid, rn); err != nil {
			return err
		}
		// A screen that shows the old list must read it again before a save.
		if _, err := tx.Exec(ctx, `update folders set preconds_rev = preconds_rev + 1 where id = $1`, fid); err != nil {
			return err
		}
		if err := recheckFolderTree(ctx, tx, fid); err != nil {
			return err
		}
	}

	shared, err := owners(ownerShared)
	if err != nil {
		return err
	}
	for _, svid := range shared {
		rn, err := rnFor(ownerShared, svid)
		if err != nil {
			return err
		}
		var lines []api.SharedLine
		var params []api.SharedParam
		var sharedID int64
		var current bool
		if err := tx.QueryRow(ctx, `select v.steps, v.params, v.shared_step_id, x.current_version_id = v.id from shared_step_versions v
			join shared_steps x on x.id = v.shared_step_id where v.id = $1`, svid).Scan(&lines, &params, &sharedID, &current); err != nil {
			return err
		}
		for i := range lines {
			lines[i].Action, lines[i].Expected = rn(lines[i].Action), rn(lines[i].Expected)
		}
		for i := range params {
			params[i].Default = rn(params[i].Default)
		}
		if params == nil {
			params = []api.SharedParam{}
		}
		if _, err := tx.Exec(ctx, `update shared_step_versions set steps = $2, params = $3 where id = $1`, svid, lines, params); err != nil {
			return err
		}
		if current {
			if err := markSharedStale(ctx, tx, sharedID); err != nil {
				return err
			}
			if err := recheckShared(ctx, tx, sharedID); err != nil {
				return err
			}
		}
	}

	sets, err := owners(ownerDataSet)
	if err != nil {
		return err
	}
	for _, sid := range sets {
		rn, err := rnFor(ownerDataSet, sid)
		if err != nil {
			return err
		}
		var rows []api.DataRow
		if err := tx.QueryRow(ctx, `select rows from data_sets where id = $1`, sid).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			for k, v := range row.Values {
				row.Values[k] = rn(v)
			}
		}
		if _, err := tx.Exec(ctx, `update data_sets set rows = $2 where id = $1`, sid, rows); err != nil {
			return err
		}
	}
	return nil
}

// renameStepRows renames the mentions in the action and the expected result
// of each inline step of one owner. keys are the columns that name a row
// besides the owner.
func renameStepRows(ctx context.Context, tx pgx.Tx, table, where string, keys []string, owner int64, rn func(string) string) error {
	rows, err := tx.Query(ctx, `select `+strings.Join(keys, ", ")+`, action, expected from `+table+` where `+where+` and kind = 'inline'`, owner)
	if err != nil {
		return err
	}
	type stepRow struct {
		keys             []any
		action, expected string
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stepRow, error) {
		x := stepRow{keys: make([]any, len(keys))}
		dest := make([]any, 0, len(keys)+2)
		ints := make([]int, len(keys))
		for i := range keys {
			dest = append(dest, &ints[i])
		}
		err := row.Scan(append(dest, &x.action, &x.expected)...)
		for i := range ints {
			x.keys[i] = ints[i]
		}
		return x, err
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		a, e := rn(x.action), rn(x.expected)
		if a == x.action && e == x.expected {
			continue
		}
		cond := where
		args := []any{owner}
		for i, k := range keys {
			args = append(args, x.keys[i])
			cond += fmt.Sprintf(" and %s = $%d", k, len(args))
		}
		args = append(args, a, e)
		if _, err := tx.Exec(ctx, fmt.Sprintf(`update %s set action = $%d, expected = $%d where %s`, table, len(args)-1, len(args), cond), args...); err != nil {
			return err
		}
	}
	return nil
}

// renamePrecondRows renames the mentions in the text of each precondition of one owner.
func renamePrecondRows(ctx context.Context, tx pgx.Tx, table, ownerCol string, owner int64, rn func(string) string) error {
	rows, err := tx.Query(ctx, `select position, text from `+table+` where `+ownerCol+` = $1 and not shared_step`, owner)
	if err != nil {
		return err
	}
	type textRow struct {
		pos  int
		text string
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (textRow, error) {
		var x textRow
		return x, row.Scan(&x.pos, &x.text)
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		if t := rn(x.text); t != x.text {
			if _, err := tx.Exec(ctx, `update `+table+` set text = $3 where `+ownerCol+` = $1 and position = $2`, owner, x.pos, t); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- Runs ---------------------------------------------------------------------

// runDefs gives each mention of a run item the name that the run shows, and
// collects the definitions that the item mentions.
type runDefs struct {
	key     string
	byOwner map[string]map[string]int64 // owner ("case_version_id:12") to name key to definition ID
	defs    map[int64]api.RunDefinition
	order   []int64
	used    map[int64]bool
}

// newRunDefs reads the links of the owners of the texts of a run item and the
// definitions that they point to. owners maps an owner column to its IDs.
func newRunDefs(ctx context.Context, q querier, key string, owners map[string][]int64) (*runDefs, error) {
	rd := &runDefs{key: key, byOwner: map[string]map[string]int64{}, defs: map[int64]api.RunDefinition{}, used: map[int64]bool{}}
	for col, ids := range owners {
		if len(ids) == 0 {
			continue
		}
		rows, err := q.Query(ctx, `
			select m.`+col+`, d.id, d.category, d.name, d.body, d.folder_id, coalesce(f.name, ''), c.number
			from definition_mentions m join definitions d on d.id = m.definition_id
			left join folders f on f.id = d.folder_id left join test_cases c on c.id = d.case_id
			where m.`+col+` = any($1) order by d.id`, ids)
		if err != nil {
			return nil, err
		}
		var owner, id int64
		var category, name, body, folderName string
		var folderID *int64
		var caseNumber *int
		if _, err := pgx.ForEachRow(rows, []any{&owner, &id, &category, &name, &body, &folderID, &folderName, &caseNumber}, func() error {
			name = defLabel(category, name) // a linked text has the label
			ok := fmt.Sprintf("%s:%d", col, owner)
			if rd.byOwner[ok] == nil {
				rd.byOwner[ok] = map[string]int64{}
			}
			if _, dup := rd.byOwner[ok][defKey(name)]; !dup {
				rd.byOwner[ok][defKey(name)] = id
			}
			d := api.RunDefinition{Name: name, Text: body, Level: api.DefinitionProject}
			switch {
			case caseNumber != nil:
				d.Level, d.From = api.DefinitionCase, caseKey(key, *caseNumber)
				d.Name = name + " – " + d.From
			case folderID != nil:
				d.Level, d.From = api.DefinitionFolder, folderName
				d.Name = name + " – " + folderKey(key, *folderID)
			}
			rd.defs[id] = d
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return rd, nil
}

// name writes the run name of each linked mention of the text of one owner.
func (rd *runDefs) name(col string, owner int64, text string) string {
	links := rd.byOwner[fmt.Sprintf("%s:%d", col, owner)]
	if len(links) == 0 || !strings.Contains(text, "[[") {
		return text
	}
	has := func(n string) bool { _, ok := links[defKey(n)]; return ok }
	return mentionRe.ReplaceAllStringFunc(text, func(s string) string {
		name, path, ok := splitMention(s[2:len(s)-2], has)
		if !ok {
			return s
		}
		id := links[defKey(name)]
		if !rd.used[id] {
			rd.used[id] = true
			rd.order = append(rd.order, id)
		}
		return "[[" + rd.defs[id].Name + path + "]]"
	})
}

// draftLinks is what a preview of the case editor links the texts of its
// draft with: the scope that a save would use, and the definitions of the
// draft by their ID in the scope.
type draftLinks struct {
	scope *mentionScope
	own   map[int64]api.Definition
	place string // the place of a case definition in its run name: CHK-TC7, or "new case"
}

// draftScope is caseScope for a draft: the case caseID (0 for a new case) in
// the folder folderID, with the definitions defs of the draft. A definition
// that is not one of the case yet gets a negative ID, so that it stays apart
// from the stored ones.
func draftScope(ctx context.Context, q querier, projectID, caseID int64, folderID *int64, defs []api.Definition, place string) (*draftLinks, error) {
	mine := map[int64]bool{}
	if caseID != 0 {
		rows, err := q.Query(ctx, `select id from definitions where case_id = $1`, caseID)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			mine[id] = true
		}
	}
	dl := &draftLinks{scope: newScope(), own: map[int64]api.Definition{}, place: place}
	var next int64
	for _, d := range defs {
		if !mine[d.ID] || dl.own[d.ID].Name != "" {
			next--
			d.ID = next
		}
		dl.own[d.ID] = d
		dl.scope.add(d.ID, d.Category, d.Name)
	}
	if err := dl.scope.addFolders(ctx, q, folderID); err != nil {
		return nil, err
	}
	if err := dl.scope.addProject(ctx, q, projectID); err != nil {
		return nil, err
	}
	return dl, dl.scope.addOldNames(ctx, q, caseID)
}

// addDraft links the texts of the draft c as a save would, and registers
// these links as the ones of the owner (case_version_id, 0).
func (rd *runDefs) addDraft(ctx context.Context, q querier, dl *draftLinks, c *api.CaseContent) error {
	ids := map[int64]bool{}
	dl.scope.linkTexts(c, ids)
	links := map[string]int64{}
	stored := []int64{}
	for id := range ids {
		d, ok := dl.own[id]
		if !ok {
			stored = append(stored, id)
			continue
		}
		label := defLabel(d.Category, d.Name)
		links[defKey(label)] = id
		rd.defs[id] = api.RunDefinition{Name: label + " – " + dl.place, Text: d.Text, Level: api.DefinitionCase, From: dl.place}
	}
	if len(stored) > 0 {
		rows, err := q.Query(ctx, `
			select d.id, d.category, d.name, d.body, d.folder_id, coalesce(f.name, '')
			from definitions d left join folders f on f.id = d.folder_id
			where d.id = any($1)`, stored)
		if err != nil {
			return err
		}
		var id int64
		var category, name, body, folderName string
		var folderID *int64
		if _, err := pgx.ForEachRow(rows, []any{&id, &category, &name, &body, &folderID, &folderName}, func() error {
			name = defLabel(category, name)
			links[defKey(name)] = id
			d := api.RunDefinition{Name: name, Text: body, Level: api.DefinitionProject}
			if folderID != nil {
				d.Level, d.From = api.DefinitionFolder, folderName
				d.Name = name + " – " + folderKey(rd.key, *folderID)
			}
			rd.defs[id] = d
			return nil
		}); err != nil {
			return err
		}
	}
	rd.byOwner[fmt.Sprintf("%s:%d", ownerCaseVersion, 0)] = links
	return nil
}

// list gives the definitions that the item mentions, in the order of their first mention.
func (rd *runDefs) list() []api.RunDefinition {
	out := []api.RunDefinition{}
	for _, id := range rd.order {
		out = append(out, rd.defs[id])
	}
	return out
}

// currentCaseDefsBefore reads the definitions of the version of the case
// before the version vid (none for a new case).
func currentCaseDefsBefore(ctx context.Context, q querier, caseID, vid int64) ([]api.Definition, error) {
	var prev *int64
	if err := q.QueryRow(ctx, `select max(id) from case_versions where case_id = $1 and id < $2`, caseID, vid).Scan(&prev); err != nil {
		return nil, err
	}
	if prev == nil {
		return []api.Definition{}, nil
	}
	return loadCaseDefs(ctx, q, *prev)
}

// diffDefs lists the changes of the definitions of a case, matched by their ID.
func diffDefs(old, cur []api.Definition, add func(field, o, n string)) {
	with := func(name, text string) string {
		if text == "" {
			return name
		}
		return name + ": " + text
	}
	text := func(d api.Definition) string { return with(defLabel(d.Category, d.Name), d.Text) }
	// The category has its own line: "Product: Mug" can be a name, or the name "Mug" in the category "Product".
	plain := func(d api.Definition) string { return with(d.Name, d.Text) }
	byID := map[int64]api.Definition{}
	for _, d := range old {
		byID[d.ID] = d
	}
	kept := map[int64]bool{}
	for _, d := range cur {
		if o, ok := byID[d.ID]; ok && d.ID != 0 {
			kept[d.ID] = true
			add(fmt.Sprintf("Definition “%s”", o.Name), plain(o), plain(d))
			add(fmt.Sprintf("Category of the definition “%s”", o.Name), o.Category, d.Category)
			continue
		}
		add("New definition", "", text(d))
	}
	for _, d := range old {
		if !kept[d.ID] {
			add("Removed definition", text(d), "")
		}
	}
}

// linkDataSetRows links the mentions in the rows of a data set: a data set is
// for the whole project, so its rows mention the definitions of the project.
func linkDataSetRows(ctx context.Context, q querier, projectID int64, rows []api.DataRow) (map[int64]bool, error) {
	scope, err := projectScope(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	ids := map[int64]bool{}
	scope.linkRows(rows, ids)
	return ids, nil
}

// defsForModel gives the definitions that a case in the folder can mention,
// as lines for the model: the own ones of the case (own), then the ones of
// the folders and of the project. Each text is cut to one short line.
func defsForModel(ctx context.Context, q querier, projectID int64, folderID *int64, own []api.Definition) (string, error) {
	others, err := visibleDefs(ctx, q, projectID, folderID)
	if err != nil {
		return "", err
	}
	type line struct{ name, text string }
	list := []line{}
	seen := map[string]bool{}
	add := func(category, name, text string) {
		label := defLabel(category, name)
		if !seen[defKey(label)] {
			list, seen[defKey(label)] = append(list, line{label, text}), true
		}
	}
	for _, d := range own {
		add(d.Category, d.Name, d.Text)
	}
	for _, d := range others {
		add(d.Category, d.Name, d.Text)
	}
	if len(list) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("Definitions (a text mentions one with [[name]], and one key of a JSON text with [[name.key]]):\n")
	for i, d := range list {
		if i == 40 {
			fmt.Fprintf(&b, "- … and %d more\n", len(list)-40)
			break
		}
		text := strings.Join(strings.Fields(d.text), " ")
		if r := []rune(text); len(r) > 200 {
			text = string(r[:200]) + "…"
		}
		fmt.Fprintf(&b, "- [[%s]]: %s\n", d.name, orNone(text))
	}
	return b.String(), nil
}

// folderDefsInUse refuses the delete of a folder whose definitions, or the
// ones of the folders inside it, a text outside these folders mentions: a
// case, a shared step or a data set. The mentions in the preconditions of the
// folders go with the folders.
func folderDefsInUse(ctx context.Context, q querier, key string, folderID int64) error {
	rows, err := q.Query(ctx, `
		with recursive tree as (
			select id from folders where id = $1
			union all select f.id from folders f join tree on f.parent_id = tree.id)
		select d.id, d.name from definitions d where d.folder_id in (select id from tree) order by d.id`, folderID)
	if err != nil {
		return err
	}
	type def struct {
		ID   int64
		Name string
	}
	defs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[def])
	if err != nil {
		return err
	}
	for _, d := range defs {
		uses, err := defUses(ctx, q, d.ID)
		if err != nil {
			return err
		}
		outside := uses[:0]
		for _, u := range uses {
			if u.Kind != "folder" {
				outside = append(outside, u)
			}
		}
		if len(outside) > 0 {
			return errStatus(http.StatusConflict, fmt.Sprintf("%s mentions the definition %q of this folder. Remove the mentions first.", useNames(key, outside), d.Name))
		}
	}
	return nil
}

// stripMentions gives the text with each mention as its name only, for a
// reader outside testgem (a GitHub issue).
func stripMentions(text string) string {
	return mentionRe.ReplaceAllString(text, "$1")
}

// runDefsIn gives the definitions of a run item that the text mentions, in
// the order of their first mention.
func runDefsIn(defs []api.RunDefinition, text string) []api.RunDefinition {
	out := []api.RunDefinition{}
	seen := map[string]bool{}
	find := func(n string) int {
		return slices.IndexFunc(defs, func(d api.RunDefinition) bool { return defKey(d.Name) == defKey(n) })
	}
	for _, m := range mentionRe.FindAllStringSubmatch(text, -1) {
		name, _, ok := splitMention(m[1], func(n string) bool { return find(n) >= 0 })
		if !ok || seen[defKey(name)] {
			continue
		}
		seen[defKey(name)] = true
		out = append(out, defs[find(name)])
	}
	return out
}

// renameCollision refuses a new label when a current text that mentions the
// definition would find another definition with that name first: an own
// definition of the case, or one of a nearer folder. The next save of that
// text would link it to the other definition. It runs after the update of the
// name, in the same transaction. renamed: the name changed, so the message is
// about the name; else it is about the category.
func renameCollision(ctx context.Context, tx pgx.Tx, p api.Project, defID int64, newName string, renamed bool) error {
	field, what := "name", "name"
	if !renamed {
		field, what = "category", "category"
	}
	rows, err := tx.Query(ctx, `
		select c.id, c.number from definition_mentions m join test_cases c on c.current_version_id = m.case_version_id
		where m.definition_id = $1 order by c.number`, defID)
	if err != nil {
		return err
	}
	type caseRef struct {
		ID     int64
		Number int
	}
	cases, err := pgx.CollectRows(rows, pgx.RowToStructByPos[caseRef])
	if err != nil {
		return err
	}
	for _, c := range cases {
		own, err := currentCaseDefs(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		scope, err := caseScope(ctx, tx, c.ID, own)
		if err != nil {
			return err
		}
		if d, ok := scope.find(newName); ok && d.id != defID {
			return errField(field, fmt.Sprintf("%s has a nearer definition named “%s”. Its mentions would find that one. Choose another %s.", caseKey(p.Key, c.Number), newName, what))
		}
	}
	rows, err = tx.Query(ctx, `
		select f.id, f.name from definition_mentions m join folders f on f.id = m.folder_id
		where m.definition_id = $1 order by f.id`, defID)
	if err != nil {
		return err
	}
	type folderRef struct {
		ID   int64
		Name string
	}
	folders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[folderRef])
	if err != nil {
		return err
	}
	for _, f := range folders {
		scope, err := folderScope(ctx, tx, p.ID, &f.ID)
		if err != nil {
			return err
		}
		if d, ok := scope.find(newName); ok && d.id != defID {
			return errField(field, fmt.Sprintf("The folder %s has a nearer definition named “%s”. Its mentions would find that one. Choose another %s.", f.Name, newName, what))
		}
	}
	return nil
}

// takeOverMentions makes a definition of a folder take the place of a farther
// one with its label (name) at once: the mentions of that label in the current texts
// of the folder and the folders inside it (the current versions of their
// cases, and the folders) link to it now, not at their next save. A deeper
// definition takes the place of a higher one (owner rule). The texts do not
// change.
func takeOverMentions(ctx context.Context, tx pgx.Tx, projectID, defID int64, folderID *int64, name string) error {
	if folderID == nil {
		return nil
	}
	key := defKey(name)
	// Each owner in the folders with a link to another definition of that name.
	rows, err := tx.Query(ctx, `
		with recursive tree as (
			select id from folders where id = $1
			union all select f.id from folders f join tree on f.parent_id = tree.id)
		select m.id, d.category, d.name, c.id, m.folder_id from definition_mentions m join definitions d on d.id = m.definition_id
		left join test_cases c on c.current_version_id = m.case_version_id
		where m.definition_id <> $2
		  and (c.folder_id in (select id from tree) or m.folder_id in (select id from tree))
		order by m.id`, *folderID, defID)
	if err != nil {
		return err
	}
	type link struct {
		ID       int64
		Category string
		Name     string
		CaseID   *int64
		FolderID *int64
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[link])
	if err != nil {
		return err
	}
	for _, l := range links {
		if defKey(defLabel(l.Category, l.Name)) != key {
			continue
		}
		// The owner finds this definition first now: an own definition of a case can still be nearer.
		var scope *mentionScope
		if l.CaseID != nil {
			own, err := currentCaseDefs(ctx, tx, *l.CaseID)
			if err != nil {
				return err
			}
			scope, err = caseScope(ctx, tx, *l.CaseID, own)
			if err != nil {
				return err
			}
		} else {
			scope, err = folderScope(ctx, tx, projectID, l.FolderID)
			if err != nil {
				return err
			}
		}
		if d, ok := scope.find(name); !ok || d.id != defID {
			continue
		}
		if _, err := tx.Exec(ctx, `update definition_mentions set definition_id = $2 where id = $1`, l.ID, defID); err != nil {
			return err
		}
	}
	return nil
}
