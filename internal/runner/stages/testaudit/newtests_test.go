package testaudit_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

// writeTree writes files under a new directory and returns it.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const exportTests = `package export

import (
	"testing"
	tt "testing"
)

func TestHeaders(t *testing.T) {
	t.Log("one")
}

func TestRows(t *tt.T) {
	t.Log("two")
}

func Testlower(t *testing.T) {}

func TestHelper(n int) {}

func BenchmarkRows(b *testing.B) {}

func Test(t *testing.T) {}

func helper() {}

func TestTwo(t *testing.T, n int) {}

func TestPair(a, b *testing.T) {}

func TestBench(b *testing.B) {}
`

func TestAnAddedGoFileContributesEveryTest(t *testing.T) {
	head := writeTree(t, map[string]string{
		"go.mod":                    "module example.com/app\n\ngo 1.26\n",
		"internal/export/x_test.go": exportTests,
	})
	got, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: "internal/export/x_test.go", Added: true}})
	if err != nil {
		t.Fatal(err)
	}
	want := []testaudit.NewTest{
		{File: "internal/export/x_test.go", Package: "example.com/app/internal/export", Name: "TestHeaders", Line: 8},
		{File: "internal/export/x_test.go", Package: "example.com/app/internal/export", Name: "TestRows", Line: 12},
		{File: "internal/export/x_test.go", Package: "example.com/app/internal/export", Name: "Test", Line: 22},
	}
	if len(got) != len(want) {
		t.Fatalf("FindNewTests = %+v, want %+v", got, want)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("FindNewTests[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAModifiedGoFileContributesOnlyTheTestsItsLinesTouch(t *testing.T) {
	head := writeTree(t, map[string]string{
		"go.mod":    "module example.com/app\n",
		"x_test.go": exportTests,
	})
	got, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: "x_test.go", Lines: []int{13, 24}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "TestRows" || got[0].Package != "example.com/app" {
		t.Fatalf("FindNewTests = %+v, want only TestRows in the root package", got)
	}
}

func TestTheNearestGoModNamesThePackage(t *testing.T) {
	head := writeTree(t, map[string]string{
		"go.mod":               "module example.com/outer\n",
		"tools/go.mod":         "// a nested module\nmodule \"example.com/tools\" // quoted\n",
		"tools/lint/x_test.go": exportTests,
	})
	got, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: "tools/lint/x_test.go", Added: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].Package != "example.com/tools/lint" {
		t.Fatalf("FindNewTests = %+v, want package example.com/tools/lint", got)
	}
}

func TestAnotherLanguageIsMatchedByFile(t *testing.T) {
	head := writeTree(t, map[string]string{"tests/test_export.py": "def test_headers():\n    assert True\n"})
	got, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: "tests/test_export.py", Added: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].File != "tests/test_export.py" || got[0].Name != "" || !got[0].Whole {
		t.Fatalf("FindNewTests = %+v, want one whole-file entry", got)
	}
}

func TestAGoFileThatDoesNotParseIsAnError(t *testing.T) {
	head := writeTree(t, map[string]string{"go.mod": "module m\n", "x_test.go": "package x\nfunc TestA(t *testing.T) {\n"})
	_, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: "x_test.go", Added: true}})
	if err == nil || !strings.Contains(err.Error(), "x_test.go") {
		t.Fatalf("err = %v, want a parse error naming the file", err)
	}
}

func TestATestPathOutsideTheCheckoutIsRefused(t *testing.T) {
	outside := writeTree(t, map[string]string{"x_test.go": exportTests})
	head := writeTree(t, map[string]string{"go.mod": "module m\n"})
	if err := os.Symlink(filepath.Join(outside, "x_test.go"), filepath.Join(head, "link_test.go")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../x_test.go", "link_test.go"} {
		if _, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: p, Added: true}}); err == nil {
			t.Errorf("FindNewTests(%q) read outside the checkout", p)
		}
	}
}
