package live

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// Sweep visits the routes the diff and the criteria name. When there is a
// base checkout, it checks each 5xx against base, so one base already gives
// cannot fail the gate, and compares each page with base. It asks the
// triage model whether each visual change is one a criterion explains. The
// base build boots at most once, and only when a check needs it. A base
// that does not boot, or cannot show a page, skips the checks it was for
// with a base_photos_missing warning; the head sweep's findings stand.
func (s *session) Sweep(ctx context.Context, criteria []contract.Criterion) (_ run.SweepOutcome, err error) {
	req := s.st.o.Request
	diff, err := readWorkspace(req.Workspace.Dir, req.Change.DiffPath)
	if err != nil {
		return run.SweepOutcome{}, fmt.Errorf("live: sweep: %w", err)
	}
	// The calls the app made while it booted and its users logged in.
	if _, err := s.out.flush(ctx, "boot", contract.StageBoot, "", 0); err != nil {
		return run.SweepOutcome{}, err
	}
	if err := s.out.begin(ctx, "sweep"); err != nil {
		return run.SweepOutcome{}, err
	}
	defer func() {
		if _, ferr := s.out.flush(context.WithoutCancel(ctx), "sweep", contract.StageSweep, "", 0); ferr != nil && err == nil {
			err = ferr
		}
	}()
	security := req.Manifest.Security
	if security == nil {
		security = &contract.SecurityConfig{Level: "baseline"}
	}
	out, err := sweep.Run(ctx, sweep.Deps{
		Security: security,
		Browser:  s.br, State: s.states[s.firstUI], Client: s.client, LogStart: s.sb.LogStart, Logs: s.sb.Logs,
		Evidence: s.st.o.Evidence, BaseURL: s.base, Lock: s.lock, Viewports: s.st.viewports(),
	}, sweep.Routes(diff, criteria))
	if err != nil {
		return run.SweepOutcome{}, fmt.Errorf("live: %w", err)
	}
	base := sweep.NewSharedBase(s.bootBase)
	defer func() {
		if cerr := base.Close(context.WithoutCancel(ctx)); cerr != nil && err == nil {
			err = fmt.Errorf("live: close base: %w", cerr)
		}
	}()
	if req.Workspace.BaseDir != "" {
		if err := sweep.PreExisting(ctx, base.Boot, &out); err != nil {
			return run.SweepOutcome{}, fmt.Errorf("live: %w", err)
		}
	}
	vis, err := s.visual(ctx, out.Shots, base.Boot)
	if err != nil {
		return run.SweepOutcome{}, err
	}
	changes := vis.Changes
	findings := out.Findings
	var spend runtime.Usage
	if len(changes) > 0 {
		judged, usage, err := sweep.Judge(ctx, sweep.JudgeDeps{
			Model: s.st.o.Model, ModelName: s.st.o.Request.Model.Triage(), Criteria: criteria, Evidence: s.st.o.Evidence,
		}, changes)
		spend = budget.Cost(s.st.o.Request.Model.Triage(), usage)
		if err != nil {
			return run.SweepOutcome{Usage: spend}, fmt.Errorf("live: %w", err)
		}
		findings = append(findings, judged...)
		sweep.Renumber(findings)
	}
	counts := out.Counts
	counts.VisualChanges = vis.Count()
	return run.SweepOutcome{Sweep: &counts, Findings: findings, Usage: spend, Warnings: slices.Concat(out.Warnings, vis.Warnings)}, nil
}

// visual compares the head photos with base. With no base checkout there
// is nothing to compare.
func (s *session) visual(ctx context.Context, shots []sweep.Shot, boot func(context.Context) (sweep.BaseSession, error)) (sweep.VisualOutcome, error) {
	req := s.st.o.Request
	if len(shots) == 0 {
		return sweep.VisualOutcome{}, nil
	}
	if req.Workspace.BaseDir == "" {
		return sweep.VisualOutcome{
			Skipped: len(shots),
			Warnings: []contract.Warning{{
				Code: sweep.WarnBasePhotosMissing, Message: "Skipped visual comparison because there is no base checkout.",
			}},
		}, nil
	}
	repo := "local"
	if req.Forge != nil {
		repo = req.Forge.Host + "/" + req.Forge.Repo
	}
	cache, err := sweep.NewPhotoCache(filepath.Join(s.st.dir(req.Workspace.StateDir), "photos"), repo)
	if err != nil {
		return sweep.VisualOutcome{}, fmt.Errorf("live: %w", err)
	}
	hash, err := s.st.manifestHash()
	if err != nil {
		return sweep.VisualOutcome{}, err
	}
	out, err := sweep.Visual(ctx, sweep.VisualDeps{
		Cache: cache, BaseCommit: req.Base.SHA, ManifestHash: hash, Evidence: s.st.o.Evidence,
		Boot: boot,
	}, shots)
	if err != nil {
		return sweep.VisualOutcome{}, fmt.Errorf("live: %w", err)
	}
	return out, nil
}

// bootBase starts the base build with its own browser, logged in as the
// role the head sweep used.
func (s *session) bootBase(ctx context.Context) (sweep.BaseSession, error) {
	sb, err := s.st.boot(ctx, s.st.dir(s.st.o.Request.Workspace.BaseDir), false)
	if err != nil {
		return sweep.BaseSession{}, fmt.Errorf("boot base: %w", err)
	}
	fail := func(err error) (sweep.BaseSession, error) {
		return sweep.BaseSession{}, errors.Join(err, s.st.closeSandbox(context.WithoutCancel(ctx), sb))
	}
	br, err := startBrowser(ctx, sb, s.lock, s.driver, s.st.o.Log, false)
	if err != nil {
		return fail(fmt.Errorf("base: %w", err))
	}
	base := &session{st: s.st, sb: sb, lock: s.lock, br: br, base: s.base, states: map[string]*playwright.StorageState{}}
	if err := base.login(ctx, sb, br); err != nil {
		_ = br.Close()
		return fail(fmt.Errorf("base: %w", err))
	}
	client := appClient(sb)
	return sweep.BaseSession{Browser: br, State: base.states[s.firstUI], Client: client, BaseURL: s.base, Close: base.Close}, nil
}

// Attempt runs one attempt of c as the body of its child workflow: in the
// browser for a ui criterion, else with the HTTP and shell tools. The
// gateway marks the attempt's start, so its fake pairs answer in order
// from the first, and the outside calls the attempt made become one of its
// network items.
func (s *session) Attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, attempt int, epoch string,
	limit budget.Limit,
) (agent.AttemptResult, error) {
	if epoch != s.Epoch() {
		return agent.AttemptResult{Attempt: attempt, Stale: true}, nil
	}
	dir := fmt.Sprintf("%s/a%d", c.ID, attempt)
	if synth := s.st.synth; synth != nil {
		synth.setCriterion(c)
		defer synth.setCriterion(contract.Criterion{})
	}
	if err := s.prepareAttempt(ctx, dir); err != nil {
		return agent.AttemptResult{}, err
	}
	if err := s.out.begin(ctx, dir); err != nil {
		return agent.AttemptResult{}, err
	}
	res, err := s.attempt(ctx, rt, c, attempt, epoch, limit)
	// Flush on every path: a failed attempt's calls stay that attempt's
	// evidence, not the next one's, and the run does not end without them.
	item, ferr := s.out.flush(context.WithoutCancel(ctx), dir, contract.StageExercise, c.ID, attempt)
	err = errors.Join(err, ferr)
	if err != nil {
		return agent.AttemptResult{}, err
	}
	if res.Stale || res.Outcome == nil {
		return res, nil
	}
	if item != nil {
		res.Outcome.Items = append(res.Outcome.Items, *item)
	}
	return res, nil
}

func (s *session) attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, attempt int, epoch string,
	limit budget.Limit,
) (agent.AttemptResult, error) {
	req := s.st.o.Request
	featureMap := ""
	if req.FeatureMapPath != "" {
		fm, err := readWorkspace(req.Workspace.Dir, req.FeatureMapPath)
		if err != nil {
			return agent.AttemptResult{}, fmt.Errorf("live: %w", err)
		}
		featureMap = fm
	}
	env := &tools.Env{
		Criterion: c, Attempt: attempt, BaseURL: s.base, Lock: s.lock, Evidence: s.st.o.Evidence,
		Client: s.client, Headers: s.cookieHeader(c.Role), Shell: s.sb, Services: s.services(),
	}
	set := []tools.Tool{tools.HTTP{}, tools.Check{}}
	if req.Manifest.CLIOnly() {
		set = []tools.Tool{tools.Check{}}
	}
	if len(env.Services) > 0 {
		set = append(set, tools.Shell{})
	}
	if c.Surface == contract.SurfaceUI {
		set = append(set, tools.Browser{})
	}
	cfg := agent.Config{
		Runtime: rt, Model: s.st.o.Model, ModelName: s.st.mainModel(), Tools: tools.Set(set...), MaxTurns: s.st.maxTurns(),
		Limit: limit,
	}
	if c.Surface != contract.SurfaceUI {
		res, err := agent.Attempt(ctx, cfg, env, featureMap, epoch)
		if err != nil {
			return agent.AttemptResult{}, fmt.Errorf("live: %w", err)
		}
		return res, nil
	}
	res, err := agent.UIAttempt(ctx, cfg, env, featureMap, epoch, agent.UI{
		Browser: s.br, State: s.states[c.Role], Viewport: s.st.viewports()[0], FFmpeg: s.st.o.FFmpeg,
		Scratch: filepath.Join(s.st.o.Scratch, c.ID, fmt.Sprintf("a%d", attempt)),
	})
	if err != nil {
		return agent.AttemptResult{}, fmt.Errorf("live: %w", err)
	}
	return res, nil
}

// services are the containers the shell tool may run commands in: the
// manifest's cli container, when the cli surface is on.
func (s *session) services() []string {
	m := s.st.o.Request.Manifest
	if m.CLIOnly() {
		return []string{s.sb.AppService()}
	}
	if m.Surfaces == nil || m.Surfaces.CLI == nil || !m.Surfaces.CLI.Enabled || m.Surfaces.CLI.Container == "" {
		return nil
	}
	return []string{m.Surfaces.CLI.Container}
}

// Tests runs the test audit: the suite on the head build, the revert check
// in a build-only sandbox of the revert tree, and the test mapping. With no
// tests.command there is nothing to run.
func (s *session) Tests(ctx context.Context, criteria []contract.Criterion) (out testaudit.Result, err error) {
	req := s.st.o.Request
	if req.Manifest.Tests == nil || req.Manifest.Tests.Command == "" {
		return testaudit.Result{}, run.ErrNoTests
	}
	diff, err := readWorkspace(req.Workspace.Dir, req.Change.DiffPath)
	if err != nil {
		return testaudit.Result{}, fmt.Errorf("live: test audit: %w", err)
	}
	if err := s.out.begin(ctx, "test_audit"); err != nil {
		return testaudit.Result{}, err
	}
	// Flush on every path: a failed audit's calls stay its own evidence, and
	// the run does not end without them.
	defer func() {
		_, ferr := s.out.flush(context.WithoutCancel(ctx), "test_audit", contract.StageTestAudit, "", 0)
		err = errors.Join(err, ferr)
	}()
	out, err = testaudit.Audit(ctx, testaudit.StageDeps{
		Tests: *req.Manifest.Tests, Files: req.Change.Files, Diff: diff,
		HeadDir: s.st.dir(req.Workspace.HeadDir), BaseDir: s.st.dir(req.Workspace.BaseDir),
		WorkDir: filepath.Join(s.st.o.Scratch, "test_audit"), Head: s.sb,
		BootTree: func(ctx context.Context, dir string) (testaudit.Tester, func(context.Context) error, error) {
			sb, err := s.st.boot(ctx, dir, true)
			if err != nil {
				return nil, nil, err
			}
			return sb, func(ctx context.Context) error { return s.st.closeSandbox(ctx, sb) }, nil
		},
		Evidence: s.st.o.Evidence, Model: s.st.o.Model, ModelName: s.st.mainModel(), Criteria: criteria,
		Risk: req.Risk, MutationTools: buildinfo.MutationToolsImage, Mutator: s.sb, DeferMutants: true,
	})
	if err != nil {
		return out, fmt.Errorf("live: %w", err)
	}
	return out, nil
}

// Mutants runs a batch of the mutation plan in the head sandbox.
func (s *session) Mutants(ctx context.Context, plan testaudit.MutationPlan, batch []testaudit.Mutant, timeout time.Duration) ([]testaudit.Mutant, error) {
	// A resumed run replays the plan on a new sandbox, perhaps on a new
	// machine, so the tools are prepared here too; the sandbox does it once.
	tools, err := s.sb.MutationTools(ctx, plan.Tools.Ref)
	if err != nil {
		return nil, fmt.Errorf("live: %w", err)
	}
	out, err := testaudit.RunMutants(ctx, s.sb, tools, plan, batch, timeout)
	if err != nil {
		return nil, fmt.Errorf("live: %w", err)
	}
	return out, nil
}

// FinishMutation records the mutants that ran as evidence and returns the
// mutation result and findings.
func (s *session) FinishMutation(ctx context.Context, plan testaudit.MutationPlan, ran []testaudit.Mutant, stop string) (contract.Mutation, []contract.Finding, error) {
	m, findings, err := testaudit.FinishMutation(ctx, s.st.o.Evidence, plan, ran, stop)
	if err != nil {
		return m, nil, fmt.Errorf("live: %w", err)
	}
	return m, findings, nil
}
