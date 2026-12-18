package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// sendFile posts a form with one file. It gives the status and decodes the answer into out.
func (c *client) sendFile(path, name string, data []byte, out any) int {
	c.t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		c.t.Fatal(err)
	}
	part.Write(data)
	form.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode < 300 {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			c.t.Fatal(err)
		}
	}
	return res.StatusCode
}

// stepImage uploads a step screenshot to the project and fails the test on an error.
func (c *client) stepImage(key, name string) api.StepImage {
	c.t.Helper()
	var img api.StepImage
	if got := c.sendFile("/api/projects/"+key+"/step-images", name, pngBytes, &img); got != 201 {
		c.t.Fatalf("upload of the step screenshot %s: status %d", name, got)
	}
	return img
}

// get gives the status, the type and the body of a GET.
func (c *client) get(path string) (int, string, []byte) {
	c.t.Helper()
	res, err := c.http.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header.Get("Content-Type"), body
}

func imgID(img *api.StepImage) string {
	if img == nil {
		return ""
	}
	return img.ID
}

// A step of a case can have one screenshot. Only a picture of 10 MB or less
// goes up, and a save takes only a screenshot of the same project.
func TestStepScreenshotOfACase(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Mobile", Key: "MOB"}, nil)
	viewer, _ := a.member(t, "Vera", api.RoleViewer)

	// The checks of the upload.
	if got := a.sendFile("/api/projects/CHK/step-images", "notes.png", []byte("plain text, not a picture"), nil); got != http.StatusUnsupportedMediaType {
		t.Errorf("a file that is not a picture: status %d, want 415", got)
	}
	big := append(append([]byte{}, pngBytes...), make([]byte, 10<<20)...)
	if got := a.sendFile("/api/projects/CHK/step-images", "big.png", big, nil); got != http.StatusRequestEntityTooLarge {
		t.Errorf("a picture of more than 10 MB: status %d, want 413", got)
	}
	if got := viewer.sendFile("/api/projects/CHK/step-images", "v.png", pngBytes, nil); got != http.StatusForbidden {
		t.Errorf("a viewer must not upload: status %d", got)
	}

	img := a.stepImage("CHK", `C:\shots\cart.png`)
	if img.Name != "cart.png" || img.ContentType != "image/png" || img.Size != int64(len(pngBytes)) {
		t.Fatalf("the stored screenshot: %+v", img)
	}
	// The name, the type and the size come from the server, not from the request.
	sent := api.StepImage{ID: img.ID, Name: "other.gif", ContentType: "image/gif", Size: 1}
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Open the cart.", Expected: "The cart shows.", Image: &sent}, {Kind: api.StepInline, Action: "Pay."}}}}, &c)
	if c.Steps[0].Image == nil || *c.Steps[0].Image != img || c.Steps[1].Image != nil {
		t.Fatalf("the steps after the save: %+v", c.Steps)
	}

	// Each member of the project gets the file; another project does not have it.
	if code, kind, body := viewer.get("/api/projects/CHK/step-images/" + img.ID); code != 200 || kind != "image/png" || !bytes.Equal(body, pngBytes) {
		t.Errorf("the file for a viewer: %d %s", code, kind)
	}
	if code, _, _ := a.get("/api/projects/MOB/step-images/" + img.ID); code != 404 {
		t.Errorf("the file through another project: status %d, want 404", code)
	}
	other := a.stepImage("MOB", "mobile.png")
	c.Steps[1].Image = &other
	a.must(422, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	c.Steps[1].Image = &api.StepImage{ID: "not-an-id"}
	a.must(422, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	c.Steps[1].Image = nil

	// A save with the same screenshot makes no version; a new one does, and so does a remove.
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if c.Version != 1 {
		t.Fatalf("a save with no change made version %d", c.Version)
	}
	second := a.stepImage("CHK", "cart.png") // the same name, another picture
	c.Steps[0].Image = &second
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	c.Steps[0].Image = nil
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if c.Version != 3 {
		t.Fatalf("a new screenshot and a remove must each make a version: at version %d", c.Version)
	}
	var versions []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &versions)
	byVersion := map[int]api.Version{}
	for _, v := range versions {
		byVersion[v.Version] = v
	}
	changed, removed := byVersion[2].Changes, byVersion[3].Changes
	if len(changed) != 1 || changed[0].Field != "Step 1 · screenshot" || imgID(changed[0].OldImage) != img.ID || imgID(changed[0].NewImage) != second.ID {
		t.Errorf("the change of a screenshot in the history: %+v", changed)
	}
	if len(removed) != 1 || removed[0].Old != "cart.png" || removed[0].NewImage != nil {
		t.Errorf("the remove of a screenshot in the history: %+v", removed)
	}
	// An old version keeps its screenshot.
	if n := a.count(t, `select count(*) from case_version_steps s join case_versions v on v.id = s.version_id where v.version = 1 and s.image_id = $1`, img.ID); n != 1 {
		t.Errorf("version 1 lost its screenshot")
	}

	// A shared step in a case has no screenshot of its own: its lines have them.
	line := a.stepImage("CHK", "signed-in.png")
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps: []api.SharedLine{{Action: "Sign in.", Expected: "The home page shows.", Image: &line}}}}, nil)
	c.Steps = append(c.Steps, api.Step{Kind: api.StepShared, SharedNumber: one(1), Image: &second})
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	c = api.Case{} // a decode into the old value keeps a field that the answer leaves out
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Steps[2].Image != nil || c.Steps[2].Shared == nil || imgID(c.Steps[2].Shared.Steps[0].Image) != line.ID {
		t.Errorf("the shared step in the case: %+v", c.Steps[2])
	}
}

// A line of a shared step, a setup step of a precondition of a case and a
// setup step of a folder can have a screenshot too.
func TestStepScreenshotOfSharedAndSetupSteps(t *testing.T) {
	a, checkout, _ := precondProject(t)
	line := a.stepImage("CHK", "home.png")
	var x api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &x)
	x.Steps[0].Image = &line
	a.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: x.Version, SharedContent: x.SharedContent}, &x)
	if x.Version != 2 || imgID(x.Steps[0].Image) != line.ID {
		t.Fatalf("a new screenshot of a line must make a version: v%d %+v", x.Version, x.Steps)
	}
	// The same screenshot again: no version.
	a.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: x.Version, SharedContent: x.SharedContent}, &x)
	if x.Version != 2 {
		t.Errorf("a save with no change made v%d", x.Version)
	}

	setup := a.stepImage("CHK", "card.png")
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	c.Preconditions[0].Steps[0].Image = &setup
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if imgID(c.Preconditions[0].Steps[0].Image) != setup.ID || c.Version != 2 {
		t.Fatalf("the setup step of the case: v%d %+v", c.Version, c.Preconditions)
	}
	var versions []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &versions)
	if ch := versions[0].Changes; len(ch) != 1 || ch[0].Field != "Precondition 1 · setup step 1 · screenshot" || imgID(ch[0].NewImage) != setup.ID {
		t.Errorf("the history of a setup screenshot: %+v", ch)
	}

	shop := a.stepImage("CHK", "shop.png")
	setFolderPreconds(a.client, 204, checkout, 0, []api.Precondition{{Text: "The shop is open.",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Open the shop.", Image: &shop}}}})
	if f := folderOf(t, a.client, checkout); len(f.Preconditions) != 1 || imgID(f.Preconditions[0].Steps[0].Image) != shop.ID {
		t.Fatalf("the setup step of the folder: %+v", f.Preconditions)
	}
	// The same list with the same screenshot is no change; a remove is one.
	f := folderOf(t, a.client, checkout)
	setFolderPreconds(a.client, 204, checkout, f.PreconditionsRev, f.Preconditions)
	if got := folderOf(t, a.client, checkout).PreconditionsRev; got != f.PreconditionsRev {
		t.Errorf("a save with no change counted up the list: %d", got)
	}
	f.Preconditions[0].Steps[0].Image = nil
	setFolderPreconds(a.client, 204, checkout, f.PreconditionsRev, f.Preconditions)
	if got := folderOf(t, a.client, checkout); got.PreconditionsRev != f.PreconditionsRev+1 || got.Preconditions[0].Steps[0].Image != nil {
		t.Errorf("the remove of the screenshot of a folder setup step: %+v", got)
	}

	// The screenshots are used: the cleanup keeps them.
	a.pool.Exec(ctx, `update step_images set created_at = created_at - interval '2 days'`)
	a.srv.CleanStepImages(ctx)
	if n := a.count(t, `select count(*) from step_images`); n != 3 {
		t.Errorf("the cleanup removed a used screenshot: %d left, want 3", n)
	}
}

// A run copies the screenshot of each step. A tester adds screenshots of
// what they saw to one step of one data row.
func TestStepScreenshotsInARun(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	expected := a.stepImage("CHK", "confirmed.png")
	line := a.stepImage("CHK", "signed-in.png")
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps: []api.SharedLine{{Action: "Sign in.", Image: &line}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: one(1)}, {Kind: api.StepInline, Action: "Pay.", Expected: "The order is confirmed.", Image: &expected}}}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	it := run.Items[0]
	if len(it.Steps) != 2 || imgID(it.Steps[0].Image) != line.ID || imgID(it.Steps[1].Image) != expected.ID {
		t.Fatalf("the steps of the run: %+v", it.Steps)
	}
	result := it.Results[0].ID
	path := fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/attachments", run.Number, result)

	var shot api.Attachment
	if got := a.sendFile(path+"?step=2", "what-i-saw.png", pngBytes, &shot); got != 201 || shot.Step == nil || *shot.Step != 2 {
		t.Fatalf("a screenshot of step 2: status %d, %+v", got, shot)
	}
	if got := a.sendFile(path+"?step=2", "second.png", pngBytes, nil); got != 201 {
		t.Fatalf("a second screenshot of the same step: status %d", got)
	}
	if got := a.sendFile(path+"?step=3", "x.png", pngBytes, nil); got != 400 {
		t.Errorf("a step that the case does not have: status %d, want 400", got)
	}
	if got := a.sendFile(path+"?step=0", "x.png", pngBytes, nil); got != 400 {
		t.Errorf("step 0: status %d, want 400", got)
	}
	if got := a.sendFile(path+"?step=1", "log.txt", []byte("a log, not a picture"), nil); got != http.StatusUnsupportedMediaType {
		t.Errorf("a text file on a step: status %d, want 415", got)
	}
	// A file of the whole result has no step.
	a.upload(t, "CHK", run.Number, result, "trace.zip", []byte("PK\x03\x04 a zip"))

	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	steps := map[string]int{}
	for _, f := range run.Items[0].Results[0].Attachments {
		n := 0
		if f.Step != nil {
			n = *f.Step
		}
		steps[f.Name] = n
	}
	if len(steps) != 3 || steps["what-i-saw.png"] != 2 || steps["second.png"] != 2 || steps["trace.zip"] != 0 {
		t.Fatalf("the files of the result: %v", steps)
	}
	if code, kind, _ := a.get("/api/attachments/" + shot.ID); code != 200 || kind != "image/png" {
		t.Errorf("the file of a step screenshot: %d %s", code, kind)
	}

	// A Playwright result takes no step screenshot of a person. The run stays open: one shard of two reported.
	if st, _ := a.report(t, "CHK", api.PlaywrightReport{RunKey: "gh-77", Shard: 1, ShardTotal: 2, Tests: []api.PlaywrightTest{
		{Title: "pay", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Browser: "chromium", Status: "failed"}}}); st != 200 {
		t.Fatalf("the report: status %d", st)
	}
	var ci api.Run
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number+1), nil, &ci)
	if ci.Status != "open" || len(ci.Items) != 1 || ci.Items[0].Results[0].Source != "playwright" {
		t.Fatalf("the CI run: %s, %+v", ci.Status, ci.Items)
	}
	ciPath := fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/attachments?step=1", ci.Number, ci.Items[0].Results[0].ID)
	if got := a.sendFile(ciPath, "by-hand.png", pngBytes, nil); got != http.StatusConflict {
		t.Errorf("a screenshot of a person on a Playwright result: status %d, want 409", got)
	}

	// A closed run takes no more screenshots.
	a.must(200, "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/close", run.Number), map[string]any{}, nil)
	if got := a.sendFile(path+"?step=2", "late.png", pngBytes, nil); got != http.StatusConflict {
		t.Errorf("a screenshot in a closed run: status %d, want 409", got)
	}
	// The files of a closed run stay: a delete is refused, for a step screenshot and for a file of the result.
	a.must(http.StatusConflict, "DELETE", "/api/attachments/"+shot.ID, nil, nil)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if n := len(run.Items[0].Results[0].Attachments); n != 3 {
		t.Errorf("a closed run has %d files after the refused delete, want 3", n)
	}
	// A new version of the case does not change the run.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	c.Steps[1].Image = nil
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	if imgID(run.Items[0].Steps[1].Image) != expected.ID {
		t.Errorf("the run lost the screenshot of the case version that it copied")
	}
}

// An upload that no save used goes away after a day, with its file. A used
// one stays. The delete of a project removes its screenshots.
func TestStepScreenshotCleanup(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	used := a.stepImage("CHK", "used.png")
	fresh := a.stepImage("CHK", "fresh.png")
	old := a.stepImage("CHK", "old.png")
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay.", Image: &used}}}}, nil)
	if _, err := a.pool.Exec(ctx, `update step_images set created_at = created_at - interval '25 hours' where id <> $1`, fresh.ID); err != nil {
		t.Fatal(err)
	}
	a.srv.CleanStepImages(ctx)
	exists := func(id string) bool {
		_, err := os.Stat(a.srv.FilePath(id))
		return err == nil
	}
	if code, _, _ := a.get("/api/projects/CHK/step-images/" + old.ID); code != 404 || exists(old.ID) {
		t.Errorf("an old upload that no save used must go away with its file: status %d", code)
	}
	for _, img := range []api.StepImage{used, fresh} {
		if code, _, _ := a.get("/api/projects/CHK/step-images/" + img.ID); code != 200 || !exists(img.ID) {
			t.Errorf("%s must stay: status %d", img.Name, code)
		}
	}

	a.must(204, "DELETE", "/api/projects/CHK?confirm=Checkout%20Web", nil, nil)
	if exists(used.ID) || exists(fresh.ID) {
		t.Errorf("the delete of the project must remove the files of its screenshots")
	}
}

// The AI and an outside AI tool do not handle pictures: a step that keeps its
// action keeps its screenshot. A person who saves a step with no screenshot
// removes it.
func TestStepScreenshotKeptOnRewrites(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	img := a.stepImage("CHK", "cart.png")
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Open the cart.", Expected: "The cart shows.", Image: &img}, {Kind: api.StepInline, Action: "Pay."}}}}, &c)

	m := connectMCP(t, a.base, a.newToken())
	// The tool sends new steps with no screenshot: a new first step, the
	// same action with another expected result, and a changed last step.
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": map[string]any{"base_version": 1, "title": "Pay", "priority": "medium",
		"tags": []string{}, "preconditions": []any{}, "params": []any{}, "rows": []any{}, "owner_id": nil, "data_set_id": nil, "data_set_name": "",
		"steps": []map[string]any{
			{"kind": "inline", "action": "Sign in.", "expected": ""},
			{"kind": "inline", "action": "open the  cart.", "expected": "The cart shows 2 items."},
			{"kind": "inline", "action": "Pay with a card.", "expected": ""},
		}}}, nil)
	c = api.Case{} // a decode into the old value keeps a field that the answer leaves out
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 2 || c.Steps[0].Image != nil || imgID(c.Steps[1].Image) != img.ID || c.Steps[2].Image != nil {
		t.Fatalf("after the save of the tool: v%d %+v", c.Version, c.Steps)
	}
	text := m.must("get_case", map[string]any{"project": "CHK", "number": 1}, nil)
	if !strings.Contains(text, img.ID) {
		t.Errorf("get_case must show that the step has a screenshot")
	}

	// A person removes the screenshot.
	c.Steps[1].Image = nil
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, &c)
	if c.Steps[1].Image != nil {
		t.Errorf("the save of a person must remove the screenshot")
	}
}

// A screenshot whose file name holds a secret value shows as "[secret]" over
// MCP. A save of the tool that sends the case back as it read it still works,
// and the stored name stays.
func TestStepScreenshotWithASecretInItsName(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	img := a.stepImage("CHK", "acme-prod-login.png")
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
		Params: []api.Param{{Key: "pw", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"pw": "acme-prod"}}},
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Sign in with {pw}.", Expected: "The menu shows.", Image: &img}}}}, nil)

	m := connectMCP(t, a.base, a.newToken())
	var c api.Case
	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	if c.Steps[0].Image == nil || c.Steps[0].Image.Name != "[secret]-login.png" {
		t.Fatalf("the screenshot over MCP: %+v", c.Steps[0].Image)
	}
	c.Title = "Sign in with a password"
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, nil)

	c = api.Case{}
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Version != 2 || c.Title != "Sign in with a password" || c.Steps[0].Image == nil || c.Steps[0].Image.Name != "acme-prod-login.png" {
		t.Fatalf("after the save of the tool: v%d %q %+v", c.Version, c.Title, c.Steps[0].Image)
	}
}

// "Make a shared step" gives each line the screenshot of the first case that
// has one. A case whose own screenshot differs says so in its new version.
func TestStepScreenshotOfARepeatedStep(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	form := a.stepImage("CHK", "form.png")
	menu := a.stepImage("CHK", "menu.png")
	other := a.stepImage("CHK", "other-menu.png")
	mk := func(title string, first, second *api.StepImage) {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Steps: []api.Step{
			{Kind: api.StepInline, Action: "Open the login page.", Expected: "The sign-in form is shown.", Image: first},
			{Kind: api.StepInline, Action: "Enter the email and the password.", Expected: "The account menu shows the name.", Image: second},
			{Kind: api.StepInline, Action: title + "."},
		}}}, nil)
	}
	mk("Pay", nil, &menu)
	mk("Refund", &form, &other)
	mk("Search", nil, nil)

	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 {
		t.Fatalf("the proposal: %+v", in.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[0].ID), nil, nil)
	var shared api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &shared)
	if imgID(shared.Steps[0].Image) != form.ID || imgID(shared.Steps[1].Image) != menu.ID {
		t.Fatalf("the screenshots of the shared step: %+v", shared.Steps)
	}
	summary := func(n int) string {
		var vs []api.Version
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/versions", n), nil, &vs)
		for _, v := range vs {
			if v.Current {
				return v.Summary
			}
		}
		return ""
	}
	if got := summary(2); !strings.Contains(got, "another screenshot for step 2") {
		t.Errorf("CHK-2 lost its screenshot of step 2 with no word: %q", got)
	}
	for _, n := range []int{1, 3} {
		if got := summary(n); strings.Contains(got, "screenshot") {
			t.Errorf("CHK-%d lost no screenshot, but its version says so: %q", n, got)
		}
	}
}
