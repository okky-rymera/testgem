// Package github reads issues and code from GitHub and files bugs, with a
// personal access token.
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const DefaultAPI = "https://api.github.com"

var (
	// ErrNotFound: the repository, issue or file is not there, or the token cannot see it.
	ErrNotFound = errors.New("not found on GitHub")
	// ErrAuth: GitHub refused the token.
	ErrAuth = errors.New("GitHub refused the token")
)

type Client struct {
	API   string // DefaultAPI, or the API address of a GitHub Enterprise server
	Token string
	HTTP  *http.Client
}

func New(api, token string) *Client {
	if api == "" {
		api = DefaultAPI
	}
	return &Client{API: strings.TrimRight(api, "/"), Token: token, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// The owner has no dot (GitHub does not allow one). So "github.com/acme", the
// address of an owner with no repository, is not read as the repository
// "github.com/acme".
var repoRe = regexp.MustCompile(`^(?:https?://)?(?:www\.)?(?:[^/]+/)?([A-Za-z0-9_-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// ParseRepo gives "owner/name" from a repository address such as
// "github.com/acme/checkout-web" or "acme/checkout-web".
func ParseRepo(addr string) (string, bool) {
	m := repoRe.FindStringSubmatch(strings.TrimSpace(addr))
	if m == nil {
		return "", false
	}
	return m[1] + "/" + m[2], true
}

var issueRe = regexp.MustCompile(`(?:^|/issues/|#)(\d+)$`)

// ParseIssue gives the issue number from "#12", "12" or an issue address.
func ParseIssue(text string) (int, bool) {
	m := issueRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0, false
	}
	var n int
	fmt.Sscan(m[1], &n)
	return n, n > 0
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.API+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "testgem")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("testgem cannot reach GitHub: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case res.StatusCode == http.StatusUnauthorized:
		return ErrAuth
	case res.StatusCode >= 300:
		var e struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		if res.StatusCode == http.StatusForbidden {
			return fmt.Errorf("GitHub does not allow this with the token (%s)", e.Message)
		}
		return fmt.Errorf("GitHub answered %d: %s", res.StatusCode, e.Message)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// Login gives the user name of the token. It is the test that a token works.
func (c *Client) Login(ctx context.Context) (string, error) {
	var u struct {
		Login string `json:"login"`
	}
	err := c.do(ctx, http.MethodGet, "/user", nil, &u)
	return u.Login, err
}

// CanRead checks that the token can see the repository.
func (c *Client) CanRead(ctx context.Context, repo string) error {
	return c.do(ctx, http.MethodGet, "/repos/"+repo, nil, nil)
}

type Issue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	State     string    `json:"state"`
	URL       string    `json:"html_url"`
	UpdatedAt time.Time `json:"updated_at"`
	// GitHub lists pull requests as issues too. This field is set for them.
	PullRequest *struct{} `json:"pull_request"`
}

func (c *Client) Issue(ctx context.Context, repo string, number int) (Issue, error) {
	var i Issue
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/issues/%d", repo, number), nil, &i)
	return i, err
}

// OpenIssues lists the open issues with the label, newest first, 100 at most.
func (c *Client) OpenIssues(ctx context.Context, repo, label string) ([]Issue, error) {
	q := url.Values{"state": {"open"}, "labels": {label}, "per_page": {"100"}, "sort": {"created"}}
	var all []Issue
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/issues?"+q.Encode(), nil, &all); err != nil {
		return nil, err
	}
	out := all[:0]
	for _, i := range all {
		if i.PullRequest == nil {
			out = append(out, i)
		}
	}
	return out, nil
}

func (c *Client) CreateIssue(ctx context.Context, repo, title, body string, labels []string) (Issue, error) {
	var i Issue
	in := map[string]any{"title": title, "body": body}
	if len(labels) > 0 {
		in["labels"] = labels
	}
	err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/issues", in, &i)
	return i, err
}

// File gives the text of a file on the default branch.
func (c *Client) File(ctx context.Context, repo, path string) (string, error) {
	var f struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	escaped := (&url.URL{Path: strings.TrimLeft(path, "/")}).EscapedPath()
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/contents/"+escaped, nil, &f); err != nil {
		return "", err
	}
	if f.Encoding != "base64" {
		return "", fmt.Errorf("GitHub gave the file %s in a form that testgem cannot read", path)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(f.Content, "\n", ""))
	return string(raw), err
}

// Head gives the ID of the newest commit of a branch. An empty branch means
// the default branch of the repository.
func (c *Client) Head(ctx context.Context, repo, branch string) (string, error) {
	ref := "HEAD"
	if branch != "" {
		ref = url.PathEscape(branch)
	}
	var out struct {
		SHA string `json:"sha"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/commits/"+ref, nil, &out); err != nil {
		return "", err
	}
	if out.SHA == "" {
		return "", fmt.Errorf("GitHub gave no commit for %q", ref)
	}
	return out.SHA, nil
}

// ChangedFile is one file that differs between two commits.
type ChangedFile struct {
	Path   string `json:"filename"`
	Status string `json:"status"` // added | modified | removed | renamed
}

// Compare gives the files that changed from the commit base to the commit
// head. GitHub gives 300 files at most in one answer; testgem reads that one
// answer and no more.
func (c *Client) Compare(ctx context.Context, repo, base, head string) ([]ChangedFile, error) {
	var out struct {
		Files []ChangedFile `json:"files"`
	}
	path := "/repos/" + repo + "/compare/" + url.PathEscape(base) + "..." + url.PathEscape(head) + "?per_page=300"
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Files, nil
}
