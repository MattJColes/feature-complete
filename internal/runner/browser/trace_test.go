package browser_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

func writeTrace(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "trace.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return p
}

func TestTraceActionsCountsBeforeEvents(t *testing.T) {
	events := strings.Join([]string{
		`{"type": "context-options", "options": {"serviceWorkers": "block"}}`,
		`{"type": "before", "method": "goto"}`,
		`{"type": "after"}`,
		`not json`,
		`{"type": "before", "method": "click"}`,
		`{"type": "before", "method": "fill"}`,
	}, "\n")
	p := writeTrace(t, map[string]string{"trace.trace": events, "trace.network": `{"type": "before"}`})
	n, err := browser.TraceActions(p)
	if err != nil || n != 3 {
		t.Errorf("TraceActions = %d, %v; want 3", n, err)
	}
	if _, err := browser.TraceActions(writeTrace(t, map[string]string{"other": "x"})); err == nil {
		t.Error("a zip with no trace.trace is an error")
	}
	if _, err := browser.TraceActions(filepath.Join(t.TempDir(), "missing.zip")); err == nil {
		t.Error("a missing trace is an error")
	}
}
