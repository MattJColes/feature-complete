package testaudit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

func readTree(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheRevertTreeIsBaseSourceWithHeadTests(t *testing.T) {
	base := writeTree(t, map[string]string{
		"go.mod":            "module m\n",
		"export.go":         "base source\n",
		"export_test.go":    "base test\n",
		".git/HEAD":         "ref: refs/heads/main\n",
		"vendor/lib/lib.go": "base lib\n",
	})
	if err := os.Symlink("export.go", filepath.Join(base, "alias.go")); err != nil {
		t.Fatal(err)
	}
	head := writeTree(t, map[string]string{
		"go.mod":               "module m\n",
		"export.go":            "head source\n",
		"export_test.go":       "head test\n",
		"helper.go":            "head helper\n",
		"internal/new_test.go": "head new test\n",
	})
	dst := filepath.Join(t.TempDir(), "revert")
	if err := testaudit.RevertTree(base, head, dst, []string{"export_test.go", "internal/new_test.go"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"export.go":            "base source\n",
		"export_test.go":       "head test\n",
		"internal/new_test.go": "head new test\n",
		"vendor/lib/lib.go":    "base lib\n",
		"alias.go":             "base source\n",
	} {
		if got := readTree(t, dst, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"helper.go", ".git/HEAD"} {
		if _, err := os.Lstat(filepath.Join(dst, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Errorf("%s is in the revert tree (err %v), want it left out", name, err)
		}
	}
	if target, err := os.Readlink(filepath.Join(dst, "alias.go")); err != nil || target != "export.go" {
		t.Errorf("alias.go links to %q (err %v), want export.go kept as a link", target, err)
	}
}

func TestTheRevertTreeRefusesATestOutsideTheCheckout(t *testing.T) {
	base := writeTree(t, map[string]string{"go.mod": "module m\n"})
	outside := writeTree(t, map[string]string{"secret_test.go": "outside\n"})
	head := writeTree(t, map[string]string{"go.mod": "module m\n"})
	if err := os.Symlink(filepath.Join(outside, "secret_test.go"), filepath.Join(head, "link_test.go")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../secret_test.go", "/etc/hostname", "link_test.go"} {
		dst := filepath.Join(t.TempDir(), "revert")
		if err := testaudit.RevertTree(base, head, dst, []string{p}); err == nil {
			t.Errorf("RevertTree copied %q from outside the checkout", p)
		}
	}
}

func TestTheRevertTreeRefusesAnExistingDestination(t *testing.T) {
	base := writeTree(t, map[string]string{"go.mod": "module m\n"})
	dst := writeTree(t, map[string]string{"left_over.go": "x\n"})
	if err := testaudit.RevertTree(base, base, dst, nil); err == nil {
		t.Fatal("RevertTree wrote into a directory that already exists")
	}
}

// The stage's work folder is not made before the revert check, so the tree
// makes its own parents.
func TestTheRevertTreeMakesItsParentFolders(t *testing.T) {
	base := writeTree(t, map[string]string{"go.mod": "module m\n"})
	dst := filepath.Join(t.TempDir(), "scratch", "test_audit", "revert")
	if err := testaudit.RevertTree(base, base, dst, nil); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, dst, "go.mod"); got != "module m\n" {
		t.Errorf("go.mod = %q", got)
	}
}
