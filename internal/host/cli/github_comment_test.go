package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	commentToken = "fixture-comment-token"
	commentHead  = "1234567890abcdef1234567890abcdef12345678"
)

type commentFixture struct {
	t                   *testing.T
	permission          string
	login               string
	userForbidden       bool
	fork, closed        bool
	mu                  sync.Mutex
	checked, dispatched int
	replies             []string
}

func (f *commentFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	const prefix = "/repos/acme/app"
	if r.Header.Get("Authorization") != "Bearer "+commentToken || (!strings.HasPrefix(r.URL.Path, prefix+"/") && r.URL.Path != "/user") || strings.Contains(r.URL.String(), commentToken) {
		f.t.Error("unexpected request target or authentication")
		w.WriteHeader(http.StatusForbidden)
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil || strings.Contains(string(raw), commentToken) {
		f.t.Error("unreadable request or credential in body")
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch r.Method + " " + strings.TrimPrefix(r.URL.Path, prefix) {
	case "GET /user":
		if f.userForbidden {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource not accessible by integration"}`)
			return
		}
		fmt.Fprintf(w, `{"login":%q}`, f.login)
	case "GET /collaborators/reviewer/permission":
		f.checked++
		if f.permission == "unavailable" {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"permission":"admin"}`)
			return
		}
		fmt.Fprintf(w, `{"permission":%q}`, f.permission)
	case "GET /pulls/7":
		repo := "acme/app"
		if f.fork {
			repo = "contributor/app"
		}
		state := "open"
		if f.closed {
			state = "closed"
		}
		fmt.Fprintf(w, `{"number":7,"state":%q,"base":{"ref":"release","repo":{"full_name":"acme/app"}},"head":{"sha":%q,"ref":"contributor-branch","repo":{"full_name":%q,"fork":%t}}}`, state, commentHead, repo, f.fork)
	case "POST /actions/workflows/fc-verify.yml/dispatches":
		f.dispatched++
		var payload struct {
			Ref    string
			Inputs map[string]string
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			f.t.Error(err)
			w.WriteHeader(400)
			return
		}
		if f.checked == 0 || payload.Ref != "trunk" || payload.Inputs["pr"] != "7" || payload.Inputs["head_sha"] != commentHead {
			f.t.Errorf("unexpected dispatch: %+v after %d permission checks", payload, f.checked)
		}
		w.WriteHeader(http.StatusNoContent)
	case "GET /issues/7/comments":
		var replies []map[string]any
		for i, body := range f.replies {
			replies = append(replies, map[string]any{"id": i + 1, "body": body, "user": map[string]string{"login": f.login}})
		}
		_ = json.NewEncoder(w).Encode(replies)
	case "POST /issues/7/comments":
		var payload struct{ Body string }
		if err := json.Unmarshal(raw, &payload); err != nil {
			f.t.Error(err)
			w.WriteHeader(400)
			return
		}
		f.replies = append(f.replies, payload.Body)
		fmt.Fprint(w, `{"id":123}`)
	default:
		f.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

func TestGitHubCommentOnlyDispatchesNewCommandsFromWriters(t *testing.T) {
	for name, tc := range map[string]struct {
		action, permission string
		fork               bool
	}{
		"edited":              {"edited", "write", false},
		"deleted":             {"deleted", "write", false},
		"reader":              {"created", "read", false},
		"permission API down": {"created", "unavailable", false},
		"writer":              {"created", "write", false},
		"fork opt-in":         {"created", "admin", true},
	} {
		t.Run(name, func(t *testing.T) {
			f := setupComment(t, tc.action, "/fc verify", tc.permission, tc.fork, false)
			out := fcx(t, "github", "comment")
			f.mu.Lock()
			defer f.mu.Unlock()
			if strings.Contains(out.stderr+out.stdout, commentToken) {
				t.Fatal("credential in CLI output")
			}
			if out.code != 0 {
				t.Fatalf("exit %d: %s", out.code, out.stderr)
			}
			if tc.action != "created" {
				if f.checked != 0 || f.dispatched != 0 || len(f.replies) != 0 {
					t.Error("acted on a non-created event")
				}
				return
			}
			if f.checked == 0 {
				t.Fatal("missing write check")
			}
			if tc.permission == "read" || tc.permission == "unavailable" {
				if f.dispatched != 0 {
					t.Error("dispatch without confirmed write access")
				}
				if tc.permission == "read" && (len(f.replies) != 1 || !strings.Contains(strings.ToLower(f.replies[0]), "write")) {
					t.Errorf("expected a write-access explanation, got %q", f.replies)
				}
				return
			}
			if f.dispatched != 1 || len(f.replies) != 1 || strings.TrimSpace(f.replies[0]) == "" {
				t.Errorf("dispatches %d, replies %q", f.dispatched, f.replies)
			}
		})
	}
}

func setupComment(t *testing.T, action, body, permission string, fork, closed bool) *commentFixture {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	event := filepath.Join(root, "event.json")
	writeFile(t, event, fmt.Sprintf(`{
 "action":%q,"repository":{"full_name":"acme/app","default_branch":"trunk"},
 "issue":{"number":7,"pull_request":{"url":"https://api.github.com/repos/acme/app/pulls/7"}},
 "comment":{"id":42,"body":%q,"user":{"login":"reviewer","type":"User"}},
 "sender":{"login":"reviewer"}
 }`, action, body))
	t.Setenv("GITHUB_EVENT_NAME", "issue_comment")
	t.Setenv("GITHUB_EVENT_PATH", event)
	t.Setenv("GITHUB_REPOSITORY", "acme/app")
	t.Setenv("GITHUB_TOKEN", commentToken)
	t.Setenv("GH_TOKEN", "")
	f := &commentFixture{t: t, permission: permission, login: "github-actions[bot]", fork: fork, closed: closed}
	server := httptest.NewTLSServer(f)
	previous := http.DefaultTransport
	http.DefaultTransport = fixtureTransport{server}
	t.Cleanup(func() { http.DefaultTransport = previous; server.Close() })
	return f
}

func TestGitHubCriteriaReplyFollowsThePostingIdentity(t *testing.T) {
	const edit = "/fc criteria\n1. [api] Given private-input | When I export | Then CSV downloads"
	f := setupComment(t, "created", edit, "write", false, false)
	f.login = "feature-complete[bot]"
	for range 2 {
		if out := fcx(t, "github", "comment"); out.code != 0 {
			t.Fatalf("exit %d: %s", out.code, out.stderr)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.replies) != 1 {
		t.Errorf("want one reply under the app identity, got %q", f.replies)
	}
}

// GITHUB_TOKEN is an installation token: GET /user answers 403, and the
// comment owner is the Actions app, so criteria replies still post and
// deduplicate.
func TestGitHubCriteriaReplyWorksWhenUserIsForbidden(t *testing.T) {
	const edit = "/fc criteria\n1. [api] Given private-input | When I export | Then CSV downloads"
	f := setupComment(t, "created", edit, "write", false, false)
	f.userForbidden = true
	t.Setenv("GITHUB_ACTIONS", "true")
	for range 2 {
		if out := fcx(t, "github", "comment"); out.code != 0 {
			t.Fatalf("exit %d: %s", out.code, out.stderr)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.replies) != 1 {
		t.Errorf("want one reply under github-actions[bot], got %q", f.replies)
	}
}

// Outside Actions a 403 from /user is an error, not proof of the Actions
// bot identity.
func TestGitHubCriteriaReplyFailsClosedOnForbiddenUserOutsideActions(t *testing.T) {
	const edit = "/fc criteria\n1. [api] Given private-input | When I export | Then CSV downloads"
	f := setupComment(t, "created", edit, "write", false, false)
	f.userForbidden = true
	t.Setenv("GITHUB_ACTIONS", "")
	if out := fcx(t, "github", "comment"); out.code == 0 {
		t.Fatal("a forbidden /user outside Actions was treated as the bot identity")
	}
}

func TestGitHubCriteriaCommentNeverDispatchesWithoutPriorEvidence(t *testing.T) {
	const edit = "/fc criteria\n1. [api] Given private-input | When I export | Then CSV downloads"
	for _, tc := range []struct {
		name, action, permission, body, reply string
		closed                                bool
	}{
		{"writer", "created", "write", edit, "unavailable", false},
		{"bad list", "created", "write", edit + "\n3. [ui] Given home | When I click | Then I see orders", "1. [api] Given", false},
		{"reader", "created", "read", edit, "write access", false},
		{"closed reader", "created", "read", edit, "write access", true},
		{"permission failure", "created", "unavailable", edit, "", false},
		{"edit", "edited", "write", edit, "", false},
		{"deleted", "deleted", "write", edit, "", false},
		{"closed", "created", "write", edit, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupComment(t, tc.action, tc.body, tc.permission, false, tc.closed)
			for range 2 {
				out := fcx(t, "github", "comment")
				if (out.code != 0) != (tc.closed && tc.permission == "write") || strings.Contains(out.stdout+out.stderr, "private-input") {
					t.Fatalf("exit %d, stdout %q stderr %q", out.code, out.stdout, out.stderr)
				}
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.dispatched != 0 || (tc.action == "created") != (f.checked > 0) {
				t.Fatalf("permission checks %d, dispatches %d", f.checked, f.dispatched)
			}
			if tc.reply == "" {
				if len(f.replies) != 0 {
					t.Errorf("unexpected replies %q", f.replies)
				}
				return
			}
			if len(f.replies) != 1 || !strings.Contains(f.replies[0], tc.reply) || strings.Contains(f.replies[0], "private-input") {
				t.Errorf("want one %q reply without user text, got %q", tc.reply, f.replies)
			}
		})
	}
}
