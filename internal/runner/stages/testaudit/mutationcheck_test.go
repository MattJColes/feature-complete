package testaudit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// fakeMutator answers the dry run with list and each mutant with the
// status in statuses, by ID; it records the scripts it ran.
type fakeMutator struct {
	toolsErr error
	list     string
	listExit int
	statuses map[string]string
	scripts  []string
	// pulls counts the tools images the check asked for.
	pulls int
}

func (f *fakeMutator) MutationTools(context.Context, string) (sandbox.MutationTools, error) {
	f.pulls++
	return sandbox.MutationTools{Ref: "r@sha256:" + strings.Repeat("1", 64), Volume: "v"}, f.toolsErr
}

func (f *fakeMutator) Mutate(_ context.Context, _ sandbox.MutationTools, script string, _ time.Duration) (sandbox.TestRun, error) {
	f.scripts = append(f.scripts, script)
	if strings.Contains(script, "--dry-run") {
		return sandbox.TestRun{Output: fmt.Appendf(nil, "noise\n%s%d\n%s", exitMarker, f.listExit, f.list)}, nil
	}
	for id, status := range f.statuses {
		if strings.Contains(script, "'"+id+"'") {
			doc := fmt.Sprintf(`{"files":[{"file_name":"discount.go","mutations":[{"id":%q,"type":"CONDITIONALS_BOUNDARY","status":%q,"line":6,"column":11,"original":"if cents > 10000 {","mutated":"if cents >= 10000 {"}]}]}`, id, status)
			return sandbox.TestRun{Output: []byte(exitMarker + "0\n" + doc)}, nil
		}
	}
	return sandbox.TestRun{Output: []byte(exitMarker + "1\n")}, nil
}

const discountDiff = `diff --git a/discount.go b/discount.go
--- a/discount.go
+++ b/discount.go
@@ -4,2 +4,5 @@ func bulkDiscount(cents int) int {
-	return cents / 20
+	if cents > 10000 {
+		return cents / 10
+	}
+	return 0
`

func listOf(ids ...string) string {
	var ms []string
	for i, id := range ids {
		ms = append(ms, fmt.Sprintf(`{"id":%q,"type":"OP%d","status":"RUNNABLE","line":%d,"column":1}`, id, i, 5+i%2))
	}
	return `{"files":[{"file_name":"discount.go","mutations":[` + strings.Join(ms, ",") + `]}]}`
}

func mutationDeps(t *testing.T, f *fakeMutator) MutationDeps {
	t.Helper()
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/invoices/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	sel := Selected{File: "discount_test.go", Line: 5, Case: Case{Name: "TestBulkDiscountOnALargeOrder", Package: "invoices"}}
	return MutationDeps{
		Risk:     &contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview},
		Mutator:  f,
		Files:    []contract.ChangedFile{{Path: "discount.go", Status: "modified"}, {Path: "discount_test.go", Status: "added"}},
		Diff:     discountDiff,
		Evidence: w,
		Selected: []Selected{sel},
		Mapping:  Mapping{Criteria: map[string][]string{sel.ID(): {"ac-1"}}},
	}
}

func TestMutationCheckSkipsWithAReason(t *testing.T) {
	off := &contract.MutationConfig{Mode: contract.MutationModeOff}
	cases := map[string]struct {
		edit func(*MutationDeps)
		want string
	}{
		"no risk marker":    {func(d *MutationDeps) { d.Risk = nil }, "risk of change is unknown"},
		"an unknown risk":   {func(d *MutationDeps) { d.Risk.Level = contract.RiskUnknown }, "risk of change is unknown"},
		"a low risk":        {func(d *MutationDeps) { d.Risk.Level = contract.RiskLow }, "low"},
		"a medium risk":     {func(d *MutationDeps) { d.Risk.Level = contract.RiskMedium }, "medium"},
		"turned off":        {func(d *MutationDeps) { d.Config = off }, "off"},
		"only Ruby changed": {func(d *MutationDeps) { d.Files, d.Diff = nil, "" }, "no changed line"},
		"no new test":       {func(d *MutationDeps) { d.Selected = nil }, "no test covers the change"},
		"no sandbox":        {func(d *MutationDeps) { d.Mutator = nil }, "no sandbox"},
		"no tools image": {func(d *MutationDeps) {
			d.Mutator.(*fakeMutator).toolsErr = &sandbox.ToolsUnavailableError{Reason: "this build pins no image"}
		}, "pins no image"},
		"the suite fails":    {func(d *MutationDeps) { d.Mutator.(*fakeMutator).listExit = 1 }, "tests fail on the unmutated tree"},
		"no mutant in range": {func(d *MutationDeps) { d.Mutator.(*fakeMutator).list = `{"files":[]}` }, "no mutant on the changed lines"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fakeMutator{list: listOf("m1")}
			d := mutationDeps(t, f)
			c.edit(&d)
			m, findings, err := MutationCheck(t.Context(), d)
			if err != nil {
				t.Fatal(err)
			}
			if m.Ran || !strings.Contains(m.SkippedReason, c.want) || len(findings) != 0 {
				t.Fatalf("result = %+v, findings %v, want skipped naming %q", m, findings, c.want)
			}
			for _, s := range f.scripts {
				if !strings.Contains(s, "--dry-run") {
					t.Errorf("a mutant ran on a skipped check: %s", s)
				}
			}
			// The risk decides before anything is pulled or listed.
			if strings.HasSuffix(name, "risk") || strings.HasSuffix(name, "marker") {
				if f.pulls != 0 || len(f.scripts) != 0 {
					t.Errorf("a check skipped for its risk pulled %d tools images and ran %d scripts", f.pulls, len(f.scripts))
				}
			}
		})
	}
}

func TestMutationCheckRunsTheTestsOfAFailedMapping(t *testing.T) {
	f := &fakeMutator{list: listOf("m1"), statuses: map[string]string{"m1": "KILLED"}}
	d := mutationDeps(t, f)
	d.Mapping, d.MappingFailed = Mapping{}, true
	m, _, err := MutationCheck(t.Context(), d)
	if err != nil || !m.Ran || *m.Killed != 1 {
		t.Fatalf("result = %+v, %v, want the new test run against the mutant", m, err)
	}
}

// A test the mapping ties to no criterion, such as a unit test of the
// helper behind an endpoint, still runs when no test is mapped: the check
// asks whether the tests notice the changed lines, not which criterion
// they prove.
func TestMutationCheckRunsTheNewTestsWhenNoneIsMapped(t *testing.T) {
	f := &fakeMutator{list: listOf("m1"), statuses: map[string]string{"m1": "KILLED"}}
	d := mutationDeps(t, f)
	d.Mapping = Mapping{Criteria: map[string][]string{}, Untested: []string{"ac-1"}}
	plan, skipped, err := PlanMutation(t.Context(), d)
	if err != nil || plan == nil {
		t.Fatalf("plan = %v, skipped %+v, err %v: want the unmapped test planned", plan, skipped, err)
	}
	if !slices.Equal(plan.Tests, []string{d.Selected[0].ID()}) || len(plan.Criteria) != 0 {
		t.Errorf("plan tests %v criteria %v, want the new test and no criteria", plan.Tests, plan.Criteria)
	}
	m, _, err := MutationCheck(t.Context(), d)
	if err != nil || !m.Ran || *m.Killed != 1 {
		t.Fatalf("result = %+v, %v, want the new test run against the mutant", m, err)
	}
}

// Once any test is mapped, only the mapped tests run.
func TestMutationCheckRunsOnlyTheMappedTestsWhenSomeAre(t *testing.T) {
	f := &fakeMutator{list: listOf("m1")}
	d := mutationDeps(t, f)
	other := Selected{File: "discount_test.go", Line: 11, Case: Case{Name: "TestNoBulkDiscountOnASmallOrder", Package: "invoices"}}
	d.Selected = append(d.Selected, other)
	plan, _, err := PlanMutation(t.Context(), d)
	if err != nil || plan == nil {
		t.Fatalf("plan = %v, err %v", plan, err)
	}
	if !slices.Equal(plan.Tests, []string{d.Selected[0].ID()}) || !slices.Equal(plan.Criteria, []string{"ac-1"}) {
		t.Errorf("plan tests %v criteria %v, want only the mapped test and ac-1", plan.Tests, plan.Criteria)
	}
}

// The fallback holds per language: a mapped Go test does not leave the
// Python change with no tests.
func TestMutationTestsFallBackPerLanguage(t *testing.T) {
	d := mutationDeps(t, &fakeMutator{})
	py := Selected{File: "tests/test_total.py", Line: 3, Case: Case{Name: "test_total_rounds"}}
	d.Selected = append(d.Selected, py)
	tests, criteria := mutationTests(d)
	var ids []string
	for _, s := range tests {
		ids = append(ids, s.ID())
	}
	if !slices.Equal(ids, []string{d.Selected[0].ID(), py.ID()}) || !slices.Equal(criteria, []string{"ac-1"}) {
		t.Errorf("tests %v criteria %v, want the mapped Go test, the unmapped Python test and ac-1", ids, criteria)
	}
}

func TestMutationCheckCapsTheMutantsAndCountsTheRest(t *testing.T) {
	f := &fakeMutator{list: listOf("m1", "m2", "m3"), statuses: map[string]string{"m1": "KILLED", "m2": "KILLED", "m3": "LIVED"}}
	// In line order m3 (line 5) runs before m2 (line 6), which the cap leaves out.
	d := mutationDeps(t, f)
	limit := 2
	d.Config = &contract.MutationConfig{Mode: contract.MutationModeRisk, MaxMutants: &limit}
	m, findings, err := MutationCheck(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Ran || *m.Mutants != 2 || *m.NotRun != 1 || *m.Survived != 1 || len(findings) != 1 {
		t.Fatalf("result = %+v, findings %d, want two run and one left", m, len(findings))
	}
	if f := findings[0]; f.Rule != "mutant-survived" || f.Path != "discount.go" || !f.Confirmed {
		t.Errorf("finding = %+v", f)
	}
}

func TestMutationCheckRefusesAnUnsafeMutantID(t *testing.T) {
	f := &fakeMutator{list: listOf("m1'; rm -rf /; '")}
	d := mutationDeps(t, f)
	m, findings, err := MutationCheck(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.scripts) != 1 || *m.NotRun != 1 || len(findings) != 0 {
		t.Fatalf("scripts = %q, result = %+v: an unsafe ID reached a shell", f.scripts, m)
	}
}

func TestMutationCheckStopsAtTheTimeLimit(t *testing.T) {
	f := &fakeMutator{list: listOf("m1", "m2"), statuses: map[string]string{"m1": "KILLED", "m2": "KILLED"}}
	d := mutationDeps(t, f)
	clock := time.Unix(0, 0)
	d.Now = func() time.Time {
		clock = clock.Add(4 * time.Minute)
		return clock
	}
	m, _, err := MutationCheck(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Partial || m.StopReason != "timeout" || *m.Mutants != 1 || *m.NotRun != 1 {
		t.Fatalf("result = %+v, want one run and then a timeout", m)
	}
	// The mutant the budget left never started, so the record counts it for
	// the post job to check the result's not-run count against.
	if doc := mutationRecordText(t, d); !strings.Contains(doc, `"not_started": 1`) {
		t.Errorf("the record does not count the mutant that never started:\n%s", doc)
	}
}

func mutationRecordText(t *testing.T, d MutationDeps) string {
	t.Helper()
	for _, it := range d.Evidence.Index().Items {
		if it.Path == "test_audit/mutation.json" {
			_, data, err := d.Evidence.Read(it.ID)
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
	t.Fatal("no mutation record")
	return ""
}

func TestMutationItemHoldsEveryMutantThatRan(t *testing.T) {
	f := &fakeMutator{list: listOf("m1"), statuses: map[string]string{"m1": "LIVED"}}
	d := mutationDeps(t, f)
	if _, _, err := MutationCheck(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	for _, it := range d.Evidence.Index().Items {
		if it.Path == "test_audit/mutation.json" {
			if it.Kind != contract.EvidenceTestResult || it.Subkind != "mutation" {
				t.Errorf("item = %+v", it)
			}
			_, data, err := d.Evidence.Read(it.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), `"status": "survived"`) || !strings.Contains(string(data), "TestBulkDiscountOnALargeOrder") {
				t.Errorf("item = %s", data)
			}
			return
		}
	}
	t.Fatal("no mutation item")
}

// The fixtures these tests read must exist.
func TestGremlinsFixturesExist(t *testing.T) {
	for _, name := range []string{"list.json", "lived.json", "killed.json"} {
		if _, err := os.Stat(filepath.Join("testdata", "gremlins", name)); err != nil {
			t.Error(err)
		}
	}
}

// The run takes the check apart: it plans once, runs each mutant as its
// own durable step and finishes once. The pieces end where the whole check
// does.
func TestAPlanRunMutantByMutantMatchesTheWholeCheck(t *testing.T) {
	statuses := map[string]string{"m1": "KILLED", "m2": "LIVED", "m3": "KILLED"}
	whole, wholeFindings, err := MutationCheck(t.Context(), mutationDeps(t, &fakeMutator{list: listOf("m1", "m2", "m3"), statuses: statuses}))
	if err != nil {
		t.Fatal(err)
	}

	f := &fakeMutator{list: listOf("m1", "m2", "m3"), statuses: statuses}
	d := mutationDeps(t, f)
	plan, skipped, err := PlanMutation(t.Context(), d)
	if err != nil || plan == nil {
		t.Fatalf("plan %+v, skipped %+v, err %v", plan, skipped, err)
	}
	if len(plan.Mutants) != 3 || plan.Tools.Ref == "" || len(plan.Tests) == 0 {
		t.Fatalf("plan = %+v", plan)
	}
	var ran []Mutant
	for _, m := range plan.Mutants {
		got, err := RunMutants(t.Context(), f, plan.Tools, *plan, []Mutant{m}, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		ran = append(ran, got...)
	}
	m, findings, err := FinishMutation(t.Context(), d.Evidence, *plan, ran, "")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(summary(m)) != fmt.Sprint(summary(whole)) || len(findings) != len(wholeFindings) || len(findings) != 1 {
		t.Errorf("pieces %v with %d findings; whole check %v with %d", summary(m), len(findings), summary(whole), len(wholeFindings))
	}
}

func summary(m contract.Mutation) []any {
	return []any{m.Ran, *m.Mutants, *m.Killed, *m.Survived, *m.NotRun, m.Partial, m.StopReason}
}

// The time limit can run out while the last mutant runs: that mutant is
// not run, and the score is still partial.
func TestATimeLimitOnTheLastMutantMakesThePartialScore(t *testing.T) {
	f := &fakeMutator{list: listOf("m1"), statuses: map[string]string{}}
	d := mutationDeps(t, f)
	clock := time.Unix(0, 0)
	d.Now = func() time.Time {
		clock = clock.Add(4 * time.Minute)
		return clock
	}
	m, _, err := MutationCheck(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Partial || m.StopReason != "timeout" || *m.Mutants != 0 || *m.NotRun != 1 {
		t.Fatalf("result = %+v, want the cut-off mutant not run and a timeout", m)
	}
}

// A mutation record over its cap, or over what is left of the bundle cap,
// is left out of the evidence. The post job cannot check a score or a
// survivor without it and refuses a result that claims either, so the
// check reports no score, raises no survivor finding and says why.
func TestAMutationRecordOverItsCapReportsNoScore(t *testing.T) {
	for name, caps := range map[string]capture.Caps{
		"over the test result cap": func() capture.Caps { c := capture.DefaultCaps(); c.Other = 64; return c }(),
		"over the bundle cap":      func() capture.Caps { c := capture.DefaultCaps(); c.Bundle = 64; return c }(),
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeMutator{list: listOf("m1", "m2"), statuses: map[string]string{"m1": "LIVED", "m2": "KILLED"}}
			d := mutationDeps(t, f)
			w, err := capture.NewWriter(t.TempDir(), "fc/1/local/invoices/abc/def", nil, caps)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			d.Evidence = w
			m, findings, err := MutationCheck(t.Context(), d)
			if err != nil {
				t.Fatal(err)
			}
			idx := w.Index()
			if len(idx.Dropped) != 1 || idx.Dropped[0].Path != "test_audit/mutation.json" {
				t.Fatalf("dropped = %+v, want the mutation record", idx.Dropped)
			}
			if m.Ran || m.Mutants != nil || m.Survived != nil || len(findings) != 0 {
				t.Errorf("result = %+v with %d findings, want no score and no survivor", m, len(findings))
			}
			if !strings.Contains(m.SkippedReason, "size cap") || !strings.Contains(m.SkippedReason, "2 mutants") {
				t.Errorf("reason = %q, want it to name the size cap and the mutants that ran", m.SkippedReason)
			}
		})
	}
}
