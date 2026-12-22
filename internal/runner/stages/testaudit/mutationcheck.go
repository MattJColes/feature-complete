package testaudit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/mutation"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// Mutator runs scripts in a mutation container. *sandbox.Sandbox is one.
type Mutator interface {
	MutationTools(ctx context.Context, ref string) (sandbox.MutationTools, error)
	Mutate(ctx context.Context, tools sandbox.MutationTools, script string, timeout time.Duration) (sandbox.TestRun, error)
}

// MutationDeps is what the mutation check needs beyond the audit's own
// results.
type MutationDeps struct {
	Config *contract.MutationConfig
	Risk   *contract.Risk
	// ToolsImage is the pinned tools image; empty skips the check.
	ToolsImage string
	// Mutator runs the tools; nil skips the check.
	Mutator  Mutator
	Files    []contract.ChangedFile
	Diff     string
	Evidence *capture.Writer
	// Selected are the new and changed tests the head build ran; Mapping
	// ties them to criteria unless MappingFailed.
	Selected      []Selected
	Mapping       Mapping
	MappingFailed bool
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// exitMarker separates a script's own output from the report it prints.
const exitMarker = "@@fc-exit "

// gremlinsID is a mutant ID safe to put in single quotes: the list comes
// from the sandbox.
var gremlinsID = regexp.MustCompile(`^[A-Za-z0-9_./:#-]+$`)

// MutationPlan is a mutation check ready to run: the mutants on the
// changed lines within the cap, in order. A run records it, then runs the
// mutants in batches, each its own step, and finishes with FinishMutation.
type MutationPlan struct {
	Tools sandbox.MutationTools `json:"tools"`
	// Languages listed mutants; Skipped are the changed languages that did
	// not, and SkipReasons says why for those whose tool could not run.
	Languages   []string          `json:"languages"`
	Mutants     []Mutant          `json:"mutants"`
	Skipped     []string          `json:"skipped,omitzero"`
	SkipReasons map[string]string `json:"skip_reasons,omitzero"`
	// Python is what the mutmut helper needs, when Python is in the plan.
	Python *PythonPlan `json:"python,omitempty"`
	// Node is what the Stryker helper needs, when TypeScript or JavaScript
	// is in the plan.
	Node *NodePlan `json:"node,omitempty"`
	// NotRun counts the mutants over the cap.
	NotRun int `json:"not_run"`
	// Tests and Criteria are the selected tests and the criteria they cover.
	Tests    []string      `json:"tests"`
	Criteria []string      `json:"criteria,omitzero"`
	Timeout  time.Duration `json:"timeout"`
}

// MutationCheck runs the whole check in this process: plan, the mutants
// one at a time until the time limit, then the result. A run with a
// durable runtime runs the same parts as steps instead.
func MutationCheck(ctx context.Context, deps MutationDeps) (contract.Mutation, []contract.Finding, error) {
	plan, skipped, err := PlanMutation(ctx, deps)
	if err != nil || plan == nil {
		return skipped, nil, err
	}
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	deadline := now().Add(plan.Timeout)
	var ran []Mutant
	stop := ""
	for _, m := range plan.Mutants {
		if !now().Before(deadline) {
			stop = "timeout"
			break
		}
		got, err := RunMutants(ctx, deps.Mutator, plan.Tools, *plan, []Mutant{m}, deadline.Sub(now()))
		if err != nil {
			return contract.Mutation{}, nil, err
		}
		ran = append(ran, got...)
	}
	if stop == "" && CutOff(ran) && !now().Before(deadline) {
		stop = "timeout"
	}
	return FinishMutation(ctx, deps.Evidence, *plan, ran, stop)
}

// CutOff reports whether a mutant that started was left not run, as one
// is when the time limit runs out while it runs.
func CutOff(ran []Mutant) bool {
	return slices.ContainsFunc(ran, func(m Mutant) bool { return m.Status == MutantNotRun })
}

// PlanMutation decides whether the check runs and lists the mutants it
// will run. A nil plan comes with the skipped result and its reason; only
// a sandbox that fails outright is an error.
func PlanMutation(ctx context.Context, deps MutationDeps) (*MutationPlan, contract.Mutation, error) {
	if run, why := mutation.ShouldRun(deps.Config, deps.Risk); !run {
		return nil, skipMutation(why), nil
	}
	targets := MutationTargets(deps.Files, deps.Diff)
	if len(targets.Lines) == 0 {
		s := skipMutation("no changed line is in a language the check supports")
		s.SkippedLanguages = targets.Skipped
		return nil, s, nil
	}
	tests, criteria := mutationTests(deps)
	if len(tests) == 0 {
		return nil, skipMutation("no test covers the change: the change adds or changes no test the head build ran"), nil
	}
	if deps.Mutator == nil {
		return nil, skipMutation("this run has no sandbox to mutate in"), nil
	}
	tools, err := deps.Mutator.MutationTools(ctx, deps.ToolsImage)
	var unavailable *sandbox.ToolsUnavailableError
	switch {
	case errors.As(err, &unavailable):
		return nil, skipMutation(unavailable.Reason), nil
	case err != nil:
		return nil, contract.Mutation{}, fmt.Errorf("mutation check: %w", err)
	}
	timeout := deps.Config.TimeoutOrDefault()
	plan := &MutationPlan{Tools: tools, Criteria: criteria, Timeout: timeout, SkipReasons: map[string]string{}}
	var listed []Mutant
	for _, tool := range []string{"gremlins", "mutmut", "stryker"} {
		var langs []string
		for _, lang := range targets.Languages {
			if toolFor(lang) == tool {
				langs = append(langs, lang)
			}
		}
		if len(langs) == 0 {
			continue
		}
		ms, why, err := listTool(ctx, deps, tool, langs, tools, tests, targets, timeout, plan)
		if err != nil {
			return nil, contract.Mutation{}, err
		}
		if why != "" {
			for _, lang := range langs {
				plan.SkipReasons[lang] = why
			}
			continue
		}
		listed = append(listed, ms...)
		plan.Languages = append(plan.Languages, langs...)
	}
	plan.Skipped = append(slices.Clone(targets.Skipped), slices.Collect(maps.Keys(plan.SkipReasons))...)
	slices.Sort(plan.Skipped)
	if len(plan.Languages) == 0 {
		return nil, skipMutation(joinReasons(plan.SkipReasons)), nil
	}
	kept := OnChangedLines(listed, targets.Lines)
	if len(kept) == 0 {
		s := skipMutation("the tools made no mutant on the changed lines")
		s.SkippedLanguages = plan.Skipped
		return nil, s, nil
	}
	limit := deps.Config.MaxMutantsOrDefault()
	plan.Mutants, plan.NotRun = kept[:min(len(kept), limit)], max(len(kept)-limit, 0)
	for _, s := range tests {
		plan.Tests = append(plan.Tests, s.ID())
	}
	return plan, contract.Mutation{}, nil
}

// toolFor is the tool that mutates a language.
func toolFor(lang string) string {
	switch lang {
	case "go":
		return "gremlins"
	case "python":
		return "mutmut"
	case "typescript", "javascript":
		return "stryker"
	default:
		return ""
	}
}

// listTool lists the mutants one tool makes in its languages, against the
// selected tests in those languages. A reason means the languages skipped.
func listTool(ctx context.Context, deps MutationDeps, tool string, langs []string, tools sandbox.MutationTools, tests []Selected,
	targets Targets, timeout time.Duration, plan *MutationPlan) ([]Mutant, string, error) {
	var own []Selected
	for _, s := range tests {
		if toolFor(language(s.File)) == tool {
			own = append(own, s)
		}
	}
	if len(own) == 0 {
		names := make([]string, len(langs))
		for i, l := range langs {
			names[i] = languageName(l)
		}
		return nil, fmt.Sprintf("no new or changed %s test ran", strings.Join(names, " or ")), nil
	}
	switch tool {
	case "gremlins":
		return listGremlins(ctx, deps.Mutator, tools, timeout, deps.Evidence)
	case "mutmut":
		p := PythonPlan{}
		for f := range targets.Lines {
			if language(f) == "python" {
				p.Files = append(p.Files, f)
			}
		}
		slices.Sort(p.Files)
		for _, s := range own {
			p.Tests = append(p.Tests, pythonNodeID(s))
		}
		plan.Python = &p
		return listMutmut(ctx, deps.Mutator, tools, p, timeout, deps.Evidence)
	default:
		p := NodePlan{Ranges: strykerRanges(targets.Lines)}
		for _, s := range own {
			if !slices.Contains(p.Tests, s.File) {
				p.Tests = append(p.Tests, s.File)
			}
		}
		slices.Sort(p.Tests)
		plan.Node = &p
		return listStryker(ctx, deps.Mutator, tools, p, timeout, deps.Evidence)
	}
}

// languageName is a language as a sentence names it.
func languageName(lang string) string {
	switch lang {
	case "go":
		return "Go"
	case "python":
		return "Python"
	case "typescript":
		return "TypeScript"
	case "javascript":
		return "JavaScript"
	default:
		return lang
	}
}

// joinReasons is the skip reason when no language could run: the one
// reason, or each language's in turn.
func joinReasons(reasons map[string]string) string {
	if len(reasons) == 1 {
		for _, r := range reasons {
			return r
		}
	}
	langs := slices.Sorted(maps.Keys(reasons))
	parts := make([]string, 0, len(langs))
	for _, l := range langs {
		parts = append(parts, languageName(l)+": "+reasons[l])
	}
	return strings.Join(parts, "; ")
}

// RunMutants runs each mutant against the selected tests within timeout.
// A mutant the time ran out on, or whose report cannot be read, stays not
// run; it is never counted as killed.
func RunMutants(ctx context.Context, m Mutator, tools sandbox.MutationTools, plan MutationPlan, mutants []Mutant, timeout time.Duration) ([]Mutant, error) {
	deadline := time.Now().Add(timeout)
	out := make([]Mutant, 0, len(mutants))
	for _, mu := range mutants {
		left := max(time.Until(deadline), time.Second)
		var got Mutant
		var err error
		switch {
		case mu.Tool == "mutmut" && plan.Python != nil:
			got, err = runMutmut(ctx, m, tools, *plan.Python, mu, left)
		case mu.Tool == "stryker" && plan.Node != nil:
			got, err = runStryker(ctx, m, tools, *plan.Node, mu, left)
		case mu.Tool == "gremlins":
			got, err = runGremlins(ctx, m, tools, mu, left)
		default:
			got = mu
		}
		if err != nil {
			return nil, err
		}
		out = append(out, got)
	}
	return out, nil
}

// FinishMutation records the mutants that ran as the test result item and
// turns them into the result and a finding for each survivor. stop is why
// the check ended early, or "". A record left out for size reports no score
// and no survivor, with the reason, since nothing could confirm them.
func FinishMutation(ctx context.Context, w *capture.Writer, plan MutationPlan, ran []Mutant, stop string) (contract.Mutation, []contract.Finding, error) {
	notRun := plan.NotRun + len(plan.Mutants) - len(ran)
	summary := Summarise(ran, notRun, plan.Skipped)
	if stop != "" {
		summary.Partial, summary.StopReason = true, stop
	}
	item, err := recordMutants(ctx, w, ran, plan, notRun)
	var dropped *capture.DropError
	switch {
	case errors.As(err, &dropped):
		// The post job recounts the score and each survivor from the record,
		// and refuses a result that claims either without it.
		s := skipMutation(fmt.Sprintf("its record of %d %s is %d bytes, over the %d-byte evidence size cap, so no score can be checked",
			len(ran), plural(len(ran), "mutant", "mutants"), dropped.Dropped.Size, dropped.Dropped.Cap))
		s.SkippedLanguages = plan.Skipped
		return s, nil, nil
	case err != nil:
		return contract.Mutation{}, nil, err
	}
	var findings []contract.Finding
	for _, m := range ran {
		if m.Status == MutantSurvived {
			findings = append(findings, SurvivorFinding(m, plan.Criteria, item))
		}
	}
	return summary, findings, nil
}

func skipMutation(reason string) contract.Mutation {
	return contract.Mutation{SkippedReason: reason}
}

// mutationTests are the selected tests mapped to at least one criterion,
// with the criteria they cover, in order. In a language where no test is
// mapped, or when the mapping failed, every selected test of that language
// runs: a unit test of the helper behind a criterion maps to nothing, yet
// still decides whether the changed lines are tested.
func mutationTests(deps MutationDeps) ([]Selected, []string) {
	mapped := map[string]bool{}
	for _, s := range deps.Selected {
		if len(deps.Mapping.Criteria[s.ID()]) > 0 {
			mapped[toolFor(language(s.File))] = true
		}
	}
	var tests []Selected
	var criteria []string
	for _, s := range deps.Selected {
		ids := deps.Mapping.Criteria[s.ID()]
		if !deps.MappingFailed && len(ids) == 0 && mapped[toolFor(language(s.File))] {
			continue
		}
		tests = append(tests, s)
		for _, id := range ids {
			if !slices.Contains(criteria, id) {
				criteria = append(criteria, id)
			}
		}
	}
	slices.Sort(criteria)
	return tests, criteria
}

// listGremlins lists every mutant with a dry run, which also runs the
// tests once for coverage: a failing suite stops it, and the check skips.
func listGremlins(ctx context.Context, m Mutator, tools sandbox.MutationTools, timeout time.Duration, w *capture.Writer) ([]Mutant, string, error) {
	script := sandbox.GremlinsPath + " unleash --dry-run -o " + sandbox.MutationDir + "/list.json . > " +
		sandbox.MutationDir + "/list.log 2>&1\necho \"" + exitMarker + "$?\"\ncat " + sandbox.MutationDir +
		"/list.json 2>/dev/null || tail -n 20 " + sandbox.MutationDir + "/list.log\n"
	run, err := m.Mutate(ctx, tools, script, timeout)
	if err != nil {
		return nil, "", fmt.Errorf("mutation check: list the mutants: %w", err)
	}
	if run.TimedOut {
		return nil, "the time limit ran out while gremlins listed the mutants", nil
	}
	exit, report := splitExit(run.Output)
	if exit != 0 {
		return nil, "the tests fail on the unmutated tree, or gremlins could not list the mutants: " +
			w.Redact(lastLines(report, 3)), nil
	}
	listed, err := ParseGremlins(report)
	if err != nil {
		return nil, "could not read gremlins' list of mutants: " + err.Error(), nil
	}
	return listed, "", nil
}

// runGremlins runs a single mutant. An ID that is not safe to quote, a
// timeout or a report that cannot be read leaves the mutant not run.
func runGremlins(ctx context.Context, m Mutator, tools sandbox.MutationTools, mu Mutant, timeout time.Duration) (Mutant, error) {
	if !gremlinsID.MatchString(mu.ID) {
		return mu, nil
	}
	script := sandbox.GremlinsPath + " unleash --mutant '" + mu.ID + "' -o " + sandbox.MutationDir + "/one.json . > " +
		sandbox.MutationDir + "/one.log 2>&1\necho \"" + exitMarker + "$?\"\ncat " + sandbox.MutationDir + "/one.json 2>/dev/null\n" +
		"rm -f " + sandbox.MutationDir + "/one.json\n"
	run, err := m.Mutate(ctx, tools, script, timeout)
	if err != nil {
		return mu, fmt.Errorf("mutation check: run %s: %w", mu.ID, err)
	}
	if run.TimedOut {
		return mu, nil
	}
	_, report := splitExit(run.Output)
	got, err := ParseGremlins(report)
	if err != nil || len(got) != 1 || got[0].ID != mu.ID {
		return mu, nil
	}
	mu.Status, mu.Original, mu.Mutated = got[0].Status, got[0].Original, got[0].Mutated
	return mu, nil
}

// splitExit reads the exit code the script printed and the text after it.
func splitExit(out []byte) (int, []byte) {
	i := bytes.LastIndex(out, []byte(exitMarker))
	if i < 0 {
		return -1, out
	}
	rest := out[i+len(exitMarker):]
	line, after, _ := bytes.Cut(rest, []byte("\n"))
	code, err := strconv.Atoi(strings.TrimSpace(string(line)))
	if err != nil {
		return -1, after
	}
	return code, after
}

func lastLines(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], " ")
}

// recordedMutant is one mutant in the mutation test result item.
type recordedMutant struct {
	ID       string `json:"id"`
	Tool     string `json:"tool"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column,omitempty"`
	Operator string `json:"operator"`
	Status   string `json:"status"`
	Original string `json:"original,omitempty"`
	Mutated  string `json:"mutated,omitempty"`
}

// recordMutants keeps every mutant that ran, and the tests that ran them,
// as the test result item the findings cite, with a count of the planned
// mutants that never started. Over its size cap, or over what is left of
// the bundle cap, it is left out and the *capture.DropError is returned.
func recordMutants(ctx context.Context, w *capture.Writer, ran []Mutant, plan MutationPlan, notStarted int) (contract.EvidenceItem, error) {
	doc := struct {
		NotStarted  int               `json:"not_started,omitzero"`
		Tools       map[string]string `json:"tools"`
		Tests       []string          `json:"tests"`
		Mutants     []recordedMutant  `json:"mutants"`
		SkipReasons map[string]string `json:"skip_reasons,omitzero"`
	}{NotStarted: notStarted, Tools: map[string]string{}, Tests: append([]string{}, plan.Tests...), Mutants: []recordedMutant{}, SkipReasons: plan.SkipReasons}
	for _, lang := range plan.Languages {
		switch lang {
		case "go":
			doc.Tools["gremlins"] = sandbox.GremlinsVersion
		case "python":
			doc.Tools["mutmut"] = sandbox.MutmutVersion
		case "typescript", "javascript":
			doc.Tools["stryker"] = sandbox.StrykerVersion
		}
	}
	for _, m := range ran {
		status := string(m.Status)
		if status == "" {
			status = "not_run"
		}
		doc.Mutants = append(doc.Mutants, recordedMutant{
			ID: m.ID, Tool: m.Tool, Path: m.Path, Line: m.Line, Column: m.Column, Operator: m.Operator,
			Status: status, Original: m.Original, Mutated: m.Mutated,
		})
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("mutation check: record the mutants: %w", err)
	}
	item, err := w.Write(ctx, "test_audit/mutation.json", raw, capture.Meta{
		Kind: contract.EvidenceTestResult, Subkind: "mutation", MediaType: "application/json",
		Stage: contract.StageTestAudit, Source: capture.SourceTool, Tool: "tests",
		Alt: fmt.Sprintf("Mutation test result: %d mutants on the changed lines", len(ran)),
	})
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("mutation check: record the mutants: %w", err)
	}
	return item, nil
}
