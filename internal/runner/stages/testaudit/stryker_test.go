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

// fakeNode answers the Stryker adapter's scripts as the prelude and the
// helper would: env is a line the prelude prints when it stops, list the
// helper's list report, and statuses each mutant's status, by ID. Other
// scripts go to the fakeMutator.
type fakeNode struct {
	*fakeMutator
	env      string
	list     string
	statuses map[string]string
}

func (f *fakeNode) Mutate(ctx context.Context, tools sandbox.MutationTools, script string, timeout time.Duration) (sandbox.TestRun, error) {
	if !strings.Contains(script, "fc_stryker.mjs") {
		return f.fakeMutator.Mutate(ctx, tools, script, timeout)
	}
	f.scripts = append(f.scripts, script)
	if f.env != "" {
		return sandbox.TestRun{Output: []byte(f.env + "\n")}, nil
	}
	if strings.Contains(script, "/fc_stryker.mjs list >") {
		return sandbox.TestRun{Output: []byte(exitMarker + "0\n@@fc-report\n" + f.list + "\n")}, nil
	}
	for id, status := range f.statuses {
		if strings.Contains(script, "/fc_stryker.mjs run '"+id+"' >") {
			return sandbox.TestRun{Output: fmt.Appendf(nil, "%s0\n@@fc-report\n{\"id\": %q, \"status\": %q}\n", exitMarker, id, status)}, nil
		}
	}
	return sandbox.TestRun{Output: []byte(exitMarker + "1\n")}, nil
}

const tsDiff = `diff --git a/src/discount.ts b/src/discount.ts
--- a/src/discount.ts
+++ b/src/discount.ts
@@ -3 +3,4 @@ export function bulkDiscount(cents: number): number {
-  return Math.floor(cents / 20);
+  if (cents > 10000) {
+    return Math.floor(cents / 10);
+  }
+  return 0;
`

const (
	tsBoundary = "src/discount.ts:3:7-3:20:EqualityOperator:0"
	tsDivide   = "src/discount.ts:4:23-4:33:ArithmeticOperator:0"
)

func tsList() string {
	return `{"runner": "node", "mutants": [
	{"id": "` + tsBoundary + `", "path": "src/discount.ts", "line": 3, "column": 7, "operator": "EqualityOperator", "original": "if (cents > 10000) {", "mutated": "if (cents >= 10000) {"},
	{"id": "` + tsDivide + `", "path": "src/discount.ts", "line": 4, "column": 23, "operator": "ArithmeticOperator", "original": "return Math.floor(cents / 10);", "mutated": "return Math.floor(cents * 10);"}]}`
}

func nodeDeps(t *testing.T, f *fakeNode) MutationDeps {
	t.Helper()
	d := mutationDeps(t, f.fakeMutator)
	d.Mutator = f
	d.Files = []contract.ChangedFile{{Path: "src/discount.ts", Status: "modified"}, {Path: "test/discount.test.ts", Status: "added"}}
	d.Diff = tsDiff
	sel := Selected{File: "test/discount.test.ts", Line: 5, Case: Case{Class: "test", Name: "bulk discount on a large order"}}
	d.Selected = []Selected{sel}
	d.Mapping = Mapping{Criteria: map[string][]string{sel.ID(): {"ac-1"}}}
	return d
}

func TestMutationCheckRunsTypeScriptWithStryker(t *testing.T) {
	f := &fakeNode{fakeMutator: &fakeMutator{}, list: tsList(), statuses: map[string]string{tsBoundary: "Survived", tsDivide: "Killed"}}
	m, findings, err := MutationCheck(t.Context(), nodeDeps(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if !m.Ran || *m.Mutants != 2 || *m.Killed != 1 || *m.Survived != 1 || len(findings) != 1 {
		t.Fatalf("result = %+v, findings %d, want one killed and one survivor", m, len(findings))
	}
	f0 := findings[0]
	if f0.Path != "src/discount.ts" || f0.Line != 3 || !f0.Confirmed || !strings.Contains(f0.Body, "cents >= 10000") ||
		!strings.Contains(f0.Body, "test files") || !strings.Contains(f0.Title, "equality operator") {
		t.Errorf("finding = %+v", f0)
	}
	list := f.scripts[0]
	install, err := sandbox.StrykerInstallScript(sandbox.MutationDir + "/npm-cache")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/fc_stryker.mjs list >", `"src/discount.ts:3-6"`, `"test/discount.test.ts"`, install} {
		if !strings.Contains(list, want) {
			t.Errorf("the list script lacks %q", want)
		}
	}
}

func TestMutationCheckSkipsTypeScriptWhereStrykerCannotRun(t *testing.T) {
	cases := map[string]struct{ env, list, want string }{
		"no node":        {env: "@@fc-stryker no-node", want: "no node"},
		"an old node":    {env: "@@fc-stryker node 20", want: "Node 22 or later, and the tests run on Node 20"},
		"no ps":          {env: "@@fc-stryker no-ps", want: "needs ps"},
		"no npm":         {env: "@@fc-stryker no-npm", want: "no npm"},
		"npm fails":      {env: "@@fc-stryker npm\nnpm error notarget No matching version found for left-pad@9", want: "npm could not install Stryker offline: npm error notarget"},
		"another runner": {list: `{"skip": "the tests use mocha, and the check runs Stryker only with Vitest, Jest or node --test"}`, want: "the tests use mocha"},
		"no report":      {list: `not json`, want: "Stryker could not list the mutants"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fakeNode{fakeMutator: &fakeMutator{}, env: c.env, list: c.list}
			m, _, err := MutationCheck(t.Context(), nodeDeps(t, f))
			if err != nil {
				t.Fatal(err)
			}
			if m.Ran || !strings.Contains(m.SkippedReason, c.want) {
				t.Fatalf("result = %+v, want a skip naming %q", m, c.want)
			}
		})
	}
}

// A JavaScript and a TypeScript file in one change share one Stryker pass.
func TestTypeScriptAndJavaScriptListTogether(t *testing.T) {
	f := &fakeNode{fakeMutator: &fakeMutator{}, list: tsList(), statuses: map[string]string{tsBoundary: "Killed", tsDivide: "Killed"}}
	d := nodeDeps(t, f)
	d.Files = append(d.Files, contract.ChangedFile{Path: "lib/round.js", Status: "added"})
	d.Diff += "diff --git a/lib/round.js b/lib/round.js\nnew file mode 100644\n--- /dev/null\n+++ b/lib/round.js\n@@ -0,0 +1,2 @@\n+export const round = (n) =>\n+  Math.round(n);\n"
	m, _, err := MutationCheck(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	lists := 0
	for _, s := range f.scripts {
		if strings.Contains(s, "/fc_stryker.mjs list >") {
			lists++
			if !strings.Contains(s, `"lib/round.js:1-2"`) || !strings.Contains(s, `"src/discount.ts:3-6"`) {
				t.Errorf("the list script lacks a range: %s", s)
			}
		}
	}
	if lists != 1 || !m.Ran || len(m.SkippedLanguages) != 0 {
		t.Fatalf("lists = %d, result = %+v, want one list for both languages", lists, m)
	}
}

func TestStrykerStatuses(t *testing.T) {
	cases := map[string]MutantStatus{
		"Killed": MutantKilled, "Survived": MutantSurvived, "NoCoverage": MutantSurvived, "Timeout": MutantTimedOut,
		"CompileError": MutantNotViable, "RuntimeError": MutantNotViable, "Ignored": MutantNotRun, "Pending": MutantNotRun, "": MutantNotRun,
	}
	for status, want := range cases {
		if got := strykerStatus(status); got != want {
			t.Errorf("strykerStatus(%q) = %q, want %q", status, got, want)
		}
	}
}

func TestStrykerRanges(t *testing.T) {
	got := strykerRanges(map[string][]int{"src/a.ts": {3, 4, 5, 9, 11, 12}, "lib/b.js": {1}, "x.go": {2}})
	want := []string{"lib/b.js:1-1", "src/a.ts:3-5", "src/a.ts:9-9", "src/a.ts:11-12"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("strykerRanges = %v, want %v", got, want)
	}
}

func TestStrykerRefusesUnsafeIDs(t *testing.T) {
	if !strykerID.MatchString(tsBoundary) {
		t.Errorf("refused %q", tsBoundary)
	}
	for _, id := range []string{"src/a b.ts:1:1-1:2:X:0", "x';rm -rf /:1:1-1:2:X:0", "src/a.ts:1:1-1:2:X", ""} {
		if strykerID.MatchString(id) {
			t.Errorf("accepted %q", id)
		}
	}
}
