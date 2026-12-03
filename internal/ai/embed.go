package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

// An embedding is a list of numbers that holds the meaning of a text. Two
// texts with a near meaning have near lists. testgem uses them to find the
// cases that are similar to a text or to another case.

// EmbedRequest asks for the embeddings of some texts.
type EmbedRequest struct {
	Model string
	Texts []string
	// Query: the texts are search texts, not documents. The providers make
	// better embeddings when they know which side a text is on.
	Query bool
}

type EmbedResponse struct {
	// Vectors has one vector for each text, in the same order. Each vector
	// has the length 1, so the cosine distance is a plain dot product.
	Vectors [][]float32
	Tokens  int64
}

// Embedder is a provider of embeddings. The errors are *Error, with the
// same kinds as the errors of Complete.
type Embedder interface {
	Embed(ctx context.Context, key string, req EmbedRequest) (EmbedResponse, error)
}

// EmbedModel is a model that an admin can choose.
type EmbedModel struct {
	Provider string // voyage or google
	ID       string
	Name     string
	// PerMillion is the price of 1 million tokens in US dollars.
	PerMillion  float64
	Recommended bool
}

// EmbedProviders are the providers in the order of the screen.
var EmbedProviders = []struct{ ID, Name string }{
	{"voyage", "Voyage AI"},
	{"google", "Google Gemini"},
}

// EmbedModels are the models that an admin can choose. Sources: the model
// and price pages of Voyage AI and of the Gemini API, 2026-12-03. The text
// models of Voyage have 1024 numbers by default. Gemini gives 3072 by
// default; testgem asks for 768, a size that Google recommends.
var EmbedModels = []EmbedModel{
	{"voyage", "voyage-4", "Voyage 4", 0.06, true},
	{"voyage", "voyage-4-lite", "Voyage 4 Lite", 0.02, false},
	{"voyage", "voyage-4-large", "Voyage 4 Large", 0.12, false},
	{"google", "gemini-embedding-2", "Gemini Embedding 2", 0.20, true},
	{"google", "gemini-embedding-001", "Gemini Embedding 001", 0.15, false},
}

// EmbedModelOf gives the model, or false when the provider has no such model.
func EmbedModelOf(provider, id string) (EmbedModel, bool) {
	for _, m := range EmbedModels {
		if m.Provider == provider && m.ID == id {
			return m, true
		}
	}
	return EmbedModel{}, false
}

// DefaultEmbedModel gives the recommended model of the provider.
func DefaultEmbedModel(provider string) string {
	for _, m := range EmbedModels {
		if m.Provider == provider && m.Recommended {
			return m.ID
		}
	}
	return ""
}

// EmbedCost gives the price of the tokens in US dollars. An unknown model costs 0.
func EmbedCost(model string, tokens int64) float64 {
	for _, m := range EmbedModels {
		if m.ID == model {
			return float64(tokens) * m.PerMillion / 1e6
		}
	}
	return 0
}

// EmbedBatch is how many texts testgem sends in one call. Voyage takes 1000
// texts and 120,000 tokens (voyage-4-large) in one call. Google does not say
// its limit. testgem cuts each text to MaxEmbedText characters, about 1500
// tokens, so 32 texts stay far below each limit.
const EmbedBatch = 32

// MaxEmbedText is the longest text that testgem sends, in characters.
// gemini-embedding-001 reads 2048 tokens at most.
const MaxEmbedText = 6000

// GeminiDims is the size of the vectors that testgem asks Google for.
const GeminiDims = 768

// Voyage calls the embeddings API of Voyage AI.
type Voyage struct {
	// BaseURL is empty for the real API. Tests and gateways set it.
	BaseURL string
}

func (v Voyage) Embed(ctx context.Context, key string, req EmbedRequest) (EmbedResponse, error) {
	base := strings.TrimRight(v.BaseURL, "/")
	if base == "" {
		base = "https://api.voyageai.com"
	}
	kind := "document"
	if req.Query {
		kind = "query"
	}
	body := map[string]any{"input": req.Texts, "model": req.Model, "input_type": kind, "truncation": true}
	var out struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
		Usage struct {
			TotalTokens int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := postJSON(ctx, base+"/v1/embeddings", map[string]string{"Authorization": "Bearer " + key}, body, &out); err != nil {
		return EmbedResponse{}, err
	}
	vecs := make([][]float32, len(req.Texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) {
			return EmbedResponse{}, &Error{Kind: Other, Message: "Voyage AI gave an embedding for a text that testgem did not send."}
		}
		vecs[d.Index] = unit(d.Embedding)
	}
	return EmbedResponse{Vectors: vecs, Tokens: out.Usage.TotalTokens}, checkVectors(vecs)
}

// Google calls the embeddings of the Gemini API.
type Google struct {
	// BaseURL is empty for the real API. Tests and gateways set it.
	BaseURL string
}

func (g Google) Embed(ctx context.Context, key string, req EmbedRequest) (EmbedResponse, error) {
	base := strings.TrimRight(g.BaseURL, "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	type part struct {
		Text string `json:"text"`
	}
	type one struct {
		Model   string `json:"model"`
		Content struct {
			Parts []part `json:"parts"`
		} `json:"content"`
		Config map[string]any `json:"embedContentConfig"`
	}
	var body struct {
		Requests []one `json:"requests"`
	}
	for _, text := range req.Texts {
		r := one{Model: "models/" + req.Model, Config: map[string]any{"outputDimensionality": GeminiDims}}
		if req.Model == "gemini-embedding-001" {
			// The older model takes the task as a field.
			r.Config["taskType"] = "RETRIEVAL_DOCUMENT"
			if req.Query {
				r.Config["taskType"] = "RETRIEVAL_QUERY"
			}
		} else {
			// gemini-embedding-2 takes no task field: the task is a part of
			// the text, in the form that Google gives.
			if req.Query {
				text = "task: search result | query: " + text
			} else {
				text = "title: none | text: " + text
			}
		}
		r.Content.Parts = []part{{Text: text}}
		body.Requests = append(body.Requests, r)
	}
	var out struct {
		Embeddings []struct {
			Values []float64 `json:"values"`
		} `json:"embeddings"`
		UsageMetadata struct {
			PromptTokenCount int64 `json:"promptTokenCount"`
		} `json:"usageMetadata"`
	}
	url := fmt.Sprintf("%s/v1beta/models/%s:batchEmbedContents", base, req.Model)
	if err := postJSON(ctx, url, map[string]string{"x-goog-api-key": key}, body, &out); err != nil {
		return EmbedResponse{}, err
	}
	if len(out.Embeddings) != len(req.Texts) {
		return EmbedResponse{}, &Error{Kind: Other, Message: fmt.Sprintf("Google gave %d embeddings for %d texts.", len(out.Embeddings), len(req.Texts))}
	}
	vecs := make([][]float32, len(out.Embeddings))
	for i, e := range out.Embeddings {
		// Google says that a vector of gemini-embedding-001 with less than
		// 3072 numbers must be scaled to the length 1. unit does it for all.
		vecs[i] = unit(e.Values)
	}
	return EmbedResponse{Vectors: vecs, Tokens: out.UsageMetadata.PromptTokenCount}, checkVectors(vecs)
}

// checkVectors refuses an answer with an empty vector, or with vectors of
// two sizes: the database cannot compare them.
func checkVectors(vecs [][]float32) error {
	for _, v := range vecs {
		if len(v) == 0 || len(v) != len(vecs[0]) {
			return &Error{Kind: Other, Message: "The provider gave an empty embedding, or embeddings of two sizes."}
		}
	}
	return nil
}

// unit scales the vector to the length 1.
func unit(v []float64) []float32 {
	var sum float64
	for _, x := range v {
		sum += x * x
	}
	n := math.Sqrt(sum)
	out := make([]float32, len(v))
	for i, x := range v {
		if n > 0 {
			x /= n
		}
		out[i] = float32(x)
	}
	return out
}

var embedClient = &http.Client{Timeout: 60 * time.Second}

// postJSON sends the body and reads a JSON answer. It turns each failure
// into an *Error with the kind that tells testgem what to do.
func postJSON(ctx context.Context, url string, headers map[string]string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := embedClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return &Error{Kind: Busy, Message: "The request to the embedding provider took too long."}
		}
		return &Error{Kind: Busy, Message: "testgem cannot reach the embedding provider: " + err.Error()}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return &Error{Kind: Busy, Message: "testgem cannot read the answer of the embedding provider: " + err.Error()}
	}
	if res.StatusCode != http.StatusOK {
		return embedError(res.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &Error{Kind: Other, Message: "The embedding provider gave an answer that testgem cannot read."}
	}
	return nil
}

// embedError reads the message of the provider: {"detail": "…"} (Voyage)
// or {"error": {"message": "…"}} (Google).
func embedError(status int, raw []byte) error {
	var e struct {
		Detail string `json:"detail"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &e)
	detail := e.Detail
	if detail == "" {
		detail = e.Error.Message
	}
	if detail == "" {
		detail = firstLine(string(raw))
	}
	if detail == "" {
		detail = http.StatusText(status)
	}
	text := fmt.Sprintf("%d · %s", status, firstLine(detail))
	lower := strings.ToLower(detail)
	switch {
	case status == 401, status == 402, status == 403:
		return &Error{Kind: KeyProblem, Message: text}
	// Google answers 400 for a key that is not valid.
	case strings.Contains(lower, "api key"), strings.Contains(lower, "billing"), strings.Contains(lower, "payment"):
		return &Error{Kind: KeyProblem, Message: text}
	case status == 429, status >= 500:
		return &Error{Kind: Busy, Message: text}
	}
	return &Error{Kind: Other, Message: text}
}
