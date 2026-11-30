package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func TestKindOf(t *testing.T) {
	if k := KindOf(&Error{Kind: KeyProblem}); k != KeyProblem {
		t.Errorf("a key error: %q", k)
	}
	// The kind is still found when other code wraps the error.
	if k := KindOf(fmt.Errorf("job 7: %w", &Error{Kind: Busy})); k != Busy {
		t.Errorf("a wrapped error: %q", k)
	}
	if k := KindOf(errors.New("something else")); k != Other {
		t.Errorf("an error of another package: %q, want %q", k, Other)
	}
}

func TestModelsAndCost(t *testing.T) {
	recommended := 0
	for _, m := range Models {
		if !KnownModel(m.ID) || m.Name == "" || m.In <= 0 || m.Out < m.In {
			t.Errorf("model list entry is not complete: %+v", m)
		}
		if m.Recommended {
			recommended++
		}
	}
	if recommended != 1 {
		t.Errorf("%d models are marked as recommended, want 1", recommended)
	}
	if KnownModel("gpt-4") || KnownModel("") {
		t.Error("a model that is not in the list must not be known")
	}

	// 1 million input tokens and 1 million output tokens of Sonnet: $2 + $10.
	if got := Cost("claude-sonnet-5-5", 1_000_000, 1_000_000); math.Abs(got-12) > 1e-9 {
		t.Errorf("Cost of Sonnet for 1M + 1M tokens: %v, want 12", got)
	}
	if got := Cost("claude-haiku-5-5", 1000, 500); math.Abs(got-0.00035) > 1e-12 {
		t.Errorf("Cost of Haiku for 1000 + 500 tokens: %v, want 0.00035", got)
	}
	if got := Cost("a-model-that-is-not-there", 1000, 1000); got != 0 {
		t.Errorf("an unknown model must cost 0, got %v", got)
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine("  first line\nsecond line\n"); got != "first line" {
		t.Errorf("firstLine: %q", got)
	}
	if got := firstLine("short"); got != "short" {
		t.Errorf("firstLine of a short text: %q", got)
	}
	// A long line is cut at 300 bytes, but not inside a character. "›" has 3
	// bytes, so each start (298, 299, 300 bytes of "a") puts the cut at
	// another place of the character.
	for pad := 298; pad <= 300; pad++ {
		got := firstLine(strings.Repeat("a", pad) + strings.Repeat("›", 50))
		if !utf8.ValidString(got) {
			t.Errorf("pad %d: the cut text is not valid UTF-8", pad)
		}
		if !strings.HasSuffix(got, "…") || len(got) > 300+len("…") || len(got) < 298 {
			t.Errorf("pad %d: cut text has %d bytes and ends with %q", pad, len(got), got[len(got)-3:])
		}
	}
}

// claude is a local stand-in for the Claude API. It keeps what it got.
type claude struct {
	mu      sync.Mutex
	status  int
	answer  string
	calls   int
	path    string
	headers http.Header
	body    map[string]any
}

func (c *claude) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.path, c.headers, c.body = r.URL.Path, r.Header.Clone(), nil
	raw, _ := io.ReadAll(r.Body)
	json.Unmarshal(raw, &c.body)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Retry-After-Ms", "1") // the SDK waits this long before its one retry
	w.WriteHeader(c.status)
	io.WriteString(w, c.answer)
}

func message(stop string, blocks ...string) string {
	content := []map[string]any{}
	for _, text := range blocks {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	raw, _ := json.Marshal(map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-sonnet-5-5",
		"content": content, "stop_reason": stop,
		"usage": map[string]any{"input_tokens": 100, "cache_creation_input_tokens": 20, "cache_read_input_tokens": 3, "output_tokens": 50},
	})
	return string(raw)
}

func apiError(kind, text string) string {
	raw, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]any{"type": kind, "message": text}})
	return string(raw)
}

func standIn(t *testing.T, status int, answer string) (*claude, Anthropic) {
	t.Helper()
	c := &claude{status: status, answer: answer}
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	return c, Anthropic{BaseURL: srv.URL}
}

var request = Request{
	Model:  "claude-sonnet-5-5",
	System: "You write test cases.",
	User:   "Write one case.",
	Schema: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"ok"},
		"properties": map[string]any{"ok": map[string]any{"type": "boolean"}}},
}

func TestCompleteSendsTheRightRequest(t *testing.T) {
	c, provider := standIn(t, 200, message("end_turn", `{"ok":`, `true}`))
	res, err := provider.Complete(context.Background(), "sk-ant-test", request)
	if err != nil {
		t.Fatal(err)
	}
	// The text blocks are one answer. The input tokens include the cached ones.
	if string(res.JSON) != `{"ok":true}` || res.Model != "claude-sonnet-5-5" || res.InputTokens != 123 || res.OutputTokens != 50 {
		t.Fatalf("response: %s, %+v", res.JSON, res)
	}

	if c.path != "/v1/messages" || c.calls != 1 {
		t.Errorf("request: %d calls, path %s", c.calls, c.path)
	}
	// Version 2 of the SDK sends the key as a bearer token.
	if got := c.headers.Get("Authorization"); got != "Bearer sk-ant-test" {
		t.Errorf("the key must go in the Authorization header, got %q", got)
	}
	if got := c.headers.Get("Anthropic-Beta"); !strings.Contains(got, "server-side-fallback") {
		t.Errorf("the beta header for the fallback is missing: %q", got)
	}
	b := c.body
	if b["model"] != "claude-sonnet-5-5" || b["max_tokens"] != float64(16000) {
		t.Errorf("model and max_tokens: %v, %v", b["model"], b["max_tokens"])
	}
	sent, _ := json.Marshal(b)
	for name, part := range map[string]string{
		"the system text":   `"text":"You write test cases."`,
		"the user text":     `"text":"Write one case."`,
		"the user role":     `"role":"user"`,
		"the JSON schema":   `"required":["ok"]`,
		"the schema format": `"type":"json_schema"`,
		"the fallback":      `"fallbacks"`,
	} {
		if !strings.Contains(string(sent), part) {
			t.Errorf("the request does not have %s (%s): %s", name, part, sent)
		}
	}
}

func TestCompleteWithNoSystemText(t *testing.T) {
	c, provider := standIn(t, 200, message("end_turn", `{"ok":true}`))
	req := request
	req.System = ""
	if _, err := provider.Complete(context.Background(), "k", req); err != nil {
		t.Fatal(err)
	}
	if _, has := c.body["system"]; has {
		t.Errorf("an empty system text must not be sent: %v", c.body["system"])
	}
}

func TestCompleteAnswersThatAreNotUsable(t *testing.T) {
	for name, tc := range map[string]struct{ answer, want string }{
		"refusal":      {message("refusal", "I cannot help with that."), "declined"},
		"too long":     {message("max_tokens", `{"ok":tr`), "too long"},
		"empty answer": {message("end_turn"), "empty answer"},
	} {
		_, provider := standIn(t, 200, tc.answer)
		res, err := provider.Complete(context.Background(), "k", request)
		if err == nil || KindOf(err) != Other || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v (kind %q), want an error of the kind \"other\" with %q. Response: %+v", name, err, KindOf(err), tc.want, res)
		}
	}
}

// The kind of an error decides what testgem does: pause all AI work (key),
// try again later (busy), or mark the one task as failed (other).
func TestCompleteErrorKinds(t *testing.T) {
	for name, tc := range map[string]struct {
		status  int
		answer  string
		kind    ErrorKind
		message string
		calls   int // the SDK tries a busy answer one more time
	}{
		"wrong key":        {401, apiError("authentication_error", "invalid x-api-key"), KeyProblem, "401 · invalid x-api-key", 1},
		"no permission":    {403, apiError("permission_error", "Your API key does not have permission."), KeyProblem, "403 · Your API key does not have permission.", 1},
		"no credit":        {400, apiError("invalid_request_error", "Your credit balance is too low."), KeyProblem, "400 · Your credit balance is too low.", 1},
		"spend limit":      {429, apiError("rate_limit_error", "You reached your spend limit for this month."), KeyProblem, "429 · You reached your spend limit for this month.", 2},
		"rate limit":       {429, apiError("rate_limit_error", "Too many requests."), Busy, "429 · Too many requests.", 2},
		"overloaded":       {529, apiError("overloaded_error", "Overloaded"), Busy, "529 · Overloaded", 2},
		"server error":     {500, apiError("api_error", "Internal server error"), Busy, "500 · Internal server error", 2},
		"request is wrong": {400, apiError("invalid_request_error", `The schema is "not valid".`), Other, `400 · The schema is \"not valid\".`, 1},
		"model not found":  {404, apiError("not_found_error", "model: nope"), Other, "404 · model: nope", 1},
	} {
		c, provider := standIn(t, tc.status, tc.answer)
		_, err := provider.Complete(context.Background(), "k", request)
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if KindOf(err) != tc.kind || err.Error() != tc.message {
			t.Errorf("%s: kind %q, message %q; want kind %q, message %q", name, KindOf(err), err.Error(), tc.kind, tc.message)
		}
		if c.calls != tc.calls {
			t.Errorf("%s: %d calls to the provider, want %d", name, c.calls, tc.calls)
		}
	}
}

func TestCompleteWhenTheProviderIsNotThere(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	provider := Anthropic{BaseURL: srv.URL}
	srv.Close()
	_, err := provider.Complete(context.Background(), "k", request)
	if err == nil || KindOf(err) != Busy || !strings.Contains(err.Error(), "cannot reach the AI provider") {
		t.Fatalf("a provider that is not there: %v (kind %q), want the kind \"busy\"", err, KindOf(err))
	}
}

func TestCompleteWhenTheRequestIsCancelled(t *testing.T) {
	_, provider := standIn(t, 200, message("end_turn", `{"ok":true}`))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := provider.Complete(ctx, "k", request)
	if err == nil || KindOf(err) != Busy || !strings.Contains(err.Error(), "took too long") {
		t.Fatalf("a cancelled request: %v (kind %q), want the kind \"busy\"", err, KindOf(err))
	}
}

// A picture goes to the model as a base64 image block, after a line of text
// that says what it shows, and before the text of the request.
func TestCompleteSendsPictures(t *testing.T) {
	c, provider := standIn(t, 200, message("end_turn", `{"ok":true}`))
	req := request
	req.Images = []Image{
		{Caption: "Screenshot of failure 7:", MediaType: "image/png", Data: []byte("png bytes")},
		{Caption: "Screenshot of failure 9:", MediaType: "image/jpeg", Data: []byte{0xff, 0xd8, 0xff}},
	}
	if _, err := provider.Complete(context.Background(), "sk-ant-test", req); err != nil {
		t.Fatal(err)
	}
	messages, _ := c.body["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("messages: %v", c.body["messages"])
	}
	content, _ := messages[0].(map[string]any)["content"].([]any)
	kinds := []string{}
	for _, block := range content {
		kinds = append(kinds, fmt.Sprint(block.(map[string]any)["type"]))
	}
	if got := strings.Join(kinds, " "); got != "text image text image text" {
		t.Fatalf("content blocks: %s", got)
	}
	if got := content[0].(map[string]any)["text"]; got != "Screenshot of failure 7:" {
		t.Errorf("the caption of the first picture: %v", got)
	}
	source, _ := content[1].(map[string]any)["source"].(map[string]any)
	if source["type"] != "base64" || source["media_type"] != "image/png" || source["data"] != "cG5nIGJ5dGVz" {
		t.Errorf("the first picture: %v", source)
	}
	source, _ = content[3].(map[string]any)["source"].(map[string]any)
	if source["media_type"] != "image/jpeg" || source["data"] != "/9j/" {
		t.Errorf("the second picture: %v", source)
	}
	if got := content[4].(map[string]any)["text"]; got != "Write one case." {
		t.Errorf("the text of the request must be last: %v", got)
	}
	// A request with no pictures has the text only, as before.
	if _, err := provider.Complete(context.Background(), "sk-ant-test", request); err != nil {
		t.Fatal(err)
	}
	messages, _ = c.body["messages"].([]any)
	if content, _ := messages[0].(map[string]any)["content"].([]any); len(content) != 1 {
		t.Errorf("a request with no pictures: %v", content)
	}
}
