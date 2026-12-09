package server_test

// Tests of items 4 to 9 of the security review of 2026-12-09: the security
// headers, the time limits of a request, and the email addresses in the
// members of a project.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
)

// screens stands in for the built screen files.
var screens = fstest.MapFS{
	"index.html":    {Data: []byte("<!doctype html><title>testgem</title><div id=root></div>")},
	"assets/app.js": {Data: []byte("console.log('testgem')")},
}

// Each answer has the security headers. A page of the screens has the
// policy of the pages, each other answer the policy that loads nothing, and
// a file of a member keeps its own sandbox.
func TestSecurityHeaders(t *testing.T) {
	a := closedProject(t)
	base := httptest.NewServer(a.srv.WithScreens(screens).Handler())
	t.Cleanup(base.Close)
	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	fileID := a.upload(t, "CHK", 1, run.Items[0].Results[0].ID, "shot.png", pngBytes)

	get := func(path string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", base.URL+path, nil)
		for _, c := range a.http.Jar.Cookies(req.URL) {
			req.AddCookie(c)
		}
		// The cookie jar of the admin is for the address of the first server.
		first, _ := http.NewRequest("GET", a.base, nil)
		for _, c := range a.http.Jar.Cookies(first.URL) {
			req.AddCookie(c)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res
	}
	for _, tt := range []struct {
		path   string
		status int
		kind   string // the start of the content type
		policy string // "page", "api" or "file"
	}{
		{"/", 200, "text/html", "page"},
		{"/p/CHK/cases", 200, "text/html", "page"}, // an address of the screen app
		{"/assets/app.js", 200, "text/javascript", "page"},
		{"/api/session", 200, "application/json", "api"},
		{"/api/projects/CHK", 200, "application/json", "api"},
		{"/api/projects/NONE", 404, "application/json", "api"},
		{"/api/no-such-route", 404, "application/json", "api"},
		{"/api/attachments/" + fileID, 200, "image/png", "file"},
	} {
		res := get(tt.path)
		h := res.Header
		if res.StatusCode != tt.status || !strings.HasPrefix(h.Get("Content-Type"), tt.kind) {
			t.Errorf("%s: status %d and type %q, want %d and %s", tt.path, res.StatusCode, h.Get("Content-Type"), tt.status, tt.kind)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" || h.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s: nosniff %q, frame %q, referrer %q", tt.path, h.Get("X-Content-Type-Options"), h.Get("X-Frame-Options"), h.Get("Referrer-Policy"))
		}
		if n := len(h.Values("Content-Security-Policy")); n != 1 {
			t.Errorf("%s: %d policies, want 1 (with two, the browser uses both)", tt.path, n)
		}
		csp := h.Get("Content-Security-Policy")
		rules := map[string]string{}
		for _, rule := range strings.Split(csp, ";") {
			name, value, _ := strings.Cut(strings.TrimSpace(rule), " ")
			rules[name] = value
		}
		switch tt.policy {
		case "page":
			// The page runs the scripts of testgem only: no script in the
			// text of a page, and none from another site.
			if rules["script-src"] != "'self'" || rules["default-src"] != "'self'" || rules["object-src"] != "'none'" ||
				rules["frame-ancestors"] != "'none'" || rules["base-uri"] != "'self'" || rules["form-action"] != "'self'" {
				t.Errorf("%s: the policy of a page is %q", tt.path, csp)
			}
			if strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "*") || strings.Contains(csp, "http") {
				t.Errorf("%s: the policy of a page opens too much: %q", tt.path, csp)
			}
		case "api":
			if rules["default-src"] != "'none'" || rules["frame-ancestors"] != "'none'" || len(rules) != 2 {
				t.Errorf("%s: the policy of an answer of the API is %q", tt.path, csp)
			}
		case "file":
			if _, ok := rules["sandbox"]; !ok || rules["default-src"] != "'none'" {
				t.Errorf("%s: a file of a member must keep its sandbox: %q", tt.path, csp)
			}
		}
	}
}

// raw opens a connection to the server and sends text as it is.
func raw(t *testing.T, base, text string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// ended waits until the server answered or closed the connection. It gives
// the status of the answer (0 for none) and how long it took. It fails the
// test when the connection is still open after limit.
func ended(t *testing.T, what string, conn net.Conn, limit time.Duration) (int, time.Duration) {
	t.Helper()
	start := time.Now()
	conn.SetReadDeadline(start.Add(limit))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	took := time.Since(start)
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("%s: the server kept the connection open for %s", what, limit)
	}
	if err != nil {
		return 0, took
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if strings.Contains(string(body), "127.0.0.1") {
		t.Errorf("%s: the answer has the address of a machine: %s", what, body)
	}
	return res.StatusCode, took
}

// A request that sends its body too slowly is cut, on a route of the API.
// Before the limit, the server kept such a connection open with no end.
func TestSlowBodyIsCut(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.srv.SetTransferWaits(300*time.Millisecond, time.Second, 2*time.Second)

	// A sign-in that says 200 bytes and sends 20, then nothing.
	head := "POST /api/login HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 200\r\n\r\n"
	status, took := ended(t, "half a body", raw(t, a.base, head+`{"email":"maya@example`), 5*time.Second)
	if status != http.StatusRequestTimeout || took < 250*time.Millisecond || took > 2*time.Second {
		t.Errorf("half a body: status %d after %s, want 408 after the limit of 300 ms", status, took)
	}

	// The same body in full, and slowly but in the limit, still signs in.
	body := `{"email":"maya@example.test","password":"correct horse"}`
	conn := raw(t, a.base, strings.Replace(head, "200", fmt.Sprint(len(body)), 1)+body[:10])
	time.Sleep(100 * time.Millisecond)
	conn.Write([]byte(body[10:]))
	if status, _ := ended(t, "a full body", conn, 5*time.Second); status != 200 {
		t.Errorf("a full body in two parts: status %d, want 200", status)
	}

	// A request with an API token: the check of the token reads the body
	// before the route does, and gives the same answer.
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	auth := "Authorization: Bearer " + tok.Secret + "\r\n"
	head = "POST /api/projects/CHK/cases HTTP/1.1\r\nHost: x\r\n" + auth + "Content-Type: application/json\r\nContent-Length: 200\r\n\r\n"
	status, took = ended(t, "half a body with a token", raw(t, a.base, head+`{"title":"Pay wi`), 5*time.Second)
	if status != http.StatusRequestTimeout || took > 2*time.Second {
		t.Errorf("half a body with a token: status %d after %s, want 408 after the limit of 300 ms", status, took)
	}
	var cases api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases", nil, &cases)
	if cases.Total != 0 {
		t.Errorf("half a body made %d cases", cases.Total)
	}

	// A route that takes a file has the longer limit: a Playwright report
	// that is slower than the limit of a JSON body still gets its answer.
	report := `{"project":"CHK","run_key":"slow-1","shard":1,"shard_total":1,"tests":[]}`
	head = "POST /api/projects/CHK/playwright HTTP/1.1\r\nHost: x\r\n" + auth + "Content-Type: application/json\r\nContent-Length: " + fmt.Sprint(len(report)) + "\r\n\r\n"
	conn = raw(t, a.base, head+report[:10])
	time.Sleep(600 * time.Millisecond) // two times the limit of a JSON body
	conn.Write([]byte(report[10:]))
	if status, _ := ended(t, "a slow report", conn, 5*time.Second); status != 200 {
		t.Errorf("a report that is slower than the limit of a JSON body: status %d, want 200", status)
	}
	// And that route has a limit too.
	status, took = ended(t, "half a report", raw(t, a.base, head+report[:10]), 6*time.Second)
	if status != http.StatusRequestTimeout || took < 1500*time.Millisecond || took > 4*time.Second {
		t.Errorf("half a report: status %d after %s, want 408 after the limit of 2 s", status, took)
	}

	// The file of a result has the longer limit too (100 MB at most).
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	var run api.Run // the reports above made runs too
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, _ := mw.CreateFormFile("file", "shot.png")
	part.Write(pngBytes)
	mw.Close()
	cookie := ""
	first, _ := http.NewRequest("GET", a.base, nil)
	for _, c := range a.http.Jar.Cookies(first.URL) {
		cookie += "Cookie: " + c.Name + "=" + c.Value + "\r\n"
	}
	head = fmt.Sprintf("POST /api/projects/CHK/runs/%d/results/%d/attachments HTTP/1.1\r\nHost: x\r\n%sContent-Type: %s\r\nContent-Length: %d\r\n\r\n",
		run.Number, run.Items[0].Results[0].ID, cookie, mw.FormDataContentType(), form.Len())
	conn = raw(t, a.base, head+form.String()[:40])
	time.Sleep(600 * time.Millisecond) // two times the limit of a JSON body
	conn.Write(form.Bytes()[40:])
	if status, _ := ended(t, "a slow file", conn, 5*time.Second); status != 201 {
		t.Errorf("a file that is slower than the limit of a JSON body: status %d, want 201", status)
	}
}

// A tool of the MCP server that works longer than the limit of an answer
// still gives its result: the limit starts at the first byte of the answer,
// and the MCP server writes nothing before the tool ends.
func TestMCPToolLongerThanTheAnswerLimit(t *testing.T) {
	var slowNow atomic.Bool
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slowNow.Load() {
			time.Sleep(500 * time.Millisecond)
		}
		if r.URL.Path == "/user" {
			w.Write([]byte(`{"login":"maya"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	t.Cleanup(slow.Close)
	a := newFullApp(t, slow.URL)
	a.setup()
	token := "ghp_good"
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: &token}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	m := connectMCP(t, a.base, a.newToken())
	a.srv.SetTransferWaits(5*time.Second, 200*time.Millisecond, 5*time.Second)
	slowNow.Store(true)

	start := time.Now()
	text, _ := m.call("sync_with_github", map[string]any{"project": "CHK"}) // fails the test when no answer comes
	if took := time.Since(start); took < 300*time.Millisecond {
		t.Fatalf("the sync took %s: the test needs a tool that works longer than the limit of 200 ms (%s)", took, text)
	}
	if !strings.Contains(text, "acme/shop") {
		t.Errorf("the answer of the tool: %q", text)
	}
}

// The limits are for what the other side controls. The work of the server
// has no limit: a handler that works longer than the limit of the body
// keeps its request, and its answer goes out.
func TestTimeLimitsLeaveTheWorkAlone(t *testing.T) {
	a := newFullApp(t, "")
	a.srv.SetTransferWaits(200*time.Millisecond, 300*time.Millisecond, 400*time.Millisecond)
	work := 700 * time.Millisecond
	var stopped error
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done(): // the browser went away, or a deadline ended the read of the connection
			stopped = context.Cause(r.Context())
		case <-time.After(work):
		}
		w.Write([]byte("done"))
	})
	ts := httptest.NewServer(a.srv.LimitTime(slow))
	t.Cleanup(ts.Close)
	// A route for a file, where a part before the route read the body (the
	// check of a request with an API token reads a JSON body).
	readFirst := httptest.NewServer(a.srv.LimitTime(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		a.srv.BigTransfer(slow).ServeHTTP(w, r)
	})))
	t.Cleanup(readFirst.Close)

	for _, tt := range []struct{ what, url, body string }{
		{"no body", ts.URL, ""},
		{"a body", ts.URL, "some text"},
		{"a file route, no body", readFirst.URL, ""},
		{"a file route, the body read before the route", readFirst.URL, "some text"},
	} {
		stopped = nil
		res, err := http.Post(tt.url, "text/plain", strings.NewReader(tt.body))
		if err != nil {
			t.Fatalf("%s: %v", tt.what, err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(got) != "done" || stopped != nil {
			t.Errorf("%s: answer %q, the request stopped with: %v", tt.what, got, stopped)
		}
	}

	// Two requests on one connection, with a pause that is longer than the
	// limit of the answer: the deadline of the first answer must not cut
	// the second one.
	client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}}
	for i := range 2 {
		res, err := client.Post(ts.URL, "text/plain", strings.NewReader("x"))
		if err != nil {
			t.Fatalf("request %d on the connection: %v", i+1, err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(got) != "done" {
			t.Errorf("request %d on the connection: %q", i+1, got)
		}
	}

	// The same pause, and the next request asks "100 Continue" before its
	// body (curl does this for a large upload). The server sends those words
	// before the handler writes, so the old deadline must be gone by then.
	conn := raw(t, ts.URL, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 1\r\n\r\nx")
	in := bufio.NewReader(conn)
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	answer := func(what string, want int) {
		t.Helper()
		res, err := http.ReadResponse(in, nil)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s: status %d, want %d", what, res.StatusCode, want)
		}
	}
	answer("the first request", 200)
	time.Sleep(400 * time.Millisecond) // longer than the limit of the answer
	conn.Write([]byte("POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 1\r\nExpect: 100-continue\r\n\r\n"))
	answer("the words before the body", 100)
	conn.Write([]byte("x"))
	answer("the request after a pause", 200)
}

// An answer that the other side does not read is cut. A route that gives a
// file has the longer limit.
func TestSlowReaderIsCut(t *testing.T) {
	a := newFullApp(t, "")
	a.srv.SetTransferWaits(time.Second, 300*time.Millisecond, 1500*time.Millisecond)
	block := make([]byte, 1<<20)
	failed := make(chan time.Duration, 1)
	large := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// More than the buffers of the two machines hold.
		for range 256 {
			if _, err := w.Write(block); err != nil {
				failed <- time.Since(start)
				return
			}
		}
		failed <- 0
	})
	for _, tt := range []struct {
		what     string
		big      bool
		min, max time.Duration
	}{
		{"an answer", false, 250 * time.Millisecond, 1200 * time.Millisecond},
		{"a file", true, 1400 * time.Millisecond, 3 * time.Second},
	} {
		h := http.Handler(large)
		if tt.big {
			h = a.srv.BigTransfer(h)
		}
		ts := httptest.NewServer(a.srv.LimitTime(h))
		raw(t, ts.URL, "GET / HTTP/1.1\r\nHost: x\r\n\r\n") // and never reads
		select {
		case took := <-failed:
			if took < tt.min || took > tt.max {
				t.Errorf("%s that nobody reads: the write ended after %s, want from %s to %s", tt.what, took, tt.min, tt.max)
			}
		case <-time.After(8 * time.Second):
			t.Errorf("%s that nobody reads: the server still writes after 8 s", tt.what)
		}
		ts.CloseClientConnections()
		ts.Close()
	}
}

// The HTTP server of the program closes a connection that sends no header,
// and a connection that stays open with no next request.
func TestHTTPServerLimits(t *testing.T) {
	srv := server.NewHTTPServer("127.0.0.1:0", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	if srv.ReadHeaderTimeout != server.HeaderWait || srv.IdleTimeout != server.IdleWait || server.HeaderWait <= 0 || server.IdleWait <= 0 {
		t.Fatalf("the server has the limits %s and %s", srv.ReadHeaderTimeout, srv.IdleTimeout)
	}
	// The same server with shorter limits, so that the test does not wait.
	srv.ReadHeaderTimeout, srv.IdleTimeout = 300*time.Millisecond, 400*time.Millisecond
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	base := "http://" + ln.Addr().String()

	if status, took := ended(t, "half a header", raw(t, base, "GET / HTTP/1.1\r\nHost: x\r\n"), 3*time.Second); status == 200 || took > 2*time.Second {
		t.Errorf("half a header: status %d after %s", status, took)
	}
	conn := raw(t, base, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	if status, _ := ended(t, "a request", conn, 3*time.Second); status != 200 {
		t.Fatalf("a request: status %d", status)
	}
	// The connection stays open for a next request, but not with no end.
	if status, took := ended(t, "an idle connection", conn, 3*time.Second); status != 0 || took < 300*time.Millisecond {
		t.Errorf("an idle connection: status %d after %s, want a close after the limit of 400 ms", status, took)
	}
}

// The members of a project give the email addresses to an admin of the
// install only, as the list of members does. Each member of the project reads
// this list, also a viewer.
func TestProjectMembersHideEmails(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	viewer, viewerID := a.member(t, "Vera", api.RoleViewer)
	lead, leadID := a.member(t, "Lars", api.RoleTester) // a tester of the install, a lead in CHK
	set := api.ProjectAccessUpdate{Visibility: "all", Members: []api.ProjectMemberSet{
		{UserID: viewerID, Role: api.RoleViewer}, {UserID: leadID, Role: api.RoleLead}}}

	emails := func(who string, got api.ProjectAccess, want map[int64]string) {
		t.Helper()
		if len(got.Members) != len(want) {
			t.Fatalf("%s: %d members, want %d", who, len(got.Members), len(want))
		}
		for _, m := range got.Members {
			if m.Name == "" {
				t.Errorf("%s: a member has no name: %+v", who, m)
			}
			if m.Email != want[m.UserID] {
				t.Errorf("%s: the email of %s is %q, want %q", who, m.Name, m.Email, want[m.UserID])
			}
		}
	}
	all := map[int64]string{viewerID: "vera@example.test", leadID: "lars@example.test"}

	// The admin gets each email, in the answer of the save and in the list.
	var got api.ProjectAccess
	a.must(200, "PUT", "/api/projects/CHK/access", set, &got)
	emails("the admin, save", got, all)
	a.must(200, "GET", "/api/projects/CHK/access", nil, &got)
	emails("the admin", got, all)

	// A viewer gets the names and the roles, and only the own email.
	viewer.must(200, "GET", "/api/projects/CHK/access", nil, &got)
	emails("a viewer", got, map[int64]string{viewerID: "vera@example.test", leadID: ""})

	// A lead of the project is not an admin of the install: the same rule,
	// also in the answer of a save.
	lead.must(200, "GET", "/api/projects/CHK/access", nil, &got)
	emails("a lead of the project", got, map[int64]string{viewerID: "", leadID: "lars@example.test"})
	lead.must(200, "PUT", "/api/projects/CHK/access", set, &got)
	emails("a lead of the project, save", got, map[int64]string{viewerID: "", leadID: "lars@example.test"})

	// The save did not lose a member or a role.
	a.must(200, "GET", "/api/projects/CHK/access", nil, &got)
	emails("the admin, after the save of the lead", got, all)
}

// A route that works longer than the limit of a body, and did not read the
// body to its end, still gives its answer, and the connection takes the
// next request. The body was there in time: the limit is not for the work.
// (Code review, 2026-12-09.)
func TestBodyThatTheRouteDoesNotRead(t *testing.T) {
	a := newFullApp(t, "")
	a.srv.SetTransferWaits(200*time.Millisecond, 5*time.Second, 5*time.Second)
	work := 600 * time.Millisecond
	var stopped error
	lazy := func(read int) http.Handler {
		return a.srv.LimitTime(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.ReadFull(r.Body, make([]byte, read)) // not to the end of the body
			select {
			case <-r.Context().Done():
				stopped = context.Cause(r.Context())
			case <-time.After(work):
			}
			w.Write([]byte("done"))
		}))
	}
	for _, tt := range []struct {
		what    string
		read    int
		request string
	}{
		{"a body that the route does not read", 0, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 9\r\n\r\nsome text"},
		{"a body that the route reads in part", 4, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 9\r\n\r\nsome text"},
		{"a body in chunks, read up to its last chunk", 9, "POST / HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n\r\n9\r\nsome text\r\n0\r\n\r\n"},
		{"a body in chunks that the route does not read", 0, "POST / HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n\r\n9\r\nsome text\r\n0\r\n\r\n"},
	} {
		ts := httptest.NewServer(lazy(tt.read))
		stopped = nil
		// The body comes a moment after the header, in time: so the server
		// has it on the connection, not with the header in its memory.
		head, body, _ := strings.Cut(tt.request, "\r\n\r\n")
		conn := raw(t, ts.URL, head+"\r\n\r\n")
		in := bufio.NewReader(conn)
		for i := range 2 {
			if i > 0 {
				if _, err := conn.Write([]byte(head + "\r\n\r\n")); err != nil {
					t.Errorf("%s: request %d on the connection: %v", tt.what, i+1, err)
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
			if _, err := conn.Write([]byte(body)); err != nil {
				t.Errorf("%s: the body of request %d: %v", tt.what, i+1, err)
				break
			}
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			res, err := http.ReadResponse(in, nil)
			if err != nil {
				t.Errorf("%s: request %d on the connection: %v", tt.what, i+1, err)
				break
			}
			got, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode != 200 || string(got) != "done" || stopped != nil || res.Close {
				t.Errorf("%s: request %d: status %d, answer %q, close %v, the request stopped with: %v", tt.what, i+1, res.StatusCode, got, res.Close, stopped)
			}
		}
		ts.Close()
	}

	// A route that does not read its body, sends the start of its answer,
	// and then works for longer than the limit of a body: the new deadline
	// of the body must not stop the request.
	stopped = nil
	ts := httptest.NewServer(a.srv.LimitTime(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("start "))
		http.NewResponseController(w).Flush()
		select {
		case <-r.Context().Done():
			stopped = context.Cause(r.Context())
		case <-time.After(work):
		}
		w.Write([]byte("done"))
	})))
	defer ts.Close()
	conn := raw(t, ts.URL, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 9\r\n\r\n")
	time.Sleep(50 * time.Millisecond)
	conn.Write([]byte("some text"))
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("an answer in two parts: %v", err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(got) != "start done" || stopped != nil {
		t.Errorf("an answer in two parts: %q, the request stopped with: %v", got, stopped)
	}
}

// An upload that does not arrive in time gets that reason. (Code review,
// 2026-12-09: the routes that read a file answered "The request has no
// file.", and an accept in the AI inbox answered "The request is too
// large.")
func TestLateUploadGetsTheReason(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.srv.SetTransferWaits(300*time.Millisecond, time.Second, time.Second)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Pay with a card."}}}}, nil)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Round"}, &run)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", run.Number), nil, &run)
	// A link works one time, so each send has its own.
	linkPath := func() string {
		var link api.StepImageLink
		a.must(201, "POST", "/api/projects/CHK/step-images/links", nil, &link)
		u, err := url.Parse(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		return u.Path
	}

	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, _ := mw.CreateFormFile("file", "shot.png")
	part.Write(pngBytes)
	mw.Close()
	cookie := ""
	first, _ := http.NewRequest("GET", a.base, nil)
	for _, c := range a.http.Jar.Cookies(first.URL) {
		cookie += "Cookie: " + c.Name + "=" + c.Value + "\r\n"
	}
	accept := `{"title":"Pay with a card","steps":[]}`
	for _, c := range []struct {
		what, method, path, kind, body string
		cut                            int
		half                           string // the path of the second send, when it differs
		full                           int    // the status of the whole request
	}{
		{"the file of a result", "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/attachments", run.Number, run.Items[0].Results[0].ID), mw.FormDataContentType(), form.String(), 40, "", 201},
		{"the screenshot of a tester", "POST", fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d/attachments?step=1", run.Number, run.Items[0].Results[0].ID), mw.FormDataContentType(), form.String(), 40, "", 201},
		{"a step screenshot", "POST", "/api/projects/CHK/step-images", mw.FormDataContentType(), form.String(), 40, "", 201},
		{"a step screenshot to an upload link", "POST", linkPath(), mw.FormDataContentType(), form.String(), 40, linkPath(), 201},
		{"a photo", "PUT", "/api/me/photo", mw.FormDataContentType(), form.String(), 40, "", 200},
		{"an accept with changed text", "POST", "/api/projects/CHK/inbox/1/accept", "application/json", accept, 10, "", 404},
	} {
		head := fmt.Sprintf("%s %s HTTP/1.1\r\nHost: x\r\n%sContent-Type: %s\r\nContent-Length: %d\r\n\r\n", c.method, c.path, cookie, c.kind, len(c.body))
		// The whole request first: the test needs a route that reads its body.
		if status, _ := ended(t, c.what, raw(t, a.base, head+c.body), 5*time.Second); status != c.full {
			t.Errorf("%s, sent in full: status %d, want %d", c.what, status, c.full)
		}
		if c.half != "" {
			head = strings.Replace(head, c.path, c.half, 1)
		}
		status, took := ended(t, "half of "+c.what, raw(t, a.base, head+c.body[:c.cut]), 5*time.Second)
		if status != http.StatusRequestTimeout || took > 3*time.Second {
			t.Errorf("half of %s: status %d after %s, want 408", c.what, status, took)
		}
	}
}
