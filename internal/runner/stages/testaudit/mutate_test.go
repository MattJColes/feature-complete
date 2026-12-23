package testaudit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

const mutateDiff = `diff --git a/svc/total.go b/svc/total.go
--- a/svc/total.go
+++ b/svc/total.go
@@ -4,2 +4,2 @@ func Discount(amount int) int {
-	if amount > 100 {
+	if amount > 100 && amount < 10000 {
 		return amount / 10
diff --git a/svc/total_test.go b/svc/total_test.go
--- a/svc/total_test.go
+++ b/svc/total_test.go
@@ -1,1 +1,2 @@
 package total
+// a change to a test
diff --git a/app/models/invoice.rb b/app/models/invoice.rb
--- a/app/models/invoice.rb
+++ b/app/models/invoice.rb
@@ -1,1 +1,1 @@
-x = 1
+x = 2
diff --git a/README.md b/README.md
--- a/README.md
+++ b/README.md
@@ -1,1 +1,1 @@
-old
+new
`

func mutateFiles() []contract.ChangedFile {
	return []contract.ChangedFile{
		{Path: "svc/total.go", Status: "modified"},
		{Path: "svc/total_test.go", Status: "modified"},
		{Path: "app/models/invoice.rb", Status: "modified"},
		{Path: "README.md", Status: "modified"},
	}
}

func TestMutationTargetsTakeOnlyChangedSourceLines(t *testing.T) {
	targets := MutationTargets(mutateFiles(), mutateDiff)
	if got := targets.Lines["svc/total.go"]; !slices.Equal(got, []int{4}) {
		t.Errorf("svc/total.go lines = %v, want [4]", got)
	}
	if _, ok := targets.Lines["svc/total_test.go"]; ok {
		t.Error("a test file is a mutation target")
	}
	if !slices.Equal(targets.Languages, []string{"go"}) {
		t.Errorf("languages = %v, want [go]", targets.Languages)
	}
	if !slices.Equal(targets.Skipped, []string{"ruby"}) {
		t.Errorf("skipped = %v, want [ruby]: a Markdown file is no language", targets.Skipped)
	}
}

func readGremlins(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "gremlins", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestParseGremlinsListsEveryMutant(t *testing.T) {
	mutants, err := ParseGremlins(readGremlins(t, "list.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(mutants) != 8 {
		t.Fatalf("got %d mutants, want 8", len(mutants))
	}
	m := mutants[0]
	if m.ID != "total.go:Discount:CONDITIONALS_BOUNDARY#2" || m.Path != "total.go" || m.Line != 5 || m.Column != 28 || m.Operator != "CONDITIONALS_BOUNDARY" || m.Status != MutantNotRun {
		t.Errorf("first mutant = %+v", m)
	}
}

func TestParseGremlinsReadsAResult(t *testing.T) {
	lived, err := ParseGremlins(readGremlins(t, "lived.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lived) != 1 || lived[0].Status != MutantSurvived ||
		lived[0].Original != "\tif amount > 100 && amount < 10000 {" || lived[0].Mutated != "\tif amount > 100 && amount <= 10000 {" {
		t.Fatalf("lived = %+v", lived)
	}
	killed, err := ParseGremlins(readGremlins(t, "killed.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(killed) != 1 || killed[0].Status != MutantKilled {
		t.Fatalf("killed = %+v", killed)
	}
	for _, bad := range []string{"", "{", `{"files":[{"file_name":"../x.go","mutations":[{"id":"a","line":1}]}]}`} {
		if _, err := ParseGremlins([]byte(bad)); err == nil {
			t.Errorf("ParseGremlins(%q) took it", bad)
		}
	}
}

func TestGremlinsStatuses(t *testing.T) {
	for status, want := range map[string]MutantStatus{
		"KILLED": MutantKilled, "LIVED": MutantSurvived, "NOT COVERED": MutantSurvived,
		"TIMED OUT": MutantTimedOut, "NOT VIABLE": MutantNotViable, "RUNNABLE": MutantNotRun, "SKIPPED": MutantNotRun,
	} {
		if got := gremlinsStatus(status); got != want {
			t.Errorf("gremlinsStatus(%q) = %q, want %q", status, got, want)
		}
	}
}

func TestOnChangedLinesDropsEveryOtherMutantAndOrdersTheRest(t *testing.T) {
	// gremlins names files from the module root; the image's working
	// directory is svc/, so total.go is svc/total.go.
	mutants := []Mutant{
		{ID: "b", Path: "total.go", Line: 4, Column: 30, Operator: "CONDITIONALS_NEGATION"},
		{ID: "a", Path: "total.go", Line: 4, Column: 12, Operator: "CONDITIONALS_BOUNDARY"},
		{ID: "outside", Path: "total.go", Line: 13, Operator: "CONDITIONALS_BOUNDARY"},
		{ID: "test", Path: "total_test.go", Line: 2, Operator: "ARITHMETIC_BASE"},
		{ID: "other", Path: "other.go", Line: 4, Operator: "ARITHMETIC_BASE"},
	}
	targets := MutationTargets(mutateFiles(), mutateDiff)
	kept := OnChangedLines(mutants, targets.Lines)
	var ids []string
	for _, m := range kept {
		ids = append(ids, m.ID)
		if m.Path != "svc/total.go" {
			t.Errorf("mutant %s path = %q, want the repo path", m.ID, m.Path)
		}
	}
	if !slices.Equal(ids, []string{"a", "b"}) {
		t.Errorf("kept %v, want [a b] in line, column and operator order", ids)
	}
}

func TestOnChangedLinesDropsAnAmbiguousFile(t *testing.T) {
	lines := map[string][]int{"a/total.go": {4}, "b/total.go": {4}}
	if kept := OnChangedLines([]Mutant{{ID: "x", Path: "total.go", Line: 4}}, lines); len(kept) != 0 {
		t.Errorf("kept %v for a name two changed files share", kept)
	}
}

func TestASurvivorIsAConfirmedMediumTestsFinding(t *testing.T) {
	m := Mutant{
		ID: "total.go:Discount:CONDITIONALS_BOUNDARY#2", Tool: "gremlins", Path: "svc/total.go", Line: 4, Operator: "CONDITIONALS_BOUNDARY",
		Original: "\tif amount > 100 && amount < 10000 {", Mutated: "\tif amount > 100 && amount <= 10000 {", Status: MutantSurvived,
	}
	f := SurvivorFinding(m, []string{"AC-1", "AC-2"}, contract.EvidenceItem{ID: "ev-9"})
	if f.Severity != contract.SeverityMedium || f.Category != "tests" || f.Rule != "mutant-survived" ||
		f.Source != string(contract.StageTestAudit) || !f.Confirmed || !slices.Equal(f.EvidenceIDs, []string{"ev-9"}) {
		t.Fatalf("finding = %+v", f)
	}
	if f.Suggestion == "" {
		t.Error("missing a suggestion for the survivor")
	}
	if f.Path != "svc/total.go" || f.Line != 4 {
		t.Errorf("finding points at %s:%d", f.Path, f.Line)
	}
	for _, want := range []string{"from `if amount > 100 && amount < 10000 {` to `if amount > 100 && amount <= 10000 {`", "AC-1, AC-2", "package", "outside"} {
		if !strings.Contains(f.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, f.Body)
		}
	}
	if f := SurvivorFinding(m, nil, contract.EvidenceItem{}); f.Confirmed || f.Suggestion != "" {
		t.Error("a finding with no evidence is confirmed")
	}
}

// With no criteria, the selected tests are the new and changed ones, which
// no criterion was mapped to: the finding must not claim they were.
func TestASurvivorWithNoCriteriaNamesTheNewTests(t *testing.T) {
	for _, tool := range []string{"mutmut", "stryker"} {
		f := SurvivorFinding(Mutant{Tool: tool, Path: "total.py", Line: 4, Status: MutantSurvived}, nil, contract.EvidenceItem{ID: "ev-1"})
		if !strings.Contains(f.Body, "new and changed tests") || strings.Contains(f.Body, "mapped") {
			t.Errorf("%s body = %q, want the new and changed tests and no mapping", tool, f.Body)
		}
	}
	// gremlins runs the package's tests, and says so, but claims no mapping.
	if f := SurvivorFinding(Mutant{Tool: "gremlins", Path: "total.go", Line: 4, Status: MutantSurvived}, nil, contract.EvidenceItem{ID: "ev-1"}); !strings.Contains(f.Body, "mutated package") || strings.Contains(f.Body, "mapped") {
		t.Errorf("gremlins body = %q, want the package's tests and no mapping", f.Body)
	}
}

// Each tool names its operators its own way; the title reads as words.
func TestTheSurvivorTitleNamesTheOperatorInWords(t *testing.T) {
	for op, want := range map[string]string{
		"CONDITIONALS_BOUNDARY": "A conditionals boundary mutant on line 4 survives the tests",
		"EqualityOperator":      "An equality operator mutant on line 4 survives the tests",
		"ArrowFunction":         "An arrow function mutant on line 4 survives the tests",
		"":                      "A mutant on line 4 survives the tests",
	} {
		if got := SurvivorFinding(Mutant{Line: 4, Operator: op}, nil, contract.EvidenceItem{ID: "ev-1"}).Title; got != want {
			t.Errorf("%q: title = %q, want %q", op, got, want)
		}
	}
}

func TestMutationSummaryCounts(t *testing.T) {
	ran := []Mutant{{Status: MutantKilled}, {Status: MutantKilled}, {Status: MutantSurvived}, {Status: MutantTimedOut}, {Status: MutantNotViable}}
	s := Summarise(ran, 3, nil)
	if !s.Ran || *s.Mutants != 4 || *s.Killed != 3 || *s.Survived != 1 || *s.TimedOut != 1 || *s.NotRun != 3 {
		t.Fatalf("summary = ran %v mutants %d killed %d survived %d timed out %d not run %d",
			s.Ran, *s.Mutants, *s.Killed, *s.Survived, *s.TimedOut, *s.NotRun)
	}
}
