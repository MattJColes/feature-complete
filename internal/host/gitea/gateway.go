package gitea

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// Gateway addresses a single pull request on a trusted Gitea server.
type Gateway struct {
	loc                forge.PRLocator
	token, origin, api string
	client             *http.Client
}

// New requires a trusted server origin independent of the pull request URL.
func New(loc forge.PRLocator, server, token string) (*Gateway, error) {
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || !strings.EqualFold(u.Host, loc.Host) || strings.TrimSuffix(server, "/") != "https://"+u.Host {
		return nil, fmt.Errorf("expected a matching HTTPS Gitea origin")
	}
	origin := "https://" + loc.Host
	raw := fmt.Sprintf("%s/%s/pulls/%d", origin, loc.Repo, loc.Number)
	parsed, err := forge.ParsePRURL(raw)
	if err != nil || parsed != loc || loc.Kind != "gitea" || strings.ContainsAny(loc.Repo, "?#%") || token == "" {
		return nil, fmt.Errorf("invalid Gitea pull request or missing token")
	}
	repo := strings.Split(loc.Repo, "/")
	for i, segment := range repo {
		repo[i] = url.PathEscape(segment)
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Gateway{loc: loc, token: token, origin: origin, api: "/repos/" + strings.Join(repo, "/"), client: client}, nil
}

func (g *Gateway) get(ctx context.Context, path string) ([]byte, string, error) {
	req, err := retryablehttp.NewRequestWithContext(ctx, http.MethodGet, g.origin+"/api/v1"+path, nil)
	if err != nil {
		return nil, "", fmt.Errorf("prepare Gitea request: %w", err)
	}
	req.Header.Set("Authorization", "token "+g.token)
	client := retryablehttp.NewClient()
	client.HTTPClient = g.client
	client.Logger = nil
	client.RetryMax = 2
	client.Backoff = retryablehttp.LinearJitterBackoff
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("gitea GET: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("gitea GET %s: HTTP %d", path, resp.StatusCode)
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", fmt.Errorf("read Gitea response: %w", err)
	}
	if len(data) > limit {
		return nil, "", fmt.Errorf("gitea response exceeds %d bytes", limit)
	}
	return data, resp.Header.Get("Content-Type"), nil
}

// pages walks a Gitea list endpoint: pages of at most limit items, ending on
// the first empty page, capped so a lying server cannot loop forever. A short
// page proves nothing — [api] MAX_RESPONSE_ITEMS can cap every page below the
// requested limit — so only an empty page ends the walk.
func pages[T any](ctx context.Context, g *Gateway, path string) ([]T, error) {
	var all []T
	const limit = 50
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	for page := 1; page <= 100; page++ {
		raw, _, err := g.get(ctx, fmt.Sprintf("%s%slimit=%d&page=%d", path, sep, limit, page))
		if err != nil {
			return nil, err
		}
		var items []T
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("decode Gitea page: %w", err)
		}
		if items == nil {
			return nil, fmt.Errorf("invalid Gitea page")
		}
		all = append(all, items...)
		if len(items) == 0 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("gitea pagination limit exceeded")
}
