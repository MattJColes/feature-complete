package artifact

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func sampleBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../../examples/report")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "report.json"), filepath.Join(dir, "run-result.json")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestOpenSampleBundle(t *testing.T) {
	dir := sampleBundle(t)
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Index.Items) == 0 || b.Result.RunKey == "" || b.Result.RunKey != b.Index.RunKey {
		t.Fatal("missing evidence or mismatched runs")
	}
}

func TestOpenHostileBundle(t *testing.T) {
	type item = contract.EvidenceItem
	for _, tc := range []struct {
		name   string
		change func(string, *item) error
		want   string
	}{
		{"HTML as PNG", func(path string, i *item) error {
			body := []byte("<html><body>not a photo</body></html>")
			i.Size = int64(len(body))
			i.SHA256 = fmt.Sprintf("%x", sha256.Sum256(body))
			return os.WriteFile(path, body, 0o600)
		}, "media"},
		{"parent path", func(_ string, i *item) error { i.Path = "../report.html"; return nil }, "path"},
		{"symlink out", func(path string, _ *item) error {
			dst := filepath.Join(t.TempDir(), "outside.png")
			if err := os.Rename(path, dst); err != nil {
				return err
			}
			return os.Symlink(dst, path)
		}, "link"},
		{"hard link", func(path string, _ *item) error { return os.Link(path, filepath.Join(t.TempDir(), "alias.png")) }, "link"},
		{"duplicate ID", func(_ string, i *item) error { i.ID = "ev-0001"; return nil }, "duplicate"},
		{"failed redaction", func(_ string, i *item) error { i.Redaction = contract.RedactionFailed; return nil }, "redaction"},
		{"wrong hash", func(_ string, i *item) error { i.SHA256 = strings.Repeat("0", 64); return nil }, "sha"},
		{"wrong size", func(_ string, i *item) error { i.Size++; return nil }, "size"},
		{"missing file", func(path string, _ *item) error { return os.Remove(path) }, "missing"},
		{"unlisted file", func(path string, _ *item) error { return os.WriteFile(path+".extra", []byte("unlisted"), 0o600) }, "unlisted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := sampleBundle(t)
			path := filepath.Join(dir, "evidence", "evidence.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var idx contract.EvidenceIndex
			if err := json.Unmarshal(data, &idx); err != nil {
				t.Fatal(err)
			}
			i := &idx.Items[1]
			if i.MediaType != "image/png" {
				t.Fatal("expected a photo fixture")
			}
			if err := tc.change(filepath.Join(dir, "evidence", i.Path), i); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(idx)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, encoded, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(dir); err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("got %v, want refusal naming %q", err, tc.want)
			}
		})
	}
}

func TestBundleCapPrecedesParsing(t *testing.T) {
	dir := sampleBundle(t)
	if err := os.WriteFile(filepath.Join(dir, "run-result.json"), []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := open(dir, 1); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("got %v, want bundle cap refusal", err)
	}
}

func TestFileCountCap(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string) {
		t.Helper()
		if err := root.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reports := []string{"report.html", "report.json", "report.md", "report.sarif", "report.agent.txt", "report.human.txt"}
	for _, name := range reports {
		write(name)
	}
	for i := 0; i < maxBundleFiles-len(reports); i++ {
		write(fmt.Sprintf("f%05d", i))
	}
	if _, err := inventory(root, 1<<40, false); err != nil {
		t.Fatalf("exactly the cap, including reports, was refused: %v", err)
	}
	write("one-more")
	if _, err := inventory(root, 1<<40, false); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("got %v, want file count cap refusal", err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRefusesOverTheFileCountCap(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range maxBundleFiles + 1 {
		if err := root.WriteFile(fmt.Sprintf("f%05d", i), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("got %v, want file count cap refusal from Open", err)
	}
}

func TestOpenRefusesInvalidDocuments(t *testing.T) {
	for _, tc := range []struct {
		name, path, data, want string
	}{
		{"invalid result", "run-result.json", "{}", "schema"},
		{"invalid index", "evidence/evidence.json", "{}", "schema"},
		{"different major", "run-result.json", `{"contract_version":"3.0"}`, "major"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := sampleBundle(t)
			if err := os.WriteFile(filepath.Join(dir, tc.path), []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), filepath.Base(tc.path)) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s refusal naming %s", err, tc.want, tc.path)
			}
		})
	}
}

func changedResult(t *testing.T, pairs ...string) string {
	t.Helper()
	dir := sampleBundle(t)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	raw, err := root.ReadFile(resultName)
	if err != nil {
		t.Fatal(err)
	}
	data := strings.NewReplacer(pairs...).Replace(string(raw))
	if data == string(raw) {
		t.Fatal("sample result did not change")
	}
	if err := root.WriteFile(resultName, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNewerMinorCannotOverrideTheValidatedVerdict(t *testing.T) {
	dir := changedResult(t, `"contract_version": "6.0"`, `"contract_version": "6.1"`, `"verdict": "failed"`, `"verdict": "failed", "VERDICT": "verified"`)
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.Result.Verdict != "failed" {
		t.Fatalf("unexpected verdict %q", b.Result.Verdict)
	}
}

func TestDuplicateVerdictIsAmbiguous(t *testing.T) {
	dir := changedResult(t, `"verdict": "failed"`, `"verdict": "verified", "verdict": "failed"`)
	if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate verdict refusal, got %v", err)
	}
}

func TestPlainTestTranscriptMayStartWithJUnit(t *testing.T) {
	if !matches([]byte("<?xml version=\"1.0\"?>\n<testsuite/>\nTests finished"), "text/plain") {
		t.Fatal("rejected JUnit transcript")
	}
}

func parentDigest(t *testing.T, dir string) string {
	t.Helper()
	h := sha256.New()
	for _, name := range []string{resultName, indexName} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		h.Write(sum[:])
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestOpenParentBindsTheHeadAndExactDocuments(t *testing.T) {
	dir := sampleBundle(t)
	key := openedSample(t, dir).Result.RunKey
	digest := parentDigest(t, dir)
	parent, err := OpenParent(dir, sampleGate(), key, digest)
	if err != nil {
		t.Fatal(err)
	}
	if parent.Digest() != digest || len(parent.Result.Criteria) != 5 || len(parent.Index.Items) == 0 {
		t.Fatal("expected the checked parent and its original document digest")
	}
	if b, err := OpenParent(dir, sampleGate(), key[:len(key)-1]+"4", digest); err == nil || b != nil {
		t.Fatal("accepted evidence for a different head")
	}
	for _, name := range []string{resultName, indexName} {
		t.Run(name, func(t *testing.T) {
			copyDir := sampleBundle(t)
			root, err := os.OpenRoot(copyDir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			raw, err := root.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile(name, append(raw, '\n'), 0o600); err != nil {
				t.Fatal(err)
			}
			if b, err := OpenParent(copyDir, sampleGate(), key, digest); err == nil || b != nil {
				t.Fatal("accepted re-encoded documents against the original digest")
			}
		})
	}
}

func TestOpenParentRequiresReplayableEvidenceEvenWithAMatchingDigest(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*contract.Result)
	}{
		{"other contract", func(r *contract.Result) { r.ContractVersion = "6.1" }},
		{"different rules", func(r *contract.Result) { r.RulesVersion++ }},
		{"missing attempts", func(r *contract.Result) { r.Criteria = []contract.CriterionResult{} }},
		{"unattempted", func(r *contract.Result) { r.Criteria[0].Attempts = 0 }},
		{"missing window", func(r *contract.Result) { r.Criteria[0].AttemptWindows = nil }},
		{"outside run", func(r *contract.Result) { r.Criteria[0].AttemptWindows[0].StartedAt = r.StartedAt.Add(-1) }},
		{"missing evidence", func(r *contract.Result) { r.Criteria[0].EvidenceIDs = []string{} }},
		{"invented verdict", func(r *contract.Result) { r.Verdict = contract.VerdictVerified }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := sampleBundle(t)
			r := openedSample(t, dir).Result
			tc.edit(&r)
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, resultName), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if b, err := OpenParent(dir, sampleGate(), r.RunKey, parentDigest(t, dir)); err == nil || b != nil {
				t.Fatal("accepted an invalid correction parent")
			}
		})
	}
}

func TestOpenParentRejectsDroppedEvidence(t *testing.T) {
	dir := sampleBundle(t)
	index := openedSample(t, dir).Index
	index.Dropped = []contract.DroppedEvidence{{Path: "video.mp4", Size: 1025, Cap: 1024}}
	raw, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, indexName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	parent := openedSample(t, dir)
	if b, err := OpenParent(dir, sampleGate(), index.RunKey, parent.Digest()); err == nil || b != nil {
		t.Fatal("accepted a correction parent with dropped evidence")
	}
}
