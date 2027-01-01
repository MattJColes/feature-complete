package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
	"github.com/MattJColes/feature-complete/internal/runner/stages/verdict"
)

// ResultFile is run-result.json, written in the run directory.
const ResultFile = "run-result.json"

// Stages are the stages the workflow drives. The real ones boot the
// sandbox and call the model; tests use fakes.
type Stages interface {
	// Intent classifies the change and states the criteria. It emits
	// criteria_proposed as soon as they exist.
	Intent(ctx context.Context, events intent.Emitter) (intent.Outcome, error)
	// Boot builds and starts the app. An error with a Reason method, such
	// as *sandbox.BootError, ends the run not_runnable with that reason.
	Boot(ctx context.Context) (Session, error)
}

// Session is a booted app and what runs against it.
type Session interface {
	// Epoch names the sandbox the app runs in now.
	Epoch() string
	Sweep(ctx context.Context, criteria []contract.Criterion) (SweepOutcome, error)
	// Attempt is the body of one attempt's child workflow. limit is the
	// run's budget, which the attempt checks before each model turn.
	Attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, attempt int, epoch string,
		limit budget.Limit) (agent.AttemptResult, error)
	Tests(ctx context.Context, criteria []contract.Criterion) (testaudit.Result, error)
	// Mutants runs a batch of the test audit's mutation plan within
	// timeout, and FinishMutation records the mutants that ran and turns
	// them into the result. The run records each as a step.
	Mutants(ctx context.Context, plan testaudit.MutationPlan, batch []testaudit.Mutant, timeout time.Duration) ([]testaudit.Mutant, error)
	FinishMutation(ctx context.Context, plan testaudit.MutationPlan, ran []testaudit.Mutant, stop string) (contract.Mutation, []contract.Finding, error)
	Close(ctx context.Context) error
}

// SweepOutcome is what the baseline sweep and the visual comparison found.
type SweepOutcome struct {
	Sweep    *contract.Sweep
	Findings []contract.Finding
	Warnings []contract.Warning
	// Usage is the triage model's spend on sweep summaries.
	Usage runtime.Usage
	// Items are the evidence the sweep recorded. The run fills them in, so
	// a resumed run can commit them from the recorded step.
	Items []contract.EvidenceItem `json:"items,omitzero"`
}

// testOutput is the test audit's recorded step: its result and the
// evidence it recorded, for a resumed run to commit.
type testOutput struct {
	testaudit.Result
	Items []contract.EvidenceItem `json:"items,omitzero"`
}

// Evidence is the run's evidence index.
type Evidence interface {
	Index() contract.EvidenceIndex
	// RemoveUnindexed removes every file in the evidence folder the index
	// does not list, and returns their paths.
	RemoveUnindexed() ([]string, error)
	RestoreIndex() (bool, error)
	WriteIndex() error
	// Commit records items as kept once the step that wrote them is
	// recorded, so a resumed run keeps them.
	Commit(items []contract.EvidenceItem) error
	// Redact replaces the run's known secrets, such as the test users'
	// passwords, and the pattern rules' shapes in text that leaves the run.
	Redact(text string) string
}

// Deps is what a run needs.
type Deps struct {
	Selection     *Selection
	Request       contract.Request
	Stages        Stages
	Events        *Stream
	Evidence      Evidence
	RunnerVersion string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// MaxAttempts is how many times a criterion is started on a fresh
	// sandbox. Zero means agent.DefaultMaxAttempts.
	MaxAttempts int
	// Log receives what the run tells the operator. Nil discards it.
	Log io.Writer
	// Reason is why the run cannot go ahead, found before it started, such
	// as no_model_credentials. A run with a reason calls no stage and goes
	// straight to the verdict, which is not_runnable.
	Reason string
}

// ErrNoTests is what Session.Tests returns when the manifest names no
// tests command. The test audit is then skipped, not failed.
var ErrNoTests = errors.New("run: the manifest has no tests.command")

// Runner runs one request.
type Runner struct {
	d Deps

	mu       sync.Mutex
	rt       runtime.Runtime
	sessions map[string]appSlot
	// ready is closed once Run has the runtime. DBOS can resume an
	// unfinished run while it is still starting, before Run is called, so
	// the workflows wait for it.
	ready     chan struct{}
	readyOnce sync.Once
	// announced holds the drops and failed redactions a warning event has
	// already named.
	announced map[string]bool
}

// New returns a runner for d.
func New(d Deps) *Runner {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.MaxAttempts == 0 {
		d.MaxAttempts = agent.DefaultMaxAttempts
	}
	if d.Log == nil {
		d.Log = io.Discard
	}
	return &Runner{d: d, ready: make(chan struct{}), announced: map[string]bool{}}
}

// Workflows are the run and attempt bodies the runtime must be built with.
func (r *Runner) Workflows() runtime.Workflows {
	return runtime.Workflows{Run: r.workflow, Attempt: r.attempt}
}

// attemptInput is one attempt's child workflow input.
type attemptInput struct {
	Criterion contract.Criterion `json:"criterion"`
	Attempt   int                `json:"attempt"`
	Epoch     string             `json:"epoch"`
	// Started is when the run started, as the run recorded it.
	Started time.Time `json:"started"`
}

// Run runs the request under its run key on rt, built with r.Workflows(),
// then removes any evidence file the index does not list, writes the
// evidence index and run-result.json and emits run_finished. A run that could not boot still ends with a result; an
// error means the runner itself failed.
func (r *Runner) Run(ctx context.Context, rt runtime.Runtime) (contract.Result, error) {
	if err := r.d.Events.Emit(ctx, &contract.RunStarted{RunnerVersion: r.d.RunnerVersion, Model: modelName(r.d.Request)}); err != nil {
		return contract.Result{}, err
	}
	r.mu.Lock()
	r.rt = rt
	r.mu.Unlock()
	r.readyOnce.Do(func() { close(r.ready) })
	out, err := rt.Start(ctx, r.d.Request.RunKey, nil)
	if err != nil {
		return contract.Result{}, fmt.Errorf("run: %w", err)
	}
	var res contract.Result
	if err := json.Unmarshal(out.Output, &res); err != nil {
		return contract.Result{}, fmt.Errorf("run: read the result: %w", err)
	}
	var published bool
	if out.Replayed {
		published, err = r.d.Evidence.RestoreIndex()
		if err != nil {
			return contract.Result{}, fmt.Errorf("run: %w", err)
		}
		if err := checkReplayEvidence(res, r.d.Evidence.Index()); err != nil {
			return contract.Result{}, err
		}
	}
	// A file no recorded step indexed, such as one an interrupted call
	// wrote before a crash, counts for nothing and may not be redacted, so
	// it never ships (ADR 0012).
	removed, err := r.d.Evidence.RemoveUnindexed()
	if err != nil {
		return contract.Result{}, fmt.Errorf("run: %w", err)
	}
	for _, p := range removed {
		fmt.Fprintf(r.d.Log, "fc-runner: removed unindexed evidence %s\n", p)
	}
	if !published {
		if err := r.d.Evidence.WriteIndex(); err != nil {
			return contract.Result{}, fmt.Errorf("run: %w", err)
		}
	}
	if err := writeResult(filepath.Join(r.d.Request.Workspace.Dir, ResultFile), res); err != nil {
		return contract.Result{}, err
	}
	if err := r.d.Events.Emit(ctx, &contract.RunFinished{Verdict: res.Verdict, ResultPath: ResultFile}); err != nil {
		return contract.Result{}, err
	}
	return res, nil
}

// state is what the stages have left for the verdict.
type state struct {
	in        verdict.Input
	criteria  []contract.Criterion
	exhausted string
	// unpricedWarned is set once the operator has been told max_usd
	// cannot hold a model with no price.
	unpricedWarned bool
}

// workflow is the run's body. Each stage that is not tied to this process
// is a recorded step, so a resumed run picks up where it stopped. A
// resumed run says so first, with how many times it has been recovered.
func (r *Runner) workflow(ctx context.Context, _ []byte) ([]byte, error) {
	if err := r.waitReady(ctx); err != nil {
		return nil, err
	}
	req := r.d.Request
	recoveries, err := r.runtime().Recoveries(ctx)
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	var resumed *int
	if recoveries > 0 {
		resumed = &recoveries
		if err := r.emit(ctx, &contract.RunResumed{RecoveryAttempt: recoveries}); err != nil {
			return nil, err
		}
	}
	started, err := r.clockStep(ctx, "started")
	if err != nil {
		return nil, err
	}
	s := &state{in: verdict.Input{
		Request: req, RunnerVersion: r.d.RunnerVersion, StartedAt: started, Resumed: resumed,
		Warnings: configWarnings(req),
	}}
	b := budget.Of(req)

	if err := r.intentStage(ctx, s); err != nil {
		return nil, err
	}
	if s.in.Reason == "" {
		var kept []verdict.CriterionRun
		if r.d.Selection != nil {
			kept, err = r.selectExercise(s)
			if err != nil {
				return nil, err
			}
		}
		if err := r.runtimeStages(ctx, s, b, started); err != nil {
			return nil, err
		}
		s.in.Criteria = append(s.in.Criteria, kept...)
	}
	return r.verdictStage(ctx, s, started)
}

// intentStage states the criteria, or decides there is nothing to run.
func (r *Runner) intentStage(ctx context.Context, s *state) error {
	t0 := r.d.Now()
	if err := r.emit(ctx, &contract.StageStarted{Stage: contract.StageIntent}); err != nil {
		return err
	}
	if r.d.Reason != "" {
		s.in.Reason = r.d.Reason
		return r.finishStage(ctx, contract.StageIntent, t0, "skipped", r.d.Reason)
	}
	raw, err := r.stepped(ctx, "intent", func(ctx context.Context) ([]byte, runtime.Usage, error) {
		out, err := r.d.Stages.Intent(ctx, r.d.Events)
		// A cause that names a reason, such as a model that rejected the
		// key, ends the run not_runnable. It is recorded as the step's
		// output, so a resumed run reads the same ending.
		var reasoned interface{ Reason() string }
		if errors.Is(err, model.ErrSchema) {
			// The raw validation error can include untrusted model output.
			const msg = "The intent reply failed its schema twice. Check the model and retry verification."
			out, err = intent.Outcome{Skip: true, Spend: out.Spend, Reason: "no_criteria_attempted", Stopped: msg,
				Warnings: append(out.Warnings, contract.Warning{Code: "intent_schema_failed", Message: msg})}, nil
		} else if errors.As(err, &reasoned) {
			out, err = intent.Outcome{Skip: true, Spend: out.Spend, Reason: reasoned.Reason(), Stopped: r.d.Evidence.Redact(err.Error())}, nil
		}
		if err != nil {
			return nil, out.Spend, err
		}
		b, err := json.Marshal(out)
		return b, out.Spend, err
	})
	if err != nil {
		return r.failStage(ctx, contract.StageIntent, t0, err)
	}
	var out intent.Outcome
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("run: intent: %w", err)
	}
	s.criteria = out.Criteria
	s.in.Warnings = append(s.in.Warnings, out.Warnings...)
	ids, numbers := make(map[string]bool), make(map[int]bool)
	for _, c := range out.Criteria {
		if ids[c.ID] || numbers[c.Number] {
			return r.failStage(ctx, contract.StageIntent, t0, errors.New("duplicate criterion ID or number"))
		}
		ids[c.ID], numbers[c.Number] = true, true
		s.in.Criteria = append(s.in.Criteria, verdict.CriterionRun{Criterion: c})
	}
	if out.Stopped != "" {
		s.in.Reason = out.Reason
		fmt.Fprintf(r.d.Log, "fc-runner: %s\n", out.Stopped)
		return r.finishStage(ctx, contract.StageIntent, t0, "failed", out.Stopped)
	}
	if out.Skip {
		s.in.Reason = out.Reason
		return r.finishStage(ctx, contract.StageIntent, t0, "ok", out.Reason)
	}
	return r.finishStage(ctx, contract.StageIntent, t0, "ok", "")
}

// runtimeStages boots the app, sweeps it, exercises each criterion while
// the budget lasts and audits the tests. The session is closed however
// they end.
func (r *Runner) runtimeStages(ctx context.Context, s *state, b budget.Budget, started time.Time) (err error) {
	t0 := r.d.Now()
	if err := r.emit(ctx, &contract.StageStarted{Stage: contract.StageBoot}); err != nil {
		return err
	}
	sessions, err := r.bootSessions(ctx, len(s.in.Criteria))
	defer func() {
		r.setSessions(nil, nil)
		for _, app := range sessions {
			if cerr := app.Close(context.WithoutCancel(ctx)); cerr != nil {
				err = errors.Join(err, fmt.Errorf("run: close the sandbox: %w", cerr))
			}
		}
	}()

	var reasoned interface{ Reason() string }
	switch {
	case errors.As(err, &reasoned):
		s.in.Reason = reasoned.Reason()
		var outside interface{ RefusedHosts() []string }
		if errors.As(err, &outside) {
			if w, ok := verdict.RefusedWarning(outside.RefusedHosts()); ok {
				s.in.Warnings = append(s.in.Warnings, w)
			}
		}
		fmt.Fprintf(r.d.Log, "fc-runner: %s\n", r.d.Evidence.Redact(err.Error()))
		return r.finishStage(ctx, contract.StageBoot, t0, "failed", r.d.Evidence.Redact(err.Error()))
	case err != nil:
		return r.failStage(ctx, contract.StageBoot, t0, err)
	}
	session := sessions[0]
	if err := r.finishStage(ctx, contract.StageBoot, t0, "ok", ""); err != nil {
		return err
	}

	if err := r.sweepStage(ctx, s, session); err != nil {
		return err
	}
	r.setSessions(s.in.Criteria, sessions)
	if err := r.exerciseStage(ctx, s, b, started, len(sessions)); err != nil {
		return err
	}
	return r.testStage(ctx, s, session, b, started)
}

func (r *Runner) sweepStage(ctx context.Context, s *state, session Session) error {
	if r.d.Request.Manifest.CLIOnly() {
		return nil
	}
	t0 := r.d.Now()
	if err := r.emit(ctx, &contract.StageStarted{Stage: contract.StageSweep}); err != nil {
		return err
	}
	raw, err := r.stepped(ctx, "sweep", func(ctx context.Context) ([]byte, runtime.Usage, error) {
		before := len(r.d.Evidence.Index().Items)
		out, err := session.Sweep(ctx, s.criteria)
		if err != nil {
			return nil, runtime.Usage{}, err
		}
		out.Items = r.itemsSince(before)
		b, err := json.Marshal(out)
		return b, out.Usage, err
	})
	if err != nil {
		return r.failStage(ctx, contract.StageSweep, t0, err)
	}
	var out SweepOutcome
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("run: sweep: %w", err)
	}
	if err := r.d.Evidence.Commit(out.Items); err != nil {
		return fmt.Errorf("run: sweep: %w", err)
	}
	s.in.Sweep = out.Sweep
	s.in.Findings = append(s.in.Findings, out.Findings...)
	s.in.Warnings = append(s.in.Warnings, out.Warnings...)
	if err := r.announceEvidence(ctx); err != nil {
		return err
	}
	return r.finishStage(ctx, contract.StageSweep, t0, "ok", "")
}

// exerciseStage starts one batch of isolated criteria at a time, checking the
// budget before each, and stops starting new ones once it runs out. An
// attempt checks the budget before each model turn too, and one it stopped
// stops the run.
func (r *Runner) exerciseStage(ctx context.Context, s *state, b budget.Budget, started time.Time, width int) error {
	t0 := r.d.Now()
	if err := r.emit(ctx, &contract.StageStarted{Stage: contract.StageExercise}); err != nil {
		return err
	}
	limit := budget.Limit{Budget: b, Started: started, Now: r.d.Now}
	var stopped string
	for batch := range slices.Chunk(s.in.Criteria, width) {
		var attempts agent.Batch
		var pending []pendingCriterion
		var batchErr error
		for _, cr := range batch {
			if ctx.Err() != nil {
				batchErr = ctx.Err()
				break
			}
			stop, err := r.checkBudget(ctx, s, limit, fmt.Sprintf("budget/c/%d", cr.Criterion.Number), "")
			if err != nil || stop != "" {
				batchErr = err
				s.exhausted = stop
				break
			}
			wait, err := r.startCriterion(ctx, &attempts, cr.Criterion, started)
			if err != nil {
				batchErr = err
				break
			}
			pending = append(pending, wait)
		}
		// Drain started children before releasing their apps, even on a partial launch.
		for i, wait := range pending {
			run, why, err := wait()
			if err != nil {
				batchErr = errors.Join(batchErr, err)
				continue
			}
			batch[i].Attempt = run
			if err := r.announceEvidence(ctx); err != nil {
				batchErr = errors.Join(batchErr, err)
			}
			if stopped == "" {
				stopped = why
			}
		}
		if batchErr != nil {
			return r.failStage(ctx, contract.StageExercise, t0, batchErr)
		}
		if s.exhausted != "" || stopped != "" {
			break
		}
	}
	if s.exhausted == "" {
		// Check once more, so a run that spent its budget on the last
		// criterion, or in the middle of one, says so and skips the test
		// audit.
		stop, err := r.checkBudget(ctx, s, limit, "budget/end", stopped)
		if err != nil {
			return err
		}
		s.exhausted = stop
	}
	if s.exhausted != "" {
		if err := r.emit(ctx, &contract.WarningRaised{Code: "budget_exhausted", Message: s.exhausted}); err != nil {
			return err
		}
	}
	return r.finishStage(ctx, contract.StageExercise, t0, "ok", "")
}

// checkBudget records a budget reading as the step named step, emits a
// budget event and returns why the run must stop, if it must. stopped is
// why an attempt stopped itself for the budget, if one did: the run stops
// then too, whatever the reading says.
func (r *Runner) checkBudget(ctx context.Context, s *state, limit budget.Limit, step, stopped string) (string, error) {
	r.warnUnpriced(s, r.runtime().Usage())
	used, stop, err := limit.Reached(ctx, r.runtime(), step)
	if err != nil {
		return "", fmt.Errorf("run: %w", err)
	}
	if stop == "" && stopped != "" {
		exhausted := true
		stop, used.Exhausted = stopped, &exhausted
	}
	return stop, r.emit(ctx, &used)
}

// warnUnpriced tells the operator, once per run, that a model call had no
// price, so max_usd cannot hold the run.
func (r *Runner) warnUnpriced(s *state, spent runtime.Usage) {
	if s.unpricedWarned {
		return
	}
	if msg := budget.UnpricedWarning(spent); msg != "" {
		fmt.Fprintf(r.d.Log, "fc-runner: warning: %s\n", msg)
		s.unpricedWarned = true
	}
}

type pendingCriterion func() (*verdict.AttemptRun, string, error)

// startCriterion runs one criterion's attempts as child workflows, between
// two recorded times that bound its evidence. It also returns why the
// budget stopped the attempt, if it did.
func (r *Runner) startCriterion(ctx context.Context, attempts *agent.Batch, c contract.Criterion, started time.Time) (pendingCriterion, error) {
	start, err := r.clockStep(ctx, fmt.Sprintf("c/%d/start", c.Number))
	if err != nil {
		return nil, err
	}
	slot := r.currentSession(c.ID)
	epoch := slot.app.Epoch()
	wait, err := attempts.StartAttempts(ctx, r.runtime(), c.Number, r.d.MaxAttempts, func(k int) ([]byte, error) {
		if err := r.emit(ctx, &contract.AttemptStarted{CriterionID: c.ID, Attempt: k, SandboxEpoch: slot.epoch}); err != nil {
			return nil, err
		}
		return json.Marshal(attemptInput{Criterion: c, Attempt: k, Epoch: epoch, Started: started})
	})
	if err != nil {
		return nil, err
	}
	return func() (*verdict.AttemptRun, string, error) {
		res, err := wait()
		if err != nil {
			return nil, "", err
		}
		return r.finishCriterion(ctx, c, start, res)
	}, nil
}

func (r *Runner) finishCriterion(ctx context.Context, c contract.Criterion, start time.Time, res agent.AttemptResult) (*verdict.AttemptRun, string, error) {
	end, err := r.clockStep(ctx, fmt.Sprintf("c/%d/end", c.Number))
	if err != nil {
		return nil, "", err
	}
	run := &verdict.AttemptRun{Number: res.Attempt, Count: res.Attempt, Start: start, End: end}
	var entries []string
	var stopped string
	if out := res.Outcome; out != nil {
		entries, stopped = out.FeatureEntries, out.Stopped
		run.Proposed, run.Reasoning, run.Interrupted = out.Proposal.Status, out.Proposal.Reasoning, out.Interrupted
		run.NoVideo = out.NoVideo
		// The attempt's items, such as the outside calls flush wrote,
		// are recorded with its output, so they are committed now the
		// attempt has recorded them.
		if err := r.d.Evidence.Commit(out.Items); err != nil {
			return nil, "", fmt.Errorf("run: commit the attempt's evidence: %w", err)
		}
		for _, it := range out.Items {
			ev := contract.EvidenceRecorded(it)
			if err := r.emit(ctx, &ev); err != nil {
				return nil, "", err
			}
		}
	}
	finished := &contract.AttemptFinished{
		CriterionID: c.ID, Attempt: res.Attempt, ProposedStatus: run.Proposed, InterruptedTools: run.Interrupted,
		FeatureEntries: entries,
	}
	if finished.ProposedStatus == "" {
		finished.ProposedStatus = contract.StatusUnverified
	}
	return run, stopped, r.emit(ctx, finished)
}

// attempt is the body of one attempt's child workflow.
func (r *Runner) attempt(ctx context.Context, input []byte) ([]byte, error) {
	if err := r.waitReady(ctx); err != nil {
		return nil, err
	}
	var in attemptInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, fmt.Errorf("run: attempt input: %w", err)
	}
	session := r.currentSession(in.Criterion.ID).app
	if session == nil {
		return nil, errors.New("run: an attempt started with no sandbox")
	}
	limit := budget.Limit{Budget: budget.Of(r.d.Request), Started: in.Started, Now: r.d.Now}
	res, err := session.Attempt(ctx, r.runtime(), in.Criterion, in.Attempt, in.Epoch, limit)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("run: attempt result: %w", err)
	}
	return out, nil
}

func (r *Runner) testStage(ctx context.Context, s *state, session Session, b budget.Budget, started time.Time) error {
	t0 := r.d.Now()
	if err := r.emit(ctx, &contract.StageStarted{Stage: contract.StageTestAudit}); err != nil {
		return err
	}
	if s.exhausted != "" {
		return r.finishStage(ctx, contract.StageTestAudit, t0, "skipped", "budget_exhausted")
	}
	raw, err := r.stepped(ctx, "test_audit", func(ctx context.Context) ([]byte, runtime.Usage, error) {
		before := len(r.d.Evidence.Index().Items)
		out, err := session.Tests(ctx, s.criteria)
		if errors.Is(err, ErrNoTests) {
			return []byte("null"), runtime.Usage{}, nil
		}
		if err != nil {
			return nil, runtime.Usage{}, err
		}
		b, err := json.Marshal(testOutput{Result: out, Items: r.itemsSince(before)})
		return b, out.Spend, err
	})
	if err != nil {
		return r.failStage(ctx, contract.StageTestAudit, t0, err)
	}
	if string(raw) == "null" {
		return r.finishStage(ctx, contract.StageTestAudit, t0, "skipped", "no_tests_command")
	}
	var out testOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("run: test audit: %w", err)
	}
	if err := r.d.Evidence.Commit(out.Items); err != nil {
		return fmt.Errorf("run: test audit: %w", err)
	}
	if out.MutationPlan != nil {
		mutated, findings, err := r.mutationSteps(ctx, session, *out.MutationPlan, b, started)
		if err != nil {
			return r.failStage(ctx, contract.StageTestAudit, t0, err)
		}
		out.Tests.Mutation = &mutated
		out.Findings = append(out.Findings, findings...)
	}
	s.in.Tests = &out.Tests
	s.in.Findings = append(s.in.Findings, out.Findings...)
	if err := r.announceEvidence(ctx); err != nil {
		return err
	}
	return r.finishStage(ctx, contract.StageTestAudit, t0, "ok", "")
}

// mutationBatch is a recorded batch of mutants and when it ended.
type mutationBatch struct {
	Mutants []testaudit.Mutant `json:"mutants"`
	At      time.Time          `json:"at"`
}

// mutationFinish is the mutation check's last recorded step.
type mutationFinish struct {
	Mutation contract.Mutation       `json:"mutation"`
	Findings []contract.Finding      `json:"findings"`
	Items    []contract.EvidenceItem `json:"items,omitzero"`
}

// mutationSteps runs the plan's mutants one per step, so a resumed run
// replays the batches it finished and runs only the rest. The time limit
// is the smaller of the check's timeout and what budget.max_minutes
// leaves. Every decision to stop reads a recorded time, so a resumed run
// stops where it stopped before.
func (r *Runner) mutationSteps(ctx context.Context, session Session, plan testaudit.MutationPlan, b budget.Budget, started time.Time) (contract.Mutation, []contract.Finding, error) {
	at, err := r.clockStep(ctx, "test_audit/mutation/start")
	if err != nil {
		return contract.Mutation{}, nil, err
	}
	deadline, reason := at.Add(plan.Timeout), "timeout"
	if b.MaxMinutes > 0 {
		if end := started.Add(time.Duration(b.MaxMinutes * float64(time.Minute))); end.Before(deadline) {
			deadline, reason = end, "budget_exhausted"
		}
	}
	var ran []testaudit.Mutant
	stop := ""
	for i, m := range plan.Mutants {
		if !at.Before(deadline) {
			stop = reason
			break
		}
		left := deadline.Sub(at)
		raw, err := r.stepped(ctx, fmt.Sprintf("test_audit/mutation/%03d", i+1), func(ctx context.Context) ([]byte, runtime.Usage, error) {
			got, err := session.Mutants(ctx, plan, []testaudit.Mutant{m}, left)
			if err != nil {
				return nil, runtime.Usage{}, err
			}
			b, err := json.Marshal(mutationBatch{Mutants: got, At: r.d.Now().UTC()})
			return b, runtime.Usage{}, err
		})
		if err != nil {
			return contract.Mutation{}, nil, err
		}
		var batch mutationBatch
		if err := json.Unmarshal(raw, &batch); err != nil {
			return contract.Mutation{}, nil, fmt.Errorf("run: mutation batch %d: %w", i+1, err)
		}
		ran = append(ran, batch.Mutants...)
		at = batch.At
	}
	if stop == "" && testaudit.CutOff(ran) && !at.Before(deadline) {
		stop = reason
	}
	raw, err := r.stepped(ctx, "test_audit/mutation/finish", func(ctx context.Context) ([]byte, runtime.Usage, error) {
		before := len(r.d.Evidence.Index().Items)
		m, findings, err := session.FinishMutation(ctx, plan, ran, stop)
		if err != nil {
			return nil, runtime.Usage{}, err
		}
		b, err := json.Marshal(mutationFinish{Mutation: m, Findings: findings, Items: r.itemsSince(before)})
		return b, runtime.Usage{}, err
	})
	if err != nil {
		return contract.Mutation{}, nil, err
	}
	var fin mutationFinish
	if err := json.Unmarshal(raw, &fin); err != nil {
		return contract.Mutation{}, nil, fmt.Errorf("run: mutation check: %w", err)
	}
	if err := r.d.Evidence.Commit(fin.Items); err != nil {
		return contract.Mutation{}, nil, fmt.Errorf("run: mutation check: %w", err)
	}
	return fin.Mutation, fin.Findings, nil
}

// announceEvidence raises a warning event for each file left out for size
// and each item whose redaction failed that no event has named yet, so fcx
// hears of them as the stage that wrote them ends. The result's warnings
// name them all again.
func (r *Runner) announceEvidence(ctx context.Context) error {
	idx := r.d.Evidence.Index()
	var warnings []contract.Warning
	r.mu.Lock()
	for _, d := range idx.Dropped {
		if key := "dropped " + d.Path; !r.announced[key] {
			r.announced[key] = true
			if w, ok := verdict.DroppedWarning([]contract.DroppedEvidence{d}); ok {
				warnings = append(warnings, w)
			}
		}
	}
	for _, it := range idx.Items {
		if key := "redaction " + it.ID; it.Redaction == contract.RedactionFailed && !r.announced[key] {
			r.announced[key] = true
			if w, ok := verdict.RedactionWarning([]contract.EvidenceItem{it}); ok {
				warnings = append(warnings, w)
			}
		}
	}
	r.mu.Unlock()
	for _, w := range warnings {
		if err := r.emit(ctx, &contract.WarningRaised{Code: w.Code, Message: w.Message}); err != nil {
			return err
		}
	}
	return nil
}

// itemsSince is the evidence indexed after the first before items. The
// stages run one at a time, so it is what the current stage recorded.
func (r *Runner) itemsSince(before int) []contract.EvidenceItem {
	items := r.d.Evidence.Index().Items
	if before >= len(items) {
		return nil
	}
	return items[before:]
}

// verdictStage applies the rules to what the stages left. Its result is
// recorded, so a resumed run that already decided returns the same one.
func (r *Runner) verdictStage(ctx context.Context, s *state, started time.Time) ([]byte, error) {
	t0 := r.d.Now()
	if err := r.emit(ctx, &contract.StageStarted{Stage: contract.StageVerdict}); err != nil {
		return nil, err
	}
	rt := r.runtime()
	r.warnUnpriced(s, rt.Usage())
	raw, err := r.stepped(ctx, "verdict", func(ctx context.Context) ([]byte, runtime.Usage, error) {
		finished := r.d.Now()
		in := s.in
		in.FinishedAt = finished
		in.BudgetExhausted = s.exhausted
		in.Usage = budget.ResultUsage(finished.Sub(started), rt.Usage())
		in.Index = r.d.Evidence.Index()
		in.EvidenceDir = evidenceDir(r.d.Request)
		in.Redact = r.d.Evidence.Redact
		res, err := verdict.Decide(in)
		if err != nil {
			return nil, runtime.Usage{}, err
		}
		b, err := json.Marshal(res)
		return b, runtime.Usage{}, err
	})
	if err != nil {
		return nil, r.failStage(ctx, contract.StageVerdict, t0, err)
	}
	var res contract.Result
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("run: verdict: %w", err)
	}
	for _, f := range res.Findings {
		ev := contract.FindingRecorded(f)
		if err := r.emit(ctx, &ev); err != nil {
			return nil, err
		}
	}
	return raw, r.finishStage(ctx, contract.StageVerdict, t0, "ok", "")
}

// stepped runs fn as a recorded, replay-safe step of the run.
func (r *Runner) stepped(ctx context.Context, name string, fn runtime.StepFunc) ([]byte, error) {
	out, err := r.runtime().Step(ctx, name, runtime.Safe, fn)
	if err != nil {
		return nil, fmt.Errorf("run: %s: %w", name, err)
	}
	return out, nil
}

// clockStep records the time once, so a resumed run reads the same time.
func (r *Runner) clockStep(ctx context.Context, name string) (time.Time, error) {
	raw, err := r.stepped(ctx, name, func(context.Context) ([]byte, runtime.Usage, error) {
		b, err := r.d.Now().UTC().MarshalText()
		return b, runtime.Usage{}, err
	})
	if err != nil {
		return time.Time{}, err
	}
	var t time.Time
	if err := t.UnmarshalText(raw); err != nil {
		return time.Time{}, fmt.Errorf("run: %s: %w", name, err)
	}
	return t, nil
}

func (r *Runner) emit(ctx context.Context, data contract.EventData) error {
	return r.d.Events.Emit(ctx, data)
}

func (r *Runner) finishStage(ctx context.Context, stage contract.Stage, t0 time.Time, outcome, reason string) error {
	ms := r.d.Now().Sub(t0).Milliseconds()
	return r.emit(ctx, &contract.StageFinished{Stage: stage, Outcome: outcome, Reason: reason, DurationMS: &ms})
}

// failStage reports a stage that failed, then returns its error.
func (r *Runner) failStage(ctx context.Context, stage contract.Stage, t0 time.Time, err error) error {
	if eerr := r.finishStage(ctx, stage, t0, "failed", r.d.Evidence.Redact(err.Error())); eerr != nil {
		return errors.Join(err, eerr)
	}
	return err
}

// Each boot owns an independent app, including its reset and login state.
func (r *Runner) bootSessions(ctx context.Context, count int) ([]Session, error) {
	n := 1
	if stages, ok := r.d.Stages.(interface{ SupportsIsolatedSessions() bool }); ok && stages.SupportsIsolatedSessions() {
		n = min(r.d.Request.Manifest.CriterionLimit(), max(1, count))
	}
	var sessions []Session
	for range n {
		app, err := r.d.Stages.Boot(ctx)
		if err != nil {
			return sessions, err
		}
		sessions = append(sessions, app)
	}
	return sessions, nil
}

type appSlot struct {
	app   Session
	epoch int
}

func (r *Runner) setSessions(criteria []verdict.CriterionRun, sessions []Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions = make(map[string]appSlot, len(criteria))
	// Filtered author criteria can have gaps in their numbers.
	for i, c := range criteria {
		slot := i % len(sessions)
		r.sessions[c.Criterion.ID] = appSlot{app: sessions[slot], epoch: slot + 1}
	}
}

// waitReady waits until Run has handed the runner its runtime.
func (r *Runner) waitReady(ctx context.Context) error {
	select {
	case <-r.ready:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("run: wait for the runtime: %w", ctx.Err())
	}
}

func (r *Runner) runtime() runtime.Runtime {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rt
}

func (r *Runner) currentSession(id string) appSlot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[id]
}

// modelName is the main model: the request's choice after flags, else the
// manifest's.
func modelName(req contract.Request) string {
	if req.Model != nil && req.Model.Model != "" {
		return req.Model.Model
	}
	if req.Manifest.Model != nil {
		return req.Manifest.Model.Model
	}
	return ""
}

// configWarnings warns when the pull request changed the manifest or the
// Feature Map, which the run read from the base branch instead, and when
// there is no Feature Map: fcx passes no map path when the base has none.
func configWarnings(req contract.Request) []contract.Warning {
	var out []contract.Warning
	if req.ConfigChanged != nil && *req.ConfigChanged {
		out = append(out, contract.Warning{Code: "config_changed", Message: "The pull request changes the manifest or the Feature Map. This run used the base branch's copies."})
	}
	if req.FeatureMapPath == "" {
		out = append(out, contract.Warning{Code: "feature_map_missing", Message: "There is no Feature Map at " +
			req.Manifest.FeatureMapPath() + ", so the run had no routes, roles or gotchas to go on. Draft one with fcx map init."})
	}
	return out
}

// evidenceDir is the evidence folder, which the request may give relative
// to the run directory.
func evidenceDir(req contract.Request) string {
	if filepath.IsAbs(req.Workspace.EvidenceDir) {
		return req.Workspace.EvidenceDir
	}
	return filepath.Join(req.Workspace.Dir, req.Workspace.EvidenceDir)
}

// writeResult writes the result next to a temporary file and renames it,
// so fcx never reads half a result.
func writeResult(path string, res contract.Result) error {
	raw, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Errorf("run: encode the result: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("run: write the result: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("run: write the result: %w", err)
	}
	return nil
}

// A recorded verdict must not be republished if its proof is gone.
func checkReplayEvidence(res contract.Result, index contract.EvidenceIndex) error {
	items := make(map[string]string, len(index.Items))
	for _, it := range index.Items {
		if it.Redaction != contract.RedactionFailed {
			items[it.ID] = it.CriterionID
		}
	}
	for _, c := range res.Criteria {
		for _, id := range c.EvidenceIDs {
			if items[id] != c.Criterion.ID {
				return fmt.Errorf("run: recorded evidence %s missing for %s", id, c.Criterion.ID)
			}
		}
	}
	return nil
}
