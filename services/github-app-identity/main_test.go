package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

const (
	actionsIssuer     = "https://token.actions.githubusercontent.com"
	expectedAudience  = "https://feature-complete.coles.codes/github-app-identity"
	installationToken = "fc-test-installation-only"
)

type githubFixture struct {
	t             *testing.T
	key           *rsa.PublicKey
	defaultBranch string
	mu            sync.Mutex
	calls         []string
}

func (g *githubFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	route := r.Method + " " + r.URL.Path
	g.calls = append(g.calls, route)
	auth, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		g.t.Error("missing bearer authentication")
		w.WriteHeader(401)
		return
	}
	if r.URL.Path == "/repos/acme/app" || r.URL.Path == "/installation/token" {
		if auth != installationToken {
			g.t.Error("installation token required")
			w.WriteHeader(401)
			return
		}
	} else {
		_, err := jwt.Parse(auth, func(_ *jwt.Token) (any, error) { return g.key, nil }, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("42"), jwt.WithExpirationRequired())
		if err != nil {
			g.t.Error("invalid app JWT")
			w.WriteHeader(401)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	switch route {
	case "GET /repos/acme/app/installation":
		fmt.Fprint(w, `{"id":71,"app_id":42}`)
	case "POST /app/installations/71/access_tokens":
		var payload struct {
			RepositoryIDs []int64           `json:"repository_ids"`
			Permissions   map[string]string `json:"permissions"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			g.t.Error(err)
			w.WriteHeader(400)
			return
		}
		want := map[string]string{"checks": "write", "pull_requests": "write", "issues": "write", "contents": "read"}
		if !slices.Equal(payload.RepositoryIDs, []int64{812}) || !maps.Equal(payload.Permissions, want) {
			g.t.Errorf("unexpected grant %+v", payload)
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"token":%q,"expires_at":%q}`, installationToken, time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
	case "GET /repos/acme/app":
		fmt.Fprintf(w, `{"id":812,"full_name":"acme/app","owner":{"id":18},"default_branch":%q}`, g.defaultBranch)
	case "DELETE /installation/token":
		w.WriteHeader(http.StatusNoContent)
	default:
		g.t.Errorf("unexpected GitHub request %s", route)
		http.NotFound(w, r)
	}
}

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestExchangePostIdentity(t *testing.T) {
	actions := testKey(t)
	app := testKey(t)
	for name, tc := range map[string]struct {
		audience, repo, requestedRepo, defaultBranch string
		success, revoke                              bool
	}{
		"post job":           {expectedAudience, "acme/app", "acme/app", "main", true, false},
		"another audience":   {"https://other.invalid", "acme/app", "acme/app", "main", false, false},
		"another repository": {expectedAudience, "acme/other", "acme/app", "main", false, false},
		"unauthorised repository requests itself": {expectedAudience, "acme/other", "acme/other", "main", false, false},
		"default branch changed":                  {expectedAudience, "acme/app", "acme/app", "trunk", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			gh := &githubFixture{t: t, key: &app.PublicKey, defaultBranch: tc.defaultBranch}
			server := httptest.NewServer(gh)
			t.Cleanup(server.Close)
			keys := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&actions.PublicKey}}
			verifier := oidc.NewVerifier(actionsIssuer, keys, &oidc.Config{ClientID: audience})
			client := server.Client()
			client.Timeout = 5 * time.Second
			b := broker{verifier: verifier, appID: "42", key: app, repo: "acme/app", api: server.URL, client: client}
			now := time.Now()
			token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"iss": actionsIssuer, "aud": tc.audience, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
				"sub": "repo:" + tc.repo + ":ref:refs/heads/main", "repository": tc.repo,
				"repository_id": "812", "repository_owner_id": "18", "event_name": "workflow_run",
				"workflow_ref": tc.repo + "/.github/workflows/fc-post.yml@refs/heads/main", "ref": "refs/heads/main",
			}).SignedString(actions)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/github-app-identity", strings.NewReader(fmt.Sprintf(`{"repository":%q}`, tc.requestedRepo)))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			b.ServeHTTP(w, req)
			gh.mu.Lock()
			defer gh.mu.Unlock()
			if strings.Contains(w.Body.String(), token) {
				t.Fatal("returned OIDC token")
			}
			if tc.success {
				var result struct{ Token string }
				if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Token != installationToken {
					t.Errorf("expected installation token, status %d", w.Code)
				}
			} else if w.Code < 400 || w.Code >= 500 || strings.Contains(w.Body.String(), installationToken) {
				t.Errorf("expected refusal without token, status %d", w.Code)
			}
			var want []string
			if tc.success || tc.revoke {
				want = []string{"GET /repos/acme/app/installation", "POST /app/installations/71/access_tokens", "GET /repos/acme/app"}
			}
			if tc.revoke {
				want = append(want, "DELETE /installation/token")
			}
			if !slices.Equal(gh.calls, want) {
				t.Errorf("GitHub requests %v, want %v", gh.calls, want)
			}
		})
	}
}
