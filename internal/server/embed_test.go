package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
)

// fakeEmbedder gives each text a vector of its words, so that texts with
// the same words are near. mode can make it fail.
type fakeEmbedder struct {
	mu    sync.Mutex
	mode  string // "", "key", "busy", "refuse:<word>"
	calls int
	texts []string // each text that testgem sent
	query []bool
	// before runs during a call, while testgem waits for the answer.
	before func()
	// fail, when set, gives the error of a call (nil: the normal answer).
	fail func(texts []string) error
}

func wordVector(text string) []float32 {
	v := make([]float32, 64)
	v[0] = 0.01
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) < 3 {
			continue
		}
		h := fnv.New32a()
		h.Write([]byte(w))
		v[1+int(h.Sum32()%63)]++
	}
	var n float64
	for _, x := range v {
		n += float64(x * x)
	}
	for i := range v {
		v[i] /= float32(math.Sqrt(n))
	}
	return v
}

func (f *fakeEmbedder) Embed(_ context.Context, key string, req ai.EmbedRequest) (ai.EmbedResponse, error) {
	if f.before != nil {
		f.before()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.texts = append(f.texts, req.Texts...)
	f.query = append(f.query, req.Query)
	if f.fail != nil {
		if err := f.fail(req.Texts); err != nil {
			return ai.EmbedResponse{}, err
		}
	}
	switch {
	case f.mode == "key":
		return ai.EmbedResponse{}, &ai.Error{Kind: ai.KeyProblem, Message: "401 · Provided API key is invalid."}
	case f.mode == "busy":
		return ai.EmbedResponse{}, &ai.Error{Kind: ai.Busy, Message: "429 · Rate limit exceeded"}
	case f.mode == "refuse-all":
		return ai.EmbedResponse{}, &ai.Error{Kind: ai.Other, Message: "400 · Unknown field embedContentConfig."}
	}
	out := ai.EmbedResponse{Tokens: int64(len(req.Texts)) * 10}
	for _, t := range req.Texts {
		if w, ok := strings.CutPrefix(f.mode, "refuse:"); ok && strings.Contains(t, w) {
			return ai.EmbedResponse{}, &ai.Error{Kind: ai.Other, Message: "400 · The text is not valid."}
		}
		out.Vectors = append(out.Vectors, wordVector(t))
	}
	return out, nil
}

func (f *fakeEmbedder) sent() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, append([]string(nil), f.texts...)
}

// withEmbeddings makes an app with the fake provider, as "voyage", and an
// admin who turned the embeddings on.
func withEmbeddings(t *testing.T, githubAPI string) (*app, *fakeEmbedder) {
	t.Helper()
	a := newFullApp(t, githubAPI)
	fake := &fakeEmbedder{}
	a.srv.WithEmbedder("voyage", fake)
	a.setup()
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Provider: ptr("voyage"), APIKey: ptr("pa-test-key-9876")}, nil)
	return a, fake
}

func (a *app) addCase(t *testing.T, key, title string, steps ...string) int {
	t.Helper()
	var c api.Case
	content := api.CaseContent{Title: title}
	for _, s := range steps {
		content.Steps = append(content.Steps, api.Step{Kind: api.StepInline, Action: s})
	}
	a.must(201, "POST", "/api/projects/"+key+"/cases", api.CaseCreate{CaseContent: content}, &c)
	return c.Number
}

func (a *app) similar(t *testing.T, key, query string) api.SimilarCases {
	t.Helper()
	var out api.SimilarCases
	a.must(200, "GET", "/api/projects/"+key+"/cases/similar?"+query, nil, &out)
	return out
}

func numbers(list []api.SimilarCase) []int {
	out := []int{}
	for _, c := range list {
		out = append(out, c.Number)
	}
	return out
}

func TestEmbeddingsAreOffByDefault(t *testing.T) {
	a := newFullApp(t, "")
	fake := &fakeEmbedder{}
	a.srv.WithEmbedder("voyage", fake)
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")

	var st api.AIStatus
	a.must(200, "GET", "/api/ai/status", nil, &st)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if st.Embeddings || es.State != "off" || es.Provider != "" || es.Total != 1 || es.Embedded != 0 || !es.DatabaseReady || len(es.Providers) != 2 {
		t.Fatalf("status %+v, settings %+v", st, es)
	}
	var e api.Error
	if code := a.do("GET", "/api/projects/CHK/cases/similar?q=sign+in", nil, &e); code != 409 || !strings.Contains(e.Error, "Admin › AI") {
		t.Fatalf("search with the embeddings off: %d %+v", code, e)
	}

	// The drafts of the AI work as before: the titles only, and no call.
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "The customer signs in with a password."}, nil)
	a.srv.WorkAll(ctx)
	if calls, _ := fake.sent(); calls != 0 {
		t.Fatalf("%d calls to the embedding provider while it is off", calls)
	}
	if sent := a.ai.sent[len(a.ai.sent)-1]; strings.Contains(sent, "nearest in meaning") || !strings.Contains(sent, "- Sign in with a password") {
		t.Fatalf("the draft request: %s", sent)
	}
}

func TestEmbedSettings(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	raw, _ := json.Marshal(es)
	if es.Provider != "voyage" || es.Model != "voyage-4" || !es.HasKey || es.KeyHint != "9876" || es.State != "ok" || strings.Contains(string(raw), "pa-test") {
		t.Fatalf("settings: %s", raw)
	}
	var stored string
	a.pool.QueryRow(ctx, `select value from settings where key = 'embed'`).Scan(&stored)
	if strings.Contains(stored, "pa-test") {
		t.Fatalf("the key is in the database in plain text: %s", stored)
	}
	var test api.TestResult
	a.must(200, "POST", "/api/admin/embeddings/test", nil, &test)
	if !test.OK || !strings.Contains(test.Message, "voyage-4") {
		t.Fatalf("key test: %+v", test)
	}

	a.must(422, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Provider: ptr("openai")}, nil)
	a.must(422, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Model: ptr("gemini-embedding-2")}, nil)
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Model: ptr("voyage-4-lite")}, &es)
	if es.Model != "voyage-4-lite" || !es.HasKey {
		t.Fatalf("after a model change: %+v", es)
	}
	// Another provider needs its own key.
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Provider: ptr("google")}, &es)
	if es.Provider != "google" || es.Model != "gemini-embedding-2" || es.HasKey || es.State != "off" {
		t.Fatalf("after a provider change: %+v", es)
	}
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Provider: ptr("")}, &es)
	a.must(422, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{APIKey: ptr("k")}, nil)

	// Only an admin.
	viewer, _ := a.member(t, "Vera", api.RoleViewer)
	lead, _ := a.member(t, "Leo", api.RoleLead)
	viewer.must(403, "GET", "/api/admin/embeddings", nil, nil)
	lead.must(403, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Provider: ptr("voyage")}, nil)

	var log []api.Activity
	a.must(200, "GET", "/api/admin/activity", nil, &log)
	all := ""
	for _, l := range log {
		all += l.Text + "\n"
	}
	for _, want := range []string{"Changed the embedding provider to Voyage AI", "Changed the embedding key", "Changed the embedding model to Voyage 4 Lite", "Turned off the embeddings"} {
		if !strings.Contains(all, want) {
			t.Errorf("the log has no %q:\n%s", want, all)
		}
	}
	if calls, _ := fake.sent(); calls != 1 {
		t.Fatalf("%d calls, want 1 (the key test)", calls)
	}
}

func TestSimilarCases(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	signIn := a.addCase(t, "CHK", "Sign in with a password", "Open the sign in page.", "Type the email and the password.")
	wrong := a.addCase(t, "CHK", "Sign in with a wrong password shows an error", "Open the sign in page.", "Type a wrong password.")
	cart := a.addCase(t, "CHK", "Add a product to the cart", "Open a product page.", "Click Add to cart.")
	gone := a.addCase(t, "CHK", "Sign in with a password on a phone", "Open the sign in page on a phone.")
	a.must(200, "PATCH", fmt.Sprintf("/api/projects/CHK/cases/%d", gone), api.CaseMove{Archived: ptr(true)}, nil)

	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if es.Embedded != 3 || es.Total != 3 || es.TokensThisMonth == 0 {
		t.Fatalf("after the worker: %+v", es)
	}
	var st api.AIStatus
	a.must(200, "GET", "/api/ai/status", nil, &st)
	if !st.Embeddings {
		t.Fatal("the status says that the embeddings are off")
	}

	// A text: the sign-in cases first, and not the archived case.
	got := a.similar(t, "CHK", "q=sign+in+with+the+password&limit=2")
	if fmt.Sprint(numbers(got.Cases)) != fmt.Sprint([]int{signIn, wrong}) || got.Cases[0].Score <= got.Cases[1].Score || got.Cases[0].Score > 1 || got.Missing != 0 {
		t.Fatalf("search by text: %+v", got)
	}
	if got.Cases[0].Title != "Sign in with a password" {
		t.Fatalf("the title: %+v", got.Cases[0])
	}
	// A case: the nearest other cases, not the case itself.
	got = a.similar(t, "CHK", fmt.Sprintf("case=%d", wrong))
	if fmt.Sprint(numbers(got.Cases)) != fmt.Sprint([]int{signIn, cart}) {
		t.Fatalf("search by case: %+v", got)
	}
	a.must(422, "GET", "/api/projects/CHK/cases/similar", nil, nil)
	a.must(422, "GET", "/api/projects/CHK/cases/similar?q=x&case=1", nil, nil)
	a.must(404, "GET", "/api/projects/CHK/cases/similar?case=99", nil, nil)
	// A viewer can search.
	viewer, _ := a.member(t, "Vera", api.RoleViewer)
	viewer.must(200, "GET", "/api/projects/CHK/cases/similar?q=cart", nil, nil)

	// A save with the same text keeps the embedding: no call.
	before, _ := fake.sent()
	var c api.Case
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", cart), nil, &c)
	content := c.CaseContent
	content.Priority = "high"
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", cart), api.CaseSave{BaseVersion: c.Version, CaseContent: content}, &c)
	a.srv.WorkAll(ctx)
	if after, _ := fake.sent(); after != before {
		t.Fatalf("a save with the same text made %d calls", after-before)
	}
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if es.Embedded != 3 {
		t.Fatalf("after a save with the same text: %+v", es)
	}
	// A new text makes a new embedding.
	content = c.CaseContent
	content.Title = "Remove a product from the cart"
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", cart), api.CaseSave{BaseVersion: c.Version, CaseContent: content}, nil)
	a.srv.WorkAll(ctx)
	if after, texts := fake.sent(); after != before+1 || !strings.Contains(texts[len(texts)-1], "Remove a product") {
		t.Fatalf("a new title: %d calls, %q", after-before, texts[len(texts)-1])
	}

	// The drafts of the AI get the nearest cases, with their steps.
	a.setKey(t)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "The customer signs in with a password."}, nil)
	a.srv.WorkAll(ctx)
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "nearest in meaning") || !strings.Contains(sent, "Type a wrong password.") {
		t.Fatalf("the draft request: %s", sent)
	}
	// The drafts are in the search with drafts=1 only.
	got = a.similar(t, "CHK", "q=Klarna")
	for _, x := range got.Cases {
		if x.Draft {
			t.Fatalf("a draft without drafts=1: %+v", got)
		}
	}
	got = a.similar(t, "CHK", "q=Klarna+shows+for+orders&drafts=1&limit=1")
	if len(got.Cases) != 1 || !got.Cases[0].Draft {
		t.Fatalf("with drafts=1: %+v", got)
	}
}

func TestEmbeddingsFollowSharedSteps(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in",
		Steps: []api.SharedLine{{Action: "Open the sign in page.", Expected: "The form shows."}}}}, &sh)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a card",
		Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &sh.Number}, {Kind: api.StepInline, Action: "Pay."}}}}, &c)
	a.srv.WorkAll(ctx)
	_, texts := fake.sent()
	if len(texts) != 1 || !strings.Contains(texts[0], "Open the sign in page.") || !strings.Contains(texts[0], "Pay.") {
		t.Fatalf("the text of the case: %q", texts)
	}
	// A new version of the shared step changes the text of the case.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: sh.Version,
		SharedContent: api.SharedContent{Title: "Sign in", Steps: []api.SharedLine{{Action: "Open the login dialog.", Expected: "The dialog shows."}}}}, nil)
	a.srv.WorkAll(ctx)
	_, texts = fake.sent()
	if len(texts) != 2 || !strings.Contains(texts[1], "Open the login dialog.") {
		t.Fatalf("after the shared step changed: %q", texts)
	}
}

func TestEmbeddingsHideSecrets(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign in as hunter22",
		Steps:  []api.Step{{Kind: api.StepInline, Action: "Sign in with {password}."}},
		Params: []api.Param{{Key: "password", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{Values: map[string]string{"password": "hunter22"}}}}}, nil)
	a.srv.WorkAll(ctx)
	a.similar(t, "CHK", "q=the+password+hunter22")
	_, texts := fake.sent()
	if len(texts) != 2 {
		t.Fatalf("texts: %q", texts)
	}
	for _, text := range texts {
		if strings.Contains(text, "hunter22") || !strings.Contains(text, "[secret]") {
			t.Fatalf("a secret value went to the provider: %q", text)
		}
	}
}

func TestEmbeddingErrors(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.addCase(t, "CHK", "Pay with a voucher")
	a.addCase(t, "CHK", "Add a product to the cart")
	state := func() api.EmbedSettings {
		var es api.EmbedSettings
		a.must(200, "GET", "/api/admin/embeddings", nil, &es)
		return es
	}

	// A busy provider: the worker tries again later.
	fake.mode = "busy"
	a.srv.WorkAll(ctx)
	if es := state(); es.State != "delayed" || !strings.Contains(es.Reason, "Rate limit") || es.Embedded != 0 {
		t.Fatalf("busy: %+v", es)
	}
	// A refused key pauses the embeddings, and the search says so. (The
	// worker waits after a busy answer, so the key test finds the key error.)
	fake.mode = "key"
	a.must(200, "POST", "/api/admin/embeddings/test", nil, nil)
	if es := state(); es.State != "paused" || !strings.Contains(es.Reason, "invalid") || es.Since == nil {
		t.Fatalf("key: %+v", es)
	}
	calls, _ := fake.sent()
	a.srv.WorkAll(ctx)
	if again, _ := fake.sent(); again != calls {
		t.Fatal("the worker called the provider while the embeddings are paused")
	}
	a.must(409, "GET", "/api/projects/CHK/cases/similar?q=pay", nil, nil)
	// The AI tasks still work.
	a.setKey(t)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "The customer pays with a voucher code."}, nil)
	a.srv.WorkAll(ctx)
	if in := a.inbox(t, "CHK", "pending"); len(in.Items) == 0 {
		t.Fatal("the AI tasks stopped with the embeddings")
	}

	// A new key gets a new chance. The provider refuses one text: the
	// others get their embedding, and the state says what happened.
	fake.mode = "refuse:voucher"
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{APIKey: ptr("pa-new-key-1111")}, nil)
	a.srv.WorkAll(ctx)
	es := state()
	if es.State != "ok" || !strings.Contains(es.Reason, "refused a text") || es.Embedded != es.Total-1 || es.Refused != 1 {
		t.Fatalf("a refused text: %+v", es)
	}
	// The refused case is not tried again until it changes.
	calls, _ = fake.sent()
	a.srv.WorkAll(ctx)
	if again, _ := fake.sent(); again != calls {
		t.Fatalf("%d calls for a refused text that did not change", again-calls)
	}
	if got := a.similar(t, "CHK", "q=cart"); got.Missing != 1 {
		t.Fatalf("missing: %+v", got)
	}
	// A key test that passes tries the refused text again.
	fake.mode = ""
	a.must(200, "POST", "/api/admin/embeddings/test", nil, nil)
	a.srv.WorkAll(ctx)
	if es := state(); es.Embedded != es.Total || es.Refused != 0 || es.Reason != "" {
		t.Fatalf("after a key test: %+v", es)
	}

	// Another model makes all embeddings again.
	before, _ := fake.sent()
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Model: ptr("voyage-4-large")}, nil)
	if n := a.count(t, `select count(*) from embeddings`); n != 0 {
		t.Fatalf("%d old embeddings after a model change", n)
	}
	a.srv.WorkAll(ctx)
	if es := state(); es.Embedded != es.Total || es.Reason != "" {
		t.Fatalf("after a model change: %+v", es)
	}
	if after, _ := fake.sent(); after == before {
		t.Fatal("no call after a model change")
	}
	if n := a.count(t, `select count(*) from embeddings where model = 'voyage/voyage-4-large'`); n != es.Total {
		t.Fatalf("%d embeddings of the new model, want %d", n, es.Total)
	}
}

// TestSlowEmbeddingsDoNotBlockSaves: the worker holds no transaction while
// it waits for the provider. On SQLite a held write transaction makes each
// other save wait.
func TestSlowEmbeddingsDoNotBlockSaves(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.srv.WorkAll(ctx) // the first embedding
	a.addCase(t, "CHK", "Pay with a voucher")
	saved := false
	fake.before = func() {
		fake.before = nil
		start := time.Now()
		code := a.do("POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Saved while the provider works"}}, nil)
		if code != http.StatusCreated || time.Since(start) > 3*time.Second {
			t.Errorf("a save during a call to the provider: %d after %s", code, time.Since(start))
		}
		saved = true
	}
	a.srv.WorkAll(ctx)
	if !saved {
		t.Fatal("the provider was not called")
	}
	if n := a.count(t, `select count(*) from embeddings`); n != 3 {
		t.Fatalf("%d embeddings, want 3", n)
	}
}

// With the embeddings on, a pick past the limit gives the model the cases
// whose test file changed, then the cases nearest to the changed files, not
// the cases with the lowest numbers.
func TestAIPicksTheNearestCases(t *testing.T) {
	t.Cleanup(server.SetMaxPickCases(2))
	a, gh := driftApp(t) // CHK-1, with its test in tests/checkout.spec.ts
	fake := &fakeEmbedder{}
	a.srv.WithEmbedder("voyage", fake)
	a.must(200, "PATCH", "/api/admin/embeddings", api.EmbedSettingsUpdate{Provider: ptr("voyage"), APIKey: ptr("pa-test-key-9876")}, nil)
	for _, title := range []string{"Search for a product", "Sign in", "Show the cart page", "Reset the password"} {
		a.addCase(t, "CHK", title) // CHK-2 to CHK-5
	}
	var typ api.RunType
	a.must(200, "POST", "/api/projects/CHK/run-types", api.RunTypeInput{Name: "Changed", ScopeKind: "ai", PassRule: "all_pass"}, &typ)
	path := fmt.Sprintf("/api/projects/CHK/run-types/%d/pick", typ.ID)
	pick := func() *api.CasePick {
		t.Helper()
		a.must(202, "POST", path, nil, nil)
		a.srv.WorkAll(t.Context())
		var out api.PickState
		a.must(200, "GET", path, nil, &out)
		if out.Pick == nil {
			t.Fatalf("no pick: %+v", out)
		}
		return out.Pick
	}
	gh.mu.Lock()
	gh.head = "aaa111"
	gh.mu.Unlock()
	first := pick() // all cases; the worker makes the embeddings
	all := []int{}
	for _, c := range first.Cases {
		all = append(all, c.Number)
	}
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "First", RunTypeID: &typ.ID, CaseNumbers: all, PickID: &first.ID}, nil)

	gh.mu.Lock()
	gh.head, gh.changed = "bbb222", []string{"src/pages/cart.tsx", "tests/checkout.spec.ts"}
	gh.mu.Unlock()
	next := pick()
	sent := a.ai.sent[len(a.ai.sent)-1]
	if !strings.Contains(sent, "1 | Pay with a saved card") || !strings.Contains(sent, "4 | Show the cart page") ||
		strings.Contains(sent, "2 | Search") || !strings.Contains(next.Note, "nearest to the changed files") {
		t.Fatalf("the model must get CHK-1 (its test changed) and CHK-4 (the cart): %q\n%s", next.Note, sent)
	}
	_, texts := fake.sent()
	if q := texts[len(texts)-1]; !strings.Contains(q, "src/pages/cart.tsx") {
		t.Fatalf("the search text: %q", q)
	}
}

// When the provider refuses each text of a batch, the request is wrong (for
// example a changed API), not the texts. testgem stores nothing, pauses, and
// tries again after a key test that passes.
func TestEmbeddingsPauseWhenEachTextIsRefused(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.addCase(t, "CHK", "Add a product to the cart")
	fake.mode = "refuse-all"
	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if es.State != "paused" || !strings.Contains(es.Reason, "refused each text") || es.Refused != 0 || es.Embedded != 0 {
		t.Fatalf("each text refused: %+v", es)
	}
	if n := a.count(t, `select count(*) from embeddings`); n != 0 {
		t.Fatalf("%d rows stored for refused texts", n)
	}
	fake.mode = ""
	a.must(200, "POST", "/api/admin/embeddings/test", nil, nil)
	a.srv.WorkAll(ctx)
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if es.State != "ok" || es.Embedded != 2 {
		t.Fatalf("after a key test: %+v", es)
	}
}

// One case whose text testgem cannot read does not stop the embeddings of
// the other cases. It counts as refused, and testgem tries it again when it
// changes.
func TestUnreadableCaseDoesNotStopTheOthers(t *testing.T) {
	a, _ := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Sign up with an email",
		Params: []api.Param{{Key: "email", Type: api.ParamText}}, Rows: []api.DataRow{{Values: map[string]string{"email": "a@example.test"}}}}}, nil)
	a.addCase(t, "CHK", "Pay with a voucher")
	a.addCase(t, "CHK", "Add a product to the cart")
	// The data row of the first case is not a JSON object: its text cannot be read.
	if _, err := a.pool.Exec(ctx, dialect(`update case_version_rows set vals = '"broken"'::jsonb`, `update case_version_rows set vals = '"broken"'`)); err != nil {
		t.Fatal(err)
	}
	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if es.Total != 3 || es.Embedded != 2 || es.Refused != 1 {
		t.Fatalf("one unreadable case: %+v", es)
	}
}

// embedState reads the stored state of the embeddings, with the retry time.
func (a *app) embedState(t *testing.T) (state string, tries int, retryIn time.Duration) {
	t.Helper()
	var raw string
	if err := a.pool.QueryRow(ctx, dialect(`select value::text from settings where key = 'embed_state'`, `select value from settings where key = 'embed_state'`)).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var st struct {
		State   string     `json:"state"`
		Tries   int        `json:"tries"`
		RetryAt *time.Time `json:"retry_at"`
	}
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatal(err)
	}
	if st.RetryAt != nil {
		retryIn = time.Until(*st.RetryAt)
	}
	return st.State, st.Tries, retryIn
}

// After a busy answer, testgem does not call the provider by itself until
// the wait is over, and the wait doubles with each busy answer in a row.
func TestBusyEmbeddingProviderGetsAWait(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.addCase(t, "CHK", "Add a product to the cart")
	pastWait := func() {
		t.Helper()
		if _, err := a.pool.Exec(ctx, dialect(`update settings set value = jsonb_set(value, '{retry_at}', '"2000-01-01T00:00:00Z"') where key = 'embed_state'`,
			`update settings set value = json_set(value, '$.retry_at', '2000-01-01T00:00:00Z') where key = 'embed_state'`)); err != nil {
			t.Fatal(err)
		}
	}

	fake.mode = "busy"
	a.srv.WorkAll(ctx)
	if st, tries, in := a.embedState(t); st != "delayed" || tries != 1 || in < 50*time.Second || in > time.Minute {
		t.Fatalf("first busy answer: %s, %d tries, retry in %s", st, tries, in)
	}
	calls, _ := fake.sent()
	a.srv.WorkAll(ctx)
	// A search of a person and a draft of the AI wait too.
	var msg struct{ Error string }
	a.must(502, "GET", "/api/projects/CHK/cases/similar?q=cart", nil, &msg)
	if !strings.Contains(msg.Error, "tries again at") {
		t.Fatalf("search while the provider is busy: %q", msg.Error)
	}
	if again, _ := fake.sent(); again != calls {
		t.Fatalf("%d calls to a busy provider before the wait is over", again-calls)
	}

	// The wait is over, and the provider is still busy: the next wait is longer.
	pastWait()
	a.srv.WorkAll(ctx)
	if st, tries, in := a.embedState(t); st != "delayed" || tries != 2 || in < 110*time.Second || in > 2*time.Minute {
		t.Fatalf("second busy answer: %s, %d tries, retry in %s", st, tries, in)
	}

	// The provider answers again.
	fake.mode = ""
	pastWait()
	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if st, tries, _ := a.embedState(t); st != "ok" || tries != 0 || es.Embedded != 2 {
		t.Fatalf("after the wait: %s, %d tries, %+v", st, tries, es)
	}
}

// Calls at the same time each add their tokens to the count of the month.
func TestEmbedUsageCountsEachCall(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.srv.WorkAll(ctx)
	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Go(func() {
			res, err := a.client.http.Get(a.base + "/api/projects/CHK/cases/similar?q=password")
			if err == nil {
				codes[i] = res.StatusCode
				res.Body.Close()
			}
		})
	}
	wg.Wait()
	for _, c := range codes {
		if c != http.StatusOK {
			t.Fatalf("status codes: %v", codes)
		}
	}
	_, texts := fake.sent()
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if want := int64(len(texts)) * 10; es.TokensThisMonth != want {
		t.Fatalf("%d tokens counted, the provider used %d", es.TokensThisMonth, want)
	}
}

// When the provider refuses a batch of one text, testgem does not send the
// same text again alone.
func TestOneRefusedTextIsSentOnce(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Pay with a voucher")
	fake.mode = "refuse:voucher"
	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if calls, _ := fake.sent(); calls != 1 || es.Refused != 1 || !strings.Contains(es.Reason, "refused a text") {
		t.Fatalf("%d calls, %+v", calls, es)
	}
}

// The count of cases with no embedding counts the cases that the search can
// give: no drafts, unless the search asks for drafts.
func TestSimilarMissingFollowsTheDrafts(t *testing.T) {
	a, _ := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.srv.WorkAll(ctx)
	draft := a.addCase(t, "CHK", "Pay with a voucher")
	if _, err := a.pool.Exec(ctx, `update test_cases set review_state = 'draft' where number = $1`, draft); err != nil {
		t.Fatal(err)
	}
	if got := a.similar(t, "CHK", "q=pay"); got.Missing != 0 {
		t.Fatalf("missing with no drafts: %d", got.Missing)
	}
	if got := a.similar(t, "CHK", "q=pay&drafts=1"); got.Missing != 1 {
		t.Fatalf("missing with drafts: %d", got.Missing)
	}
}

// The provider refuses a batch because of one text, and then gives a busy
// answer while testgem sends the texts one at a time. testgem keeps the
// answers that came before, counts their tokens, and waits before it calls
// the provider again. Before, it stored nothing and called again at once.
func TestBusyAnswerDuringOneAtATimeSendsWaits(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Pay with a voucher")
	a.addCase(t, "CHK", "Sign in with a password")
	a.addCase(t, "CHK", "Add a product to the cart")
	a.addCase(t, "CHK", "Search for a product")
	singles := 0
	fake.fail = func(texts []string) error {
		if len(texts) == 1 {
			if singles++; singles == 3 {
				return &ai.Error{Kind: ai.Busy, Message: "429 · Rate limit exceeded"}
			}
		}
		return nil
	}
	fake.mode = "refuse:voucher"
	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	// The batch (1 call), the voucher case (refused), the password case
	// (passed), the cart case (busy).
	if es.State != "delayed" || es.Embedded != 1 || es.Refused != 1 || es.TokensThisMonth != 10 {
		t.Fatalf("after a busy answer: %+v", es)
	}
	calls, _ := fake.sent()
	if calls != 4 {
		t.Fatalf("%d calls, want 4", calls)
	}
	a.srv.WorkAll(ctx)
	if again, _ := fake.sent(); again != calls {
		t.Fatalf("%d calls to a busy provider before the wait is over", again-calls)
	}
}

// A key error while testgem sends the texts one at a time pauses the
// embeddings, and keeps the answers that came before it.
func TestKeyErrorDuringOneAtATimeSendsPauses(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.addCase(t, "CHK", "Pay with a voucher")
	a.addCase(t, "CHK", "Add a product to the cart")
	singles := 0
	fake.fail = func(texts []string) error {
		if len(texts) == 1 {
			if singles++; singles == 3 {
				return &ai.Error{Kind: ai.KeyProblem, Message: "401 · Provided API key is invalid."}
			}
		}
		return nil
	}
	fake.mode = "refuse:voucher"
	a.srv.WorkAll(ctx)
	var es api.EmbedSettings
	a.must(200, "GET", "/api/admin/embeddings", nil, &es)
	if es.State != "paused" || !strings.Contains(es.Reason, "invalid") || es.Embedded != 1 || es.Refused != 1 {
		t.Fatalf("after a key error: %+v", es)
	}
}

// A search that works after a busy answer ends the wait. Before, the state
// stayed "delayed" until the worker sent a batch, so the admin page said
// "Provider busy" and the next busy answer doubled an old wait.
func TestWorkingSearchEndsTheWait(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.addCase(t, "CHK", "Sign in with a password")
	a.srv.WorkAll(ctx)

	fake.mode = "busy"
	a.must(502, "GET", "/api/projects/CHK/cases/similar?q=password", nil, nil)
	if st, tries, _ := a.embedState(t); st != "delayed" || tries != 1 {
		t.Fatalf("after a busy search: %s, %d tries", st, tries)
	}
	if _, err := a.pool.Exec(ctx, dialect(`update settings set value = jsonb_set(value, '{retry_at}', '"2000-01-01T00:00:00Z"') where key = 'embed_state'`,
		`update settings set value = json_set(value, '$.retry_at', '2000-01-01T00:00:00Z') where key = 'embed_state'`)); err != nil {
		t.Fatal(err)
	}
	fake.mode = ""
	a.must(200, "GET", "/api/projects/CHK/cases/similar?q=password", nil, nil)
	if st, tries, _ := a.embedState(t); st != "ok" || tries != 0 {
		t.Fatalf("after a search that works: %s, %d tries", st, tries)
	}
}

// A precondition that is a shared step has the title of the shared step as its
// text, so a new title makes the text of the case again.
func TestEmbeddingsFollowSharedPreconditions(t *testing.T) {
	a, fake := withEmbeddings(t, "")
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var sh api.SharedStep
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "The customer is signed in",
		Steps: []api.SharedLine{{Action: "Open the sign in page."}}}}, &sh)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay with a card",
		Preconditions: []api.Precondition{{Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &sh.Number}}, SharedStep: true}},
		Steps:         []api.Step{{Kind: api.StepInline, Action: "Pay."}}}}, nil)
	a.srv.WorkAll(ctx)
	_, texts := fake.sent()
	if len(texts) != 1 || !strings.Contains(texts[0], "- The customer is signed in") {
		t.Fatalf("the text of the case: %q", texts)
	}
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/shared-steps/%d", sh.Number), api.SharedSave{BaseVersion: sh.Version,
		SharedContent: api.SharedContent{Title: "The customer has an account", Steps: sh.Steps}}, nil)
	a.srv.WorkAll(ctx)
	_, texts = fake.sent()
	if len(texts) != 2 || !strings.Contains(texts[1], "- The customer has an account") {
		t.Fatalf("after the new title: %q", texts)
	}
}
