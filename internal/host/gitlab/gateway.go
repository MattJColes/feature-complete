package gitlab

import (
	"context"
	"encoding/json"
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

// Gateway addresses a single merge request on a trusted GitLab server.
type Gateway struct {
	loc                        forge.PRLocator
	token, origin, project, mr string
	client                     *http.Client
}

// New requires a trusted server origin independent of the merge request URL.
func New(loc forge.PRLocator, server, token string) (*Gateway, error) {
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || !strings.EqualFold(u.Host, loc.Host) || strings.TrimSuffix(server, "/") != "https://"+u.Host {
		return nil, fmt.Errorf("expected a matching HTTPS GitLab origin")
	}
	origin := "https://" + loc.Host
	raw := fmt.Sprintf("%s/%s/-/merge_requests/%d", origin, loc.Repo, loc.Number)
	parsed, err := forge.ParsePRURL(raw)
	if err != nil || parsed != loc || loc.Kind != "gitlab" || strings.ContainsAny(loc.Repo, "?#%") || token == "" {
		return nil, fmt.Errorf("invalid GitLab merge request or missing token")
	}
	project := "/projects/" + url.PathEscape(loc.Repo)
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Gateway{loc: loc, token: token, origin: origin, project: project, mr: project + "/merge_requests/" + strconv.Itoa(loc.Number), client: client}, nil
}

func (g *Gateway) get(ctx context.Context, path string) ([]byte, string, error) {
	req, err := retryablehttp.NewRequestWithContext(ctx, http.MethodGet, g.origin+"/api/v4"+path, nil)
	if err != nil {
		return nil, "", fmt.Errorf("prepare GitLab request: %w", err)
	}
	req.Header.Set("PRIVATE-TOKEN", g.token)
	client := retryablehttp.NewClient()
	client.HTTPClient = g.client
	client.Logger = nil
	client.RetryMax = 2
	client.Backoff = retryablehttp.LinearJitterBackoff
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("GitLab GET: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("GitLab GET %s: HTTP %d", path, resp.StatusCode)
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", fmt.Errorf("read GitLab response: %w", err)
	}
	if len(data) > limit {
		return nil, "", fmt.Errorf("GitLab response exceeds %d bytes", limit)
	}
	return data, resp.Header.Get("X-Next-Page"), nil
}

func pages[T any](ctx context.Context, g *Gateway, path string) ([]T, error) {
	var all []T
	for page := 1; page <= 100; page++ {
		raw, next, err := g.get(ctx, path+"?per_page=100&page="+strconv.Itoa(page))
		if err != nil {
			return nil, err
		}
		var items []T
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("decode GitLab page: %w", err)
		}
		if items == nil || len(items) > 100 {
			return nil, fmt.Errorf("invalid GitLab page")
		}
		all = append(all, items...)
		if next == "" {
			return all, nil
		}
		if next != strconv.Itoa(page+1) {
			return nil, fmt.Errorf("unexpected next GitLab page")
		}
	}
	return nil, fmt.Errorf("GitLab pagination limit exceeded")
}
