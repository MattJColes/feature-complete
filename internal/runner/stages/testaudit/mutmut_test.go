package testaudit

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// fakePython answers the Python adapter's scripts as the helper would:
// python is the minor the image reports, list the mutants it makes, and
// exits each mutant's exit code, by name. Go scripts go to the fakeMutator.
type fakePython struct {
	*fakeMutator
	python string
	list   string
	exits  map[string]string
}

func (f *fakePython) Mutate(ctx context.Context, tools sandbox.MutationTools, script string, timeout time.Duration) (sandbox.TestRun, error) {
	if !strings.Contains(script, "fc_mutmut.py") {
		return f.fakeMutator.Mutate(ctx, tools, script, timeout)
	}
	f.scripts = append(f.scripts, script)
	if f.python != "" {
		return sandbox.TestRun{Output: []byte("@@fc-python " + f.python + "\n")}, nil
	}
	// The script embeds the helper, whose own text names both commands, so
	// match the call at the end of the script.
	if strings.Contains(script, "/fc_mutmut.py list >") {
		return sandbox.TestRun{Output: []byte(exitMarker + "0\nnoise\n@@fc-report\n" + f.list + "\n")}, nil
	}
	for id, code := range f.exits {
		if strings.Contains(script, "/fc_mutmut.py run '"+id+"' >") {
			return sandbox.TestRun{Output: fmt.Appendf(nil, "%s0\n@@fc-report\n{\"id\": %q, \"exit_code\": %s}\n", exitMarker, id, code)}, nil
		}
	}
	return sandbox.TestRun{Output: []byte(exitMarker + "1\n")}, nil
}

const pythonDiff = `diff --git a/discounts/discount.py b/discounts/discount.py
--- a/discounts/discount.py
+++ b/discounts/discount.py
@@ -6 +6,3 @@ def bulk_discount(cents):
-    return cents // 20
+    if cents > 10000:
+        return cents // 10
+    return 0
`

func pythonList(ids ...string) string {
	var ms []string
	for i, id := range ids {
		ms = append(ms, fmt.Sprintf(`{"id": %q, "path": "discounts/discount.py", "line": %d, "column": 8, "original": "if cents > 10000:", "mutated": "if cents >= 10000:"}`, id, 6+i%2))
	}
	return `{"mutants": [` + strings.Join(ms, ", ") + `]}`
}

func pythonDeps(t *testing.T, f *fakePython) MutationDeps {
	t.Helper()
	d := mutationDeps(t, f.fakeMutator)
	d.Mutator = f
	d.Files = []contract.ChangedFile{{Path: "discounts/discount.py", Status: "modified"}, {Path: "tests/test_discount.py", Status: "added"}}
	d.Diff = pythonDiff
	sel := Selected{File: "tests/test_discount.py", Line: 4, Case: Case{Class: "tests.test_discount", Name: "test_bulk_discount_on_a_large_order"}}
	d.Selected = []Selected{sel}
	d.Mapping = Mapping{Criteria: map[string][]string{sel.ID(): {"ac-1"}}}
	return d
}

func TestMutationCheckRunsPythonWithMutmut(t *testing.T) {
	f := &fakePython{fakeMutator: &fakeMutator{}, list: pythonList("discounts.discount.x_bulk_discount__mutmut_1", "discounts.discount.x_bulk_discount__mutmut_2"),
		exits: map[string]string{"discounts.discount.x_bulk_discount__mutmut_1": "0", "discounts.discount.x_bulk_discount__mutmut_2": "1"}}
	m, findings, err := MutationCheck(t.Context(), pythonDeps(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if !m.Ran || *m.Mutants != 2 || *m.Killed != 1 || *m.Survived != 1 || len(findings) != 1 {
		t.Fatalf("result = %+v, findings %d, want one killed and one survivor", m, len(findings))
	}
	f0 := findings[0]
	if f0.Path != "discounts/discount.py" || f0.Line != 6 || !f0.Confirmed || !strings.Contains(f0.Body, "the tests for ac-1") ||
		strings.Contains(f0.Body, "package") || !strings.Contains(f0.Body, "cents >= 10000") {
		t.Errorf("finding = %+v", f0)
	}
	list := f.scripts[0]
	if !strings.Contains(list, "/fc_mutmut.py list >") {
		t.Fatalf("the first script is not the list: %s", list)
	}
	for _, want := range []string{"tests/test_discount.py::test_bulk_discount_on_a_large_order", "discounts/discount.py", sandbox.ToolsDir + "/python/"} {
		if !strings.Contains(list, want) {
			t.Errorf("the list script lacks %q", want)
		}
	}
}

func TestMutationCheckSkipsPythonOnAnUnshippedVersion(t *testing.T) {
	f := &fakePython{fakeMutator: &fakeMutator{}, python: "3.9"}
	m, _, err := MutationCheck(t.Context(), pythonDeps(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if m.Ran || !strings.Contains(m.SkippedReason, "Python 3.9") || !strings.Contains(m.SkippedReason, sandbox.MutmutVersion) {
		t.Fatalf("result = %+v, want a skip naming the version", m)
	}
}

func TestMutationCheckSkipsPythonWithNoPython(t *testing.T) {
	f := &fakePython{fakeMutator: &fakeMutator{}, python: "none"}
	m, _, err := MutationCheck(t.Context(), pythonDeps(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if m.Ran || !strings.Contains(m.SkippedReason, "no python3 or python") {
		t.Fatalf("result = %+v, want a skip saying there is no Python", m)
	}
}

// A change to Go and Python runs gremlins on the Go lines when the
// Python side cannot run, and names Python as skipped.
func TestAPythonSkipLeavesTheGoMutantsRunning(t *testing.T) {
	f := &fakePython{fakeMutator: &fakeMutator{list: listOf("m1"), statuses: map[string]string{"m1": "LIVED"}}, python: "3.9"}
	d := pythonDeps(t, f)
	goSel := Selected{File: "discount_test.go", Line: 5, Case: Case{Name: "TestBulkDiscountOnALargeOrder", Package: "invoices"}}
	d.Files = append(d.Files, contract.ChangedFile{Path: "discount.go", Status: "modified"}, contract.ChangedFile{Path: "discount_test.go", Status: "added"})
	d.Diff += discountDiff
	d.Selected = append(d.Selected, goSel)
	d.Mapping.Criteria[goSel.ID()] = []string{"ac-2"}
	m, findings, err := MutationCheck(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Ran || *m.Survived != 1 || len(findings) != 1 || findings[0].Path != "discount.go" {
		t.Fatalf("result = %+v, findings %+v, want the Go survivor", m, findings)
	}
	if len(m.SkippedLanguages) != 1 || m.SkippedLanguages[0] != "python" {
		t.Errorf("skipped languages = %v, want python", m.SkippedLanguages)
	}
}

func TestMutmutStatuses(t *testing.T) {
	cases := map[string]MutantStatus{
		"0": MutantSurvived, "33": MutantSurvived, "5": MutantSurvived,
		"1": MutantKilled, "3": MutantKilled,
		"36": MutantTimedOut, "24": MutantTimedOut, "-24": MutantTimedOut, "152": MutantTimedOut, "255": MutantTimedOut,
		"37": MutantNotViable, "null": MutantNotRun, "34": MutantNotRun, "-11": MutantNotRun, "-9": MutantNotRun,
	}
	for code, want := range cases {
		if got := mutmutStatus(code); got != want {
			t.Errorf("mutmutStatus(%s) = %q, want %q", code, got, want)
		}
	}
}

func TestPythonNodeIDs(t *testing.T) {
	cases := []struct {
		sel  Selected
		want string
	}{
		{Selected{File: "tests/test_d.py", Case: Case{Class: "tests.test_d", Name: "test_a"}}, "tests/test_d.py::test_a"},
		{Selected{File: "tests/test_d.py", Case: Case{Class: "tests.test_d.TestBulk", Name: "test_a"}}, "tests/test_d.py::TestBulk::test_a"},
		{Selected{File: "app/tests/test_d.py", Case: Case{Class: "tests.test_d.TestBulk.TestInner", Name: "test_a[1]"}}, "app/tests/test_d.py::TestBulk::TestInner::test_a[1]"},
		{Selected{File: "test_d.py", Case: Case{Name: "test_a"}}, "test_d.py::test_a"},
	}
	for _, c := range cases {
		if got := pythonNodeID(c.sel); got != c.want {
			t.Errorf("pythonNodeID(%+v) = %q, want %q", c.sel, got, c.want)
		}
	}
}

// A mutant ID and a path from the sandbox go into a script, so anything
// that could leave single quotes or the heredoc is refused.
func TestMutmutRefusesUnsafeNames(t *testing.T) {
	for _, id := range []string{"a.x_b__mutmut_1", "a.xǁKlassǁm__mutmut_2"} {
		if !mutmutID.MatchString(id) {
			t.Errorf("refused %q", id)
		}
	}
	for _, id := range []string{"a'; rm -rf /", "a\nb", "a b", ""} {
		if mutmutID.MatchString(id) {
			t.Errorf("accepted %q", id)
		}
	}
	f := &fakePython{fakeMutator: &fakeMutator{}, list: pythonList("bad'id"), exits: map[string]string{}}
	m, _, err := MutationCheck(t.Context(), pythonDeps(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range f.scripts {
		if strings.Contains(s, "bad'id") {
			t.Fatalf("an unsafe ID reached a script: %s", s)
		}
	}
	if m.Ran && *m.Mutants != 0 {
		t.Errorf("result = %+v, want the unsafe mutant left unrun", m)
	}
}
