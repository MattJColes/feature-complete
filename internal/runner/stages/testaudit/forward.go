package testaudit

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// ForwardTarget is a test whose base version the forward check runs against
// the head's source: one the change edited or deleted. A Go test is named.
// In another language the audit cannot read the source, so the entry stands
// for the cases the run reports in the file.
type ForwardTarget struct {
	// File is the test file's path in the base checkout.
	File string
	// Package is a Go test's import path in base.
	Package string
	// Name is a Go test function's name.
	Name string
	// Line is where a Go test starts in base.
	Line int
	// Deleted is true when the change removed the test or its whole file.
	Deleted bool
}

// FindForwardTargets lists the tests the change edited or deleted: in each
// modified Go test file, the base's tests whose source the change altered or
// removed, and every test in a removed Go test file. A modified or removed
// test file in another language is one target for the whole file. Added and
// renamed files have no base version at their path, so they are left out.
// Both checkouts are read through their roots, so a path or link that
// leads outside either is an error.
func FindForwardTargets(baseDir, headDir string, files []contract.ChangedFile) ([]ForwardTarget, error) {
	baseRoot, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, fmt.Errorf("test audit: open the base checkout: %w", err)
	}
	defer func() { _ = baseRoot.Close() }()
	headRoot, err := os.OpenRoot(headDir)
	if err != nil {
		return nil, fmt.Errorf("test audit: open the head checkout: %w", err)
	}
	defer func() { _ = headRoot.Close() }()
	var out []ForwardTarget
	for _, f := range files {
		if (f.Status != "modified" && f.Status != "removed") || !IsTestFile(f.Path) {
			continue
		}
		removed := f.Status == "removed"
		baseSrc, err := readFile(baseRoot, f.Path)
		if err != nil {
			return nil, fmt.Errorf("test audit: base: %w", err)
		}
		if path.Ext(f.Path) != ".go" {
			out = append(out, ForwardTarget{File: f.Path, Deleted: removed})
			continue
		}
		pkg, err := goPackage(baseRoot, path.Dir(f.Path))
		if err != nil {
			return nil, fmt.Errorf("test audit: base: %w", err)
		}
		baseFuncs, err := goTestFuncs(f.Path, baseSrc)
		if err != nil {
			return nil, fmt.Errorf("test audit: base: %w", err)
		}
		var headFuncs []goTestFunc
		if !removed {
			headSrc, err := readFile(headRoot, f.Path)
			if err != nil {
				return nil, fmt.Errorf("test audit: %w", err)
			}
			if headFuncs, err = goTestFuncs(f.Path, headSrc); err != nil {
				return nil, fmt.Errorf("test audit: %w", err)
			}
		}
		for _, fn := range baseFuncs {
			now, kept := findFunc(headFuncs, fn.name)
			if kept && now.source == fn.source {
				continue
			}
			out = append(out, ForwardTarget{File: f.Path, Package: pkg, Name: fn.name, Line: fn.line, Deleted: !kept})
		}
	}
	return out, nil
}

// goTestFunc is one Go test function: its name, first line and source.
type goTestFunc struct {
	name   string
	line   int
	source string
}

// goTestFuncs lists the test functions in a Go test file, in file order.
func goTestFuncs(name string, src []byte) ([]goTestFunc, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	var out []goTestFunc
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isGoTest(fn) {
			continue
		}
		start, end := fset.Position(fn.Pos()), fset.Position(fn.End())
		out = append(out, goTestFunc{name: fn.Name.Name, line: start.Line, source: string(src[start.Offset:end.Offset])})
	}
	return out, nil
}

func findFunc(funcs []goTestFunc, name string) (goTestFunc, bool) {
	for _, fn := range funcs {
		if fn.name == name {
			return fn, true
		}
	}
	return goTestFunc{}, false
}

// ForwardTest is a test the forward check judged: where it lives and the
// case its base version reported. File and Line are in the head for an
// edited test, and in base for a deleted one.
type ForwardTest struct {
	File string
	Line int
	Case Case
}

// ID names the test as path::name.
func (t ForwardTest) ID() string { return t.File + "::" + t.Case.Name }

// noForwardTargets is the skip of a change that edits or deletes no tests.
// The result leaves such a forward check out.
const noForwardTargets = "no changed or deleted tests"

// SkipForward is a forward check that did not run, and why.
func SkipForward(reason string) contract.ForwardCheck {
	return contract.ForwardCheck{SkippedReason: reason}
}

// Forward judges the forward check's run: the base versions of the tests
// the change edited or deleted, against the head's source. A changed test
// whose base version fails there while its head version passes on the head
// build was edited along with the behaviour it checks. A deleted test that
// fails there checked behaviour the change broke. A case the head build no
// longer reports, in a file of another language, was deleted from it. A
// tree that does not build, or a run in which none of the targets ran,
// skips the check with a reason.
func Forward(targets []ForwardTarget, head Report, fwd Run) (check contract.ForwardCheck, edited, deleted []ForwardTest) {
	switch {
	case len(targets) == 0:
		return SkipForward(noForwardTargets), nil, nil
	case fwd.Exit < 0:
		return SkipForward("the run of the base tests on the change did not finish"), nil, nil
	case len(fwd.Report.BuildFailed) > 0:
		return SkipForward("the tree with the base tests does not build: " + strings.Join(fwd.Report.BuildFailed, ", ")), nil, nil
	}
	onHead := map[Case]Outcome{}
	for _, c := range head.Cases {
		onHead[caseKey(c)] = c.Outcome
	}
	seen := map[Case]bool{}
	var changedRan, deletedRan int
	for _, c := range fwd.Report.Cases {
		key := caseKey(c)
		t, ok := targetOf(targets, c)
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		headOutcome, onHeadToo := onHead[key]
		gone := t.Deleted || (t.Package == "" && !onHeadToo)
		if gone {
			deletedRan++
		} else {
			changedRan++
		}
		if c.Outcome != Failed {
			continue
		}
		switch {
		case gone:
			deleted = append(deleted, ForwardTest{File: t.File, Line: t.Line, Case: key})
		case headOutcome == Passed:
			edited = append(edited, ForwardTest{File: t.File, Case: key})
		}
	}
	if changedRan+deletedRan == 0 {
		return SkipForward(fmt.Sprintf("the base versions of the changed tests did not run on the change (exit %d)", fwd.Exit)), nil, nil
	}
	check = contract.ForwardCheck{Ran: true, ChangedTests: &changedRan, DeletedTests: &deletedRan}
	for _, d := range deleted {
		check.DeletedFailing = append(check.DeletedFailing, d.ID())
	}
	return check, edited, deleted
}

// caseKey is a case without its outcome, to match one run's case to
// another's.
func caseKey(c Case) Case {
	c.Outcome = ""
	return c
}

// targetOf finds the target a case of the forward run belongs to: a Go test
// by its package and name, a file in another language by where the report
// places the case.
func targetOf(targets []ForwardTarget, c Case) (ForwardTarget, bool) {
	for _, t := range targets {
		switch {
		case t.Package != "":
			if c.Package == t.Package && c.Name == t.Name {
				return t, true
			}
		case c.Package == "" && c.Name != "" && inFile(c, t.File):
			return t, true
		}
	}
	return ForwardTarget{}, false
}

// forwardArgs narrows the forward run to the targets: a -run pattern for
// Go, else the test files, as selectArgs does for the revert check.
func forwardArgs(targets []ForwardTarget) []string {
	var selected []Selected
	for _, t := range targets {
		selected = append(selected, Selected{File: t.File, Case: Case{Package: t.Package, Name: t.Name}})
	}
	return selectArgs(selected)
}

// locateForward gives each edited test its line in the head checkout and
// each deleted test from another language its line in base. A Go test that
// was deleted already has its base line. A test whose name cannot be found
// points at line 1 of its file, which the finding schema needs.
func locateForward(headDir, baseDir string, edited, deleted []ForwardTest) {
	locate := func(dir string, tests []ForwardTest) {
		root, err := os.OpenRoot(dir)
		if err != nil {
			for i := range tests {
				tests[i].Line = max(tests[i].Line, 1)
			}
			return
		}
		defer func() { _ = root.Close() }()
		for i, t := range tests {
			if t.Line > 0 {
				continue
			}
			tests[i].Line = 1
			src, err := readFile(root, t.File)
			if err != nil {
				continue
			}
			var line int
			if t.Case.Package != "" {
				fn := regexp.MustCompile(`^func ` + regexp.QuoteMeta(t.Case.Name) + `\(`)
				line = lineOf(src, fn.MatchString)
			} else {
				line = nameLine(src, t.Case.Name)
			}
			tests[i].Line = max(line, 1)
		}
	}
	locate(headDir, edited)
	locate(baseDir, deleted)
}

// ForwardFindings turns the judged tests into findings and lists them in
// check. An edited test that a criterion asks for is an info finding: the
// behaviour changed as the pull request says. One that no criterion asks for
// is a medium tests finding with rule test-edited-to-pass. When explained is
// false the criteria could not be checked, so every edit is reported as one
// and says so. A deleted test that fails is a medium tests finding with rule
// deleted-test-fails, on the base side of the diff. Each finding cites the
// forward run and, for an edit, the head build's run as well.
func ForwardFindings(check *contract.ForwardCheck, edited []ForwardTest, asked map[string][]string, explained bool, deleted []ForwardTest, fwd, head contract.EvidenceItem) []contract.Finding {
	var findings []contract.Finding
	for _, e := range edited {
		f := contract.Finding{
			Path:     e.File,
			Line:     max(e.Line, 1),
			Category: "tests",
			Source:   string(contract.StageTestAudit),
		}
		ran := fmt.Sprintf("The forward check ran the base version of %s against the changed source. It failed there, "+
			"and the head version passes, so the change altered what this test checks.", e.ID())
		criteria := asked[e.ID()]
		switch {
		case len(criteria) > 0:
			check.ChangedAsDescribed = append(check.ChangedAsDescribed, e.ID())
			f.Severity, f.Rule = contract.SeverityInfo, "test-edited-as-described"
			f.Title = fmt.Sprintf("%s changed as the description asks", e.Case.Name)
			f.Body = ran + " " + strings.Join(criteria, ", ") + " " + plural(len(criteria), "asks", "ask") + " for the new behaviour."
		default:
			check.EditedToPass = append(check.EditedToPass, e.ID())
			f.Severity, f.Rule = contract.SeverityMedium, "test-edited-to-pass"
			f.Title = fmt.Sprintf("%s was edited to pass", e.Case.Name)
			if explained {
				f.Body = ran + " No criterion asks for that change, so the test may have been edited to match a wrong result."
			} else {
				f.Body = ran + " Whether a criterion asks for that change could not be checked, because the model's answer did not fit its schema."
			}
		}
		findings = append(findings, citeRuns(f, fwd, head))
	}
	for _, d := range deleted {
		findings = append(findings, citeRuns(contract.Finding{
			Path:     d.File,
			Line:     max(d.Line, 1),
			Side:     "LEFT",
			Severity: contract.SeverityMedium,
			Title:    fmt.Sprintf("Deleted test %s fails on the change", d.Case.Name),
			Body: fmt.Sprintf("The forward check ran %s, which the change deleted, against the changed source. "+
				"It failed, so the change breaks behaviour that test checked.", d.ID()),
			Category: "tests",
			Source:   string(contract.StageTestAudit),
			Rule:     "deleted-test-fails",
		}, fwd, contract.EvidenceItem{}))
	}
	for i := range findings {
		findings[i].ID = fmt.Sprintf("f-%d", i+1)
		findings[i].Title = redact.Redact(findings[i].Title, nil)
		findings[i].Body = redact.Redact(findings[i].Body, nil)
	}
	return findings
}

// citeRuns cites the forward run, which is the finding's evidence, and the
// head build's run when there is one. Without the forward run the finding
// is unconfirmed, as cite makes it.
func citeRuns(f contract.Finding, fwd, head contract.EvidenceItem) contract.Finding {
	f = cite(f, fwd)
	if f.Confirmed && head.ID != "" {
		f.EvidenceIDs = append(f.EvidenceIDs, head.ID)
	}
	return f
}

// forwardFiles lists the files the forward tree takes from base, once each.
func forwardFiles(targets []ForwardTarget) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range targets {
		if !seen[t.File] {
			seen[t.File] = true
			out = append(out, t.File)
		}
	}
	return out
}

// testSource is the source the model reads for one test: a Go test's
// function, else the whole file. A missing file is empty source.
func testSource(root *os.Root, t ForwardTest) (string, error) {
	src, err := readFile(root, t.File)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", err
	}
	if t.Case.Package == "" {
		return string(src), nil
	}
	funcs, err := goTestFuncs(t.File, src)
	if err != nil {
		return "", err
	}
	if fn, ok := findFunc(funcs, t.Case.Name); ok {
		return fn.source, nil
	}
	return "", nil
}
