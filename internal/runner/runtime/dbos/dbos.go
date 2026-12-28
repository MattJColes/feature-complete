package dbos

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	transact "github.com/dbos-inc/dbos-transact-golang/dbos"
	// Registers the pure-Go modernc.org/sqlite driver for "sqlite:" URLs.
	_ "github.com/dbos-inc/dbos-transact-golang/dbos/driver/sqlite"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// DatabaseFile is the SQLite file inside the state directory. After a crash
// the state lives in its -wal file too, so a cache must keep the whole
// directory.
const DatabaseFile = contract.StateDatabase

// shutdownTimeout bounds Close. A default to tune.
const shutdownTimeout = 5 * time.Second

// Workflow names. Changing one orphans every pending run, so they never
// change within a contract major.
const (
	runName     = "fc.run"
	attemptName = "fc.attempt"
)

// Options configures the DBOS runtime.
type Options struct {
	Synthesis func(context.Context, string) ([]byte, runtime.Usage, error)
	// StateDir holds the SQLite database: workspace.state_dir.
	StateDir string
	// Version is the application version, <runner version>+contract.<major>.
	// DBOS recovers only workflows of the same version.
	Version string
	// Logs receives DBOS's own logs. They never go to stdout, which carries
	// the event stream. Nil discards them.
	Logs io.Writer
}

// Runtime is the DBOS Transact adapter for runtime.Runtime: one workflow per
// run key, on SQLite.
type Runtime struct {
	synthesis func(transact.Context, []byte) ([]byte, error)
	ctx       transact.Context
	version   string
	epoch     string
	// run and attempt are the registered functions; DBOS finds a workflow
	// by its function, so these exact values start them.
	run     func(transact.Context, []byte) ([]byte, error)
	attempt func(transact.Context, []byte) ([]byte, error)

	mu    sync.Mutex
	usage runtime.Usage
	// children holds the spend of each attempt workflow whose body ran in
	// this process, by workflow ID. A child that is not here came back
	// from DBOS as a recorded result, so its spend is added from that.
	children  map[string]runtime.Usage
	ready     map[string]chan struct{}
	closing   chan struct{}
	closeOnce sync.Once
}

var _ runtime.Runtime = (*Runtime)(nil)

// childRecord is what an attempt workflow returns: its output and the
// spend of its steps, so a resumed parent that gets the recorded result
// without running the child still counts what the child spent.
type childRecord struct {
	Output []byte        `json:"output"`
	Usage  runtime.Usage `json:"usage"`
}

// record is what a step stores: its output and usage, or that it was
// interrupted. Interruption is data, not an error, so a replay sees it as
// recorded.
type record struct {
	Output      []byte        `json:"output,omitempty"`
	Usage       runtime.Usage `json:"usage"`
	Interrupted bool          `json:"interrupted,omitempty"`
}

// New opens the state database, registers wf and launches DBOS, which
// resumes this version's unfinished workflows before it returns.
//
// DBOS runs on a context that ctx's cancellation does not reach. A
// workflow whose context is cancelled is marked CANCELLED for good, and a
// cancelled run starts again from scratch under /r/<n>. A SIGTERM or
// SIGINT, which cancels ctx, must instead leave the run PENDING to resume,
// as a crash does. Start stops waiting when ctx is cancelled, and Close
// stops the running workflows: DBOS cancels them for shutdown, which it
// does not record, and checkpoints none of the steps they were in.
func New(ctx context.Context, opts Options, wf runtime.Workflows) (*Runtime, error) {
	if opts.StateDir == "" || opts.Version == "" {
		return nil, errors.New("dbos runtime: StateDir and Version are both required")
	}
	if wf.Run == nil || wf.Attempt == nil {
		return nil, errors.New("dbos runtime: both workflows are required")
	}
	if err := os.MkdirAll(opts.StateDir, 0o700); err != nil {
		return nil, fmt.Errorf("dbos runtime: state dir: %w", err)
	}
	logs := opts.Logs
	if logs == nil {
		logs = io.Discard
	}
	epoch := make([]byte, 8)
	if _, err := rand.Read(epoch); err != nil {
		return nil, fmt.Errorf("dbos runtime: epoch: %w", err)
	}
	dctx, err := transact.NewContext(context.WithoutCancel(ctx), transact.Config{
		AppName:            "fc-runner",
		DatabaseURL:        "sqlite:" + filepath.Join(opts.StateDir, DatabaseFile),
		ApplicationVersion: opts.Version,
		Logger:             slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelWarn})),
	})
	if err != nil {
		return nil, fmt.Errorf("dbos runtime: %w", err)
	}
	r := &Runtime{ctx: dctx, version: opts.Version, epoch: hex.EncodeToString(epoch), children: map[string]runtime.Usage{},
		ready: make(map[string]chan struct{}), closing: make(chan struct{})}
	r.run = func(c transact.Context, in []byte) ([]byte, error) { return wf.Run(c, in) }                       //nolint:contextcheck // c is the workflow's context
	r.attempt = func(c transact.Context, in []byte) ([]byte, error) { return r.runAttempt(c, wf.Attempt, in) } //nolint:contextcheck // c is the workflow's context
	transact.RegisterWorkflow(dctx, r.run, transact.WithWorkflowName(runName),
		transact.WithMaxRecoveryAttempts(runtime.MaxRecoveryAttempts))
	transact.RegisterWorkflow(dctx, r.attempt, transact.WithWorkflowName(attemptName),
		transact.WithMaxRecoveryAttempts(runtime.MaxRecoveryAttempts))
	if opts.Synthesis != nil {
		r.synthesis = func(c transact.Context, in []byte) ([]byte, error) { //nolint:contextcheck // c is the workflow context, as for run and attempt.
			return r.Step(c, "synthesise", runtime.Safe, func(ctx context.Context) ([]byte, runtime.Usage, error) { return opts.Synthesis(ctx, string(in)) })
		}
		transact.RegisterWorkflow(dctx, r.synthesis, transact.WithWorkflowName("fc.synthesis"), transact.WithMaxRecoveryAttempts(runtime.MaxRecoveryAttempts))
	}
	if err := transact.Launch(dctx); err != nil {
		_ = transact.Shutdown(dctx, shutdownTimeout)
		return nil, fmt.Errorf("dbos runtime: launch: %w", err)
	}
	return r, nil
}

// Start looks the run key up before it runs anything:
//   - not there: start it;
//   - SUCCESS or ERROR: return what was recorded;
//   - PENDING on this version: wait for it, since Launch already resumed it;
//   - PENDING on another version: no executor of this version will ever run
//     it, so cancel it and start fresh as <run key>/r/<n>;
//   - past the recovery limit: ErrRecoveryLimit.
func (r *Runtime) Start(ctx context.Context, runKey string, input []byte) (*runtime.Outcome, error) {
	for n := 0; ; n++ {
		id := runKey
		if n > 0 {
			id = runKey + "/r/" + strconv.Itoa(n)
		}
		h, err := transact.RetrieveWorkflow[[]byte](r.ctx, id)
		if errors.Is(err, transact.ErrNonExistentWorkflow) {
			h, err = transact.RunWorkflow(r.ctx, r.run, input, transact.WithWorkflowID(id))
			if err != nil {
				return nil, fmt.Errorf("start %s: %w", id, err)
			}
			return r.wait(ctx, h, n, false)
		}
		if err != nil {
			return nil, fmt.Errorf("look up %s: %w", id, err)
		}
		st, err := h.GetStatus()
		if err != nil {
			return nil, fmt.Errorf("status of %s: %w", id, err)
		}
		switch st.Status {
		case transact.WorkflowStatusSuccess, transact.WorkflowStatusError:
			return r.wait(ctx, h, n, true)
		case transact.WorkflowStatusMaxRecoveryAttemptsExceeded:
			return nil, fmt.Errorf("%w: %s crashed %d times, the limit is %d",
				runtime.ErrRecoveryLimit, id, st.Attempts, runtime.MaxRecoveryAttempts)
		case transact.WorkflowStatusCancelled:
			continue // an earlier version change gave this one up
		}
		if st.ApplicationVersion == r.version {
			return r.wait(ctx, h, n, false)
		}
		if err := transact.CancelWorkflow(r.ctx, id, transact.WithCancelChildren()); err != nil {
			return nil, fmt.Errorf("cancel %s from version %s: %w", id, st.ApplicationVersion, err)
		}
	}
}

func (r *Runtime) wait(ctx context.Context, h transact.WorkflowHandle[[]byte], n int, replayed bool) (*runtime.Outcome, error) {
	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := h.GetResult()
		done <- result{out, err}
	}()
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for %s: %w", h.GetWorkflowID(), ctx.Err())
	case res := <-done:
		if res.err != nil {
			if errors.Is(res.err, transact.ErrDeadLetterQueue) {
				return nil, fmt.Errorf("%w: %s: %w", runtime.ErrRecoveryLimit, h.GetWorkflowID(), res.err)
			}
			return nil, fmt.Errorf("run %s: %w", h.GetWorkflowID(), res.err)
		}
		return &runtime.Outcome{ID: h.GetWorkflowID(), Restarts: n, Output: res.out, Replayed: replayed}, nil
	}
}

// Step runs fn as a DBOS step of the workflow in ctx. An unsafe step is two
// steps: an intent step that records this process's epoch, then the call,
// whose body returns ErrInterrupted without acting when the recorded epoch
// is another process's. If the call had finished before a crash, DBOS
// returns its recorded output and the body never runs, so a finished call is
// never mistaken for an interrupted one.
func (r *Runtime) Step(ctx context.Context, name string, class runtime.Class, fn runtime.StepFunc) ([]byte, error) {
	dctx, ok := ctx.(transact.Context)
	if !ok {
		return nil, fmt.Errorf("step %s: ctx is not the workflow's context; pass the ctx the workflow was given", name)
	}
	var intent string
	switch class {
	case runtime.Safe:
	case runtime.Unsafe:
		var err error
		intent, err = transact.RunAsStep(dctx, func(context.Context) (string, error) {
			return r.epoch, nil
		}, transact.WithStepName(name+".intent"))
		if err != nil {
			return nil, fmt.Errorf("step %s intent: %w", name, err)
		}
	default:
		return nil, fmt.Errorf("step %s: unknown replay class %q", name, class)
	}
	executed := false
	rec, err := transact.RunAsStep(dctx, func(c context.Context) (record, error) {
		executed = true
		if class == runtime.Unsafe && intent != r.epoch {
			return record{Interrupted: true}, nil
		}
		out, usage, err := fn(c)
		return record{Output: out, Usage: usage}, err
	}, transact.WithStepName(name))
	// A step outside a workflow fails in RunAsStep, so id is only empty
	// when err is set, and then no child's spend is touched.
	id, _ := transact.GetWorkflowID(dctx)
	r.mu.Lock()
	// runAttempt already charged the child's journal before replay.
	if u, child := r.children[id]; !child || executed {
		r.usage = r.usage.Add(rec.Usage)
		if child {
			r.children[id] = u.Add(rec.Usage)
		}
	}
	r.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("step %s: %w", name, err)
	}
	if rec.Interrupted {
		return nil, fmt.Errorf("step %s: %w", name, runtime.ErrInterrupted)
	}
	return rec.Output, nil
}

// ChildRun runs the attempt workflow as a child with ID
// <workflow id>/<suffix>.
func (r *Runtime) ChildRun(ctx context.Context, suffix string, input []byte) (runtime.ChildResult, error) {
	dctx, ok := ctx.(transact.Context)
	if !ok {
		return nil, fmt.Errorf("child %s: ctx is not the workflow's context", suffix)
	}
	parent, err := transact.GetWorkflowID(dctx)
	if err != nil {
		return nil, fmt.Errorf("child %s: %w", suffix, err)
	}
	id := parent + "/" + strings.TrimPrefix(suffix, "/")
	r.attemptReady(id, true)
	h, err := transact.RunWorkflow(dctx, r.attempt, input, transact.WithWorkflowID(id))
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", id, err)
	}
	return func() ([]byte, error) {
		raw, err := h.GetResult()
		if err != nil {
			return nil, fmt.Errorf("run %s: %w", id, err)
		}
		var rec childRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, fmt.Errorf("read %s: %w", id, err)
		}
		r.mu.Lock()
		if _, ran := r.children[id]; !ran {
			// DBOS returned the result a dead process recorded, and the
			// child's steps never ran or replayed here.
			r.usage = r.usage.Add(rec.Usage)
		}
		delete(r.children, id)
		r.mu.Unlock()
		return rec.Output, nil
	}, nil
}

// DBOS can recover a pending child before the parent has booted its
// sandbox. Wait for the parent to reach this exact attempt so earlier
// steps replay in order and the new sandbox is ready for the child.
func (r *Runtime) attemptReady(id string, signal bool) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ready[id] == nil {
		r.ready[id] = make(chan struct{})
	}
	if signal {
		select {
		case <-r.ready[id]:
		default:
			close(r.ready[id])
		}
	}
	return r.ready[id]
}

// A stale attempt can return without replaying any of its model calls.
// Charge their recorded usage before the attempt can check the budget.
func (r *Runtime) attemptUsage(id string) (runtime.Usage, error) {
	var spent runtime.Usage
	steps, err := transact.GetWorkflowSteps(r.ctx, id, transact.WithStepsLoadOutput(true))
	if err != nil {
		return spent, fmt.Errorf("read attempt %s steps: %w", id, err)
	}
	for _, step := range steps {
		if strings.HasSuffix(step.StepName, ".intent") || step.Error != nil {
			continue
		}
		raw, ok := step.Output.(string)
		if !ok {
			return spent, fmt.Errorf("attempt %s step %d: unexpected output type %T", id, step.StepID, step.Output)
		}
		var rec struct {
			Usage runtime.Usage `json:"usage"`
		}
		if err := json.Unmarshal([]byte(raw), &rec); err != nil {
			return spent, fmt.Errorf("attempt %s step %d usage: %w", id, step.StepID, err)
		}
		spent = spent.Add(rec.Usage)
	}
	return spent, nil
}

// runAttempt records the total so a parent can recover it without running the body.
func (r *Runtime) runAttempt(c transact.Context, body runtime.Workflow, in []byte) ([]byte, error) {
	id, err := transact.GetWorkflowID(c)
	if err != nil {
		return nil, fmt.Errorf("attempt: %w", err)
	}
	select {
	case <-r.attemptReady(id, false):
	case <-c.Done():
		return nil, c.Err()
	case <-r.closing:
		return nil, context.Canceled
	}
	spent, err := r.attemptUsage(id)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.children[id] = spent
	r.usage = r.usage.Add(spent)
	r.mu.Unlock()
	out, err := body(c, in)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	spent = r.children[id]
	r.mu.Unlock()
	raw, err := json.Marshal(childRecord{Output: out, Usage: spent})
	if err != nil {
		return nil, fmt.Errorf("attempt %s: %w", id, err)
	}
	return raw, nil
}

// Recoveries is how many times the workflow running in ctx has been
// resumed after a crash. DBOS counts every start of a workflow, the first
// included, in its status's attempts.
func (r *Runtime) Recoveries(ctx context.Context) (int, error) {
	dctx, ok := ctx.(transact.Context)
	if !ok {
		return 0, errors.New("recoveries: ctx is not the workflow's context; pass the ctx the workflow was given")
	}
	id, err := transact.GetWorkflowID(dctx)
	if err != nil {
		return 0, fmt.Errorf("recoveries: %w", err)
	}
	h, err := transact.RetrieveWorkflow[[]byte](r.ctx, id)
	if err != nil {
		return 0, fmt.Errorf("recoveries: look up %s: %w", id, err)
	}
	st, err := h.GetStatus()
	if err != nil {
		return 0, fmt.Errorf("recoveries: status of %s: %w", id, err)
	}
	return max(st.Attempts-1, 0), nil
}

// PendingUnsafe checks completed siblings without recording a new step in
// the replay sequence. A stale child can finish before replaying its intent.
func (r *Runtime) PendingUnsafe(ctx context.Context, attempt int) ([]string, error) {
	dctx, ok := ctx.(transact.Context)
	if !ok {
		return nil, errors.New("pending unsafe steps: missing workflow context")
	}
	id, err := transact.GetWorkflowID(dctx)
	if err != nil {
		return nil, fmt.Errorf("pending unsafe steps: %w", err)
	}
	prefix, ok := strings.CutSuffix(id, "/a/"+strconv.Itoa(attempt))
	if !ok {
		return nil, errors.New("pending unsafe steps: unexpected attempt ID")
	}
	var pending []string
	for n := 1; n < attempt; n++ {
		steps, err := transact.GetWorkflowSteps(r.ctx, prefix+"/a/"+strconv.Itoa(n), transact.WithStepsLoadOutput(true))
		if err != nil {
			return nil, fmt.Errorf("read steps for attempt %d: %w", n, err)
		}
		for i, step := range steps {
			name, intent := strings.CutSuffix(step.StepName, ".intent")
			if !intent {
				continue
			}
			if i+1 == len(steps) || !completedCall(steps[i+1], step.StepID+1, name) {
				pending = append(pending, name)
			}
		}
	}
	return pending, nil
}

// An earlier recovery can itself have recorded an interruption. A matching
// step name alone does not prove the tool returned a result.
func completedCall(step transact.StepInfo, id int, name string) bool {
	if step.StepID != id || step.StepName != name || step.Error != nil {
		return false
	}
	raw, ok := step.Output.(string)
	var rec record
	return ok && json.Unmarshal([]byte(raw), &rec) == nil && !rec.Interrupted && len(rec.Output) > 0
}

// Usage is the spend recorded by every step this process has run or
// replayed, and by every attempt whose recorded result came back without
// its steps running here.
func (r *Runtime) Usage() runtime.Usage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.usage
}

// Epoch names this process boot.
func (r *Runtime) Epoch() string { return r.epoch }

// Close shuts DBOS down, which folds the -wal file back into the database.
func (r *Runtime) Close(context.Context) error {
	r.closeOnce.Do(func() { close(r.closing) })
	if err := transact.Shutdown(r.ctx, shutdownTimeout); err != nil {
		return fmt.Errorf("dbos runtime: shutdown: %w", err)
	}
	return nil
}

// Synthesise uses an independent workflow because the app may be waiting
// inside a tool step. A nested step would disrupt the tool's replay order.
func (r *Runtime) Synthesise(ctx context.Context, key, prompt string) ([]byte, error) {
	if r.synthesis == nil {
		return nil, errors.New("synthesis unavailable")
	}
	id := fmt.Sprintf("%s/synthesis/%x", key, sha256.Sum256([]byte(prompt)))
	h, err := transact.RunWorkflow(r.ctx, r.synthesis, []byte(prompt), transact.WithWorkflowID(id))
	if err != nil {
		return nil, fmt.Errorf("start synthesis: %w", err)
	}
	outcome, err := r.wait(ctx, h, 0, false)
	if err != nil {
		return nil, err
	}
	return outcome.Output, nil
}
