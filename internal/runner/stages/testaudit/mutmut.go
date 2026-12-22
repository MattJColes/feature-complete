package testaudit

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// mutmutHelper drives mutmut inside the mutation container: it lists the
// mutants with their lines and runs one at a time.
//
//go:embed fc_mutmut.py
var mutmutHelper string

// mutmutID is a mutmut name safe to put in single quotes: a dotted Python
// path, with ǁ around a class name. The list comes from the sandbox.
var mutmutID = regexp.MustCompile(`^[\pL\pN_.ǁ]+$`)

// pythonMinor is a Python version as the image reports it.
var pythonMinor = regexp.MustCompile(`^3\.[0-9]{1,2}$`)

const (
	// reportMarker comes before the helper's JSON report.
	reportMarker = "@@fc-report"
	// pythonMarker reports the image's Python version when the tools
	// image ships no wheels for it, or "none" when it has no Python.
	pythonMarker = "@@fc-python "
	heredocEnd   = "FC_MUTMUT_EOF"
)

// PythonPlan is what the helper needs to rebuild mutmut's configuration
// on every call: the changed source files and the selected tests, by
// repository path. A resumed run may be on a new sandbox, so nothing is
// kept between calls but the tree.
type PythonPlan struct {
	Files []string `json:"files"`
	Tests []string `json:"tests"`
}

// pythonPrelude finds the image's Python, refuses one the tools image has
// no wheels for, unpacks the wheels once and writes the helper and the
// plan. The wheels go to the end of sys.path in the helper, so the app's
// own pytest wins.
func pythonPrelude(p PythonPlan) (string, error) {
	plan, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("mutation check: the Python plan: %w", err)
	}
	if strings.Contains(mutmutHelper, heredocEnd) || bytes.Contains(plan, []byte(heredocEnd)) {
		return "", fmt.Errorf("mutation check: the Python plan holds %s", heredocEnd)
	}
	dir := sandbox.MutationDir
	return `py=$(command -v python3 || command -v python) || { echo "` + pythonMarker + `none"; exit 0; }
minor=$("$py" -c 'import sys; print("%d.%d" % sys.version_info[:2])')
if [ ! -d "` + sandbox.ToolsDir + `/python/$minor" ]; then echo "` + pythonMarker + `$minor"; exit 0; fi
if [ ! -e ` + dir + `/py/.ready ]; then
  "$py" -c 'import glob, sys, zipfile
for w in sorted(glob.glob(sys.argv[1] + "/*.whl")):
    zipfile.ZipFile(w).extractall(sys.argv[2])' "` + sandbox.ToolsDir + `/python/$minor" ` + dir + `/py && touch ` + dir + `/py/.ready
fi
cat > ` + dir + `/fc_mutmut.py <<'` + heredocEnd + `'
` + mutmutHelper + `
` + heredocEnd + `
cat > ` + dir + `/mutmut-plan.json <<'` + heredocEnd + `'
` + string(plan) + `
` + heredocEnd + `
export FC_MUTMUT_LIB=` + dir + `/py FC_MUTMUT_PLAN=` + dir + `/mutmut-plan.json
`, nil
}

// helperCall runs a helper's command with its output in log, and prints
// its exit code, then its report, or the end of its log when it wrote none.
func helperCall(command, log string) string {
	return command + ` > ` + log + ` 2>&1
echo "` + exitMarker + `$?"
if grep -qx '` + reportMarker + `' ` + log + `; then sed -n '/^` + reportMarker + `$/,$p' ` + log + `; else tail -n 20 ` + log + `; fi
`
}

// mutmutCall runs the mutmut helper with args.
func mutmutCall(args string) string {
	return helperCall(`"$py" `+sandbox.MutationDir+`/fc_mutmut.py `+args, sandbox.MutationDir+"/mutmut.log")
}

// pythonSkip reads the version line the prelude prints when it stops
// before the helper runs. Once the helper ran, the output is the app's and
// mutmut's, and a version line there means nothing.
func pythonSkip(out []byte) (string, bool) {
	i := bytes.Index(out, []byte(pythonMarker))
	if i < 0 || bytes.Contains(out, []byte(exitMarker)) {
		return "", false
	}
	v, _, _ := strings.Cut(string(out[i+len(pythonMarker):]), "\n")
	v = strings.TrimSpace(v)
	switch {
	case v == "none":
		return "the test image has no python3 or python on its PATH", true
	case pythonMinor.MatchString(v):
		return fmt.Sprintf("mutmut %s is shipped for Python %s, and the tests run on Python %s",
			sandbox.MutmutVersion, strings.Join(sandbox.PythonMinors(), ", "), v), true
	default:
		return "the test image's Python reported a version the check cannot read", true
	}
}

// report is the JSON after the report marker, or nil.
func report(out []byte) []byte {
	i := bytes.LastIndex(out, []byte(reportMarker+"\n"))
	if i < 0 {
		return nil
	}
	return bytes.TrimSpace(out[i+len(reportMarker)+1:])
}

// mutmutList is the helper's list report.
type mutmutList struct {
	Skip    string `json:"skip"`
	Mutants []struct {
		ID       string `json:"id"`
		Path     string `json:"path"`
		Line     int    `json:"line"`
		Column   int    `json:"column"`
		Original string `json:"original"`
		Mutated  string `json:"mutated"`
	} `json:"mutants"`
}

// listMutmut lists the Python mutants. A Python the tools image has no
// wheels for, a helper that cannot list, or a report it cannot read is a
// skip reason; only a sandbox that fails outright is an error.
func listMutmut(ctx context.Context, m Mutator, tools sandbox.MutationTools, p PythonPlan, timeout time.Duration, w *capture.Writer) ([]Mutant, string, error) {
	prelude, err := pythonPrelude(p)
	if err != nil {
		return nil, "", err
	}
	run, err := m.Mutate(ctx, tools, prelude+mutmutCall("list"), timeout)
	if err != nil {
		return nil, "", fmt.Errorf("mutation check: list the Python mutants: %w", err)
	}
	if why, ok := pythonSkip(run.Output); ok {
		return nil, why, nil
	}
	if run.TimedOut {
		return nil, "the time limit ran out while mutmut listed the mutants", nil
	}
	exit, rest := splitExit(run.Output)
	raw := report(rest)
	var list mutmutList
	if exit != 0 || raw == nil || json.Unmarshal(raw, &list) != nil {
		return nil, "mutmut could not list the mutants: " + w.Redact(lastLines(rest, 3)), nil
	}
	if list.Skip != "" {
		return nil, w.Redact(list.Skip), nil
	}
	var out []Mutant
	for _, mu := range list.Mutants {
		name := path.Clean(mu.Path)
		if mu.ID == "" || mu.Line < 1 || name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return nil, "mutmut's list of mutants names a file outside the tree or a mutant with no line", nil
		}
		out = append(out, Mutant{
			ID: mu.ID, Tool: "mutmut", Path: name, Line: mu.Line, Column: mu.Column,
			Original: mu.Original, Mutated: mu.Mutated,
		})
	}
	return out, "", nil
}

// runMutmut runs a single Python mutant. An ID that is not safe to quote,
// a timeout or a report that cannot be read leaves the mutant not run.
func runMutmut(ctx context.Context, m Mutator, tools sandbox.MutationTools, p PythonPlan, mu Mutant, timeout time.Duration) (Mutant, error) {
	if !mutmutID.MatchString(mu.ID) {
		return mu, nil
	}
	prelude, err := pythonPrelude(p)
	if err != nil {
		return mu, err
	}
	run, err := m.Mutate(ctx, tools, prelude+mutmutCall("run '"+mu.ID+"'"), timeout)
	if err != nil {
		return mu, fmt.Errorf("mutation check: run %s: %w", mu.ID, err)
	}
	if run.TimedOut {
		return mu, nil
	}
	_, rest := splitExit(run.Output)
	var got struct {
		ID       string          `json:"id"`
		ExitCode json.RawMessage `json:"exit_code"`
	}
	if raw := report(rest); raw == nil || json.Unmarshal(raw, &got) != nil || got.ID != mu.ID {
		return mu, nil
	}
	mu.Status = mutmutStatus(string(got.ExitCode))
	return mu, nil
}

// mutmutStatus maps mutmut's exit code for a mutant, as its own table
// reads them. A mutant no selected test reaches is not killed by them, so
// it survives; a crash or a skip is not run.
func mutmutStatus(code string) MutantStatus {
	switch strings.TrimSpace(code) {
	case "1", "3":
		return MutantKilled
	case "0", "5", "33":
		return MutantSurvived
	case "36", "24", "-24", "152", "255":
		return MutantTimedOut
	case "37":
		return MutantNotViable
	default:
		return MutantNotRun
	}
}

// pythonNodeID is a selected Python test as pytest names it: the file,
// then any classes from the JUnit classname past the module, then the
// test.
func pythonNodeID(s Selected) string {
	module := strings.Split(strings.TrimSuffix(s.File, ".py"), "/")
	class := strings.Split(s.Case.Class, ".")
	if s.Case.Class == "" {
		class = nil
	}
	// The classname starts with the module's dotted name, which may be a
	// suffix of the file's path: drop the longest such prefix.
	skip := 0
	for k := min(len(module), len(class)); k > 0; k-- {
		if slices.Equal(class[:k], module[len(module)-k:]) {
			skip = k
			break
		}
	}
	parts := append([]string{s.File}, class[skip:]...)
	return strings.Join(append(parts, s.Case.Name), "::")
}
