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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
)

func sampleGate() Gate {
	return Gate{BaseURL: "http://app:3000", FailOn: contract.SeverityHigh, Partial: verdict.PartialFail, Allows: func(string) bool { return true }}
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
	if _, err := io.WriteString(w, strings.Repeat("{\"type\":\"before\"}\n", 8)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, `{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"error":{"message":"boom","name":"Error"}}}}`); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	replaceEvidence(t, dir, "ac-5/a1/trace.zip", trace.Bytes())
}

func TestRecheckIgnoresPageErrorOutsideAttemptWindow(t *testing.T) {
	dir := sampleBundle(t)
	hiddenPageError(t, dir)
	b := openedSample(t, dir)
	cr := &b.Result.Criteria[4]
	if cr.Status != contract.StatusVerified {
		t.Fatal("a page error can only demote a verified criterion")
	}
	for i := range b.Index.Items {
		it := &b.Index.Items[i]
		if it.Path == "ac-5/a1/trace.zip" {
			it.CapturedAt = cr.AttemptWindows[0].FinishedAt.Add(time.Second)
			cr.EvidenceIDs = slices.DeleteFunc(cr.EvidenceIDs, func(id string) bool { return id == it.ID })
		}
	}
	if _, err := Recheck(b, sampleGate()); err != nil {
		t.Fatal(err)
	}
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
			if tc.name == "hidden page error" && !strings.Contains(err.Error(), "runtime_errors") {
				t.Fatalf("expected C6 to refuse the hidden page error: %v", err)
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

func TestRecheckReplaysAPassAgainstTheSavedResponse(t *testing.T) {
	dir := sampleBundle(t)
	replaceEvidence(t, dir, "ac-3/a1/t02-c1-check.json", []byte(`{"of":"ev-0021","asserted":{"evidence_id":"ev-0021","contains":"Globex"},"outcome":"pass","detail":["matched"]}`))
	bundle := func() *Bundle {
		b := openedSample(t, dir)
		cr := &b.Result.Criteria[2]
		cr.Criterion.Expected = &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/api/invoices?account_id=all", Contains: "Globex"}
		cr.ProposedStatus, cr.Status = contract.StatusVerified, contract.StatusVerified
		cr.Rule, cr.ReasonCode = "C7", "ok"
		return b
	}
	b := bundle()
	if _, err := Recheck(b, sampleGate()); err != nil {
		t.Fatalf("refused matching check: %v", err)
	}
	b.Result.Criteria[2].Criterion.Expected.Method = "POST"
	if _, err := Recheck(b, sampleGate()); err == nil || !strings.Contains(err.Error(), "missing_outcome_check") {
		t.Fatalf("accepted a different HTTP method: %v", err)
	}
	b = bundle()
	b.Result.Criteria[2].Criterion.Expected.Contains = "Initech"
	if _, err := Recheck(b, sampleGate()); err == nil || !strings.Contains(err.Error(), "missing_outcome_check") {
		t.Fatalf("expected rejection of unrelated check: %v", err)
	}
	replaceEvidence(t, dir, "ac-3/a1/t01-c1-http.json", []byte(`{"request":{"method":"GET","url":"http://app:3000/api/invoices"},"response":{"status":200,"body":"Acme only"}}`))
	if _, err := Recheck(bundle(), sampleGate()); err == nil || !strings.Contains(err.Error(), "disagrees with its target") {
		t.Fatalf("accepted an inconsistent HTTP 200 or refused for the wrong reason: %v", err)
	}
}

func markItemFailed(t *testing.T, dir, path string, alter func(*contract.EvidenceItem)) {
	t.Helper()
	idx := openedSample(t, dir).Index
	for n := range idx.Items {
		i := &idx.Items[n]
		if i.Path != path {
			continue
		}
		i.Redaction = contract.RedactionFailed
		i.SHA256 = zeroBytesSHA256
		if alter != nil {
			alter(i)
		}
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

func TestFailedRedactionWithoutFileIsTrusted(t *testing.T) {
	dir := sampleBundle(t)
	markItemFailed(t, dir, "sweep/outside-calls.json", nil)
	if err := os.Remove(filepath.Join(dir, "evidence", "sweep/outside-calls.json")); err != nil {
		t.Fatal(err)
	}
	b := openedSample(t, dir)
	trusted, err := Recheck(b, sampleGate())
	if err != nil || trusted == nil {
		t.Fatalf("refused a failed-redaction item with no file: %v", err)
	}
}

func TestFailedRedactionHostileVariants(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove bool
		alter  func(*contract.EvidenceItem)
		extra  func(t *testing.T, dir, path string)
	}{
		{"file still present", false, nil, nil},
		{"hash of the removed bytes", true, func(i *contract.EvidenceItem) {
			i.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte("secret")))
		}, nil},
		{"directory at the path", true, nil, func(t *testing.T, dir, path string) {
			if err := os.MkdirAll(filepath.Join(dir, "evidence", path), 0o750); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := sampleBundle(t)
			markItemFailed(t, dir, "sweep/outside-calls.json", tc.alter)
			if tc.remove {
				if err := os.Remove(filepath.Join(dir, "evidence", "sweep/outside-calls.json")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.extra != nil {
				tc.extra(t, dir, "sweep/outside-calls.json")
			}
			if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "redaction") {
				t.Fatalf("got %v, want a redaction refusal", err)
			}
		})
	}
}

func TestFailedRedactionDuplicatePathIsRefused(t *testing.T) {
	dir := sampleBundle(t)
	markItemFailed(t, dir, "sweep/outside-calls.json", nil)
	if err := os.Remove(filepath.Join(dir, "evidence", "sweep/outside-calls.json")); err != nil {
		t.Fatal(err)
	}
	idx := openedSample(t, dir).Index
	for _, i := range idx.Items {
		if i.Path == "sweep/outside-calls.json" {
			dup := i
			dup.ID = "ev-9999"
			idx.Items = append(idx.Items, dup)
		}
	}
	data, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evidence", "evidence.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("got %v, want a duplicate path refusal", err)
	}
}

func TestFailedRedactionOnBinaryItemIsRefused(t *testing.T) {
	dir := sampleBundle(t)
	markItemFailed(t, dir, "sweep/invoices/mobile-base.png", nil)
	if err := os.Remove(filepath.Join(dir, "evidence", "sweep/invoices/mobile-base.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "redaction") {
		t.Fatalf("got %v, want a redaction refusal for a binary item", err)
	}
}

func TestRecheckRefusesForgedNotRunnableAfterAttemptedCriteria(t *testing.T) {
	b := openedSample(t, sampleBundle(t))
	b.Result.Reason = "boot_failed"
	b.Result.Verdict = contract.VerdictNotRunnable
	b.Result.VerdictRule = "V1"
	b.Result.Gate = contract.Gate{ExitCode: 2, CheckConclusion: "action_required", CommitStatus: "error"}
	if trusted, err := Recheck(b, sampleGate()); err == nil || trusted != nil || !strings.Contains(err.Error(), "not_runnable conflicts with attempted criteria") {
		t.Fatalf("got %v, want a not_runnable conflict refusal", err)
	}
}

func TestRecheckAcceptsBootFailedWithoutAttempts(t *testing.T) {
	b := openedSample(t, sampleBundle(t))
	b.Result.Reason = "boot_failed"
	b.Result.Verdict = contract.VerdictNotRunnable
	b.Result.VerdictRule = "V1"
	b.Result.Gate = contract.Gate{ExitCode: 2, CheckConclusion: "action_required", CommitStatus: "error"}
	for i := range b.Result.Criteria {
		c := &b.Result.Criteria[i]
		c.Attempts, c.AttemptWindows, c.EvidenceIDs = 0, nil, nil
		c.Status, c.Rule, c.ReasonCode = contract.StatusUnverified, "C1", "not_attempted"
	}
	if _, err := Recheck(b, sampleGate()); err != nil {
		t.Fatalf("refused a genuine boot_failed run: %v", err)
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

func TestRecheckProbeCitations(t *testing.T) {
	const raw = `{"request":{"method":"GET","url":"http://app:3000/invoices?page=1"},"response":{"status":200}}`
	dir := sampleBundle(t)
	b := openedSample(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "evidence", "replay.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	item := contract.EvidenceItem{
		ID: "ev-0099", Path: "replay.json", Kind: contract.EvidenceNetwork, Subkind: "replay",
		MediaType: "application/json", Stage: contract.StageProbe, Source: "tool", Redaction: contract.RedactionApplied,
		Alt: "Recorded exchange", CapturedAt: b.Index.Items[0].CapturedAt, RequestsCompleted: new(1),
		Size: int64(len(raw)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(raw))),
	}
	b.Index.Items = append(b.Index.Items, item)
	b.Result.Security = &contract.Security{Level: "baseline"}
	f := &b.Result.Findings[0]
	f.Source, f.Category, f.Rule, f.EvidenceIDs = "probe", "security", "security-headers", []string{item.ID}
	for path, doc := range map[string]any{resultName: b.Result, indexName: b.Index} {
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b = openedSample(t, dir)
	if _, err := Recheck(b, sampleGate()); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*contract.Finding, *contract.EvidenceItem){
		"unknown extra citation": func(f *contract.Finding, _ *contract.EvidenceItem) { f.EvidenceIDs = append(f.EvidenceIDs, "ev-9999") },
		"other stage":            func(_ *contract.Finding, it *contract.EvidenceItem) { it.Stage = contract.StageSweep },
		"model note":             func(_ *contract.Finding, it *contract.EvidenceItem) { it.Source = "model" },
		"unrelated file":         func(_ *contract.Finding, it *contract.EvidenceItem) { it.Kind = contract.EvidenceLog },
		"redaction missing":      func(_ *contract.Finding, it *contract.EvidenceItem) { it.Redaction = contract.RedactionNotNeeded },
		"unconfirmed dangling citation": func(f *contract.Finding, _ *contract.EvidenceItem) {
			f.Confirmed, f.Severity, f.EvidenceIDs = false, contract.SeverityInfo, []string{"ev-9999"}
		},
		"wrong count": func(_ *contract.Finding, it *contract.EvidenceItem) { it.RequestsCompleted = new(0) },
		"wrong route": func(f *contract.Finding, _ *contract.EvidenceItem) { f.Route = &contract.FindingRoute{Path: "/other"} },
		"criterion exchange alone": func(_ *contract.Finding, it *contract.EvidenceItem) {
			it.CriterionID, it.Subkind = "ac-1", "exchange"
		},
		"file anchor without route": func(f *contract.Finding, _ *contract.EvidenceItem) {
			f.Route, f.Path, f.Line = nil, "app.go", 1
		},
		"wrong method": func(f *contract.Finding, _ *contract.EvidenceItem) {
			f.Route = &contract.FindingRoute{Method: "POST", Path: "/invoices"}
		},
		"disguised category": func(f *contract.Finding, _ *contract.EvidenceItem) { f.Category = "tests" },
		"disguised source":   func(f *contract.Finding, _ *contract.EvidenceItem) { f.Source = "sweep" },
	} {
		t.Run(name, func(t *testing.T) {
			b := openedSample(t, dir)
			edit(&b.Result.Findings[0], &b.Index.Items[len(b.Index.Items)-1])
			if trusted, err := Recheck(b, sampleGate()); err == nil || trusted != nil {
				t.Fatal("trusted altered probe evidence")
			}
		})
	}
	t.Run("criterion log supports a matching exchange", func(t *testing.T) {
		b := openedSample(t, dir)
		for i := range b.Index.Items {
			if b.Index.Items[i].ID == "ev-0005" {
				b.Index.Items[i].Stage = contract.StageProbe
			}
		}
		f := &b.Result.Findings[0]
		f.EvidenceIDs = append(f.EvidenceIDs, "ev-0005")
		if _, err := Recheck(b, sampleGate()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("unconfirmed without evidence", func(t *testing.T) {
		b := openedSample(t, dir)
		f := &b.Result.Findings[0]
		f.Confirmed, f.Severity, f.EvidenceIDs = false, contract.SeverityInfo, nil
		if _, err := Recheck(b, sampleGate()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("disabled probe", func(t *testing.T) {
		b := openedSample(t, dir)
		b.Result.Security.Level = "off"
		if trusted, err := Recheck(b, sampleGate()); err == nil || trusted != nil {
			t.Fatal("trusted a disabled probe")
		}
	})
	t.Run("origin refused", func(t *testing.T) {
		gate := sampleGate()
		gate.Allows = func(raw string) bool { return raw != "http://app:3000/invoices?page=1" }
		if trusted, err := Recheck(b, gate); err == nil || trusted != nil || !strings.Contains(err.Error(), item.ID) {
			t.Fatalf("expected refusal of %s, got %v", item.ID, err)
		}
	})
	for name, altered := range map[string]string{
		"missing request":  `{"response":{"status":200}}`,
		"invalid status":   strings.Replace(raw, "200", "0", 1),
		"duplicate status": strings.Replace(raw, "200", `200,"status":200`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			replaceEvidence(t, dir, item.Path, []byte(altered))
			if trusted, err := Recheck(openedSample(t, dir), sampleGate()); err == nil || trusted != nil {
				t.Fatal("trusted an incomplete exchange")
			}
		})
	}
}
