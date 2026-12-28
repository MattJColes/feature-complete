package runtime

import (
	"context"
	"errors"
)

// Class is a step's replay class (ADR 0007).
type Class string

const (
	// Safe steps may run again when a run resumes, such as a screenshot.
	Safe Class = "safe"
	// Unsafe steps change app state, such as submitting a form. One that was
	// interrupted is never run again.
	Unsafe Class = "unsafe"
)

// ErrInterrupted is what an unsafe step returns when it began in a process
// that died. Its effect is unknown, so it is not repeated.
var ErrInterrupted = errors.New("interrupted: an unsafe step began in a process that died and is never repeated")

// ErrRecoveryLimit means the run crashed more times than the recovery limit
// allows. fc-runner exits 3 naming the limit on stderr, and fcx ends the run
// not_runnable with reason sandbox_unavailable.
var ErrRecoveryLimit = errors.New("the run passed its recovery limit")

// MaxRecoveryAttempts is how many times a crashed run is resumed before it
// is given up. A default to tune (DBOS's own default is 100).
const MaxRecoveryAttempts = 5

// Usage is model spend recorded by steps. It is summed from recorded
// outputs, so a resumed run still counts what it spent before the crash.
// UnpricedCalls counts attempts without a usable cost or estimate, including
// failed requests with no usage report. Their spend is not in CostUSD.
type Usage struct {
	InputTokens   int64   `json:"input_tokens,omitempty"`
	OutputTokens  int64   `json:"output_tokens,omitempty"`
	CostUSD       float64 `json:"cost_usd,omitempty"`
	ModelCalls    int     `json:"model_calls,omitempty"`
	UnpricedCalls int     `json:"unpriced_calls,omitempty"`
}

// Add returns u plus o.
func (u Usage) Add(o Usage) Usage {
	return Usage{
		InputTokens:   u.InputTokens + o.InputTokens,
		OutputTokens:  u.OutputTokens + o.OutputTokens,
		CostUSD:       u.CostUSD + o.CostUSD,
		ModelCalls:    u.ModelCalls + o.ModelCalls,
		UnpricedCalls: u.UnpricedCalls + o.UnpricedCalls,
	}
}

// StepFunc does one step's work and returns the output to record and the
// model usage it spent.
type StepFunc func(ctx context.Context) ([]byte, Usage, error)

// Workflow is the body of a run or of a criterion attempt. It must call the
// same steps in the same order every time it runs, because a resumed run
// replays recorded steps by their position. It must pass the ctx it was
// given to Step and ChildRun.
type Workflow func(ctx context.Context, input []byte) ([]byte, error)

// Workflows are the two bodies a runtime runs.
type Workflows struct {
	// Run is the whole run, started under the run key.
	Run Workflow
	// Attempt is one criterion attempt, started with ChildRun.
	Attempt Workflow
}

// Outcome is how a run ended.
type Outcome struct {
	// ID is the workflow ID it finished under: the run key, or the run key
	// with /r/<n> after a runner version change.
	ID string
	// Restarts is n in /r/<n>, or 0.
	Restarts int
	Output   []byte
	// Replayed is true when the run had already finished and its recorded
	// output was returned without running anything.
	Replayed bool
}

// ChildResult waits for a started child. Call it once, in launch order,
// so durable workflow operations replay in the same order.
type ChildResult func() ([]byte, error)

// Runtime runs a workflow durably, keyed by the run key. Nothing outside
// its adapter package knows which engine is underneath.
type Runtime interface {
	// Start runs runKey's workflow, resumes it, or returns its recorded
	// result if it finished.
	Start(ctx context.Context, runKey string, input []byte) (*Outcome, error)
	// Step runs fn as a recorded step of the workflow running in ctx.
	Step(ctx context.Context, name string, class Class, fn StepFunc) ([]byte, error)
	// ChildRun starts a criterion attempt as a child workflow with ID
	// <workflow id>/<suffix>, such as c/1/a/2.
	ChildRun(ctx context.Context, suffix string, input []byte) (ChildResult, error)
	// Recoveries is how many times the workflow running in ctx has been
	// resumed after the process running it died: 0 on its first run.
	Recoveries(ctx context.Context) (int, error)
	// PendingUnsafe names unsafe steps left unresolved by earlier attempts
	// of this criterion, including recorded interruptions.
	PendingUnsafe(ctx context.Context, attempt int) ([]string, error)
	// Usage is the model spend recorded so far.
	Usage() Usage
	// Epoch names this process boot. An unsafe step whose intent carries
	// another epoch was interrupted.
	Epoch() string
	// Close stops the runtime.
	Close(ctx context.Context) error
}
