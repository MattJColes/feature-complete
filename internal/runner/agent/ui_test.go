package agent_test

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/stages/verdict"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// fakeRecorder stands in for a browser attempt: its photo, its address and
// the files Close leaves, a trace of one action and a HAR of one request.
type fakeRecorder struct {
	png     []byte
	shotErr error
	rec     browser.Recording
	closed  int
}

func (f *fakeRecorder) Screenshot(context.Context) ([]byte, error) { return f.png, f.shotErr }
func (f *fakeRecorder) URL() string                                { return "http://app.test/invoices/7" }
func (f *fakeRecorder) Close(context.Context) (browser.Recording, error) {
	f.closed++
	return f.rec, nil
}

var _ agent.Recorder = (*fakeRecorder)(nil)

func writeZip(t *testing.T, file, name, body string) {
	t.Helper()
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// newFinish is a ui attempt about to finish: an env whose writer has caps,
// and a recorder whose trace holds one action and whose HAR one request.
func newFinish(t *testing.T, caps capture.Caps) (*tools.Env, *capture.Writer, string, *fakeRecorder) {
	t.Helper()
	const base = "http://app.test"
	lock, err := browser.NewLock(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	evidence := t.TempDir()
	w, err := capture.NewWriter(evidence, "fc/1/local/repo/abc/def", nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	env := &tools.Env{
		Criterion: contract.Criterion{
			ID: "ac-1", Number: 1, Surface: contract.SurfaceUI, Risk: "high", Source: "stated", Role: "member",
			Given: "a member signed in", When: "they void invoice 7", Then: "it shows as void",
		},
		Attempt: 1, BaseURL: base, Lock: lock, Evidence: w,
	}
	raw := t.TempDir()
	rec := browser.Recording{
		Video: filepath.Join(raw, browser.VideoFile),
		Trace: filepath.Join(raw, browser.TraceFile),
		HAR:   filepath.Join(raw, browser.HARFile),
	}
	if err := os.WriteFile(rec.Video, []byte("webm"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeZip(t, rec.Trace, "trace.trace", `{"type":"before","callId":"call@1"}`+"\n")
	writeZip(t, rec.HAR, "hello.har", `{"log":{"entries":[{"request":{"method":"GET","url":"http://app.test/invoices/7"},"response":{"status":200}}]}}`)
	return env, w, evidence, &fakeRecorder{png: []byte("\x89PNG photo after the last action"), rec: rec}
}

func kinds(items []contract.EvidenceItem) string {
	var ks []string
	for _, it := range items {
		ks = append(ks, string(it.Kind))
	}
	return strings.Join(ks, " ")
}

func TestADroppedFinalPhotoIsListedAndTheAttemptCarriesOn(t *testing.T) {
	caps := capture.DefaultCaps()
	caps.Photo = 8 // bytes: the photo is over it
	env, w, _, rec := newFinish(t, caps)

	items, noVideo, err := agent.Finish(t.Context(), env, rec, agent.UI{}, 1)
	if err != nil {
		t.Fatalf("a photo over its cap is dropped, and the attempt carries on: %v", err)
	}
	if rec.closed != 1 {
		t.Errorf("the recording is stopped once, closed %d times", rec.closed)
	}
	if !noVideo {
		t.Error("with no ffmpeg the attempt has no video")
	}
	if got := kinds(items); got != "trace network" {
		t.Errorf("the trace and HAR are still recorded, got %q", got)
	}
	idx := w.Index()
	if !slices.ContainsFunc(idx.Dropped, func(d contract.DroppedEvidence) bool { return d.Path == "ac-1/a1/final-photo.png" }) {
		t.Errorf("the photo is listed as dropped: %+v", idx.Dropped)
	}
	warning, ok := verdict.DroppedWarning(idx.Dropped)
	if !ok || warning.Code != "evidence_dropped" || !strings.Contains(warning.Message, "ac-1/a1/final-photo.png") {
		t.Errorf("the drop is surfaced as an evidence_dropped warning naming the photo: %+v", warning)
	}
}

func TestAFinalPhotoThatCannotBeTakenEndsTheAttemptAndStopsRecording(t *testing.T) {
	env, _, _, rec := newFinish(t, capture.DefaultCaps())
	rec.shotErr = errors.New("target closed")

	_, _, err := agent.Finish(t.Context(), env, rec, agent.UI{}, 1)
	if err == nil || !strings.Contains(err.Error(), "target closed") {
		t.Errorf("a failed screenshot is an error, got %v", err)
	}
	if rec.closed != 1 {
		t.Errorf("the recording is still stopped, closed %d times", rec.closed)
	}
}

func TestAFinalPhotoThatCannotBeWrittenEndsTheAttemptAndStopsRecording(t *testing.T) {
	env, _, evidence, rec := newFinish(t, capture.DefaultCaps())
	// A folder where the photo goes: the write fails, and it is no drop.
	if err := os.MkdirAll(filepath.Join(evidence, "ac-1", "a1", "final-photo.png"), 0o750); err != nil {
		t.Fatal(err)
	}

	_, _, err := agent.Finish(t.Context(), env, rec, agent.UI{}, 1)
	if err == nil || errors.Is(err, capture.ErrDropped) || !strings.Contains(err.Error(), "final-photo.png") {
		t.Errorf("a write that fails for any reason but its cap is an error, got %v", err)
	}
	if rec.closed != 1 {
		t.Errorf("the recording is still stopped, closed %d times", rec.closed)
	}
}

func TestAFinishedAttemptRecordsItsPhotoTraceAndHAR(t *testing.T) {
	env, _, _, rec := newFinish(t, capture.DefaultCaps())

	items, _, err := agent.Finish(t.Context(), env, rec, agent.UI{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(items); got != "photo trace network" {
		t.Errorf("items = %q", got)
	}
	if rec.closed != 1 {
		t.Errorf("the recording is stopped once, closed %d times", rec.closed)
	}
}
