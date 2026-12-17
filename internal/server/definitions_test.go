package server_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// defProject makes the project CHK with a folder of cases "Pricing".
func defProject(t *testing.T) (*app, api.Folder) {
	t.Helper()
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var folder api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Pricing", Kind: api.FolderCase}, &folder)
	return a, folder
}

func (a *app) newDef(t *testing.T, name, text string, folder *int64) api.DefinitionDetail {
	t.Helper()
	var d api.DefinitionDetail
	a.must(201, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: name, Text: text, FolderID: folder}, &d)
	return d
}

func (a *app) getCase(t *testing.T, n int) api.Case {
	t.Helper()
	var c api.Case
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", n), nil, &c)
	return c
}

func defNames(list []api.DefinitionEntry) string {
	out := []string{}
	for _, d := range list {
		out = append(out, fmt.Sprintf("%s (%s)", d.Name, d.Level))
	}
	return strings.Join(out, ", ")
}

func TestDefinitionsOfTheProjectAndOfFolders(t *testing.T) {
	a, folder := defProject(t)
	lena := a.tester(t)
	vic, _ := a.member(t, "Vic", api.RoleViewer)

	var d api.DefinitionDetail
	lena.must(201, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "  Simple   product ", Text: "Type: simple\n  Price: $10.00  \n\n"}, &d)
	if d.Name != "Simple product" || d.Text != "Type: simple\n  Price: $10.00" || d.Level != api.DefinitionProject || d.UpdatedBy == nil || d.UpdatedBy.Name != "Lena" {
		t.Fatalf("new definition: %+v", d)
	}
	// One name once in the project, in any letter case; no [ or ].
	lena.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "SIMPLE product"}, nil)
	lena.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "A [box]"}, nil)
	lena.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "  "}, nil)
	vic.must(403, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "Mine"}, nil)

	// A folder can have a definition with the name of one of the project.
	fd := a.newDef(t, "Simple product", "Price: $20.00", &folder.ID)
	if fd.Level != api.DefinitionFolder || fd.FolderName != "Pricing" {
		t.Fatalf("folder definition: %+v", fd)
	}
	a.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "simple product", FolderID: &folder.ID}, nil)

	// The letter case of all letters counts as one name, not only A to Z (SQLite makes only those small in its index).
	konto := a.newDef(t, "Über Konto", "", nil)
	fkonto := a.newDef(t, "Über Konto", "", &folder.ID)
	other := a.newDef(t, "Other Konto", "", nil)
	a.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "über konto"}, nil)
	a.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "ÜBER KONTO", FolderID: &folder.ID}, nil)
	a.must(422, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", other.ID), api.DefinitionInput{Name: "über KONTO"}, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", konto.ID), api.DefinitionInput{Name: "über Konto"}, nil)
	for _, id := range []int64{konto.ID, fkonto.ID, other.ID} {
		a.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/definitions/%d", id), nil, nil)
	}
	var shared api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Steps", Kind: api.FolderShared}, &shared)
	a.must(404, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "X", FolderID: &shared.ID}, nil)

	var sub api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Variable", Kind: api.FolderCase, ParentID: &folder.ID}, &sub)
	a.newDef(t, "Variable product", "Three variations", &sub.ID)

	var list []api.DefinitionEntry
	vic.must(200, "GET", "/api/projects/CHK/definitions", nil, &list)
	if defNames(list) != "Simple product (project)" {
		t.Fatalf("the definitions of the project: %s", defNames(list))
	}
	// From a folder: the nearest folder first, then the project.
	vic.must(200, "GET", fmt.Sprintf("/api/projects/CHK/definitions?folder=%d", sub.ID), nil, &list)
	if defNames(list) != "Variable product (folder), Simple product (folder), Simple product (project)" {
		t.Fatalf("the definitions from the folder: %s", defNames(list))
	}

	// All of the project and of its folders, the ones of the project first; no definition of a case.
	vic.must(200, "GET", "/api/projects/CHK/definitions?all=true", nil, &list)
	if defNames(list) != "Simple product (project), Simple product (folder), Variable product (folder)" {
		t.Fatalf("all definitions: %s", defNames(list))
	}

	// A case: its own definitions first.
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &sub.ID, CaseContent: api.CaseContent{Title: "Shop page",
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Open the shop."}}}}, &c)
	vic.must(200, "GET", fmt.Sprintf("/api/projects/CHK/definitions?case=%d", c.Number), nil, &list)
	if defNames(list) != "Guest (case), Variable product (folder), Simple product (folder), Simple product (project)" || *list[0].CaseNumber != c.Number {
		t.Fatalf("the definitions from the case: %s", defNames(list))
	}

	// A change keeps a history. A tester cannot delete a definition of the project.
	lena.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), api.DefinitionInput{Name: "Simple item", Text: "Type: simple"}, &d)
	if len(d.History) != 2 || d.History[0].Summary != "Renamed from “Simple product”. Changed the text" || d.History[1].Summary != "Created" {
		t.Fatalf("history: %+v", d.History)
	}
	lena.must(403, "DELETE", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, nil)
	lena.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/definitions/%d", fd.ID), nil, nil)
	a.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, nil)
	// A definition of a case changes in the case only.
	a.must(409, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", list[0].ID), api.DefinitionInput{Name: "Guest 2"}, nil)
}

// A mention links to the ID of its definition: a rename writes the new name in
// each text that mentions it, also in old versions, with no new version.
func TestMentionsFollowARename(t *testing.T) {
	a, folder := defProject(t)
	d := a.newDef(t, "Simple product", "Price: $10.00", nil)
	a.newDef(t, "Other", "", nil)

	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Shop page",
		Preconditions: []api.Precondition{{Text: "[[simple   PRODUCT]] is in the shop.",
			Steps: []api.Step{{Kind: api.StepInline, Action: "Make [[Simple product]]."}}}},
		Steps: []api.Step{
			{Kind: api.StepInline, Action: "Find {product}.", Expected: "[[Simple product]] shows $10.00, not [[Unknown thing]]."},
			{Kind: api.StepInline, Action: "Find [[Other]]."}},
		Params: []api.Param{{Key: "product", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"product": "[[Simple product]]"}}}}}, &c)
	// The save writes the name of the definition: its letter case and spaces.
	if c.Preconditions[0].Text != "[[Simple product]] is in the shop." {
		t.Fatalf("the mention must get the name of its definition: %q", c.Preconditions[0].Text)
	}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: func() api.CaseContent {
		x := c.CaseContent
		x.Title = "Shop page v2"
		return x
	}()}, &c)

	// The shared step, the folder and the data set mention it too.
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Open",
		Steps: []api.SharedLine{{Action: "Open [[Simple product]]."}}}}, nil)
	a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", folder.ID), api.FolderUpdate{
		Preconditions: &[]api.Precondition{{Text: "[[Simple product]] has stock.", Steps: []api.Step{}}}, PreconditionsRev: ptr(0)}, nil)
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Products",
		Params: []api.Param{{Key: "product", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"product": "[[Simple product]]"}}}}, &set)

	var detail api.DefinitionDetail
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, &detail)
	uses := []string{}
	for _, u := range detail.UsedIn {
		uses = append(uses, fmt.Sprintf("%s %d %s", u.Kind, u.Number, u.Title))
	}
	if strings.Join(uses, "; ") != "case 1 Shop page v2; shared_step 1 Open; folder 0 Pricing; data_set 0 Products" {
		t.Fatalf("used in: %v", uses)
	}

	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), api.DefinitionInput{Name: "Plain product", Text: "Price: $10.00"}, nil)

	c = a.getCase(t, 1)
	if c.Version != 2 {
		t.Fatalf("a rename must not make a version: %d", c.Version)
	}
	want := []string{
		c.Preconditions[0].Text, "[[Plain product]] is in the shop.",
		c.Preconditions[0].Steps[0].Action, "Make [[Plain product]].",
		c.Steps[0].Expected, "[[Plain product]] shows $10.00, not [[Unknown thing]].",
		c.Steps[1].Action, "Find [[Other]].",
		c.Rows[0].Values["product"], "[[Plain product]]",
	}
	for i := 0; i < len(want); i += 2 {
		if want[i] != want[i+1] {
			t.Errorf("after the rename: %q, want %q", want[i], want[i+1])
		}
	}
	if n := a.count(t, `select count(*) from case_version_steps where expected like '%[[Plain product]]%'`); n != 2 {
		t.Errorf("both versions must have the new name: %d", n)
	}
	var sh api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Steps[0].Action != "Open [[Plain product]]." {
		t.Errorf("shared step after the rename: %q", sh.Steps[0].Action)
	}
	var folders []api.Folder
	a.must(200, "GET", "/api/projects/CHK/folders", nil, &folders)
	for _, f := range folders {
		if f.ID == folder.ID && (f.Preconditions[0].Text != "[[Plain product]] has stock." || f.PreconditionsRev != 2) {
			t.Errorf("folder after the rename: %+v", f)
		}
	}
	if n := a.count(t, `select count(*) from data_sets where cast(rows as text) like '%[[Plain product]]%'`); n != 1 {
		t.Errorf("data set after the rename: %d", n)
	}

	// A screen that still shows the old name: the save finds the definition by its former name.
	x := c.CaseContent
	x.Steps[1].Action = "Find [[Simple product]] and [[Other]]."
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 2, CaseContent: x}, &c)
	if c.Steps[1].Action != "Find [[Plain product]] and [[Other]]." {
		t.Errorf("an old name must find its definition: %q", c.Steps[1].Action)
	}
}

func (a *app) runOf(t *testing.T, cases ...int) api.Run {
	t.Helper()
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round", CaseNumbers: cases}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	return run
}

// A definition of a case or a folder takes the place of one of the project
// with the same name. A run names each one with its place, so they stay apart.
func TestDefinitionsInARun(t *testing.T) {
	a, folder := defProject(t)
	a.newDef(t, "Simple product", "Price: $10.00", nil)
	fd := a.newDef(t, "Variable product", "Three variations", &folder.ID)

	// Case 1, in no folder, mentions the definition of the project.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Simple",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Simple product]]."}}}}, nil)
	// Case 2 has its own "Simple product", and the folder has "Variable product".
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Own",
		Definitions:   []api.Definition{{Name: "Simple product", Text: "Price: $25.00"}},
		Preconditions: []api.Precondition{{Text: "[[Variable product]] exists.", Steps: []api.Step{}}},
		Steps:         []api.Step{{Kind: api.StepInline, Action: "Find {product}.", Expected: "It shows its price."}},
		Params:        []api.Param{{Key: "product", Type: api.ParamText}},
		Rows: []api.DataRow{
			{Values: map[string]string{"product": "[[Simple product]]"}},
			{Values: map[string]string{"product": "[[Variable product]]"}}}}}, nil)

	run := a.runOf(t, 1, 2)
	one, two := run.Items[0], run.Items[1]
	if one.Steps[0].Action != "Find [[Simple product]]." || len(one.Definitions) != 1 ||
		one.Definitions[0] != (api.RunDefinition{Name: "Simple product", Text: "Price: $10.00", Level: api.DefinitionProject}) {
		t.Fatalf("case 1 in the run: %+v %+v", one.Steps, one.Definitions)
	}
	vname := fmt.Sprintf("Variable product – CHK-F%d", folder.ID)
	if two.Preconditions[0].Text != "[["+vname+"]] exists." {
		t.Errorf("the folder definition in the run: %q", two.Preconditions[0].Text)
	}
	if got := []string{two.Results[0].Values["product"], two.Results[1].Values["product"]}; got[0] != "[[Simple product – CHK-TC2]]" || got[1] != "[["+vname+"]]" {
		t.Errorf("the rows in the run: %v", got)
	}
	if len(two.Definitions) != 2 ||
		two.Definitions[0] != (api.RunDefinition{Name: vname, Text: "Three variations", Level: api.DefinitionFolder, From: "Pricing"}) ||
		two.Definitions[1] != (api.RunDefinition{Name: "Simple product – CHK-TC2", Text: "Price: $25.00", Level: api.DefinitionCase, From: "CHK-TC2"}) {
		t.Errorf("the definitions of case 2 in the run: %+v", two.Definitions)
	}

	// A run keeps the text from its start.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", fd.ID), api.DefinitionInput{Name: "Variable product", Text: "Four variations"}, nil)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if run.Items[1].Definitions[0].Text != "Three variations" {
		t.Errorf("an open run must keep the text: %q", run.Items[1].Definitions[0].Text)
	}

	// A bug report is read outside testgem: the mentions are plain names, and the definitions follow the steps.
	var draft api.BugDraft
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/bug-draft", run.Number, two.Results[1].ID), nil, &draft)
	for _, want := range []string{"product = " + vname + "\n", "- " + vname + " exists.\n", "1. Find " + vname + ". (expected:",
		"Definitions:\n- " + vname + ": Three variations\n"} {
		if !strings.Contains(draft.Body, want) {
			t.Errorf("the bug draft has no %q:\n%s", want, draft.Body)
		}
	}
	if strings.Contains(draft.Body, "[[") || strings.Contains(draft.Body, "Price: $25.00") {
		t.Errorf("the bug draft of row 2 must have no brackets and no definition of row 1:\n%s", draft.Body)
	}
}

func TestCaseDefinitionsHaveVersions(t *testing.T) {
	a, _ := defProject(t)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Shop",
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}, {Name: " ", Text: ""}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Sign in as [[guest]]."}}}}, &c)
	if len(c.Definitions) != 1 || c.Definitions[0].ID == 0 || c.Steps[0].Action != "Sign in as [[Guest]]." {
		t.Fatalf("new case: %+v %q", c.Definitions, c.Steps[0].Action)
	}
	id := c.Definitions[0].ID
	// Two definitions with one name are refused.
	x := c.CaseContent
	x.Definitions = []api.Definition{{Name: "Guest"}, {Name: "GUEST"}}
	a.must(422, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: x}, nil)

	// No list keeps the definitions; a rename keeps the ID.
	x = c.CaseContent
	x.Definitions = nil
	x.Title = "Shop 2"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: x}, &c)
	if len(c.Definitions) != 1 || c.Definitions[0].ID != id {
		t.Fatalf("a save with no definitions must keep them: %+v", c.Definitions)
	}
	x = c.CaseContent
	x.Definitions = []api.Definition{{ID: id, Name: "Visitor", Text: "Not signed in"}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 2, CaseContent: x}, &c)
	if c.Definitions[0].ID != id || c.Steps[0].Action != "Sign in as [[Visitor]]." {
		t.Fatalf("a rename in the case: %+v %q", c.Definitions, c.Steps[0].Action)
	}
	var versions []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &versions)
	if versions[0].Summary != "Changed definitions" {
		t.Errorf("history of the rename: %q", versions[0].Summary)
	}

	// [] removes them; a restore brings the old one back with its ID.
	x = c.CaseContent
	x.Definitions = []api.Definition{}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 3, CaseContent: x}, &c)
	if len(c.Definitions) != 0 {
		t.Fatalf("[] must remove the definitions: %+v", c.Definitions)
	}
	a.must(200, "POST", "/api/projects/CHK/cases/1/restore", api.RestoreRequest{Version: 1}, &c)
	if len(c.Definitions) != 1 || c.Definitions[0].ID != id || c.Definitions[0].Name != "Guest" || c.Steps[0].Action != "Sign in as [[Guest]]." {
		t.Fatalf("restore: %+v %q", c.Definitions, c.Steps[0].Action)
	}

	// A copy of the case gets its own definitions.
	var cp api.Case
	a.must(201, "POST", "/api/projects/CHK/cases/1/duplicate", nil, &cp)
	if len(cp.Definitions) != 1 || cp.Definitions[0].ID == id || cp.Definitions[0].Name != "Guest" {
		t.Fatalf("copy: %+v", cp.Definitions)
	}
	run := a.runOf(t, cp.Number)
	if run.Items[0].Definitions[0].Name != fmt.Sprintf("Guest – CHK-TC%d", cp.Number) {
		t.Errorf("the copy in a run: %+v", run.Items[0].Definitions)
	}

	// A copy of a definition with its ID (an API client that makes a variant) is a new definition: both texts stay.
	x = c.CaseContent
	x.Definitions = []api.Definition{{ID: id, Name: "Guest", Text: "Not signed in"}, {ID: id, Name: "Admin", Text: "Signed in"}}
	x.Steps = []api.Step{{Kind: api.StepInline, Action: "Sign in as [[Guest]], then as [[Admin]]."}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: x}, &c)
	if len(c.Definitions) != 2 || c.Definitions[0].ID != id || c.Definitions[1].ID == id ||
		c.Definitions[0].Name != "Guest" || c.Definitions[1].Text != "Signed in" {
		t.Fatalf("two definitions with one ID: %+v", c.Definitions)
	}
	run = a.runOf(t, 1)
	if got := run.Items[0].Definitions; len(got) != 2 || got[0].Text != "Not signed in" || got[1].Text != "Signed in" {
		t.Errorf("the run of two definitions with one ID: %+v", got)
	}
}

func TestADefinitionInUseCannotBeDeleted(t *testing.T) {
	a, _ := defProject(t)
	d := a.newDef(t, "Simple product", "", nil)
	for i := 1; i <= 4; i++ {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: fmt.Sprintf("Case %d", i),
			Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Simple product]]."}}}}, nil)
	}
	var e api.Error
	if st := a.do("DELETE", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, &e); st != 409 ||
		e.Error != "CHK-TC1, CHK-TC2, CHK-TC3 and 1 more mentions this definition. Remove the mentions first." {
		t.Fatalf("delete of a definition in use: %d %q", st, e.Error)
	}
	// An old version still mentions it, but the current ones do not.
	for i := 1; i <= 4; i++ {
		c := a.getCase(t, i)
		x := c.CaseContent
		x.Steps[0].Action = "Find the product."
		a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", i), api.CaseSave{BaseVersion: 1, CaseContent: x}, nil)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, nil)
	a.must(404, "GET", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, nil)
	// The old version keeps its text.
	if n := a.count(t, `select count(*) from case_version_steps where action = 'Find [[Simple product]].'`); n != 4 {
		t.Errorf("the old versions must keep their text: %d", n)
	}
}

// The model gets the definitions that a case can mention.
func TestAIGetsDefinitions(t *testing.T) {
	a, folder := defProject(t)
	a.setKey(t)
	a.newDef(t, "Simple product", "Price:\n  $10.00", nil)
	a.newDef(t, "Variable product", "Three variations", &folder.ID)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Shop",
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Open the shop."}}}}, nil)
	a.must(202, "POST", "/api/projects/CHK/cases/1/step-suggestions", api.StepRequest{Text: "Find the product."}, nil)
	a.srv.WorkAll(context.Background())
	last := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(last, "Definitions (a text mentions one with [[name]], and one key of a JSON text with [[name.key]]):\n- [[Guest]]: Not signed in\n- [[Variable product]]: Three variations\n- [[Simple product]]: Price: $10.00\n") {
		t.Errorf("the model must get the definitions of the case: %s", last)
	}
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "The shop shows prices.", FolderID: &folder.ID}, nil)
	a.srv.WorkAll(context.Background())
	if last = a.ai.sent[len(a.ai.sent)-1]; !strings.Contains(last, "- [[Variable product]]: Three variations\n- [[Simple product]]") {
		t.Errorf("a draft into the folder must get its definitions: %s", last)
	}
}

func TestBackupHasDefinitions(t *testing.T) {
	a, folder := defProject(t)
	a.newDef(t, "Simple product", "Price: $10.00", nil)
	a.newDef(t, "Variable product", "Three variations", &folder.ID)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Shop",
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Open the shop."}}}}, nil)
	var b struct {
		Definitions []api.DefinitionEntry
		Cases       []struct {
			Versions []struct{ Content api.CaseContent }
		}
	}
	a.must(200, "GET", "/api/projects/CHK/backup", nil, &b)
	if defNames(b.Definitions) != "Simple product (project), Variable product (folder)" ||
		len(b.Cases) != 1 || len(b.Cases[0].Versions[0].Content.Definitions) != 1 {
		t.Errorf("the backup: %s %+v", defNames(b.Definitions), b.Cases)
	}
}

// A folder delete takes its definitions with it. A definition that a case
// mentions stops it, as the delete of the definition does.
func TestAFolderWithDefinitionsInUse(t *testing.T) {
	a, folder := defProject(t)
	var sub api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Variable", Kind: api.FolderCase, ParentID: &folder.ID}, &sub)
	inner := a.newDef(t, "Variable product", "Three variations", &sub.ID)
	// A precondition of the folder mentions it: that goes with the folder.
	setFolderPreconds(a.client, 204, sub.ID, 0, []api.Precondition{{Text: "[[Variable product]] is in the shop.", Steps: []api.Step{}}})
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &sub.ID, CaseContent: api.CaseContent{Title: "Shop",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Variable product]]."}}}}, nil)

	var e api.Error
	a.must(409, "DELETE", fmt.Sprintf("/api/projects/CHK/folders/%d", folder.ID), nil, &e)
	if !strings.Contains(e.Error, "CHK-TC1 mentions the definition \"Variable product\"") {
		t.Errorf("the message: %q", e.Error)
	}
	// With no mention in a case, the folders go, and their definitions with them.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	c.Steps[0].Action = "Find the product."
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	a.must(204, "DELETE", fmt.Sprintf("/api/projects/CHK/folders/%d", folder.ID), nil, nil)
	a.must(404, "GET", fmt.Sprintf("/api/projects/CHK/definitions/%d", inner.ID), nil, nil)
}

// A rename must not move a mention to another definition: a text that would
// find a nearer definition with the new name refuses it.
func TestARenameThatAMentionWouldLose(t *testing.T) {
	a, folder := defProject(t)
	proj := a.newDef(t, "Simple product", "Price: $10.00", nil)
	near := a.newDef(t, "Mug", "A mug of the folder", &folder.ID)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Shop",
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Find [[Simple product]] and [[Mug]]."}}}}, nil)

	var e api.Error
	// The case has its own "Guest", and the folder has "Mug": both are nearer than the project.
	for _, to := range []string{"Guest", "mug"} {
		a.must(422, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", proj.ID), api.DefinitionInput{Name: to, Text: "Price: $10.00"}, &e)
		if e.Field != "name" || !strings.Contains(e.Error, "CHK-TC1 has a nearer definition") {
			t.Errorf("rename to %s: %+v", to, e)
		}
	}
	// The folder definition is nearer than the project: a project name is no problem for it.
	a.newDef(t, "Cup", "A cup of the project", nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", near.ID), api.DefinitionInput{Name: "Cup", Text: "A mug of the folder"}, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", proj.ID), api.DefinitionInput{Name: "Blue mug", Text: "Price: $10.00"}, nil)
	c := a.getCase(t, 1)
	if c.Steps[0].Action != "Find [[Blue mug]] and [[Cup]]." {
		t.Errorf("the step after the renames: %q", c.Steps[0].Action)
	}
}

// A new definition of a folder takes the place of the one of the project at
// once, for the current texts of the folder: the deeper one wins (owner rule).
func TestANewFolderDefinitionTakesOver(t *testing.T) {
	a, folder := defProject(t)
	proj := a.newDef(t, "Simple product", "Price: $10.00", nil)
	setFolderPreconds(a.client, 204, folder.ID, 0, []api.Precondition{{Text: "[[Simple product]] is in the shop.", Steps: []api.Step{}}})
	// Case 1 is in the folder, case 2 has its own "Simple product", case 3 is in no folder.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "In the folder",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Simple product]]."}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Own",
		Definitions: []api.Definition{{Name: "Simple product", Text: "Price: $25.00"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Find [[Simple product]]."}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "No folder",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Simple product]]."}}}}, nil)

	a.newDef(t, "Simple product", "Price: $15.00", &folder.ID)
	var d api.DefinitionDetail
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/definitions/%d", proj.ID), nil, &d)
	if len(d.UsedIn) != 1 || d.UsedIn[0].Number != 3 {
		t.Errorf("the definition of the project is used by case 3 only now: %+v", d.UsedIn)
	}
	run := a.runOf(t, 1, 2, 3)
	got := []string{}
	for _, it := range run.Items {
		texts := []string{}
		for _, x := range it.Definitions {
			texts = append(texts, x.Text)
		}
		got = append(got, strings.Join(texts, "+"))
	}
	// Case 1 has the folder definition twice (its step and the folder precondition): one entry.
	if want := []string{"Price: $15.00", "Price: $15.00+Price: $25.00", "Price: $10.00"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the definitions in the run: %v, want %v", got, want)
	}
}

// A mention can point to a key of the JSON of a definition: [[name.key]].
// The save links the definition and keeps the path; a rename and a run keep
// it too. A whole name with a dot finds its own definition.
func TestMentionsOfAJSONKey(t *testing.T) {
	a, folder := defProject(t)
	order := a.newDef(t, "Order", `{"total": 25, "items": [{"sku": "A-1"}]}`, &folder.ID)
	a.newDef(t, "Order.note", "Leave at the door", nil)

	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay [[order.total]] for [[ORDER.items.0.sku]].",
			Expected: "It shows [[order.NOTE]] and [[Unknown.total]]."}}}}, &c)
	// The name gets the letters of the definition; the path stays as it is written.
	if c.Steps[0].Action != "Pay [[Order.total]] for [[Order.items.0.sku]]." || c.Steps[0].Expected != "It shows [[Order.note]] and [[Unknown.total]]." {
		t.Fatalf("the save of the mentions: %q %q", c.Steps[0].Action, c.Steps[0].Expected)
	}
	var d api.DefinitionDetail
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/definitions/%d", order.ID), nil, &d)
	if len(d.UsedIn) != 1 || d.UsedIn[0].Number != 1 {
		t.Fatalf("a mention of a key links the definition: %+v", d.UsedIn)
	}

	// A rename keeps the paths, and leaves the mention of the definition "Order.note".
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", order.ID), api.DefinitionInput{Name: "Purchase", Text: d.Text}, nil)
	c = a.getCase(t, 1)
	if c.Steps[0].Action != "Pay [[Purchase.total]] for [[Purchase.items.0.sku]]." || c.Steps[0].Expected != "It shows [[Order.note]] and [[Unknown.total]]." {
		t.Fatalf("after the rename: %q %q", c.Steps[0].Action, c.Steps[0].Expected)
	}

	// The run names the definition with its place, and keeps the path. It lists the definition one time.
	run := a.runOf(t, 1)
	name := fmt.Sprintf("Purchase – CHK-F%d", folder.ID)
	it := run.Items[0]
	if it.Steps[0].Action != "Pay [["+name+".total]] for [["+name+".items.0.sku]]." {
		t.Errorf("the run step: %q", it.Steps[0].Action)
	}
	if len(it.Definitions) != 2 || it.Definitions[0].Name != name || it.Definitions[1].Name != "Order.note" {
		t.Errorf("the run definitions: %+v", it.Definitions)
	}

	// The bug report lists the definition of a key mention.
	var draft api.BugDraft
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/bug-draft", run.Number, it.Results[0].ID), nil, &draft)
	if !strings.Contains(draft.Body, "Definitions:\n- "+name+": ") || !strings.Contains(draft.Body, "Pay "+name+".total for") {
		t.Errorf("the bug draft:\n%s", draft.Body)
	}
}

// A default value of a parameter of a shared step can mention a definition:
// the save links it, a rename changes it, and a run gives it the run name.
func TestASharedStepDefaultMentionsADefinition(t *testing.T) {
	a, _ := defProject(t)
	d := a.newDef(t, "Simple product", "Price: $10.00", nil)
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Open",
		Steps:  []api.SharedLine{{Action: "Open {product}."}},
		Params: []api.SharedParam{{Key: "product", Type: api.ParamText, Default: "[[simple PRODUCT]]"}}}}, &sh)
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Params[0].Default != "[[Simple product]]" {
		t.Fatalf("the default must get the name of its definition: %q", sh.Params[0].Default)
	}
	var detail api.DefinitionDetail
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), nil, &detail)
	if len(detail.UsedIn) != 1 || detail.UsedIn[0].Kind != "shared_step" {
		t.Fatalf("used in: %+v", detail.UsedIn)
	}

	one := 1
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Shop page",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one}}}}, nil)
	run := a.runOf(t, 1)
	it := run.Items[0]
	if it.Defaults["product"] != "[[Simple product]]" || len(it.Definitions) != 1 || it.Definitions[0].Text != "Price: $10.00" {
		t.Fatalf("the run: %+v %+v", it.Defaults, it.Definitions)
	}

	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID), api.DefinitionInput{Name: "Plain product", Text: "Price: $10.00"}, nil)
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
	if sh.Params[0].Default != "[[Plain product]]" {
		t.Errorf("the default after the rename: %q", sh.Params[0].Default)
	}
}

// putDef changes a definition. category nil: the request has none.
func (a *app) putDef(t *testing.T, status int, d api.DefinitionDetail, name string, category *string) (out api.DefinitionDetail, e api.Error) {
	t.Helper()
	in := api.DefinitionInput{Name: name, Text: d.Text, Category: category}
	path := fmt.Sprintf("/api/projects/CHK/definitions/%d", d.ID)
	if status == 200 {
		a.must(status, "PUT", path, in, &out)
	} else {
		a.must(status, "PUT", path, in, &e)
	}
	return out, e
}

// A category is optional. It shows before the name in each text that mentions
// the definition, and each text follows a change of it, with no new version.
func TestCategoryOfADefinition(t *testing.T) {
	a, folder := defProject(t)
	d := a.newDef(t, "Blue mug", `{"price": 10}`, nil)
	if d.Category != "" {
		t.Fatalf("a new definition has no category: %q", d.Category)
	}
	var coupon api.DefinitionDetail
	a.must(201, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "save10", Category: ptr("  Coupon   code ")}, &coupon)
	if coupon.Category != "Coupon code" {
		t.Fatalf("the category is trimmed: %q", coupon.Category)
	}
	for _, bad := range []string{"A: B", "A [b]", strings.Repeat("x", 41)} {
		if _, e := a.putDef(t, 422, d, d.Name, &bad); e.Field != "category" {
			t.Errorf("category %q: %+v", bad, e)
		}
	}

	// The name alone finds a definition with a category, and the save writes the category.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Shop",
		Preconditions: []api.Precondition{{Text: "[[save10]] is active.", Steps: []api.Step{}}},
		Steps:         []api.Step{{Kind: api.StepInline, Action: "Add the [[Blue mug]].", Expected: "It costs [[Blue mug.price]]."}},
		Params:        []api.Param{{Key: "code", Type: api.ParamText}},
		Rows:          []api.DataRow{{Values: map[string]string{"code": "[[save10]]"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Open",
		Steps: []api.SharedLine{{Action: "Open the [[Blue mug]]."}}}}, nil)
	check := func(when, mug, code string) {
		t.Helper()
		c := a.getCase(t, 1)
		var sh api.SharedStep
		a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &sh)
		for got, want := range map[string]string{
			c.Preconditions[0].Text:  "[[" + code + "]] is active.",
			c.Steps[0].Action:        "Add the [[" + mug + "]].",
			c.Steps[0].Expected:      "It costs [[" + mug + ".price]].",
			c.Rows[0].Values["code"]: "[[" + code + "]]",
			sh.Steps[0].Action:       "Open the [[" + mug + "]].",
			fmt.Sprint(c.Version):    "1",
		} {
			if got != want {
				t.Errorf("%s: %q, want %q", when, got, want)
			}
		}
	}
	check("no category", "Blue mug", "Coupon code: save10")

	d, _ = a.putDef(t, 200, d, "Blue mug", ptr("Product"))
	check("a new category", "Product: Blue mug", "Coupon code: save10")
	if len(d.UsedIn) != 2 || d.History[0].Summary != "Added the category “Product”" {
		t.Errorf("after the category: %+v %+v", d.UsedIn, d.History)
	}
	// A request with no category keeps it, as an older client sends it.
	d, _ = a.putDef(t, 200, d, "Red mug", nil)
	if d.Category != "Product" {
		t.Errorf("no category must keep it: %q", d.Category)
	}
	check("a new name", "Product: Red mug", "Coupon code: save10")
	d, _ = a.putDef(t, 200, d, "Red mug", ptr("Item"))
	check("another category", "Item: Red mug", "Coupon code: save10")

	// A run and a save both work on the texts with the category. An old form still finds its definition.
	run := a.runOf(t, 1)
	it := run.Items[0]
	if it.Steps[0].Action != "Add the [[Item: Red mug]]." || len(it.Definitions) != 2 || it.Definitions[1].Name != "Item: Red mug" {
		t.Errorf("the run: %+v %+v", it.Steps, it.Definitions)
	}
	x := a.getCase(t, 1).CaseContent
	x.Title = "Shop page"
	x.Steps[0].Action = "Add the [[Product: Blue mug]]."
	var c api.Case
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: x}, &c)
	if c.Steps[0].Action != "Add the [[Item: Red mug]]." {
		t.Errorf("an old form must find its definition: %q", c.Steps[0].Action)
	}

	d, _ = a.putDef(t, 200, d, "Red mug", ptr(""))
	if c = a.getCase(t, 1); c.Steps[0].Action != "Add the [[Red mug]]." || d.History[0].Summary != "Removed the category “Item”" {
		t.Errorf("with the category removed: %q %+v", c.Steps[0].Action, d.History[0])
	}
}

// One word is one category, in any letter case; its own definition can change the letters.
// A label is used one time in a place: "A: B" is also "B" in the category "A".
func TestCategoryNames(t *testing.T) {
	a, folder := defProject(t)
	mug, cup := a.newDef(t, "Mug", "", nil), a.newDef(t, "Cup", "", nil)
	mug, _ = a.putDef(t, 200, mug, "Mug", ptr("product"))
	mug, _ = a.putDef(t, 200, mug, "Mug", ptr("Product"))
	cup, _ = a.putDef(t, 200, cup, "Cup", ptr("PRODUCT"))
	if mug.Category != "Product" || cup.Category != "Product" {
		t.Errorf("the letters of the category: %q %q", mug.Category, cup.Category)
	}
	if _, e := a.putDef(t, 422, cup, "Product: Mug", ptr("")); e.Field != "name" {
		t.Errorf("a name that is the label of another one: %+v", e)
	}
	a.must(422, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "mug", Category: ptr("Coupon")}, nil)

	// A folder definition takes the place of the one of the project with the same category and name. With another
	// category it is another object, and the linked mentions stay where they are.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Shop",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Mug]] and [[Cup]]."}}}}, nil)
	var gift, near api.DefinitionDetail
	a.must(201, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "Mug", Category: ptr("Gift"), Text: "A gift", FolderID: &folder.ID}, &gift)
	a.must(201, "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: "Cup", Category: ptr("Product"), Text: "Near", FolderID: &folder.ID}, &near)
	it := a.runOf(t, 1).Items[0]
	if want := fmt.Sprintf("Find [[Product: Mug]] and [[Product: Cup – CHK-F%d]].", folder.ID); it.Steps[0].Action != want {
		t.Errorf("the run: %q, want %q", it.Steps[0].Action, want)
	}
	// A category that would move the mentions of the project definition to the one of the folder is refused at its field.
	if _, e := a.putDef(t, 422, mug, "Mug", ptr("Gift")); e.Field != "category" || !strings.Contains(e.Error, "CHK-TC1 has a nearer definition") {
		t.Errorf("a category that a mention would lose: %+v", e)
	}
}

// The category of a case definition is part of the case: a save stores it in
// the version, and the history and a restore have it.
func TestCategoryOfACaseDefinition(t *testing.T) {
	a, _ := defProject(t)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Shop",
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Sign in as [[Guest]]."}}}}, &c)
	x := c.CaseContent
	x.Definitions[0].Category = "User"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: x}, &c)
	if c.Version != 2 || c.Definitions[0].Category != "User" || c.Steps[0].Action != "Sign in as [[User: Guest]]." {
		t.Fatalf("a category in the case: %+v %q", c.Definitions, c.Steps[0].Action)
	}
	if n := a.runOf(t, 1).Items[0].Definitions[0].Name; n != "User: Guest – CHK-TC1" {
		t.Errorf("the run name: %q", n)
	}
	x = c.CaseContent
	x.Definitions = append(x.Definitions, api.Definition{Name: "User: Guest"})
	a.must(422, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 2, CaseContent: x}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/1/restore", api.RestoreRequest{Version: 1}, &c)
	if c.Definitions[0].Category != "" || c.Steps[0].Action != "Sign in as [[Guest]]." {
		t.Errorf("restore: %+v %q", c.Definitions, c.Steps[0].Action)
	}
}

// "Product: Mug" as a name and "Mug" in the category "Product" have one label.
// A change from the one to the other is still a change of the case.
func TestACategoryFromTheNameOfACaseDefinition(t *testing.T) {
	a, _ := defProject(t)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Shop",
		Definitions: []api.Definition{{Name: "Product: Mug", Text: "Blue"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Find [[Product: Mug]]."}}}}, &c)
	x := c.CaseContent
	x.Definitions[0].Name, x.Definitions[0].Category = "Mug", "Product"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: x}, &c)
	if c.Version != 2 || c.Definitions[0].Name != "Mug" || c.Definitions[0].Category != "Product" || c.Steps[0].Action != "Find [[Product: Mug]]." {
		t.Errorf("version %d: %+v %q", c.Version, c.Definitions, c.Steps[0].Action)
	}
}

// An own definition of a case takes the place of the one of the project. When
// it gets a category and the steps come back as they were (an API client), the
// mentions stay on it. A text that changed names the one of the project.
func TestACategoryKeepsTheMentionsOfTheCase(t *testing.T) {
	a, _ := defProject(t)
	a.newDef(t, "Mug", "Of the project", nil)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Shop",
		Definitions:   []api.Definition{{Name: "Mug", Text: "Of the case"}},
		Preconditions: []api.Precondition{{Text: "[[Mug]] is in the shop.", Steps: []api.Step{}}},
		Steps: []api.Step{{Kind: api.StepInline, Action: "Find [[Mug]]."},
			{Kind: api.StepInline, Action: "Open the shop."}}}}, &c)
	x := c.CaseContent
	x.Definitions[0].Category = "Product"
	x.Steps[1].Action = "Then find [[Mug]]."
	var it api.RunItem
	a.must(200, "POST", "/api/projects/CHK/cases/preview", api.CasePreviewInput{Number: ptr(1), CaseContent: x}, &it)
	if it.Steps[0].Action != "Find [[Product: Mug – CHK-TC1]]." || it.Steps[1].Action != "Then find [[Mug]]." {
		t.Errorf("the preview: %+v", it.Steps)
	}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: x}, &c)
	if c.Preconditions[0].Text != "[[Product: Mug]] is in the shop." || c.Steps[0].Action != "Find [[Product: Mug]]." || c.Steps[1].Action != "Then find [[Mug]]." {
		t.Errorf("after the save: %+v %+v", c.Preconditions, c.Steps)
	}
}
