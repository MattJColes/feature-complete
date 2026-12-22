package testaudit

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// strykerHelper drives Stryker inside the mutation container: it lists the
// mutants on the changed lines and runs one place at a time.
//
//go:embed fc_stryker.mjs
var strykerHelper string

// strykerID is a Stryker mutant ID safe to put in single quotes: a plain
// path, the mutant's place, its mutator and its index there. The list
// comes from the sandbox.
var strykerID = regexp.MustCompile(`^[A-Za-z0-9_./@+-]+:[0-9]+:[0-9]+-[0-9]+:[0-9]+:[A-Za-z]+:[0-9]+$`)

// strykerMarker starts the line the prelude prints when Stryker cannot run.
const strykerMarker = "@@fc-stryker "

// strykerMinNode is the oldest Node Stryker supports, from its spike.
const strykerMinNode = 22

// NodePlan is what the Stryker helper needs on every call: the changed
// lines as Stryker ranges and the selected test files, by repository path.
type NodePlan struct {
	Ranges []string `json:"ranges"`
	Tests  []string `json:"tests"`
}

// strykerRanges are the changed TypeScript and JavaScript lines as Stryker
// ranges, path:start-end, one for each run of consecutive lines, sorted.
func strykerRanges(lines map[string][]int) []string {
	var out []string
	for _, f := range slices.Sorted(maps.Keys(lines)) {
		if l := language(f); l != "typescript" && l != "javascript" {
			continue
		}
		ls := slices.Sorted(slices.Values(lines[f]))
		for i := 0; i < len(ls); {
			j := i
			for j+1 < len(ls) && ls[j+1] == ls[j]+1 {
				j++
			}
			out = append(out, fmt.Sprintf("%s:%d-%d", f, ls[i], ls[j]))
			i = j + 1
		}
	}
	return out
}

// strykerPrelude checks the image can run Stryker, installs it into the
// tree once from the tools image's npm cache, and writes the helper and
// the plan.
func strykerPrelude(p NodePlan) (string, error) {
	plan, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("mutation check: the Stryker plan: %w", err)
	}
	if strings.Contains(strykerHelper, heredocEnd) || bytes.Contains(plan, []byte(heredocEnd)) {
		return "", fmt.Errorf("mutation check: the Stryker plan holds %s", heredocEnd)
	}
	dir := sandbox.MutationDir
	install, err := sandbox.StrykerInstallScript(dir + "/npm-cache")
	if err != nil {
		return "", fmt.Errorf("mutation check: %w", err)
	}
	return `command -v node >/dev/null || { echo "` + strykerMarker + `no-node"; exit 0; }
major=$(node -p 'process.versions.node.split(".")[0]')
[ "$major" -ge ` + strconv.Itoa(strykerMinNode) + ` ] 2>/dev/null || { echo "` + strykerMarker + `node $major"; exit 0; }
command -v ps >/dev/null || { echo "` + strykerMarker + `no-ps"; exit 0; }
if [ ! -e ` + dir + `/.stryker-ready ]; then
  command -v npm >/dev/null || { echo "` + strykerMarker + `no-npm"; exit 0; }
  rm -rf ` + dir + `/npm-cache
  { ` + install + `; } > ` + dir + `/npm.log 2>&1 || { echo "` + strykerMarker + `npm"; tail -n 3 ` + dir + `/npm.log; exit 0; }
  touch ` + dir + `/.stryker-ready
fi
cat > ` + dir + `/fc_stryker.mjs <<'` + heredocEnd + `'
` + strykerHelper + `
` + heredocEnd + `
cat > ` + dir + `/stryker-plan.json <<'` + heredocEnd + `'
` + string(plan) + `
` + heredocEnd + `
export FC_MUTATION_DIR=` + dir + ` FC_STRYKER_PLAN=` + dir + `/stryker-plan.json
`, nil
}

// strykerCall runs the Stryker helper with args.
func strykerCall(args string) string {
	return helperCall(`node `+sandbox.MutationDir+`/fc_stryker.mjs `+args, sandbox.MutationDir+"/stryker.log")
}

// strykerSkip reads the line the prelude prints when it stops before the
// helper runs, as pythonSkip does.
func strykerSkip(out []byte, w *capture.Writer) (string, bool) {
	i := bytes.Index(out, []byte(strykerMarker))
	if i < 0 || bytes.Contains(out, []byte(exitMarker)) {
		return "", false
	}
	line, rest, _ := strings.Cut(string(out[i+len(strykerMarker):]), "\n")
	line = strings.TrimSpace(line)
	switch {
	case line == "no-node":
		return "the test image has no node on its PATH", true
	case line == "no-ps":
		return "Stryker needs ps, and the test image has none", true
	case line == "no-npm":
		return "the test image has no npm to install Stryker with", true
	case line == "npm":
		return "npm could not install Stryker offline: " + w.Redact(lastLines([]byte(rest), 3)), true
	case strings.HasPrefix(line, "node "):
		v := strings.TrimPrefix(line, "node ")
		if _, err := strconv.Atoi(v); err != nil || len(v) > 3 {
			v = "a version the check cannot read"
		} else {
			v = "Node " + v
		}
		return fmt.Sprintf("Stryker %s needs Node %d or later, and the tests run on %s", sandbox.StrykerVersion, strykerMinNode, v), true
	default:
		return "the test image cannot run Stryker", true
	}
}

// strykerList is the helper's list report.
type strykerList struct {
	Skip    string `json:"skip"`
	Mutants []struct {
		ID       string `json:"id"`
		Path     string `json:"path"`
		Line     int    `json:"line"`
		Column   int    `json:"column"`
		Operator string `json:"operator"`
		Original string `json:"original"`
		Mutated  string `json:"mutated"`
	} `json:"mutants"`
}

// listStryker lists the TypeScript and JavaScript mutants. An image that
// cannot run Stryker, a runner it has no plugin for, or a list it cannot
// read is a skip reason; only a sandbox that fails outright is an error.
func listStryker(ctx context.Context, m Mutator, tools sandbox.MutationTools, p NodePlan, timeout time.Duration, w *capture.Writer) ([]Mutant, string, error) {
	prelude, err := strykerPrelude(p)
	if err != nil {
		return nil, "", err
	}
	run, err := m.Mutate(ctx, tools, prelude+strykerCall("list"), timeout)
	if err != nil {
		return nil, "", fmt.Errorf("mutation check: list the TypeScript and JavaScript mutants: %w", err)
	}
	if why, ok := strykerSkip(run.Output, w); ok {
		return nil, why, nil
	}
	if run.TimedOut {
		return nil, "the time limit ran out while Stryker listed the mutants", nil
	}
	exit, rest := splitExit(run.Output)
	raw := report(rest)
	var list strykerList
	if exit != 0 || raw == nil || json.Unmarshal(raw, &list) != nil {
		return nil, "Stryker could not list the mutants: " + w.Redact(lastLines(rest, 3)), nil
	}
	if list.Skip != "" {
		return nil, w.Redact(list.Skip), nil
	}
	var out []Mutant
	for _, mu := range list.Mutants {
		name := path.Clean(mu.Path)
		if mu.ID == "" || mu.Line < 1 || name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return nil, "Stryker's list of mutants names a file outside the tree or a mutant with no line", nil
		}
		out = append(out, Mutant{
			ID: mu.ID, Tool: "stryker", Path: name, Line: mu.Line, Column: mu.Column, Operator: mu.Operator,
			Original: mu.Original, Mutated: mu.Mutated,
		})
	}
	return out, "", nil
}

// runStryker runs a single TypeScript or JavaScript mutant. An ID that is
// not safe to quote, a timeout or a report that cannot be read leaves the
// mutant not run.
func runStryker(ctx context.Context, m Mutator, tools sandbox.MutationTools, p NodePlan, mu Mutant, timeout time.Duration) (Mutant, error) {
	if !strykerID.MatchString(mu.ID) {
		return mu, nil
	}
	prelude, err := strykerPrelude(p)
	if err != nil {
		return mu, err
	}
	run, err := m.Mutate(ctx, tools, prelude+strykerCall("run '"+mu.ID+"'"), timeout)
	if err != nil {
		return mu, fmt.Errorf("mutation check: run %s: %w", mu.ID, err)
	}
	if run.TimedOut {
		return mu, nil
	}
	_, rest := splitExit(run.Output)
	var got struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if raw := report(rest); raw == nil || json.Unmarshal(raw, &got) != nil || got.ID != mu.ID {
		return mu, nil
	}
	mu.Status = strykerStatus(got.Status)
	return mu, nil
}

// strykerStatus maps Stryker's status for a mutant. A mutant no selected
// test reaches is not killed by them, so it survives.
func strykerStatus(status string) MutantStatus {
	switch status {
	case "Killed":
		return MutantKilled
	case "Survived", "NoCoverage":
		return MutantSurvived
	case "Timeout":
		return MutantTimedOut
	case "CompileError", "RuntimeError":
		return MutantNotViable
	default:
		return MutantNotRun
	}
}
