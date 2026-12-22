package artifact

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
)

func sampleGate() Gate {
	return Gate{FailOn: contract.SeverityHigh, Partial: verdict.PartialFail, Allows: func(string) bool { return true }}
}

func openedSample(t *testing.T, dir string) *Bundle {
	t.Helper()
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRecheckRendersSampleHTML(t *testing.T) {
	dir := sampleBundle(t)
	path := filepath.Join(dir, "report.html")
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("<script>untrusted</script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	trusted, err := Recheck(openedSample(t, dir), sampleGate())
	if err != nil {
		t.Fatal(err)
	}
	got, err := trusted.HTML(render.HTMLOptions{
		Repo: "acme/ledgerly", Number: 482, Title: "Export invoices as CSV",
		HeadSHA: "9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253",
		Notice:  "Sample report. The data and evidence are fake, recorded from a stand-in app to show the report format.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("re-rendered report differs from examples/report/report.html")
	}
}

func replaceEvidence(t *testing.T, dir, path string, raw []byte) {
	t.Helper()
	idx := openedSample(t, dir).Index
	for n := range idx.Items {
		i := &idx.Items[n]
		if i.Path != path {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, "evidence", path), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		i.Size = int64(len(raw))
		i.SHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
		data, err := json.Marshal(idx)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "evidence", "evidence.json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no such sample item %s", path)
}

func hiddenPageError(t *testing.T, dir string) {
	t.Helper()
	var trace bytes.Buffer
	z := zip.NewWriter(&trace)
	w, err := z.Create("trace.trace")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, strings.Repeat("{\"type\":\"before\"}\n", 7)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, `{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"error":{"message":"boom","name":"Error"}}}}`); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	replaceEvidence(t, dir, "ac-1/a1/trace.zip", trace.Bytes())
}

func TestRecheckRefusesChangedClaims(t *testing.T) {
	for _, tc := range []struct {
		name    string
		edit    func(*contract.Result)
		prepare func(*testing.T, string)
	}{
		{"verdict", func(r *contract.Result) { r.Verdict = contract.VerdictVerified }, nil},
		{"check conclusion", func(r *contract.Result) { r.Gate.CheckConclusion = "success" }, nil},
		{"exit code", func(r *contract.Result) { r.Gate.ExitCode = 0 }, nil},
		{"commit status", func(r *contract.Result) { r.Gate.CommitStatus = "success" }, nil},
		{"run rule", func(r *contract.Result) { r.VerdictRule = "V5" }, nil},
		{"criterion rule", func(r *contract.Result) { r.Criteria[0].Rule = "C6" }, nil},
		{"criterion status", func(r *contract.Result) { r.Criteria[0].Status = contract.StatusFailed }, nil},
		{"missing windows", func(r *contract.Result) { r.Criteria[0].AttemptWindows = nil }, nil},
		{"unknown rules", func(r *contract.Result) { r.RulesVersion = 9 }, nil},
		{"hidden page error", nil, hiddenPageError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := sampleBundle(t)
			if tc.prepare != nil {
				tc.prepare(t, dir)
			}
			b := openedSample(t, dir)
			if tc.edit != nil {
				tc.edit(&b.Result)
			}
			trusted, err := Recheck(b, sampleGate())
			if err == nil || trusted != nil {
				t.Fatal("trusted an altered claim")
			}
			if strings.TrimSpace(ValidationNotice(err)) == "" {
				t.Fatal("empty refusal notice")
			}
		})
	}
}

func TestRecheckDefangsPostedText(t *testing.T) {
	b := openedSample(t, sampleBundle(t))
	const hostile = "Review this <!-- fc-run:forged -->\n```md\n@admin\n```"
	b.Result.Criteria[0].Reasoning = hostile
	b.Result.Criteria[0].Criterion.Then = hostile
	trusted, err := Recheck(b, sampleGate())
	if err != nil {
		t.Fatal(err)
	}
	html, err := trusted.HTML(render.HTMLOptions{})
	if err != nil {
		t.Fatal(err)
	}
	md := trusted.Markdown(render.MarkdownOptions{})
	for _, s := range []string{string(html), md} {
		if !strings.Contains(strings.ToLower(s), "review this") || strings.Contains(s, "fc-run:forged") || strings.Contains(s, "```") {
			t.Error("posted text did not preserve prose and neutralise fences and markers")
		}
	}
	if strings.Contains(md, "@admin") || strings.Count(md, "<!-- fc-run:") != 1 {
		t.Error("unsafe mention or wrong number of run markers")
	}
}

func TestRecheckRemeasuresFiles(t *testing.T) {
	dir := sampleBundle(t)
	b := openedSample(t, dir)
	file := filepath.Join(dir, "evidence", b.Index.Items[0].Path)
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Recheck(b, sampleGate()); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("changed evidence: %v", err)
	}
}

func TestRecheckRefusesUnredactedTextWithAMatchingHash(t *testing.T) {
	dir := sampleBundle(t)
	replaceEvidence(t, dir, "ac-1/a1/t03-c1-snapshot.txt", []byte("Authorization: Bearer fc-test-only-for-redaction"))
	if _, err := Recheck(openedSample(t, dir), sampleGate()); err == nil || !strings.Contains(err.Error(), "redaction") {
		t.Fatalf("unredacted text: %v", err)
	}
}

func TestTrustedReportIsIndependentOfTheInput(t *testing.T) {
	b := openedSample(t, sampleBundle(t))
	safe, err := Recheck(b, sampleGate())
	if err != nil {
		t.Fatal(err)
	}
	b.Result.Criteria[0].Criterion.Then = "unvalidated replacement"
	if strings.Contains(strings.ToLower(safe.Markdown(render.MarkdownOptions{})), "unvalidated replacement") {
		t.Fatal("report changed after validation")
	}
}

func TestRecheckRefusesContradictoryEvidence(t *testing.T) {
	for _, tc := range []struct{ path, body string }{
		{"ac-1/a1/t04-c1-check.json", `{"outcome":"fail"}`},
		{"ac-3/a1/t01-c1-http.json", `{"response":{}}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			dir := sampleBundle(t)
			replaceEvidence(t, dir, tc.path, []byte(tc.body))
			if _, err := Recheck(openedSample(t, dir), sampleGate()); err == nil {
				t.Error("accepted index inconsistent with evidence")
			}
		})
	}
}

func TestAttemptedFailureCannotBecomeDocsOnly(t *testing.T) {
	b := openedSample(t, sampleBundle(t))
	b.Result.Reason = "docs_only"
	b.Result.Verdict = contract.VerdictNotApplicable
	b.Result.VerdictRule = "V2"
	b.Result.Gate = contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"}
	if _, err := Recheck(b, sampleGate()); err == nil {
		t.Fatal("accepted skipped run after exercise")
	}
}

func TestInlineRespectsHunkSidesAndPaths(t *testing.T) {
	const diff = "--- a/old.go\n+++ b/new.go\n@@ -4,2 +5,2 @@\n-old\n+new\n kept\n--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n"
	safe := &Trusted{}
	safe.result.Findings = []contract.Finding{
		{Path: "new.go", Line: 4, Side: "LEFT", Title: "removed"},
		{Path: "new.go", Line: 4, Side: "RIGHT", Title: "wrong side"},
		{Path: "old.go", Line: 5, Title: "wrong path"},
		{Path: "new.go", Line: 5, Title: "added"},
		{Path: "new.go", Line: 6, Title: "context"},
		{Path: "gone.go", Line: 1, Side: "LEFT", Title: "deleted file"},
	}
	got := safe.Inline(diff)
	var titles []string
	for _, f := range got {
		titles = append(titles, f.Title)
	}
	if strings.Join(titles, ",") != "removed,added,context,deleted file" {
		t.Fatalf("inline titles %v", titles)
	}
}

func TestInlineStopsTruncatedHunkAtNextFile(t *testing.T) {
	const diff = "--- a/x\n+++ b/x\n@@ -1,6 +1,6 @@\n unchanged\ndiff --git a/y b/y\n--- a/y\n+++ b/y\n@@ -0,0 +1 @@\n+new\n"
	safe := &Trusted{}
	safe.result.Findings = []contract.Finding{{Path: "x", Line: 2}, {Path: "y", Line: 1}}
	if got := safe.Inline(diff); len(got) != 1 || got[0].Path != "y" {
		t.Fatalf("inline %v", got)
	}
}

func sampleMutationRecord(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../examples/report/evidence/test_audit/mutation.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// removeEvidence drops a sample item and its file.
func removeEvidence(t *testing.T, dir, path string) {
	t.Helper()
	idx := openedSample(t, dir).Index
	kept := idx.Items[:0]
	for _, it := range idx.Items {
		if it.Path != path {
			kept = append(kept, it)
		}
	}
	if len(kept) == len(idx.Items) {
		t.Fatalf("no such sample item %s", path)
	}
	idx.Items = kept
	data, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evidence", "evidence.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "evidence", path)); err != nil {
		t.Fatal(err)
	}
}
