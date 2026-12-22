package testaudit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// MutationCheck mutates the changed lines and runs the selected tests
// against each mutant. Every reason not to run is a skipped result with
// that reason; only a sandbox that fails outright is an error.
func MutationCheck(ctx context.Context, deps MutationDeps) (contract.Mutation, []contract.Finding, error) {
	if run, why := mutation.ShouldRun(deps.Config, deps.Risk); !run {
		return skipMutation(why), nil, nil
	}
	targets := MutationTargets(deps.Files, deps.Diff)
	if len(targets.Lines) == 0 {
		s := skipMutation("no changed line is in a language the check supports")
		s.SkippedLanguages = targets.Skipped
		return s, nil, nil
	}
	tests, criteria := mutationTests(deps)
	if len(tests) == 0 {
		return skipMutation("no test covers the change: no new or changed test is mapped to a criterion"), nil, nil
	}
	if deps.Mutator == nil {
		return skipMutation("this run has no sandbox to mutate in"), nil, nil
	}
	tools, err := deps.Mutator.MutationTools(ctx, deps.ToolsImage)
	var unavailable *sandbox.ToolsUnavailableError
	switch {
	case errors.As(err, &unavailable):
		return skipMutation(unavailable.Reason), nil, nil
	case err != nil:
		return contract.Mutation{}, nil, fmt.Errorf("mutation check: %w", err)
	}
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	deadline := now().Add(deps.Config.TimeoutOrDefault())
	g := goRun{deps: deps, tools: tools, now: now, deadline: deadline}
	listed, why, err := g.list(ctx)
	if err != nil || why != "" {
		return skipMutation(why), nil, err
	}
	kept := OnChangedLines(listed, targets.Lines)
	if len(kept) == 0 {
		s := skipMutation("the tools made no mutant on the changed lines")
		s.SkippedLanguages = targets.Skipped
		return s, nil, nil
	}
	limit := deps.Config.MaxMutantsOrDefault()
	notRun := max(len(kept)-limit, 0)
	kept = kept[:min(len(kept), limit)]
	var ran []Mutant
	stop := ""
	for _, m := range kept {
		if !now().Before(deadline) {
			stop = "timeout"
			break
		}
		got, err := g.one(ctx, m)
		if err != nil {
			return contract.Mutation{}, nil, err
		}
		ran = append(ran, got)
	}
	notRun += len(kept) - len(ran)
	summary := Summarise(ran, notRun, targets.Skipped)
	if stop != "" {
		summary.Partial, summary.StopReason = true, stop
	}
	item, err := recordMutants(ctx, deps.Evidence, ran, tests)
	if err != nil {
		return contract.Mutation{}, nil, err
	}
	var findings []contract.Finding
	for _, m := range ran {
		if m.Status == MutantSurvived {
			findings = append(findings, SurvivorFinding(m, "go", criteria, item))
		}
	}
	return summary, findings, nil
}

func skipMutation(reason string) contract.Mutation {
	return contract.Mutation{SkippedReason: reason}
}

// mutationTests are the selected tests mapped to at least one criterion,
// or every selected test when the mapping failed, with the criteria they
// cover, in order.
func mutationTests(deps MutationDeps) ([]Selected, []string) {
	var tests []Selected
	var criteria []string
	for _, s := range deps.Selected {
		ids := deps.Mapping.Criteria[s.ID()]
		if !deps.MappingFailed && len(ids) == 0 {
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

// goRun runs gremlins in the mutation container.
type goRun struct {
	deps     MutationDeps
	tools    sandbox.MutationTools
	now      func() time.Time
	deadline time.Time
}

// list lists every mutant with a dry run, which also runs the tests once
// for coverage: a failing suite stops it, and the check skips.
func (g goRun) list(ctx context.Context) ([]Mutant, string, error) {
	script := sandbox.GremlinsPath + " unleash --dry-run -o " + sandbox.MutationDir + "/list.json . > " +
		sandbox.MutationDir + "/list.log 2>&1\necho \"" + exitMarker + "$?\"\ncat " + sandbox.MutationDir +
		"/list.json 2>/dev/null || tail -n 20 " + sandbox.MutationDir + "/list.log\n"
	run, err := g.deps.Mutator.Mutate(ctx, g.tools, script, max(time.Until(g.deadline), time.Second))
	if err != nil {
		return nil, "", fmt.Errorf("mutation check: list the mutants: %w", err)
	}
	if run.TimedOut {
		return nil, "the time limit ran out while gremlins listed the mutants", nil
	}
	exit, report := splitExit(run.Output)
	if exit != 0 {
		return nil, "the tests fail on the unmutated tree, or gremlins could not list the mutants: " +
			g.deps.Evidence.Redact(lastLines(report, 3)), nil
	}
	listed, err := ParseGremlins(report)
	if err != nil {
		return nil, "could not read gremlins' list of mutants: " + err.Error(), nil
	}
	return listed, "", nil
}

// one runs a single mutant. A report that cannot be read leaves the
// mutant not run, never killed.
func (g goRun) one(ctx context.Context, m Mutant) (Mutant, error) {
	if !gremlinsID.MatchString(m.ID) {
		return m, nil
	}
	script := sandbox.GremlinsPath + " unleash --mutant '" + m.ID + "' -o " + sandbox.MutationDir + "/one.json . > " +
		sandbox.MutationDir + "/one.log 2>&1\necho \"" + exitMarker + "$?\"\ncat " + sandbox.MutationDir + "/one.json 2>/dev/null\n" +
		"rm -f " + sandbox.MutationDir + "/one.json\n"
	run, err := g.deps.Mutator.Mutate(ctx, g.tools, script, max(time.Until(g.deadline), time.Second))
	if err != nil {
		return m, fmt.Errorf("mutation check: run %s: %w", m.ID, err)
	}
	if run.TimedOut {
		return m, nil
	}
	_, report := splitExit(run.Output)
	got, err := ParseGremlins(report)
	if err != nil || len(got) != 1 || got[0].ID != m.ID {
		return m, nil
	}
	m.Status, m.Original, m.Mutated = got[0].Status, got[0].Original, got[0].Mutated
	return m, nil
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
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column,omitempty"`
	Operator string `json:"operator"`
	Status   string `json:"status"`
	Original string `json:"original,omitempty"`
	Mutated  string `json:"mutated,omitempty"`
}

// recordMutants keeps every mutant that ran, and the tests that ran them,
// as the test result item the findings cite. Over the size cap it is left
// out, and the findings are not confirmed.
func recordMutants(ctx context.Context, w *capture.Writer, ran []Mutant, tests []Selected) (contract.EvidenceItem, error) {
	doc := struct {
		Tool    string           `json:"tool"`
		Tests   []string         `json:"tests"`
		Mutants []recordedMutant `json:"mutants"`
	}{Tool: "gremlins " + sandbox.GremlinsVersion, Tests: []string{}, Mutants: []recordedMutant{}}
	for _, s := range tests {
		doc.Tests = append(doc.Tests, s.ID())
	}
	for _, m := range ran {
		status := string(m.Status)
		if status == "" {
			status = "not_run"
		}
		doc.Mutants = append(doc.Mutants, recordedMutant{
			ID: m.ID, Path: m.Path, Line: m.Line, Column: m.Column, Operator: m.Operator,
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
	if err != nil && !errors.Is(err, capture.ErrDropped) {
		return contract.EvidenceItem{}, fmt.Errorf("mutation check: record the mutants: %w", err)
	}
	return item, nil
}
