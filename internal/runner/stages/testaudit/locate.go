package testaudit

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// ManifestFile is the manifest's path in a checkout. A failing suite whose
// failing tests cannot be found in the head checkout points here, at the
// tests.command that ran it.
const ManifestFile = ".feature-complete.yml"

// maxWalk caps how many entries the search for a Go test's package visits.
// A default to tune.
const maxWalk = 20000

// errWalkCap stops a walk that reached maxWalk.
var errWalkCap = errors.New("walk cap reached")

// suiteLocation is where the suite-failed finding points: the first failing
// test the head checkout holds, else the manifest line that names
// tests.command. Every place is a path and a line, so the finding always
// has the location the finding schema requires. Files are read through the
// checkout root; the checkout is untrusted, so a path that leaves it is
// never followed.
func suiteLocation(headDir string, cases []Case) (string, int) {
	root, err := os.OpenRoot(headDir)
	if err != nil {
		return ManifestFile, 1
	}
	defer func() { _ = root.Close() }()
	var goDirs []string
	walked := false
	for _, c := range cases {
		if c.Outcome != Failed || c.Name == "" {
			continue
		}
		if c.Package != "" && !walked {
			goDirs, walked = goTestDirs(root), true
		}
		if p, l, ok := testLocation(root, c, goDirs); ok {
			return p, l
		}
	}
	return ManifestFile, manifestLine(root)
}

// testLocation finds one failing case's file and line in the checkout.
func testLocation(root *os.Root, c Case, goDirs []string) (string, int, bool) {
	switch {
	case c.File != "":
		name := filepath.ToSlash(filepath.Clean(c.File))
		if !filepath.IsLocal(name) {
			return "", 0, false
		}
		src, err := readFile(root, name)
		if err != nil {
			return "", 0, false
		}
		return name, max(lineOf(src, func(l string) bool { return strings.Contains(l, c.Name) }), 1), true
	case c.Package != "":
		fn := regexp.MustCompile(`^func ` + regexp.QuoteMeta(strings.SplitN(c.Name, "/", 2)[0]) + `\(`)
		for _, dir := range goDirs {
			if pkg, err := goPackage(root, dir); err != nil || pkg != c.Package {
				continue
			}
			if p, l, ok := findInDir(root, dir, "_test.go", fn); ok {
				return p, l, true
			}
		}
	case c.Class != "":
		// pytest's classname is the module path, sometimes with a class
		// after it: tests.test_export or tests.test_export.TestRows.
		parts := strings.Split(c.Class, ".")
		def := regexp.MustCompile(`^\s*(async\s+)?def ` + regexp.QuoteMeta(c.Name) + `\(`)
		for n := len(parts); n > 0 && n >= len(parts)-1; n-- {
			name := path.Join(parts[:n]...) + ".py"
			if !filepath.IsLocal(name) {
				continue
			}
			src, err := readFile(root, name)
			if err != nil {
				continue
			}
			if l := lineOf(src, def.MatchString); l > 0 {
				return name, l, true
			}
		}
	}
	return "", 0, false
}

// goTestDirs lists the folders that hold Go test files, skipping vendored,
// hidden and node_modules folders.
func goTestDirs(root *os.Root) []string {
	var dirs []string
	seen := map[string]bool{}
	visited := 0
	_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // an unreadable folder is skipped, not fatal
		}
		if visited++; visited > maxWalk {
			return errWalkCap
		}
		if d.IsDir() {
			base := path.Base(p)
			if p != "." && (strings.HasPrefix(base, ".") || base == "vendor" || base == "node_modules" || base == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		if dir := path.Dir(p); strings.HasSuffix(p, "_test.go") && !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
		return nil
	})
	return dirs
}

// findInDir finds the first line matching re in the folder's files with
// the given suffix, in name order.
func findInDir(root *os.Root, dir, suffix string, re *regexp.Regexp) (string, int, bool) {
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return "", 0, false
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), suffix) {
			continue
		}
		name := path.Join(dir, e.Name())
		src, err := readFile(root, name)
		if err != nil {
			continue
		}
		if l := lineOf(src, re.MatchString); l > 0 {
			return name, l, true
		}
	}
	return "", 0, false
}

// manifestLine is the line of tests.command in the head checkout's
// manifest, else the tests: line, else 1.
func manifestLine(root *os.Root) int {
	src, err := readFile(root, ManifestFile)
	if err != nil {
		return 1
	}
	tests, n := 0, 0
	sc := bufio.NewScanner(bytes.NewReader(src))
	sc.Buffer(make([]byte, 0, 64*1024), int(maxTestFile))
	for sc.Scan() {
		n++
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "tests:"):
			tests = n
		case tests > 0 && line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "#"):
			// The next top-level key ends the tests block.
			return tests
		case tests > 0 && strings.HasPrefix(strings.TrimSpace(line), "command:"):
			return n
		}
	}
	return max(tests, 1)
}

// lineOf is the 1-based number of the first line match accepts, or 0.
func lineOf(src []byte, match func(string) bool) int {
	sc := bufio.NewScanner(bytes.NewReader(src))
	sc.Buffer(make([]byte, 0, 64*1024), int(maxTestFile))
	for n := 1; sc.Scan(); n++ {
		if match(sc.Text()) {
			return n
		}
	}
	return 0
}
