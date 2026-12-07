package server_test

// Tests of the one-time upload links for step screenshots: an AI tool that
// connects over MCP gets a link with get_screenshot_upload_link, sends the
// picture there with no sign-in, and saves the step with the ID.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
)

// sendToLink posts a picture to an upload link with no session and no token,
// as curl does. The link has the public address of the server; the request
// goes to the test server. It gives the status, the message and the answer.
func sendToLink(t *testing.T, base, link, name string, data []byte) (int, string, api.StepImage) {
	t.Helper()
	path := strings.TrimPrefix(link, "http://localhost")
	if path == link || !strings.HasPrefix(path, "/api/step-image-uploads/") {
		t.Fatalf("the link %q is not an upload link of the public address", link)
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	form.Close()
	req, _ := http.NewRequest("POST", base+path, &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		api.StepImage
		Error string `json:"error"`
	}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out.Error, out.StepImage
}

// An AI tool adds a step screenshot over MCP: a link, the upload, the save.
func TestMCPScreenshotUploadLink(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	// A secret value that is in each link ("localhost") must not change the
	// link or the command in the answer of the tool.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{
			{Kind: api.StepInline, Action: "Open the cart.", Expected: "The cart shows."},
			{Kind: api.StepInline, Action: "Pay with {host}.", Expected: "The order is paid."},
		},
		Params: []api.Param{{Key: "host", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"host": "localhost"}}}}}, nil)
	tester, _ := a.member(t, "Tara", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())

	var link api.StepImageLink
	before := time.Now()
	m.must("get_screenshot_upload_link", map[string]any{"project": "CHK"}, &link)
	if !strings.HasPrefix(link.URL, "http://localhost/api/step-image-uploads/") {
		t.Fatalf("the link is %q, want an address of the public address with the token", link.URL)
	}
	if !strings.Contains(link.Command, "'"+link.URL+"'") || !strings.Contains(link.Command, `-F "file=@`) {
		t.Fatalf("the command %q does not send a file to the link", link.Command)
	}
	if life := link.ExpiresAt.Sub(before); life < 14*time.Minute || life > 16*time.Minute {
		t.Fatalf("the link works for %v, want 15 minutes", life)
	}
	if link.MaxBytes != 10<<20 {
		t.Fatalf("max_bytes is %d, want 10 MB", link.MaxBytes)
	}

	// A file that is not a picture is refused, and the link still works.
	if got, msg, _ := sendToLink(t, a.base, link.URL, "notes.txt", []byte("hello")); got != 415 {
		t.Fatalf("a text file: status %d %q, want 415", got, msg)
	}
	got, msg, img := sendToLink(t, a.base, link.URL, "cart.png", pngBytes)
	if got != 201 || img.ID == "" || img.Name != "cart.png" || img.ContentType != "image/png" {
		t.Fatalf("the upload: status %d %q %+v, want 201 with the screenshot", got, msg, img)
	}
	// One link takes one picture.
	if got, msg, _ := sendToLink(t, a.base, link.URL, "again.png", pngBytes); got != 409 || !strings.Contains(msg, "used already") {
		t.Fatalf("a second upload to the link: status %d %q, want 409", got, msg)
	}

	// The save of the step with the ID makes a version with the screenshot.
	var c api.Case
	m.must("get_case", map[string]any{"project": "CHK", "number": 1}, &c)
	c.Steps[0].Image = &api.StepImage{ID: img.ID}
	m.must("save_case", map[string]any{"project": "CHK", "number": 1, "body": api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}}, &c)
	var saved api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &saved)
	if saved.Version != 2 || imgID(saved.Steps[0].Image) != img.ID || saved.Steps[0].Image.Name != "cart.png" {
		t.Fatalf("after the save: version %d, image %+v, want version 2 with the uploaded screenshot", saved.Version, saved.Steps[0].Image)
	}
	if code, kind, body := a.get("/api/projects/CHK/step-images/" + img.ID); code != 200 || kind != "image/png" || !bytes.Equal(body, pngBytes) {
		t.Fatalf("the file of the screenshot: status %d %s", code, kind)
	}
	var by int64
	if err := a.pool.QueryRow(ctx, `select created_by from step_images where id = $1`, img.ID).Scan(&by); err != nil {
		t.Fatal(err)
	}
	var taraID int64
	a.pool.QueryRow(ctx, `select id from users where name = 'Tara'`).Scan(&taraID)
	if by != taraID {
		t.Fatalf("the screenshot was added by member %d, want the member of the link (%d)", by, taraID)
	}
}

// A link that someone changed, made up or that is too old does not work, and
// a member who cannot add screenshots any more cannot use one.
func TestScreenshotUploadLinkRefusals(t *testing.T) {
	a := closedProject(t) // CHK is for its members only
	tester, testerID := a.member(t, "Tara", api.RoleTester)
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members",
		Members: []api.ProjectMemberSet{{UserID: testerID, Role: api.RoleTester}}}, nil)
	newLink := func() string {
		var l api.StepImageLink
		tester.must(201, "POST", "/api/projects/CHK/step-images/links", nil, &l)
		return l.URL
	}

	link := newLink()
	token := link[strings.LastIndex(link, "/")+1:]
	changed := []byte(token)
	changed[len(changed)/2] ^= 1
	for name, bad := range map[string]string{
		"a changed link": strings.TrimSuffix(link, token) + string(changed),
		"a made-up link": "http://localhost/api/step-image-uploads/bm90LWEtbGluaw",
		"no link at all": "http://localhost/api/step-image-uploads/x",
	} {
		if got, msg, _ := sendToLink(t, a.base, bad, "a.png", pngBytes); got != 404 || !strings.Contains(msg, "not valid") {
			t.Errorf("%s: status %d %q, want 404", name, got, msg)
		}
	}

	restore := server.SetUploadLinkLife(-time.Second)
	old := newLink()
	restore()
	if got, msg, _ := sendToLink(t, a.base, old, "a.png", pngBytes); got != 410 || !strings.Contains(msg, "expired") {
		t.Fatalf("an expired link: status %d %q, want 410", got, msg)
	}

	// A viewer gets no link. A member who became a viewer after the link was
	// made, or who lost the project, or who was turned off, cannot use it.
	viewer, viewerID := a.member(t, "Vera", api.RoleViewer)
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{
		{UserID: testerID, Role: api.RoleTester}, {UserID: viewerID, Role: api.RoleViewer}}}, nil)
	if got := viewer.do("POST", "/api/projects/CHK/step-images/links", nil, nil); got != 403 {
		t.Fatalf("a viewer asks for a link: status %d, want 403", got)
	}
	setRole := func(role api.Role) {
		a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{
			{UserID: testerID, Role: role}}}, nil)
	}
	link = newLink()
	setRole(api.RoleViewer)
	if got, msg, _ := sendToLink(t, a.base, link, "a.png", pngBytes); got != 403 || !strings.Contains(msg, "cannot add screenshots") {
		t.Fatalf("the member is a viewer now: status %d %q, want 403", got, msg)
	}
	setRole(api.RoleTester)
	link = newLink()
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members"}, nil)
	if got, _, _ := sendToLink(t, a.base, link, "a.png", pngBytes); got != 403 {
		t.Fatalf("the member lost the project: status %d, want 403", got)
	}
	setRole(api.RoleTester)
	link = newLink()
	off := true
	a.must(200, "PATCH", fmt.Sprint("/api/users/", testerID), api.UserUpdate{Disabled: &off}, nil)
	if got, _, _ := sendToLink(t, a.base, link, "a.png", pngBytes); got != 403 {
		t.Fatalf("the member is turned off: status %d, want 403", got)
	}
	var count int
	a.pool.QueryRow(ctx, `select count(*) from step_images`).Scan(&count)
	if count != 0 {
		t.Fatalf("%d screenshots were stored, want none", count)
	}
}
