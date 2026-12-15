package browser_test

import (
	"archive/zip"
	"maps"
	"os"
	"path/filepath"
	"slices"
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
	names := slices.Sorted(maps.Keys(files)) // a fixed order, so a test can put a decoy first
	for _, name := range names {
		body := files[name]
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

func TestTracePageErrorsListsUncaughtErrors(t *testing.T) {
	// The shape a real trace records, seen with Playwright 1.6x.
	events := strings.Join([]string{
		`{"type":"before","callId":"c1","method":"evaluateExpression"}`,
		`{"type":"console","messageType":"error","text":"a console error is not uncaught"}`,
		`{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"error":{"message":"boom","name":"Error"}}}}`,
		`{"type":"event","class":"BrowserContext","method":"page","params":{}}`,
		`{"type":"before","class":"BrowserContext","method":"pageError","params":{"error":{"value":"not an event"}}}`,
		`{"type":"event","class":"Worker","method":"pageError","params":{"error":{"value":"not the context"}}}`,
		`{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"value":"thrown string"}}}`,
	}, "\n")
	got, err := browser.TracePageErrors(writeTrace(t, map[string]string{"trace.trace": events}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "Error: boom|thrown string" {
		t.Errorf("TracePageErrors = %q", got)
	}
	none, err := browser.TracePageErrors(writeTrace(t, map[string]string{"trace.trace": `{"type":"before"}`}))
	if err != nil || len(none) != 0 {
		t.Errorf("a clean trace gave %q, %v", none, err)
	}
	if _, err := browser.TracePageErrors(writeTrace(t, map[string]string{"other": "x"})); err == nil {
		t.Error("a zip with no trace.trace is an error")
	}
}
