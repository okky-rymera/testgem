package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var ctx = context.Background()

func TestParseRepo(t *testing.T) {
	for in, want := range map[string]string{
		"acme/checkout-web":                        "acme/checkout-web",
		"github.com/acme/checkout-web":             "acme/checkout-web",
		"https://github.com/acme/checkout-web":     "acme/checkout-web",
		"https://github.com/acme/checkout-web/":    "acme/checkout-web",
		"https://github.com/acme/checkout-web.git": "acme/checkout-web",
		"http://www.github.com/acme/checkout-web":  "acme/checkout-web",
		"  github.acme.dev/team_1/shop.api  ":      "team_1/shop.api",
		"":                                         "",
		"acme":                                     "",
		"https://github.com/acme":                  "",
		"github.com/acme":                          "",
		"https://github.com/acme/shop/issues/12":   "",
		"acme/shop web":                            "",
	} {
		got, ok := ParseRepo(in)
		if got != want || ok != (want != "") {
			t.Errorf("ParseRepo(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestParseIssue(t *testing.T) {
	for in, want := range map[string]int{
		"12":   12,
		"#12":  12,
		" #7 ": 7,
		"https://github.com/acme/shop/issues/345": 345,
		"acme/shop#9":                          9,
		"":                                     0,
		"#0":                                   0,
		"twelve":                               0,
		"#12 and more":                         0,
		"https://github.com/acme/shop/pull/12": 0, // a pull request is not an issue
		"https://github.com/acme/shop/issues/12/": 0,
	} {
		got, ok := ParseIssue(in)
		if got != want || ok != (want != 0) {
			t.Errorf("ParseIssue(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
}

func TestNew(t *testing.T) {
	if c := New("", "t"); c.API != DefaultAPI {
		t.Errorf("an empty API address must give %s, got %s", DefaultAPI, c.API)
	}
	if c := New("https://github.acme.dev/api/v3//", "t"); c.API != "https://github.acme.dev/api/v3" {
		t.Errorf("the API address must lose the slashes at its end, got %s", c.API)
	}
}

// fake gives a client that talks to the handler.
func fake(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(srv.URL, "ghp_test")
}

func TestRequestHeaders(t *testing.T) {
	var got http.Header
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		if r.Method != "GET" || r.URL.Path != "/user" {
			t.Errorf("request: %s %s, want GET /user", r.Method, r.URL.Path)
		}
		io.WriteString(w, `{"login":"maya"}`)
	})
	login, err := c.Login(ctx)
	if err != nil || login != "maya" {
		t.Fatalf("Login: %q, %v", login, err)
	}
	for name, want := range map[string]string{
		"Authorization":        "Bearer ghp_test",
		"Accept":               "application/vnd.github+json",
		"X-Github-Api-Version": "2022-11-28",
		"User-Agent":           "testgem",
	} {
		if got.Get(name) != want {
			t.Errorf("header %s: %q, want %q", name, got.Get(name), want)
		}
	}
	if got.Get("Content-Type") != "" {
		t.Errorf("a request with no body must not have a Content-Type, got %q", got.Get("Content-Type"))
	}
}

func TestErrors(t *testing.T) {
	status, body := 0, ""
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
	status = 404
	if err := c.CanRead(ctx, "acme/shop"); !errors.Is(err, ErrNotFound) {
		t.Errorf("404: %v, want ErrNotFound", err)
	}
	status = 401
	if _, err := c.Login(ctx); !errors.Is(err, ErrAuth) {
		t.Errorf("401: %v, want ErrAuth", err)
	}
	status, body = 403, `{"message":"Resource not accessible by personal access token"}`
	if err := c.CanRead(ctx, "acme/shop"); err == nil || !strings.Contains(err.Error(), "does not allow this with the token (Resource not accessible") {
		t.Errorf("403: %v, want the words of GitHub in the error", err)
	}
	status, body = 422, `{"message":"Validation Failed"}`
	if err := c.CanRead(ctx, "acme/shop"); err == nil || err.Error() != "GitHub answered 422: Validation Failed" {
		t.Errorf("422: %v", err)
	}
	status, body = 502, `<html>Bad gateway</html>` // not JSON: the error must still come
	if err := c.CanRead(ctx, "acme/shop"); err == nil || !strings.Contains(err.Error(), "GitHub answered 502") {
		t.Errorf("502: %v", err)
	}
	status, body = 200, `{"full_name":"acme/shop"}`
	if err := c.CanRead(ctx, "acme/shop"); err != nil {
		t.Errorf("200: %v", err)
	}
}

func TestServerNotThere(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	c := New(srv.URL, "t")
	srv.Close()
	if _, err := c.Login(ctx); err == nil || !strings.Contains(err.Error(), "testgem cannot reach GitHub") {
		t.Fatalf("a server that is not there: %v", err)
	}
}

func TestIssue(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/shop/issues/12" {
			t.Errorf("path: %s", r.URL.Path)
		}
		io.WriteString(w, `{"number":12,"title":"Pay with a saved card","body":"The card is pre-selected.","state":"open",
			"html_url":"https://github.com/acme/shop/issues/12","updated_at":"2026-11-20T10:00:00Z"}`)
	})
	i, err := c.Issue(ctx, "acme/shop", 12)
	if err != nil {
		t.Fatal(err)
	}
	if i.Number != 12 || i.Title != "Pay with a saved card" || i.Body != "The card is pre-selected." || i.State != "open" ||
		i.URL != "https://github.com/acme/shop/issues/12" || i.UpdatedAt.Year() != 2026 || i.PullRequest != nil {
		t.Fatalf("issue: %+v", i)
	}
}

func TestOpenIssues(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/repos/acme/shop/issues" || q.Get("state") != "open" || q.Get("labels") != "user story" || q.Get("per_page") != "100" {
			t.Errorf("request: %s ? %v", r.URL.Path, q)
		}
		// GitHub lists pull requests as issues too.
		io.WriteString(w, `[{"number":30,"title":"Klarna"},{"number":31,"title":"A pull request","pull_request":{}},{"number":32,"title":"Refunds"}]`)
	})
	issues, err := c.OpenIssues(ctx, "acme/shop", "user story")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || issues[0].Number != 30 || issues[1].Number != 32 {
		t.Fatalf("the pull request must not be in the list: %+v", issues)
	}
}

func TestCreateIssue(t *testing.T) {
	var sent map[string]any
	var contentType string
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/repos/acme/shop/issues" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		contentType = r.Header.Get("Content-Type")
		sent = nil
		json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(201)
		io.WriteString(w, `{"number":500,"title":"Wrong currency","html_url":"https://github.com/acme/shop/issues/500","state":"open"}`)
	})
	i, err := c.CreateIssue(ctx, "acme/shop", "Wrong currency", "The total is in USD.", []string{"bug"})
	if err != nil || i.Number != 500 || i.URL != "https://github.com/acme/shop/issues/500" {
		t.Fatalf("CreateIssue: %+v, %v", i, err)
	}
	if contentType != "application/json" || sent["title"] != "Wrong currency" || sent["body"] != "The total is in USD." {
		t.Fatalf("sent: %v (%s)", sent, contentType)
	}
	if labels, _ := sent["labels"].([]any); len(labels) != 1 || labels[0] != "bug" {
		t.Fatalf("labels: %v", sent["labels"])
	}
	// With no labels, the field is not sent at all.
	if _, err := c.CreateIssue(ctx, "acme/shop", "t", "b", nil); err != nil {
		t.Fatal(err)
	}
	if _, has := sent["labels"]; has {
		t.Fatalf("an issue with no labels must not send the field: %v", sent)
	}
}

func TestFile(t *testing.T) {
	const code = "test('pays', async () => {\n  // ›\n})\n"
	var path string
	answer := ""
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		io.WriteString(w, answer)
	})
	// GitHub breaks the base64 text into lines.
	b64 := base64.StdEncoding.EncodeToString([]byte(code))
	half := len(b64) / 2
	raw, _ := json.Marshal(map[string]string{"encoding": "base64", "content": b64[:half] + "\n" + b64[half:] + "\n"})
	answer = string(raw)
	got, err := c.File(ctx, "acme/shop", "/tests/my checkout #1.spec.ts", "")
	if err != nil || got != code {
		t.Fatalf("File: %q, %v", got, err)
	}
	// A space and a "#" in the name must not end the path.
	if path != "/repos/acme/shop/contents/tests/my%20checkout%20%231.spec.ts" {
		t.Fatalf("path: %s", path)
	}

	// A file of more than 1 MB comes with the encoding "none".
	answer = `{"encoding":"none","content":""}`
	if _, err := c.File(ctx, "acme/shop", "big.ts", ""); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("a file that is not base64: %v", err)
	}
	answer = `{"encoding":"base64","content":"%%%"}`
	if _, err := c.File(ctx, "acme/shop", "bad.ts", ""); err == nil {
		t.Fatal("damaged base64 must give an error")
	}
	// A branch goes in the ref of the query.
	answer = string(raw)
	var query string
	c = fake(t, func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.EscapedPath(), r.URL.RawQuery
		io.WriteString(w, answer)
	})
	if _, err := c.File(ctx, "acme/shop", "tests/Open the Import & Export screen.feature", "release/2.0"); err != nil {
		t.Fatal(err)
	}
	if path != "/repos/acme/shop/contents/tests/Open%20the%20Import%20&%20Export%20screen.feature" || query != "ref=release%2F2.0" {
		t.Fatalf("path %s query %s", path, query)
	}
}

func TestTree(t *testing.T) {
	var path, query string
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.EscapedPath(), r.URL.RawQuery
		if strings.HasSuffix(r.URL.Path, "/gone") {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, `{"sha":"c1","truncated":true,"tree":[
			{"path":"tests","type":"tree","sha":"t1"},
			{"path":"tests/a b.spec.ts","type":"blob","sha":"b1","size":40},
			{"path":"vendor/lib","type":"commit","sha":"s1"}]}`)
	})
	files, truncated, err := c.Tree(ctx, "acme/shop", "9c41e07aa1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/repos/acme/shop/git/trees/9c41e07aa1" || query != "recursive=1" {
		t.Errorf("request: %s?%s", path, query)
	}
	// Only the files: no folders and no submodules.
	if want := []TreeEntry{{Path: "tests/a b.spec.ts", Type: "blob", SHA: "b1", Size: 40}}; fmt.Sprint(files) != fmt.Sprint(want) || !truncated {
		t.Errorf("files: %v truncated %v", files, truncated)
	}
	if _, _, err := c.Tree(ctx, "acme/shop", "gone"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a commit that is not there: %v", err)
	}
}

func TestBlob(t *testing.T) {
	var path string
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		raw, _ := json.Marshal(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("Feature: Pay\n"))})
		w.Write(raw)
	})
	text, err := c.Blob(ctx, "acme/shop", "b1")
	if err != nil || text != "Feature: Pay\n" {
		t.Fatalf("Blob: %q, %v", text, err)
	}
	if path != "/repos/acme/shop/git/blobs/b1" {
		t.Errorf("path: %s", path)
	}
}

func TestHead(t *testing.T) {
	paths := []string{}
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		if strings.HasSuffix(r.URL.Path, "/gone") {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, `{"sha":"9c41e07aa1","commit":{"message":"Fix the cart"}}`)
	})
	// No branch: the default branch of the repository.
	if sha, err := c.Head(ctx, "acme/shop", ""); err != nil || sha != "9c41e07aa1" {
		t.Fatalf("head of the default branch: %q, %v", sha, err)
	}
	// A branch name with a slash is one part of the address.
	if _, err := c.Head(ctx, "acme/shop", "feature/pay"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/repos/acme/shop/commits/HEAD", "/repos/acme/shop/commits/feature%2Fpay"}; fmt.Sprint(paths) != fmt.Sprint(want) {
		t.Errorf("paths: %v, want %v", paths, want)
	}
	if _, err := c.Head(ctx, "acme/shop", "gone"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a branch that is not there: %v", err)
	}
}

func TestCompare(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/shop/compare/aaa111...bbb222" || r.URL.Query().Get("per_page") != "300" {
			t.Errorf("request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		io.WriteString(w, `{"status":"ahead","files":[
			{"filename":"src/cart/total.ts","status":"modified","additions":4},
			{"filename":"src/pay/old.ts","status":"removed"}]}`)
	})
	files, err := c.Compare(ctx, "acme/shop", "aaa111", "bbb222")
	if err != nil {
		t.Fatal(err)
	}
	want := []ChangedFile{{Path: "src/cart/total.ts", Status: "modified"}, {Path: "src/pay/old.ts", Status: "removed"}}
	if fmt.Sprint(files) != fmt.Sprint(want) {
		t.Errorf("files: %v, want %v", files, want)
	}
}

// OnAuth gets each answer: a 401 is a refused token with the words of
// GitHub, and each other answer (also 404) is a token that GitHub accepted.
// A request that does not reach GitHub calls nothing.
func TestOnAuth(t *testing.T) {
	status, body := 0, ""
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
	type call struct {
		ok  bool
		msg string
	}
	var calls []call
	c.OnAuth = func(ok bool, msg string) { calls = append(calls, call{ok, msg}) }
	status, body = 401, `{"message":"Bad credentials"}`
	c.CanRead(ctx, "acme/shop")
	status, body = 404, `{"message":"Not Found"}`
	c.CanRead(ctx, "acme/shop")
	status, body = 200, `{}`
	c.CanRead(ctx, "acme/shop")
	// A proxy or an outage answers 5xx: that says nothing about the token.
	status, body = 502, `{"message":"Bad gateway"}`
	c.CanRead(ctx, "acme/shop")
	status, body = 503, ``
	c.CanRead(ctx, "acme/shop")
	// GitHub answers 403 for a good token that it blocks (a rate limit).
	status, body = 403, `{"message":"API rate limit exceeded"}`
	c.CanRead(ctx, "acme/shop")
	want := []call{{false, "Bad credentials"}, {true, ""}, {true, ""}, {true, ""}}
	if fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("OnAuth calls: %v, want %v", calls, want)
	}
	calls = nil
	off := New("http://127.0.0.1:1", "t")
	off.OnAuth = c.OnAuth
	if err := off.CanRead(ctx, "acme/shop"); err == nil || len(calls) != 0 {
		t.Fatalf("no answer: err %v, calls %v", err, calls)
	}
}
