package azuredevops

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const (
	apiVersion    = "7.1"
	retryWaitMin  = 250 * time.Millisecond
	retryWaitMax  = 2 * time.Second
	retryAfterCap = 10 * time.Second
)

var errResponseTooLarge = errors.New("response exceeds limit")

// Options selects the token shape sent to Azure DevOps.
type Options struct {
	Token  string
	Bearer bool
}

// Gateway addresses one pull request on a trusted Azure DevOps host.
type Gateway struct {
	loc           forge.PRLocator
	opts          Options
	authorization string
	collectionURL string
	repoURL       string
	connectionURL string
	prURL         string
	client        *http.Client
	retry         *retryablehttp.Client
}

var (
	_ forge.Gateway               = (*Gateway)(nil)
	_ forge.SupportsStickyComment = (*Gateway)(nil)
	_ forge.SupportsCheckRun      = (*Gateway)(nil)
	_ forge.SupportsRiskMarker    = (*Gateway)(nil)
)

// New fixes the API bases from a validated Azure DevOps pull request locator.
func New(loc forge.PRLocator, opts Options) (*Gateway, error) {
	host := strings.ToLower(loc.Host)
	parts := strings.Split(loc.Repo, "/")
	invalid := fmt.Errorf("invalid Azure DevOps pull request locator")
	if loc.Kind != "azure-devops" || loc.Number <= 0 || opts.Token == "" || loc.Scheme != "https" || len(parts) != 3 {
		return nil, invalid
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "/\\\x00\r\n") {
			return nil, invalid
		}
	}
	org, project, repository := parts[0], parts[1], parts[2]
	legacy := strings.HasSuffix(host, ".visualstudio.com")
	if host != "dev.azure.com" && !legacy {
		return nil, invalid
	}
	if legacy && !strings.EqualFold(strings.TrimSuffix(host, ".visualstudio.com"), org) {
		return nil, invalid
	}
	loc.Host = host
	var collection string
	if host == "dev.azure.com" {
		collection = "https://dev.azure.com/" + url.PathEscape(org)
	} else {
		collection = "https://" + host
	}
	repoAPI := collection + "/" + url.PathEscape(project) + "/_apis/git/repositories/" + url.PathEscape(repository)
	var raw string
	if host == "dev.azure.com" {
		raw = "https://dev.azure.com/" + url.PathEscape(org) + "/" + url.PathEscape(project) + "/_git/" + url.PathEscape(repository) + "/pullrequest/" + strconv.Itoa(loc.Number)
	} else {
		raw = "https://" + host + "/" + url.PathEscape(project) + "/_git/" + url.PathEscape(repository) + "/pullrequest/" + strconv.Itoa(loc.Number)
	}
	parsed, err := forge.ParsePRURL(raw)
	if err != nil || parsed.Kind != loc.Kind || parsed.Host != loc.Host || parsed.Repo != loc.Repo || parsed.Number != loc.Number {
		return nil, invalid
	}
	authorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+opts.Token))
	if opts.Bearer {
		authorization = "Bearer " + opts.Token
	}
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	retry := retryablehttp.NewClient()
	retry.HTTPClient = client
	retry.Logger = nil
	retry.RetryMax = 2
	retry.RetryWaitMin = retryWaitMin
	retry.RetryWaitMax = retryWaitMax
	retry.Backoff = retryBackoff
	return &Gateway{
		loc: loc, opts: opts,
		collectionURL: collection,
		repoURL:       repoAPI,
		connectionURL: collection + "/_apis/connectionData",
		prURL:         repoAPI + "/pullRequests/" + strconv.Itoa(loc.Number),
		client:        client,
		retry:         retry,
		authorization: authorization,
	}, nil
}

func (g *Gateway) pull(path string) string { return g.prURL + path }

func (g *Gateway) request(ctx context.Context, method, base string, query url.Values, accept string, payload any, limit int) ([]byte, int, error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api-version", apiVersion)
	u, err := url.Parse(base)
	if err != nil {
		return nil, 0, fmt.Errorf("parse Azure DevOps URL: %w", err)
	}
	u.RawQuery = query.Encode()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, 0, fmt.Errorf("encode Azure DevOps request: %w", err)
		}
		body = strings.NewReader(string(data))
	}
	if method == http.MethodGet {
		req, err := retryablehttp.NewRequestWithContext(ctx, method, u.String(), body)
		if err != nil {
			return nil, 0, fmt.Errorf("prepare Azure DevOps request: %w", err)
		}
		req.Header.Set("Authorization", g.authorization)
		req.Header.Set("Accept", accept)
		resp, err := g.retry.Do(req)
		if err != nil {
			return nil, 0, fmt.Errorf("GET for Azure DevOps: %w", err)
		}
		defer resp.Body.Close()
		return readResponse(resp, limit)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, 0, fmt.Errorf("prepare Azure DevOps request: %w", err)
	}
	req.Header.Set("Authorization", g.authorization)
	req.Header.Set("Accept", accept)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%s for Azure DevOps: %w", method, err)
	}
	defer resp.Body.Close()
	return readResponse(resp, limit)
}

// retryBackoff honours an integer-second Retry-After, capped at retryAfterCap,
// and otherwise doubles from min up to max. An HTTP-date Retry-After is not
// honoured and falls back to the doubling wait. The DefaultRetryPolicy keeps
// this to idempotent GETs on 429, 5xx and transport errors; writes never reach it.
func retryBackoff(min, max time.Duration, attemptNum int, resp *http.Response) time.Duration {
	if resp != nil && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
		if secs, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && secs >= 0 {
			if secs > int(retryAfterCap.Seconds()) {
				return retryAfterCap
			}
			return time.Duration(secs) * time.Second
		}
	}
	wait := min << uint(attemptNum)
	if wait > max {
		wait = max
	}
	return wait
}

func readResponse(resp *http.Response, limit int) ([]byte, int, error) {
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read Azure DevOps response: %w", err)
	}
	if len(data) > limit {
		return nil, resp.StatusCode, fmt.Errorf("%w for Azure DevOps: %d bytes", errResponseTooLarge, limit)
	}
	return data, resp.StatusCode, nil
}

func (g *Gateway) getJSON(ctx context.Context, base string, query url.Values, out any) error {
	data, status, err := g.request(ctx, http.MethodGet, base, query, "application/json", nil, 32<<20)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("GET for Azure DevOps: HTTP %d", status)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode Azure DevOps response: %w", err)
	}
	return nil
}

func (g *Gateway) write(ctx context.Context, method, base string, payload any) error {
	_, status, err := g.request(ctx, method, base, nil, "application/json", payload, 32<<20)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("%s for Azure DevOps: HTTP %d", method, status)
	}
	return nil
}
