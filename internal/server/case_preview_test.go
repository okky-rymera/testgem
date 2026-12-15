package server_test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// previewProject makes the project CHK with the folder "Pricing" (a
// definition and a precondition), a definition of the project, the shared
// step S1 (2 lines, a secret parameter with a default) and the case TC1 in
// the folder, with 2 rows, a secret parameter and a step screenshot.
func previewProject(t *testing.T) (*app, api.Folder, api.Case) {
	t.Helper()
	a, folder := defProject(t)
	a.newDef(t, "Simple product", "Price: $10.00", nil)
	a.newDef(t, "Variable product", "Three variations", &folder.ID)
	setFolderPreconds(a.client, 204, folder.ID, 0, []api.Precondition{{Text: "[[Variable product]] exists.", Steps: []api.Step{}}})
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps:  []api.SharedLine{{Action: "Open the sign-in page."}, {Action: "Enter {pass}.", Expected: "The account page shows."}},
		Params: []api.SharedParam{{Key: "pass", Type: api.ParamSecret, Default: "hunter2"}}}}, nil)
	img := a.stepImage("CHK", "cart.png")
	one := 1
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &folder.ID, CaseContent: api.CaseContent{Title: "Cart",
		Definitions:   []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Preconditions: []api.Precondition{{Text: "A [[Guest]] visits.", Steps: []api.Step{}}},
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one},
			{Kind: api.StepInline, Action: "Add {product} with {cvc}.", Expected: "The cart shows [[Simple product]] and [[Variable product]].", Image: &img}},
		Params: []api.Param{{Key: "product", Type: api.ParamText}, {Key: "cvc", Type: api.ParamSecret}},
		Rows: []api.DataRow{
			{Values: map[string]string{"product": "[[Simple product]]", "cvc": "123"}},
			{Values: map[string]string{"product": "Hat", "cvc": "456"}}}}}, &c)
	return a, folder, a.getCase(t, c.Number)
}

func draftOf(c api.Case) api.CasePreviewInput {
	return api.CasePreviewInput{Number: &c.Number, FolderID: c.FolderID, CaseContent: c.CaseContent}
}

// The preview of the case editor shows the draft as a run would copy it, and
// saves nothing.
func TestCasePreview(t *testing.T) {
	a, folder, c := previewProject(t)
	before := a.count(t, `select count(*) from case_versions`) + a.count(t, `select count(*) from definitions`) +
		a.count(t, `select count(*) from definition_mentions`)

	in := draftOf(c)
	in.Steps[1].Action = "Add {product} to the cart."
	in.Steps = append(in.Steps, api.Step{Kind: api.StepInline, Action: "Sign out as [[Admin]]."})
	in.Definitions = append(in.Definitions, api.Definition{Name: "Admin", Text: "Role: admin"})
	var it api.RunItem
	a.must(200, "POST", "/api/projects/CHK/cases/preview", in, &it)

	vname := fmt.Sprintf("Variable product – CHK-F%d", folder.ID)
	if len(it.Preconditions) != 2 || it.Preconditions[0].Folder != "Pricing" || it.Preconditions[0].Text != "[["+vname+"]] exists." ||
		it.Preconditions[1].Text != "A [[Guest – CHK-TC1]] visits." {
		t.Fatalf("preconditions: %+v", it.Preconditions)
	}
	if len(it.Steps) != 4 || it.Steps[0].SharedTitle != "Sign in" || it.Steps[1].Expected != "The account page shows." ||
		it.Steps[2].Action != "Add {product} to the cart." || it.Steps[2].Expected != "The cart shows [[Simple product]] and [["+vname+"]]." ||
		it.Steps[2].Image == nil || it.Steps[2].Image.ID != c.Steps[1].Image.ID ||
		it.Steps[3].Action != "Sign out as [[Admin – CHK-TC1]]." {
		t.Fatalf("steps: %+v", it.Steps)
	}
	want := []api.RunDefinition{
		{Name: vname, Text: "Three variations", Level: api.DefinitionFolder, From: "Pricing"},
		{Name: "Guest – CHK-TC1", Text: "Not signed in", Level: api.DefinitionCase, From: "CHK-TC1"},
		{Name: "Simple product", Text: "Price: $10.00", Level: api.DefinitionProject},
		{Name: "Admin – CHK-TC1", Text: "Role: admin", Level: api.DefinitionCase, From: "CHK-TC1"},
	}
	if !reflect.DeepEqual(it.Definitions, want) {
		t.Errorf("definitions: %+v", it.Definitions)
	}
	if it.CaseNumber != 1 || it.CaseVersion != 1 || it.Title != "Cart" || len(it.Results) != 2 ||
		it.Results[0].Status != "untested" || it.Results[0].Values["product"] != "[[Simple product]]" || it.Results[1].Values["product"] != "Hat" ||
		it.Results[1].Values["cvc"] != "456" || it.Defaults["pass"] != "hunter2" {
		t.Errorf("item: %+v", it)
	}

	after := a.count(t, `select count(*) from case_versions`) + a.count(t, `select count(*) from definitions`) +
		a.count(t, `select count(*) from definition_mentions`)
	if after != before {
		t.Errorf("the preview must save nothing: %d rows, then %d", before, after)
	}
}

// The preview of a saved case is the item of a run started with it.
func TestCasePreviewMatchesRun(t *testing.T) {
	a, _, c := previewProject(t)
	var it api.RunItem
	a.must(200, "POST", "/api/projects/CHK/cases/preview", draftOf(c), &it)
	run := a.runOf(t, c.Number)
	got, want := it, run.Items[0]
	if !reflect.DeepEqual(got.Preconditions, want.Preconditions) || !reflect.DeepEqual(got.Steps, want.Steps) ||
		!reflect.DeepEqual(got.Params, want.Params) || !reflect.DeepEqual(got.Defaults, want.Defaults) ||
		!reflect.DeepEqual(got.Definitions, want.Definitions) {
		t.Fatalf("the preview differs from the run:\npreview %+v\nrun     %+v", got, want)
	}
	if len(got.Results) != len(want.Results) {
		t.Fatalf("results: %d, run %d", len(got.Results), len(want.Results))
	}
	for i := range got.Results {
		if !reflect.DeepEqual(got.Results[i].Values, want.Results[i].Values) || *got.Results[i].RowKey != *want.Results[i].RowKey {
			t.Errorf("row %d: %+v, run %+v", i+1, got.Results[i], want.Results[i])
		}
	}
}

// A new case, never saved: the folder of the draft gives its preconditions.
func TestCasePreviewNewCase(t *testing.T) {
	a, folder, _ := previewProject(t)
	var it api.RunItem
	a.must(200, "POST", "/api/projects/CHK/cases/preview", api.CasePreviewInput{FolderID: &folder.ID, CaseContent: api.CaseContent{
		Definitions: []api.Definition{{Name: "Guest", Text: "Not signed in"}},
		Steps:       []api.Step{{Kind: api.StepInline, Action: "Open the shop as [[Guest]]."}}}}, &it)
	if it.CaseNumber != 0 || it.CaseVersion != 0 || it.Title != "" || len(it.Preconditions) != 1 || it.Preconditions[0].Folder != "Pricing" ||
		it.Steps[0].Action != "Open the shop as [[Guest – new case]]." || len(it.Definitions) != 2 || it.Definitions[1].From != "new case" {
		t.Fatalf("new case: %+v", it)
	}
	// No data rows: one result with no values.
	if len(it.Results) != 1 || it.Results[0].RowKey != nil || len(it.Results[0].Values) != 0 {
		t.Errorf("results: %+v", it.Results)
	}

	// A title of spaces is no title yet.
	a.must(200, "POST", "/api/projects/CHK/cases/preview", api.CasePreviewInput{CaseContent: api.CaseContent{Title: "   ",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Open the shop."}}}}, &it)
	if it.Title != "" {
		t.Errorf("a blank title: %q", it.Title)
	}
}

// A precondition that was saved before its limit came in does not stop the
// preview, as it does not stop a save.
func TestCasePreviewOldPreconditions(t *testing.T) {
	a, _, _ := previewProject(t)
	if _, err := a.pool.Exec(context.Background(), `
		insert into case_version_preconds (version_id, position, text)
		select c.current_version_id, 1, $1 from test_cases c where c.number = 1`, strings.Repeat("y", 600)); err != nil {
		t.Fatal(err)
	}
	c := a.getCase(t, 1)
	if len(c.Preconditions) != 2 {
		t.Fatalf("preconditions: %d", len(c.Preconditions))
	}
	var it api.RunItem
	a.must(200, "POST", "/api/projects/CHK/cases/preview", draftOf(c), &it)
	if len(it.Preconditions) != 3 || len(it.Preconditions[2].Text) != 600 {
		t.Errorf("preconditions: %+v", it.Preconditions)
	}
}

// Secret values follow the rule of a run.
func TestCasePreviewSecrets(t *testing.T) {
	a, _, c := previewProject(t)
	lena := a.tester(t)
	vic, _ := a.member(t, "Vic", api.RoleViewer)

	var it api.RunItem
	lena.must(200, "POST", "/api/projects/CHK/cases/preview", draftOf(c), &it)
	if it.Results[0].Values["cvc"] != "123" || it.Defaults["pass"] != "hunter2" {
		t.Errorf("a tester sees the values: %v %v", it.Results[0].Values, it.Defaults)
	}
	vc := a.getCase(t, c.Number)
	vic.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", c.Number), nil, &vc)
	vic.must(200, "POST", "/api/projects/CHK/cases/preview", draftOf(vc), &it)
	if it.Results[0].Values["cvc"] != "•••" || it.Results[1].Values["cvc"] != "•••" || it.Defaults["pass"] != "•••" {
		t.Errorf("a viewer gets the mask: %v %v", it.Results[0].Values, it.Defaults)
	}
	tok := &client{t: t, base: a.base, http: &http.Client{Transport: bearer{lena.newToken()}}}
	tok.must(200, "POST", "/api/projects/CHK/cases/preview", draftOf(c), &it)
	if it.Results[0].Values["cvc"] == "123" || it.Defaults["pass"] == "hunter2" {
		t.Errorf("an API token gets no secret value: %v %v", it.Results[0].Values, it.Defaults)
	}
}

func TestCasePreviewChecks(t *testing.T) {
	a, _, c := previewProject(t)
	nine := 9
	in := draftOf(c)
	in.Steps = append(in.Steps, api.Step{Kind: api.StepShared, SharedNumber: &nine})
	a.must(422, "POST", "/api/projects/CHK/cases/preview", in, nil)

	var shared api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Steps", Kind: api.FolderShared}, &shared)
	in = draftOf(c)
	in.FolderID = &shared.ID
	a.must(422, "POST", "/api/projects/CHK/cases/preview", in, nil)

	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	var other api.Folder
	a.must(201, "POST", "/api/projects/OTH/folders", api.FolderInput{Name: "Theirs", Kind: api.FolderCase}, &other)
	in = draftOf(c)
	in.FolderID = &other.ID
	a.must(422, "POST", "/api/projects/CHK/cases/preview", in, nil)
	in = draftOf(c)
	in.FolderID = nil
	a.must(404, "POST", "/api/projects/OTH/cases/preview", in, nil)
}

// A case that uses a data set shows the rows of the data set as it is now.
func TestCasePreviewDataSet(t *testing.T) {
	a, _ := defProject(t)
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Products",
		Params: []api.Param{{Key: "product", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"product": "Hat"}}, {Values: map[string]string{"product": "Cap"}}, {Values: map[string]string{"product": "Bag"}}}}, &set)
	var it api.RunItem
	a.must(200, "POST", "/api/projects/CHK/cases/preview", api.CasePreviewInput{CaseContent: api.CaseContent{Title: "Buy", DataSetID: &set.ID,
		Steps: []api.Step{{Kind: api.StepInline, Action: "Buy {product}."}}}}, &it)
	if len(it.Results) != 3 || it.Results[2].Values["product"] != "Bag" || len(it.Params) != 1 {
		t.Fatalf("data set rows: %+v", it.Results)
	}
}
