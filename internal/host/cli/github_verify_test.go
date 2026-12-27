package cli

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
)

type verifyEvent struct {
	label, triggers, mode, featureMap string
	fork, edit, wrongBase             bool
}

type verifyCheckout struct {
	base, head, tip string
	editText        func(string, string)
}

func prepareGitHubVerify(t *testing.T, event verifyEvent) verifyCheckout {
	t.Helper()
	runner := fakeRunnerDir(t)
	root := repo(t, manifestYAML+event.triggers, "fake: verified", "")
	if event.edit {
		writeFile(t, filepath.Join(root, ".feature-complete.yml"), "version: invalid\n")
		gitIn(t, root, "commit", "-qam", "change config")
	}
	head := gitIn(t, root, "rev-parse", "HEAD")
	base := gitIn(t, root, "rev-parse", "main")
	dir := t.TempDir()
	gitIn(t, dir, "clone", "-q", "--no-local", "--depth=1", root, "head")
	gitIn(t, root, "checkout", "-q", "main")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "advance main")
	tip := gitIn(t, root, "rev-parse", "HEAD")
	gitIn(t, dir, "clone", "-q", "--no-local", root, "base")
	if !event.wrongBase {
		gitIn(t, filepath.Join(dir, "base"), "checkout", "-q", "--detach", base)
	}
	diff := gitIn(t, root, "diff", base, head)
	t.Chdir(dir)
	t.Setenv("CI", "true")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	t.Setenv("GITHUB_REPOSITORY", "acme/app")
	t.Setenv("GITHUB_TOKEN", "fc-fixture-token")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_EVENT_PATH", filepath.Join(dir, "event.json"))
	// The fake runner records its environment in private state, which must
	// not be uploaded. Check the environment at its process boundary instead.
	wrapper := t.TempDir()
	path := filepath.Join(wrapper, "fc-runner")
	writeFile(t, path, "#!/bin/sh\nif [ -n \"$GITHUB_TOKEN$GH_TOKEN\" ]; then exit 91; fi\nexec \""+filepath.Join(runner, "fc-runner")+"\" \"$@\"\n")
	if err := os.Chmod(path, 0o700); err != nil { //nolint:gosec // executable test fixture in a private directory
		t.Fatal(err)
	}
	t.Setenv("PATH", wrapper+string(os.PathListSeparator)+os.Getenv("PATH"))
	headRepo := "acme/app"
	if event.fork {
		headRepo = "contributor/app"
		t.Setenv("ANTHROPIC_API_KEY", "")
	}
	labels := "[]"
	if event.label != "" {
		labels = fmt.Sprintf(`[{"name":%q}]`, event.label)
	}
	if event.mode == "" {
		event.mode = "verified"
	}
	var detail atomic.Pointer[string]
	editText := func(title, body string) {
		value := fmt.Sprintf(`{"number":1,"state":"open","title":%q,"body":%q,"base":{"ref":"main","sha":%q,"repo":{"full_name":"acme/app"}},"head":{"ref":"feat","sha":%q,"repo":{"full_name":%q,"fork":%t}},"labels":%s}`, title, body, tip, head, headRepo, event.fork, labels)
		detail.Store(&value)
	}
	editText("fake: "+event.mode, "the invoice is ready")
	writeFile(t, filepath.Join(dir, "event.json"), fmt.Sprintf(`{"action":"opened","repository":{"full_name":"acme/app"},"number":1,"pull_request":%s}`, *detail.Load()))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer fc-fixture-token" {
			t.Errorf("unexpected write or invalid read token: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(403)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/repos/acme/app") {
		case "/collaborators/amy/permission":
			fmt.Fprint(w, `{"permission":"write"}`)
		case "/actions/workflows/fc-correction.yml":
			fmt.Fprint(w, `{"path":".github/workflows/fc-correction.yml","id":11}`)
		case "/actions/runs/22":
			fmt.Fprintf(w, `{"id":22,"workflow_id":11,"run_number":2,"run_attempt":1,"display_title":"fc parent 1","event":"workflow_dispatch","path":".github/workflows/fc-correction.yml","head_branch":"main","head_sha":%q,"run_started_at":"2025-01-01T01:01:01Z","status":"in_progress","repository":{"id":5,"full_name":"acme/app"},"head_repository":{"id":5}}`, tip)
		case "/contents/.feature-complete.yml":
			if r.URL.Query().Get("ref") != base {
				t.Error("wrong manifest revision")
			}
			fmt.Fprint(w, manifestYAML)
		case "/contents/.feature-complete/feature-map.md":
			if event.featureMap == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, event.featureMap)
		case "/pulls/1":
			fmt.Fprint(w, *detail.Load())
		case "/compare/" + tip + "..." + head:
			if strings.Contains(r.Header.Get("Accept"), "diff") {
				fmt.Fprint(w, diff)
				return
			}
			fmt.Fprintf(w, `{"merge_base_commit":{"sha":%q}}`, base)
		case "/pulls/1/commits":
			fmt.Fprintf(w, `[{"sha":%q,"commit":{"message":"fake: verified"}}]`, head)
		case "/pulls/1/files":
			files := []map[string]string{{"filename": "app.txt", "status": "modified"}, {"filename": "src/new.txt", "status": "added"}}
			if event.edit {
				files = append(files, map[string]string{"filename": ".feature-complete.yml", "status": "modified"})
			}
			_ = json.NewEncoder(w).Encode(files)
		case "/pulls/1/reviews":
			// lgtmaybe's summary on the head, which rates it high.
			fmt.Fprintf(w, `[{"user":{"login":"lgtmaybe[bot]"},"submitted_at":"2026-12-22T09:00:00Z","body":%q}]`,
				"risk high\n<!-- lgtmaybe-reviewed:"+head+" -->\n<!-- lgtmaybe-risk:high -->")
		case "/issues/1/comments":
			fmt.Fprint(w, `[]`)
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	previous := http.DefaultTransport
	http.DefaultTransport = fixtureTransport{server}
	t.Cleanup(func() { http.DefaultTransport = previous; server.Close() })
	return verifyCheckout{base, head, tip, editText}
}

func runGitHubVerify(t *testing.T, extra ...string) outcome {
	t.Helper()
	return fcx(t, append([]string{"github", "verify", "--base-path", "base", "--head-path", "head", "--output", "fc-out"}, extra...)...)
}

func TestGitHubVerifyTriggered(t *testing.T) {
	for name, event := range map[string]verifyEvent{
		"label":         {label: "verify"},
		"custom label":  {label: "run-this", triggers: "triggers:\n  labels: [run-this]\n"},
		"path":          {triggers: "triggers:\n  paths: ['src/**']\n"},
		"base manifest": {label: "verify", edit: true},
	} {
		t.Run(name, func(t *testing.T) {
			commits := prepareGitHubVerify(t, event)
			out := runGitHubVerify(t)
			if out.code != 0 {
				t.Fatalf("exit %d: %s", out.code, out.stderr)
			}
			if event.edit && !strings.Contains(out.stderr, "config_changed") {
				t.Errorf("no config_changed warning: %s", out.stderr)
			}
			b, err := artifact.Open("fc-out")
			if err != nil {
				t.Fatal(err)
			}
			if b.Result.Verdict != contract.VerdictVerified || b.Result.RunKey != "fc/1/github/github.com/acme/app/1/"+commits.head {
				t.Errorf("unexpected result %s %s", b.Result.Verdict, b.Result.RunKey)
			}
			if req := readRequestIn(t, ".fc-verify"); req.Risk == nil || req.Risk.Level != contract.RiskHigh || req.Risk.Source != contract.RiskSourceReview {
				t.Errorf("risk = %+v, want high from lgtmaybe's review", req.Risk)
			}
			for _, name := range []string{"report.html", "report.md", "evidence/evidence.json"} {
				if _, err := os.Stat(filepath.Join("fc-out", name)); err != nil {
					t.Error(err)
				}
			}
			entries, err := os.ReadDir("fc-out")
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if name := entry.Name(); name != "run-result.json" && name != "evidence" && !strings.HasPrefix(name, "report.") {
					t.Errorf("private file in artifact: %s", name)
				}
			}
		})
	}
}

func TestGitHubVerifySkipsWhenNoTriggerMatches(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify", triggers: "triggers:\n  labels: [other]\n  paths: ['docs/**']\n"})
	out := runGitHubVerify(t)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat("fc-out"); !os.IsNotExist(err) {
		t.Fatalf("unexpected artifact: %v", err)
	}
}

func TestGitHubVerifyForkWithoutModelCredentials(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify", fork: true})
	out := runGitHubVerify(t)
	if out.code != 2 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	b, err := artifact.Open("fc-out")
	if err != nil {
		t.Fatal(err)
	}
	if b.Result.Verdict != contract.VerdictNotRunnable || b.Result.Reason != "no_model_credentials" {
		t.Errorf("unexpected verdict %s (%s)", b.Result.Verdict, b.Result.Reason)
	}
}

func TestGitHubVerifyRejectsBaseTip(t *testing.T) {
	c := prepareGitHubVerify(t, verifyEvent{label: "verify", wrongBase: true})
	out := runGitHubVerify(t)
	if out.code != 3 || !strings.Contains(out.stderr, c.base) || !strings.Contains(out.stderr, c.tip) {
		t.Errorf("exit %d, expected both revisions in %s", out.code, out.stderr)
	}
}

func TestGitHubVerifyRejectsHeadManifestOverride(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify"})
	out := runGitHubVerify(t, "--use-head-manifest")
	if out.code != 3 || !strings.Contains(out.stderr, "--use-head-manifest") {
		t.Errorf("exit %d: %s", out.code, out.stderr)
	}
}

func TestGitHubVerifyResumesAfterCrash(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify", mode: "ci crash"})
	first := runGitHubVerify(t)
	if first.code == 0 {
		t.Fatal("first run did not crash")
	}
	for _, name := range []string{".fc/state/fc-runner.db", "evidence/first.txt"} {
		if _, err := os.Stat(filepath.Join(".fc-verify", name)); err != nil {
			t.Fatalf("%v: %s", err, first.stderr)
		}
	}
	second := runGitHubVerify(t)
	if second.code != 0 || !strings.Contains(second.stderr, "resumed after a crash") {
		t.Fatalf("retry %d: %s", second.code, second.stderr)
	}
}

// Recreate the same fixture commits on a fresh machine. In a hosted retry
// every case gets its own copy of the same interrupted cache.
func interruptedVerify(t *testing.T) verifyCheckout {
	t.Helper()
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-01T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-01T00:00:00Z")
	pr := prepareGitHubVerify(t, verifyEvent{label: "verify", mode: "ci crash"})
	if source := os.Getenv("FC_RESTORE_CACHE_FROM"); source != "" {
		copyVerifyCache(t, source, ".fc-verify")
		return pr
	}
	if out := runGitHubVerify(t); out.code == 0 {
		t.Fatal("expected a crash")
	}
	restoreVerifyCache(t)
	return pr
}

func TestGitHubVerifyRestoresOnlyTheWorkflowCache(t *testing.T) {
	if os.Getenv("GITHUB_RUN_ID") == "" {
		t.Setenv("GITHUB_RUN_ID", "42")
	}
	if os.Getenv("FC_RESTORE_CACHE_FROM") == "" {
		t.Setenv("GITHUB_RUN_ATTEMPT", "1")
	}
	interruptedVerify(t)
	raw, err := os.ReadFile(".fc-verify/.fc/state/fcx-inputs-v1.sha256")
	if err != nil {
		t.Fatal(err)
	}
	if sum, err := hex.DecodeString(string(raw)); err != nil || len(sum) != 32 {
		t.Fatal("cache metadata must be a SHA-256 digest alone")
	}
	if dest := os.Getenv("FC_SAVE_CACHE_TO"); dest != "" {
		copyVerifyCache(t, ".fc-verify", dest)
	}
	if os.Getenv("FC_RESTORE_CACHE_FROM") == "" {
		t.Setenv("GITHUB_RUN_ATTEMPT", "2")
	}
	if out := runGitHubVerify(t); out.code != 0 || !strings.Contains(out.stderr, "resumed after a crash") {
		t.Fatalf("retry %d: %s", out.code, out.stderr)
	}
}

func TestGitHubVerifyRejectsUnverifiableState(t *testing.T) {
	for _, file := range []string{".fc/state/fc-runner.db", "evidence/old.txt", ".fc/state/fcx-inputs-v1.sha256"} {
		t.Run(file, func(t *testing.T) {
			prepareGitHubVerify(t, verifyEvent{label: "verify"})
			path := filepath.Join(".fc-verify", file)
			writeFile(t, path, "private contents")
			out := runGitHubVerify(t)
			if out.code == 0 || !strings.Contains(out.stderr, "cached") || strings.Contains(out.stderr, "private contents") {
				t.Fatalf("expected private refusal, exit %d: %s", out.code, out.stderr)
			}
			if _, err := os.Stat(".fc-verify/runs"); !os.IsNotExist(err) {
				t.Fatalf("runner started: %v", err)
			}
			if raw, err := os.ReadFile(path); err != nil || string(raw) != "private contents" {
				t.Fatalf("lost old state: %v", err)
			}
		})
	}
}

func TestGitHubVerifyRefusesEvidenceWhenOnlyMetadataSurvived(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify", mode: "ci crash"})
	if out := runGitHubVerify(t); out.code == 0 {
		t.Fatal("expected a crash")
	}
	restoreVerifyCache(t)
	if err := os.Rename(".fc-verify/.fc/state/fc-runner.db", "not-restored"); err != nil {
		t.Fatal(err)
	}
	assertNoRecovery(t)
	writeFile(t, ".fc-verify/.fc/state/fc-runner.db-wal", "orphan")
	assertNoRecovery(t)
	writeFile(t, ".fc-verify/.fc/state/fc-runner.db", "")
	assertNoRecovery(t)
}

func assertNoRecovery(t *testing.T) {
	t.Helper()
	out := runGitHubVerify(t)
	if out.code == 0 || !strings.Contains(out.stderr, "cached") {
		t.Fatalf("expected a refusal for missing recovery state, exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(".fc-verify/runs"); !os.IsNotExist(err) {
		t.Fatalf("runner started with orphaned evidence: %v", err)
	}
}

func TestGitHubVerifyRefusesCompletedCacheFromAnotherWorkflowRun(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify"})
	t.Setenv("GITHUB_RUN_ID", "42")
	if out := runGitHubVerify(t); out.code != 0 {
		t.Fatal(out.stderr)
	}
	restoreVerifyCache(t)
	t.Setenv("GITHUB_RUN_ID", "43")
	out := runGitHubVerify(t, "--output", "retry-out")
	if out.code == 0 || !strings.Contains(out.stderr, "cached") {
		t.Fatalf("expected a refusal for another run, exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(".fc-verify/runs"); !os.IsNotExist(err) {
		t.Fatalf("runner started from another run's cache: %v", err)
	}
}

// GitHub restores only these two directories, without the old run request.
func restoreVerifyCache(t *testing.T) {
	t.Helper()
	if err := os.Rename(".fc-verify", "previous"); err != nil {
		t.Fatal(err)
	}
	copyVerifyCache(t, "previous", ".fc-verify")
}

func copyVerifyCache(t *testing.T, from, to string) {
	t.Helper()
	for _, name := range []string{".fc/state", "evidence"} {
		if err := os.CopyFS(filepath.Join(to, name), os.DirFS(filepath.Join(from, name))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGitHubVerifyRefusesInterruptedCacheAfterTextEdit(t *testing.T) {
	for _, tc := range []struct{ name, title, body string }{
		{"description", "fake: ci crash", "private edit"},
		{"title", "fake: private edit", "the invoice is ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pr := interruptedVerify(t)
			pr.editText(tc.title, tc.body)
			out := runGitHubVerify(t)
			if out.code == 0 || !strings.Contains(out.stderr, "cached") || strings.Contains(out.stderr, "private edit") {
				t.Fatalf("expected private cache refusal, exit %d: %s", out.code, out.stderr)
			}
			if _, err := os.Stat(".fc-verify/runs"); !os.IsNotExist(err) {
				t.Fatalf("runner started after edit: %v", err)
			}
			for _, name := range []string{".fc/state/fc-runner.db", "evidence/first.txt"} {
				if raw, err := os.ReadFile(filepath.Join(".fc-verify", name)); err != nil || string(raw) != "one" {
					t.Fatalf("lost interrupted run %s: %v", name, err)
				}
			}
		})
	}
}

func TestGitHubVerifyRecoveryLimit(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify", mode: "crash too often"})
	out := runGitHubVerify(t)
	if out.code != 2 || !strings.Contains(out.stderr, "recovery limit of 5") {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if r := readResult(t, "fc-out"); r.Reason != "sandbox_unavailable" {
		t.Fatal(r.Reason)
	}
}

func TestGitHubVerifyRefusesLinkedState(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify"})
	if err := os.Symlink(t.TempDir(), ".fc-verify"); err != nil {
		t.Fatal(err)
	}
	out := runGitHubVerify(t)
	if out.code == 0 || !strings.Contains(out.stderr, "unsafe cached file") {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
}

func TestVerifyAuditHasMergeBaseTree(t *testing.T) {
	commits := prepareGitHubVerify(t, verifyEvent{label: "verify"})
	out := runGitHubVerify(t)
	if out.code != 0 {
		t.Fatal(out.stderr)
	}
	req := readRequest(t, ".fc-verify")
	seen := readSeen(t, ".fc-verify")
	if req.Base.SHA != commits.base || req.Workspace.BaseDir == "" || len(seen.BaseFiles) == 0 || slices.Contains(seen.BaseFiles, "src/new.txt") || !slices.Contains(seen.HeadFiles, "src/new.txt") {
		t.Fatal("incorrect revert trees")
	}
}

func TestVerifyShallowHeadOnly(t *testing.T) {
	prepareGitHubVerify(t, verifyEvent{label: "verify", edit: true})
	if err := os.Rename("base", "unused"); err != nil {
		t.Fatal(err)
	}
	out := runGitHubVerify(t)
	if out.code != 0 {
		t.Fatal(out.stderr)
	}
	req := readRequest(t, ".fc-verify")
	if req.Workspace.BaseDir != "" || req.ManifestSource != "base" || !strings.Contains(out.stderr, "no base checkout") {
		t.Fatalf("unexpected configuration %s, %v", req.ManifestSource, out.stderr)
	}
}

func setupDispatch(t *testing.T, fork bool) string {
	t.Helper()
	commits := prepareGitHubVerify(t, verifyEvent{fork: fork})
	t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
	writeFile(t, "event.json", fmt.Sprintf(`{"repository":{"full_name":"acme/app","default_branch":"main"},"ref":"refs/heads/main","inputs":{"pr":"1","head_sha":%q}}`, commits.head))
	return commits.head
}

func TestDispatchBypassesLabels(t *testing.T) {
	setupDispatch(t, false)
	out := runGitHubVerify(t)
	if out.code != 0 {
		t.Fatal(out.stderr)
	}
	if !slices.Contains(readSeen(t, ".fc-verify").Env, "FC_FORCE_VERIFY=1") {
		t.Fatal("triage was not overridden")
	}
}

func TestDispatchedForkRequiresRunsc(t *testing.T) {
	setupDispatch(t, true)
	writeFile(t, ".fc-verify/evidence/old.txt", "prior attempt")
	dir := t.TempDir()
	path := filepath.Join(dir, "docker")
	writeFile(t, path, "#!/bin/sh\necho '{\"runc\":{}}'\n")
	if err := os.Chmod(path, 0700); err != nil { //nolint:gosec // local Docker fixture
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out := runGitHubVerify(t)
	if out.code != 2 || !strings.Contains(out.stderr, "gVisor") || readResult(t, "fc-out").Reason != "sandbox_unavailable" || len(readResult(t, "fc-out").Warnings) == 0 {
		t.Fatalf("exit %d %s", out.code, out.stderr)
	}
}
