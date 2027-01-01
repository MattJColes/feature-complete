package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// Options identifies the posting account and the markers it owns.
type Options struct {
	Token, Login, CheckName, MarkerPrefix string
}

// Gateway addresses a single pull request on github.com.
type Gateway struct {
	loc     forge.PRLocator
	opts    Options
	baseURL string
	client  *http.Client
}

var (
	_        forge.Gateway                = (*Gateway)(nil)
	_        forge.SupportsCheckRun       = (*Gateway)(nil)
	_        forge.SupportsStickyComment  = (*Gateway)(nil)
	_        forge.SupportsInlineFindings = (*Gateway)(nil)
	repoName                              = regexp.MustCompile(`^[a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+$`)
	nextPage                              = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)
)

// New fixes the API origin independently of untrusted PR URLs.
func New(loc forge.PRLocator, opts Options) (*Gateway, error) {
	if loc.Number <= 0 {
		return nil, fmt.Errorf("invalid GitHub pull request locator")
	}
	return repositoryGateway(loc, opts)
}

func repositoryGateway(loc forge.PRLocator, opts Options) (*Gateway, error) {
	if loc.Kind != "github" || (loc.Host != "github.com" && loc.Host != "www.github.com") || !repoName.MatchString(loc.Repo) || strings.HasSuffix(loc.Repo, "/.") || strings.HasSuffix(loc.Repo, "/..") {
		return nil, fmt.Errorf("invalid GitHub pull request locator")
	}
	if opts.Token == "" {
		return nil, fmt.Errorf("missing GitHub token")
	}
	if opts.CheckName == "" {
		opts.CheckName = verdict.CheckRunName
	}
	if opts.MarkerPrefix == "" {
		opts.MarkerPrefix = "fc"
	}
	if strings.Trim(opts.MarkerPrefix, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return nil, fmt.Errorf("invalid marker prefix")
	}
	return &Gateway{loc: loc, opts: opts, baseURL: "https://api.github.com", client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (g *Gateway) endpoint(path string) string {
	if path == "/user" {
		return g.baseURL + path
	}
	return g.baseURL + "/repos/" + g.loc.Repo + path
}
func (g *Gateway) pull() string     { return "/pulls/" + strconv.Itoa(g.loc.Number) }
func (g *Gateway) comments() string { return "/issues/" + strconv.Itoa(g.loc.Number) + "/comments" }

// A 403 or 429 with Retry-After means GitHub explicitly declined the
// operation. Never replay a write when delivery is uncertain.
func rateLimit(_ context.Context, resp *http.Response, err error) (bool, error) {
	if err != nil || resp == nil {
		return false, err
	}
	seconds, e := strconv.Atoi(resp.Header.Get("Retry-After"))
	return (resp.StatusCode == 403 || resp.StatusCode == 429) && e == nil && seconds >= 0 && seconds <= 60, nil
}

const jsonType = "application/vnd.github+json"

// pageBudget caps the bytes one pages walk accumulates across all its
// pages. A single response is already capped; this bounds the total so
// many pages cannot grow memory without limit.
const pageBudget = 64 << 20

func (g *Gateway) request(ctx context.Context, method, path, accept string, payload any) ([]byte, string, error) {
	data, links, _, err := g.requestWithRetries(ctx, method, path, accept, payload, 1)
	return data, links, err
}

func (g *Gateway) requestWithRetries(ctx context.Context, method, path, accept string, payload any, retries int) ([]byte, string, int, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, "", 0, fmt.Errorf("encode request: %w", err)
		}
		body = strings.NewReader(string(data))
	}
	req, err := retryablehttp.NewRequestWithContext(ctx, method, g.endpoint(path), body)
	if err != nil {
		return nil, "", 0, fmt.Errorf("prepare GitHub request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+g.opts.Token)
	req.Header.Set("Accept", accept)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := retryablehttp.NewClient()
	client.Logger = nil
	client.HTTPClient = g.client
	client.RetryMax = retries
	client.CheckRetry = rateLimit
	client.Backoff = func(_, _ time.Duration, _ int, r *http.Response) time.Duration {
		seconds, _ := strconv.Atoi(r.Header.Get("Retry-After"))
		return time.Duration(seconds) * time.Second
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", 0, fmt.Errorf("GitHub %s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && accept == rawFile {
		return nil, "", 0, os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", resp.StatusCode, fmt.Errorf("GitHub %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", 0, fmt.Errorf("read GitHub response: %w", err)
	}
	if len(data) > limit {
		return nil, "", 0, fmt.Errorf("GitHub response exceeds %d bytes", limit)
	}
	return data, resp.Header.Get("Link"), resp.StatusCode, nil
}

func (g *Gateway) write(ctx context.Context, method, path string, body any) error {
	_, _, err := g.request(ctx, method, path, jsonType, body)
	return err
}

func (g *Gateway) get(ctx context.Context, path string, out any) error {
	raw, _, err := g.request(ctx, http.MethodGet, path, jsonType, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func pages[T any](ctx context.Context, g *Gateway, path string) ([]T, error) {
	var all []T
	target := path + "?per_page=100"
	seen := make(map[string]bool)
	total := 0
	for len(seen) < 100 {
		if seen[target] {
			return nil, fmt.Errorf("repeated GitHub page for %s", path)
		}
		seen[target] = true
		raw, links, err := g.request(ctx, http.MethodGet, target, jsonType, nil)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(path, "/check-runs") {
			var checks struct {
				Runs json.RawMessage `json:"check_runs"`
			}
			if err := json.Unmarshal(raw, &checks); err != nil {
				return nil, fmt.Errorf("decode check runs: %w", err)
			}
			raw = checks.Runs
		}
		// Each response is capped, but many small pages could still grow
		// memory without bound. Cap the accumulated bytes too.
		total += len(raw)
		if total > pageBudget {
			return nil, fmt.Errorf("GitHub pages for %s exceed %d bytes", path, pageBudget)
		}
		var part []T
		if err := json.Unmarshal(raw, &part); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		all = append(all, part...)
		match := nextPage.FindStringSubmatch(links)
		if match == nil {
			return all, nil
		}
		u, err := url.Parse(match[1])
		if err != nil || u.RawQuery == "" {
			return nil, fmt.Errorf("invalid GitHub next page for %s", path)
		}
		// Keep the original endpoint. A pagination link cannot move the token.
		target = path + "?" + u.RawQuery
	}
	return nil, fmt.Errorf("too many GitHub pages for %s", path)
}

// ClaimCorrection returns true only for the delivery that creates the
// bot's reaction. A reaction can be removed, so the workflow must also
// check its delivery history and validate the receipt independently.
func (g *Gateway) ClaimCorrection(ctx context.Context, commentID int64) (bool, error) {
	if commentID <= 0 {
		return false, fmt.Errorf("invalid correction comment ID")
	}
	path := fmt.Sprintf("/issues/comments/%d/reactions", commentID)
	_, _, status, err := g.requestWithRetries(ctx, http.MethodPost, path, jsonType, map[string]string{"content": "eyes"}, 0)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusCreated:
		return true, nil
	case http.StatusOK:
		return false, nil
	default:
		return false, fmt.Errorf("unexpected correction reaction status %d", status)
	}
}
