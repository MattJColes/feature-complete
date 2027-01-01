package testaudit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// Tester runs tests.command in a sandbox. *sandbox.Sandbox is one.
type Tester interface {
	Test(ctx context.Context, extra []string, timeout time.Duration) (sandbox.TestRun, error)
}

// StageDeps is what the test audit needs.
type StageDeps struct {
	Tests contract.TestsConfig
	// Files and Diff are the change, from the run request. Both are
	// untrusted.
	Files []contract.ChangedFile
	Diff  string
	// HeadDir and BaseDir are the checkouts. Without BaseDir there is no
	// revert check and no forward check.
	HeadDir, BaseDir string
	// WorkDir is where the revert and forward trees are built.
	WorkDir string
	// Head runs the tests on the head build.
	Head Tester
	// BootTree builds the revert or forward tree in a build-only sandbox. A
	// *sandbox.BootError means the tree does not build.
	BootTree func(ctx context.Context, dir string) (Tester, func(context.Context) error, error)
	Evidence *capture.Writer
	// Model, ModelName and Criteria map the new tests to the criteria.
	Model     model.Client
	ModelName string
	Criteria  []contract.Criterion
	// Risk is lgtmaybe's rating of the change, from the run request.
	Risk *contract.Risk
	// MutationTools is the pinned tools image, and Mutator runs the
	// mutation container. Without either the mutation check skips.
	MutationTools string
	Mutator       Mutator
	// DeferMutants leaves running the mutants to the caller: the result
	// carries the plan, and tests.mutation is filled in once they ran.
	DeferMutants bool
}

// Result is what the test audit found.
type Result struct {
	Tests    contract.Tests
	Findings []contract.Finding
	Mapping  Mapping
	Usage    model.Usage
	// Spend is Usage priced for the model that mapped the tests.
	Spend runtime.Usage
	// MutationPlan is the mutants left to run, when DeferMutants asked
	// for them.
	MutationPlan *MutationPlan `json:",omitempty"`
}

// Audit is the test audit: the suite on the head build, the revert check on
// base source with the head's new tests, the forward check on head source
// with the base's versions of edited and deleted tests, and the model's
// mapping of tests to criteria. A failing suite, a test that passes without
// the change, an edited or deleted test that the forward check explains and
// a weak test are findings; the audit itself fails only when a sandbox or
// the model does.
func Audit(ctx context.Context, deps StageDeps) (Result, error) {
	if err := pruneWorkFolders(deps.WorkDir); err != nil {
		return Result{}, err
	}
	timeout := deps.Tests.Timeout.Value()
	if timeout <= 0 {
		timeout = contract.DefaultTestsTimeout
	}
	headRun, err := deps.Head.Test(ctx, nil, timeout)
	if err != nil {
		return Result{}, fmt.Errorf("test audit: %w", err)
	}
	head, err := record(ctx, deps.Evidence, "suite", "the test suite on the head build", headRun)
	if err != nil {
		return Result{}, err
	}
	tests, findings := Suite(deps.HeadDir, deps.Tests.Command, head)

	changed := ChangedTests(deps.Files, deps.Diff)
	news, newsErr := FindNewTests(deps.HeadDir, changed)
	selected := locateSelected(deps.HeadDir, Resolve(news, head.Report))
	check, revertFindings, err := revertCheck(ctx, deps, changed, selected, newsErr, timeout)
	if err != nil {
		return Result{}, err
	}
	tests.RevertCheck = &check

	mapDeps := MapDeps{
		Model: deps.Model, ModelName: deps.ModelName, Criteria: deps.Criteria, HeadDir: deps.HeadDir, Evidence: deps.Evidence,
	}
	fwd, edited, deleted, fwdItem, err := forwardCheck(ctx, deps, head, timeout)
	if err != nil {
		return Result{}, err
	}
	var usage model.Usage
	asked, explained := map[string][]string{}, true
	if len(edited) > 0 {
		var explainUsage model.Usage
		asked, explainUsage, err = Explain(ctx, mapDeps, deps.BaseDir, edited)
		usage = usage.Add(explainUsage)
		switch {
		case errors.Is(err, model.ErrSchema):
			// The edits stay findings; each says the criteria were not
			// checked.
			explained = false
		case err != nil:
			return Result{Usage: usage, Spend: budget.Cost(deps.ModelName, usage)}, err
		}
	}
	if fwd.Ran || fwd.SkippedReason != noForwardTargets {
		tests.ForwardCheck = &fwd
	}
	findings = append(findings, withoutExplained(check, revertFindings, edited)...)
	findings = append(findings, ForwardFindings(&fwd, edited, asked, explained, deleted, fwdItem, head.Item)...)

	refs := Refs(news, selected)
	mapping, weak, mapUsage, err := Map(ctx, mapDeps, refs)
	usage = usage.Add(mapUsage)
	spend := budget.Cost(deps.ModelName, usage)
	mappingFailed := errors.Is(err, model.ErrSchema)
	switch {
	case errors.Is(err, model.ErrSchema):
		// A reply that never fits loses only the mapping. The finding says
		// so, because an empty untested list would read as full coverage.
		findings = append(findings, contract.Finding{
			Severity: contract.SeverityInfo,
			// Map only calls the model for non-empty refs. Anchor the
			// batch failure to the first test submitted for mapping.
			Path: refs[0].File, Line: max(refs[0].Line, 1),
			Title: "The new tests were not mapped to the criteria",
			Body: "The model's answer did not fit its schema, so this result does not say which " +
				"criteria the new tests cover. The suite and the revert check above still ran. " + err.Error(),
			Category: "tests",
			Source:   string(contract.StageTestAudit),
			Rule:     "mapping-failed",
		})
	case err != nil:
		return Result{Usage: usage, Spend: spend}, err
	default:
		tests.UntestedCriteria = mapping.Untested
		findings = append(findings, weak...)
	}
	md := MutationDeps{
		Config: deps.Tests.Mutation, Risk: deps.Risk, ToolsImage: deps.MutationTools, Mutator: deps.Mutator,
		Files: deps.Files, Diff: deps.Diff, Evidence: deps.Evidence,
		Selected: selected, Mapping: mapping, MappingFailed: mappingFailed,
	}
	var plan *MutationPlan
	var mutated contract.Mutation
	var mutantFindings []contract.Finding
	if deps.DeferMutants {
		plan, mutated, err = PlanMutation(ctx, md)
	} else {
		mutated, mutantFindings, err = MutationCheck(ctx, md)
	}
	if err != nil {
		return Result{Usage: usage, Spend: spend}, err
	}
	if plan == nil {
		mutated.SkippedReason = deps.Evidence.Redact(mutated.SkippedReason)
		tests.Mutation = &mutated
	}
	findings = append(findings, mutantFindings...)
	// Suite and Revert know only the pattern rules. What they quote from the
	// test output, such as a failing test's name, leaves redacted with the
	// run's known secrets too.
	for i := range findings {
		findings[i].ID = fmt.Sprintf("f-%d", i+1)
		findings[i].Title = deps.Evidence.Redact(findings[i].Title)
		findings[i].Body = deps.Evidence.Redact(findings[i].Body)
	}
	check.SkippedReason = deps.Evidence.Redact(check.SkippedReason)
	for i, id := range check.PassWithoutChange {
		check.PassWithoutChange[i] = deps.Evidence.Redact(id)
	}
	fwd.SkippedReason = deps.Evidence.Redact(fwd.SkippedReason)
	for _, ids := range [][]string{fwd.EditedToPass, fwd.ChangedAsDescribed, fwd.DeletedFailing} {
		for i, id := range ids {
			ids[i] = deps.Evidence.Redact(id)
		}
	}
	return Result{Tests: tests, Findings: findings, Mapping: mapping, Usage: usage, Spend: spend, MutationPlan: plan}, nil
}

// revertCheck builds the revert tree, boots it build-only and runs the new
// tests there. Every reason not to run is a skip with that reason; only a
// sandbox that is not there at all is an error.
// pruneWorkFolders removes tree folders a crashed or killed audit left
// under the work folder, so repeated resumes do not keep full checkouts.
func pruneWorkFolders(dir string) error {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("test audit: read the work folder: %w", err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "revert-") || strings.HasPrefix(name, "forward-") {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				return fmt.Errorf("test audit: remove the old check folder %s: %w", name, err)
			}
		}
	}
	return nil
}

func revertCheck(ctx context.Context, deps StageDeps, changed []TestFile, selected []Selected, newsErr error, timeout time.Duration) (contract.RevertCheck, []contract.Finding, error) {
	switch {
	case newsErr != nil:
		return SkipRevert("could not read the new tests: " + newsErr.Error()), nil, nil
	case deps.Tests.RevertCheck != nil && !*deps.Tests.RevertCheck:
		return SkipRevert("tests.revert_check is off"), nil, nil
	case deps.BaseDir == "":
		return SkipRevert("no base checkout"), nil, nil
	case len(selected) == 0:
		check, findings := Revert(nil, Run{})
		return check, findings, nil
	}
	paths := make([]string, 0, len(changed))
	for _, f := range changed {
		paths = append(paths, f.Path)
	}
	// The tree is built in a fresh folder under the work folder, so a
	// resumed run auditing with the same work folder does not meet the
	// folder the last run left. The check removes it when it ends.
	if err := os.MkdirAll(deps.WorkDir, 0o750); err != nil {
		return contract.RevertCheck{}, nil, fmt.Errorf("test audit: prepare the revert work folder: %w", err)
	}
	work, err := os.MkdirTemp(deps.WorkDir, "revert-")
	if err != nil {
		return contract.RevertCheck{}, nil, fmt.Errorf("test audit: prepare the revert work folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	dir := filepath.Join(work, "tree")
	if err := RevertTree(deps.BaseDir, deps.HeadDir, dir, paths); err != nil {
		return SkipRevert("could not build the revert tree: " + err.Error()), nil, nil
	}
	tester, closeFn, err := deps.BootTree(ctx, dir)
	var bootErr *sandbox.BootError
	switch {
	case errors.As(err, &bootErr):
		return SkipRevert("the tree without the change does not build: " + bootErr.Error()), nil, nil
	case err != nil:
		return contract.RevertCheck{}, nil, fmt.Errorf("test audit: boot the revert tree: %w", err)
	}
	run, testErr := tester.Test(ctx, selectArgs(selected), timeout)
	if err := closeFn(context.WithoutCancel(ctx)); err != nil {
		return contract.RevertCheck{}, nil, fmt.Errorf("test audit: close the revert sandbox: %w", err)
	}
	if testErr != nil {
		return contract.RevertCheck{}, nil, fmt.Errorf("test audit: revert check: %w", testErr)
	}
	recorded, err := record(ctx, deps.Evidence, "revert-check", "the new tests without the change", run)
	if err != nil {
		return contract.RevertCheck{}, nil, err
	}
	check, findings := Revert(selected, recorded)
	return check, findings, nil
}

// withoutExplained drops the revert check's finding for each test the
// forward check explains. Such a test was edited, and its base version fails
// on the change, so the forward check's finding is the diagnosis: the
// reviewer gets one finding, not two. Revert raises one finding per entry
// of PassWithoutChange, in the same order.
func withoutExplained(check contract.RevertCheck, findings []contract.Finding, edited []ForwardTest) []contract.Finding {
	if len(edited) == 0 || len(findings) != len(check.PassWithoutChange) {
		return findings
	}
	explained := map[string]bool{}
	for _, e := range edited {
		explained[e.ID()] = true
	}
	var out []contract.Finding
	for i, f := range findings {
		if !explained[check.PassWithoutChange[i]] {
			out = append(out, f)
		}
	}
	return out
}

// forwardCheck builds the forward tree, boots it build-only and runs the
// base versions of the edited and deleted tests there. As in revertCheck,
// every reason not to run is a skip with that reason; only a sandbox that
// is not there at all is an error.
func forwardCheck(ctx context.Context, deps StageDeps, head Run, timeout time.Duration) (contract.ForwardCheck, []ForwardTest, []ForwardTest, contract.EvidenceItem, error) {
	none := contract.EvidenceItem{}
	if deps.BaseDir == "" {
		return SkipForward("no base checkout"), nil, nil, none, nil
	}
	targets, err := FindForwardTargets(deps.BaseDir, deps.HeadDir, deps.Files)
	if err != nil {
		return SkipForward("could not read the changed tests: " + err.Error()), nil, nil, none, nil
	}
	if len(targets) == 0 {
		check, _, _ := Forward(nil, head.Report, Run{})
		return check, nil, nil, none, nil
	}
	// As in revertCheck: a fresh folder under the work folder, removed
	// when the check ends.
	if err := os.MkdirAll(deps.WorkDir, 0o750); err != nil {
		return contract.ForwardCheck{}, nil, nil, none, fmt.Errorf("test audit: prepare the forward work folder: %w", err)
	}
	work, err := os.MkdirTemp(deps.WorkDir, "forward-")
	if err != nil {
		return contract.ForwardCheck{}, nil, nil, none, fmt.Errorf("test audit: prepare the forward work folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	dir := filepath.Join(work, "tree")
	if err := ForwardTree(deps.BaseDir, deps.HeadDir, dir, forwardFiles(targets)); err != nil {
		return SkipForward("could not build the forward tree: " + err.Error()), nil, nil, none, nil
	}
	tester, closeFn, err := deps.BootTree(ctx, dir)
	var bootErr *sandbox.BootError
	switch {
	case errors.As(err, &bootErr):
		return SkipForward("the tree with the base tests does not build: " + bootErr.Error()), nil, nil, none, nil
	case err != nil:
		return contract.ForwardCheck{}, nil, nil, none, fmt.Errorf("test audit: boot the forward tree: %w", err)
	}
	run, testErr := tester.Test(ctx, forwardArgs(targets), timeout)
	if err := closeFn(context.WithoutCancel(ctx)); err != nil {
		return contract.ForwardCheck{}, nil, nil, none, fmt.Errorf("test audit: close the forward sandbox: %w", err)
	}
	if testErr != nil {
		return contract.ForwardCheck{}, nil, nil, none, fmt.Errorf("test audit: forward check: %w", testErr)
	}
	recorded, err := record(ctx, deps.Evidence, "forward-check", "the base versions of the changed tests on the change", run)
	if err != nil {
		return contract.ForwardCheck{}, nil, nil, none, err
	}
	check, edited, deleted := Forward(targets, head.Report, recorded)
	locateForward(deps.HeadDir, deps.BaseDir, edited, deleted)
	return check, edited, deleted, recorded.Item, nil
}

// selectArgs narrows the revert run to the new tests: a -run pattern for Go,
// else the test files. Go names are identifiers; a path is prefixed with ./
// so the runner never reads it as a flag.
func selectArgs(selected []Selected) []string {
	goTests := !slices.ContainsFunc(selected, func(s Selected) bool { return s.Case.Package == "" })
	var names []string
	for _, s := range selected {
		v := "./" + s.File
		if goTests {
			v = s.Case.Name
		}
		if !slices.Contains(names, v) {
			names = append(names, v)
		}
	}
	if goTests {
		return []string{"-run", "^(" + strings.Join(names, "|") + ")$"}
	}
	return names
}

// record keeps a test run as evidence: its whole output as a transcript,
// and the report on its own when there is one. The run's item is the
// report, or the transcript without one. A file over its size cap is left
// out, and the writer lists it as dropped: the run's item is then the other
// file, or none. Any other error fails the audit.
func record(ctx context.Context, w *capture.Writer, name, what string, tr sandbox.TestRun) (Run, error) {
	exit := tr.Exit
	if tr.TimedOut {
		exit = -1
	}
	run := Run{Exit: exit, Report: ParseReport(tr.Output)}
	status := fmt.Sprintf("exit %d", exit)
	if tr.TimedOut {
		status = "stopped at the timeout"
	}
	meta := capture.Meta{
		Kind: contract.EvidenceLog, Subkind: "transcript", MediaType: "text/plain",
		Stage: contract.StageTestAudit, Source: capture.SourceTool, Tool: "tests",
		Alt: fmt.Sprintf("Output of %s: %s", what, status),
	}
	item, err := w.Write(ctx, "test_audit/"+name+".log", tr.Output, meta)
	if err != nil && !errors.Is(err, capture.ErrDropped) {
		return Run{}, fmt.Errorf("test audit: record %s: %w", what, err)
	}
	run.Item = item
	if run.Report.Format == "" {
		return run, nil
	}
	ext, mediaType := ".ndjson", "application/x-ndjson"
	if run.Report.Format == FormatJUnit {
		ext, mediaType = ".xml", "application/xml"
	}
	meta.Kind, meta.Subkind, meta.MediaType = contract.EvidenceTestResult, run.Report.Format, mediaType
	meta.Alt = fmt.Sprintf("Test report of %s: %d cases, %s", what, len(run.Report.Cases), status)
	report, err := w.Write(ctx, "test_audit/"+name+ext, run.Report.Raw, meta)
	switch {
	case err == nil:
		run.Item = report
	case !errors.Is(err, capture.ErrDropped):
		return Run{}, fmt.Errorf("test audit: record %s: %w", what, err)
	}
	return run, nil
}
