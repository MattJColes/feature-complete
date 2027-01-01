package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
)

// fakeLog is a gateway's call log held in memory.
type fakeLog struct {
	scope  string
	scopes []string
	calls  []deps.Call
}

func (f *fakeLog) Scope(_ context.Context, scope string) (int, error) {
	f.scope = scope
	f.scopes = append(f.scopes, scope)
	return len(f.calls), nil
}

func (f *fakeLog) Calls(_ context.Context, since int) ([]deps.Call, int, error) {
	if since > len(f.calls) {
		since = len(f.calls)
	}
	return append([]deps.Call(nil), f.calls[since:]...), len(f.calls), nil
}

func (f *fakeLog) call(host string, status int, by, body string) {
	f.calls = append(f.calls, deps.Call{Index: len(f.calls), Scope: f.scope, Scheme: "https", Host: host, Method: "POST",
		Path: "/v1/charges", Status: status, AnsweredBy: by, Response: deps.Message{Body: body}})
}

// TestOutsideCallsBecomeNetworkEvidence: each stretch of the run that made
// outside calls gets one network item from the tool, redacted on write,
// holding only the calls since the last one, and counting no request to
// the sandbox app.
func TestOutsideCallsBecomeNetworkEvidence(t *testing.T) {
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/0123456789ab/"+strings.Repeat("a", 40)+"/0123456789ab", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	w.AddSecrets("fc-fake-alice-4b7e")
	log := &fakeLog{scope: "boot"}
	o := &outside{log: log, w: w}

	log.call("api.payments.test", 502, deps.AnsweredRefused, `{"host": "api.payments.test"}`)
	boot, err := o.flush(t.Context(), "boot", contract.StageBoot, "", 0)
	if err != nil || boot == nil {
		t.Fatalf("flush boot: %v, %v", boot, err)
	}
	if err := o.begin(t.Context(), "ac-1/a1"); err != nil {
		t.Fatal(err)
	}
	none, err := o.flush(t.Context(), "ac-1/a1", contract.StageExercise, "ac-1", 1)
	if err != nil || none != nil {
		t.Fatalf("an attempt with no calls gave %v, %v", none, err)
	}
	log.call("api.payments.test", 200, deps.AnsweredFake, `{"echo": "fc-fake-alice-4b7e"}`)
	item, err := o.flush(t.Context(), "ac-1/a1", contract.StageExercise, "ac-1", 1)
	if err != nil || item == nil {
		t.Fatalf("flush attempt: %v, %v", item, err)
	}
	if item.Kind != contract.EvidenceNetwork || item.Subkind != deps.EvidenceSubkind || item.Source != "tool" ||
		item.CriterionID != "ac-1" || item.Attempt != 1 || item.Stage != contract.StageExercise ||
		item.RequestsCompleted == nil || *item.RequestsCompleted != 0 || item.Path != "ac-1/a1/outside-calls.json" ||
		item.Redaction != contract.RedactionApplied {
		t.Errorf("item %+v", item)
	}
	_, data, err := w.Read(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got deps.Log
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("the item is not a call log: %v\n%s", err, data)
	}
	if got.Scope != "ac-1/a1" || len(got.Calls) != 1 || got.Calls[0].Status != 200 {
		t.Errorf("log %+v, want only the attempt's call", got)
	}
	if strings.Contains(string(data), "fc-fake-alice-4b7e") {
		t.Errorf("a known secret survived in the evidence:\n%s", data)
	}
	if log.scopes[0] != "ac-1/a1" {
		t.Errorf("scopes %v", log.scopes)
	}
	if boot.Stage != contract.StageBoot || boot.CriterionID != "" || boot.Path != "boot/outside-calls.json" {
		t.Errorf("boot item %+v", boot)
	}
}

// A flush writes its item but leaves the commit to the step that encloses
// it, which records the item with the rest of its evidence. A crash between
// flush and that record leaves the file unindexed, so the resumed writer
// reclaims it and the rerun writes the same path again; the step then
// commits the item, once.
func TestAFlushCrashedBeforeTheStepRecordsCanRunAgain(t *testing.T) {
	dir := t.TempDir()
	key := "fc/1/local/0123456789ab/" + strings.Repeat("a", 40) + "/0123456789ab"
	w, err := capture.NewWriter(dir, key, nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	log := &fakeLog{scope: "boot"}
	log.call("api.payments.test", 502, deps.AnsweredRefused, `{"host": "api.payments.test"}`)
	o := &outside{log: log, w: w}
	item, err := o.flush(t.Context(), "boot", contract.StageBoot, "", 0)
	if err != nil || item == nil {
		t.Fatalf("flush: %+v, %v", item, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, capture.JournalFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("flush committed its item before the step recorded: %v", err)
	}
	// The process dies here: the enclosing step never records.

	// The resumed writer sees the file the dead process left, unindexed.
	r, err := capture.NewWriter(dir, key, nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	again, err := (&outside{log: log, w: r}).flush(t.Context(), "boot", contract.StageBoot, "", 0)
	if err != nil || again == nil {
		t.Fatalf("the rerun of the step could not write the same path: %+v, %v", again, err)
	}
	// The step records: it commits the item, and only it.
	if err := r.Commit([]contract.EvidenceItem{*again}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, capture.JournalFile))
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(raw, []byte("\n")); n != 1 {
		t.Errorf("the journal holds %d lines, want 1:\n%s", n, raw)
	}
}

// TestNoGatewayRecordsNothing: a session without a gateway, such as one in
// a test, records no outside calls and does not fail.
func TestNoGatewayRecordsNothing(t *testing.T) {
	var o *outside
	if err := o.begin(t.Context(), "sweep"); err != nil {
		t.Fatal(err)
	}
	if item, err := o.flush(t.Context(), "sweep", contract.StageSweep, "", 0); item != nil || err != nil {
		t.Errorf("flush = %v, %v", item, err)
	}
}
