package capture

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

const (
	testRunKey   = "fc/1/github/github.com/acme/shop/42/0123456789abcdef0123456789abcdef01234567"
	testPassword = "fc-fake-admin-7c1e"   //nolint:gosec // a fake test password
	awsKey       = "AKIAIOSFODNN7EXAMPLE" //nolint:gosec // AWS documentation example key
)

func newTestWriter(t *testing.T, caps Caps) (*Writer, string) {
	t.Helper()
	dir := t.TempDir()
	w, err := NewWriter(dir, testRunKey, []string{testPassword}, caps)
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return fixed }
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	return w, dir
}

func logMeta() Meta {
	return Meta{
		Kind: contract.EvidenceLog, Subkind: "transcript", MediaType: "text/plain",
		Stage: contract.StageExercise, CriterionID: "ac-1", Attempt: 1,
		Source: SourceTool, Tool: "shell", Alt: "Shell transcript for ac-1",
	}
}

func sha(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestWriteRedactsHashesAndIndexes(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	body := "login with " + testPassword + "\nkey " + awsKey + "\nexit 0\n"
	item, err := w.Write(t.Context(), "ac-1/a1/shell.txt", []byte(body), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "ac-1/a1/shell.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte(testPassword)) || bytes.Contains(got, []byte(awsKey)) {
		t.Fatalf("the stored file still holds a secret:\n%s", got)
	}
	if item.ID != "ev-0001" || item.Redaction != contract.RedactionApplied || item.Source != "tool" {
		t.Errorf("item %+v", item)
	}
	if item.SHA256 != sha(t, filepath.Join(dir, item.Path)) || item.Size != int64(len(got)) {
		t.Errorf("hash or size do not match the file: %s %d", item.SHA256, item.Size)
	}
	second, err := w.Write(t.Context(), "ac-1/a1/note.txt", []byte("the form saved"), Meta{
		Kind: contract.EvidenceLog, Subkind: "note", MediaType: "text/plain", Stage: contract.StageExercise,
		CriterionID: "ac-1", Attempt: 1, Source: SourceModel, Alt: "Agent note",
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != "ev-0002" || second.Source != "model" {
		t.Errorf("second item %+v", second)
	}
}

func TestWriteOnce(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	if _, err := w.Write(t.Context(), "a.txt", []byte("one"), logMeta()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(t.Context(), "a.txt", []byte("two"), logMeta()); err == nil {
		t.Fatal("a second write to the same path succeeded")
	}
}

func TestWriteRefuses(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	bad := map[string]Meta{
		"../escape.txt":     logMeta(),
		"/etc/passwd":       logMeta(),
		"a/../../b.txt":     logMeta(),
		"evidence.json":     logMeta(),
		`a\b.txt`:           logMeta(),
		"no-alt.txt":        func() Meta { m := logMeta(); m.Alt = ""; return m }(),
		"bad-source.txt":    func() Meta { m := logMeta(); m.Source = "agent"; return m }(),
		"bad-criterion.txt": func() Meta { m := logMeta(); m.CriterionID = "1"; return m }(),
	}
	for rel, meta := range bad {
		if _, err := w.Write(t.Context(), rel, []byte("x"), meta); err == nil {
			t.Errorf("Write(%q) succeeded", rel)
		}
	}
}

// A symlink in the evidence folder, such as one a hostile page download
// planted, must not lead a write, an add or a removal outside it.
func TestSymlinksCannotLeaveTheFolder(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(t.Context(), "out/planted.txt", []byte("x"), logMeta()); err == nil {
		t.Error("Write followed a symlinked folder out of the evidence folder")
	}
	if _, err := os.Stat(filepath.Join(outside, "planted.txt")); err == nil {
		t.Error("a file was written outside the evidence folder")
	}
	if _, err := w.Add(t.Context(), "out/secret.txt", logMeta()); err == nil {
		t.Error("Add indexed a file outside the evidence folder")
	}
	if _, err := w.RemoveUnindexed(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(secret); err != nil {
		t.Errorf("RemoveUnindexed reached outside the evidence folder: %v", err)
	}
}

func TestCapsDropMediaAndCarryOn(t *testing.T) {
	caps := DefaultCaps()
	caps.Trace = 1000
	caps.Bundle = 3000
	w, dir := newTestWriter(t, caps)
	traceMeta := Meta{Kind: contract.EvidenceTrace, MediaType: "application/zip", Stage: contract.StageExercise,
		CriterionID: "ac-1", Attempt: 1, Source: SourceTool, Tool: "browser", Alt: "Playwright trace"}
	_, err := w.Write(t.Context(), "ac-1/a1/trace.zip", bytes.Repeat([]byte{1}, 2000), traceMeta)
	if !errors.Is(err, ErrDropped) {
		t.Fatalf("oversized trace: %v, want ErrDropped", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ac-1/a1/trace.zip")); !os.IsNotExist(err) {
		t.Error("the dropped trace is still on disk")
	}
	idx := w.Index()
	if len(idx.Items) != 0 || len(idx.Dropped) != 1 || idx.Dropped[0] != (contract.DroppedEvidence{Path: "ac-1/a1/trace.zip", Size: 2000, Cap: 1000}) {
		t.Fatalf("index %+v", idx)
	}
	// The bundle cap counts what was kept.
	if _, err := w.Write(t.Context(), "a.txt", bytes.Repeat([]byte("a"), 2000), logMeta()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(t.Context(), "b.txt", bytes.Repeat([]byte("b"), 2000), logMeta()); !errors.Is(err, ErrDropped) {
		t.Fatalf("over the bundle cap: %v, want ErrDropped", err)
	}
	if d := w.Index().Dropped; len(d) != 2 || d[1].Cap != 3000 {
		t.Fatalf("dropped %+v, want the bundle cap named", d)
	}
}

func TestDefaultCaps(t *testing.T) {
	const mb = 1 << 20
	want := Caps{Video: 50 * mb, Preview: 5 * mb, Photo: 5 * mb, Trace: 50 * mb, Network: 25 * mb, Log: 5 * mb, Other: 5 * mb, Bundle: 500 * mb}
	if got := DefaultCaps(); got != want {
		t.Fatalf("DefaultCaps() = %+v, want %+v", got, want)
	}
}

func makeZip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, b := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		_ = r.Close()
		out[f.Name] = b
	}
	return out
}

func TestASecretAddedLaterIsRedactedFromThenOn(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	const late = "s3eded-pw-4f1c"
	if _, err := w.Write(t.Context(), "ac-1/a1/before.txt", []byte("pw "+late), logMeta()); err != nil {
		t.Fatal(err)
	}
	w.AddSecrets(late, "")
	item, err := w.Write(t.Context(), "ac-1/a1/after.txt", []byte("pw "+late+" and "+testPassword), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, item.Path))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte(late)) || bytes.Contains(got, []byte(testPassword)) {
		t.Errorf("a secret survived: %s", got)
	}
	if !bytes.Contains(got, []byte("pw ")) || len(got) == 0 {
		t.Errorf("the empty secret must not blank the file: %q", got)
	}
}

// Redact is for text that leaves the runner without becoming a file, such
// as a tool result the model reads. It knows the same secrets as the files.
func TestRedactUsesTheRunsKnownSecrets(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	const late = "s3eded-pw-4f1c"
	w.AddSecrets(late)
	for name, tc := range map[string]struct{ in, want string }{
		"secret from the start": {"pw " + testPassword, "pw [REDACTED]"},
		"secret added later":    {"pw " + late + ".", "pw [REDACTED]."},
		"pattern rule":          {"key " + awsKey, "key [REDACTED]"},
		"nothing secret":        {"Export CSV", "Export CSV"},
	} {
		if got := w.Redact(tc.in); got != tc.want {
			t.Errorf("%s: Redact(%q) = %q, want %q", name, tc.in, got, tc.want)
		}
	}
}

func TestAddRedactsEveryTextEntryInAZip(t *testing.T) {
	for _, kind := range []contract.EvidenceKind{contract.EvidenceNetwork, contract.EvidenceTrace} {
		t.Run(string(kind), func(t *testing.T) {
			w, dir := newTestWriter(t, DefaultCaps())
			png := []byte("\x89PNG\r\n\x1a\n\x00\x00binary")
			path := filepath.Join(dir, "ac-1/a1/bundle.zip")
			makeZip(t, path, map[string][]byte{
				"har.har":       []byte(`{"log":{"entries":[{"request":{"postData":{"text":"password=` + testPassword + `"}}}]}}`),
				"abc123.html":   []byte("<p>key " + awsKey + "</p>"),
				"shot.png":      png,
				"trace.network": []byte(`{"authorization":"Bearer ` + testPassword + `"}`),
			})
			item, err := w.Add(t.Context(), "ac-1/a1/bundle.zip", Meta{
				Kind: kind, Subkind: "har", MediaType: "application/zip", Stage: contract.StageExercise,
				CriterionID: "ac-1", Attempt: 1, Source: SourceTool, Tool: "browser", Alt: "Network log",
			})
			if err != nil {
				t.Fatal(err)
			}
			files := readZip(t, path)
			for name, b := range files {
				if bytes.Contains(b, []byte(testPassword)) || bytes.Contains(b, []byte(awsKey)) {
					t.Errorf("%s still holds a secret: %s", name, b)
				}
			}
			if !bytes.Equal(files["shot.png"], png) {
				t.Error("a binary entry was changed")
			}
			if !json.Valid(files["har.har"]) {
				t.Errorf("the HAR is no longer JSON: %s", files["har.har"])
			}
			if item.Redaction != contract.RedactionApplied || item.SHA256 != sha(t, path) {
				t.Errorf("item %+v", item)
			}
		})
	}
}

func TestAddMarksABrokenZipAsFailedRedaction(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	path := filepath.Join(dir, "net.zip")
	if err := os.WriteFile(path, []byte("not a zip "+testPassword), 0o600); err != nil {
		t.Fatal(err)
	}
	item, err := w.Add(t.Context(), "net.zip", Meta{Kind: contract.EvidenceNetwork, Subkind: "har", MediaType: "application/zip",
		Stage: contract.StageExercise, Source: SourceTool, Alt: "Network log"})
	if err != nil {
		t.Fatal(err)
	}
	if item.Redaction != contract.RedactionFailed {
		t.Fatalf("redaction %q, want failed", item.Redaction)
	}
}

func TestMediaNeedsNoRedaction(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	item, err := w.Write(t.Context(), "ac-1/a1/photo.png", []byte("\x89PNG "+testPassword), Meta{
		Kind: contract.EvidencePhoto, MediaType: "image/png", Stage: contract.StageExercise, CriterionID: "ac-1",
		Attempt: 1, Source: SourceTool, Tool: "browser.screenshot", Alt: "The saved invoice",
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Redaction != contract.RedactionNotNeeded {
		t.Fatalf("redaction %q, want not_needed", item.Redaction)
	}
}

func TestAVisualPhotoKeepsItsVariantAndViewport(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	vp := &contract.Viewport{Name: "mobile", Width: 390, Height: 844}
	item, err := w.Write(t.Context(), "sweep/root/mobile-diff.png", []byte("\x89PNG diff"), Meta{
		Kind: contract.EvidencePhoto, Subkind: "visual_diff", MediaType: "image/png", Stage: contract.StageSweep,
		Source: SourceTool, Tool: "sweep", Alt: "What changed on GET /", Viewport: vp, Variant: "diff",
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Variant != "diff" || item.Viewport != vp {
		t.Errorf("item = %+v", item)
	}
	if err := w.WriteIndex(); err != nil {
		t.Errorf("the index with a diff photo must validate: %v", err)
	}
}

func TestIndexValidatesAndRemoveUnindexed(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	if _, err := w.Write(t.Context(), "ac-1/a1/shell.txt", []byte("ok"), logMeta()); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(dir, "ac-1/a1/partial.webm")
	if err := os.WriteFile(stray, []byte("half a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := w.RemoveUnindexed()
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != "ac-1/a1/partial.webm" {
		t.Fatalf("removed %v", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "ac-1/a1/shell.txt")); err != nil {
		t.Fatalf("an indexed file was removed: %v", err)
	}
	if err := w.WriteIndex(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, IndexFile))
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindEvidenceIndex, raw); err != nil {
		t.Fatalf("evidence.json does not validate: %v\n%s", err, raw)
	}
	if !strings.Contains(string(raw), `"run_key": "`+testRunKey+`"`) {
		t.Errorf("run key missing:\n%s", raw)
	}
	if removed, err := w.RemoveUnindexed(); err != nil || len(removed) != 0 {
		t.Fatalf("evidence.json was treated as unindexed: %v %v", removed, err)
	}
}

// Text that is not UTF-8 cannot be redacted with confidence, so it is
// marked failed and can never verify a criterion.
func TestWriteMarksNonUTF8TextAsFailedRedaction(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	it, err := w.Write(t.Context(), "ac-1/a1/binary.log", []byte{0xff, 0xfe, 'p', 'w'}, logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if it.Redaction != contract.RedactionFailed {
		t.Fatalf("redaction %q, want failed", it.Redaction)
	}
}

// Add refuses a symlink even when it points inside the folder: only files a
// tool wrote are evidence.
func TestAddRefusesASymlink(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	if err := os.WriteFile(filepath.Join(dir, "real.log"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.log", filepath.Join(dir, "link.log")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add(t.Context(), "link.log", logMeta()); err == nil {
		t.Fatal("Add indexed a symlink")
	}
}

// An index with nothing in it still has an items array, as the schema needs.
func TestAnEmptyIndexValidates(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	if err := w.WriteIndex(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, IndexFile))
	if err != nil {
		t.Fatal(err)
	}
	validateIndex(t, raw)
}

func validateIndex(t *testing.T, raw []byte) {
	t.Helper()
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindEvidenceIndex, raw); err != nil {
		t.Fatalf("evidence.json does not validate: %v\n%s", err, raw)
	}
}

// A HAR or trace a tool wrote outside the folder is redacted as it comes in.
func TestImportRedactsTextKinds(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	src := filepath.Join(t.TempDir(), "server.log")
	if err := os.WriteFile(src, []byte("login password="+testPassword+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	it, err := w.Import(t.Context(), "boot/server.log", src, logMeta())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "boot", "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	if it.Redaction != contract.RedactionApplied || strings.Contains(string(got), testPassword) {
		t.Fatalf("redaction %q, file %q", it.Redaction, got)
	}
	if it.SHA256 != sha(t, filepath.Join(dir, "boot", "server.log")) {
		t.Error("the hash is not of the redacted file")
	}
}

func TestReadReturnsTheRedactedFile(t *testing.T) {
	w, _ := newTestWriter(t, DefaultCaps())
	item, err := w.Write(t.Context(), "ac-1/a1/t.txt", []byte("password "+testPassword+"\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	got, data, err := w.Read(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != item.ID || got.Path != item.Path || strings.Contains(string(data), testPassword) {
		t.Errorf("Read = %+v %q", got, data)
	}
	if _, _, err := w.Read("ev-9999"); err == nil {
		t.Error("an unknown ID must be an error")
	}
}

// reopen is a writer on dir as a resumed process opens it.
func reopen(t *testing.T, dir string) *Writer {
	t.Helper()
	w, err := NewWriter(dir, testRunKey, []string{testPassword}, DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

func TestCommittedItemsSurviveAResume(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	kept, err := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("kept\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	lost, err := w.Write(t.Context(), "ac-1/a1/t02-c1-shell.txt", []byte("lost\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit([]contract.EvidenceItem{kept}); err != nil {
		t.Fatal(err)
	}
	if err := w.Commit([]contract.EvidenceItem{kept}); err != nil {
		t.Errorf("committing twice is a no-op: %v", err)
	}

	// The process dies here. Only the committed item comes back.
	r := reopen(t, dir)
	idx := r.Index()
	if len(idx.Items) != 1 || idx.Items[0].ID != kept.ID || idx.Items[0].SHA256 != kept.SHA256 {
		t.Fatalf("resumed index = %+v", idx.Items)
	}
	removed, err := r.RemoveUnindexed()
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != lost.Path {
		t.Errorf("removed %v, want only the uncommitted %s", removed, lost.Path)
	}
	next, err := r.Write(t.Context(), "ac-1/a2/t01-c1-shell.txt", []byte("next\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != "ev-0002" {
		t.Errorf("a resumed writer numbers on from its committed items, got %s", next.ID)
	}
}

// A crash mid-append can leave a partial line after the journal's last
// newline. A resumed writer cuts the journal back to its last complete
// line, keeps the committed item, and appends clean lines after it.
func TestATornLastJournalLineIsCutBack(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	kept, err := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("kept\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit([]contract.EvidenceItem{kept}); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(dir, JournalFile)
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	// A crash mid-append leaves the torn half of the next line.
	line, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journal, append(raw, line[:len(line)/2]...), 0o600); err != nil { //nolint:gosec // the test's own journal file
		t.Fatal(err)
	}

	r, err := NewWriter(dir, testRunKey, []string{testPassword}, DefaultCaps())
	if err != nil {
		t.Fatalf("a torn last line bricks resume: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if idx := r.Index(); len(idx.Items) != 1 || idx.Items[0].ID != kept.ID {
		t.Fatalf("resumed index = %+v, want the committed item", idx.Items)
	}
	// Later appends start clean: the next commit lands on its own line.
	next, err := r.Write(t.Context(), "ac-1/a1/t02-c1-shell.txt", []byte("next\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Commit([]contract.EvidenceItem{next}); err != nil {
		t.Fatal(err)
	}
	again, err := NewWriter(dir, testRunKey, []string{testPassword}, DefaultCaps())
	if err != nil {
		t.Fatalf("the appended line is corrupt: %v", err)
	}
	t.Cleanup(func() { _ = again.Close() })
	if idx := again.Index(); len(idx.Items) != 2 {
		t.Errorf("resumed index = %+v, want both items", idx.Items)
	}
}

// A corrupt complete line is not a torn append: it still fails resume.
func TestACorruptCompleteJournalLineStillFailsResume(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	item, err := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("kept\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit([]contract.EvidenceItem{item}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, JournalFile), []byte("{not json}\n{partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewWriter(dir, testRunKey, []string{testPassword}, DefaultCaps()); err == nil {
		t.Error("a corrupt complete journal line must fail resume")
	}
	raw, err := os.ReadFile(filepath.Join(dir, JournalFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "{not json}\n{partial" {
		t.Errorf("a refused journal was rewritten: %q", raw)
	}
}

func TestCommitAdoptsAReplayedItem(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	first, _ := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("one\n"), logMeta())
	second, _ := w.Write(t.Context(), "ac-1/a1/t02-c1-shell.txt", []byte("two\n"), logMeta())
	if err := w.Commit([]contract.EvidenceItem{first}); err != nil {
		t.Fatal(err)
	}

	// The step that wrote second was recorded, but the process died before
	// it was committed. On replay the step's recorded result brings it back.
	r := reopen(t, dir)
	if err := r.Commit([]contract.EvidenceItem{first, second}); err != nil {
		t.Fatal(err)
	}
	if _, data, err := r.Read(second.ID); err != nil || string(data) != "two\n" {
		t.Errorf("Read(%s) = %q, %v", second.ID, data, err)
	}
	if next, _ := r.Write(t.Context(), "ac-1/a1/t03-c1-shell.txt", []byte("three\n"), logMeta()); next.ID != "ev-0003" {
		t.Errorf("next ID = %s, want ev-0003", next.ID)
	}
	if again := reopen(t, dir); len(again.Index().Items) != 2 {
		t.Errorf("an adopted item is committed too: %+v", again.Index().Items)
	}
}

func TestCommitRefusesEvidenceThatDoesNotMatch(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	item, _ := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("one\n"), logMeta())

	changed := item
	changed.SHA256 = strings.Repeat("0", 64)
	if err := w.Commit([]contract.EvidenceItem{changed}); err == nil {
		t.Error("an item whose hash differs from the indexed one is an error")
	}
	missing := item
	missing.ID, missing.Path = "ev-0007", "ac-1/a1/gone.txt"
	if err := w.Commit([]contract.EvidenceItem{missing}); err == nil {
		t.Error("adopting an item whose file is gone is an error")
	}
	if err := w.Commit([]contract.EvidenceItem{item}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, item.Path), []byte("tampered\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewWriter(dir, testRunKey, nil, DefaultCaps()); err == nil {
		t.Error("a committed file that changed on disk is an error on resume")
	}
}

func TestWriteIndexEndsTheJournal(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	item, _ := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("one\n"), logMeta())
	if err := w.Commit([]contract.EvidenceItem{item}); err != nil {
		t.Fatal(err)
	}
	if removed, _ := w.RemoveUnindexed(); len(removed) != 0 {
		t.Errorf("the journal is not unindexed evidence: removed %v", removed)
	}
	if err := w.WriteIndex(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, JournalFile)); !os.IsNotExist(err) {
		t.Errorf("the journal must not ship with the evidence: %v", err)
	}
}

// A file whose redaction failed may still hold a secret, so it is removed
// from the evidence folder. The index keeps the item, marked failed, so the
// report shows what was lost and the item can never verify anything. A
// resumed writer keeps the item without a file to check.
func TestAFailedRedactionRemovesTheFile(t *testing.T) {
	zipMeta := Meta{Kind: contract.EvidenceNetwork, Subkind: "har", MediaType: "application/zip",
		Stage: contract.StageExercise, CriterionID: "ac-1", Attempt: 1, Source: SourceTool, Tool: "browser", Alt: "Network log"}
	broken := []byte("not a zip " + testPassword)
	binary := append([]byte{0xff, 0xfe}, "pw "+testPassword...)
	for name, record := range map[string]func(t *testing.T, w *Writer, dir, rel string) (contract.EvidenceItem, error){
		"write text that is not UTF-8": func(t *testing.T, w *Writer, _, rel string) (contract.EvidenceItem, error) {
			return w.Write(t.Context(), rel, binary, logMeta())
		},
		"import a broken zip": func(t *testing.T, w *Writer, _, rel string) (contract.EvidenceItem, error) {
			src := filepath.Join(t.TempDir(), "network.har.zip")
			if err := os.WriteFile(src, broken, 0o600); err != nil {
				t.Fatal(err)
			}
			return w.Import(t.Context(), rel, src, zipMeta)
		},
		"add a broken zip": func(t *testing.T, w *Writer, dir, rel string) (contract.EvidenceItem, error) {
			if err := os.MkdirAll(filepath.Join(dir, "ac-1", "a1"), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), broken, 0o600); err != nil {
				t.Fatal(err)
			}
			return w.Add(t.Context(), rel, zipMeta)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, dir := newTestWriter(t, DefaultCaps())
			const rel = "ac-1/a1/t01-c1-evidence"
			item, err := record(t, w, dir, rel)
			if err != nil {
				t.Fatal(err)
			}
			if item.Redaction != contract.RedactionFailed || item.Path != rel {
				t.Fatalf("item %+v, want redaction failed at %s", item, rel)
			}
			// No file is kept, so there is nothing to check a sum against,
			// and a hash of the unredacted bytes would let a reader confirm
			// a guess at a secret. The item carries the hash of no bytes.
			if empty := sha256.Sum256(nil); item.SHA256 != hex.EncodeToString(empty[:]) {
				t.Errorf("sha256 %s, want the hash of no bytes: a failed item must not hash what it captured", item.SHA256)
			}
			if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel))); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the unredacted file is still in the evidence folder: %v", err)
			}
			if idx := w.Index(); len(idx.Items) != 1 || idx.Items[0].ID != item.ID {
				t.Errorf("the index must keep the failed item: %+v", idx.Items)
			}
			if _, _, err := w.Read(item.ID); err == nil {
				t.Error("reading a removed file must be an error")
			}
			if err := w.Commit([]contract.EvidenceItem{item}); err != nil {
				t.Fatal(err)
			}
			if r := reopen(t, dir); len(r.Index().Items) != 1 || r.Index().Items[0].Redaction != contract.RedactionFailed {
				t.Errorf("a resumed writer lost the failed item: %+v", r.Index().Items)
			}
			if removed, err := w.RemoveUnindexed(); err != nil || len(removed) != 0 {
				t.Errorf("removed %v, %v", removed, err)
			}
		})
	}
}

// A drop names what was left out, so a caller can carry on and say so.
func TestADropNamesWhatWasLeftOut(t *testing.T) {
	caps := DefaultCaps()
	caps.Log = 10
	w, _ := newTestWriter(t, caps)
	_, err := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte(strings.Repeat("x", 20)), logMeta())
	var drop *DropError
	if !errors.As(err, &drop) || !errors.Is(err, ErrDropped) {
		t.Fatalf("err = %v, want a *DropError wrapping ErrDropped", err)
	}
	want := contract.DroppedEvidence{Path: "ac-1/a1/t01-c1-shell.txt", Size: 20, Cap: 10}
	if drop.Dropped != want {
		t.Errorf("dropped %+v, want %+v", drop.Dropped, want)
	}
	if got := w.Index().Dropped; len(got) != 1 || got[0] != want {
		t.Errorf("index dropped %+v", got)
	}
}

// Import and Add stat a text-kind file before they read it, so a file over
// its kind's cap is dropped without the whole file entering memory.
func TestImportAndAddDropAnOversizedFileBeforeReadingIt(t *testing.T) {
	caps := DefaultCaps()
	caps.Log = 10
	big := []byte(strings.Repeat("x", 20))
	want := contract.DroppedEvidence{Path: "ac-1/a1/server.log", Size: 20, Cap: 10}
	t.Run("import", func(t *testing.T) {
		w, dir := newTestWriter(t, caps)
		src := filepath.Join(t.TempDir(), "server.log")
		if err := os.WriteFile(src, big, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Import(t.Context(), "ac-1/a1/server.log", src, logMeta()); !errors.Is(err, ErrDropped) {
			t.Fatalf("err = %v, want ErrDropped", err)
		}
		if got := w.Index().Dropped; len(got) != 1 || got[0] != want {
			t.Errorf("dropped = %+v, want %+v", got, want)
		}
		if _, err := os.Stat(filepath.Join(dir, "ac-1", "a1", "server.log")); !os.IsNotExist(err) {
			t.Error("the dropped file is in the evidence folder")
		}
	})
	t.Run("add", func(t *testing.T) {
		w, dir := newTestWriter(t, caps)
		if err := os.MkdirAll(filepath.Join(dir, "ac-1", "a1"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ac-1", "a1", "server.log"), big, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Add(t.Context(), "ac-1/a1/server.log", logMeta()); !errors.Is(err, ErrDropped) {
			t.Fatalf("err = %v, want ErrDropped", err)
		}
		if got := w.Index().Dropped; len(got) != 1 || got[0] != want {
			t.Errorf("dropped = %+v, want %+v", got, want)
		}
		if _, err := os.Stat(filepath.Join(dir, "ac-1", "a1", "server.log")); !os.IsNotExist(err) {
			t.Error("the dropped file is still in the evidence folder")
		}
	})
}

// A zip entry that decompresses over its kind's cap fails the redaction,
// like any other broken zip: the entry is read under the cap, not without
// bound.
func TestAZipEntryOverTheCapFailsRedaction(t *testing.T) {
	caps := DefaultCaps()
	caps.Network = 200
	w, dir := newTestWriter(t, caps)
	rel := "ac-1/a1/bundle.zip"
	// The zip stays under the cap; one entry decompresses over it.
	makeZip(t, filepath.Join(dir, filepath.FromSlash(rel)), map[string][]byte{
		"big.txt": bytes.Repeat([]byte("a"), 10_000),
	})
	item, err := w.Add(t.Context(), rel, Meta{Kind: contract.EvidenceNetwork, Subkind: "har", MediaType: "application/zip",
		Stage: contract.StageExercise, CriterionID: "ac-1", Attempt: 1, Source: SourceTool, Tool: "browser", Alt: "Network log"})
	if err != nil {
		t.Fatal(err)
	}
	if item.Redaction != contract.RedactionFailed {
		t.Errorf("redaction = %q, want failed for an entry over the cap", item.Redaction)
	}
}

// A drop is journaled when it happens, so a resumed run still lists it,
// once, even when the step that dropped it runs again.
func TestDropsSurviveAResume(t *testing.T) {
	caps := DefaultCaps()
	caps.Log = 10
	w, dir := newTestWriter(t, caps)
	big := []byte(strings.Repeat("x", 20))
	if _, err := w.Write(t.Context(), "test_audit/suite.log", big, logMeta()); !errors.Is(err, ErrDropped) {
		t.Fatalf("err = %v, want ErrDropped", err)
	}

	// The process dies here, before the step that dropped it is recorded.
	r, err := NewWriter(dir, testRunKey, nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	want := []contract.DroppedEvidence{{Path: "test_audit/suite.log", Size: 20, Cap: 10}}
	if got := r.Index().Dropped; !slices.Equal(got, want) {
		t.Fatalf("resumed dropped = %+v, want %+v", got, want)
	}
	if _, err := r.Write(t.Context(), "test_audit/suite.log", big, logMeta()); !errors.Is(err, ErrDropped) {
		t.Fatalf("err = %v, want ErrDropped", err)
	}
	if got := r.Index().Dropped; !slices.Equal(got, want) {
		t.Errorf("a drop the rerun repeats is listed twice: %+v", got)
	}
	if removed, _ := r.RemoveUnindexed(); len(removed) != 0 {
		t.Errorf("the journal is not unindexed evidence: removed %v", removed)
	}
}

// A file the rerun keeps at a path the dead process dropped is no longer
// listed as dropped.
func TestAKeptFileIsNotAlsoDropped(t *testing.T) {
	caps := DefaultCaps()
	caps.Log = 10
	w, dir := newTestWriter(t, caps)
	if _, err := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte(strings.Repeat("x", 20)), logMeta()); !errors.Is(err, ErrDropped) {
		t.Fatalf("err = %v, want ErrDropped", err)
	}
	r, err := NewWriter(dir, testRunKey, nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	item, err := r.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("short"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Commit([]contract.EvidenceItem{item}); err != nil {
		t.Fatal(err)
	}
	if got := r.Index().Dropped; len(got) != 0 {
		t.Errorf("dropped = %+v, want none", got)
	}
	again, err := NewWriter(dir, testRunKey, nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = again.Close() })
	if got := again.Index(); len(got.Dropped) != 0 || len(got.Items) != 1 {
		t.Errorf("resumed index = %+v, want the kept item only", got)
	}
}

// A step that never recorded runs again on resume and writes the same
// paths. The files the dead process left there are not indexed, so the
// rerun replaces them. An indexed item's file is never replaced, and this
// process never writes a path twice.
func TestARerunReplacesTheFilesADeadProcessLeft(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	kept, err := w.Write(t.Context(), "sweep/root/axe.json", []byte(`{"kept": true}`), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit([]contract.EvidenceItem{kept}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"sweep/root/console.txt", "sweep/root/server.log"} {
		if _, err := w.Write(t.Context(), rel, []byte("from the dead process\n"), logMeta()); err != nil {
			t.Fatal(err)
		}
	}

	// The process dies before the sweep's step is recorded.
	r := reopen(t, dir)
	item, err := r.Write(t.Context(), "sweep/root/console.txt", []byte("from the rerun\n"), logMeta())
	if err != nil {
		t.Fatalf("the rerun could not replace the dead process's file: %v", err)
	}
	if _, data, err := r.Read(item.ID); err != nil || string(data) != "from the rerun\n" {
		t.Errorf("Read = %q, %v", data, err)
	}
	failed, err := r.Write(t.Context(), "sweep/root/server.log", []byte{0xff, 0xfe}, logMeta())
	if err != nil || failed.Redaction != contract.RedactionFailed {
		t.Fatalf("a failed redaction over a leftover file: %+v, %v", failed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sweep/root/server.log")); !os.IsNotExist(err) {
		t.Errorf("the leftover file stays where a failed item is indexed: %v", err)
	}
	if _, err := r.Write(t.Context(), "sweep/root/axe.json", []byte("overwrite"), logMeta()); err == nil {
		t.Error("an indexed item's file was replaced")
	}
	if _, err := r.Write(t.Context(), "sweep/root/console.txt", []byte("twice"), logMeta()); err == nil {
		t.Error("a path this process wrote was written again")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sweep/root/axe.json")); string(b) != `{"kept": true}` {
		t.Errorf("axe.json = %q", b)
	}
}

// A file the dead process left that a replayed step's commit adopts is
// indexed from then on, so nothing can replace it.
func TestAnAdoptedFileIsNotReplaced(t *testing.T) {
	w, dir := newTestWriter(t, DefaultCaps())
	item, err := w.Write(t.Context(), "test_audit/suite.log", []byte("ok\n"), logMeta())
	if err != nil {
		t.Fatal(err)
	}
	r := reopen(t, dir)
	if err := r.Commit([]contract.EvidenceItem{item}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Write(t.Context(), "test_audit/suite.log", []byte("replaced\n"), logMeta()); err == nil {
		t.Error("an adopted item's file was replaced")
	}
}

func TestReplayRejectsInvalidFinalIndex(t *testing.T) {
	for _, mode := range []string{"wrong run", "changed file", "broken index"} {
		t.Run(mode, func(t *testing.T) {
			w, dir := newTestWriter(t, DefaultCaps())
			item, err := w.Write(t.Context(), "ac-1/a1/t01-c1-shell.txt", []byte("one\n"), logMeta())
			if err != nil {
				t.Fatal(err)
			}
			if err := w.WriteIndex(); err != nil {
				t.Fatal(err)
			}
			key := testRunKey
			switch mode {
			case "wrong run":
				key += "1"
			case "changed file":
				err = os.WriteFile(filepath.Join(dir, item.Path), []byte("two\n"), 0o600)
			case "broken index":
				err = os.WriteFile(filepath.Join(dir, IndexFile), []byte("{}"), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			r, err := NewWriter(dir, key, nil, DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if _, err := r.RestoreIndex(); err == nil {
				t.Fatal("accepted invalid evidence on replay")
			}
		})
	}
}
