package testaudit

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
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

// locateSelected gives each new test from another language the line its
// name is on, as a Go test already has. A finding needs a path and a line
// to satisfy the finding schema, so a test whose name cannot be found
// points at line 1 of its file. The checkout is read through its root, as
// in suiteLocation.
func locateSelected(headDir string, selected []Selected) []Selected {
	out := slices.Clone(selected)
	for i := range out {
		out[i].Line = max(out[i].Line, 1)
	}
	root, err := os.OpenRoot(headDir)
	if err != nil {
		return out
	}
	defer func() { _ = root.Close() }()
	for i, s := range selected {
		if s.Line > 0 {
			continue
		}
		c := s.Case
		if c.File != "" {
			// The report's file attribute may be absolute in the sandbox;
			// the new test's own path is the one in the checkout.
			c.File = s.File
		}
		if p, l, ok := testLocation(root, c, nil); ok && p == s.File {
			out[i].Line = l
		}
	}
	return out
}

// testLocation finds one failing case's file and line in the checkout.
func testLocation(root *os.Root, c Case, goDirs []string) (string, int, bool) {
	switch {
	case c.File != "":
		return reportedFile(root, c.File, c.Name)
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

// reportedFile finds a JUnit file attribute's file and the test's line in
// the checkout. A relative path is taken as it is. The test command runs in
// the app's own image, whose working folder the audit does not know, so
// runners such as jest-junit and node:test write an absolute path in the
// container, sometimes as a file URL. Such a path points at the longest tail
// of it that is a file in the checkout. A tail that is only the base name
// must also name the test, so a file from outside the checkout is not taken
// for one in it by its name alone. The sandbox runs Linux containers, so a
// Windows path is not looked for.
func reportedFile(root *os.Root, file, test string) (string, int, bool) {
	if strings.HasPrefix(file, "file:") {
		u, err := url.Parse(file)
		if err != nil || (u.Host != "" && u.Host != "localhost") {
			return "", 0, false
		}
		file = u.Path
	}
	name := filepath.ToSlash(filepath.Clean(file))
	if !path.IsAbs(name) {
		if !filepath.IsLocal(name) {
			return "", 0, false
		}
		src, err := readFile(root, name)
		if err != nil {
			return "", 0, false
		}
		return name, max(nameLine(src, test), 1), true
	}
	parts := strings.Split(strings.TrimPrefix(name, "/"), "/")
	for i := range parts {
		tail := path.Join(parts[i:]...)
		if !filepath.IsLocal(tail) {
			continue
		}
		src, err := readFile(root, tail)
		if err != nil {
			continue
		}
		line := nameLine(src, test)
		if line == 0 && i == len(parts)-1 {
			break
		}
		return tail, max(line, 1), true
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

// nameLine is the line that names a test from a JUnit report. Reporters
// such as jest-junit put the describe blocks' names before the test's own,
// so when the whole name is not in the file, the longest run of its last
// words (two at least) that appears in quotes is looked for instead. It
// returns 0 when neither is found.
func nameLine(src []byte, name string) int {
	if l := lineOf(src, func(l string) bool { return strings.Contains(l, name) }); l > 0 {
		return l
	}
	words := strings.Fields(name)
	for i := 1; i <= len(words)-2; i++ {
		tail := strings.Join(words[i:], " ")
		quoted := func(l string) bool {
			for _, q := range []string{"'", `"`, "`"} {
				if strings.Contains(l, q+tail+q) {
					return true
				}
			}
			return false
		}
		if l := lineOf(src, quoted); l > 0 {
			return l
		}
	}
	return 0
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
