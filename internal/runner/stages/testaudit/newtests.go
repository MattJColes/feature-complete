package testaudit

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxTestFile caps how much of one test file the audit reads. A default to
// tune, not a measured limit.
const maxTestFile = 1 << 20

// NewTest is a test the change added or changed. A Go test is named; in
// another language the audit cannot read the source, so the entry stands for
// the cases the test report places in the file.
type NewTest struct {
	// File is the test file's path in the repository.
	File string
	// Package is a Go test's import path.
	Package string
	// Name is a Go test function's name.
	Name string
	// Line is where a Go test function starts.
	Line int
	// Whole is true when every case in a non-Go file is new: the change
	// added the file.
	Whole bool
	// Hints are the lines the change added to a modified non-Go file. A case
	// is new when a hint names it.
	Hints []string
}

// FindNewTests reads the head checkout and lists the tests in each changed
// test file that the change added or touched. A Go test counts when the
// change added a line inside the function. Files are read through the
// checkout root, so a path or link that leads outside it is an error.
func FindNewTests(headDir string, files []TestFile) ([]NewTest, error) {
	root, err := os.OpenRoot(headDir)
	if err != nil {
		return nil, fmt.Errorf("test audit: open the head checkout: %w", err)
	}
	defer func() { _ = root.Close() }()
	var out []NewTest
	for _, f := range files {
		src, err := readFile(root, f.Path)
		if err != nil {
			return nil, fmt.Errorf("test audit: %w", err)
		}
		if path.Ext(f.Path) != ".go" {
			out = append(out, otherTests(f, src))
			continue
		}
		pkg, err := goPackage(root, path.Dir(f.Path))
		if err != nil {
			return nil, fmt.Errorf("test audit: %w", err)
		}
		tests, err := goTests(f, src, pkg)
		if err != nil {
			return nil, fmt.Errorf("test audit: %w", err)
		}
		out = append(out, tests...)
	}
	return out, nil
}

// readFile reads one file through the checkout root, refusing anything that
// is not a regular file.
func readFile(root *os.Root, name string) ([]byte, error) {
	// Stat before opening: opening a FIFO would block.
	info, err := root.Stat(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read %s: not a regular file", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	src, err := io.ReadAll(io.LimitReader(f, maxTestFile))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return src, nil
}

// otherTests is the entry for a test file in a language the audit cannot
// parse.
func otherTests(f TestFile, src []byte) NewTest {
	if f.Added {
		return NewTest{File: f.Path, Whole: true}
	}
	lines := strings.Split(string(src), "\n")
	nt := NewTest{File: f.Path}
	for _, n := range f.Lines {
		if n >= 1 && n <= len(lines) {
			nt.Hints = append(nt.Hints, lines[n-1])
		}
	}
	return nt
}

// goTests lists the Go test functions in src that the change added or
// touched.
func goTests(f TestFile, src []byte, pkg string) ([]NewTest, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, f.Path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", f.Path, err)
	}
	var out []NewTest
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isGoTest(fn) {
			continue
		}
		start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
		touched := f.Added || slices.ContainsFunc(f.Lines, func(n int) bool { return n >= start && n <= end })
		if touched {
			out = append(out, NewTest{File: f.Path, Package: pkg, Name: fn.Name.Name, Line: start})
		}
	}
	return out, nil
}

// isGoTest reports whether fn is a test go test runs: TestXxx, where Xxx
// does not start with a lower-case letter, taking one *testing.T.
func isGoTest(fn *ast.FuncDecl) bool {
	name := fn.Name.Name
	if fn.Recv != nil || !strings.HasPrefix(name, "Test") {
		return false
	}
	if rest := name[len("Test"):]; rest != "" {
		if r, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(r) {
			return false
		}
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

// goPackage works out the import path of the package in dir from the
// nearest go.mod at or above it.
func goPackage(root *os.Root, dir string) (string, error) {
	for d := dir; ; d = path.Dir(d) {
		mod, err := readFile(root, path.Join(d, "go.mod"))
		switch {
		case err == nil:
			module, err := modulePath(mod)
			if err != nil {
				return "", fmt.Errorf("%s: %w", path.Join(d, "go.mod"), err)
			}
			if d == dir {
				return module, nil
			}
			rel := strings.TrimPrefix(dir, d+"/")
			if d == "." {
				rel = dir
			}
			return module + "/" + rel, nil
		case !errors.Is(err, fs.ErrNotExist):
			return "", err
		}
		if d == "." {
			return "", fmt.Errorf("no go.mod at or above %s", dir)
		}
	}
}

// modulePath reads the module directive from a go.mod.
func modulePath(mod []byte) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(mod))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[0] != "module" {
			continue
		}
		if strings.HasPrefix(fields[1], `"`) {
			module, err := strconv.Unquote(fields[1])
			if err != nil {
				return "", fmt.Errorf("module directive: %w", err)
			}
			return module, nil
		}
		return fields[1], nil
	}
	return "", errors.New("no module directive")
}
