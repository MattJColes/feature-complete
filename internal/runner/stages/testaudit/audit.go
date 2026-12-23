package testaudit

import (
	"fmt"
	"path"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// maxNamed caps how many failing tests a finding names. A default to tune.
const maxNamed = 20

// Run is one run of the test command.
type Run struct {
	// Exit is the command's exit code, or -1 when it did not finish.
	Exit   int
	Report Report
	// Item is the evidence item holding the run's output.
	Item contract.EvidenceItem
}

// Suite judges the full suite's run on the head build. A failing suite is a
// medium tests finding, never a failed run on its own: the criteria still
// decide the verdict. The finding points at the first failing test found in
// the head checkout, else at the manifest's tests.command.
func Suite(headDir, command string, head Run) (contract.Tests, []contract.Finding) {
	tests := contract.Tests{Command: command, Outcome: "passed"}
	var failed []string
	if head.Report.Format != "" {
		var p, f, s int
		for _, c := range head.Report.Cases {
			switch c.Outcome {
			case Passed:
				p++
			case Failed:
				f++
				failed = append(failed, caseName(c))
			case Skipped:
				s++
			}
		}
		tests.Passed, tests.Failed, tests.Skipped = &p, &f, &s
	}
	var title, body string
	switch {
	case head.Exit < 0:
		tests.Outcome = "error"
		title = "The test suite did not finish on the head build"
		body = "The test command was stopped before it exited, so the suite's result is unknown."
	case len(failed) > 0:
		tests.Outcome = "failed"
		title = fmt.Sprintf("%d %s on the head build", len(failed), plural(len(failed), "test fails", "tests fail"))
		body = "Failing: " + nameList(failed) + "."
	case len(head.Report.BuildFailed) > 0:
		tests.Outcome = "failed"
		title = "Tests do not build on the head build"
		body = "These packages' tests did not compile: " + strings.Join(head.Report.BuildFailed, ", ") + "."
	case head.Exit != 0:
		tests.Outcome = "failed"
		title = fmt.Sprintf("The test suite fails on the head build (exit %d)", head.Exit)
		body = "The test command exited non-zero."
	default:
		return tests, nil
	}
	at, line := suiteLocation(headDir, head.Report.Cases)
	return tests, []contract.Finding{cite(contract.Finding{
		ID:       "f-1",
		Path:     at,
		Line:     line,
		Severity: contract.SeverityMedium,
		Title:    title,
		Body:     redact.Redact(body+" The criteria still decide the verdict.", nil),
		Category: "tests",
		Source:   string(contract.StageTestAudit),
		Rule:     "suite-failed",
	}, head.Item)}
}

// cite makes f a confirmed finding citing item. A confirmed finding must
// cite its evidence, so when item was left out for size f is unconfirmed,
// and its body says why.
func cite(f contract.Finding, item contract.EvidenceItem) contract.Finding {
	if item.ID == "" {
		f.Confirmed, f.EvidenceIDs = false, []string{}
		f.Body += " Its evidence was over the size cap and was left out, so this finding is not confirmed."
		return f
	}
	f.Confirmed, f.EvidenceIDs = true, []string{item.ID}
	if item.Redaction == contract.RedactionFailed {
		return f
	}
	switch f.Rule {
	case "revert-check-pass":
		f.Suggestion = "Assert the changed behaviour with an input that fails on the base version and passes on the head."
	case "mutant-survived":
		f.Suggestion = "Choose an input that distinguishes the two versions and assert the expected result. Check for equivalent behaviour first."
	case "test-edited-to-pass":
		f.Suggestion = "Compare the old and new assertions with the requirement. Restore the original assertion if the behaviour should stay the same."
	case "deleted-test-fails":
		f.Suggestion = "Restore coverage of the deleted case or add a replacement test for the intended behaviour."
	}
	return f
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func nameList(names []string) string {
	if len(names) > maxNamed {
		return strings.Join(names[:maxNamed], ", ") + fmt.Sprintf(" and %d more", len(names)-maxNamed)
	}
	return strings.Join(names, ", ")
}

func caseName(c Case) string {
	switch {
	case c.Package != "":
		return c.Package + "." + c.Name
	case c.Class != "":
		return c.Class + "." + c.Name
	default:
		return c.Name
	}
}

// Selected is a new test the head build ran: the case in its report and
// where the test lives.
type Selected struct {
	File string
	Line int
	Case Case
}

// ID names the test as path::name.
func (s Selected) ID() string { return s.File + "::" + s.Case.Name }

// Resolve matches the new tests to the cases the head build's report holds.
// A new test the head build never ran cannot be judged and is left out.
func Resolve(news []NewTest, head Report) []Selected {
	var out []Selected
	for _, nt := range news {
		for _, c := range head.Cases {
			if nt.matches(c) {
				out = append(out, Selected{File: nt.File, Line: nt.Line, Case: Case{Package: c.Package, File: c.File, Class: c.Class, Name: c.Name}})
			}
		}
	}
	return out
}

func (nt NewTest) matches(c Case) bool {
	if c.Name == "" {
		return false
	}
	if nt.Name != "" {
		return c.Package == nt.Package && c.Name == nt.Name
	}
	if !inFile(c, nt.File) {
		return false
	}
	if nt.Whole {
		return true
	}
	for _, h := range nt.Hints {
		if strings.Contains(h, c.Name) {
			return true
		}
	}
	return false
}

// inFile reports whether a report places a case in file: by its file
// attribute, absolute or relative, or by a Python-style classname.
func inFile(c Case, file string) bool {
	if c.File != "" {
		return c.File == file || strings.HasSuffix(c.File, "/"+file)
	}
	if c.Class == "" {
		return false
	}
	module := strings.ReplaceAll(strings.TrimSuffix(file, path.Ext(file)), "/", ".")
	return c.Class == module || strings.HasPrefix(c.Class, module+".")
}

// SkipRevert is a revert check that did not run, and why.
func SkipRevert(reason string) contract.RevertCheck {
	return contract.RevertCheck{SkippedReason: reason}
}

// Revert judges the revert check's run: the new tests against base source.
// A new test that still passes there does not test the change, and is a
// medium tests finding with rule revert-check-pass. A tree that does not
// build, or a run in which the new tests never ran, skips the check with a
// reason and raises nothing.
func Revert(selected []Selected, revert Run) (contract.RevertCheck, []contract.Finding) {
	switch {
	case len(selected) == 0:
		return SkipRevert("no new tests ran on the head build"), nil
	case revert.Exit < 0:
		return SkipRevert("the run without the change did not finish"), nil
	case len(revert.Report.BuildFailed) > 0:
		return SkipRevert("the tree without the change does not build: " + strings.Join(revert.Report.BuildFailed, ", ")), nil
	}
	outcomes := map[Case]Outcome{}
	for _, c := range revert.Report.Cases {
		key := c
		key.Outcome = ""
		outcomes[key] = c.Outcome
	}
	ran := false
	for _, s := range selected {
		if _, ok := outcomes[s.Case]; ok {
			ran = true
		}
	}
	if !ran {
		return SkipRevert(fmt.Sprintf("the new tests did not run without the change (exit %d)", revert.Exit)), nil
	}
	n := len(selected)
	check := contract.RevertCheck{Ran: true, NewTests: &n}
	var findings []contract.Finding
	for _, s := range selected {
		if outcomes[s.Case] != Passed {
			continue
		}
		check.PassWithoutChange = append(check.PassWithoutChange, s.ID())
		findings = append(findings, cite(contract.Finding{
			ID:   fmt.Sprintf("f-%d", len(findings)+1),
			Path: s.File,
			// The finding schema needs a line with a path. Stage locates
			// every test; a caller that did not gets the file's first line.
			Line:     max(s.Line, 1),
			Severity: contract.SeverityMedium,
			Title:    redact.Redact(fmt.Sprintf("%s passes without the change", s.Case.Name), nil),
			Body: redact.Redact(fmt.Sprintf("The revert check ran %s against base source, with only the new and changed tests "+
				"from the head. It passed, so it does not test the change.", s.ID()), nil),
			Category: "tests",
			Source:   string(contract.StageTestAudit),
			Rule:     "revert-check-pass",
		}, revert.Item))
	}
	return check, findings
}
