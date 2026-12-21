package server_test

// These tests use a real database: a new SQLite file for each test, or with
// TESTGEM_TEST_DB=postgres the PostgreSQL database of `make db` (they skip
// when it is not there). `make test` runs them on both.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/config"
	"github.com/testgem/testgem/internal/db"
	"github.com/testgem/testgem/internal/secret"
	"github.com/testgem/testgem/internal/server"
)

func testURL() string {
	if v := os.Getenv("TESTGEM_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://testgem:testgem@127.0.0.1:5433/testgem_test?sslmode=disable"
}

// onPostgres says if the tests run on PostgreSQL. Else they run on SQLite.
func onPostgres() bool { return os.Getenv("TESTGEM_TEST_DB") == "postgres" }

func init() {
	// A write that waits this long means a deadlock in the test (code that
	// writes outside a transaction that it holds open). Fail fast.
	db.WriteWait = 10 * time.Second
}

// dialect gives the SQL for the database of the test: a trigger, for example,
// has another form in each.
func dialect(postgres, sqlite string) string {
	if onPostgres() {
		return postgres
	}
	return sqlite
}

// openTestDB gives an empty database for one test.
func openTestDB(t *testing.T) db.DB {
	t.Helper()
	ctx := context.Background()
	url := "sqlite:" + filepath.Join(t.TempDir(), "test.db")
	if onPostgres() {
		conn, err := pgx.Connect(ctx, testURL())
		if err != nil {
			t.Skipf("no test database (%v). Run `make db`.", err)
		}
		if _, err := conn.Exec(ctx, `drop schema public cascade; create schema public`); err != nil {
			t.Fatal(err)
		}
		conn.Close(ctx)
		url = testURL()
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

// fakeAI answers in place of the AI model. mode can make it fail.
type fakeAI struct {
	mode  string // "", "key", "busy", "bad"
	calls int
	sent  []string // the text of each request, to check what goes to the model
	// pictures holds the pictures of each request, in the order of the requests.
	pictures [][]ai.Image
	// before runs when a request arrives, after runs when its answer is ready.
	// A test uses them to change something while a task is at the provider.
	before, after func()
}

func (f *fakeAI) Complete(_ context.Context, key string, req ai.Request) (ai.Response, error) {
	f.calls++
	f.sent = append(f.sent, req.System+"\n"+req.User)
	f.pictures = append(f.pictures, req.Images)
	if f.before != nil {
		f.before()
	}
	if f.after != nil {
		defer f.after()
	}
	switch f.mode {
	case "bad":
		return ai.Response{}, &ai.Error{Kind: ai.Other, Message: "400 · the schema is not valid"}
	case "key":
		return ai.Response{}, &ai.Error{Kind: ai.KeyProblem, Message: "429 · spend limit reached"}
	case "busy":
		return ai.Response{}, &ai.Error{Kind: ai.Busy, Message: "529 · overloaded"}
	}
	has := func(name string) bool { return slices.Contains(req.Schema["required"].([]string), name) }
	oneCase := func(title string) map[string]any {
		return map[string]any{"title": title, "preconditions": []string{}, "priority": "medium", "tags": []string{"ai"},
			"steps": []map[string]any{{"action": "Do the thing.", "expected": "It works."}}, "why": "It covers the text."}
	}
	var out any
	switch {
	case has("ok"):
		out = map[string]any{"ok": true}
	case has("cases"):
		out = map[string]any{"cases": []any{oneCase("Klarna shows for orders of $35 or more"), oneCase("Klarna is hidden below $35")}}
	case has("groups"):
		groups := []map[string]any{}
		for _, part := range strings.Split(req.User, "\nFailure ")[1:] {
			id, _ := strconv.Atoi(regexp.MustCompile(`^\d+`).FindString(part))
			label, conf := "product_bug", 95
			if strings.Contains(part, "ECONNREFUSED") {
				label = "environment"
			}
			if strings.Contains(part, "unclear") {
				conf = 40
			}
			groups = append(groups, map[string]any{"label": label, "confidence": conf, "title": "Cause", "why": "The error says so.", "failures": []int{id}})
		}
		out = map[string]any{"summary": "One failure is an environment problem.", "groups": groups}
	case has("follows"):
		// The check of a changed test: the test follows the case only when
		// its code now has "same meaning" in it (a comment in the test code).
		_, now, _ := strings.Cut(req.User, "<<<NOW")
		follows := strings.Contains(now, "same meaning")
		out = map[string]any{"follows": follows, "why": "The test does what the case says.", "findings": []string{}}
		if !follows {
			out = map[string]any{"follows": false, "why": "The test does not do what the case says.", "findings": []string{"Step 1 of the guide is not in the test."}}
		}
	case has("changed"):
		out = map[string]any{"changed": !strings.Contains(req.User, "no real change"), "summary": "Added the wait for the payment frame", "why": "The test waits now.",
			"steps": []map[string]any{{"action": "Select Pay now and wait for the payment frame.", "expected": "The order is confirmed.", "shared_number": nil}}}
	case has("body"):
		out = map[string]any{"title": "Order page shows the wrong currency", "body": "## What happens\nWrong currency."}
	case has("picks"):
		// A case is picked when its line has the name of a changed file ("src/cart.ts" gives "cart").
		picks := []map[string]any{}
		words := map[string]string{}
		for _, m := range regexp.MustCompile(`(?m)^- (\S*?([a-z]+)\.[a-z.]+) \(`).FindAllStringSubmatch(req.User, -1) {
			words[m[2]] = m[1]
		}
		for _, m := range regexp.MustCompile(`(?m)^(\d+) \| (.*)$`).FindAllStringSubmatch(req.User, -1) {
			n, _ := strconv.Atoi(m[1])
			for word, file := range words {
				if strings.Contains(strings.ToLower(m[2]), word) {
					picks = append(picks, map[string]any{"number": n, "why": file + " changed."})
					picks = append(picks, map[string]any{"number": n, "why": "The same case a second time."})
					break
				}
			}
		}
		picks = append(picks, map[string]any{"number": 9999, "why": "A case that is not in the request."})
		out = map[string]any{"picks": picks}
	case has("ratings"):
		ratings := []map[string]any{}
		for _, m := range regexp.MustCompile(`(?m)^Case (\d+): (.*)$`).FindAllStringSubmatch(req.User, -1) {
			n, _ := strconv.Atoi(m[1])
			ready := !strings.Contains(m[2], "look")
			reason := "Each step is exact and each result shows on the page."
			if !ready {
				reason = "A person must judge how the page looks."
			}
			ratings = append(ratings, map[string]any{"number": n, "ready": ready, "reason": reason})
		}
		ratings = append(ratings, map[string]any{"number": 9999, "ready": true, "reason": "A case that is not in the request."})
		out = map[string]any{"ratings": ratings}
	case has("week_summary"):
		out = map[string]any{"week_summary": " One of two runs met its pass rule. One product bug in Pay is open. "}
	case has("new_steps"):
		steps := []map[string]any{}
		if !strings.Contains(req.User, "write nothing") {
			steps = []map[string]any{
				{"action": "Enter an expired card and select Pay now.", "expected": "The page says that the card is expired."},
				{"action": "  ", "expected": ""},
				{"action": "Select another card.", "expected": "The order is confirmed."},
			}
		}
		out = map[string]any{"new_steps": steps}
	case has("criteria"):
		out = map[string]any{"criteria": []map[string]any{
			{"text": "The default saved card is selected.", "step": 1, "note": "Step 1 selects the card."},
			{"text": "An expired saved card cannot be used.", "step": 0, "note": "No step uses an expired card."},
			{"text": "The order email is sent.", "step": 99, "note": "A step number that the case does not have."},
			{"text": "  ", "step": 1, "note": "An empty criterion."},
		}}
	case has("rows"):
		row := func(why string, pairs ...string) map[string]any {
			values := []map[string]any{}
			for i := 0; i+1 < len(pairs); i += 2 {
				values = append(values, map[string]any{"name": pairs[i], "value": pairs[i+1]})
			}
			return map[string]any{"values": values, "why": why}
		}
		out = map[string]any{"rows": []any{
			row("An expired card must be refused.", "card", "Visa expired", "brand", "Visa", "cvc", "999", "unknown", "x"),
			row("The case has this row already.", "card", "Visa", "brand", "Visa"),
			row("The brand is not an option.", "card", "Diners", "brand", "Diners"),
			row("Only a value for the secret.", "cvc", "123"),
		}}
	default:
		out = oneCase("Check a gift card balance")
	}
	raw, _ := json.Marshal(out)
	return ai.Response{JSON: raw, Model: req.Model, InputTokens: 1000, OutputTokens: 500}, nil
}

type app struct {
	*client
	base string
	srv  *server.Server
	ai   *fakeAI
	pool db.DB
}

// newApp gives a server on an empty database.
func newApp(t *testing.T) (*client, string) {
	a := newFullApp(t, "")
	return a.client, a.base
}

// newFullApp is newApp with the fake AI and the server, for the AI tests.
// githubAPI is the address of a fake GitHub, or empty.
func newFullApp(t *testing.T, githubAPI string) *app {
	t.Helper()
	pool := openTestDB(t)
	box, err := secret.Open("a test passphrase", "")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeAI{}
	srv := server.New(config.Config{PublicURL: "http://localhost", GitHubAPI: githubAPI, DataDir: t.TempDir()}, pool, nil, box, fake)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &app{client: newClient(t, ts.URL), base: ts.URL, srv: srv, ai: fake, pool: pool}
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

// do sends a request and decodes the answer into out. It gives the status.
func (c *client) do(method, path string, body, out any) int {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil && err != io.EOF {
			c.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return res.StatusCode
}

// must is do, and it fails the test when the status is not the wanted one.
func (c *client) must(want int, method, path string, body, out any) {
	c.t.Helper()
	var raw json.RawMessage
	got := c.do(method, path, body, &rawOrNil{&raw})
	if got != want {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, got, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
}

// rawOrNil lets an empty body (204) decode with no error.
type rawOrNil struct{ raw *json.RawMessage }

func (r *rawOrNil) UnmarshalJSON(b []byte) error { *r.raw = append((*r.raw)[:0], b...); return nil }

func (c *client) setup() {
	c.t.Helper()
	c.must(200, "POST", "/api/setup", api.SetupRequest{Name: "Maya Reyes", Email: "maya@example.test", Password: "correct horse"}, nil)
}

func TestFirstAccountAndSignIn(t *testing.T) {
	c, base := newApp(t)

	var s api.Session
	c.must(200, "GET", "/api/session", nil, &s)
	if !s.SetupNeeded || s.User != nil {
		t.Fatalf("empty server: got %+v, want setup needed", s)
	}
	if got := c.do("GET", "/api/projects", nil, nil); got != 401 {
		t.Fatalf("projects with no sign-in: status %d, want 401", got)
	}
	c.must(422, "POST", "/api/setup", api.SetupRequest{Name: "M", Email: "maya@example.test", Password: "short"}, nil)
	c.setup()
	c.must(200, "GET", "/api/session", nil, &s)
	if s.SetupNeeded || s.User == nil || s.User.Role != api.RoleAdmin {
		t.Fatalf("after setup: got %+v, want an admin", s)
	}

	// Setup works one time only.
	other := newClient(t, base)
	other.must(409, "POST", "/api/setup", api.SetupRequest{Name: "Eve", Email: "eve@example.test", Password: "correct horse"}, nil)

	other.must(401, "POST", "/api/login", api.LoginRequest{Email: "maya@example.test", Password: "wrong password"}, nil)
	other.must(401, "POST", "/api/login", api.LoginRequest{Email: "nobody@example.test", Password: "correct horse"}, nil)
	other.must(200, "POST", "/api/login", api.LoginRequest{Email: "MAYA@example.test", Password: "correct horse"}, nil)
	other.must(204, "POST", "/api/logout", nil, nil)
	if got := other.do("GET", "/api/projects", nil, nil); got != 401 {
		t.Fatalf("after sign-out: status %d, want 401", got)
	}
}

func TestRoles(t *testing.T) {
	c, base := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/users", api.UserCreate{Name: "Priya", Email: "priya@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	secret := api.CaseContent{Title: "Sign in", Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows: []api.DataRow{{Values: map[string]string{"password": "hunter2"}}}}
	c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: secret}, nil)

	v := newClient(t, base)
	v.must(200, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "viewer pass 1"}, nil)
	v.must(403, "POST", "/api/projects", api.ProjectCreate{Name: "X", Key: "XX"}, nil)
	v.must(403, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "x"}}, nil)
	v.must(403, "POST", "/api/users", api.UserCreate{}, nil)

	// A viewer reads the case, but not the secret value.
	var got api.Case
	v.must(200, "GET", "/api/projects/CHK/cases/1", nil, &got)
	if val := got.Rows[0].Values["password"]; val == "hunter2" || val == "" {
		t.Fatalf("viewer sees secret value %q, want a mask", val)
	}
	c.must(200, "GET", "/api/projects/CHK/cases/1", nil, &got)
	if val := got.Rows[0].Values["password"]; val != "hunter2" {
		t.Fatalf("admin sees %q, want the real value", val)
	}

	// A member changes the own password. The current password is needed.
	// Other devices are signed out; this one stays.
	other := newClient(t, base)
	other.must(200, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "viewer pass 1"}, nil)
	v.must(422, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "wrong", NewPassword: "a new password"}, nil)
	v.must(422, "PATCH", "/api/me", api.ProfileUpdate{CurrentPassword: "viewer pass 1", NewPassword: "short"}, nil)
	newName := "Priya Menon"
	var meNow api.User
	v.must(200, "PATCH", "/api/me", api.ProfileUpdate{Name: &newName, CurrentPassword: "viewer pass 1", NewPassword: "a new password"}, &meNow)
	if meNow.Name != "Priya Menon" {
		t.Fatalf("profile: %+v", meNow)
	}
	v.must(200, "GET", "/api/projects", nil, nil)
	if got := other.do("GET", "/api/projects", nil, nil); got != 401 {
		t.Fatalf("the other device must be signed out: status %d", got)
	}
	other.must(401, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "viewer pass 1"}, nil)
	other.must(200, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "a new password"}, nil)

	// The last admin cannot be removed.
	var me api.Session
	c.must(200, "GET", "/api/session", nil, &me)
	role := api.RoleTester
	c.must(409, "PATCH", "/api/users/1", api.UserUpdate{Role: &role}, nil)
}

func TestProjectKeys(t *testing.T) {
	c, _ := newApp(t)
	c.setup()

	var kc api.KeyCheck
	c.must(200, "GET", "/api/key-check?name=Checkout&key=CHK", nil, &kc)
	if kc.Suggestion != "CHK" || !kc.Available {
		t.Fatalf("key check on empty server: %+v, want suggestion CHK", kc)
	}
	// A name of more words gives the first letter of each word.
	c.must(200, "GET", "/api/key-check?name=woocommerce+wholesale+price", nil, &kc)
	if kc.Suggestion != "WWP" {
		t.Fatalf("key check for a name of 3 words: %+v, want suggestion WWP", kc)
	}
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "chk"}, nil)
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Wholesale", Key: "WWP"}, nil)
	c.must(422, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Mobile", Key: "CHK"}, nil)
	c.must(422, "POST", "/api/projects", api.ProjectCreate{Name: "Bad", Key: "1AB"}, nil)
	// A key has 16 letters or digits at most, and no "-" (it splits a case ID).
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Bookings", Key: "WCVBOOKINGSYSTEM"}, nil)
	c.must(422, "POST", "/api/projects", api.ProjectCreate{Name: "Bad", Key: "WCVBOOKINGSYSTEMS"}, nil)
	c.must(422, "POST", "/api/projects", api.ProjectCreate{Name: "Bad", Key: "WCV-BOOKING"}, nil)
	c.must(200, "GET", "/api/key-check?key=WCVBOOKINGSYSTEMS", nil, &kc)
	if kc.Valid || kc.Available {
		t.Fatalf("key check of a key of 17 characters: %+v, want not valid", kc)
	}
	c.must(200, "GET", "/api/key-check?name=Checkout&key=CHK", nil, &kc)
	if kc.Available || kc.UsedBy != "Checkout Web" || kc.Suggestion != "CHK2" {
		t.Fatalf("key check with CHK taken: %+v, want suggestion CHK2", kc)
	}
	c.must(200, "GET", "/api/key-check?name=WooCommerce+Wholesale+Prices", nil, &kc)
	if kc.Suggestion != "WWP2" {
		t.Fatalf("key check with WWP taken: %+v, want suggestion WWP2", kc)
	}

	c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a saved card"}}, nil)

	// Change the key. The old key must still open the project and the case.
	newKey := "PAY"
	var p api.Project
	c.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &newKey}, &p)
	if p.Key != "PAY" || len(p.OldKeys) != 1 || p.OldKeys[0] != "CHK" {
		t.Fatalf("after key change: %+v", p)
	}
	var got api.Case
	c.must(200, "GET", "/api/projects/CHK/cases/1", nil, &got)
	if got.ProjectKey != "PAY" || got.Title != "Pay with a saved card" {
		t.Fatalf("case by old key: %+v", got)
	}
	// The old key stays taken for other projects.
	c.must(422, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "CHK"}, nil)
	// The project can take its old key back.
	old := "CHK"
	c.must(200, "PATCH", "/api/projects/PAY", api.ProjectUpdate{Key: &old}, &p)
	if p.Key != "CHK" || len(p.OldKeys) != 1 || p.OldKeys[0] != "PAY" {
		t.Fatalf("after key change back: %+v", p)
	}

	// A long key as the new key, and as an old key: the old key still opens the case.
	long := "CHECKOUTWEBSHOP1"
	c.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &long}, &p)
	c.must(200, "PATCH", "/api/projects/CHECKOUTWEBSHOP1", api.ProjectUpdate{Key: &old}, &p)
	if p.Key != "CHK" || !slices.Contains(p.OldKeys, "CHECKOUTWEBSHOP1") {
		t.Fatalf("after a change to a long key and back: %+v", p)
	}
	c.must(200, "GET", "/api/projects/checkoutwebshop1/cases/1", nil, &got)
	if got.ProjectKey != "CHK" {
		t.Fatalf("case by the long old key: %+v", got)
	}
	tooLong := "CHECKOUTWEBSHOP12"
	c.must(422, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &tooLong}, nil)

	c.must(422, "DELETE", "/api/projects/CHK?confirm=wrong", nil, nil)
	c.must(204, "DELETE", "/api/projects/CHK?confirm=Checkout+Web", nil, nil)
	c.must(404, "GET", "/api/projects/CHK", nil, nil)
}

func TestCaseVersions(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	var shared api.SharedStep
	c.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in as returning customer",
		Steps: []api.SharedLine{{Action: "Open {base_url}/login.", Expected: "The sign-in form is shown."}},
	}}, &shared)

	one := shared.Number
	content := api.CaseContent{
		Title:    "Pay with a saved card",
		Priority: "high",
		Tags:     []string{"Regression", "smoke", "smoke"},
		Steps: []api.Step{
			{Kind: api.StepShared, SharedNumber: &one},
			{Kind: api.StepInline, Action: "Choose the saved {card} card.", Expected: "The card is selected."},
			{Kind: api.StepInline}, // an empty line: the server drops it
		},
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "cvc", Type: api.ParamSecret}},
		Rows: []api.DataRow{
			{Values: map[string]string{"card": "Visa", "cvc": "123"}},
			{Values: map[string]string{"card": "Amex", "cvc": "9999", "gone": "x"}},
		},
	}
	var v1 api.Case
	c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: content}, &v1)
	if v1.Number != 1 || v1.Version != 1 || len(v1.Steps) != 2 || len(v1.Tags) != 2 || v1.Tags[0] != "regression" {
		t.Fatalf("new case: %+v", v1)
	}
	if v1.Steps[0].Shared == nil || v1.Steps[0].Shared.Title != "Sign in as returning customer" {
		t.Fatalf("shared step is not filled in: %+v", v1.Steps[0])
	}
	if _, ok := v1.Rows[1].Values["gone"]; ok {
		t.Fatal("a value of an unknown parameter was stored")
	}

	// A save with no change makes no version.
	var same api.Case
	c.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: v1.CaseContent}, &same)
	if same.Version != 1 {
		t.Fatalf("save with no change: version %d, want 1", same.Version)
	}

	// A real change makes version 2. Only the secret value of row 1 changes too.
	edit := v1.CaseContent
	edit.Title = "Pay with a saved card (3-D Secure)"
	edit.Rows[0].Values["cvc"] = "456"
	var v2 api.Case
	c.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: edit}, &v2)
	if v2.Version != 2 || v2.Rows[0].RowKey != v1.Rows[0].RowKey {
		t.Fatalf("version 2: version %d, row key kept: %v", v2.Version, v2.Rows[0].RowKey == v1.Rows[0].RowKey)
	}

	// A save from the old version is refused.
	c.must(409, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: 1, CaseContent: edit}, nil)

	// A change to the shared step shows in the case, with no new case version.
	sc := shared.SharedContent
	sc.Steps = append(sc.Steps, api.SharedLine{Action: "Close the cookie banner."})
	c.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 1, SharedContent: sc}, &shared)
	if shared.Version != 2 || shared.UsedIn != 1 {
		t.Fatalf("shared step after save: version %d, used in %d", shared.Version, shared.UsedIn)
	}
	var now api.Case
	c.must(200, "GET", "/api/projects/CHK/cases/1", nil, &now)
	if now.Version != 2 || len(now.Steps[0].Shared.Steps) != 2 {
		t.Fatalf("case after shared step change: %+v", now.Steps[0].Shared)
	}

	// Restore version 1. This adds version 3; versions 1 and 2 stay.
	var v3 api.Case
	c.must(200, "POST", "/api/projects/CHK/cases/1/restore", api.RestoreRequest{Version: 1}, &v3)
	if v3.Version != 3 || v3.Title != "Pay with a saved card" || v3.Rows[0].Values["cvc"] != "123" {
		t.Fatalf("after restore: %+v", v3)
	}

	var history []api.Version
	c.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &history)
	if len(history) != 3 || !history[0].Current || history[0].Source != "restore" || *history[0].RestoredFrom != 1 {
		t.Fatalf("history: %+v", history)
	}
	if history[1].Summary != "Changed title and test data" {
		t.Fatalf("summary of version 2: %q", history[1].Summary)
	}
	// Only the texts of the history: a time stamp can hold "123" by chance.
	texts := []any{}
	for _, v := range history {
		texts = append(texts, v.Summary, v.Why, v.Changes)
	}
	raw, _ := json.Marshal(texts)
	for _, secret := range []string{"123", "456", "9999"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("the history shows the secret value %s: %s", secret, raw)
		}
	}

	var list api.CaseList
	c.must(200, "GET", "/api/projects/CHK/cases?q=chk-1&tag=smoke&priority=high", nil, &list)
	if list.Total != 1 || list.Cases[0].StepCount != 2 || list.Cases[0].RowCount != 2 {
		t.Fatalf("list: %+v", list)
	}
}

// The search finds a case by its ID in each form: the new one (CHK-TC2), the
// tag, the old one (CHK-2) and the number alone, in any letter case.
func TestCaseSearchByID(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for _, title := range []string{"Pay with a card", "Pay with a voucher"} {
		c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title}}, nil)
	}
	for _, q := range []string{"CHK-TC2", "chk-tc2", "%40CHK-TC2", "TC2", "tc2", "CHK-2", "2", "+CHK-TC2+"} {
		var list api.CaseList
		c.must(200, "GET", "/api/projects/CHK/cases?q="+q, nil, &list)
		if list.Total != 1 || list.Cases[0].Number != 2 {
			t.Errorf("search %q: %+v, want only case 2", q, list.Cases)
		}
	}
	// After a key change, the IDs with the old key find the case too.
	newKey := "PAY"
	c.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &newKey}, nil)
	for _, q := range []string{"PAY-TC2", "CHK-TC2", "chk-2", "%40CHK-TC2"} {
		var list api.CaseList
		c.must(200, "GET", "/api/projects/PAY/cases?q="+q, nil, &list)
		if list.Total != 1 || list.Cases[0].Number != 2 {
			t.Errorf("search %q after the key change: %+v, want only case 2", q, list.Cases)
		}
	}
}

// Two people make cases at the same moment. Each case must get its own number.
func TestCaseNumbersAreUnique(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	const n = 20
	numbers := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			var got api.Case
			if st := c.do("POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Case"}}, &got); st == 201 {
				numbers[i] = got.Number
			}
		})
	}
	wg.Wait()
	seen := map[int]bool{}
	for _, num := range numbers {
		if num < 1 || num > n || seen[num] {
			t.Fatalf("case numbers are not 1..%d with no repeat: %v", n, numbers)
		}
		seen[num] = true
	}
}

func TestRuns(t *testing.T) {
	c, _ := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	var types []api.RunType
	c.must(200, "GET", "/api/projects/CHK/run-types", nil, &types)
	if len(types) != 3 || types[0].Name != "Smoke" {
		t.Fatalf("a new project must have 3 run types, got %+v", types)
	}
	smoke, regression := types[0], types[1]

	var shared api.SharedStep
	c.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in", Steps: []api.SharedLine{{Action: "Open the login page."}, {Action: "Sign in."}},
	}}, &shared)
	one := shared.Number
	mk := func(title, priority string, tags []string, rows int) {
		t.Helper()
		content := api.CaseContent{Title: title, Priority: priority, Tags: tags,
			Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &one}, {Kind: api.StepInline, Action: "Pay with {card}."}}}
		if rows > 0 {
			content.Params = []api.Param{{Key: "card", Type: api.ParamText}}
			for i := range rows {
				content.Rows = append(content.Rows, api.DataRow{Values: map[string]string{"card": []string{"Visa", "Amex", "Mastercard"}[i]}})
			}
		}
		c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: content}, nil)
	}
	mk("Pay with a saved card", "high", []string{"smoke", "regression"}, 3) // CHK-1
	mk("Apple Pay", "medium", []string{"smoke", "regression"}, 0)           // CHK-2
	mk("Refund", "low", []string{"regression"}, 0)                          // CHK-3

	c.must(200, "GET", "/api/projects/CHK/run-types", nil, &types)
	if types[0].CaseCount != 2 || types[1].CaseCount != 3 {
		t.Fatalf("case counts of the run types: smoke %d, regression %d", types[0].CaseCount, types[1].CaseCount)
	}

	var run api.Run
	c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Smoke · main", RunTypeID: &smoke.ID, Environment: "staging"}, &run)
	if run.Number != 1 || run.TypeName != "Smoke" || len(run.Items) != 2 || run.Counts.Untested != 2 {
		t.Fatalf("new run: %+v", run.RunSummary)
	}
	first := run.Items[0]
	if len(first.Results) != 3 || len(first.Steps) != 3 || first.Steps[0].SharedTitle != "Sign in" || first.Results[1].Values["card"] != "Amex" {
		t.Fatalf("run item must hold the written-out shared steps and one result per row: %+v", first)
	}

	// The case and the shared step change after the run started. The open run keeps its copy.
	sc := shared.SharedContent
	sc.Steps = []api.SharedLine{{Action: "Changed."}}
	c.must(200, "PUT", "/api/projects/CHK/shared-steps/1", api.SharedSave{BaseVersion: 1, SharedContent: sc}, nil)

	set := func(runNumber int, res api.RunResult, status string) api.Run {
		t.Helper()
		var out api.Run
		c.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", runNumber, res.ID), api.ResultUpdate{Status: status}, &out)
		return out
	}
	// The result of a case is its worst row.
	set(1, first.Results[0], "passed")
	run = set(1, first.Results[1], "failed")
	if run.Items[0].Status != "failed" || run.Counts.Failed != 1 || len(run.Items[0].Steps) != 3 {
		t.Fatalf("worst row must win and the steps must not change: status %s, counts %+v", run.Items[0].Status, run.Counts)
	}
	run = set(1, run.Items[0].Results[1], "passed")
	if run.Items[0].Status != "untested" { // row 3 is still open
		t.Fatalf("a case with an open row is not done: %s", run.Items[0].Status)
	}
	set(1, run.Items[0].Results[2], "passed")
	run = set(1, run.Items[1].Results[0], "failed")

	// Smoke rule: every case passes. One failed, so the rule is not met.
	c.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, &run)
	if run.Status != "closed" || run.RuleMet == nil || *run.RuleMet {
		t.Fatalf("closed smoke run with a failure: %+v", run.RunSummary)
	}
	c.must(409, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[1].Results[0].ID), api.ResultUpdate{Status: "passed"}, nil)

	// Repeat only the failed cases. The new run keeps the type.
	prev := 1
	c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Smoke again", RepeatRun: &prev, RepeatOnlyFailed: true}, &run)
	if run.Number != 2 || len(run.Items) != 1 || run.Items[0].CaseNumber != 2 || run.TypeName != "Smoke" {
		t.Fatalf("repeat of failed cases: %+v items %d", run.RunSummary, len(run.Items))
	}
	if len(run.Items[0].Steps) != 2 || run.Items[0].Steps[0].Action != "Changed." {
		t.Fatalf("a new run must get the new shared step: %+v", run.Items[0].Steps)
	}
	set(2, run.Items[0].Results[0], "passed")
	c.must(200, "POST", "/api/projects/CHK/runs/2/close", nil, &run)
	if run.RuleMet == nil || !*run.RuleMet {
		t.Fatalf("all passed, the rule must be met: %+v", run.RunSummary)
	}

	// Regression rule: 98% pass and no High-priority case fails.
	c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Regression", RunTypeID: &regression.ID}, &run)
	for _, it := range run.Items {
		for _, res := range it.Results {
			status := "passed"
			if it.CaseNumber == 3 {
				status = "skipped" // a skipped case does not count
			}
			set(3, res, status)
		}
	}
	c.must(200, "POST", "/api/projects/CHK/runs/3/close", nil, &run)
	if !*run.RuleMet || run.Counts.Skipped != 1 {
		t.Fatalf("2 passed and 1 skipped must meet the 98%% rule: %+v", run.RunSummary)
	}
	c.must(200, "POST", "/api/projects/CHK/runs/3/reopen", nil, &run)
	run = set(3, run.Items[0].Results[0], "failed") // CHK-1 is High priority
	c.must(200, "POST", "/api/projects/CHK/runs/3/close", nil, &run)
	if *run.RuleMet {
		t.Fatal("a failed High-priority case must fail the regression rule")
	}

	// A change of the run type does not change a past run.
	c.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/run-types/%d", regression.ID),
		api.RunTypeInput{Name: "Regression", ScopeKind: "all", PassRule: "min_share", PassShare: 10}, nil)
	c.must(200, "GET", "/api/projects/CHK/runs/3", nil, &run)
	if run.PassShare != 98 || !run.FailOnHigh {
		t.Fatalf("the past run must keep its rule: %+v", run.RunSummary)
	}

	// A run can be split between testers: the cases go to them in turn.
	c.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "tester pass 1"}, nil)
	c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Split", SplitBetween: []int64{1, 2}}, &run)
	if len(run.Items) != 3 || run.Items[0].Assignee.ID != 1 || run.Items[1].Assignee.ID != 2 || run.Items[2].Assignee.ID != 1 {
		t.Fatalf("split between two testers: %+v %+v %+v", run.Items[0].Assignee, run.Items[1].Assignee, run.Items[2].Assignee)
	}
	c.must(422, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Split", SplitBetween: []int64{1, 99}}, nil)

	// The case list shows the results of the last runs of each case, oldest first.
	var cases api.CaseList
	c.must(200, "GET", "/api/projects/CHK/cases", nil, &cases)
	if got := strings.Join(cases.Cases[0].LastRuns, ","); got != "passed,failed,untested" {
		t.Fatalf("last runs of CHK-1: %s", got)
	}
	var counts api.CaseCounts
	c.must(200, "GET", "/api/projects/CHK/case-counts", nil, &counts)
	if counts.Manual != 3 || counts.Drafts != 0 || counts.Flaky != 0 {
		t.Fatalf("case counts: %+v", counts)
	}
	// "This row in previous runs": row 1 of CHK-1 passed in RUN-1 and failed in RUN-3.
	var hist []api.RowHistory
	c.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/history", run.Number, run.Items[0].Results[0].ID), nil, &hist)
	if len(hist) != 2 || hist[0].Run != 3 || hist[0].Status != "failed" || hist[1].Run != 1 || hist[1].Status != "passed" {
		t.Fatalf("history of the row: %+v", hist)
	}
	// A case whose result changes again and again is flaky.
	for _, status := range []string{"passed", "failed", "passed"} {
		var flip api.Run
		c.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Flip", CaseNumbers: []int{2}}, &flip)
		set(flip.Number, flip.Items[0].Results[0], status)
	}
	c.must(200, "GET", "/api/projects/CHK/case-counts", nil, &counts)
	c.must(200, "GET", "/api/projects/CHK/cases?flaky=1", nil, &cases)
	if counts.Flaky != 1 || cases.Total != 1 || cases.Cases[0].Number != 2 {
		t.Fatalf("flaky cases: count %d, list %+v", counts.Flaky, cases.Cases)
	}
	// A copy of a case is a new case with its own rows.
	var copyOf api.Case
	c.must(201, "POST", "/api/projects/CHK/cases/1/duplicate", nil, &copyOf)
	if copyOf.Number != 4 || copyOf.Title != "Copy of Pay with a saved card" || copyOf.Version != 1 || len(copyOf.Rows) != 3 || len(copyOf.Steps) != 2 {
		t.Fatalf("copy of a case: %+v", copyOf)
	}
	// A shared step that cases use cannot be deleted.
	c.must(409, "DELETE", "/api/projects/CHK/shared-steps/1", nil, nil)
	c.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Not used", Steps: []api.SharedLine{{Action: "x"}}}}, nil)
	c.must(204, "DELETE", "/api/projects/CHK/shared-steps/2", nil, nil)
	c.must(404, "GET", "/api/projects/CHK/shared-steps/2", nil, nil)

	var list []api.RunSummary
	c.must(200, "GET", "/api/projects/CHK/runs?status=closed", nil, &list)
	if len(list) != 3 || list[0].Number != 3 {
		t.Fatalf("run list: %+v", list)
	}
	c.must(204, "DELETE", "/api/projects/CHK?confirm=Checkout+Web", nil, nil)
}

func TestPlaywrightReport(t *testing.T) {
	c, base := newApp(t)
	c.setup()
	c.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for _, title := range []string{"Pay with a saved card", "Apple Pay", "Refund"} {
		c.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Tags: []string{"smoke"}}}, nil)
	}
	// The key changes later. Tags with the old key in the test code must still work.
	newKey := "PAY"
	c.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{Key: &newKey}, nil)

	// The reporter signs in with an API token, not with a cookie.
	var tok api.Token
	c.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	post := func(token string, body any) (int, api.PlaywrightReceipt) {
		t.Helper()
		var buf bytes.Buffer
		json.NewEncoder(&buf).Encode(body)
		req, _ := http.NewRequest("POST", base+"/api/projects/PAY/playwright", &buf)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out api.PlaywrightReceipt
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	if st, _ := post("tgm_wrong", api.PlaywrightReport{RunKey: "x"}); st != 401 {
		t.Fatalf("wrong token: status %d, want 401", st)
	}

	shard := func(n int, tests ...api.PlaywrightTest) api.PlaywrightReport {
		return api.PlaywrightReport{RunKey: "gh-991", RunType: "smoke", Branch: "main", Commit: "a3f9c21d0e", Shard: n, ShardTotal: 2, Tests: tests}
	}
	st, rec := post(tok.Secret, shard(1,
		api.PlaywrightTest{Title: "checkout.spec.ts › pays with a saved card", File: "tests/checkout.spec.ts", Line: 42, Tags: []string{"@CHK-TC1"}, Browser: "chromium", Status: "passed", DurationMS: 4100},
		api.PlaywrightTest{Title: "checkout.spec.ts › pays with a saved card", File: "tests/checkout.spec.ts", Line: 42, Tags: []string{"@CHK-TC1"}, Browser: "webkit", Status: "timedOut", Error: "Timeout 30000ms exceeded."},
		api.PlaywrightTest{Title: "giftcard.spec.ts › gift card balance check", File: "tests/giftcard.spec.ts", Line: 5, Status: "passed"},
	))
	if st != 200 || rec.Run != 1 || rec.Linked != 1 || rec.Unlinked != 1 || rec.Closed {
		t.Fatalf("shard 1: status %d, %+v", st, rec)
	}
	// The receipt names the keys of the project, so the reporter finds the tags of the old key too.
	if !slices.Equal(rec.Keys, []string{"PAY", "CHK"}) {
		t.Fatalf("keys in the receipt: %v, want [PAY CHK]", rec.Keys)
	}
	// Shard 2 goes in the same run. Then all shards are in and the run closes.
	// The tag of case 2 has the new form (@PAY-TC2) in lower case: it counts.
	st, rec = post(tok.Secret, shard(2,
		api.PlaywrightTest{Title: "apple pay @pay-tc2", File: "tests/applepay.spec.ts", Line: 9, Browser: "chromium", Status: "flaky", Retries: 1},
		api.PlaywrightTest{Title: "missing case", Tags: []string{"@PAY-TC99"}, Status: "passed"},
	))
	if st != 200 || rec.Run != 1 || rec.Linked != 1 || rec.Unlinked != 1 || !rec.Closed {
		t.Fatalf("shard 2: status %d, %+v", st, rec)
	}

	var run api.Run
	c.must(200, "GET", "/api/projects/PAY/runs/1", nil, &run)
	if run.Status != "closed" || run.Source != "ci" || run.TypeName != "Smoke" || run.Build != "main @ a3f9c21" || *run.RuleMet {
		t.Fatalf("CI run: %+v", run.RunSummary)
	}
	if len(run.Items) != 2 || run.Counts.Failed != 1 || run.Counts.Passed != 1 {
		t.Fatalf("CI run items: %d, counts %+v", len(run.Items), run.Counts)
	}
	first := run.Items[0].Results[0]
	if first.Status != "failed" || len(first.Tests) != 2 || first.Source != "playwright" || !run.Items[1].Results[0].Flaky {
		t.Fatalf("results: %+v / %+v", first, run.Items[1].Results[0])
	}

	// The cases with a test are now automated and know their test file.
	var got api.Case
	c.must(200, "GET", "/api/projects/PAY/cases/1", nil, &got)
	if got.Automation != "automated" || got.CodeFile != "tests/checkout.spec.ts" || *got.CodeLine != 42 {
		t.Fatalf("case after the report: %+v", got)
	}
	var auto api.Automation
	c.must(200, "GET", "/api/projects/PAY/automation", nil, &auto)
	if auto.Automated != 2 || auto.Manual != 1 || len(auto.Unlinked) != 2 || auto.LastRun == nil {
		t.Fatalf("automation view: %+v", auto)
	}

	// A token that is deleted stops to work.
	c.must(204, "DELETE", fmt.Sprintf("/api/tokens/%d", tok.ID), nil, nil)
	if st, _ := post(tok.Secret, shard(1)); st != 401 {
		t.Fatalf("deleted token: status %d, want 401", st)
	}
}
