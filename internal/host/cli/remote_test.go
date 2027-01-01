package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Route only the real gateway's GitHub requests to the test server.
type fixtureTransport struct{ server *httptest.Server }

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "api.github.com" {
		return nil, fmt.Errorf("unexpected host %s", req.URL.Host)
	}
	r := req.Clone(req.Context())
	r.URL.Host = f.server.Listener.Addr().String()
	return f.server.Client().Transport.RoundTrip(r)
}

type remoteFixture struct {
	t                       *testing.T
	base, head, title, diff string
	body                    string
	mu                      sync.Mutex
	output                  string
	config                  string
	writes                  []string
	comments                []map[string]any
	checks                  []map[string]any
}

func setupRemote(t *testing.T, title string) *remoteFixture {
	return setupRemoteManifest(t, title, manifestYAML)
}

func setupRemoteManifest(t *testing.T, title, manifest string) *remoteFixture {
	t.Helper()
	src, err := filepath.Abs("../../../testdata/apps/invoices")
	if err != nil {
		t.Fatal(err)
	}
	local := repo(t, manifestYAML, "unrelated local change", "")
	// The user config names the same provider as the manifest, so the
	// --pr credential guard passes.
	config := filepath.Join(t.TempDir(), "config.yml")
	writeFile(t, config, "model:\n  provider: anthropic\n")
	remote := t.TempDir()
	if err := os.CopyFS(remote, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, remote, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(remote, ".feature-complete.yml"), manifest)
	gitIn(t, remote, "add", "-A")
	gitIn(t, remote, "commit", "-qm", "invoices")
	gitIn(t, remote, "checkout", "-qb", "feat")
	writeFile(t, filepath.Join(remote, "invoice.txt"), "invoice ready\n")
	gitIn(t, remote, "add", "-A")
	gitIn(t, remote, "commit", "-qm", "update invoices")
	gitIn(t, remote, "update-ref", "refs/pull/1/head", "HEAD")
	const origin = "https://github.com/acme/app.git"
	gitIn(t, local, "remote", "add", "origin", origin)
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	gitIn(t, local, "config", "--file", cfg, "url.file://"+remote+".insteadOf", origin)
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GITHUB_TOKEN", "fc-fixture-token")
	t.Setenv("GH_TOKEN", "fc-fixture-token")
	f := &remoteFixture{t: t, base: gitIn(t, remote, "rev-parse", "main"), head: gitIn(t, remote, "rev-parse", "HEAD"), title: title, diff: gitIn(t, remote, "diff", "main", "HEAD"), config: config, comments: []map[string]any{}, checks: []map[string]any{}}
	f.body = "the invoice is ready"
	server := httptest.NewTLSServer(f)
	previous := http.DefaultTransport
	http.DefaultTransport = fixtureTransport{server}
	t.Cleanup(func() { http.DefaultTransport = previous; server.Close() })
	return f
}

func (f *remoteFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer fc-fixture-token" {
		f.t.Error("missing developer token")
		w.WriteHeader(401)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/repos/acme/app")
	if r.Method != "GET" {
		f.write(w, r, path)
		return
	}
	switch path {
	case "/user":
		fmt.Fprint(w, `{"login":"dev"}`)
	case "/pulls/1":
		fmt.Fprintf(w, `{"title":%q,"body":%q,"base":{"sha":%q,"ref":"main"},"head":{"sha":%q,"ref":"feat","repo":{"full_name":"acme/app"}}}`, f.title, f.body, f.base, f.head)
	case "/compare/" + f.base + "..." + f.head:
		if strings.Contains(r.Header.Get("Accept"), "diff") {
			fmt.Fprint(w, f.diff)
			return
		}
		fmt.Fprintf(w, `{"merge_base_commit":{"sha":%q}}`, f.base)
	case "/pulls/1/files":
		fmt.Fprint(w, `[{"filename":"invoice.txt","status":"added","additions":1,"deletions":0}]`)
	case "/pulls/1/commits":
		fmt.Fprintf(w, `[{"sha":%q,"commit":{"message":"update invoices"}}]`, f.head)
	case "/issues/1/comments":
		_ = json.NewEncoder(w).Encode(f.comments)
	case "/pulls/1/reviews":
		fmt.Fprint(w, `[]`)
	case "/commits/" + f.head + "/check-runs":
		_ = json.NewEncoder(w).Encode(map[string]any{"check_runs": f.checks})
	default:
		f.t.Errorf("unexpected GET %s", path)
		http.NotFound(w, r)
	}
}

func (f *remoteFixture) write(w http.ResponseWriter, r *http.Request, path string) {
	var payload struct {
		Body, Name, Conclusion string
		Head                   string `json:"head_sha"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		f.t.Error(err)
		w.WriteHeader(400)
		return
	}
	route := r.Method + " " + path
	f.writes = append(f.writes, route)
	_, err := os.Stat(filepath.Join(f.output, "run-result.json"))
	if strings.Contains(payload.Body, "<!-- fc-criteria -->") {
		if !os.IsNotExist(err) || !strings.Contains(payload.Body, "the invoice is ready") {
			f.t.Errorf("expected proposed criteria before result, got %q (%v)", payload.Body, err)
		}
		if err := os.WriteFile(filepath.Join(f.output, "criteria-posted"), nil, 0600); err != nil {
			f.t.Error(err)
		}
	} else if err != nil {
		f.t.Errorf("%s before result: %v", route, err)
	}
	switch route {
	case "POST /issues/1/comments", "PATCH /issues/comments/1", "PATCH /issues/comments/2":
		id := 1
		if strings.Contains(payload.Body, "<!-- fc-summary -->") {
			id = 2
		}
		if route == "POST /issues/1/comments" {
			f.comments = append(f.comments, map[string]any{"id": id, "body": payload.Body, "user": map[string]string{"login": "dev"}})
		} else if route != fmt.Sprintf("PATCH /issues/comments/%d", id) {
			f.t.Errorf("wrong sticky comment %s", route)
		}
	case "POST /check-runs", "PATCH /check-runs/3":
		if payload.Name != "feature-complete" || payload.Conclusion != "success" {
			f.t.Errorf("bad check %+v", payload)
		}
		if r.Method == "POST" {
			if payload.Head != f.head {
				f.t.Errorf("check head %q", payload.Head)
			}
			f.checks = append(f.checks, map[string]any{"id": 3, "name": payload.Name, "head_sha": payload.Head})
		}
	default:
		f.t.Errorf("unexpected write %s", route)
		http.NotFound(w, r)
		return
	}
	fmt.Fprint(w, "{}")
}

func TestVerifyRemoteWithoutPost(t *testing.T) {
	f := setupRemote(t, "fake: verified")
	out := fcx(t, "verify", "--pr", "1", "--config", f.config)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	dir := runDir(t, ".")
	if _, err := os.Stat(filepath.Join(dir, "report.html")); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "acme/app #1") {
		t.Error("report.html does not name the pull request")
	}
	req := readRequest(t, dir)
	if req.RunKey != "fc/1/github/github.com/acme/app/1/"+f.head || req.Base.SHA != f.base || req.Head.SHA != f.head {
		t.Errorf("wrong remote request %s %+v %+v", req.RunKey, req.Base, req.Head)
	}
	s := readSeen(t, dir)
	if !slices.Contains(s.BaseFiles, "main.go") || slices.Contains(s.BaseFiles, "invoice.txt") || !slices.Contains(s.HeadFiles, "invoice.txt") {
		t.Errorf("wrong checkouts %v %v", s.BaseFiles, s.HeadFiles)
	}
	if strings.Contains(strings.Join(s.Env, "\n"), "fc-fixture-token") {
		t.Error("runner got the forge token")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) != 0 {
		t.Errorf("unexpected writes %v", f.writes)
	}
}

func TestVerifyRemoteRechecksEditedPullRequestText(t *testing.T) {
	f := setupRemote(t, "fake: verified")
	for _, tc := range []struct {
		title, body, runs string
		code              int
	}{
		{"fake: verified", "download invoices", "1", 0},
		{"fake: verified", "filter invoices by date", "2", 0},
		{"fake: failed", "filter invoices by date", "3", 1},
		{"fake: failed", "filter invoices by date", "3", 1},
	} {
		f.mu.Lock()
		f.title, f.body = tc.title, tc.body
		f.mu.Unlock()
		out := fcx(t, "verify", "--pr", "1", "--config", f.config)
		runs, err := os.ReadFile(filepath.Join(runDir(t, "."), "runs"))
		if err != nil || string(runs) != tc.runs || out.code != tc.code {
			t.Errorf("%q %q: got %s runs (%v), exit %d, want %s runs, exit %d\n%s",
				tc.title, tc.body, runs, err, out.code, tc.runs, tc.code, out.stderr)
		}
	}
}

func TestVerifyRemotePostsCriteriaBeforeResultAndUpdatesOnRepeat(t *testing.T) {
	f := setupRemote(t, "fake: remote post")
	for _, pr := range []string{"1", "https://github.com/acme/app/pull/1"} {
		dir := t.TempDir()
		f.mu.Lock()
		f.output = dir
		f.mu.Unlock()
		out := fcx(t, "verify", "--pr", pr, "--post", "--output", dir, "--config", f.config)
		if out.code != 0 {
			t.Fatalf("exit %d: %s", out.code, out.stderr)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	want := []string{"POST /issues/1/comments", "POST /issues/1/comments", "POST /check-runs", "PATCH /issues/comments/1", "PATCH /issues/comments/2", "PATCH /check-runs/3"}
	if !slices.Equal(f.writes, want) {
		t.Errorf("writes %v, want %v", f.writes, want)
	}
}

func TestRemoteCannotRedirectModelCredential(t *testing.T) {
	f := setupRemoteManifest(t, "fake: verified", manifestYAML+"  api_base: https://untrusted.invalid/v1\n")
	dir := t.TempDir()
	out := fcx(t, "verify", "--pr", "1", "--output", dir, "--config", f.config)
	if out.code != 3 || !strings.Contains(out.stderr, "model.api_base") {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "run-request.json")); !os.IsNotExist(err) {
		t.Fatal("remote endpoint reached the runner")
	}
}

// A user config that names no provider lets the manifest's provider stand.
func TestRemoteAllowsTheManifestProviderWithoutAUserProvider(t *testing.T) {
	f := setupRemote(t, "fake: verified")
	writeFile(t, f.config, "budget:\n  max_minutes: 20\n")
	dir := t.TempDir()
	out := fcx(t, "verify", "--pr", "1", "--output", dir, "--config", f.config)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
}

// The guard compares the provider when the user config names one, even when
// the manifest names no api_base: a remote repository must not pick a
// different provider's local key.
func TestRemoteCannotPickADifferentProviderWithoutAnAPIBase(t *testing.T) {
	f := setupRemote(t, "fake: verified")
	writeFile(t, f.config, "model:\n  provider: openai\n")
	dir := t.TempDir()
	out := fcx(t, "verify", "--pr", "1", "--output", dir, "--config", f.config)
	if out.code != 3 || !strings.Contains(out.stderr, "model.provider") {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "run-request.json")); !os.IsNotExist(err) {
		t.Fatal("the mismatched provider reached the runner")
	}
}
