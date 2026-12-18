package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Token requests an audience-bound GitHub Actions identity. Neither the
// runner's URL nor response body can safely appear in a diagnostic.
func Token(ctx context.Context, client *http.Client, audience string) (string, error) {
	u, err := url.Parse(os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"))
	credential := os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || credential == "" || audience == "" {
		return "", fmt.Errorf("missing or invalid Actions OIDC configuration")
	}
	if !strings.HasSuffix(u.Hostname(), ".actions.githubusercontent.com") && u.Hostname() != "127.0.0.1" {
		return "", fmt.Errorf("unexpected Actions OIDC host")
	}
	q := u.Query()
	q.Set("audience", audience)
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil) //nolint:gosec // HTTPS Actions host checked above
	if err != nil {
		return "", fmt.Errorf("invalid OIDC request")
	}
	req.Header.Set("Authorization", "Bearer "+credential)
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req) //nolint:gosec // fixed Actions host suffix and redirects refused
	if err != nil {
		return "", fmt.Errorf("GitHub Actions OIDC request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub Actions OIDC returned HTTP %d", resp.StatusCode)
	}
	var body struct{ Value string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || body.Value == "" {
		return "", fmt.Errorf("invalid Actions OIDC response")
	}
	return body.Value, nil
}
