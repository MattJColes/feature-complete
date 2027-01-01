package testaudit_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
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

var diffHeader = regexp.MustCompile(`(?m)^diff --git a/(\S+) b/\S+\n(?:(new|deleted) file mode)?`)

// change lays a change from testdata/apps/<app>-changes over a copy of the
// app and returns the base, the head, and the change. A change that holds
// the files it adds or modifies is copied over the head. One that holds
// only change.diff is applied with git apply, which also removes the files
// it deletes.
func change(t *testing.T, app, name string) (base, head string, files []contract.ChangedFile, diff string) {
	t.Helper()
	dir := filepath.Join(sandboxtest.AppDir(t, app+"-changes"), name)
	base, head = t.TempDir(), t.TempDir()
	copyInto(t, sandboxtest.AppDir(t, app), base)
	copyInto(t, sandboxtest.AppDir(t, app), head)
	raw, err := os.ReadFile(filepath.Join(dir, "change.diff"))
	if err != nil {
		t.Fatal(err)
	}
	diffOnly := false
	for _, m := range diffHeader.FindAllStringSubmatch(string(raw), -1) {
		status := "modified"
		switch m[2] {
		case "new":
			status = "added"
		case "deleted":
			status = "removed"
		}
		files = append(files, contract.ChangedFile{Path: m[1], Status: status})
		data, err := os.ReadFile(filepath.Join(dir, m[1])) //nolint:gosec // a test fixture
		if errors.Is(err, fs.ErrNotExist) {
			diffOnly = true
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(head, m[1]), data, 0o644); err != nil { //nolint:gosec // as in copyInto
			t.Fatal(err)
		}
	}
	if diffOnly {
		cmd := exec.CommandContext(t.Context(), "git", "apply", filepath.Join(dir, "change.diff"))
		cmd.Dir = head
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git apply %s: %v\n%s", name, err, out)
		}
	}
	return base, head, files, string(raw)
}

// bootTests boots a build-only sandbox for a test app in dir.
func bootTests(ctx context.Context, t *testing.T, app, dir string, log *sandboxtest.LockedBuffer) (*sandbox.Sandbox, error) {
	t.Helper()
	opts := sandboxtest.Options(t, ".feature-complete.yml", log) //nolint:contextcheck // Options builds the helper binary on the test's own context
	opts.Manifest = sandboxtest.LoadAppManifest(t, app, ".feature-complete.yml")
	opts.Workspace, opts.BuildOnly = dir, true
	return sandbox.Boot(ctx, opts)
}

// refundCriteria are the criteria the refunds and helper changes are
// audited against.
func refundCriteria() []contract.Criterion {
	return []contract.Criterion{
		{ID: "ac-1", Given: "invoices that include refunds", When: "they are totalled", Then: "the refunds are left out"},
		{ID: "ac-2", Given: "an admin on the invoices page", When: "the page loads", Then: "the summary shows the total"},
	}
}

// The failed command's tail can include arbitrary build output. Only emit
// a fixed hint, never a line from the tail or the combined sandbox log.
func auditBuildHint(output string) string {
	if output == "" {
		return "empty output"
	}
	lower := strings.ToLower(output)
	for _, match := range []struct{ marker, hint string }{
		{"no space left on device", "disk space"},
		{"too many requests", "rate limit"},
		{"toomanyrequests", "rate limit"},
		{"deadline exceeded", "timeout"},
		{"timeout", "timeout"},
		{"failed to resolve source metadata", "image resolution"},
		{"did not complete successfully: exit code:", "build command"},
	} {
		if strings.Contains(lower, match.marker) {
			return match.hint
		}
	}
	return "unclassified"
}

func TestAuditBuildHintWithholdsTheCommandOutput(t *testing.T) {
	for _, tc := range []struct{ output, want string }{
		{"", "empty output"},
		{"rpc error: deadline exceeded", "timeout"},
		{"dial tcp: i/o timeout", "timeout"},
		{"unexpected status: 429 Too Many Requests", "rate limit"},
		{"failed to resolve source metadata: toomanyrequests", "rate limit"},
		{"failed to resolve source metadata", "image resolution"},
		{"write: no space left on device", "disk space"},
		{"process did not complete successfully: exit code: 1", "build command"},
		{"unrecognised error", "unclassified"},
	} {
		output := tc.output
		if output != "" {
			output = "private-fixture-value\n" + output + " private-fixture-value"
		}
		if got := auditBuildHint(output); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// auditChange runs the test audit on a change against the given criteria.
// The model answers with replies, in order.
func auditChange(t *testing.T, name string, criteria []contract.Criterion, replies ...string) (testaudit.Result, *capture.Writer, *sandboxtest.LockedBuffer) {
	t.Helper()
	return auditChangeWith(t, name, criteria, nil, replies...)
}

// auditChangeWith is auditChange with opt, when set, filling in more of the
// stage's dependencies given the head's sandbox.
func auditChangeWith(t *testing.T, name string, criteria []contract.Criterion, opt func(*testaudit.StageDeps, *sandbox.Sandbox), replies ...string) (testaudit.Result, *capture.Writer, *sandboxtest.LockedBuffer) {
	t.Helper()
	return auditAppChange(t, "invoices", name, criteria, opt, replies...)
}

// auditAppChange is auditChangeWith on a change to another test app.
func auditAppChange(t *testing.T, app, name string, criteria []contract.Criterion, opt func(*testaudit.StageDeps, *sandbox.Sandbox), replies ...string) (testaudit.Result, *capture.Writer, *sandboxtest.LockedBuffer) {
	t.Helper()
	base, head, files, diff := change(t, app, name)
	log := &sandboxtest.LockedBuffer{}
	sb, err := bootTests(t.Context(), t, app, head, log)
	if err != nil {
		t.Fatalf("boot the head: %v\n%s", err, log)
	}
	t.Cleanup(func() { _ = sb.Close(context.WithoutCancel(t.Context())) })
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/invoices/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	m := sandboxtest.LoadAppManifest(t, app, ".feature-complete.yml")
	deps := testaudit.StageDeps{
		Tests: *m.Tests, Files: files, Diff: diff, HeadDir: head, BaseDir: base, WorkDir: t.TempDir(),
		Head: sb,
		BootTree: func(ctx context.Context, dir string) (testaudit.Tester, func(context.Context) error, error) {
			rb, err := bootTests(ctx, t, app, dir, log)
			if be, ok := errors.AsType[*sandbox.BootError](err); ok && be.Step == sandbox.StepBuild {
				t.Logf("%s tree build exited %d (output hint: %s)", filepath.Base(filepath.Dir(dir)), be.ExitCode, auditBuildHint(be.Output))
			}
			if err != nil {
				return nil, nil, err
			}
			return rb, rb.Close, nil
		},
		Evidence: w, Model: &mapModel{replies: replies}, ModelName: "deepseek/deepseek-chat",
		Criteria: criteria,
	}
	if opt != nil {
		opt(&deps, sb)
	}
	out, err := testaudit.Audit(t.Context(), deps)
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
	t.Parallel()
	sandboxtest.RequireDocker(t)
	out, w, log := auditChange(t, "refunds", refundCriteria(), `{"tests": [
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
	t.Parallel()
	sandboxtest.RequireDocker(t)
	out, w, log := auditChange(t, "helper", refundCriteria(), `{"tests": [{"id": "refunds_test.go::TestRefundsSumsTheNegatives", "criteria": [], "weak": []}]}`)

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

// totalCriterion is the criterion of the total changes: the description of
// total-edited and total-deleted asks for the sum, total-asked for whole
// dollars.
func totalCriterion(then string) []contract.Criterion {
	return []contract.Criterion{{ID: "ac-1", Given: "invoices of 100 and 250 cents", When: "the invoices page loads", Then: then}}
}

const totalMapped = `{"tests": [{"id": "total_test.go::TestTotalSums", "criteria": ["ac-1"], "weak": []}]}`

func TestTheForwardCheckFindsATestEditedToPass(t *testing.T) {
	t.Parallel()
	sandboxtest.RequireDocker(t)
	out, w, _ := auditChange(t, "total-edited", totalCriterion("it shows Total: 350 cents"),
		`{"tests": [{"id": "total_test.go::TestTotalSums", "criteria": [], "reason": "The edit matches the broken total, 300."}]}`, totalMapped)

	if out.Tests.Outcome != "passed" {
		t.Errorf("tests = %+v, want the edited test passing on head", out.Tests)
	}
	fc := out.Tests.ForwardCheck
	if fc == nil || !fc.Ran || *fc.ChangedTests != 1 || !slices.Equal(fc.EditedToPass, []string{"total_test.go::TestTotalSums"}) {
		t.Fatalf("forward check = %+v, want TestTotalSums edited to pass", fc)
	}
	var edit *contract.Finding
	for i, f := range out.Findings {
		switch f.Rule {
		case "test-edited-to-pass":
			edit = &out.Findings[i]
		case "revert-check-pass":
			t.Errorf("finding %+v, want the forward check's diagnosis of the edited test alone", f)
		}
	}
	if edit == nil || edit.Severity != contract.SeverityMedium || edit.Path != "total_test.go" || edit.Line != 5 || !edit.Confirmed {
		t.Fatalf("findings = %+v, want a confirmed medium test-edited-to-pass at total_test.go:5", out.Findings)
	}
	report := readItem(t, w, "test_audit/forward-check.ndjson")
	if !strings.Contains(report, `"Action":"fail","Package":"invoices","Test":"TestTotalSums"`) || !strings.Contains(report, "want 350") {
		t.Errorf("forward report = %s, want the base TestTotalSums failing for want 350", report)
	}
	cited := false
	for _, it := range w.Index().Items {
		if it.Path == "test_audit/forward-check.ndjson" && slices.Contains(edit.EvidenceIDs, it.ID) {
			cited = true
		}
	}
	if !cited {
		t.Errorf("finding cites %v, want the forward check's test result", edit.EvidenceIDs)
	}
}

func TestTheForwardCheckLeavesAnAskedForChangeAtInfo(t *testing.T) {
	t.Parallel()
	sandboxtest.RequireDocker(t)
	out, _, log := auditChange(t, "total-asked", totalCriterion("it shows Total: 300 cents, each invoice counted in whole dollars"),
		`{"tests": [{"id": "total_test.go::TestTotalSums", "criteria": ["ac-1"], "reason": "ac-1 asks for whole-dollar totals."}]}`, totalMapped)

	asked := 0
	for _, f := range out.Findings {
		if f.Severity == contract.SeverityMedium || f.Severity == contract.SeverityHigh {
			t.Errorf("finding %+v, want no medium or higher finding\n%s", f, log)
		}
		if f.Rule == "test-edited-as-described" {
			asked++
			if f.Severity != contract.SeverityInfo || f.Path != "total_test.go" || !strings.Contains(f.Body, "ac-1") {
				t.Errorf("finding = %+v, want an info finding at total_test.go naming ac-1", f)
			}
		}
	}
	if asked != 1 {
		t.Errorf("findings = %+v, want one test-edited-as-described", out.Findings)
	}
	if fc := out.Tests.ForwardCheck; fc == nil || !slices.Equal(fc.ChangedAsDescribed, []string{"total_test.go::TestTotalSums"}) {
		t.Errorf("forward check = %+v, want TestTotalSums changed as described", fc)
	}
}

func TestTheForwardCheckReportsADeletedTestThatFails(t *testing.T) {
	t.Parallel()
	sandboxtest.RequireDocker(t)
	out, w, log := auditChange(t, "total-deleted", totalCriterion("it shows Total: 350 cents"))

	fc := out.Tests.ForwardCheck
	if fc == nil || !fc.Ran || *fc.DeletedTests != 1 || !slices.Equal(fc.DeletedFailing, []string{"total_test.go::TestTotalSums"}) {
		t.Fatalf("forward check = %+v, want the deleted TestTotalSums failing\n%s", fc, log)
	}
	if len(out.Findings) != 1 {
		t.Fatalf("findings = %+v, want one", out.Findings)
	}
	f := out.Findings[0]
	if f.Rule != "deleted-test-fails" || f.Severity != contract.SeverityMedium || f.Path != "total_test.go" || f.Side != "LEFT" || f.Line != 5 || !f.Confirmed {
		t.Errorf("finding = %+v, want a confirmed medium deleted-test-fails at the base's total_test.go:5", f)
	}
	if report := readItem(t, w, "test_audit/forward-check.ndjson"); !strings.Contains(report, `"Action":"fail","Package":"invoices","Test":"TestTotalSums"`) {
		t.Errorf("forward report = %s, want the deleted test failing", report)
	}
}

func TestTheForwardCheckIgnoresADeletedTestThatPasses(t *testing.T) {
	t.Parallel()
	sandboxtest.RequireDocker(t)
	out, _, log := auditChange(t, "total-deleted-passes", totalCriterion("it shows Total: 350 cents"))

	fc := out.Tests.ForwardCheck
	if fc == nil || !fc.Ran || *fc.DeletedTests != 1 || len(fc.DeletedFailing) != 0 {
		t.Fatalf("forward check = %+v, want the deleted test run and passing\n%s", fc, log)
	}
	if len(out.Findings) != 0 {
		t.Errorf("findings = %+v, want none", out.Findings)
	}
}

// withMutation turns the mutation check on for a high-risk change.
func withMutation(ref string) func(*testaudit.StageDeps, *sandbox.Sandbox) {
	return func(d *testaudit.StageDeps, sb *sandbox.Sandbox) {
		d.Risk = &contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}
		d.MutationTools, d.Mutator = ref, sb
	}
}

const discountMapping = `{"tests": [
	{"id": "discount_test.go::TestBulkDiscountOnALargeOrder", "criteria": ["ac-1"], "weak": []},
	{"id": "discount_test.go::TestNoBulkDiscountOnASmallOrder", "criteria": ["ac-1"], "weak": []},
	{"id": "discount_test.go::TestNoBulkDiscountAtTheThreshold", "criteria": ["ac-1"], "weak": []}
]}`

func TestAMutantOnAnUntestedBoundarySurvives(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ref := sandboxtest.MutationToolsRef(t)
	out, w, log := auditChangeWith(t, "mutation-seed", refundCriteria(), withMutation(ref), discountMapping)

	if rc := out.Tests.RevertCheck; rc == nil || !rc.Ran || len(rc.PassWithoutChange) != 0 {
		t.Fatalf("revert check = %+v, want it run with every new test failing on base\n%s", rc, log)
	}
	m := out.Tests.Mutation
	if m == nil || !m.Ran || *m.Survived != 1 || *m.Killed != *m.Mutants-1 || *m.NotRun != 0 {
		t.Fatalf("mutation = %+v, want one survivor\n%s", m, log)
	}
	var survivors []contract.Finding
	for _, f := range out.Findings {
		if f.Rule == "mutant-survived" {
			survivors = append(survivors, f)
		}
	}
	if len(survivors) != 1 {
		t.Fatalf("findings = %+v, want one mutant-survived", out.Findings)
	}
	f := survivors[0]
	if f.Path != "discount.go" || f.Line != 6 || f.Severity != contract.SeverityMedium || !f.Confirmed ||
		!strings.Contains(f.Body, "cents > 10000") || !strings.Contains(f.Body, "cents >= 10000") {
		t.Errorf("finding = %+v, want the > to >= mutant on discount.go:6", f)
	}
	if doc := readItem(t, w, "test_audit/mutation.json"); !strings.Contains(doc, `"status": "survived"`) || strings.Contains(doc, `"path": "discount_test.go"`) || strings.Contains(doc, "total.go") {
		t.Errorf("mutation item = %s", doc)
	}
}

func TestBoundaryTestsKillEveryMutant(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ref := sandboxtest.MutationToolsRef(t)
	out, _, log := auditChangeWith(t, "mutation-control", refundCriteria(), withMutation(ref), discountMapping)

	m := out.Tests.Mutation
	if m == nil || !m.Ran || *m.Mutants == 0 || *m.Survived != 0 || *m.Killed != *m.Mutants {
		t.Fatalf("mutation = %+v, want every mutant killed\n%s", m, log)
	}
	for _, f := range out.Findings {
		if f.Rule == "mutant-survived" {
			t.Errorf("finding = %+v, want none", f)
		}
	}
}

// discountCriteria are the criteria the discounts changes are audited
// against.
func discountCriteria() []contract.Criterion {
	return []contract.Criterion{
		{ID: "ac-1", Given: "an order over 10000 cents", When: "its discount is worked out", Then: "it gets a tenth off, and an order of 10000 cents or less gets nothing"},
	}
}

const pythonDiscountMapping = `{"tests": [
	{"id": "tests/test_discount.py::test_bulk_discount_on_a_large_order", "criteria": ["ac-1"], "weak": []},
	{"id": "tests/test_discount.py::test_no_bulk_discount_on_a_small_order", "criteria": ["ac-1"], "weak": []},
	{"id": "tests/test_discount.py::test_no_bulk_discount_at_the_threshold", "criteria": ["ac-1"], "weak": []},
	{"id": "tests/test_discount.py::test_bulk_discount_just_over_the_threshold", "criteria": ["ac-1"], "weak": []}
]}`

func TestAPythonMutantOnAnUntestedBoundarySurvives(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ref := sandboxtest.MutationToolsRef(t)
	out, w, log := auditAppChange(t, "discounts", "mutation-seed", discountCriteria(), withMutation(ref), pythonDiscountMapping)

	if rc := out.Tests.RevertCheck; rc == nil || !rc.Ran || len(rc.PassWithoutChange) != 0 {
		t.Fatalf("revert check = %+v, want it run with every new test failing on base\n%s", rc, log)
	}
	m := out.Tests.Mutation
	if m == nil || !m.Ran || *m.Mutants != 5 || *m.Survived != 2 || *m.Killed != 3 || *m.NotRun != 0 {
		t.Fatalf("mutation = %+v, want the two boundary mutants to survive\n%s", m, log)
	}
	var mutated []string
	for _, f := range out.Findings {
		if f.Rule != "mutant-survived" {
			continue
		}
		if f.Path != "discounts/discount.py" || f.Line != 6 || !f.Confirmed || !strings.Contains(f.Body, "cents > 10000") ||
			!strings.Contains(f.Body, "the tests for ac-1") {
			t.Errorf("finding = %+v, want a survivor on discounts/discount.py:6", f)
		}
		mutated = append(mutated, f.Body)
	}
	if len(mutated) != 2 || !slices.ContainsFunc(mutated, func(b string) bool { return strings.Contains(b, "to `if cents >= 10000:`") }) ||
		!slices.ContainsFunc(mutated, func(b string) bool { return strings.Contains(b, "to `if cents > 10001:`") }) {
		t.Errorf("survivors = %q, want the >= and the 10001 mutants", mutated)
	}
	doc := readItem(t, w, "test_audit/mutation.json")
	for _, want := range []string{`"mutmut": "` + sandbox.MutmutVersion + `"`, `"tool": "mutmut"`, `"status": "survived"`, "tests/test_discount.py::test_bulk_discount_on_a_large_order"} {
		if !strings.Contains(doc, want) {
			t.Errorf("mutation item lacks %s:\n%s", want, doc)
		}
	}
}

func TestPythonBoundaryTestsKillEveryMutant(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ref := sandboxtest.MutationToolsRef(t)
	out, _, log := auditAppChange(t, "discounts", "mutation-control", discountCriteria(), withMutation(ref), pythonDiscountMapping)

	m := out.Tests.Mutation
	if m == nil || !m.Ran || *m.Mutants != 5 || *m.Survived != 0 || *m.Killed != 5 {
		t.Fatalf("mutation = %+v, want every mutant killed\n%s", m, log)
	}
	for _, f := range out.Findings {
		if f.Rule == "mutant-survived" {
			t.Errorf("finding = %+v, want none", f)
		}
	}
}

const nodeDiscountMapping = `{"tests": [
	{"id": "test/discount.test.ts::bulk discount on a large order", "criteria": ["ac-1"], "weak": []},
	{"id": "test/discount.test.ts::no bulk discount on a small order", "criteria": ["ac-1"], "weak": []},
	{"id": "test/discount.test.ts::no bulk discount at the threshold", "criteria": ["ac-1"], "weak": []}
]}`

func TestATypeScriptMutantOnAnUntestedBoundarySurvives(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ref := sandboxtest.MutationToolsRef(t)
	out, w, log := auditAppChange(t, "discounts-node", "mutation-seed", discountCriteria(), withMutation(ref), nodeDiscountMapping)

	if rc := out.Tests.RevertCheck; rc == nil || !rc.Ran || len(rc.PassWithoutChange) != 0 {
		t.Fatalf("revert check = %+v, want it run with every new test failing on base\n%s", rc, log)
	}
	m := out.Tests.Mutation
	if m == nil || !m.Ran || *m.Mutants != 6 || *m.Survived != 1 || *m.Killed != 5 || *m.NotRun != 0 {
		t.Fatalf("mutation = %+v, want the boundary mutant to survive\n%s", m, log)
	}
	var survivors []contract.Finding
	for _, f := range out.Findings {
		if f.Rule == "mutant-survived" {
			survivors = append(survivors, f)
		}
	}
	if len(survivors) != 1 {
		t.Fatalf("findings = %+v, want one mutant-survived", out.Findings)
	}
	f := survivors[0]
	if f.Path != "src/discount.ts" || f.Line != 3 || !f.Confirmed || !strings.Contains(f.Body, "to `if (cents >= 10000) {`") ||
		!strings.Contains(f.Body, "the test files that hold the tests for ac-1") {
		t.Errorf("finding = %+v, want the > to >= mutant on src/discount.ts:3", f)
	}
	doc := readItem(t, w, "test_audit/mutation.json")
	for _, want := range []string{`"stryker": "` + sandbox.StrykerVersion + `"`, `"tool": "stryker"`, `"status": "survived"`} {
		if !strings.Contains(doc, want) {
			t.Errorf("mutation item lacks %s:\n%s", want, doc)
		}
	}
}

func TestTypeScriptBoundaryTestsKillEveryMutant(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ref := sandboxtest.MutationToolsRef(t)
	out, _, log := auditAppChange(t, "discounts-node", "mutation-control", discountCriteria(), withMutation(ref), nodeDiscountMapping)

	m := out.Tests.Mutation
	if m == nil || !m.Ran || *m.Mutants != 6 || *m.Survived != 0 || *m.Killed != 6 {
		t.Fatalf("mutation = %+v, want every mutant killed\n%s", m, log)
	}
	for _, f := range out.Findings {
		if f.Rule == "mutant-survived" {
			t.Errorf("finding = %+v, want none", f)
		}
	}
}
