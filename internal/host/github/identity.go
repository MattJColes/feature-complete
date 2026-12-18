package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/federation"
)

// BrokerAudience is fixed so a workflow cannot redirect the job identity.
const BrokerAudience = "https://feature-complete.coles.codes/github-app-identity"

// PostIdentity chooses the token and the matching sticky comment owner.
func PostIdentity(ctx context.Context, repo string) (Options, error) {
	switch os.Getenv("FC_POST_IDENTITY") {
	case "", "github-token":
		return Options{Token: os.Getenv("GITHUB_TOKEN"), Login: "github-actions[bot]"}, nil
	case "github-app":
		return exchange(ctx, &http.Client{Timeout: 30 * time.Second}, BrokerAudience, repo)
	default:
		return Options{}, fmt.Errorf("expected github-token or github-app for post identity")
	}
}

func exchange(ctx context.Context, client *http.Client, endpoint, repo string) (Options, error) {
	bearer, err := federation.Token(ctx, client, BrokerAudience)
	if err != nil {
		return Options{}, err
	}
	data, err := json.Marshal(map[string]string{"repository": repo})
	if err != nil {
		return Options{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return Options{}, fmt.Errorf("prepare GitHub App exchange")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		return Options{}, fmt.Errorf("GitHub App exchange failed")
	}
	defer resp.Body.Close()
	var out struct{ Token string }
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&out) != nil || out.Token == "" {
		return Options{}, fmt.Errorf("GitHub App exchange refused")
	}
	return Options{Token: out.Token, Login: "feature-complete[bot]"}, nil
}
