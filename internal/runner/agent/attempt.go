package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// DefaultMaxAttempts is how many times a criterion is started on a fresh
// sandbox before the run gives up on it. A default to tune.
const DefaultMaxAttempts = 3

// sandboxStep is an attempt's first step. It records the sandbox the
// attempt began on.
const sandboxStep = "sandbox"

// AttemptResult is what one attempt workflow returns.
type AttemptResult struct {
	Attempt int `json:"attempt"`
	// Stale is true when the attempt began on a sandbox that has since gone,
	// so it stopped without acting.
	Stale   bool     `json:"stale,omitempty"`
	Outcome *Outcome `json:"outcome,omitempty"`
}

// Attempt is the body of one criterion attempt. Its first step records
// sandboxEpoch, which names the sandbox the app runs in now. On a resume that
// step replays the epoch it first recorded; if that sandbox has gone, so has
// the state the attempt built, and the attempt stops as stale. Its evidence
// stays committed, outside the next attempt's window.
func Attempt(ctx context.Context, cfg Config, env *tools.Env, featureMap, sandboxEpoch string) (AttemptResult, error) {
	return attempt(ctx, cfg, env, sandboxEpoch, func(ctx context.Context) (Outcome, error) {
		return Loop(ctx, cfg, env, featureMap)
	})
}

// attempt records epoch as the attempt's first step and runs body only when
// the recorded epoch is still the current one.
func attempt(ctx context.Context, cfg Config, env *tools.Env, epoch string,
	body func(context.Context) (Outcome, error),
) (AttemptResult, error) {
	recorded, err := cfg.Runtime.Step(ctx, sandboxStep, runtime.Safe,
		func(context.Context) ([]byte, runtime.Usage, error) {
			return []byte(epoch), runtime.Usage{}, nil
		})
	if err != nil {
		return AttemptResult{}, fmt.Errorf("agent: %w", err)
	}
	if string(recorded) != epoch {
		return AttemptResult{Attempt: env.Attempt, Stale: true}, nil
	}
	out, err := body(ctx)
	if err != nil {
		return AttemptResult{}, err
	}
	return AttemptResult{Attempt: env.Attempt, Outcome: &out}, nil
}

// Batch keeps the children of isolated criteria in durable launch order.
// Use a fresh batch per group and call each returned waiter once, in order.
type Batch struct {
	queue []func()
}

// StartAttempts launches the first child immediately. A stale child starts
// its replacement at the back of the queue, so other stale criteria get
// their own replacements before the workflow waits on the new children.
func (b *Batch) StartAttempts(ctx context.Context, rt runtime.Runtime, number, maxAttempts int,
	input func(attempt int) ([]byte, error),
) (func() (AttemptResult, error), error) {
	if maxAttempts < 1 {
		return nil, errors.New("agent: max attempts must be at least 1")
	}
	start := func(k int) (runtime.ChildResult, error) {
		in, err := input(k)
		if err != nil {
			return nil, fmt.Errorf("agent: attempt %d input: %w", k, err)
		}
		wait, err := rt.ChildRun(ctx, fmt.Sprintf("c/%d/a/%d", number, k), in)
		if err != nil {
			return nil, fmt.Errorf("agent: criterion %d attempt %d: %w", number, k, err)
		}
		return wait, nil
	}
	wait, err := start(1)
	if err != nil {
		return nil, err
	}
	k := 1
	next := func() (AttemptResult, error) {
		raw, err := wait()
		if err != nil {
			return AttemptResult{}, fmt.Errorf("agent: criterion %d attempt %d: %w", number, k, err)
		}
		var res AttemptResult
		if err := json.Unmarshal(raw, &res); err != nil {
			return AttemptResult{}, fmt.Errorf("agent: criterion %d attempt %d: %w", number, k, err)
		}
		if !res.Stale {
			return res, nil
		}
		if k == maxAttempts {
			return AttemptResult{}, fmt.Errorf("agent: criterion %d: every one of %d attempts began on a sandbox that went stale", number, maxAttempts)
		}
		k++
		wait, err = start(k)
		if err != nil {
			return AttemptResult{}, err
		}
		return res, nil
	}
	var result AttemptResult
	var advance func()
	advance = func() {
		result, err = next()
		if err == nil && result.Stale {
			b.queue = append(b.queue, advance)
		} else {
			advance = nil
		}
	}
	b.queue = append(b.queue, advance)
	return func() (AttemptResult, error) {
		for advance != nil {
			step := b.queue[0]
			b.queue = b.queue[1:]
			step()
		}
		return result, err
	}, nil
}
