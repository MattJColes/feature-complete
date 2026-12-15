package testaudit_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

// copyInto copies the regular files under src into dst.
func copyInto(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // a test fixture
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dst, rel)), 0o755); err != nil { //nolint:gosec // the image's non-root user reads the build context
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644) //nolint:gosec // as above
	})
	if err != nil {
		t.Fatal(err)
	}
}

var diffHeader = regexp.MustCompile(`(?m)^diff --git a/(\S+) b/\S+\n(new file mode)?`)

// change lays a change from testdata/apps/invoices-changes over a copy of
// the invoices app and returns the base, the head, and the change.
func change(t *testing.T, name string) (base, head string, files []contract.ChangedFile, diff string) {
	t.Helper()
	dir := filepath.Join(sandboxtest.InvoicesDir(t), "..", "invoices-changes", name)
	base, head = t.TempDir(), t.TempDir()
	copyInto(t, sandboxtest.InvoicesDir(t), base)
	copyInto(t, sandboxtest.InvoicesDir(t), head)
	raw, err := os.ReadFile(filepath.Join(dir, "change.diff"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range diffHeader.FindAllStringSubmatch(string(raw), -1) {
		status := "modified"
		if m[2] != "" {
			status = "added"
		}
		files = append(files, contract.ChangedFile{Path: m[1], Status: status})
		data, err := os.ReadFile(filepath.Join(dir, m[1])) //nolint:gosec // a test fixture
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(head, m[1]), data, 0o644); err != nil { //nolint:gosec // as in copyInto
			t.Fatal(err)
		}
	}
	return base, head, files, string(raw)
}

// bootTests boots a build-only sandbox for the invoices app in dir.
func bootTests(ctx context.Context, t *testing.T, dir string, log *sandboxtest.LockedBuffer) (*sandbox.Sandbox, error) {
	t.Helper()
	opts := sandboxtest.Options(t, ".feature-complete.yml", log) //nolint:contextcheck // Options builds the helper binary on the test's own context
	opts.Workspace, opts.BuildOnly = dir, true
	return sandbox.Boot(ctx, opts)
}

func auditChange(t *testing.T, name, reply string) (testaudit.Result, *capture.Writer, *sandboxtest.LockedBuffer) {
	t.Helper()
	base, head, files, diff := change(t, name)
	log := &sandboxtest.LockedBuffer{}
	sb, err := bootTests(t.Context(), t, head, log)
	if err != nil {
		t.Fatalf("boot the head: %v\n%s", err, log)
	}
	t.Cleanup(func() { _ = sb.Close(context.WithoutCancel(t.Context())) })
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/invoices/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	m := sandboxtest.LoadManifest(t, ".feature-complete.yml")
	out, err := testaudit.Audit(t.Context(), testaudit.StageDeps{
		Tests: *m.Tests, Files: files, Diff: diff, HeadDir: head, BaseDir: base, WorkDir: t.TempDir(),
		Head: sb,
		BootRevert: func(ctx context.Context, dir string) (testaudit.Tester, func(context.Context) error, error) {
			rb, err := bootTests(ctx, t, dir, log)
			if err != nil {
				return nil, nil, err
			}
			return rb, rb.Close, nil
		},
		Evidence: w, Model: &mapModel{replies: []string{reply}}, ModelName: "deepseek/deepseek-chat",
		Criteria: []contract.Criterion{
			{ID: "ac-1", Given: "invoices that include refunds", When: "they are totalled", Then: "the refunds are left out"},
			{ID: "ac-2", Given: "an admin on the invoices page", When: "the page loads", Then: "the summary shows the total"},
		},
	})
	if err != nil {
		t.Fatalf("Audit: %v\n%s", err, log)
	}
	if out.Tests.Outcome != "passed" {
		t.Logf("suite output:\n%s", readItem(t, w, "test_audit/suite.log"))
	}
	return out, w, log
}

func readItem(t *testing.T, w *capture.Writer, path string) string {
	t.Helper()
	for _, it := range w.Index().Items {
		if it.Path == path {
			_, data, err := w.Read(it.ID)
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
	t.Fatalf("no evidence at %s", path)
	return ""
}

func TestTheRevertCheckFindsATestThatPassesWithoutTheChange(t *testing.T) {
	sandboxtest.RequireDocker(t)
	out, w, log := auditChange(t, "refunds", `{"tests": [
		{"id": "total_test.go::TestTotalLeavesOutRefunds", "criteria": ["ac-1"], "weak": []},
		{"id": "total_test.go::TestTotalOfNoInvoicesIsZero", "criteria": [], "weak": []},
		{"id": "total_test.go::TestTotalOfOnlyRefundsIsZero", "criteria": ["ac-1"], "weak": []}
	]}`)

	tests := out.Tests
	if tests.Outcome != "passed" || *tests.Passed != 4 || *tests.Failed != 0 {
		t.Errorf("tests = %+v, want all four passing on head\n%s", tests, log)
	}
	rc := tests.RevertCheck
	if rc == nil || !rc.Ran || *rc.NewTests != 3 || !slices.Equal(rc.PassWithoutChange, []string{"total_test.go::TestTotalOfNoInvoicesIsZero"}) {
		t.Fatalf("revert check = %+v, want TestTotalOfNoInvoicesIsZero alone passing without the change\n%s", rc, log)
	}
	if len(out.Findings) != 1 {
		t.Fatalf("findings = %+v, want one", out.Findings)
	}
	f := out.Findings[0]
	if f.Rule != "revert-check-pass" || f.Severity != contract.SeverityMedium || f.Path != "total_test.go" || f.Line != 17 {
		t.Errorf("finding = %+v, want a medium revert-check-pass at total_test.go:17", f)
	}
	if !slices.Equal(tests.UntestedCriteria, []string{"ac-2"}) {
		t.Errorf("untested = %v, want ac-2", tests.UntestedCriteria)
	}
	report := readItem(t, w, "test_audit/revert-check.ndjson")
	if !strings.Contains(report, `"Action":"fail","Package":"invoices","Test":"TestTotalLeavesOutRefunds"`) ||
		!strings.Contains(report, `"Action":"pass","Package":"invoices","Test":"TestTotalOfNoInvoicesIsZero"`) ||
		strings.Contains(report, "TestTotalSums") {
		t.Errorf("revert report = %s, want only the new tests, one passing", report)
	}
	if suite := readItem(t, w, "test_audit/suite.ndjson"); !strings.Contains(suite, `"Action":"pass","Package":"invoices","Test":"TestTotalSums"`) {
		t.Errorf("suite report = %s, want the old test too", suite)
	}
}

func TestTheRevertCheckSkipsWhenTheTestsNeedANewHelper(t *testing.T) {
	sandboxtest.RequireDocker(t)
	out, w, log := auditChange(t, "helper", `{"tests": [{"id": "refunds_test.go::TestRefundsSumsTheNegatives", "criteria": [], "weak": []}]}`)

	if out.Tests.Outcome != "passed" {
		t.Errorf("tests = %+v, want the suite passing on head\n%s", out.Tests, log)
	}
	rc := out.Tests.RevertCheck
	if rc == nil || rc.Ran || !strings.Contains(rc.SkippedReason, "does not build: invoices") {
		t.Fatalf("revert check = %+v, want skipped because the tree does not build\n%s", rc, log)
	}
	if len(out.Findings) != 0 {
		t.Errorf("findings = %+v, want none", out.Findings)
	}
	if report := readItem(t, w, "test_audit/revert-check.ndjson"); !strings.Contains(report, `"FailedBuild"`) {
		t.Errorf("revert report = %s, want the build failure kept as evidence", report)
	}
}
