package testaudit_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

func run(exit int, id string, cases ...testaudit.Case) testaudit.Run {
	r := testaudit.Run{Exit: exit, Item: contract.EvidenceItem{ID: id}}
	if len(cases) > 0 {
		r.Report = testaudit.Report{Format: testaudit.FormatGoTestJSON, Cases: cases}
	}
	return r
}

func goCase(name string, o testaudit.Outcome) testaudit.Case {
	return testaudit.Case{Package: "m/export", Name: name, Outcome: o}
}

func TestAPassingSuiteIsPassedWithItsCounts(t *testing.T) {
	tests, findings := testaudit.Suite(t.TempDir(), "go test ./...", run(0, "ev-0001",
		goCase("TestA", testaudit.Passed), goCase("TestB", testaudit.Passed), goCase("TestC", testaudit.Skipped)))
	if tests.Command != "go test ./..." || tests.Outcome != "passed" {
		t.Fatalf("tests = %+v, want the command and passed", tests)
	}
	if *tests.Passed != 2 || *tests.Failed != 0 || *tests.Skipped != 1 {
		t.Errorf("counts = %d/%d/%d, want 2/0/1", *tests.Passed, *tests.Failed, *tests.Skipped)
	}
	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none", findings)
	}
}

func TestAFailingTestIsAMediumTestsFinding(t *testing.T) {
	tests, findings := testaudit.Suite(t.TempDir(), "go test ./...", run(1, "ev-0003",
		goCase("TestA", testaudit.Passed), goCase("TestLeaks_ghp_abcdefghijklmnopqrstuvwxyz0123456789", testaudit.Failed)))
	if tests.Outcome != "failed" || *tests.Failed != 1 {
		t.Fatalf("tests = %+v, want failed with one failure", tests)
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want one", findings)
	}
	f := findings[0]
	if f.ID != "f-1" || f.Severity != contract.SeverityMedium || f.Category != "tests" || f.Rule != "suite-failed" ||
		f.Source != "test_audit" || !f.Confirmed || !slices.Equal(f.EvidenceIDs, []string{"ev-0003"}) {
		t.Errorf("finding = %+v, want a confirmed medium tests finding citing the suite run", f)
	}
	if !strings.Contains(f.Title, "1 test fails") || !strings.Contains(f.Body, "m/export.TestLeaks") {
		t.Errorf("finding = %q / %q, want the count and the failing test", f.Title, f.Body)
	}
	if strings.Contains(f.Title+f.Body, "ghp_abcdef") {
		t.Errorf("finding leaks a token: %q / %q", f.Title, f.Body)
	}
}

func TestAFindingNamesAtMostTwentyFailingTests(t *testing.T) {
	var cases []testaudit.Case
	for i := range 25 {
		cases = append(cases, goCase(fmt.Sprintf("TestN%02d", i), testaudit.Failed))
	}
	_, findings := testaudit.Suite(t.TempDir(), "go test ./...", run(1, "ev-0001", cases...))
	body := findings[0].Body
	if !strings.Contains(body, "TestN19") || strings.Contains(body, "TestN20") || !strings.Contains(body, "and 5 more") {
		t.Fatalf("body = %q, want twenty names and a count of the rest", body)
	}
}

func TestAJUnitFailureIsNamedByItsClass(t *testing.T) {
	r := testaudit.Run{Exit: 1, Report: testaudit.Report{Format: testaudit.FormatJUnit, Cases: []testaudit.Case{
		{Class: "tests.test_export", Name: "test_rows", Outcome: testaudit.Failed},
		{File: "web/export.test.ts", Name: "writes headers", Outcome: testaudit.Failed},
	}}}
	_, findings := testaudit.Suite(t.TempDir(), "pytest", r)
	if !strings.Contains(findings[0].Body, "tests.test_export.test_rows, writes headers.") {
		t.Fatalf("body = %q, want the class-qualified name, then the bare name", findings[0].Body)
	}
}

func TestAFailedExitWithoutAReportIsStillFailed(t *testing.T) {
	tests, findings := testaudit.Suite(t.TempDir(), "npm test", run(2, "ev-0001"))
	if tests.Outcome != "failed" || tests.Passed != nil || tests.Failed != nil || tests.Skipped != nil {
		t.Fatalf("tests = %+v, want failed with no counts", tests)
	}
	if len(findings) != 1 || !strings.Contains(findings[0].Title, "exit 2") {
		t.Fatalf("findings = %+v, want one naming the exit code", findings)
	}
}

func TestAPassingExitWithAFailedCaseIsFailed(t *testing.T) {
	tests, findings := testaudit.Suite(t.TempDir(), "go test ./... || true", run(0, "ev-0001", goCase("TestA", testaudit.Failed)))
	if tests.Outcome != "failed" || len(findings) != 1 {
		t.Fatalf("tests = %+v, findings = %+v, want failed with a finding", tests, findings)
	}
}

func TestABuildFailureFailsTheSuite(t *testing.T) {
	r := run(0, "ev-0001", goCase("TestA", testaudit.Passed))
	r.Report.BuildFailed = []string{"m/broken"}
	tests, findings := testaudit.Suite(t.TempDir(), "go test ./...", r)
	if tests.Outcome != "failed" || len(findings) != 1 || !strings.Contains(findings[0].Body, "m/broken") {
		t.Fatalf("tests = %+v, findings = %+v, want failed naming the package", tests, findings)
	}
}

func TestASuiteThatDidNotFinishIsAnError(t *testing.T) {
	tests, findings := testaudit.Suite(t.TempDir(), "go test ./...", run(-1, "ev-0001"))
	if tests.Outcome != "error" || len(findings) != 1 || !strings.Contains(findings[0].Title, "did not finish") {
		t.Fatalf("tests = %+v, findings = %+v, want error with a finding", tests, findings)
	}
}

func TestNewTestsResolveToTheCasesTheHeadRan(t *testing.T) {
	news := []testaudit.NewTest{
		{File: "export/x_test.go", Package: "m/export", Name: "TestA", Line: 8},
		{File: "export/x_test.go", Package: "m/export", Name: "TestNeverRan", Line: 20},
		{File: "tests/test_export.py", Whole: true},
		{File: "web/export.test.ts", Hints: []string{`it("writes headers", () => {`}},
	}
	head := testaudit.Report{Cases: []testaudit.Case{
		goCase("TestA", testaudit.Passed),
		{Package: "m/other", Name: "TestA", Outcome: testaudit.Passed},
		{Class: "tests.test_export", Name: "test_one", Outcome: testaudit.Passed},
		{Class: "tests.test_export.TestRows", Name: "test_two", Outcome: testaudit.Failed},
		{Class: "tests.test_exporter", Name: "test_not_this_file", Outcome: testaudit.Passed},
		{File: "/app/web/export.test.ts", Name: "writes headers", Outcome: testaudit.Passed},
		{File: "/app/web/export.test.ts", Name: "reads rows", Outcome: testaudit.Passed},
		{File: "/app/web/export.test.ts", Name: "", Outcome: testaudit.Passed},
		{File: "/app/myweb/export.test.ts", Name: "writes headers", Outcome: testaudit.Passed},
	}}
	got := testaudit.Resolve(news, head)
	var ids []string
	for _, s := range got {
		ids = append(ids, s.ID())
	}
	want := []string{
		"export/x_test.go::TestA",
		"tests/test_export.py::test_one",
		"tests/test_export.py::test_two",
		"web/export.test.ts::writes headers",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("Resolve = %v, want %v", ids, want)
	}
	if got[0].Line != 8 {
		t.Errorf("Line = %d, want 8 from the Go source", got[0].Line)
	}
}

func selected() []testaudit.Selected {
	head := testaudit.Report{Cases: []testaudit.Case{
		goCase("TestHeaders", testaudit.Passed), goCase("TestRows", testaudit.Passed), goCase("TestTotals", testaudit.Passed),
	}}
	return testaudit.Resolve([]testaudit.NewTest{
		{File: "export/x_test.go", Package: "m/export", Name: "TestHeaders", Line: 8},
		{File: "export/x_test.go", Package: "m/export", Name: "TestRows", Line: 12},
		{File: "export/x_test.go", Package: "m/export", Name: "TestTotals", Line: 16},
	}, head)
}

func TestANewTestThatPassesWithoutTheChangeIsAFinding(t *testing.T) {
	check, findings := testaudit.Revert(selected(), run(1, "ev-0007",
		goCase("TestHeaders", testaudit.Failed), goCase("TestRows", testaudit.Passed), goCase("TestTotals", testaudit.Failed),
		goCase("TestOld", testaudit.Passed)))
	if !check.Ran || check.NewTests == nil || *check.NewTests != 3 || check.SkippedReason != "" {
		t.Fatalf("check = %+v, want ran over 3 new tests", check)
	}
	if !slices.Equal(check.PassWithoutChange, []string{"export/x_test.go::TestRows"}) {
		t.Errorf("PassWithoutChange = %v, want only TestRows", check.PassWithoutChange)
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want one", findings)
	}
	f := findings[0]
	if !strings.Contains(f.Suggestion, "base") {
		t.Errorf("missing a suggested assertion against base: %+v", f)
	}
	if f.ID != "f-1" || f.Severity != contract.SeverityMedium || f.Category != "tests" || f.Rule != "revert-check-pass" ||
		f.Source != "test_audit" || !f.Confirmed || f.Path != "export/x_test.go" || f.Line != 12 ||
		!slices.Equal(f.EvidenceIDs, []string{"ev-0007"}) {
		t.Errorf("finding = %+v, want a confirmed medium revert-check-pass at the test citing the revert run", f)
	}
	if !strings.Contains(f.Title, "TestRows") || !strings.Contains(f.Body, "does not test the change") {
		t.Errorf("finding = %q / %q, want the test named and why it matters", f.Title, f.Body)
	}
}

func TestNewTestsThatFailOrDoNotRunWithoutTheChangeRaiseNothing(t *testing.T) {
	check, findings := testaudit.Revert(selected(), run(1, "ev-0007",
		goCase("TestHeaders", testaudit.Failed), goCase("TestRows", testaudit.Failed)))
	if !check.Ran || len(check.PassWithoutChange) != 0 || len(findings) != 0 {
		t.Fatalf("check = %+v, findings = %+v, want a clean run", check, findings)
	}
}

func TestATreeThatDoesNotBuildSkipsTheCheck(t *testing.T) {
	r := run(1, "ev-0007", goCase("TestOld", testaudit.Passed))
	r.Report.BuildFailed = []string{"m/export"}
	check, findings := testaudit.Revert(selected(), r)
	if check.Ran || !strings.Contains(check.SkippedReason, "does not build") || !strings.Contains(check.SkippedReason, "m/export") {
		t.Fatalf("check = %+v, want skipped naming the package that did not build", check)
	}
	if len(findings) != 0 || len(check.PassWithoutChange) != 0 {
		t.Errorf("findings = %+v, want none from a skipped check", findings)
	}
}

func TestNewTestsThatDidNotRunSkipTheCheck(t *testing.T) {
	check, findings := testaudit.Revert(selected(), run(2, "ev-0007"))
	if check.Ran || !strings.Contains(check.SkippedReason, "exit 2") || len(findings) != 0 {
		t.Fatalf("check = %+v, findings = %+v, want skipped naming the exit", check, findings)
	}
}

func TestNewTestsMissingFromACleanRunSkipTheCheck(t *testing.T) {
	check, findings := testaudit.Revert(selected(), run(0, "ev-0007", goCase("TestOld", testaudit.Passed)))
	if check.Ran || !strings.Contains(check.SkippedReason, "did not run") || len(findings) != 0 {
		t.Fatalf("check = %+v, findings = %+v, want skipped", check, findings)
	}
}

func TestARevertRunThatDidNotFinishSkipsTheCheck(t *testing.T) {
	check, findings := testaudit.Revert(selected(), run(-1, "ev-0007", goCase("TestRows", testaudit.Passed)))
	if check.Ran || !strings.Contains(check.SkippedReason, "did not finish") || len(findings) != 0 {
		t.Fatalf("check = %+v, findings = %+v, want skipped", check, findings)
	}
}

func TestNoNewTestsSkipTheCheck(t *testing.T) {
	check, findings := testaudit.Revert(nil, run(0, "ev-0007"))
	if check.Ran || !strings.Contains(check.SkippedReason, "no new tests") || len(findings) != 0 {
		t.Fatalf("check = %+v, findings = %+v, want skipped", check, findings)
	}
	if got := testaudit.SkipRevert("no base checkout"); got.Ran || got.SkippedReason != "no base checkout" {
		t.Errorf("SkipRevert = %+v", got)
	}
}
