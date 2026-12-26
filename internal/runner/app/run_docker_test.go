//go:build linux

package app

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

// scriptedModel is an Anthropic Messages API that answers the triage call
// and nothing else: the request carries its criteria, so there is no
// criteria call, and boot fails before any criterion is attempted.
type scriptedModel struct {
	t     *testing.T
	mu    sync.Mutex
	calls []string // "model/tool" per call
	keys  []string
}

func (m *scriptedModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req struct {
		Model      string `json:"model"`
		ToolChoice struct {
			Name string `json:"name"`
		} `json:"tool_choice"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.calls = append(m.calls, req.Model+"/"+req.ToolChoice.Name)
	// The SDK sends the key as x-api-key or as a bearer token.
	m.keys = append(m.keys, cmp.Or(r.Header.Get("X-Api-Key"), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
	m.mu.Unlock()
	if r.URL.Path != "/v1/messages" || req.ToolChoice.Name != "classify_change" {
		m.t.Errorf("unexpected model call %s for tool %q", r.URL.Path, req.ToolChoice.Name)
		http.Error(w, "not scripted", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "msg_triage", "type": "message", "role": "assistant", "model": req.Model,
		"content": []map[string]any{{
			"type": "tool_use", "id": "toolu_triage", "name": "classify_change",
			"input": map[string]any{"class": "runtime", "reason": "Adds a total to the invoices endpoint."},
		}},
		"stop_reason": "tool_use", "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 900, "output_tokens": 30},
	})
}

// copyDir copies the invoices app into the run directory's head folder.
func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o750)
		}
		b, err := os.ReadFile(p) //nolint:gosec // a test fixture in this module
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o600) //nolint:gosec // copying this module's fixture into a temp dir
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A real fc-runner on a head whose setup fails: the triage call is made,
// boot fails at setup[1], and the run still writes a valid result and
// exits 0.
func TestABootFailureStillWritesAResultAndExitsZero(t *testing.T) {
	sandboxtest.RequireDocker(t)
	bin := sandboxtest.HelperBinary(t)
	srv := &scriptedModel{t: t}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	path, dir := invoicesRequest(t, "broken.feature-complete.yml", nil)
	cmd := exec.CommandContext(t.Context(), bin, "run", "--request", path)
	cmd.Env = runnerEnv(ts.URL)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("fc-runner run: %v\nstderr:\n%s", err, stderr.String())
	}

	res, events := checkOutput(t, stdout.Bytes(), dir)
	if res.Verdict != contract.VerdictNotRunnable || res.Reason != "boot_failed" || res.VerdictRule != "V1" {
		t.Errorf("verdict %s (%s) by %s, want not_runnable (boot_failed) by V1", res.Verdict, res.Reason, res.VerdictRule)
	}
	if !strings.Contains(stderr.String(), "setup[1]") {
		t.Errorf("stderr does not name the failed step:\n%s", stderr.String())
	}
	var bootFailed bool
	for _, e := range events {
		if sf, ok := e.Data.(*contract.StageFinished); ok && sf.Stage == contract.StageBoot {
			bootFailed = sf.Outcome == "failed"
		}
	}
	if !bootFailed {
		t.Error("no stage_finished event for a failed boot")
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.keys) == 0 {
		t.Error("no call reached the scripted model")
	}
	if len(srv.calls) != 1 || srv.calls[0] != "claude-haiku-5-5/classify_change" {
		t.Errorf("model calls %v, want one triage call on the triage model", srv.calls)
	}
	for _, k := range srv.keys {
		if k != "sk-ant-scripted" {
			t.Errorf("a call carried key %q", k)
		}
	}
	if res.Usage == nil || res.Usage.ModelCalls == nil || *res.Usage.ModelCalls != 1 {
		t.Errorf("usage %+v, want the one triage call counted", res.Usage)
	}
}

// invoicesRequest writes a request to run the invoices app from the named
// manifest, changed by edit when it is not nil, with one stated criterion,
// and copies the app in as the head.
func invoicesRequest(t *testing.T, manifestName string, edit func(*contract.Manifest)) (path, dir string) {
	t.Helper()
	manifest := sandboxtest.LoadManifest(t, manifestName)
	if edit != nil {
		edit(&manifest)
	}
	path, dir = request(t, func(r map[string]any) {
		raw, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		r["manifest"] = m
		delete(r, "feature_map_path")
		ws := r["workspace"].(map[string]any)
		delete(ws, "base_dir")
		r["model"] = map[string]any{"provider": "anthropic", "model": "claude-sonnet-5-5", "triage_model": "claude-haiku-5-5"}
		r["criteria"] = []map[string]any{{
			"id": "ac-1", "number": 1, "given": "invoices 1 and 2 exist", "when": "a client calls GET /invoices/total",
			"then": "the reply is 200 with the sum of both", "surface": "api", "risk": "medium", "source": "stated",
			"expected": map[string]string{"kind": "unsupported"},
			"route":    "GET /invoices/total", "quote": "Members can export their invoices as CSV",
		}}
	})
	copyDir(t, sandboxtest.InvoicesDir(t), filepath.Join(dir, "head"))
	return path, dir
}

// runnerEnv is the environment for a real fc-runner that calls the
// scripted model at url and pulls through the test's registry mirror.
func runnerEnv(url string) []string {
	return append(withoutModelEnv(os.Environ()),
		"ANTHROPIC_API_KEY=sk-ant-scripted",
		"ANTHROPIC_BASE_URL="+url,
		"FC_REGISTRY_MIRRORS="+os.Getenv("FC_TEST_REGISTRY_MIRROR"),
		"FC_REGISTRY_CA="+os.Getenv("FC_TEST_REGISTRY_CA"),
	)
}

// slowCompose runs the invoices app beside a service that ignores SIGTERM,
// as a shell's sleep does as PID 1, so compose down waits its full stop
// timeout for it: the sandbox then takes some seconds to remove.
const slowCompose = `services:
  app:
    build: .
  slow:
    build:
      context: .
      dockerfile: Dockerfile.slow
`

const slowDockerfile = `FROM golang:1.26-alpine
USER 65532:65532
CMD ["sleep", "3600"]
`

// A real fc-runner stopped with SIGTERM part way through booting the
// invoices app, once its networks exist and its services are running,
// removes its sandbox before it exits: no network or container of its
// project is left for a later boot to reap. The app never answers its
// health check, so the boot is still waiting on it when the signal comes,
// and one service is slow to stop, so the removal takes some seconds.
func TestAStoppedRunRemovesItsSandboxBeforeItExits(t *testing.T) {
	sandboxtest.RequireDocker(t)
	bin := sandboxtest.HelperBinary(t)
	ts := httptest.NewServer(&scriptedModel{t: t})
	t.Cleanup(ts.Close)
	path, dir := invoicesRequest(t, "broken.feature-complete.yml", func(m *contract.Manifest) {
		m.App.Build = "docker compose -f compose.slow.yml build"
		m.App.Start = "docker compose -f compose.slow.yml up -d"
		m.App.Health = "http://app:8080/never-healthy"
		m.App.BootTimeout = ""
		m.Setup = nil
	})
	for name, body := range map[string]string{"compose.slow.yml": slowCompose, "Dockerfile.slow": slowDockerfile} {
		if err := os.WriteFile(filepath.Join(dir, "head", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.CommandContext(t.Context(), bin, "run", "--request", path)
	cmd.Env = runnerEnv(ts.URL)
	stderr := &sandboxtest.LockedBuffer{}
	cmd.Stdout, cmd.Stderr = io.Discard, stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	project := waitOnRunner(t, done, stderr, func() (string, bool) {
		m := regexp.MustCompile(`booting sandbox (fc-[0-9a-f]+)`).FindStringSubmatch(stderr.String())
		if m == nil {
			return "", false
		}
		return m[1], true
	})
	t.Cleanup(func() { removeProject(t, project) })
	waitOnRunner(t, done, stderr, func() (string, bool) {
		out, err := sandboxtest.Docker(t, "ps", "-q", "--filter", "status=running",
			"--filter", "label=com.docker.compose.project="+project)
		return "", err == nil && len(strings.Fields(out)) == 2
	})

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		// A stopped run has no result, so the runner reports a failure.
		if code := cmd.ProcessState.ExitCode(); code != 3 {
			t.Errorf("fc-runner exited %d (%v), want 3", code, err)
		}
	case <-time.After(2 * time.Minute): // fcx's grace before it kills the runner
		t.Fatalf("fc-runner did not exit within two minutes of SIGTERM\nstderr:\n%s", stderr.String())
	}
	if left := leftovers(t, project); len(left) > 0 {
		t.Errorf("fc-runner exited and left %s behind\nstderr:\n%s", strings.Join(left, ", "), stderr.String())
	}
}

// waitOnRunner polls check until it reports true, failing the test if the
// runner exits first or a few minutes pass.
func waitOnRunner(t *testing.T, done <-chan error, stderr *sandboxtest.LockedBuffer, check func() (string, bool)) string {
	t.Helper()
	deadline := time.After(5 * time.Minute)
	for {
		if v, ok := check(); ok {
			return v
		}
		select {
		case err := <-done:
			t.Fatalf("fc-runner exited early: %v\nstderr:\n%s", err, stderr.String())
		case <-deadline:
			t.Fatalf("timed out waiting on fc-runner\nstderr:\n%s", stderr.String())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// leftovers lists the networks and containers of a sandbox project: those
// it labels, those compose labels and its BuildKit builder.
func leftovers(t *testing.T, project string) []string {
	t.Helper()
	var all []string
	for _, args := range [][]string{
		{"network", "ls", "--filter", "label=dev.feature-complete.sandbox=" + project, "--format", "network {{.Name}}"},
		{"ps", "-a", "--filter", "label=dev.feature-complete.sandbox=" + project, "--format", "container {{.Names}}"},
		{"ps", "-a", "--filter", "label=com.docker.compose.project=" + project, "--format", "container {{.Names}}"},
		{"ps", "-a", "--filter", "name=buildx_buildkit_" + project + "0", "--format", "container {{.Names}}"},
	} {
		out, err := sandboxtest.Docker(t, args...)
		if err != nil {
			t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, out)
		}
		for _, l := range strings.Split(out, "\n") {
			if l != "" && !slices.Contains(all, l) {
				all = append(all, l)
			}
		}
	}
	return all
}

// removeProject removes whatever of this test's own sandbox is left.
func removeProject(t *testing.T, project string) {
	t.Helper()
	for _, l := range leftovers(t, project) {
		kind, name, _ := strings.Cut(l, " ")
		if kind == "container" {
			_, _ = sandboxtest.Docker(t, "rm", "-f", "-v", name)
		}
	}
	vols, _ := sandboxtest.Docker(t, "volume", "ls", "-q", "--filter", "label=com.docker.compose.project="+project)
	for _, v := range append(strings.Fields(vols), "buildx_buildkit_"+project+"0_state") {
		_, _ = sandboxtest.Docker(t, "volume", "rm", "-f", v)
	}
	for _, label := range []string{"dev.feature-complete.sandbox", "com.docker.compose.project"} {
		imgs, _ := sandboxtest.Docker(t, "images", "-q", "--filter", "label="+label+"="+project)
		for _, i := range strings.Fields(imgs) {
			_, _ = sandboxtest.Docker(t, "image", "rm", "-f", i)
		}
	}
	for _, l := range leftovers(t, project) {
		if kind, name, _ := strings.Cut(l, " "); kind == "network" {
			_, _ = sandboxtest.Docker(t, "network", "rm", name)
		}
	}
}

// withoutModelEnv drops any real model credential from the test's own
// environment, so the runner can only reach the scripted server.
func withoutModelEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "ANTHROPIC_") {
			out = append(out, kv)
		}
	}
	return out
}
