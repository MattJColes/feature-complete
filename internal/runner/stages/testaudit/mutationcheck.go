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

// MutationPlan is a mutation check ready to run: the mutants on the
// changed lines within the cap, in order. A run records it, then runs the
// mutants in batches, each its own step, and finishes with FinishMutation.
type MutationPlan struct {
	Tools    sandbox.MutationTools `json:"tools"`
	Language string                `json:"language"`
	Mutants  []Mutant              `json:"mutants"`
	// NotRun counts the mutants over the cap.
	NotRun  int      `json:"not_run"`
	Skipped []string `json:"skipped,omitzero"`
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
		got, err := RunMutants(ctx, deps.Mutator, plan.Tools, []Mutant{m}, deadline.Sub(now()))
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
		return nil, skipMutation("no test covers the change: no new or changed test is mapped to a criterion"), nil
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
	listed, why, err := listGremlins(ctx, deps.Mutator, tools, timeout, deps.Evidence)
	if err != nil || why != "" {
		return nil, skipMutation(why), err
	}
	kept := OnChangedLines(listed, targets.Lines)
	if len(kept) == 0 {
		s := skipMutation("the tools made no mutant on the changed lines")
		s.SkippedLanguages = targets.Skipped
		return nil, s, nil
	}
	limit := deps.Config.MaxMutantsOrDefault()
	plan := &MutationPlan{
		Tools: tools, Language: "go", Mutants: kept[:min(len(kept), limit)], NotRun: max(len(kept)-limit, 0),
		Skipped: targets.Skipped, Criteria: criteria, Timeout: timeout,
	}
	for _, s := range tests {
		plan.Tests = append(plan.Tests, s.ID())
	}
	return plan, contract.Mutation{}, nil
}

// RunMutants runs each mutant against the selected tests within timeout.
// A mutant the time ran out on, or whose report cannot be read, stays not
// run; it is never counted as killed.
func RunMutants(ctx context.Context, m Mutator, tools sandbox.MutationTools, mutants []Mutant, timeout time.Duration) ([]Mutant, error) {
	deadline := time.Now().Add(timeout)
	out := make([]Mutant, 0, len(mutants))
	for _, mu := range mutants {
		got, err := runGremlins(ctx, m, tools, mu, max(time.Until(deadline), time.Second))
		if err != nil {
			return nil, err
		}
		out = append(out, got)
	}
	return out, nil
}

// FinishMutation records the mutants that ran as the test result item and
// turns them into the result and a finding for each survivor. stop is why
// the check ended early, or "".
func FinishMutation(ctx context.Context, w *capture.Writer, plan MutationPlan, ran []Mutant, stop string) (contract.Mutation, []contract.Finding, error) {
	notRun := plan.NotRun + len(plan.Mutants) - len(ran)
	summary := Summarise(ran, notRun, plan.Skipped)
	if stop != "" {
		summary.Partial, summary.StopReason = true, stop
	}
	item, err := recordMutants(ctx, w, ran, plan.Tests)
	if err != nil {
		return contract.Mutation{}, nil, err
	}
	var findings []contract.Finding
	for _, m := range ran {
		if m.Status == MutantSurvived {
			findings = append(findings, SurvivorFinding(m, plan.Language, plan.Criteria, item))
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
func recordMutants(ctx context.Context, w *capture.Writer, ran []Mutant, tests []string) (contract.EvidenceItem, error) {
	doc := struct {
		Tool    string           `json:"tool"`
		Tests   []string         `json:"tests"`
		Mutants []recordedMutant `json:"mutants"`
	}{Tool: "gremlins " + sandbox.GremlinsVersion, Tests: append([]string{}, tests...), Mutants: []recordedMutant{}}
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
