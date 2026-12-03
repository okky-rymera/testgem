package ai

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// embedStandIn answers each request with the status and the body, and keeps
// what testgem sent.
type embedStandIn struct {
	status int
	answer string
	path   string
	header http.Header
	body   map[string]any
}

func (s *embedStandIn) start(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.path, s.header = r.URL.Path, r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &s.body)
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.answer)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func length(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func TestVoyageSendsTheRightRequest(t *testing.T) {
	// The answer comes in another order than the texts: index decides.
	s := &embedStandIn{status: 200, answer: `{"object":"list","data":[
		{"object":"embedding","embedding":[0,3,4],"index":1},
		{"object":"embedding","embedding":[2,0,0],"index":0}],"model":"voyage-4","usage":{"total_tokens":17}}`}
	v := Voyage{BaseURL: s.start(t)}
	res, err := v.Embed(context.Background(), "pa-key", EmbedRequest{Model: "voyage-4", Texts: []string{"a", "b"}, Query: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.path != "/v1/embeddings" || s.header.Get("Authorization") != "Bearer pa-key" {
		t.Fatalf("path %s, auth %q", s.path, s.header.Get("Authorization"))
	}
	if s.body["model"] != "voyage-4" || s.body["input_type"] != "query" || len(s.body["input"].([]any)) != 2 {
		t.Fatalf("body: %v", s.body)
	}
	if res.Tokens != 17 || len(res.Vectors) != 2 || res.Vectors[0][0] != 1 || res.Vectors[1][1] != 0.6 || res.Vectors[1][2] != 0.8 {
		t.Fatalf("answer: %+v", res)
	}
	s.answer = `{"data":[{"embedding":[1,0],"index":0}],"usage":{"total_tokens":1}}`
	if _, err := v.Embed(context.Background(), "k", EmbedRequest{Model: "voyage-4", Texts: []string{"a"}}); err != nil || s.body["input_type"] != "document" {
		t.Fatalf("a document: %v, %v", err, s.body["input_type"])
	}
}

func TestGoogleSendsTheRightRequest(t *testing.T) {
	s := &embedStandIn{status: 200, answer: `{"embeddings":[{"values":[1,1]},{"values":[0,5]}],"usageMetadata":{"promptTokenCount":9}}`}
	g := Google{BaseURL: s.start(t)}
	res, err := g.Embed(context.Background(), "g-key", EmbedRequest{Model: "gemini-embedding-2", Texts: []string{"login", "cart"}})
	if err != nil {
		t.Fatal(err)
	}
	if s.path != "/v1beta/models/gemini-embedding-2:batchEmbedContents" || s.header.Get("x-goog-api-key") != "g-key" {
		t.Fatalf("path %s, key %q", s.path, s.header.Get("x-goog-api-key"))
	}
	reqs := s.body["requests"].([]any)
	first := reqs[0].(map[string]any)
	text := first["content"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"]
	config := first["embedContentConfig"].(map[string]any)
	// gemini-embedding-2 takes the task in the text, not as a field.
	if len(reqs) != 2 || first["model"] != "models/gemini-embedding-2" || text != "title: none | text: login" ||
		config["outputDimensionality"] != float64(GeminiDims) || config["taskType"] != nil {
		t.Fatalf("body: %v", s.body)
	}
	if res.Tokens != 9 || math.Abs(length(res.Vectors[0])-1) > 1e-6 || res.Vectors[1][1] != 1 {
		t.Fatalf("answer: %+v", res)
	}

	if _, err := g.Embed(context.Background(), "k", EmbedRequest{Model: "gemini-embedding-2", Texts: []string{"a", "b"}, Query: true}); err != nil {
		t.Fatal(err)
	}
	first = s.body["requests"].([]any)[0].(map[string]any)
	if text := first["content"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"]; text != "task: search result | query: a" {
		t.Fatalf("query text: %v", text)
	}

	// The older model takes the task as a field, and the text as it is.
	if _, err := g.Embed(context.Background(), "k", EmbedRequest{Model: "gemini-embedding-001", Texts: []string{"a", "b"}, Query: true}); err != nil {
		t.Fatal(err)
	}
	first = s.body["requests"].([]any)[0].(map[string]any)
	text = first["content"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"]
	if first["embedContentConfig"].(map[string]any)["taskType"] != "RETRIEVAL_QUERY" || text != "a" {
		t.Fatalf("gemini-embedding-001: %v", first)
	}
}

func TestEmbedAnswersThatAreNotUsable(t *testing.T) {
	for _, answer := range []string{
		`{"embeddings":[{"values":[1,1]}]}`,                    // one vector for two texts
		`{"embeddings":[{"values":[1,1]},{"values":[1,1,1]}]}`, // two sizes
		`{"embeddings":[{"values":[1,1]},{"values":[]}]}`,      // an empty vector
		`not json`,
	} {
		s := &embedStandIn{status: 200, answer: answer}
		_, err := Google{BaseURL: s.start(t)}.Embed(context.Background(), "k", EmbedRequest{Model: "gemini-embedding-2", Texts: []string{"a", "b"}})
		if KindOf(err) != Other {
			t.Errorf("%s: %v", answer, err)
		}
	}
	s := &embedStandIn{status: 200, answer: `{"data":[{"embedding":[1],"index":5}]}`}
	if _, err := (Voyage{BaseURL: s.start(t)}).Embed(context.Background(), "k", EmbedRequest{Model: "voyage-4", Texts: []string{"a"}}); KindOf(err) != Other {
		t.Errorf("an index that testgem did not send: %v", err)
	}
}

func TestEmbedErrorKinds(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		kind   ErrorKind
		text   string
	}{
		{401, `{"detail":"Provided API key is invalid."}`, KeyProblem, "401 · Provided API key is invalid."},
		{400, `{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`, KeyProblem, "400 · API key not valid. Please pass a valid API key."},
		{403, `{"error":{"message":"Permission denied"}}`, KeyProblem, "403 · Permission denied"},
		{429, `{"detail":"Rate limit exceeded"}`, Busy, "429 · Rate limit exceeded"},
		{503, ``, Busy, "503 · Service Unavailable"},
		{400, `{"detail":"Input too long"}`, Other, "400 · Input too long"},
	} {
		s := &embedStandIn{status: c.status, answer: c.body}
		_, err := Voyage{BaseURL: s.start(t)}.Embed(context.Background(), "k", EmbedRequest{Model: "voyage-4", Texts: []string{"a"}})
		if KindOf(err) != c.kind || err.Error() != c.text {
			t.Errorf("%d %s: %v (%s)", c.status, c.body, err, KindOf(err))
		}
	}
	// No provider at the address.
	_, err := Voyage{BaseURL: "http://127.0.0.1:1"}.Embed(context.Background(), "k", EmbedRequest{Model: "voyage-4", Texts: []string{"a"}})
	if KindOf(err) != Busy || !strings.Contains(err.Error(), "cannot reach") {
		t.Errorf("no provider: %v", err)
	}
}

func TestEmbedModels(t *testing.T) {
	for _, p := range EmbedProviders {
		if m, ok := EmbedModelOf(p.ID, DefaultEmbedModel(p.ID)); !ok || !m.Recommended {
			t.Errorf("%s has no recommended model", p.ID)
		}
	}
	if _, ok := EmbedModelOf("google", "voyage-4"); ok {
		t.Error("a model of another provider is accepted")
	}
	if got := EmbedCost("voyage-4", 2_000_000); math.Abs(got-0.12) > 1e-9 {
		t.Errorf("cost: %v", got)
	}
}
