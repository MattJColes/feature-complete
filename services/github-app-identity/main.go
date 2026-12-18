// Command github-app-identity exchanges a verified post job identity for
// a repository-scoped GitHub App installation token. It listens locally.
package main

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

const (
	audience = "https://feature-complete.coles.codes/github-app-identity"
	issuer   = "https://token.actions.githubusercontent.com"
)

type broker struct {
	verifier  *oidc.IDTokenVerifier
	appID     string
	key       *rsa.PrivateKey
	repo, api string
	client    *http.Client
}

type workflow struct {
	Repo     string `json:"repository"`
	ID       int64  `json:"repository_id,string"`
	Owner    int64  `json:"repository_owner_id,string"`
	Event    string `json:"event_name"`
	Workflow string `json:"workflow_ref"`
	Ref      string `json:"ref"`
}

func main() {
	repo, id := os.Getenv("FC_APP_REPOSITORY"), os.Getenv("FC_APP_ID")
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+$`).MatchString(repo) || !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(id) {
		log.Fatal("set FC_APP_REPOSITORY and FC_APP_ID")
	}
	raw, err := os.ReadFile(os.Getenv("FC_APP_PRIVATE_KEY_FILE")) //nolint:gosec // operator-supplied key path
	if err != nil {
		log.Fatal("cannot read private key file")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(raw)
	if err != nil || key.N.BitLen() < 2048 {
		log.Fatal("invalid App RSA key")
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client), issuer+"/.well-known/jwks")
	verifier := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.RS256}})
	b := broker{verifier: verifier, appID: id, key: key, repo: repo, api: "https://api.github.com", client: client}
	server := http.Server{Addr: "127.0.0.1:8080", Handler: &b, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func (b *broker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost || r.URL.Path != "/github-app-identity" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	var body struct{ Repository string }
	bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(bearer) > 16384 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.Repository != b.repo {
		http.Error(w, "refused", http.StatusForbidden)
		return
	}
	token, err := b.exchange(ctx, bearer)
	if err != nil {
		http.Error(w, "refused", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
}

func (b *broker) exchange(ctx context.Context, bearer string) (string, error) {
	id, err := b.verifier.Verify(ctx, bearer)
	if err != nil {
		return "", err
	}
	var job workflow
	if id.Claims(&job) != nil || job.ID <= 0 || job.Owner <= 0 || job.Repo != b.repo || job.Event != "workflow_run" || !strings.HasPrefix(job.Ref, "refs/heads/") || job.Workflow != b.repo+"/.github/workflows/fc-post.yml@"+job.Ref {
		return "", fmt.Errorf("unexpected workflow")
	}
	token, err := b.mint(ctx, job.ID)
	if err != nil {
		return "", err
	}
	var repo struct {
		ID     int64
		Owner  struct{ ID int64 }
		Name   string `json:"full_name"`
		Branch string `json:"default_branch"`
	}
	err = b.call(ctx, token, http.MethodGet, "/repos/"+b.repo, nil, &repo)
	if err != nil || repo.Name != job.Repo || repo.ID != job.ID || repo.Owner.ID != job.Owner || repo.Branch == "" || job.Ref != "refs/heads/"+repo.Branch {
		// A rejected token must not survive a cancelled exchange.
		revoke, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if b.call(revoke, token, http.MethodDelete, "/installation/token", nil, nil) != nil {
			log.Print("could not revoke rejected installation token")
		}
		return "", fmt.Errorf("repository mismatch")
	}
	return token, nil
}

func (b *broker) mint(ctx context.Context, repoID int64) (string, error) {
	now := time.Now()
	app, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": b.appID, "iat": now.Add(-time.Minute).Unix(), "exp": now.Add(5 * time.Minute).Unix()}).SignedString(b.key)
	if err != nil {
		return "", err
	}
	var installation struct {
		ID    int64
		AppID int64 `json:"app_id"`
	}
	err = b.call(ctx, app, http.MethodGet, "/repos/"+b.repo+"/installation", nil, &installation)
	if err != nil || installation.ID <= 0 || strconv.FormatInt(installation.AppID, 10) != b.appID {
		return "", fmt.Errorf("installation mismatch")
	}
	grant := map[string]any{"repository_ids": []int64{repoID}, "permissions": map[string]string{"contents": "read", "issues": "write", "pull_requests": "write", "checks": "write"}}
	var result struct{ Token string }
	err = b.call(ctx, app, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", installation.ID), grant, &result)
	if err != nil || result.Token == "" {
		return "", fmt.Errorf("installation token unavailable")
	}
	return result.Token, nil
}

func (b *broker) call(ctx context.Context, token, method, path string, in, out any) error {
	var data bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&data).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, b.api+path, &data)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub returned %d", resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
