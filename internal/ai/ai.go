// Package ai talks to the AI model. The rest of testgem uses the Provider
// interface only, so that another provider can be added later and tests can
// use a fake one.
package ai

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Request asks the model for one JSON answer that follows Schema.
type Request struct {
	Model  string
	System string
	User   string
	Schema map[string]any
	// Images go to the model before the text of User. Each has a line of
	// text before it that says what it shows.
	Images []Image
}

// Image is a picture for the model.
type Image struct {
	// Caption says what the picture shows, for example "Screenshot of failure 12".
	Caption string
	// MediaType is one of ImageTypes.
	MediaType string
	Data      []byte
}

// ImageTypes are the picture types that the model reads.
var ImageTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// MaxImageBytes is the largest picture that testgem sends. The API refuses a
// picture of more than 5 MB after base64, which is about 3.7 MB of file.
const MaxImageBytes = 3_500_000

type Response struct {
	JSON         []byte
	Model        string
	InputTokens  int64
	OutputTokens int64
}

type Provider interface {
	Complete(ctx context.Context, key string, req Request) (Response, error)
}

// ErrorKind says what testgem must do after a failed call.
type ErrorKind string

const (
	// KeyProblem: the key is wrong, has no credit or reached its limit. A
	// retry does not help. testgem pauses all AI work until an admin fixes it.
	KeyProblem ErrorKind = "key"
	// Busy: the provider is overloaded or limits the rate. testgem tries again later.
	Busy ErrorKind = "busy"
	// Other: this one request failed. testgem does not try it again.
	Other ErrorKind = "other"
)

type Error struct {
	Kind    ErrorKind
	Message string
}

func (e *Error) Error() string { return e.Message }

// KindOf gives the kind of an error from Complete.
func KindOf(err error) ErrorKind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Other
}

// Models that an admin can choose, with the price for 1 million tokens in
// US dollars (input, output). Source: Anthropic price list, November 2026.
var Models = []struct {
	ID          string
	Name        string
	In, Out     float64
	Recommended bool
}{
	{"claude-sonnet-5-5", "Claude Sonnet 5.5", 2, 10, true},
	{"claude-haiku-5-5", "Claude Haiku 5.5", 0.10, 0.50, false},
	{"claude-opus-5-5", "Claude Opus 5.5", 4, 20, false},
}

func KnownModel(id string) bool {
	for _, m := range Models {
		if m.ID == id {
			return true
		}
	}
	return false
}

// Cost gives the price of one call in US dollars. An unknown model costs 0.
func Cost(model string, in, out int64) float64 {
	for _, m := range Models {
		if m.ID == model {
			return (float64(in)*m.In + float64(out)*m.Out) / 1e6
		}
	}
	return 0
}

// Anthropic calls the Claude API.
type Anthropic struct {
	// BaseURL is empty for the real API. Tests set it.
	BaseURL string
}

func (a Anthropic) Complete(ctx context.Context, key string, req Request) (Response, error) {
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithMaxRetries(1)}
	if a.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(a.BaseURL))
	}
	client := anthropic.NewClient(opts...)
	params := anthropic.BetaMessageNewParams{
		Model:     req.Model,
		MaxTokens: 16000,
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(userBlocks(req)...),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Format: anthropic.BetaJSONOutputFormatParam{Schema: req.Schema},
		},
		// When the safety filter of the model declines a request, the API can
		// answer with its default fallback model. A model with no fallback
		// runs alone.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	if req.System != "" {
		params.System = []anthropic.BetaTextBlockParam{{Text: req.System}}
	}
	msg, err := client.Beta.Messages.New(ctx, params)
	if err != nil {
		return Response{}, classify(err)
	}
	if msg.StopReason == anthropic.BetaStopReasonRefusal {
		return Response{}, &Error{Kind: Other, Message: "The model declined this request."}
	}
	if msg.StopReason == anthropic.BetaStopReasonMaxTokens {
		return Response{}, &Error{Kind: Other, Message: "The answer of the model was too long and was cut."}
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	if text.Len() == 0 {
		return Response{}, &Error{Kind: Other, Message: "The model gave an empty answer."}
	}
	return Response{
		JSON:         []byte(text.String()),
		Model:        string(msg.Model),
		InputTokens:  msg.Usage.InputTokens + msg.Usage.CacheCreationInputTokens + msg.Usage.CacheReadInputTokens,
		OutputTokens: msg.Usage.OutputTokens,
	}, nil
}

// userBlocks gives the content of the user message: each picture with its
// caption, then the text.
func userBlocks(req Request) []anthropic.BetaContentBlockParamUnion {
	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, 2*len(req.Images)+1)
	for _, img := range req.Images {
		blocks = append(blocks,
			anthropic.NewBetaTextBlock(img.Caption),
			anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{
				Data:      base64.StdEncoding.EncodeToString(img.Data),
				MediaType: anthropic.BetaBase64ImageSourceMediaType(img.MediaType),
			}))
	}
	return append(blocks, anthropic.NewBetaTextBlock(req.User))
}

func classify(err error) error {
	var api *anthropic.Error
	if !errors.As(err, &api) {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return &Error{Kind: Busy, Message: "The request to the AI provider took too long."}
		}
		return &Error{Kind: Busy, Message: "testgem cannot reach the AI provider: " + err.Error()}
	}
	// The provider's own words are the most useful part for an admin.
	detail := firstLine(api.Error())
	if m := apiMessageRe.FindStringSubmatch(api.RawJSON()); m != nil {
		detail = m[1]
	}
	text := fmt.Sprintf("%d · %s", api.StatusCode, detail)
	lower := strings.ToLower(api.Error())
	switch {
	case api.StatusCode == 401, api.StatusCode == 402, api.StatusCode == 403:
		return &Error{Kind: KeyProblem, Message: text}
	case strings.Contains(lower, "credit balance"), strings.Contains(lower, "spend limit"), strings.Contains(lower, "billing"):
		return &Error{Kind: KeyProblem, Message: text}
	case api.StatusCode == 429, api.StatusCode >= 500:
		return &Error{Kind: Busy, Message: text}
	}
	return &Error{Kind: Other, Message: text}
}

var apiMessageRe = regexp.MustCompile(`"message"\s*:\s*"((?:[^"\\]|\\.)*)"`)

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		n := 300
		for n > 0 && !utf8.RuneStart(s[n]) { // do not cut inside a character
			n--
		}
		s = s[:n] + "…"
	}
	return s
}
