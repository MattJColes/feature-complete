package capture

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func recordingMeta() Meta {
	actions := 3
	duration := int64(2560)
	return Meta{
		Stage: contract.StageExercise, CriterionID: "ac-1", Attempt: 1,
		Source: SourceTool, Tool: "browser.video", Alt: "Exporting invoices for March",
		Viewport: &contract.Viewport{Name: "desktop", Width: 1280, Height: 720},
		Actions:  &actions, DurationMS: &duration,
	}
}

func TestAddRecordingIndexesAVideoAndItsPreview(t *testing.T) {
	ff := requireFFmpeg(t)
	w, dir := newTestWriter(t, DefaultCaps())
	rec, err := AddRecording(t.Context(), w, ff, fixture(t), "ac-1/a1", recordingMeta())
	if err != nil {
		t.Fatal(err)
	}
	v := rec.Video
	if v.Kind != contract.EvidenceVideo || v.MediaType != "video/mp4" || v.Path != "ac-1/a1/video.mp4" ||
		v.Actions == nil || *v.Actions != 3 || v.Redaction != contract.RedactionNotNeeded {
		t.Fatalf("video item %+v", v)
	}
	if got := probe(t, filepath.Join(dir, "ac-1", "a1", "video.mp4"), "stream=codec_name"); got != "codec_name=h264" {
		t.Fatalf("video.mp4: ffprobe says %q", got)
	}
	p := rec.Preview
	if p == nil {
		t.Fatal("no preview")
	}
	if p.Kind != contract.EvidencePreview || p.MediaType != "image/gif" || p.Path != "ac-1/a1/preview.gif" ||
		p.PreviewOf != v.ID || p.Alt != "Preview of: Exporting invoices for March" || p.Actions != nil {
		t.Fatalf("preview item %+v", p)
	}
	for _, it := range []contract.EvidenceItem{v, *p} {
		if got := sha(t, filepath.Join(dir, filepath.FromSlash(it.Path))); got != it.SHA256 {
			t.Errorf("%s: hash %s, index says %s", it.Path, got, it.SHA256)
		}
	}
	if err := w.WriteIndex(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, IndexFile))
	if err != nil {
		t.Fatal(err)
	}
	validateIndex(t, raw)
}

func TestAddRecordingWithoutFFmpegRecordsNothing(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	_, err := AddRecording(t.Context(), w, FFmpeg{}, filepath.Join(t.TempDir(), "video.webm"), "ac-1/a1", recordingMeta())
	if !errors.Is(err, ErrNoFFmpeg) {
		t.Fatalf("err = %v, want ErrNoFFmpeg", err)
	}
	if idx := w.Index(); len(idx.Items) != 0 || len(idx.Dropped) != 0 {
		t.Errorf("index %+v, want nothing recorded", idx)
	}
}

func TestAddRecordingDropsAPreviewOverTheCapAndKeepsTheVideo(t *testing.T) {
	ff := requireFFmpeg(t)
	caps := DefaultCaps()
	caps.Preview = 1024
	w, dir := newTestWriter(t, caps)
	rec, err := AddRecording(t.Context(), w, ff, fixture(t), "ac-1/a1", recordingMeta())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Preview != nil {
		t.Fatalf("preview kept: %+v", rec.Preview)
	}
	if rec.Video.Path != "ac-1/a1/video.mp4" {
		t.Fatalf("video %+v", rec.Video)
	}
	idx := w.Index()
	if len(idx.Items) != 1 || len(idx.Dropped) != 1 {
		t.Fatalf("index %+v", idx)
	}
	d := idx.Dropped[0]
	if d.Path != "ac-1/a1/preview.webp" || d.Cap != 1024 || d.Size <= 1024 {
		t.Fatalf("dropped %+v", d)
	}
	for _, name := range []string{"preview.gif", "preview.webp"} {
		if _, err := os.Stat(filepath.Join(dir, "ac-1", "a1", name)); !os.IsNotExist(err) {
			t.Errorf("%s left on disk", name)
		}
	}
}

func TestAddRecordingDropsAVideoOverTheCap(t *testing.T) {
	ff := requireFFmpeg(t)
	caps := DefaultCaps()
	caps.Video = 1024
	w, dir := newTestWriter(t, caps)
	_, err := AddRecording(t.Context(), w, ff, fixture(t), "ac-1/a1", recordingMeta())
	if !errors.Is(err, ErrDropped) {
		t.Fatalf("error %v, want ErrDropped", err)
	}
	idx := w.Index()
	if len(idx.Items) != 0 || len(idx.Dropped) != 1 || idx.Dropped[0].Path != "ac-1/a1/video.mp4" {
		t.Fatalf("index %+v", idx)
	}
	if removed, err := w.RemoveUnindexed(); err != nil || len(removed) != 0 {
		t.Fatalf("left behind %v (%v)", removed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ac-1", "a1", "video.mp4")); !os.IsNotExist(err) {
		t.Error("the dropped video is still on disk")
	}
}

// ffmpeg writes outside the evidence folder and the result is copied in, so
// a symlink planted where the video goes cannot redirect the write.
func TestAddRecordingRefusesAPlantedSymlink(t *testing.T) {
	ff := requireFFmpeg(t)
	w, dir := newTestWriter(t, DefaultCaps())
	outside := filepath.Join(t.TempDir(), "victim.mp4")
	if err := os.MkdirAll(filepath.Join(dir, "ac-1", "a1"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "ac-1", "a1", "video.mp4")); err != nil {
		t.Fatal(err)
	}
	if _, err := AddRecording(t.Context(), w, ff, fixture(t), "ac-1/a1", recordingMeta()); err == nil {
		t.Fatal("AddRecording wrote through a symlink")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Error("a file was written outside the evidence folder")
	}
}
