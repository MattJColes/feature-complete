package testaudit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

const forwardBase = `package invoices

import "testing"

func TestTotalSums(t *testing.T) {
	if got := total(100, 250); got != 350 {
		t.Fatalf("total = %d, want 350", got)
	}
}

func TestTotalOfNone(t *testing.T) {
	if got := total(); got != 0 {
		t.Fatalf("total = %d, want 0", got)
	}
}

func TestTotalRounds(t *testing.T) {
	if got := total(199); got != 199 {
		t.Fatalf("total = %d, want 199", got)
	}
}
`

const forwardHead = `package invoices

import "testing"

// A comment the change added above an unchanged test.

func TestTotalSums(t *testing.T) {
	if got := total(100, 250); got != 300 {
		t.Fatalf("total = %d, want 300", got)
	}
}

func TestTotalOfNone(t *testing.T) {
	if got := total(); got != 0 {
		t.Fatalf("total = %d, want 0", got)
	}
}
`

func TestForwardTargetsAreTheEditedAndDeletedTests(t *testing.T) {
	base := writeTree(t, map[string]string{
		"go.mod":                 "module m\n",
		"invoices/total_test.go": forwardBase,
		"invoices/old_test.go":   "package invoices\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n\nfunc helper() {}\n",
		"web/total.test.ts":      "test('sums', () => {})\n",
		"web/gone.test.ts":       "test('gone', () => {})\n",
		"web/untouched.test.ts":  "test('same', () => {})\n",
	})
	head := writeTree(t, map[string]string{
		"go.mod":                 "module m\n",
		"invoices/total_test.go": forwardHead,
		"invoices/new_test.go":   "package invoices\n",
		"web/total.test.ts":      "test('sums', () => { expect(1) })\n",
		"web/untouched.test.ts":  "test('same', () => {})\n",
	})
	files := []contract.ChangedFile{
		{Path: "invoices/total.go", Status: "modified"},
		{Path: "invoices/total_test.go", Status: "modified"},
		{Path: "invoices/old_test.go", Status: "removed"},
		{Path: "invoices/new_test.go", Status: "added"},
		{Path: "web/total.test.ts", Status: "modified"},
		{Path: "web/gone.test.ts", Status: "removed"},
		{Path: "web/renamed.test.ts", PreviousPath: "web/before.test.ts", Status: "renamed"},
	}
	got, err := testaudit.FindForwardTargets(base, head, files)
	if err != nil {
		t.Fatal(err)
	}
	want := []testaudit.ForwardTarget{
		{File: "invoices/total_test.go", Package: "m/invoices", Name: "TestTotalSums", Line: 5},
		{File: "invoices/total_test.go", Package: "m/invoices", Name: "TestTotalRounds", Line: 17, Deleted: true},
		{File: "invoices/old_test.go", Package: "m/invoices", Name: "TestOld", Line: 5, Deleted: true},
		{File: "web/total.test.ts"},
		{File: "web/gone.test.ts", Deleted: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("targets =\n%+v\nwant\n%+v", got, want)
	}
}

func TestForwardTargetsRefuseAPathOutOfTheCheckout(t *testing.T) {
	base := writeTree(t, map[string]string{"go.mod": "module m\n"})
	head := writeTree(t, map[string]string{"go.mod": "module m\n"})
	_, err := testaudit.FindForwardTargets(base, head, []contract.ChangedFile{{Path: "../escape_test.go", Status: "removed"}})
	if err == nil {
		t.Fatal("a path out of the base checkout was read")
	}
}

func TestTheForwardTreeIsHeadSourceWithBaseTests(t *testing.T) {
	base := writeTree(t, map[string]string{
		"go.mod":        "module m\n",
		"total.go":      "base source\n",
		"total_test.go": "base test\n",
		"old_test.go":   "base deleted test\n",
		"other_test.go": "base other test\n",
		".git/HEAD":     "ref: refs/heads/main\n",
	})
	head := writeTree(t, map[string]string{
		"go.mod":        "module m\n",
		"total.go":      "head source\n",
		"total_test.go": "head test\n",
		"new_test.go":   "head new test\n",
		"other_test.go": "head other test\n",
		".git/HEAD":     "ref: refs/heads/feature\n",
	})
	dst := filepath.Join(t.TempDir(), "forward")
	if err := testaudit.ForwardTree(base, head, dst, []string{"total_test.go", "old_test.go"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"total.go":      "head source\n",
		"total_test.go": "base test\n",
		"old_test.go":   "base deleted test\n",
		"new_test.go":   "head new test\n",
		"other_test.go": "head other test\n",
	} {
		if got := readTree(t, dst, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); !os.IsNotExist(err) {
		t.Errorf("the forward tree has a .git directory: %v", err)
	}
}

func fwdCase(name string, o testaudit.Outcome) testaudit.Case {
	return testaudit.Case{Package: "m/invoices", Name: name, Outcome: o}
}

func goTarget(name string, line int, deleted bool) testaudit.ForwardTarget {
	return testaudit.ForwardTarget{File: "invoices/total_test.go", Package: "m/invoices", Name: name, Line: line, Deleted: deleted}
}

func TestTheForwardCheckSortsBaseTestsThatFailOnTheChange(t *testing.T) {
	targets := []testaudit.ForwardTarget{
		goTarget("TestEdited", 5, false),
		goTarget("TestSame", 11, false),
		goTarget("TestBrokenOnHead", 17, false),
		goTarget("TestDeletedFails", 23, true),
		goTarget("TestDeletedPasses", 29, true),
	}
	head := testaudit.Report{Format: testaudit.FormatGoTestJSON, Cases: []testaudit.Case{
		fwdCase("TestEdited", testaudit.Passed),
		fwdCase("TestSame", testaudit.Passed),
		fwdCase("TestBrokenOnHead", testaudit.Failed),
	}}
	fwd := run(1, "ev-0009",
		fwdCase("TestEdited", testaudit.Failed),
		fwdCase("TestSame", testaudit.Passed),
		fwdCase("TestBrokenOnHead", testaudit.Failed),
		fwdCase("TestDeletedFails", testaudit.Failed),
		fwdCase("TestDeletedPasses", testaudit.Passed),
		testaudit.Case{Package: "m/other", Name: "TestEdited", Outcome: testaudit.Failed},
	)
	check, edited, deleted := testaudit.Forward(targets, head, fwd)
	if !check.Ran || *check.ChangedTests != 3 || *check.DeletedTests != 2 || check.SkippedReason != "" {
		t.Fatalf("check = %+v, want three changed and two deleted tests run", check)
	}
	if len(edited) != 1 || edited[0].ID() != "invoices/total_test.go::TestEdited" {
		t.Errorf("edited = %+v, want TestEdited alone: its base version fails and its head version passes", edited)
	}
	if len(deleted) != 1 || deleted[0].ID() != "invoices/total_test.go::TestDeletedFails" || deleted[0].Line != 23 {
		t.Errorf("deleted = %+v, want TestDeletedFails at its base line", deleted)
	}
	if !slices.Equal(check.DeletedFailing, []string{"invoices/total_test.go::TestDeletedFails"}) {
		t.Errorf("deleted failing = %v", check.DeletedFailing)
	}
}

func TestTheForwardCheckReadsCasesFromAnotherLanguageByFile(t *testing.T) {
	targets := []testaudit.ForwardTarget{{File: "web/total.test.ts"}, {File: "web/gone.test.ts", Deleted: true}}
	head := testaudit.Report{Format: testaudit.FormatJUnit, Cases: []testaudit.Case{
		{File: "/app/web/total.test.ts", Name: "sums", Outcome: testaudit.Passed},
		{File: "/app/web/total.test.ts", Name: "rounds", Outcome: testaudit.Passed},
	}}
	fwd := testaudit.Run{Exit: 1, Item: contract.EvidenceItem{ID: "ev-0002"}, Report: testaudit.Report{Format: testaudit.FormatJUnit, Cases: []testaudit.Case{
		{File: "/app/web/total.test.ts", Name: "sums", Outcome: testaudit.Failed},
		{File: "/app/web/total.test.ts", Name: "rounds", Outcome: testaudit.Passed},
		{File: "/app/web/total.test.ts", Name: "dropped from the file", Outcome: testaudit.Failed},
		{File: "/app/web/gone.test.ts", Name: "gone", Outcome: testaudit.Failed},
	}}}
	check, edited, deleted := testaudit.Forward(targets, head, fwd)
	if !check.Ran || *check.ChangedTests != 2 || *check.DeletedTests != 2 {
		t.Fatalf("check = %+v, want two changed and two deleted cases", check)
	}
	if len(edited) != 1 || edited[0].ID() != "web/total.test.ts::sums" {
		t.Errorf("edited = %+v, want sums", edited)
	}
	var ids []string
	for _, d := range deleted {
		ids = append(ids, d.ID())
	}
	if !slices.Equal(ids, []string{"web/total.test.ts::dropped from the file", "web/gone.test.ts::gone"}) {
		t.Errorf("deleted = %v, want the case the head no longer has and the deleted file's case", ids)
	}
}

func TestTheForwardCheckSkipsWithAReason(t *testing.T) {
	targets := []testaudit.ForwardTarget{goTarget("TestEdited", 5, false)}
	head := testaudit.Report{Format: testaudit.FormatGoTestJSON, Cases: []testaudit.Case{fwdCase("TestEdited", testaudit.Passed)}}
	cases := map[string]struct {
		targets []testaudit.ForwardTarget
		run     testaudit.Run
		want    string
	}{
		"no targets":      {nil, run(0, "ev-1"), "no changed or deleted tests"},
		"stopped":         {targets, testaudit.Run{Exit: -1}, "did not finish"},
		"does not build":  {targets, testaudit.Run{Exit: 1, Report: testaudit.Report{Format: testaudit.FormatGoTestJSON, BuildFailed: []string{"m/invoices"}}}, "does not build: m/invoices"},
		"nothing ran":     {targets, run(2, "ev-1"), "did not run on the change (exit 2)"},
		"other tests ran": {targets, run(1, "ev-1", testaudit.Case{Package: "m/other", Name: "TestEdited", Outcome: testaudit.Failed}), "did not run"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			check, edited, deleted := testaudit.Forward(tc.targets, head, tc.run)
			if check.Ran || !strings.Contains(check.SkippedReason, tc.want) || len(edited)+len(deleted) != 0 {
				t.Errorf("check = %+v, edited %v, deleted %v, want a skip naming %q", check, edited, deleted, tc.want)
			}
		})
	}
}

func TestForwardFindingsTellAnEditFromARequestedChange(t *testing.T) {
	edited := []testaudit.ForwardTest{
		{File: "invoices/total_test.go", Line: 7, Case: fwdCase("TestTotalSums", testaudit.Failed)},
		{File: "invoices/total_test.go", Line: 13, Case: fwdCase("TestTotalRounds", testaudit.Failed)},
	}
	deleted := []testaudit.ForwardTest{{File: "invoices/old_test.go", Line: 5, Case: fwdCase("TestOld", testaudit.Failed)}}
	fwd, head := contract.EvidenceItem{ID: "ev-0007"}, contract.EvidenceItem{ID: "ev-0002"}
	check := contract.ForwardCheck{Ran: true}
	findings := testaudit.ForwardFindings(&check, edited, map[string][]string{"invoices/total_test.go::TestTotalRounds": {"ac-2"}}, true, deleted, fwd, head)
	if len(findings) != 3 {
		t.Fatalf("findings = %+v, want three", findings)
	}
	edit, asked, gone := findings[0], findings[1], findings[2]
	if edit.Suggestion == "" || gone.Suggestion == "" || asked.Suggestion != "" {
		t.Errorf("unexpected advice: edit %q, deleted %q, explained %q", edit.Suggestion, gone.Suggestion, asked.Suggestion)
	}
	if edit.Rule != "test-edited-to-pass" || edit.Severity != contract.SeverityMedium || edit.Path != "invoices/total_test.go" || edit.Line != 7 ||
		!edit.Confirmed || !slices.Equal(edit.EvidenceIDs, []string{"ev-0007", "ev-0002"}) || edit.Category != "tests" || edit.Source != "test_audit" {
		t.Errorf("edit = %+v, want a confirmed medium test-edited-to-pass citing both runs", edit)
	}
	if !strings.Contains(edit.Body, "No criterion asks") {
		t.Errorf("edit body = %q, want it to say no criterion asks for the change", edit.Body)
	}
	if asked.Rule != "test-edited-as-described" || asked.Severity != contract.SeverityInfo || !strings.Contains(asked.Body, "ac-2") {
		t.Errorf("asked = %+v, want an info finding naming ac-2", asked)
	}
	if gone.Rule != "deleted-test-fails" || gone.Severity != contract.SeverityMedium || gone.Path != "invoices/old_test.go" ||
		gone.Side != "LEFT" || gone.Line != 5 || !gone.Confirmed {
		t.Errorf("deleted = %+v, want a confirmed medium deleted-test-fails on the base side", gone)
	}
	if !slices.Equal(check.EditedToPass, []string{"invoices/total_test.go::TestTotalSums"}) ||
		!slices.Equal(check.ChangedAsDescribed, []string{"invoices/total_test.go::TestTotalRounds"}) {
		t.Errorf("check = %+v, want the edit and the described change listed apart", check)
	}
}

func TestForwardFindingsWithoutTheCriteriaCheckStayMedium(t *testing.T) {
	edited := []testaudit.ForwardTest{{File: "total_test.go", Line: 3, Case: fwdCase("TestTotalSums", testaudit.Failed)}}
	check := contract.ForwardCheck{Ran: true}
	findings := testaudit.ForwardFindings(&check, edited, nil, false, nil, contract.EvidenceItem{ID: "ev-1"}, contract.EvidenceItem{})
	if len(findings) != 1 || findings[0].Rule != "test-edited-to-pass" || findings[0].Severity != contract.SeverityMedium {
		t.Fatalf("findings = %+v, want one medium test-edited-to-pass", findings)
	}
	if !strings.Contains(findings[0].Body, "could not be checked") || !slices.Equal(findings[0].EvidenceIDs, []string{"ev-1"}) {
		t.Errorf("finding = %+v, want it to say the criteria were not checked, citing the forward run", findings[0])
	}
}

func TestAForwardFindingWithoutItsEvidenceIsUnconfirmed(t *testing.T) {
	deleted := []testaudit.ForwardTest{{File: "old_test.go", Line: 5, Case: fwdCase("TestOld", testaudit.Failed)}}
	check := contract.ForwardCheck{Ran: true}
	findings := testaudit.ForwardFindings(&check, nil, nil, true, deleted, contract.EvidenceItem{}, contract.EvidenceItem{ID: "ev-2"})
	if len(findings) != 1 || findings[0].Confirmed || len(findings[0].EvidenceIDs) != 0 {
		t.Fatalf("findings = %+v, want one unconfirmed finding citing nothing", findings)
	}
}

const forwardOut = `{"Action":"fail","Package":"m","Test":"TestB"}
{"Action":"fail","Package":"m","Test":"TestGone"}
{"Action":"fail","Package":"m"}
`

// forwardStage is the main stage with a base that has an older TestB and a
// TestGone the change deleted.
func forwardStage(t *testing.T, explain string) *stage {
	t.Helper()
	s := newStage(t)
	s.deps.BaseDir = writeTree(t, map[string]string{
		"go.mod":    "module m\n",
		"x.go":      "package x // base\n",
		"x_test.go": "package x\nimport \"testing\"\nfunc TestB(t *testing.T) { t.Log(\"old\") }\n\nfunc TestGone(t *testing.T) {}\n",
	})
	s.revert.runs = append(s.revert.runs, sandbox.TestRun{Output: []byte(forwardOut), Exit: 1})
	s.model.replies = append([]string{explain}, s.model.replies...)
	return s
}

func findingRules(fs []contract.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

func TestTheStageRunsTheForwardCheckAndReplacesTheRevertFinding(t *testing.T) {
	s := forwardStage(t, `{"tests": [{"id": "x_test.go::TestB", "criteria": [], "reason": "The edit loosened the check."}]}`)
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.booted) != 2 || s.closed != 2 {
		t.Fatalf("booted %v and closed %d, want the revert and forward trees", s.booted, s.closed)
	}
	tree := s.booted[1]
	if b, _ := os.ReadFile(filepath.Join(tree, "x.go")); string(b) != "package x // head\n" {
		t.Errorf("forward tree x.go = %q, want head source", b)
	}
	if b, _ := os.ReadFile(filepath.Join(tree, "x_test.go")); !strings.Contains(string(b), "TestGone") {
		t.Errorf("forward tree x_test.go = %q, want the base test file", b)
	}
	if !slices.Equal(s.revert.calls[1], []string{"-run", "^(TestB|TestGone)$"}) {
		t.Errorf("forward ran with %v, want the edited and deleted tests", s.revert.calls[1])
	}

	fc := out.Tests.ForwardCheck
	if fc == nil || !fc.Ran || *fc.ChangedTests != 1 || *fc.DeletedTests != 1 ||
		!slices.Equal(fc.EditedToPass, []string{"x_test.go::TestB"}) || !slices.Equal(fc.DeletedFailing, []string{"x_test.go::TestGone"}) {
		t.Fatalf("forward check = %+v, want TestB edited to pass and TestGone failing", fc)
	}
	if rc := out.Tests.RevertCheck; !slices.Equal(rc.PassWithoutChange, []string{"x_test.go::TestB"}) {
		t.Errorf("revert check = %+v, want its record of TestB kept", rc)
	}
	if got := findingRules(out.Findings); !slices.Equal(got, []string{"test-edited-to-pass", "deleted-test-fails", "weak-test"}) {
		t.Fatalf("findings = %v, want the forward check's in place of revert-check-pass, then the weak test", got)
	}
	edit, gone := out.Findings[0], out.Findings[1]
	if edit.ID != "f-1" || edit.Path != "x_test.go" || edit.Line != 6 || edit.Severity != contract.SeverityMedium {
		t.Errorf("edit = %+v, want f-1 at the head's TestB, x_test.go:6", edit)
	}
	if gone.Side != "LEFT" || gone.Line != 5 || gone.Path != "x_test.go" {
		t.Errorf("deleted = %+v, want the base's TestGone, x_test.go:5 on the left", gone)
	}
	ids := map[string]string{}
	for _, it := range s.writer.Index().Items {
		ids[it.Path] = it.ID
	}
	if fwdID := ids["test_audit/forward-check.ndjson"]; fwdID == "" ||
		!slices.Equal(edit.EvidenceIDs, []string{fwdID, ids["test_audit/suite.ndjson"]}) {
		t.Errorf("edit cites %v, want the forward check's report then the suite's (%v)", edit.EvidenceIDs, ids)
	}
	if len(s.model.requests) != 2 || s.model.requests[0].Output.Name != "explain_test_edits" {
		t.Fatalf("model requests = %d, want the edit check then the mapping", len(s.model.requests))
	}
	prompt := s.model.requests[0].Messages[0].Text
	if !strings.Contains(prompt, `t.Log("old")`) || !strings.Contains(prompt, "func TestB(t *testing.T) {}") || !strings.Contains(prompt, "===TESTS_") {
		t.Errorf("edit prompt = %s, want both versions of TestB inside the TESTS markers", prompt)
	}
	if got := out.Spend; got.ModelCalls != 2 || got.InputTokens != 20 {
		t.Errorf("spend = %+v, want two calls", got)
	}
}

func TestAnEditTheCriteriaAskForIsInfo(t *testing.T) {
	s := forwardStage(t, `{"tests": [{"id": "x_test.go::TestB", "criteria": ["ac-1", "ac-9"], "reason": "ac-1 asks for it."}]}`)
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if got := findingRules(out.Findings); !slices.Equal(got, []string{"test-edited-as-described", "deleted-test-fails", "weak-test"}) {
		t.Fatalf("findings = %v, want the described change in place of revert-check-pass", got)
	}
	f := out.Findings[0]
	if f.Severity != contract.SeverityInfo || !strings.Contains(f.Body, "ac-1 asks") || strings.Contains(f.Body, "ac-9") {
		t.Errorf("finding = %+v, want info naming ac-1 alone", f)
	}
	if fc := out.Tests.ForwardCheck; !slices.Equal(fc.ChangedAsDescribed, []string{"x_test.go::TestB"}) || len(fc.EditedToPass) != 0 {
		t.Errorf("forward check = %+v, want TestB changed as described", fc)
	}
}

func TestAnEditCheckThatNeverFitsLeavesTheEditMedium(t *testing.T) {
	s := forwardStage(t, `{"nope": true}`)
	s.model.replies = append([]string{`{"nope": true}`}, s.model.replies...)
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	f := out.Findings[0]
	if f.Rule != "test-edited-to-pass" || !strings.Contains(f.Body, "could not be checked") {
		t.Errorf("finding = %+v, want the edit reported with the criteria unchecked", f)
	}
}

func TestAForwardTreeThatDoesNotBuildIsSkipped(t *testing.T) {
	s := forwardStage(t, "unused")
	boot := s.deps.BootTree
	s.deps.BootTree = func(ctx context.Context, dir string) (testaudit.Tester, func(context.Context) error, error) {
		if filepath.Base(dir) == "forward" {
			return nil, nil, &sandbox.BootError{Step: "build", Err: errors.New("undefined: oldHelper")}
		}
		return boot(ctx, dir)
	}
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	fc := out.Tests.ForwardCheck
	if fc == nil || fc.Ran || !strings.Contains(fc.SkippedReason, "does not build") {
		t.Fatalf("forward check = %+v, want skipped because its tree does not build", fc)
	}
	if got := findingRules(out.Findings); !slices.Equal(got, []string{"revert-check-pass", "weak-test"}) {
		t.Errorf("findings = %v, want the revert finding kept", got)
	}
}

func TestTheForwardCheckNeedsABaseCheckout(t *testing.T) {
	s := newStage(t)
	s.deps.BaseDir = ""
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if fc := out.Tests.ForwardCheck; fc == nil || fc.Ran || fc.SkippedReason != "no base checkout" {
		t.Errorf("forward check = %+v, want skipped for no base checkout", fc)
	}
}

func TestAChangeThatEditsNoTestsHasNoForwardCheck(t *testing.T) {
	s := newStage(t)
	out, err := testaudit.Audit(t.Context(), s.deps)
	if err != nil {
		t.Fatal(err)
	}
	if out.Tests.ForwardCheck != nil || len(s.booted) != 1 {
		t.Errorf("forward check = %+v after %d boots, want none and only the revert tree booted", out.Tests.ForwardCheck, len(s.booted))
	}
}

// A test over the size cap is named but left out, and spends none of the
// cap, so a smaller test after it still goes to the model.
func TestExplainLeavesOutABigTestButKeepsTheNextOne(t *testing.T) {
	big := strings.Repeat("// padding\n", 30000)
	m := &mapModel{replies: []string{`{"tests": []}`}}
	deps := mapDeps(t, m)
	deps.HeadDir = writeTree(t, map[string]string{"big.test.js": big, "small.test.js": "expect(total()).toBe(300)\n"})
	base := writeTree(t, map[string]string{"big.test.js": big, "small.test.js": "expect(total()).toBe(350)\n"})
	edited := []testaudit.ForwardTest{
		{File: "big.test.js", Line: 1, Case: testaudit.Case{Name: "big.test.js"}},
		{File: "small.test.js", Line: 1, Case: testaudit.Case{Name: "small.test.js"}},
	}
	if _, _, err := testaudit.Explain(t.Context(), deps, base, edited); err != nil {
		t.Fatal(err)
	}
	text := m.requests[0].Messages[0].Text
	if strings.Contains(text, "padding") || !strings.Contains(text, "Test: big.test.js::big.test.js\n(source left out: over the size cap)") ||
		!strings.Contains(text, "toBe(350)") || !strings.Contains(text, "toBe(300)") {
		t.Fatalf("text = %.400q, want the big test left out and the small one kept", text)
	}
}
