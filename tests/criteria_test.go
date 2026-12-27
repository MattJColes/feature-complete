package tests

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/cli"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

// nativeRunner builds fc-runner for this machine. fcx criteria never starts
// a container, so it needs no Linux build.
func nativeRunner(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "fc-runner")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, "./cmd/fc-runner")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fc-runner: %v\n%s", err, b)
	}
	return out
}

// exportRepo is a repo holding the invoices app on main and the seeded
// export change on the branch export, checked out. The manifest names the
// scripted model.
func exportRepo(t *testing.T) string {
	t.Helper()
	app := sandboxtest.InvoicesDir(t)
	change := filepath.Join(filepath.Dir(app), "invoices-changes", "export")
	repo := t.TempDir()
	copyTree(t, app, repo)
	manifest, err := os.ReadFile(filepath.Join(app, ".feature-complete.yml"))
	if err != nil {
		t.Fatal(err)
	}
	manifest = append(manifest, "model:\n  provider: anthropic\n  model: claude-sonnet-5-5\n  triage_model: claude-haiku-5-5\n"...)
	if err := os.WriteFile(filepath.Join(repo, ".feature-complete.yml"), manifest, 0o600); err != nil { //nolint:gosec // a temp folder this test made
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "The invoices app")
	gitRun(t, repo, "checkout", "-q", "-b", "export")
	gitRun(t, repo, "apply", filepath.Join(change, "change.diff"))
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", exportTitle+"\n\n"+exportBody)
	return repo
}

// TestCriteriaForACSVExportStartsNoContainer is task 23's acceptance test
// for fc criteria: on the seeded export change, with the real fc-runner and
// a scripted model, it prints the change's two criteria. Docker points at a
// socket that does not exist, so a container start would fail the command:
// it succeeding shows none was started.
func TestCriteriaForACSVExportStartsNoContainer(t *testing.T) {
	runner := nativeRunner(t)
	model := &exportModel{t: t}
	srv := httptest.NewServer(model)
	t.Cleanup(srv.Close)
	repo := exportRepo(t)

	t.Chdir(repo)
	t.Setenv("PATH", filepath.Dir(runner)+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, k := range []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(k, "")
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-scripted")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "no-docker.sock"))
	t.Setenv("FC_RUNNER", "")
	t.Setenv("FC_RUNNER_IMAGE", "")
	t.Setenv("CI", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var stdout, stderr bytes.Buffer
	code := cli.Execute(t.Context(), []string{"criteria", "--format", "json"}, &stdout, &stderr)
	if code != 0 {
		logs, _ := filepath.Glob(filepath.Join(repo, ".fc", "criteria", "*", "runner.log"))
		var log []byte
		if len(logs) == 1 {
			log, _ = os.ReadFile(logs[0])
		}
		t.Fatalf("exit %d\nstderr:\n%s\nrunner.log:\n%s", code, stderr.String(), log)
	}
	var got struct {
		Criteria []contract.Criterion `json:"criteria"`
		Skipped  bool                 `json:"skipped"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not the criteria: %v\n%s", err, stdout.String())
	}
	if got.Skipped || len(got.Criteria) != 2 {
		t.Fatalf("criteria %+v, want the two the change states", got)
	}
	checks := []contract.Expectation{
		{Kind: "exchange", Method: "GET", Path: "/api/invoices/export", Contains: "Acme,500,2026-01-10"},
		{Kind: "exchange", Method: "GET", Path: "/api/invoices/export?from=2026-03-01&to=2026-03-31", Absent: "2026-01-10"},
	}
	for i, want := range []string{"the reply is CSV with a row for the invoice", "the CSV lists only the March invoice"} {
		c := got.Criteria[i]
		if c.Expected == nil || *c.Expected != checks[i] {
			t.Errorf("criterion %d expected check %+v, want %+v", i+1, c.Expected, checks[i])
		}
		if c.Number != i+1 || c.Then != want || c.Source != "stated" {
			t.Errorf("criterion %d is %+v, want %q, stated", i+1, c, want)
		}
	}
	model.mu.Lock()
	calls := strings.Join(model.calls, " ")
	model.mu.Unlock()
	if calls != "claude-haiku-5-5/classify_change claude-sonnet-5-5/propose_criteria" {
		t.Errorf("model calls %q, want only intake and intent", calls)
	}
	dirs, _ := filepath.Glob(filepath.Join(repo, ".fc", "criteria", "*"))
	if len(dirs) != 1 {
		t.Fatalf("criteria folders %v, want one", dirs)
	}
	for _, gone := range []string{"head", "base", "evidence", "run-result.json"} {
		if _, err := os.Stat(filepath.Join(dirs[0], gone)); err == nil {
			t.Errorf("fcx criteria wrote %s", gone)
		}
	}
	if runs, _ := filepath.Glob(filepath.Join(repo, ".fc", "runs", "*")); len(runs) != 0 {
		t.Errorf("fcx criteria made run folders %v", runs)
	}
	t.Logf("stderr:\n%s", stderr.String())
}

func TestExportChecksUseTheSameRecordedExchange(t *testing.T) {
	m := exportModel{t: t}
	var req anthropicRequest
	if err := json.Unmarshal([]byte(`{"messages":[
		{"role":"user","content":"Criterion ac-1"},
		{"role":"assistant","content":"post"},{"role":"user","content":"ev-0001"},
		{"role":"assistant","content":"export"},{"role":"user","content":"ev-0002"},
		{"role":"assistant","content":"check status"},{"role":"user","content":"ev-0003"}
	]}`), &req); err != nil {
		t.Fatal(err)
	}
	tool, raw := m.exercise(t.Context(), req)
	var check map[string]string
	if tool != "check" || json.Unmarshal([]byte(raw), &check) != nil || len(check) != 2 || check["evidence_id"] != "ev-0002" || check["contains"] != "Acme,500,2026-01-10" {
		t.Fatalf("want the expected check on the export, got %s %s", tool, raw)
	}
}
