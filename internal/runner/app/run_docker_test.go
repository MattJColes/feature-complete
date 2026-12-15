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
	"strings"
	"sync"
	"testing"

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

	manifest := sandboxtest.LoadManifest(t, "broken.feature-complete.yml")
	path, dir := request(t, func(r map[string]any) {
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
			"route": "GET /invoices/total", "quote": "Members can export their invoices as CSV",
		}}
	})
	copyDir(t, sandboxtest.InvoicesDir(t), filepath.Join(dir, "head"))

	cmd := exec.CommandContext(t.Context(), bin, "run", "--request", path)
	cmd.Env = append(withoutModelEnv(os.Environ()),
		"ANTHROPIC_API_KEY=sk-ant-scripted",
		"ANTHROPIC_BASE_URL="+ts.URL,
		"FC_REGISTRY_MIRRORS="+os.Getenv("FC_TEST_REGISTRY_MIRROR"),
		"FC_REGISTRY_CA="+os.Getenv("FC_TEST_REGISTRY_CA"),
	)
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
