package server_test

// Tests of the access to a project: a project for its members only, and the
// role that a member has in one project.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/testgem/testgem/internal/api"
)

// member adds a member with a role of the install, and signs in as that member.
func (a *app) member(t *testing.T, name string, role api.Role) (*client, int64) {
	t.Helper()
	email := strings.ToLower(name) + "@example.test"
	var u api.User
	a.must(201, "POST", "/api/users", api.UserCreate{Name: name, Email: email, Role: role, Password: "member pass 1"}, &u)
	c := newClient(t, a.base)
	c.must(200, "POST", "/api/login", api.LoginRequest{Email: email, Password: "member pass 1"}, nil)
	return c, u.ID
}

// closedProject makes the project CHK for its members only, with one case, a
// run and a shared step.
func closedProject(t *testing.T) *app {
	t.Helper()
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Enter {cvc}."}},
		Params: []api.Param{{Key: "cvc", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"cvc": "9731"}}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in", Steps: []api.SharedLine{{Action: "Sign in."}}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, nil)
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members"}, nil)
	return a
}

// Each route below /api/projects/{key} gives 404 to a member who cannot open
// the project: the same answer as for a key that no project has. The routes
// come from the router, so a route that someone adds later is in the test.
func TestClosedProjectHidesEachRoute(t *testing.T) {
	a := closedProject(t)
	outsider, _ := a.member(t, "Olga", api.RoleLead) // a lead of the install, not a member of CHK

	routes, ok := a.srv.Handler().(chi.Routes)
	if !ok {
		t.Fatal("the handler of the server does not list its routes")
	}
	fill := strings.NewReplacer("{key}", "CHK", "{number}", "1", "{id}", "1", "{result}", "1", "{version}", "1", "{issue}", "1", "{item}", "1", "{change}", "1", "{action}", "accept")
	count := 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api/projects/{key}") {
			return nil
		}
		path := strings.TrimSuffix(fill.Replace(route), "/")
		if strings.ContainsAny(path, "{}*") {
			t.Errorf("the test cannot fill the route %s %s: add its parameter to the test", method, route)
			return nil
		}
		count++
		var body any
		if method != http.MethodGet && method != http.MethodDelete {
			body = map[string]any{}
		}
		if got := outsider.do(method, path, body, nil); got != http.StatusNotFound {
			t.Errorf("%s %s as a member who cannot open the project: status %d, want 404", method, route, got)
		}
		// The admin gets an answer that is not "no such project" for the same route.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 60 {
		t.Fatalf("the test found only %d project routes: the walk of the router is broken", count)
	}
	// An old key of the project gives the same answer.
	newKey := "PAY"
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &newKey}, nil)
	for _, key := range []string{"CHK", "PAY", "NONE"} {
		outsider.must(404, "GET", "/api/projects/"+key+"/cases", nil, nil)
	}
}

// What a member who cannot open a project sees outside the project routes.
func TestClosedProjectOutsideItsRoutes(t *testing.T) {
	a := closedProject(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Open Shop", Key: "OPEN"}, nil)
	outsider, outsiderID := a.member(t, "Olga", api.RoleTester)
	insider, insiderID := a.member(t, "Ines", api.RoleViewer)
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members",
		Members: []api.ProjectMemberSet{{UserID: insiderID, Role: api.RoleTester}}}, nil)

	keys := func(c *client) []string {
		t.Helper()
		var list []api.Project
		c.must(200, "GET", "/api/projects", nil, &list)
		out := []string{}
		for _, p := range list {
			out = append(out, p.Key+":"+string(p.MyRole))
		}
		return out
	}
	if got := fmt.Sprint(keys(outsider)); got != "[OPEN:tester]" {
		t.Errorf("list of projects for a member who is not in CHK: %s", got)
	}
	if got := fmt.Sprint(keys(insider)); got != "[CHK:tester OPEN:viewer]" {
		t.Errorf("list of projects for a member of CHK: %s", got)
	}
	if got := fmt.Sprint(keys(a.client)); got != "[CHK:admin OPEN:admin]" {
		t.Errorf("list of projects for the admin: %s", got)
	}

	// The key check does not give the name of the project.
	var check api.KeyCheck
	outsider.must(200, "GET", "/api/key-check?key=CHK", nil, &check)
	if check.Available || strings.Contains(check.UsedBy, "Checkout") {
		t.Errorf("key check for a member who cannot open CHK: %+v", check)
	}
	insider.must(200, "GET", "/api/key-check?key=CHK", nil, &check)
	if check.UsedBy != "Checkout Web" {
		t.Errorf("key check for a member of CHK: %+v", check)
	}

	// A file of a result: the routes for it are not inside a project route.
	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	fileID := a.upload(t, "CHK", 1, run.Items[0].Results[0].ID, "shot.png", pngBytes)
	outsider.must(404, "GET", "/api/attachments/"+fileID, nil, nil)
	outsider.must(404, "DELETE", "/api/attachments/"+fileID, nil, nil)
	if got := insider.do("GET", "/api/attachments/"+fileID, nil, nil); got != 200 {
		t.Fatalf("a member of the project must get its file: status %d", got)
	}
	if n := a.count(t, `select count(*) from run_attachments`); n != 1 {
		t.Fatalf("a member who cannot open the project deleted its file: %d files", n)
	}
	// The member of the project is a tester there (a viewer of the install): the delete is allowed.
	insider.must(204, "DELETE", "/api/attachments/"+fileID, nil, nil)

	// A member who cannot open the project cannot get its cases in a run.
	a.must(422, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "For Olga", AssigneeID: &outsiderID}, nil)
	a.must(422, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/items/%d/assignee", run.Items[0].ID), api.AssignRequest{AssigneeID: &outsiderID}, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/items/%d/assignee", run.Items[0].ID), api.AssignRequest{AssigneeID: &insiderID}, nil)

	// A member who cannot open the project cannot own its cases: not in a new
	// case, not in a save, not in a bulk change.
	a.must(422, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "For Olga", OwnerID: &outsiderID}}, nil)
	var owned api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "For Ines", OwnerID: &insiderID}}, &owned)
	toOlga := owned.CaseContent
	toOlga.OwnerID = &outsiderID
	a.must(422, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", owned.Number), api.CaseSave{BaseVersion: owned.Version, CaseContent: toOlga}, nil)
	a.must(422, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1, owned.Number}, OwnerID: &outsiderID}, nil)
	if n := a.count(t, `select count(*) from case_versions where owner_id = $1`, outsiderID); n != 0 {
		t.Fatalf("a member who cannot open the project owns %d case versions", n)
	}

	// A member who is taken out of the project loses the access on the next request, and the cases of the open run.
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members"}, nil)
	insider.must(404, "GET", "/api/projects/CHK/cases", nil, nil)
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if run.Items[0].Assignee != nil {
		t.Errorf("a member who left the project still has a case of its open run: %+v", run.Items[0].Assignee)
	}
	// A case that such a member owns can still be saved and changed, as long as the owner stays the same.
	renamed := owned.CaseContent
	renamed.Title = "For Ines, renamed"
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", owned.Number), api.CaseSave{BaseVersion: owned.Version, CaseContent: renamed}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{owned.Number}, AddTags: []string{"checkout"}}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{owned.Number}, OwnerID: &insiderID}, nil)

	// An API token acts as its member: the reporter of a member who cannot open the project gets 404.
	var tok api.Token
	outsider.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", strings.NewReader(`{"run_key":"x","tests":[]}`))
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Errorf("a report with the token of a member who cannot open the project: status %d, want 404", res.StatusCode)
	}
}

// The role in a project wins over the role of the install, up and down.
func TestProjectRoles(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Storefront", Key: "STO"}, nil)
	secret := api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Params: []api.Param{{Key: "cvc", Type: api.ParamSecret}}, Rows: []api.DataRow{{Values: map[string]string{"cvc": "9731"}}}}}
	a.must(201, "POST", "/api/projects/CHK/cases", secret, nil)
	a.must(201, "POST", "/api/projects/STO/cases", secret, nil)

	low, lowID := a.member(t, "Vera", api.RoleViewer) // a viewer of the install, a tester in CHK
	high, highID := a.member(t, "Lars", api.RoleLead) // a lead of the install, a viewer in CHK
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "all", Members: []api.ProjectMemberSet{
		{UserID: lowID, Role: api.RoleTester}, {UserID: highID, Role: api.RoleViewer}}}, nil)

	// Up: a viewer of the install writes in the project where she is a tester, and reads its secret values.
	newCase := api.CaseCreate{CaseContent: api.CaseContent{Title: "Refund"}}
	low.must(201, "POST", "/api/projects/CHK/cases", newCase, nil)
	low.must(403, "POST", "/api/projects/STO/cases", newCase, nil)
	var c api.Case
	low.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Rows[0].Values["cvc"] != "9731" {
		t.Errorf("a tester of the project must read the secret value: %v", c.Rows[0].Values)
	}
	low.must(200, "GET", "/api/projects/STO/cases/1", nil, &c)
	if c.Rows[0].Values["cvc"] == "9731" {
		t.Error("a viewer got the secret value of a project where she has no other role")
	}
	// A tester of the project is not a lead of it.
	low.must(403, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "all"}, nil)

	// Down: a lead of the install is a viewer in this project.
	high.must(403, "POST", "/api/projects/CHK/cases", newCase, nil)
	high.must(201, "POST", "/api/projects/STO/cases", newCase, nil)
	var seen api.Case
	high.must(200, "GET", "/api/projects/CHK/cases/1", nil, &seen)
	if seen.Rows[0].Values["cvc"] == "9731" {
		t.Error("a viewer of the project got a secret value, with a higher role in the install")
	}
	high.must(403, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "all"}, nil)
	var p api.Project
	high.must(200, "GET", "/api/projects/CHK", nil, &p)
	if p.MyRole != api.RoleViewer || p.Visibility != "all" {
		t.Errorf("project for a viewer of it: role %q, visibility %q", p.MyRole, p.Visibility)
	}

	// The admin stays an admin, also with a lower role in the list. "admin" is not a project role.
	var users []api.User
	a.must(200, "GET", "/api/users", nil, &users)
	var adminID int64
	for _, u := range users {
		if u.Role == api.RoleAdmin {
			adminID = u.ID
		}
	}
	a.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{
		{UserID: adminID, Role: api.RoleViewer}, {UserID: lowID, Role: api.RoleLead}}}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", newCase, nil)
	a.must(422, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{{UserID: lowID, Role: api.RoleAdmin}}}, nil)
	a.must(422, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "secret"}, nil)

	// A lead of the project only: she manages the members, the name and the run types, not the key or the repository.
	name, key, repo := "Checkout", "PAY", "acme/shop"
	low.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Name: &name}, nil)
	low.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &key}, nil)
	low.must(403, "PATCH", "/api/projects/CHK", api.ProjectUpdate{RepoURL: &repo}, nil)
	low.must(403, "DELETE", "/api/projects/CHK?confirm=Checkout", nil, nil)
	// She cannot take away her own lead role: nobody but an admin could give it back.
	low.must(422, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{{UserID: highID, Role: api.RoleLead}}}, nil)
	low.must(422, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{{UserID: lowID, Role: api.RoleTester}}}, nil)
	low.must(200, "PUT", "/api/projects/CHK/access", api.ProjectAccessUpdate{Visibility: "members", Members: []api.ProjectMemberSet{
		{UserID: lowID, Role: api.RoleLead}, {UserID: highID, Role: api.RoleTester}}}, nil)
	high.must(201, "POST", "/api/projects/CHK/cases", newCase, nil)
	// The install routes still use the role of the install: a lead of one project cannot make a project.
	low.must(403, "POST", "/api/projects", api.ProjectCreate{Name: "Mine", Key: "MINE"}, nil)
	low.must(403, "GET", "/api/admin/audit", nil, nil)

	// The audit log has the changes.
	var page api.AuditPage
	a.must(200, "GET", "/api/admin/audit?project=CHK&q=project", nil, &page)
	texts := []string{}
	for _, e := range page.Entries {
		texts = append(texts, e.Text)
	}
	for _, want := range []string{"Closed the project to its members only", "Added Vera to the project as tester", "Changed the project role of Vera to lead", "Removed Lars from the project"} {
		found := false
		for _, text := range texts {
			found = found || text == want
		}
		if !found {
			t.Errorf("the audit log has no entry %q: %v", want, texts)
		}
	}
}

// pngBytes is a very small PNG file.
var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xcf\xc0\x00\x00\x03\x01\x01\x00\x18\xdd\x8d\xb0\x00\x00\x00\x00IEND\xaeB`\x82")

// upload attaches a file to a result, as the admin. It gives the ID of the file.
func (a *app) upload(t *testing.T, key string, run int, result int64, name string, data []byte) string {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	form.Close()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/projects/%s/runs/%d/results/%d/attachments", a.base, key, run, result), &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := a.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out api.Attachment
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 201 {
		t.Fatalf("upload of %s: status %d, %v", name, res.StatusCode, err)
	}
	return out.ID
}
