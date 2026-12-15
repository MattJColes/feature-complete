package testaudit_test

import (
	"slices"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

func TestTestFilesAreFoundByConvention(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"internal/export/export_test.go", true},
		{"export.go", false},
		{"tests/test_export.py", true},
		{"export_test.py", true},
		{"export.py", false},
		{"src/export.test.ts", true},
		{"src/export.spec.tsx", true},
		{"src/export.test.mjs", true},
		{"src/__tests__/export.js", true},
		{"src/export.ts", false},
		{"spec/export_spec.rb", true},
		{"test/export_test.rb", true},
		{"src/test/java/ExportTest.java", true},
		{"src/test/java/ExportTests.java", true},
		{"src/main/java/Export.java", false},
		{"ExportTest.kt", true},
		{"docs/testing.md", false},
		{"contest.go", false},
		{"test_data.json", false},
	} {
		if got := testaudit.IsTestFile(tc.path); got != tc.want {
			t.Errorf("IsTestFile(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

const sampleDiff = `diff --git a/export.go b/export.go
index 1111111..2222222 100644
--- a/export.go
+++ b/export.go
@@ -1,3 +1,4 @@
 package invoices
+// headers
 func Export() {}
 func Other() {}
diff --git a/export_test.go b/export_test.go
index 3333333..4444444 100644
--- a/export_test.go
+++ b/export_test.go
@@ -2,3 +2,4 @@ package invoices
 import "testing"
-func TestOld(t *testing.T) {}
+func TestOld(t *testing.T) { t.Log("x") }
+++ counter
 func TestKept(t *testing.T) {}
@@ -20,2 +21,3 @@ func helper() {}
 // a
+// b
 // c
\ No newline at end of file
diff --git a/new_test.go b/new_test.go
new file mode 100644
--- /dev/null
+++ b/new_test.go
@@ -0,0 +1,2 @@
+package invoices
+func TestNew(t *testing.T) {}
diff --git a/gone_test.go b/gone_test.go
deleted file mode 100644
--- a/gone_test.go
+++ /dev/null
@@ -1,1 +0,0 @@
-package invoices
diff --git "a/odd name_test.go" "b/odd name_test.go"
--- "a/odd name_test.go"
+++ "b/odd name_test.go"
@@ -1 +1 @@
-x
\ No newline at end of file
+y
`

func TestAddedLinesFollowTheHunks(t *testing.T) {
	got := testaudit.AddedLines(sampleDiff)
	want := map[string][]int{
		"export.go":        {2},
		"export_test.go":   {3, 4, 22},
		"new_test.go":      {1, 2},
		"odd name_test.go": {1},
	}
	if len(got) != len(want) {
		t.Fatalf("AddedLines = %v, want %v", got, want)
	}
	for path, lines := range want {
		if !slices.Equal(got[path], lines) {
			t.Errorf("AddedLines[%q] = %v, want %v", path, got[path], lines)
		}
	}
}

func TestAddedLinesIgnoreAHunkHeaderInsideAHunk(t *testing.T) {
	diff := "--- a/x_test.go\n+++ b/x_test.go\n@@ -1,1 +1,2 @@\n+@@ -1 +500 @@\n a\n+b\n"
	got := testaudit.AddedLines(diff)["x_test.go"]
	if !slices.Equal(got, []int{1}) {
		t.Fatalf("AddedLines = %v, want [1]: a hunk that has run its count ends", got)
	}
}

func TestChangedTestsKeepAddedAndModifiedTestFiles(t *testing.T) {
	files := []contract.ChangedFile{
		{Path: "export.go", Status: "modified"},
		{Path: "export_test.go", Status: "modified"},
		{Path: "new_test.go", Status: "added"},
		{Path: "gone_test.go", Status: "removed"},
		{Path: "moved_test.go", PreviousPath: "old_test.go", Status: "renamed"},
	}
	got := testaudit.ChangedTests(files, sampleDiff)
	want := []testaudit.TestFile{
		{Path: "export_test.go", Lines: []int{3, 4, 22}},
		{Path: "new_test.go", Added: true, Lines: []int{1, 2}},
		{Path: "moved_test.go"},
	}
	if len(got) != len(want) {
		t.Fatalf("ChangedTests = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Path != want[i].Path || got[i].Added != want[i].Added || !slices.Equal(got[i].Lines, want[i].Lines) {
			t.Errorf("ChangedTests[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
