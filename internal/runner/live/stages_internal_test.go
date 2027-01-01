package live

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

func newEvidenceWriter(t *testing.T) *capture.Writer {
	t.Helper()
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/0123456789ab/"+strings.Repeat("a", 40)+"/0123456789ab", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

// The app client must time each request out, so a hung app cannot hold a
// tool call open forever.
func TestAppClientTimesOut(t *testing.T) {
	c := appClient(&sandbox.Sandbox{})
	if c.Timeout != 30*time.Second {
		t.Errorf("the app client's timeout is %v, want 30s", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil || tr.DialContext == nil {
		t.Errorf("the app client must dial directly on the run network, got %#v", c.Transport)
	}
}

// TestAFailedAttemptRecordsItsOwnCalls: an attempt that fails still had its
// outside calls. They are flushed as that attempt's evidence, so they do not
// leak into the next attempt's item and the run does not end without them.
func TestAFailedAttemptRecordsItsOwnCalls(t *testing.T) {
	dir := t.TempDir()
	st := New(Options{Request: contract.Request{Workspace: contract.Workspace{Dir: dir}}})
	log := &fakeLog{scope: "ac-1/a1"}
	w := newEvidenceWriter(t)
	o := &outside{log: log, w: w}
	s := &session{st: st, sb: &sandbox.Sandbox{}, out: o}
	log.call("api.payments.test", 200, deps.AnsweredFake, `{"ok": true}`)
	// The feature map is missing, so the attempt fails before the agent runs.
	st.o.Request.FeatureMapPath = "featuremap.md"
	_, err := s.Attempt(t.Context(), nil, contract.Criterion{ID: "ac-1"}, 1, "", budget.Limit{})
	if err == nil || !strings.Contains(err.Error(), "featuremap.md") {
		t.Fatalf("attempt error %v, want it to name the missing file", err)
	}
	found := false
	for _, it := range w.Index().Items {
		if it.Path == "ac-1/a1/outside-calls.json" {
			found = true
			if it.CriterionID != "ac-1" || it.Attempt != 1 || it.Stage != contract.StageExercise {
				t.Errorf("the attempt's outside-calls item: %+v", it)
			}
		}
	}
	if !found {
		t.Errorf("the failed attempt's calls were not recorded: %+v", w.Index().Items)
	}
	if err := o.begin(t.Context(), "ac-1/a2"); err != nil {
		t.Fatal(err)
	}
	item, ferr := o.flush(t.Context(), "ac-1/a2", contract.StageExercise, "ac-1", 2)
	if ferr != nil || item != nil {
		t.Fatalf("the failed attempt's calls leaked into the next one: %+v, %v", item, ferr)
	}
}

// TestAFailedTestAuditRecordsItsOwnCalls: the audit's outside calls are
// flushed even when the audit fails, so the next stretch does not inherit
// them and the run does not end without them.
func TestAFailedTestAuditRecordsItsOwnCalls(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pr.diff"), []byte("diff --git a/x b/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := contract.Request{
		Workspace: contract.Workspace{Dir: dir},
		Change:    contract.Change{DiffPath: "pr.diff"},
		Manifest:  contract.Manifest{Tests: &contract.TestsConfig{Command: "go test ./..."}},
	}
	log := &fakeLog{scope: "test_audit"}
	w := newEvidenceWriter(t)
	o := &outside{log: log, w: w}
	s := &session{st: New(Options{Request: req}), sb: &sandbox.Sandbox{}, out: o}
	log.call("api.payments.test", 200, deps.AnsweredFake, `{"ok": true}`)
	// The zero sandbox has no tests plan, so the audit fails at its first step.
	if _, err := s.Tests(t.Context(), nil); err == nil {
		t.Fatal("the audit on a zero sandbox should fail")
	}
	found := false
	for _, it := range w.Index().Items {
		if it.Path == "test_audit/outside-calls.json" {
			found = true
			if it.Stage != contract.StageTestAudit || it.CriterionID != "" || it.Attempt != 0 {
				t.Errorf("the audit's outside-calls item: %+v", it)
			}
		}
	}
	if !found {
		t.Errorf("the failed audit's calls were not recorded: %+v", w.Index().Items)
	}
	if err := o.begin(t.Context(), "test_audit_next"); err != nil {
		t.Fatal(err)
	}
	item, ferr := o.flush(t.Context(), "test_audit_next", contract.StageTestAudit, "", 0)
	if ferr != nil || item != nil {
		t.Fatalf("the failed audit's calls leaked into the next stretch: %+v, %v", item, ferr)
	}
}
