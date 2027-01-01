package testaudit_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

// fakeTester answers each Test call with the next run and records the
// extra arguments.
type fakeTester struct {
	runs  []sandbox.TestRun
	err   error
	calls [][]string
	got   []time.Duration
}

func (f *fakeTester) Test(_ context.Context, extra []string, timeout time.Duration) (sandbox.TestRun, error) {
	f.calls = append(f.calls, extra)
	f.got = append(f.got, timeout)
	if f.err != nil {
		return sandbox.TestRun{}, f.err
	}
	run := f.runs[0]
	f.runs = f.runs[1:]
	return run, nil
}

const stageDiff = `diff --git a/x_test.go b/x_test.go
--- a/x_test.go
+++ b/x_test.go
@@ -1,3 +1,9 @@
 package x
 import "testing"
 func TestOld(t *testing.T) {}
+func TestA(t *testing.T) {}
+
+func TestB(t *testing.T) {}
+
+func TestC(t *testing.T) {}
+
`

const headOut = ` Container fc-x-tests-run Creating
{"Action":"pass","Package":"m","Test":"TestOld"}
{"Action":"pass","Package":"m","Test":"TestA"}
{"Action":"pass","Package":"m","Test":"TestB"}
{"Action":"pass","Package":"m","Test":"TestC"}
{"Action":"pass","Package":"m"}
`

const revertOut = `{"Action":"fail","Package":"m","Test":"TestA"}
{"Action":"pass","Package":"m","Test":"TestB"}
{"Action":"fail","Package":"m","Test":"TestC"}
{"Action":"fail","Package":"m"}
`

type stage struct {
	deps   testaudit.StageDeps
	head   *fakeTester
	revert *fakeTester
	booted []string
	// treeX and treeTest are the revert tree's files, read as it boots:
	// the check removes the tree when it ends.
	treeX, treeTest string
	closed          int
	model           *mapModel
	writer          *capture.Writer
	bootErr         error
}

func newStage(t *testing.T) *stage {
	t.Helper()
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	src := "package x\nimport \"testing\"\nfunc TestOld(t *testing.T) {}\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n\nfunc TestC(t *testing.T) {}\n\n"
	s := &stage{
		head:   &fakeTester{runs: []sandbox.TestRun{{Output: []byte(headOut)}}},
		revert: &fakeTester{runs: []sandbox.TestRun{{Output: []byte(revertOut), Exit: 1}}},
		model: &mapModel{replies: []string{`{"tests": [
			{"id": "x_test.go::TestA", "criteria": ["ac-1"], "weak": []},
			{"id": "x_test.go::TestB", "criteria": ["ac-1"], "weak": [{"pattern": "mocks_unit", "line": 6, "reason": "It mocks the exporter."}]},
			{"id": "x_test.go::TestC", "criteria": [], "weak": []}
		]}`}},
		writer: w,
	}
	timeout := contract.Duration("90s")
	s.deps = testaudit.StageDeps{
		Tests:   contract.TestsConfig{Command: "docker compose run --rm tests go test -json ./...", Timeout: timeout},
		Files:   []contract.ChangedFile{{Path: "x.go", Status: "modified"}, {Path: "x_test.go", Status: "modified"}},
		Diff:    stageDiff,
		HeadDir: writeTree(t, map[string]string{"go.mod": "module m\n", "x.go": "package x // head\n", "x_test.go": src}),
		BaseDir: writeTree(t, map[string]string{"go.mod": "module m\n", "x.go": "package x // base\n", "x_test.go": "package x\n"}),
		WorkDir: t.TempDir(),
		Head:    s.head,
		BootTree: func(_ context.Context, dir string) (testaudit.Tester, func(context.Context) error, error) {
			s.booted = append(s.booted, dir)
			if s.bootErr != nil {
				return nil, nil, s.bootErr
			}
			if b, err := os.ReadFile(filepath.Join(dir, "x.go")); err == nil {
				s.treeX = string(b)
			}
			if b, err := os.ReadFile(filepath.Join(dir, "x_test.go")); err == nil {
				s.treeTest = string(b)
			}
			return s.revert, func(context.Context) error { s.closed++; return nil }, nil
		},
		Evidence:  w,
		Model:     s.model,
		ModelName: "deepseek/deepseek-chat",
		Criteria:  mapCriteria(),
	}
	return s
}

func TestTheStageRunsTheSuiteTheRevertCheckAndTheMapping(t *testing.T) {
	s := newStage(t)
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	tests := out.Tests
	if tests.Command != s.deps.Tests.Command || tests.Outcome != "passed" || *tests.Passed != 4 {
		t.Errorf("tests = %+v, want the suite passed with 4", tests)
	}
	if s.head.calls[0] != nil || s.head.got[0] != 90*time.Second {
		t.Errorf("head ran with %v and %v, want the whole suite with tests.timeout", s.head.calls[0], s.head.got[0])
	}

	if len(s.booted) != 1 || s.closed != 1 {
		t.Fatalf("revert sandbox booted %v and closed %d times, want once each", s.booted, s.closed)
	}
	if s.treeX != "package x // base\n" {
		t.Errorf("revert tree x.go = %q, want base source", s.treeX)
	}
	if !strings.Contains(s.treeTest, "TestC") {
		t.Errorf("revert tree x_test.go = %q, want the head test file", s.treeTest)
	}
	if !slices.Equal(s.revert.calls[0], []string{"-run", "^(TestA|TestB|TestC)$"}) {
		t.Errorf("revert ran with %v, want only the new tests", s.revert.calls[0])
	}

	rc := tests.RevertCheck
	if rc == nil || !rc.Ran || *rc.NewTests != 3 || !slices.Equal(rc.PassWithoutChange, []string{"x_test.go::TestB"}) {
		t.Fatalf("revert check = %+v, want TestB passing without the change", rc)
	}
	if !slices.Equal(tests.UntestedCriteria, []string{"ac-2", "ac-3"}) {
		t.Errorf("untested = %v, want ac-2 and ac-3", tests.UntestedCriteria)
	}
	if !slices.Equal(out.Mapping.Criteria["x_test.go::TestA"], []string{"ac-1"}) {
		t.Errorf("mapping = %v, want TestA on ac-1", out.Mapping.Criteria)
	}

	if len(out.Findings) != 2 {
		t.Fatalf("findings = %+v, want the revert check's and the weak test's", out.Findings)
	}
	rev, weak := out.Findings[0], out.Findings[1]
	if rev.ID != "f-1" || rev.Rule != "revert-check-pass" || rev.Line != 6 || weak.ID != "f-2" || weak.Rule != "weak-test" {
		t.Errorf("findings = %+v, want f-1 revert-check-pass at line 6, then f-2 weak-test", out.Findings)
	}

	idx := s.writer.Index()
	byPath := map[string]contract.EvidenceItem{}
	for _, it := range idx.Items {
		byPath[it.Path] = it
	}
	for path, want := range map[string]contract.EvidenceKind{
		"test_audit/suite.log":           contract.EvidenceLog,
		"test_audit/suite.ndjson":        contract.EvidenceTestResult,
		"test_audit/revert-check.log":    contract.EvidenceLog,
		"test_audit/revert-check.ndjson": contract.EvidenceTestResult,
	} {
		it, ok := byPath[path]
		if !ok || it.Kind != want || it.Stage != contract.StageTestAudit {
			t.Errorf("evidence %s = %+v, want a %s item of the test audit", path, it, want)
		}
	}
	if rev.EvidenceIDs[0] != byPath["test_audit/revert-check.ndjson"].ID {
		t.Errorf("revert finding cites %v, want the revert check's report", rev.EvidenceIDs)
	}
	_, report, err := s.writer.Read(byPath["test_audit/suite.ndjson"].ID)
	if err != nil || strings.Contains(string(report), "Container") || !strings.Contains(string(report), `"Test":"TestC"`) || strings.Count(string(report), "\n") != 5 {
		t.Errorf("suite report = %q, %v: want only the go test events, one a line", report, err)
	}
	if _, transcript, err := s.writer.Read(byPath["test_audit/suite.log"].ID); err != nil || string(transcript) != headOut {
		t.Errorf("suite transcript = %q, %v: want the whole output", transcript, err)
	}
	if usage := out.Usage; usage.InputTokens != 10 {
		t.Errorf("usage = %+v, want the mapping's", usage)
	}
	// deepseek/deepseek-chat has no list price here, so its call is
	// recorded as unpriced rather than given a made-up cost.
	if got := out.Spend; got.ModelCalls != 1 || got.UnpricedCalls != 1 || got.CostUSD != 0 || got.InputTokens != 10 {
		t.Errorf("spend = %+v, want one unpriced call", got)
	}
}

func TestAFailingSuiteCitesItsReport(t *testing.T) {
	s := newStage(t)
	s.head.runs[0] = sandbox.TestRun{Output: []byte(strings.Replace(headOut, `"pass","Package":"m","Test":"TestOld"`, `"fail","Package":"m","Test":"TestOld"`, 1)), Exit: 1}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	f := out.Findings[0]
	if f.Rule != "suite-failed" || f.ID != "f-1" {
		t.Fatalf("findings = %+v, want the suite's first", out.Findings)
	}
	if f.Path != "x_test.go" || f.Line != 3 {
		t.Errorf("suite finding at %s:%d, want the failing test in the head checkout, x_test.go:3", f.Path, f.Line)
	}
	var report string
	for _, it := range s.writer.Index().Items {
		if it.Path == "test_audit/suite.ndjson" {
			report = it.ID
		}
	}
	if !slices.Equal(f.EvidenceIDs, []string{report}) {
		t.Errorf("suite finding cites %v, want the report %s", f.EvidenceIDs, report)
	}
}

func TestOutputWithoutAReportIsKeptAsALogOnly(t *testing.T) {
	s := newStage(t)
	s.head.runs[0] = sandbox.TestRun{Output: []byte("npm ERR! missing script: test\n"), Exit: 1}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, it := range s.writer.Index().Items {
		paths = append(paths, it.Path)
	}
	if !slices.Equal(paths, []string{"test_audit/suite.log"}) {
		t.Errorf("evidence = %v, want only the transcript", paths)
	}
	if out.Tests.Outcome != "failed" || out.Tests.RevertCheck.Ran || len(s.booted) != 0 {
		t.Errorf("tests = %+v, booted %v: want failed, and no revert check with no new tests run", out.Tests, s.booted)
	}
	if !strings.Contains(out.Tests.RevertCheck.SkippedReason, "no new tests ran") {
		t.Errorf("revert check = %+v", out.Tests.RevertCheck)
	}
}

func TestATreeThatDoesNotBootSkipsTheRevertCheck(t *testing.T) {
	s := newStage(t)
	s.bootErr = &sandbox.BootError{Step: sandbox.StepBuild, ExitCode: 1, Output: "undefined: helper"}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	rc := out.Tests.RevertCheck
	if rc.Ran || !strings.Contains(rc.SkippedReason, "does not build") || !strings.Contains(rc.SkippedReason, "build") {
		t.Fatalf("revert check = %+v, want skipped because the tree does not build", rc)
	}
	for _, f := range out.Findings {
		if f.Rule == "revert-check-pass" {
			t.Errorf("finding %+v from a skipped check", f)
		}
	}
}

func TestNewTestsThatCannotBeReadSkipTheRevertCheck(t *testing.T) {
	s := newStage(t)
	if err := os.WriteFile(filepath.Join(s.deps.HeadDir, "x_test.go"), []byte("package x\nfunc TestA(t *testing.T) {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if rc := out.Tests.RevertCheck; rc.Ran || !strings.Contains(rc.SkippedReason, "could not read the new tests") || !strings.Contains(rc.SkippedReason, "x_test.go") {
		t.Fatalf("revert check = %+v, want skipped naming the file", rc)
	}
}

func TestARevertSandboxThatWillNotCloseIsAnError(t *testing.T) {
	s := newStage(t)
	boot := s.deps.BootTree
	s.deps.BootTree = func(ctx context.Context, dir string) (testaudit.Tester, func(context.Context) error, error) {
		tester, _, err := boot(ctx, dir)
		return tester, func(context.Context) error { return errors.New("compose down failed") }, err
	}
	if _, err := testaudit.Audit(t.Context(), s.deps); err == nil || !strings.Contains(err.Error(), "compose down failed") {
		t.Fatalf("err = %v, want the close failure", err)
	}
}

func TestARevertRunThatFailsToStartIsAnErrorAndStillCloses(t *testing.T) {
	s := newStage(t)
	s.revert.err = errors.New("docker died")
	if _, err := testaudit.Audit(t.Context(), s.deps); err == nil || !strings.Contains(err.Error(), "docker died") {
		t.Fatalf("err = %v, want the run failure", err)
	}
	if s.closed != 1 {
		t.Errorf("closed %d times, want the revert sandbox closed anyway", s.closed)
	}
}

func TestASuiteStoppedAtItsTimeoutIsAnError(t *testing.T) {
	s := newStage(t)
	s.head.runs[0] = sandbox.TestRun{Output: []byte(`{"Action":"run","Package":"m","Test":"TestOld"}`), TimedOut: true}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if out.Tests.Outcome != "error" {
		t.Fatalf("tests = %+v, want error", out.Tests)
	}
	for _, it := range s.writer.Index().Items {
		if it.Path == "test_audit/suite.log" && !strings.Contains(it.Alt, "stopped at the timeout") {
			t.Errorf("alt = %q, want the timeout named", it.Alt)
		}
	}
}

func TestASandboxThatIsUnavailableIsAnError(t *testing.T) {
	s := newStage(t)
	s.bootErr = &sandbox.UnavailableError{Err: errors.New("docker is not reachable")}
	if _, err := testaudit.Audit(t.Context(), s.deps); err == nil || !strings.Contains(err.Error(), "docker is not reachable") {
		t.Fatalf("err = %v, want the sandbox failure", err)
	}
}

func TestTheRevertCheckOffOrWithoutABaseIsSkipped(t *testing.T) {
	off := false
	for name, change := range map[string]func(*testaudit.StageDeps){
		"tests.revert_check is off": func(d *testaudit.StageDeps) { d.Tests.RevertCheck = &off },
		"no base checkout":          func(d *testaudit.StageDeps) { d.BaseDir = "" },
	} {
		s := newStage(t)
		change(&s.deps)
		out, err := testaudit.Audit(t.Context(), s.deps)
		if err != nil {
			t.Fatal(err)
		}
		if rc := out.Tests.RevertCheck; rc.Ran || rc.SkippedReason != name || len(s.booted) != 0 {
			t.Errorf("%s: revert check = %+v, booted %v", name, rc, s.booted)
		}
	}
}

// A resumed run audits again with the same work folder. Each check builds
// its tree in a fresh folder under it, so the second build does not fail on
// the folder the first check left and skip the check.
func TestTheRevertCheckBuildsItsTreeAgainOnTheSameWorkDir(t *testing.T) {
	s := newStage(t)
	for i := 1; i <= 2; i++ {
		s.head.runs = []sandbox.TestRun{{Output: []byte(headOut)}}
		s.revert.runs = []sandbox.TestRun{{Output: []byte(revertOut), Exit: 1}}
		s.model.requests = nil
		w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		s.deps.Evidence, s.writer = w, w
		out, err := testaudit.Audit(t.Context(), s.deps)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if rc := out.Tests.RevertCheck; !rc.Ran || strings.Contains(rc.SkippedReason, "could not build") {
			t.Fatalf("run %d: revert check = %+v, want it run, not skipped over its folder", i, rc)
		}
	}
	if len(s.booted) != 2 || s.booted[0] == s.booted[1] {
		t.Errorf("booted %v, want two different tree folders", s.booted)
	}
}

func TestAHeadRunThatFailsToStartIsAnError(t *testing.T) {
	s := newStage(t)
	s.head.err = errors.New("docker vanished")
	if _, err := testaudit.Audit(t.Context(), s.deps); err == nil || !strings.Contains(err.Error(), "docker vanished") {
		t.Fatalf("err = %v, want the run failure", err)
	}
}

func TestTheDefaultTimeoutApplies(t *testing.T) {
	s := newStage(t)
	s.deps.Tests.Timeout = ""
	if _, err := testaudit.Audit(t.Context(), s.deps); err != nil {
		t.Fatal(err)
	}
	if s.head.got[0] != contract.DefaultTestsTimeout || s.revert.got[0] != contract.DefaultTestsTimeout {
		t.Errorf("timeouts = %v and %v, want the default %v", s.head.got, s.revert.got, contract.DefaultTestsTimeout)
	}
}

func TestOtherLanguagesNameTheirFilesForTheRevertRun(t *testing.T) {
	s := newStage(t)
	junit := func(outcome string) []byte {
		return []byte("tests-1 | collected 2 items\n<testsuite><testcase classname=\"tests.test_export\" name=\"test_headers\">" + outcome +
			"</testcase><testcase classname=\"tests.test_export\" name=\"test_rows\"/></testsuite>\ntests-1 exited with code 0\n")
	}
	s.head.runs[0] = sandbox.TestRun{Output: junit("")}
	s.revert.runs[0] = sandbox.TestRun{Output: junit("<failure/>"), Exit: 1}
	s.deps.Files = []contract.ChangedFile{{Path: "tests/test_export.py", Status: "added"}}
	s.deps.Diff = "+++ b/tests/test_export.py\n@@ -0,0 +1,2 @@\n+def test_headers():\n+    assert True\n"
	s.deps.HeadDir = writeTree(t, map[string]string{"tests/test_export.py": "def test_headers():\n    assert True\n"})
	s.model.replies = []string{`{"tests": []}`}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.revert.calls[0], []string{"./tests/test_export.py"}) {
		t.Errorf("revert ran with %v, want the test file", s.revert.calls[0])
	}
	if rc := out.Tests.RevertCheck; !rc.Ran || *rc.NewTests != 2 || !slices.Equal(rc.PassWithoutChange, []string{"tests/test_export.py::test_rows"}) {
		t.Errorf("revert check = %+v", rc)
	}
	var paths []string
	for _, it := range s.writer.Index().Items {
		paths = append(paths, it.Path)
	}
	if !slices.Contains(paths, "test_audit/suite.xml") || !slices.Contains(paths, "test_audit/revert-check.xml") {
		t.Errorf("evidence = %v, want JUnit reports", paths)
	}
	for _, it := range s.writer.Index().Items {
		if it.Path != "test_audit/suite.xml" {
			continue
		}
		_, data, err := s.writer.Read(it.ID)
		if err != nil || it.MediaType != "application/xml" || it.Subkind != "junit" ||
			!strings.HasPrefix(string(data), "<testsuite>") || !strings.HasSuffix(string(data), "</testsuite>") {
			t.Errorf("suite report = %+v %q, %v: want the XML alone", it, data, err)
		}
	}
}

// TestATestInAnotherLanguageThatPassesWithoutTheChangeIsAValidFinding runs
// a test that is not Go through the revert check. Its finding must carry a
// location the finding schema accepts, or fcx refuses the whole result.
func TestATestInAnotherLanguageThatPassesWithoutTheChangeIsAValidFinding(t *testing.T) {
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	const jsSource = "import { test, describe } from 'vitest'\n\ndescribe('export', () => {\n  test('answers the export request', async () => {\n    expect(true).toBe(true)\n  })\n})\n"
	jest := func(name string) func(string) []byte {
		return func(outcome string) []byte {
			return []byte(`<testsuites><testsuite name="export"><testcase classname="` + name + `" name="` + name +
				`" file="/app/tests/export.test.ts">` + outcome + `</testcase></testsuite></testsuites>`)
		}
	}
	for name, tc := range map[string]struct {
		file, source string
		report       func(string) []byte
		wantLine     int
	}{
		"a jest name found after its describe": {"tests/export.test.ts", jsSource, jest("export answers the export request"), 4},
		"a jest name not in the file":          {"tests/export.test.ts", jsSource, jest("renamed by a reporter"), 1},
		"a pytest case": {"tests/test_export.py", "import pytest\n\n\ndef test_rows():\n    assert True\n", func(outcome string) []byte {
			return []byte(`<testsuite><testcase classname="tests.test_export" name="test_rows">` + outcome + `</testcase></testsuite>`)
		}, 4},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			s.head.runs[0] = sandbox.TestRun{Output: tc.report("")}
			s.revert.runs[0] = sandbox.TestRun{Output: tc.report("")}
			s.deps.Files = []contract.ChangedFile{{Path: tc.file, Status: "added"}}
			s.deps.Diff = "+++ b/" + tc.file + "\n@@ -0,0 +1,1 @@\n+x\n"
			s.deps.HeadDir = writeTree(t, map[string]string{tc.file: tc.source})
			s.model.replies = []string{`{"tests": []}`}
			out, err := testaudit.Audit(t.Context(), s.deps)
			if err != nil {
				t.Fatal(err)
			}
			if rc := out.Tests.RevertCheck; !rc.Ran || len(rc.PassWithoutChange) != 1 {
				t.Fatalf("revert check = %+v, want one test passing without the change", rc)
			}
			if len(out.Findings) != 1 {
				t.Fatalf("findings = %+v, want the revert-check-pass finding", out.Findings)
			}
			f := out.Findings[0]
			if f.Rule != "revert-check-pass" || f.Path != tc.file || f.Line != tc.wantLine {
				t.Errorf("finding at %s:%d (%s), want %s:%d", f.Path, f.Line, f.Rule, tc.file, tc.wantLine)
			}
			raw, err := json.Marshal(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.Validate(contract.KindFinding, raw); err != nil {
				t.Errorf("finding %s is not schema-valid: %v", raw, err)
			}
		})
	}
}

// A test log or report over its size cap is left out and the audit carries
// on. Its findings still stand; one with nothing left to cite cannot be
// confirmed, and its body says why.
func TestEvidenceOverItsCapIsLeftOutAndTheAuditCarriesOn(t *testing.T) {
	failing := strings.Replace(headOut, `"pass","Package":"m","Test":"TestOld"`, `"fail","Package":"m","Test":"TestOld"`, 1)
	for name, tc := range map[string]struct {
		set       func(*capture.Caps)
		confirmed bool
		dropped   []string
	}{
		"the logs": {func(c *capture.Caps) { c.Log = 8 }, true,
			[]string{"test_audit/suite.log", "test_audit/revert-check.log"}},
		"the logs and the reports": {func(c *capture.Caps) { c.Log, c.Other = 8, 8 }, false,
			[]string{"test_audit/suite.log", "test_audit/suite.ndjson", "test_audit/revert-check.log", "test_audit/revert-check.ndjson"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			s.head.runs[0] = sandbox.TestRun{Output: []byte(failing), Exit: 1}
			caps := capture.DefaultCaps()
			tc.set(&caps)
			w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, caps)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			s.deps.Evidence, s.writer = w, w
			out, err := testaudit.Audit(t.Context(), s.deps)
			if err != nil {
				t.Fatalf("a drop failed the audit: %v", err)
			}
			rules := map[string]contract.Finding{}
			for _, f := range out.Findings {
				rules[f.Rule] = f
			}
			for _, rule := range []string{"suite-failed", "revert-check-pass"} {
				f, ok := rules[rule]
				if !ok || f.Confirmed != tc.confirmed || (len(f.EvidenceIDs) == 1) != tc.confirmed {
					t.Errorf("%s finding = %+v, want confirmed %v", rule, f, tc.confirmed)
				}
				if !tc.confirmed && !strings.Contains(f.Body, "left out") {
					t.Errorf("%s finding does not say its evidence was left out: %q", rule, f.Body)
				}
			}
			var dropped []string
			for _, d := range w.Index().Dropped {
				dropped = append(dropped, d.Path)
			}
			if !slices.Equal(dropped, tc.dropped) {
				t.Errorf("dropped %v, want %v", dropped, tc.dropped)
			}
		})
	}
}

// Only a drop carries on. Any other failure to record fails the audit.
func TestAWriteErrorThatIsNotADropFailsTheAudit(t *testing.T) {
	s := newStage(t)
	dir := t.TempDir()
	w, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	s.deps.Evidence = w
	if err := os.MkdirAll(filepath.Join(dir, "test_audit", "suite.log"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := testaudit.Audit(t.Context(), s.deps); err == nil {
		t.Error("a suite log that could not be written did not fail the audit")
	}
}

// A model reply that never fits the schema loses only the mapping: the
// suite and the revert check stand, and a finding says the tests were not
// mapped, so nobody reads the missing untested list as full coverage.
func TestAMappingReplyThatNeverFitsKeepsTheSuiteAndTheRevertCheck(t *testing.T) {
	s := newStage(t)
	s.model.replies = []string{`{"tests": [`, `{"tests": [`}
	s.deps.Model = s.model
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatalf("a bad mapping reply must not fail the audit: %v", err)
	}
	if out.Tests.Outcome != "passed" || out.Tests.RevertCheck == nil || !out.Tests.RevertCheck.Ran {
		t.Errorf("tests = %+v, want the suite and the revert check kept", out.Tests)
	}
	if len(out.Tests.UntestedCriteria) != 0 || len(out.Mapping.Criteria) != 0 {
		t.Errorf("untested = %v, mapping = %v: want neither, as nothing was mapped", out.Tests.UntestedCriteria, out.Mapping.Criteria)
	}
	if len(out.Findings) != 2 {
		t.Fatalf("findings = %+v, want the revert check's and the mapping's", out.Findings)
	}
	rev, mapped := out.Findings[0], out.Findings[1]
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(mapped)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindFinding, raw); err != nil {
		t.Errorf("invalid mapping finding: %v", err)
	}
	if rev.Rule != "revert-check-pass" || rev.ID != "f-1" {
		t.Errorf("first finding = %+v, want the revert check's", rev)
	}
	if mapped.ID != "f-2" || mapped.Rule != "mapping-failed" || mapped.Severity != contract.SeverityInfo ||
		mapped.Confirmed || mapped.Category != "tests" || mapped.Source != string(contract.StageTestAudit) {
		t.Errorf("mapping finding = %+v, want f-2, an unconfirmed info tests finding", mapped)
	}
	if !strings.Contains(mapped.Body, "does not match its schema") {
		t.Errorf("mapping finding body = %q, want the model error", mapped.Body)
	}
	if got := out.Spend; got.ModelCalls != 2 || got.InputTokens != 20 {
		t.Errorf("spend = %+v, want the mapping and correction counted", got)
	}
}

func TestACancelledMappingStillFailsTheAudit(t *testing.T) {
	s := newStage(t)
	ctx, cancel := context.WithCancel(t.Context())
	s.deps.Model = cancelModel{cancel: cancel}
	if _, err := testaudit.Audit(ctx, s.deps); err == nil {
		t.Fatal("a cancelled run must fail the audit, so it can resume")
	}
}

// cancelModel cancels the run as the mapping call starts.
type cancelModel struct{ cancel context.CancelFunc }

func (m cancelModel) Complete(ctx context.Context, _ model.Request) (model.Response, error) {
	m.cancel()
	return model.Response{}, ctx.Err()
}
