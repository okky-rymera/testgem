package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

func (a *app) setKey(t *testing.T) {
	t.Helper()
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{APIKey: ptr("sk-ant-test-key-1234")}, nil)
}

func (a *app) inbox(t *testing.T, key, show string) api.Inbox {
	t.Helper()
	var in api.Inbox
	a.must(200, "GET", "/api/projects/"+key+"/inbox?show="+show, nil, &in)
	return in
}

func TestAIKeyAndPause(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	// With no key the AI is off, and a draft request says so.
	var st api.AIStatus
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "off" {
		t.Fatalf("no key: state %q, want off", st.State)
	}
	text := api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}
	a.must(409, "POST", "/api/projects/CHK/ai/draft", text, nil)

	// The key is stored encrypted. The API never gives it back.
	a.setKey(t)
	var settings api.AISettings
	a.must(200, "GET", "/api/admin/ai", nil, &settings)
	raw, _ := json.Marshal(settings)
	if !settings.HasKey || settings.KeyHint != "1234" || strings.Contains(string(raw), "sk-ant-test") {
		t.Fatalf("AI settings: %s", raw)
	}
	var stored string
	a.pool.QueryRow(ctx, `select value::text from settings where key = 'ai'`).Scan(&stored)
	if strings.Contains(stored, "sk-ant-test") || !strings.Contains(stored, "key_enc") {
		t.Fatalf("the key is in the database in plain text: %s", stored)
	}
	var test api.TestResult
	a.must(200, "POST", "/api/admin/ai/test", nil, &test)
	if !test.OK {
		t.Fatalf("key test: %+v", test)
	}

	// The provider refuses the key. The AI pauses and the job waits.
	a.ai.mode = "key"
	a.must(202, "POST", "/api/projects/CHK/ai/draft", text, nil)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "paused" || !strings.Contains(st.Reason, "spend limit") || len(st.Waiting) != 1 || st.Since == nil {
		t.Fatalf("after a key error: %+v", st)
	}
	calls := a.ai.calls
	a.srv.WorkAll(ctx) // a paused AI makes no calls
	if a.ai.calls != calls {
		t.Fatal("the worker called the model while the AI was paused")
	}

	// An admin saves a key that works. The job that waited runs.
	a.ai.mode = ""
	a.setKey(t)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "ok" || len(st.Waiting) != 0 {
		t.Fatalf("after the fix: %+v", st)
	}
	if got := a.inbox(t, "CHK", ""); len(got.Items) != 2 || got.Counts["draft"] != 2 {
		t.Fatalf("inbox after the job ran: %+v", got.Counts)
	}

	// The provider is overloaded. testgem tries again later; it does not pause.
	a.ai.mode = "busy"
	a.must(202, "POST", "/api/projects/CHK/ai/draft", text, nil)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "delayed" || len(st.Waiting) != 1 {
		t.Fatalf("after an overload: %+v", st)
	}
	a.ai.mode = ""
	a.pool.Exec(ctx, `update ai_jobs set run_after = now() where status = 'queued'`)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "ok" {
		t.Fatalf("after the retry: %+v", st)
	}

	// The spend is counted, and the monthly limit of testgem pauses the AI.
	a.must(200, "GET", "/api/admin/ai", nil, &settings)
	if settings.SpentUSD <= 0 {
		t.Fatalf("spend is not counted: %+v", settings)
	}
	a.pool.Exec(ctx, `update ai_jobs set cost_usd = 5`)
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{MonthlyLimitUSD: ptr(4.0)}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", text, nil)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "paused" || !strings.Contains(st.Reason, "monthly limit") {
		t.Fatalf("over the monthly limit: %+v", st)
	}

	// In the next month the spend is under the limit again. The pause ends
	// with no action of an admin, and the job that waited runs.
	a.pool.Exec(ctx, `update ai_jobs set created_at = now() - interval '40 days' where status <> 'queued'`)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if st.State != "ok" || len(st.Waiting) != 0 {
		t.Fatalf("in a new month the limit pause must end: %+v", st)
	}

	// Only an admin sees the AI settings.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "tester pass 1"}, nil)
	lena := newClient(t, a.base)
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "tester pass 1"}, nil)
	lena.must(403, "GET", "/api/admin/ai", nil, nil)
	lena.must(200, "GET", "/api/ai/status", nil, nil)
}

func TestInboxDrafts(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.setKey(t)
	a.must(422, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "too short"}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(ctx)

	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 2 || in.Items[0].Kind != "draft" || in.Items[0].AcceptLabel != "Accept case" || len(in.Items[0].Change) < 2 {
		t.Fatalf("inbox: %+v", in.Items)
	}
	// A draft is a real case with a number, but it is not in a run until a person accepts it.
	var list api.CaseList
	a.must(200, "GET", "/api/projects/CHK/cases?review_state=draft", nil, &list)
	if list.Total != 2 {
		t.Fatalf("draft cases: %d, want 2", list.Total)
	}
	var types []api.RunType
	a.must(200, "GET", "/api/projects/CHK/run-types", nil, &types)
	if types[2].Name != "Full" || types[2].CaseCount != 0 {
		t.Fatalf("a draft must not count for a run: %+v", types[2])
	}

	var ov api.Overview
	a.must(200, "GET", "/api/projects/CHK/overview", nil, &ov)
	if ov.Cases != 0 || len(ov.Attention) != 1 || ov.Attention[0].Count != 2 || ov.Attention[0].Link != "/inbox" {
		t.Fatalf("overview with 2 drafts that wait: %+v", ov)
	}

	keep, drop := in.Items[0], in.Items[1]
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", drop.ID), nil, nil)
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", keep.ID), nil, nil)
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", keep.ID), nil, nil)

	var c api.Case
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", *keep.CaseNumber), nil, &c)
	if c.ReviewState != "accepted" || c.Archived {
		t.Fatalf("accepted draft: %+v", c)
	}
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", *drop.CaseNumber), nil, &c)
	if !c.Archived {
		t.Fatal("a rejected draft must leave the lists")
	}
	var history []api.Version
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/versions", *keep.CaseNumber), nil, &history)
	if history[0].AuthorKind != "ai" || history[0].Source != "case_draft" || history[0].Acceptance != "accepted" || history[0].AcceptedBy == nil {
		t.Fatalf("version of the accepted draft: %+v", history[0])
	}
	if got := a.inbox(t, "CHK", ""); len(got.Items) != 0 {
		t.Fatalf("inbox must be empty: %d", len(got.Items))
	}
	if done := a.inbox(t, "CHK", "done"); len(done.Items) != 2 {
		t.Fatalf("decided proposals: %d, want 2", len(done.Items))
	}
}

func TestFailureLabelsAutoAcceptAndUndo(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for _, title := range []string{"Pay with a saved card", "Order email", "Refund"} {
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Tags: []string{"smoke"}}}, nil)
	}
	a.setKey(t)
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	report := api.PlaywrightReport{RunKey: "gh-1", RunType: "smoke", Tests: []api.PlaywrightTest{
		{Title: "pays", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"},
		{Title: "email", File: "tests/mail.spec.ts", Line: 9, Tags: []string{"@CHK-TC2"}, Status: "failed", Error: "connect ECONNREFUSED mailhog:8025"},
		{Title: "refund", File: "tests/refund.spec.ts", Line: 4, Tags: []string{"@CHK-TC3"}, Status: "failed", Error: "unclear error"},
	}}
	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(report)
	req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", &buf)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
		t.Fatalf("report: %v %v", res, err)
	}

	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if *run.RuleMet {
		t.Fatal("two failures: the smoke rule must not be met")
	}
	a.srv.WorkAll(ctx)

	// The rule for labels is "accept automatically at 90% or more". The
	// environment label (95%) is accepted. The unclear one (40%) waits.
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].Kind != "label" || *in.Items[0].Confidence != 40 || in.AutoToday != 1 {
		t.Fatalf("inbox after triage: %+v auto today %d", in.Items, in.AutoToday)
	}
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if run.AISummary == "" {
		t.Fatal("the run has no AI summary")
	}
	if l := run.Items[1].Results[0].FailureLabel; l == nil || *l != "environment" {
		t.Fatalf("label of the mail failure: %v", l)
	}
	if run.Items[2].Results[0].FailureLabel != nil {
		t.Fatal("a proposal that waits must not label the result")
	}

	// A person sets the label of the last failure to environment too. Now no
	// failure counts against the run, so the rule is met.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/runs/1/results/%d/label", run.Items[2].Results[0].ID), api.LabelRequest{Label: "environment"}, &run)
	if !*run.RuleMet {
		t.Fatal("only environment failures: the rule must be met")
	}

	// Undo the automatic accept. The label goes away and the rule is not met again.
	done := a.inbox(t, "CHK", "done")
	if len(done.Items) != 1 || done.Items[0].Status != "auto_accepted" || done.Items[0].UndoUntil == nil {
		t.Fatalf("auto-accepted proposal: %+v", done.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", done.Items[0].ID), nil, nil)
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if run.Items[1].Results[0].FailureLabel != nil || *run.RuleMet {
		t.Fatalf("after undo: label %v, rule met %v", run.Items[1].Results[0].FailureLabel, *run.RuleMet)
	}
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/undo", done.Items[0].ID), nil, nil)

	// With the rule "ask me first", nothing is accepted automatically.
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"label": {Mode: "ask"}}}, nil)
	a.pool.Exec(ctx, `update run_results set failure_label = null; delete from ai_suggestions`)
	a.must(200, "POST", "/api/projects/CHK/runs/1/reopen", nil, nil)
	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil)
	a.srv.WorkAll(ctx)
	if in := a.inbox(t, "CHK", ""); len(in.Items) != 2 || in.AutoToday != 0 {
		t.Fatalf("with 'ask me first': %d waiting, %d automatic", len(in.Items), in.AutoToday)
	}
	// A rule that is locked cannot be changed.
	var settings api.AISettings
	a.must(200, "PATCH", "/api/admin/ai", api.AISettingsUpdate{Rules: map[string]api.AIRule{"dup": {Mode: "auto"}}}, &settings)
	if settings.Rules["dup"].Mode != "ask" || !settings.Rules["dup"].Locked {
		t.Fatalf("the shared step rule must stay 'always ask': %+v", settings.Rules["dup"])
	}

	var acts []api.Activity
	a.must(200, "GET", "/api/admin/activity", nil, &acts)
	text, _ := json.Marshal(acts)
	if !strings.Contains(string(text), "An auto-accept rule accepted") || !strings.Contains(string(text), "Undid") {
		t.Fatalf("activity log: %s", text)
	}
}

// fakeGitHub is a small copy of the GitHub API.
type fakeGitHub struct {
	mu      sync.Mutex
	issues  map[int]map[string]any
	files   map[string]string
	created []map[string]any
	// head is the newest commit. changed are the files of a compare.
	head     string
	changed  []string
	compared []string // each "base...head" that testgem asked for
	lostBase bool     // a compare answers "not found"
	// webIssues are the issues of a second repository, acme/web.
	webIssues map[int]map[string]any
	// branches are the files of other branches than the default branch.
	branches map[string]map[string]string
	// blobReads counts the reads of file contents by their hash.
	blobReads int
	// truncated: the list of files is a part only.
	truncated bool
	// noCommits: the repository has no commit to give (each ref is "not found").
	noCommits bool
	// treeReads counts the reads of the list of files.
	treeReads int
	// refuse: GitHub refuses each token, as for a token that expired.
	refuse atomic.Bool
}

// blobSHA is the content hash that the fake gives a file: 40 hex
// characters, as a git blob hash.
func blobSHA(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))[:40] }

func (g *fakeGitHub) handler() http.Handler {
	mux := http.NewServeMux()
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer ghp_good" || g.refuse.Load() {
			w.WriteHeader(401)
			io.WriteString(w, `{"message":"Bad credentials"}`)
			return false
		}
		return true
	}
	write := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		if auth(w, r) {
			write(w, map[string]any{"login": "maya"})
		}
	})
	mux.HandleFunc("GET /repos/acme/shop", func(w http.ResponseWriter, r *http.Request) {
		if auth(w, r) {
			write(w, map[string]any{"full_name": "acme/shop"})
		}
	})
	mux.HandleFunc("GET /repos/acme/shop/commits/{ref}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		ref := r.PathValue("ref")
		switch {
		case !auth(w, r):
		case g.noCommits:
			w.WriteHeader(404)
		case ref != "HEAD" && g.branches[ref] != nil:
			write(w, map[string]any{"sha": "branch:" + ref})
		case ref != "HEAD" && ref != g.head:
			w.WriteHeader(404)
		case g.head == "":
			// No head set: the default branch has the commit "main".
			write(w, map[string]any{"sha": "main"})
		default:
			write(w, map[string]any{"sha": g.head})
		}
	})
	// The list of files of a commit. A commit "branch:<name>" has the files
	// of that branch; each other commit has the files of the default branch.
	mux.HandleFunc("GET /repos/acme/shop/git/trees/{commit}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if !auth(w, r) {
			return
		}
		g.treeReads++
		files := g.files
		if b, ok := strings.CutPrefix(r.PathValue("commit"), "branch:"); ok {
			files = g.branches[b]
		}
		tree := []map[string]any{}
		for p, text := range files {
			tree = append(tree, map[string]any{"path": p, "type": "blob", "sha": blobSHA(text), "size": len(text)})
		}
		write(w, map[string]any{"tree": tree, "truncated": g.truncated})
	})
	mux.HandleFunc("GET /repos/acme/shop/git/blobs/{sha}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if !auth(w, r) {
			return
		}
		all := []map[string]string{g.files}
		for _, b := range g.branches {
			all = append(all, b)
		}
		for _, files := range all {
			for _, text := range files {
				if blobSHA(text) == r.PathValue("sha") {
					g.blobReads++
					write(w, map[string]any{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(text))})
					return
				}
			}
		}
		w.WriteHeader(404)
	})
	mux.HandleFunc("GET /repos/acme/shop/compare/{basehead}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if !auth(w, r) {
			return
		}
		g.compared = append(g.compared, r.PathValue("basehead"))
		if g.lostBase {
			w.WriteHeader(404)
			return
		}
		files := []map[string]any{}
		for _, f := range g.changed {
			files = append(files, map[string]any{"filename": f, "status": "modified"})
		}
		write(w, map[string]any{"files": files})
	})
	mux.HandleFunc("GET /repos/acme/shop/issues/{n}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		var n int
		fmt.Sscan(r.PathValue("n"), &n)
		if is, ok := g.issues[n]; ok && auth(w, r) {
			write(w, is)
		} else if !ok {
			w.WriteHeader(404)
		}
	})
	mux.HandleFunc("GET /repos/acme/web/issues/{n}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		var n int
		fmt.Sscan(r.PathValue("n"), &n)
		if is, ok := g.webIssues[n]; ok && auth(w, r) {
			write(w, is)
		} else if !ok {
			w.WriteHeader(404)
		}
	})
	mux.HandleFunc("GET /repos/acme/shop/issues", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		out := []any{}
		for _, is := range g.issues {
			if is["label"] == r.URL.Query().Get("labels") {
				out = append(out, is)
			}
		}
		write(w, out)
	})
	mux.HandleFunc("POST /repos/acme/shop/issues", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.refuse.Load() {
			w.WriteHeader(401)
			io.WriteString(w, `{"message":"Bad credentials"}`)
			return
		}
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		g.created = append(g.created, in)
		w.WriteHeader(201)
		write(w, map[string]any{"number": 500, "title": in["title"], "html_url": "https://github.test/acme/shop/issues/500", "state": "open"})
	})
	mux.HandleFunc("GET /repos/acme/shop/contents/{path...}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		text, ok := g.files[r.PathValue("path")]
		if !ok {
			w.WriteHeader(404)
			return
		}
		write(w, map[string]any{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(text))})
	})
	return mux
}

func issue(n int, title, body, label string) map[string]any {
	return map[string]any{"number": n, "title": title, "body": body, "state": "open", "label": label,
		"html_url": fmt.Sprintf("https://github.test/acme/shop/issues/%d", n), "updated_at": "2026-11-20T10:00:00Z"}
}

// The test of CHK-TC1 has no step names, so the AI reads its code. The fake AI
// says that a test follows its case when its code has "same meaning" in it.
const specV1 = `import { test } from '@playwright/test'

test('pays with a saved card', { tag: '@CHK-TC1' }, async ({ page }) => {
  // same meaning as the case
  await page.getByRole('button', { name: 'Pay now' }).click()
})

test('other', async () => { /* same meaning */ })
`

func TestGitHub(t *testing.T) {
	gh := &fakeGitHub{
		issues: map[int]map[string]any{
			12: issue(12, "Pay with a saved card", "The default saved card is pre-selected.", ""),
			30: issue(30, "Klarna for orders of $35 or more", "Show Klarna at $35.", "story"),
		},
		files: map[string]string{"tests/checkout.spec.ts": specV1},
	}
	ghServer := httptest.NewServer(gh.handler())
	defer ghServer.Close()

	a := newFullApp(t, ghServer.URL)
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "github.com/acme/shop"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a saved card",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Select Pay now.", Expected: "The order is confirmed."}}}}, nil)

	// Before GitHub is connected, the sync says what is missing.
	var rep api.SyncReport
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	if !strings.Contains(rep.Messages[0], "not connected") {
		t.Fatalf("sync with no token: %v", rep.Messages)
	}
	a.must(422, "POST", "/api/projects/CHK/cases/1/issues", api.IssueLinkRequest{Issue: "#12"}, nil)

	// A wrong token is not saved. A good token is stored encrypted.
	a.must(422, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_wrong")}, nil)
	var ghs api.GitHubSettings
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, &ghs)
	if !ghs.HasToken || ghs.Login != "maya" {
		t.Fatalf("github settings: %+v", ghs)
	}
	var stored string
	a.pool.QueryRow(ctx, `select value::text from settings where key = 'github'`).Scan(&stored)
	if strings.Contains(stored, "ghp_good") {
		t.Fatal("the GitHub token is in the database in plain text")
	}

	// Link an issue to the case.
	var links []api.CaseIssue
	a.must(200, "POST", "/api/projects/CHK/cases/1/issues", api.IssueLinkRequest{Issue: "https://github.test/acme/shop/issues/12"}, &links)
	if len(links) != 1 || links[0].Title != "Pay with a saved card" {
		t.Fatalf("issue links: %+v", links)
	}
	a.must(422, "POST", "/api/projects/CHK/cases/1/issues", api.IssueLinkRequest{Issue: "#999"}, nil)

	// A Playwright report makes CHK-1 automated and gives its file and line.
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	post := func(key string, tests ...api.PlaywrightTest) {
		t.Helper()
		var buf bytes.Buffer
		json.NewEncoder(&buf).Encode(api.PlaywrightReport{RunKey: key, Tests: tests})
		req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", &buf)
		req.Header.Set("Authorization", "Bearer "+tok.Secret)
		if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
			t.Fatalf("report: %v %v", res, err)
		}
	}
	post("gh-1",
		api.PlaywrightTest{Title: "pays with a saved card", File: "tests/checkout.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"},
		api.PlaywrightTest{Title: "other", File: "tests/checkout.spec.ts", Line: 7, Status: "passed"})
	a.srv.WorkAll(ctx)
	// The test with no tag gets a draft case. The AI saw its code.
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].Kind != "drift" || !strings.Contains(in.Items[0].After, "Add the tag @CHK-TC2 to the test") {
		t.Fatalf("draft for the test with no case: %+v", in.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[0].ID), nil, nil)

	// First sync: the story with no case gets a draft. The code is the base.
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{StoryLabel: ptr("story")}, nil)
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.srv.WorkAll(ctx)
	in = a.inbox(t, "CHK", "")
	if len(in.Items) != 2 || in.Items[0].Kind != "gap" || !strings.Contains(in.Items[0].Source, "#30") {
		t.Fatalf("after the first sync: %v / %+v", rep.Messages, in.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[0].ID), nil, nil)
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", in.Items[1].ID), nil, nil)
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/issues", *in.Items[0].CaseNumber), nil, &links)
	if len(links) != 1 || links[0].Number != 30 {
		t.Fatalf("the accepted gap draft must link issue 30: %+v", links)
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.SyncState != "in_sync" {
		t.Fatalf("after the first sync CHK-1 is %q, want in_sync", c.SyncState)
	}
	// A second sync with no change finds nothing new.
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.srv.WorkAll(ctx)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 0 || !strings.Contains(rep.Messages[0], "All in sync") {
		t.Fatalf("second sync: %v, %d proposals", rep.Messages, len(in.Items))
	}

	// Someone adds a test above the test of CHK-1. The code of that test did
	// not change, only its line. That is not drift.
	gh.mu.Lock()
	gh.files["tests/checkout.spec.ts"] = strings.Replace(specV1, "test('pays", "test('new test above', async () => {\n  // …\n})\n\ntest('pays", 1)
	gh.mu.Unlock()
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 0 || c.SyncState != "in_sync" || *c.CodeLine != 7 {
		t.Fatalf("a test that only moved: %d proposals, %s, line %d. Sync said: %v", len(in.Items), c.SyncState, *c.CodeLine, rep.Messages)
	}
	gh.mu.Lock()
	gh.files["tests/checkout.spec.ts"] = specV1
	gh.mu.Unlock()

	// The issue text and the test code change. The test gets a step name that
	// is not the step of the case: the code does not follow the case.
	gh.mu.Lock()
	gh.issues[12]["body"] = "The default saved card is pre-selected. An expired card cannot be used."
	gh.files["tests/checkout.spec.ts"] = specSteps
	gh.mu.Unlock()
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	// The check of the changed test waits for the AI: the case is not green, and not drifted yet.
	if c.CodeCompare != "waiting" || c.SyncState != "in_sync" || !slices.ContainsFunc(rep.Messages, func(m string) bool { return strings.Contains(m, "1 test is new or changed. The AI checks") }) {
		t.Fatalf("the changed test waits for the AI: CHK-1 is %q %q. Sync said: %v", c.CodeCompare, c.SyncState, rep.Messages)
	}
	// The sync asks the AI two times: about the story, and about the changed test.
	calls := a.ai.calls
	a.srv.WorkAll(ctx)
	if a.ai.calls != calls+2 {
		t.Fatalf("the sync must ask the AI two times (the story, the changed test), got %d calls", a.ai.calls-calls)
	}
	// The fake AI says that the test does not follow the case: a person must look.
	var code api.CaseCode
	a.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if code.Compare != "differs" || code.SyncState != "drifted" || len(code.Findings) != 1 || !strings.Contains(code.ApprovedCode, "same meaning") ||
		len(code.StepDiffs) != 1 || code.StepDiffs[0].Code.Action != "Select Pay now and wait for the payment frame" {
		t.Fatalf("the Automation tab: %+v", code)
	}
	// A person asks for "Update from the code".
	a.must(202, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil)
	a.must(409, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil) // one waits already
	a.srv.WorkAll(ctx)
	// Both updates keep the expected results that a person wrote: they get the
	// rules for an update, not the rules for new steps. A draft gets the rules
	// for new steps.
	issue, fromCode, drafts := 0, 0, 0
	for _, sent := range a.ai.sent {
		switch {
		case strings.Contains(sent, "Write the test cases that this text needs"):
			drafts++
			if !strings.Contains(sent, "Give an expected result only when the person must check something") || strings.Contains(sent, "Keep the expected result") {
				t.Fatalf("the rules of a draft:\n%s", sent)
			}
			continue
		case strings.Contains(sent, "The issue that this test case tests changed"):
			issue++
		case strings.Contains(sent, "A person asked to change this test case"):
			fromCode++
		default:
			continue
		}
		if !strings.Contains(sent, "Keep the expected result of each step that you do not change") || strings.Contains(sent, "Leave it empty for a step") {
			t.Fatalf("the rules of an update:\n%s", sent)
		}
	}
	if issue == 0 || fromCode == 0 || drafts == 0 {
		t.Fatalf("the model got %d updates for the issue, %d from the code and %d drafts, want each", issue, fromCode, drafts)
	}

	// Story change: the rule is "ask", so it waits. Update from the code: it
	// always waits for a lead or an admin, because its accept approves the
	// test. No rule accepts it.
	in = a.inbox(t, "CHK", "")
	upd := slices.IndexFunc(in.Items, func(x api.Suggestion) bool { return x.Type == "update" && x.Kind == "drift" })
	if upd < 0 || in.Items[upd].Status != "pending" || slices.ContainsFunc(a.inbox(t, "CHK", "done").Items, func(x api.Suggestion) bool { return x.Status == "auto_accepted" }) {
		t.Fatalf("the update from the code must wait for a person: %+v", in.Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[upd].ID), nil, nil)
	var history []api.Version
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &history)
	if len(history) != 2 || history[0].AuthorKind != "ai" || history[0].Source != "code_drift" || history[0].Acceptance != "accepted" || history[0].AcceptedBy == nil {
		t.Fatalf("history after the accept: %+v", history[0])
	}
	// The person took the code as the truth: the case is in sync with no
	// sync, the code is the approved copy, and the warning is gone.
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	a.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if c.SyncState != "in_sync" || !strings.Contains(c.Steps[0].Action, "payment frame") || code.Compare != "same" || code.CheckedHow != "update" ||
		code.CheckedBy == nil || code.ApprovedCode != code.Code {
		t.Fatalf("case after the update from the code: %s / %+v / %+v", c.SyncState, c.Steps, code)
	}
	a.must(409, "POST", "/api/projects/CHK/cases/1/code-update", nil, nil) // it follows the code now
	// The story proposal was written for version 1. The update made version
	// 2, so testgem dropped that proposal and asked the AI again.
	a.srv.WorkAll(ctx)
	in = a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].Kind != "stale" {
		t.Fatalf("the story change must wait in the inbox: %+v", in.Items)
	}
	stale := in.Items[0]

	var ov api.Overview
	a.must(200, "GET", "/api/projects/CHK/overview", nil, &ov)
	if ov.Cases != 3 || len(ov.LatestByType) != 1 || len(ov.Trend) != 1 || ov.AutomatedPct != 67 {
		t.Fatalf("overview: %+v", ov)
	}

	// Undo the AI change from the case history. The case gets version 3 with
	// the old steps, and the approved copy of the test is the old one again.
	a.must(409, "POST", "/api/projects/CHK/cases/1/versions/1/undo", nil, nil) // version 1 is not an AI change
	a.must(200, "POST", "/api/projects/CHK/cases/1/versions/2/undo", nil, &c)
	a.must(200, "GET", "/api/projects/CHK/cases/1/code", nil, &code)
	if c.Version != 3 || c.Steps[0].Action != "Select Pay now." || c.CodeCompare != "waiting" || !strings.Contains(code.ApprovedCode, "same meaning") {
		t.Fatalf("after undo: version %d, %q, %s, approved: %s", c.Version, c.Steps[0].Action, c.CodeCompare, code.ApprovedCode)
	}
	// The AI checks the test again: the old steps do not follow the code, so the case is "drifted" again.
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.SyncState != "drifted" {
		t.Fatalf("after undo and the check: %s", c.SyncState)
	}
	// The undo made version 3. The story proposal for version 2 is out of
	// date again: it cannot be accepted, and a new one comes for version 3.
	a.must(409, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", stale.ID), nil, nil)
	a.srv.WorkAll(ctx)
	// The inbox holds the new story proposal, and the warning about the test of CHK-TC1.
	waits := a.proposals(t)
	if len(waits) != 1 || waits[0].Kind != "stale" || waits[0].ID == stale.ID || len(a.reviews(t)) != 1 {
		t.Fatalf("a new story proposal must wait: %+v", a.inbox(t, "CHK", "").Items)
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", waits[0].ID), nil, nil)
	a.must(200, "GET", "/api/projects/CHK/cases/1/versions", nil, &history)
	if len(history) != 4 || history[0].Source != "story_change" || history[0].Acceptance != "accepted" {
		t.Fatalf("history after the story change was accepted: %+v", history[0])
	}
	// The next sync does not propose the same change again.
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.srv.WorkAll(ctx)
	if len(a.proposals(t)) != 0 {
		t.Fatalf("after an undo the sync proposed the same change again: %+v", a.inbox(t, "CHK", "").Items)
	}

	// The test file is removed from the repository.
	gh.mu.Lock()
	delete(gh.files, "tests/checkout.spec.ts")
	gh.mu.Unlock()
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	in = a.inbox(t, "CHK", "")
	if len(in.Items) != 2 || in.Items[0].AcceptLabel != "Mark manual" {
		t.Fatalf("after the file was removed: %v / %+v", rep.Messages, in.Items)
	}
	for _, it := range in.Items {
		a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", it.ID), nil, nil)
	}
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	if c.Automation != "manual" || c.CodeFile != "" {
		t.Fatalf("after 'mark manual': %+v", c)
	}

	// File a bug for a failed result. The secret value is not in the report.
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Sign in with {password}."}},
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "hunter2"}}}}}, &c)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{c.Number}}, &run)
	res := run.Items[0].Results[0]
	base := fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, res.ID)
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed", Actual: new("The page shows an error.")}, nil)
	var draft api.BugDraft
	a.must(200, "POST", base+"/bug-draft", nil, &draft)
	if !draft.ByAI || draft.Title != "Order page shows the wrong currency" {
		t.Fatalf("bug draft: %+v", draft)
	}
	a.ai.mode = "busy" // with no AI answer, testgem gives the facts as a template
	a.must(200, "POST", base+"/bug-draft", nil, &draft)
	if draft.ByAI || !strings.Contains(draft.Body, "The page shows an error.") || strings.Contains(draft.Body, "hunter2") {
		t.Fatalf("template bug draft: %+v", draft)
	}
	a.must(200, "POST", base+"/bug", draft, &run)
	got := run.Items[0].Results[0]
	if got.IssueURL != "https://github.test/acme/shop/issues/500" || *got.FailureLabel != "product_bug" || len(gh.created) != 1 {
		t.Fatalf("after the bug was filed: %+v", got)
	}

	// Link another failure to an issue that exists already, then remove the link.
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check 2", CaseNumbers: []int{c.Number}}, &run)
	base = fmt.Sprintf("/api/projects/CHK/runs/%d/results/%d", run.Number, run.Items[0].Results[0].ID)
	a.must(409, "PUT", base+"/issue", api.IssueLinkRequest{Issue: "#12"}, nil) // not failed yet
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed"}, nil)
	a.must(422, "PUT", base+"/issue", api.IssueLinkRequest{Issue: "#999"}, nil)
	a.must(200, "PUT", base+"/issue", api.IssueLinkRequest{Issue: "#12"}, &run)
	if got := run.Items[0].Results[0]; !strings.HasSuffix(got.IssueURL, "/issues/12") || *got.FailureLabel != "product_bug" {
		t.Fatalf("link to an existing issue: %+v", got)
	}
	a.must(200, "PUT", base+"/issue", api.IssueLinkRequest{Issue: ""}, &run)
	if run.Items[0].Results[0].IssueURL != "" {
		t.Fatal("the link must be removed")
	}

	// Disconnect.
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("")}, &ghs)
	if ghs.HasToken {
		t.Fatal("the token must be removed")
	}
}

func TestDuplicateSteps(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	signIn := []api.Step{
		{Kind: api.StepInline, Action: "Open the login page.", Expected: "The sign-in form is shown."},
		{Kind: api.StepInline, Action: "Enter the email and the password.", Expected: "The account menu shows the name."},
	}
	mk := func(title string, extra api.Step, before bool) {
		steps := append(append([]api.Step{}, signIn...), extra)
		if before {
			steps = append([]api.Step{extra}, signIn...)
		}
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title, Steps: steps}}, nil)
	}
	mk("Pay", api.Step{Kind: api.StepInline, Action: "Pay."}, false)
	mk("Refund", api.Step{Kind: api.StepInline, Action: "Clear the cart."}, true)
	mk("Search", api.Step{Kind: api.StepInline, Action: "Search."}, false)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Other",
		Steps: []api.Step{{Kind: api.StepInline, Action: "Something else."}}}}, nil)

	// This part needs no AI key and no GitHub.
	var rep api.SyncReport
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	in := a.inbox(t, "CHK", "")
	if len(in.Items) != 1 || in.Items[0].Kind != "dup" || in.Items[0].AcceptLabel != "Create shared step" {
		t.Fatalf("duplicate proposal: %v / %+v", rep.Messages, in.Items)
	}
	// A second sync does not make the same proposal again.
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 1 {
		t.Fatalf("the same proposal came two times: %d", len(in.Items))
	}

	// A tester cannot accept it: it changes many cases.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Lena", Email: "lena@example.test", Role: api.RoleTester, Password: "tester pass 1"}, nil)
	lena := newClient(t, a.base)
	lena.must(200, "POST", "/api/login", api.LoginRequest{Email: "lena@example.test", Password: "tester pass 1"}, nil)
	lena.must(403, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[0].ID), nil, nil)

	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", in.Items[0].ID), nil, nil)
	var shared api.SharedStep
	a.must(200, "GET", "/api/projects/CHK/shared-steps/1", nil, &shared)
	if shared.UsedIn != 3 || len(shared.Steps) != 2 {
		t.Fatalf("shared step: used in %d, %d steps", shared.UsedIn, len(shared.Steps))
	}
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/2", nil, &c)
	if c.Version != 2 || len(c.Steps) != 2 || c.Steps[0].Action != "Clear the cart." || c.Steps[1].Kind != api.StepShared {
		t.Fatalf("CHK-2 after the accept: %+v", c.Steps)
	}
	// Nothing repeats now.
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	if in = a.inbox(t, "CHK", ""); len(in.Items) != 0 {
		t.Fatalf("after the shared step exists: %+v", in.Items)
	}
}

// With no AI key, testgem adds no AI jobs. A key that comes later must not
// start a burst of old work. But a change that was found is not lost.
func TestAIOffAddsNoJobs(t *testing.T) {
	gh := &fakeGitHub{
		issues: map[int]map[string]any{12: issue(12, "Pay with a saved card", "The default saved card is pre-selected.", "")},
		files:  map[string]string{},
	}
	ghServer := httptest.NewServer(gh.handler())
	defer ghServer.Close()
	a := newFullApp(t, ghServer.URL)
	a.setup()
	a.must(200, "PATCH", "/api/admin/github", api.GitHubSettingsUpdate{Token: ptr("ghp_good")}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK", RepoURL: "acme/shop"}, nil)
	a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{StoryLabel: ptr("story")}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a saved card"}}, nil)
	a.must(200, "POST", "/api/projects/CHK/cases/1/issues", api.IssueLinkRequest{Issue: "#12"}, nil)

	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(api.PlaywrightReport{RunKey: "gh-1", Tests: []api.PlaywrightTest{
		{Title: "e2e.spec.ts › pays", File: "tests/e2e.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "failed", Error: "boom"},
		{Title: "e2e.spec.ts › no tag", File: "tests/e2e.spec.ts", Line: 9, Status: "passed"},
	}})
	req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", &buf)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
		t.Fatalf("report: %v %v", res, err)
	}

	gh.mu.Lock()
	gh.issues[12]["body"] = "The default saved card is pre-selected. An expired card cannot be used."
	gh.issues[30] = issue(30, "Klarna", "Show Klarna.", "story")
	gh.mu.Unlock()
	var rep api.SyncReport
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	text := strings.Join(rep.Messages, " ")
	var jobs int
	a.pool.QueryRow(ctx, `select count(*) from ai_jobs`).Scan(&jobs)
	if jobs != 0 || !strings.Contains(text, "The AI is off") {
		t.Fatalf("with no AI key: %d jobs, sync said: %s", jobs, text)
	}
	// The repository has none of the test files. That is one warning about
	// the setup, not a "test is gone" proposal for each case.
	if !strings.Contains(text, "found none of the 1 test files") || len(a.inbox(t, "CHK", "").Items) != 0 {
		t.Fatalf("no test file in the repository: %s", text)
	}

	// A key is set. The next sync finds the issue change that waited, and the story with no case.
	a.setKey(t)
	a.must(200, "POST", "/api/projects/CHK/sync", nil, &rep)
	a.pool.QueryRow(ctx, `select count(*) from ai_jobs where kind in ('stale_case', 'draft_issue')`).Scan(&jobs)
	if jobs != 2 {
		t.Fatalf("after a key is set: %d jobs, want 2. Sync said: %v", jobs, rep.Messages)
	}
}

func TestAttachmentsDataRowsAndDefaults(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)

	// A shared step with a default for {base_url} and a secret default.
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in", Steps: []api.SharedLine{{Action: "Open {base_url}/login and enter {password}."}},
		Params: []api.SharedParam{{Key: "base_url", Type: api.ParamText, Default: "https://staging.acme.dev"}, {Key: "password", Type: api.ParamSecret, Default: "s3cret"}},
	}}, nil)
	one := 1
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a saved card",
		Steps:  []api.Step{{Kind: api.StepShared, SharedNumber: &one}, {Kind: api.StepInline, Action: "Pay with {card}."}},
		Params: []api.Param{{Key: "card", Type: api.ParamText}},
		Rows:   []api.DataRow{{Values: map[string]string{"card": "Visa"}}, {Values: map[string]string{"card": "Amex"}}, {Values: map[string]string{"card": "Mastercard"}}},
	}}, nil)

	// Playwright: one test for the whole case passes, the test of row 2 fails.
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(api.PlaywrightReport{RunKey: "gh-1", Tests: []api.PlaywrightTest{
		{Title: "pay.spec.ts › opens the payment step", File: "tests/pay.spec.ts", Line: 3, Tags: []string{"@CHK-TC1"}, Status: "passed"},
		{Title: "pay.spec.ts › pays with Amex", File: "tests/pay.spec.ts", Line: 9, Tags: []string{"@CHK-TC1-2"}, Status: "failed", Error: "timeout"},
		{Title: "pay.spec.ts › pays with Mastercard", File: "tests/pay.spec.ts", Line: 15, Tags: []string{"@CHK-TC1-3"}, Status: "passed"},
	}})
	req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", &buf)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("report: %v %v", res, err)
	}
	var receipt api.PlaywrightReceipt
	json.NewDecoder(res.Body).Decode(&receipt)

	var run api.Run
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	it := run.Items[0]
	if len(it.Results) != 3 || it.Results[0].Status != "passed" || it.Results[1].Status != "failed" || it.Results[2].Status != "passed" || it.Status != "failed" {
		t.Fatalf("results for each data row: %+v", it.Results)
	}
	if len(it.Results[0].Tests) != 1 || len(it.Results[1].Tests) != 2 || receipt.Results["1"] != it.Results[0].ID || receipt.Results["1-2"] != it.Results[1].ID {
		t.Fatalf("tests of each row: %d, %d; receipt %+v", len(it.Results[0].Tests), len(it.Results[1].Tests), receipt.Results)
	}
	if it.Defaults["base_url"] != "https://staging.acme.dev" || it.Defaults["password"] != "s3cret" {
		t.Fatalf("defaults of the shared step: %+v", it.Defaults)
	}

	// Attach a screenshot to the failed row.
	upload := func(c *http.Client, token, name, ctype string, body []byte) (int, api.Attachment) {
		t.Helper()
		var form bytes.Buffer
		mw := multipart.NewWriter(&form)
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, name))
		h.Set("Content-Type", ctype)
		part, _ := mw.CreatePart(h)
		part.Write(body)
		mw.Close()
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/projects/CHK/runs/1/results/%d/attachments", a.base, it.Results[1].ID), &form)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out api.Attachment
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	png := []byte("\x89PNG\r\n\x1a\n fake image bytes")
	st, att := upload(http.DefaultClient, tok.Secret, "amex-timeout.png", "image/png", png)
	if st != 201 || att.Size != int64(len(png)) {
		t.Fatalf("upload: status %d, %+v", st, att)
	}
	if st, _ := upload(http.DefaultClient, tok.Secret, "page.html", "text/html", []byte("<script>alert(1)</script>")); st != 415 {
		t.Fatalf("an HTML file must be refused: status %d", st)
	}
	if st, _ := upload(http.DefaultClient, "", "x.png", "image/png", png); st != 401 {
		t.Fatalf("upload with no sign-in: status %d", st)
	}
	a.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if got := run.Items[0].Results[1].Attachments; len(got) != 1 || got[0].Name != "amex-timeout.png" {
		t.Fatalf("attachments of the result: %+v", got)
	}
	// The file comes back to a signed-in member only, and never as a page.
	get, _ := a.http.Get(a.base + "/api/attachments/" + att.ID)
	body, _ := io.ReadAll(get.Body)
	if get.StatusCode != 200 || !bytes.Equal(body, png) || get.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(get.Header.Get("Content-Disposition"), "inline") {
		t.Fatalf("download: %d %v", get.StatusCode, get.Header)
	}
	if anon, _ := http.Get(a.base + "/api/attachments/" + att.ID); anon.StatusCode != 401 {
		t.Fatalf("download with no sign-in: status %d", anon.StatusCode)
	}

	// A viewer does not see the secret default.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Priya", Email: "priya@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	v := newClient(t, a.base)
	v.must(200, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "viewer pass 1"}, nil)
	v.must(200, "GET", "/api/projects/CHK/runs/1", nil, &run)
	if run.Items[0].Defaults["password"] == "s3cret" || run.Items[0].Defaults["base_url"] == "" {
		t.Fatalf("defaults for a viewer: %+v", run.Items[0].Defaults)
	}
	v.must(403, "DELETE", "/api/attachments/"+att.ID, nil, nil)

	// A closed run keeps its files. After a reopen, a member can delete one.
	a.must(http.StatusConflict, "DELETE", "/api/attachments/"+att.ID, nil, nil)
	a.must(200, "POST", "/api/projects/CHK/runs/1/reopen", map[string]any{}, nil)
	a.must(204, "DELETE", "/api/attachments/"+att.ID, nil, nil)
	if gone, _ := a.http.Get(a.base + "/api/attachments/" + att.ID); gone.StatusCode != 404 {
		t.Fatalf("after delete: status %d", gone.StatusCode)
	}
}

// A secret test data value can be in free text: a note of the tester, an
// error of Playwright. It must not reach the model.
func TestSecretsNeverReachTheModel(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
		Title: "Sign in", Steps: []api.SharedLine{{Action: "Enter {api_token}."}},
		Params: []api.SharedParam{{Key: "api_token", Type: api.ParamSecret, Default: "tok_live_9f8e7d"}},
	}}, nil)
	one := 1
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in",
		Steps:  []api.Step{{Kind: api.StepShared, SharedNumber: &one}, {Kind: api.StepInline, Action: "Sign in with {password}."}},
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "hunter2-secret"}}}}}, &c)
	var run api.Run
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "Check", CaseNumbers: []int{1}}, &run)
	base := fmt.Sprintf("/api/projects/CHK/runs/1/results/%d", run.Items[0].Results[0].ID)
	a.must(200, "PUT", base, api.ResultUpdate{Status: "failed", Actual: new("I typed hunter2-secret and tok_live_9f8e7d. The page shows an error.")}, nil)

	a.must(200, "POST", "/api/projects/CHK/runs/1/close", nil, nil) // starts the failure labels job
	a.srv.WorkAll(ctx)
	var draft api.BugDraft
	a.must(200, "POST", base+"/bug-draft", nil, &draft)
	if len(a.ai.sent) < 2 {
		t.Fatalf("the model got %d requests, want the triage and the bug draft", len(a.ai.sent))
	}
	for _, text := range a.ai.sent {
		if strings.Contains(text, "hunter2-secret") || strings.Contains(text, "tok_live_9f8e7d") {
			t.Fatalf("a secret value went to the model: %s", text)
		}
	}
	if !strings.Contains(strings.Join(a.ai.sent, " "), "[secret]") {
		t.Fatal("the note of the tester did not go to the model at all")
	}

	// A task that the provider refuses for another reason is not silent.
	// The admin and the inbox show it with its reason, and an admin can try it again.
	a.ai.mode = "bad"
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more."}, nil)
	a.srv.WorkAll(ctx)
	in := a.inbox(t, "CHK", "")
	var settings api.AISettings
	a.must(200, "GET", "/api/admin/ai", nil, &settings)
	if len(in.Failed) != 1 || len(settings.Failed) != 1 || !strings.Contains(in.Failed[0].Error, "schema is not valid") || settings.Status.State == "paused" {
		t.Fatalf("a failed task: inbox %+v, admin %+v, state %s", in.Failed, settings.Failed, settings.Status.State)
	}
	a.ai.mode = ""
	a.must(200, "POST", fmt.Sprintf("/api/admin/ai/jobs/%d/retry", settings.Failed[0].ID), nil, &settings)
	a.srv.WorkAll(ctx)
	if in = a.inbox(t, "CHK", ""); len(in.Failed) != 0 || in.Counts["draft"] != 2 {
		t.Fatalf("after the retry: failed %d, drafts %d", len(in.Failed), in.Counts["draft"])
	}
}

// A big suite with many failures makes a report of many megabytes.
func TestLargePlaywrightReport(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay"}}, nil)
	var tok api.Token
	a.must(201, "POST", "/api/tokens", api.TokenCreate{Name: "CI"}, &tok)
	tests := make([]api.PlaywrightTest, 2000)
	for i := range tests {
		tests[i] = api.PlaywrightTest{Title: fmt.Sprintf("spec › test %d", i), File: "tests/a.spec.ts", Line: i + 1, Status: "failed", Error: strings.Repeat("x", 5000)}
	}
	tests[0].Tags = []string{"@CHK-TC1"}
	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(api.PlaywrightReport{RunKey: "big", Tests: tests})
	if buf.Len() < 9<<20 {
		t.Fatalf("the test report is only %d bytes", buf.Len())
	}
	req, _ := http.NewRequest("POST", a.base+"/api/projects/CHK/playwright", &buf)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("a 10 MB report: %v %v", res, err)
	}
	var receipt api.PlaywrightReceipt
	json.NewDecoder(res.Body).Decode(&receipt)
	if receipt.Linked != 1 || receipt.Unlinked != 1999 || !receipt.Closed {
		t.Fatalf("receipt: %+v", receipt)
	}
}
