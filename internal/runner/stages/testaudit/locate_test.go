package testaudit_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

// tree writes files under a new folder and returns it.
func tree(t *testing.T, files map[string]string) string {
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

const manifestWithTests = `version: 1
app:
  build: docker compose build
tests:
  # the suite
  command: docker compose run --rm tests go test -json ./...
  timeout: 10m
gate:
  fail_on: high
`

func TestASuiteFindingPointsAtItsFailingTestOrTheManifest(t *testing.T) {
	goFiles := map[string]string{
		"go.mod":                  "module m\n\ngo 1.26\n",
		"export/export.go":        "package export\n",
		"export/export_test.go":   "package export\n\nimport \"testing\"\n\nfunc TestOther(t *testing.T) {}\n\nfunc TestRows(t *testing.T) {\n}\n",
		"other/export_test.go":    "package other\n\nimport \"testing\"\n\nfunc TestRows(t *testing.T) {}\n",
		"vendor/x/rows_test.go":   "package x\n\nfunc TestRows(t *testing.T) {}\n",
		testaudit.ManifestFile:    manifestWithTests,
		"web/export.test.ts":      "import { it } from 'vitest'\n\nit(\"writes headers\", () => {})\n",
		"tests/test_export.py":    "import pytest\n\n\nclass TestRows:\n    def test_rows(self):\n        assert False\n",
		"tests/test_flat.py":      "def test_flat():\n    assert False\n",
		"web/no-match.test.ts":    "it('something else', () => {})\n",
		"nested/deep/a_test.go":   "package deep\n\nfunc TestDeep(t *testing.T) {}\n",
		"nested/go.mod":           "module example.com/nested\n",
		"nested/deep/b_test.go":   "package deep\n",
		"export/zz_extra_test.go": "package export\n",
	}
	for name, c := range map[string]struct {
		files    map[string]string
		cases    []testaudit.Case
		exit     int
		wantPath string
		wantLine int
	}{
		"a go test by its package":      {goFiles, []testaudit.Case{{Package: "m/export", Name: "TestRows/empty", Outcome: testaudit.Failed}}, 1, "export/export_test.go", 7},
		"a go test in a nested module":  {goFiles, []testaudit.Case{{Package: "example.com/nested/deep", Name: "TestDeep", Outcome: testaudit.Failed}}, 1, "nested/deep/a_test.go", 3},
		"the first failing case":        {goFiles, []testaudit.Case{{Package: "m/export", Name: "TestOther", Outcome: testaudit.Passed}, {Package: "m/gone", Name: "TestGone", Outcome: testaudit.Failed}, {Package: "m/other", Name: "TestRows", Outcome: testaudit.Failed}}, 1, "other/export_test.go", 5},
		"a JUnit file attribute":        {goFiles, []testaudit.Case{{File: "web/export.test.ts", Name: "writes headers", Outcome: testaudit.Failed}}, 1, "web/export.test.ts", 3},
		"a JUnit file without the name": {goFiles, []testaudit.Case{{File: "web/no-match.test.ts", Name: "writes headers", Outcome: testaudit.Failed}}, 1, "web/no-match.test.ts", 1},
		"a pytest class":                {goFiles, []testaudit.Case{{Class: "tests.test_export.TestRows", Name: "test_rows", Outcome: testaudit.Failed}}, 1, "tests/test_export.py", 5},
		"a pytest module":               {goFiles, []testaudit.Case{{Class: "tests.test_flat", Name: "test_flat", Outcome: testaudit.Failed}}, 1, "tests/test_flat.py", 1},
		"a vendored test is not it":     {goFiles, []testaudit.Case{{Package: "m/vendor/x", Name: "TestRows", Outcome: testaudit.Failed}}, 1, testaudit.ManifestFile, 6},
		"a path out of the checkout":    {goFiles, []testaudit.Case{{File: "../escape.py", Name: "test_x", Outcome: testaudit.Failed}}, 1, testaudit.ManifestFile, 6},
		"an absolute path":              {goFiles, []testaudit.Case{{File: "/app/web/export.test.ts", Name: "writes headers", Outcome: testaudit.Failed}}, 1, "web/export.test.ts", 3},
		"no report":                     {goFiles, nil, 2, testaudit.ManifestFile, 6},
		"no manifest in the checkout":   {map[string]string{"README.md": "hi\n"}, nil, 2, testaudit.ManifestFile, 1},
		"tests with no command line":    {map[string]string{testaudit.ManifestFile: "version: 1\ntests:\n  timeout: 1m\ngate: {}\n"}, nil, 2, testaudit.ManifestFile, 2},
		"a flow-style tests block":      {map[string]string{testaudit.ManifestFile: "version: 1\ntests: {command: npm test}\n"}, nil, 2, testaudit.ManifestFile, 2},
		"tests last with no command":    {map[string]string{testaudit.ManifestFile: "version: 1\ntests:\n  timeout: 1m\n"}, nil, 2, testaudit.ManifestFile, 2},
		"a comment in the block":        {map[string]string{testaudit.ManifestFile: "tests:\n# why\n  command: make test\n"}, nil, 2, testaudit.ManifestFile, 3},
		"a command after the block":     {map[string]string{testaudit.ManifestFile: "tests:\n  timeout: 1m\napp:\n  command: x\n"}, nil, 2, testaudit.ManifestFile, 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := testaudit.Run{Exit: c.exit, Item: contract.EvidenceItem{ID: "ev-0001"}}
			if len(c.cases) > 0 {
				r.Report = testaudit.Report{Format: testaudit.FormatJUnit, Cases: c.cases}
			}
			_, findings := testaudit.Suite(tree(t, c.files), "go test ./...", r)
			if len(findings) != 1 {
				t.Fatalf("findings = %+v, want one", findings)
			}
			if f := findings[0]; f.Path != c.wantPath || f.Line != c.wantLine {
				t.Errorf("finding at %s:%d, want %s:%d", f.Path, f.Line, c.wantPath, c.wantLine)
			}
		})
	}
}

// The test command runs in the app's own image, whose working folder the
// audit does not know, so JavaScript runners such as jest-junit and node:test
// report the failing file as an absolute path in the container, or as a
// file URL. The finding points at the longest tail of that path the checkout
// holds; a base name alone must also name the test.
func TestASuiteFindingMapsAnAbsoluteSandboxPathIntoTheCheckout(t *testing.T) {
	files := map[string]string{
		testaudit.ManifestFile:     manifestWithTests,
		"tests/export.test.ts":     "import { it } from 'vitest'\n\nit('writes headers', () => {})\n",
		"src/foo.test.js":          "test('adds', () => {})\n\ntest('subtracts', () => {})\n",
		"web/tests/export.test.ts": "it('writes footers', () => {})\n",
		"root.test.mjs":            "\nit('loads', () => {})\n",
		"src/no-match.test.js":     "it('something else', () => {})\n",
		"app/src/foo.test.js":      "test('subtracts', () => {})\n",
	}
	for name, c := range map[string]struct {
		file     string
		test     string
		wantPath string
		wantLine int
	}{
		"a relative path":                  {"tests/export.test.ts", "writes headers", "tests/export.test.ts", 3},
		"a relative path with a dot":       {"./src/foo.test.js", "subtracts", "src/foo.test.js", 3},
		"a path in a /workspace folder":    {"/workspace/tests/export.test.ts", "writes headers", "tests/export.test.ts", 3},
		"a path in a /usr/src folder":      {"/usr/src/project/src/foo.test.js", "subtracts", "src/foo.test.js", 3},
		"the longest tail wins":            {"/app/src/foo.test.js", "subtracts", "app/src/foo.test.js", 1},
		"a deeper tail wins over a short":  {"/ws/web/tests/export.test.ts", "writes footers", "web/tests/export.test.ts", 1},
		"a file URL":                       {"file:///workspace/src/foo.test.js", "adds", "src/foo.test.js", 1},
		"a file URL with localhost":        {"file://localhost/workspace/src/foo.test.js", "adds", "src/foo.test.js", 1},
		"a file URL with an escape":        {"file:///work%20space/src/foo.test.js", "adds", "src/foo.test.js", 1},
		"a jest-junit name":                {"/workspace/tests/export.test.ts", "export writes headers", "tests/export.test.ts", 3},
		"a test name not in the file":      {"/workspace/src/no-match.test.js", "writes headers", "src/no-match.test.js", 1},
		"a base name that names the test":  {"/home/node/root.test.mjs", "loads", "root.test.mjs", 2},
		"a base name alone is not enough":  {"/tmp/other/root.test.mjs", "does not load", testaudit.ManifestFile, 6},
		"a path outside the checkout":      {"/usr/lib/node_modules/vitest/dist/runner.js", "writes headers", testaudit.ManifestFile, 6},
		"a file URL on another host":       {"file://build-host/workspace/src/foo.test.js", "adds", testaudit.ManifestFile, 6},
		"another URL scheme":               {"https://example.test/src/foo.test.js", "adds", testaudit.ManifestFile, 6},
		"a parent folder in the path":      {"/workspace/../../etc/passwd", "root", testaudit.ManifestFile, 6},
		"a relative path out":              {"../tests/export.test.ts", "writes headers", testaudit.ManifestFile, 6},
		"a windows path is not guessed at": {`C:\workspace\tests\export.test.ts`, "writes headers", testaudit.ManifestFile, 6},
		"the root alone":                   {"/", "writes headers", testaudit.ManifestFile, 6},
		"a folder in the checkout":         {"/workspace/tests", "writes headers", testaudit.ManifestFile, 6},
	} {
		t.Run(name, func(t *testing.T) {
			r := testaudit.Run{Exit: 1, Item: contract.EvidenceItem{ID: "ev-0001"}, Report: testaudit.Report{Format: testaudit.FormatJUnit,
				Cases: []testaudit.Case{{File: c.file, Name: c.test, Outcome: testaudit.Failed}}}}
			_, findings := testaudit.Suite(tree(t, files), "npm test", r)
			if len(findings) != 1 {
				t.Fatalf("findings = %+v, want one", findings)
			}
			if f := findings[0]; f.Path != c.wantPath || f.Line != c.wantLine {
				t.Errorf("finding at %s:%d, want %s:%d", f.Path, f.Line, c.wantPath, c.wantLine)
			}
		})
	}
}

func TestASuiteFindingIsValidWhereverItPoints(t *testing.T) {
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	dir := tree(t, map[string]string{testaudit.ManifestFile: manifestWithTests})
	for name, r := range map[string]testaudit.Run{
		"a failing case": run(1, "ev-0001", goCase("TestGone", testaudit.Failed)),
		"a failed exit":  run(2, "ev-0001"),
		"no finish":      run(-1, "ev-0001"),
		"a build failure": {Exit: 1, Item: contract.EvidenceItem{ID: "ev-0001"},
			Report: testaudit.Report{Format: testaudit.FormatGoTestJSON, BuildFailed: []string{"m/broken"}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, d := range []string{dir, t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
				_, findings := testaudit.Suite(d, "go test ./...", r)
				raw, err := json.Marshal(findings[0])
				if err != nil {
					t.Fatal(err)
				}
				if err := v.Validate(contract.KindFinding, raw); err != nil {
					t.Errorf("finding %s is not schema-valid: %v", raw, err)
				}
			}
		})
	}
}

func TestASuiteFindingDoesNotFollowALinkOutOfTheCheckout(t *testing.T) {
	outside := tree(t, map[string]string{"outside_test.py": "def test_x():\n    pass\n"})
	dir := tree(t, map[string]string{testaudit.ManifestFile: manifestWithTests})
	if err := os.Symlink(filepath.Join(outside, "outside_test.py"), filepath.Join(dir, "link_test.py")); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	r := testaudit.Run{Exit: 1, Item: contract.EvidenceItem{ID: "ev-0001"}, Report: testaudit.Report{Format: testaudit.FormatJUnit,
		Cases: []testaudit.Case{{File: "link_test.py", Name: "test_x", Outcome: testaudit.Failed}}}}
	_, findings := testaudit.Suite(dir, "pytest", r)
	if f := findings[0]; f.Path != testaudit.ManifestFile || f.Line != 6 {
		t.Errorf("finding at %s:%d, want the manifest: a link out of the checkout is not read", f.Path, f.Line)
	}
}
