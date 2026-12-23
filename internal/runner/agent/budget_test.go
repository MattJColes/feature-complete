package agent_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// ticker is a fake clock: each reading moves it on by step.
type ticker struct {
	mu    sync.Mutex
	now   time.Time
	step  time.Duration
	reads int
}

func (c *ticker) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	c.now = c.now.Add(c.step)
	return c.now
}

// kept keeps each step's output by name, as a durable runtime would.
type kept struct {
	runtime.Runtime
	outputs         map[string]string
	interruptBefore string
}

func (r *kept) Step(ctx context.Context, name string, class runtime.Class, fn runtime.StepFunc) ([]byte, error) {
	if name == r.interruptBefore {
		return nil, runtime.ErrInterrupted
	}
	out, err := r.Runtime.Step(ctx, name, class, fn)
	if err == nil {
		r.outputs[name] = string(out)
	}
	return out, err
}

func httpTurns(n int) [][]model.ToolCall {
	var turns [][]model.ToolCall
	for range n {
		turns = append(turns, []model.ToolCall{use("http", `{"url": "/api/invoices"}`)})
	}
	return append(turns, []model.ToolCall{
		use("propose", `{"status": "verified", "evidence_ids": ["{{first}}"], "reasoning": "it answered"}`),
	})
}

// The clock passes max_minutes after turn 2. The attempt stops before turn
// 3, keeps what it recorded, and ends unverified naming the budget, even
// though the model would have gone on to propose verified.
func TestTheTimeLimitStopsAnAttemptBeforeItsNextTurn(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, m, rt := setup(t, a.srv.URL, httpTurns(4)...)
	start := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	clock := &ticker{now: start, step: 25 * time.Second}
	cfg.Limit = budget.Limit{Budget: budget.Budget{MaxMinutes: 1}, Started: start, Now: clock.Now}

	out, err := agent.Loop(t.Context(), cfg, env, "")
	if err != nil {
		t.Fatal(err)
	}
	p := out.Proposal
	if p.Status != contract.StatusUnverified || p.Reason != "budget_exhausted" ||
		!strings.Contains(p.Reasoning, "before turn 3") || !strings.Contains(p.Reasoning, "budget.max_minutes") {
		t.Errorf("proposal = %+v", p)
	}
	if !strings.Contains(out.Stopped, "budget.max_minutes") {
		t.Errorf("stopped = %q, want the budget named", out.Stopped)
	}
	if did := "Tool calls: http 2. Tool errors: 0. Rejected proposals: 0. Turns with no tool call: 0."; !strings.HasSuffix(p.Reasoning, did) {
		t.Errorf("reasoning = %q, want it to end with what the attempt did: %q", p.Reasoning, did)
	}
	if out.Turns != 2 || len(m.sent) != 2 || len(out.Items) != 2 {
		t.Errorf("turns %d, model calls %d, items %d; want 2 of each", out.Turns, len(m.sent), len(out.Items))
	}
	want := []string{
		"turn-01/budget safe", "turn-01/model safe", "turn-01/call-1/http safe",
		"turn-02/budget safe", "turn-02/model safe", "turn-02/call-1/http safe",
		"turn-03/budget safe",
	}
	if strings.Join(rt.names, "|") != strings.Join(want, "|") {
		t.Errorf("steps = %v\nwant %v", rt.names, want)
	}
}

// Spend reaches max_usd after turn 2, so the attempt stops before turn 3.
func TestTheMoneyLimitStopsAnAttemptBeforeItsNextTurn(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, m, _ := setup(t, a.srv.URL, httpTurns(4)...)
	cfg.ModelName = "claude-haiku-5-5" // each turn costs (100*0.10+10*0.50)/1e6
	perTurn := (100*0.10 + 10*0.50) / 1e6
	cfg.Limit = budget.Limit{Budget: budget.Budget{MaxUSD: 1.5 * perTurn}}

	out, err := agent.Loop(t.Context(), cfg, env, "")
	if err != nil {
		t.Fatal(err)
	}
	p := out.Proposal
	if p.Status != contract.StatusUnverified || p.Reason != "budget_exhausted" ||
		!strings.Contains(p.Reasoning, "before turn 3") || !strings.Contains(p.Reasoning, "budget.max_usd") {
		t.Errorf("proposal = %+v", p)
	}
	if out.Turns != 2 || len(m.sent) != 2 {
		t.Errorf("turns %d, model calls %d; want 2", out.Turns, len(m.sent))
	}
}

// Inside the budget the check changes nothing: the model's proposal stands.
func TestAnAttemptInsideItsBudgetEndsAsProposed(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, _ := setup(t, a.srv.URL, httpTurns(1)...)
	start := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	clock := &ticker{now: start, step: time.Second}
	cfg.Limit = budget.Limit{Budget: budget.Budget{MaxMinutes: 25, MaxUSD: 5}, Started: start, Now: clock.Now}
	out, err := agent.Loop(t.Context(), cfg, env, "")
	if err != nil {
		t.Fatal(err)
	}
	if out.Proposal.Status != contract.StatusVerified || out.Proposal.Reason != "proposed" || out.Stopped != "" {
		t.Errorf("outcome = %+v", out)
	}
	if clock.reads != 2 {
		t.Errorf("the clock was read %d times, want once before each of 2 turns", clock.reads)
	}
}

// A time limit with no start time cannot be checked, so it is an error,
// not a run that stops at once or never.
func TestATimeLimitNeedsTheRunsStart(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, _ := setup(t, a.srv.URL, httpTurns(1)...)
	cfg.Limit = budget.Limit{Budget: budget.Budget{MaxMinutes: 25}}
	if _, err := agent.Loop(t.Context(), cfg, env, ""); err == nil || !strings.Contains(err.Error(), "start") {
		t.Errorf("err = %v, want one about the run's start time", err)
	}
}

// The runner crashes after turn 2 and resumes when the clock is already
// past max_minutes. Turns 1 and 2 replay their recorded readings, which
// were inside the budget, so the resumed attempt does not stop early on
// them: it stops before turn 3, where a fresh reading is taken.
func TestAResumedAttemptStopsAtTheSameTurn(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, _ := setup(t, a.srv.URL, httpTurns(4)...)
	start := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	clock := &ticker{now: start, step: 10 * time.Second}
	cfg.Limit = budget.Limit{Budget: budget.Budget{MaxMinutes: 1}, Started: start, Now: clock.Now}
	rec := &kept{Runtime: cfg.Runtime, outputs: map[string]string{}}
	first := cfg
	first.Runtime = rec
	rec.interruptBefore = "turn-03/budget"
	if _, err := agent.Loop(t.Context(), first, env, ""); !errors.Is(err, runtime.ErrInterrupted) {
		t.Fatalf("expected interruption before turn 3, got %v", err)
	}
	if len(rec.outputs) != 6 {
		t.Fatalf("first pass recorded %d steps", len(rec.outputs))
	}

	late := &ticker{now: start.Add(2 * time.Minute), step: time.Second}
	resumed := cfg
	resumed.Limit.Now = late.Now
	m := &scripted{turns: httpTurns(4)}
	resumed.Model = m
	resumed.Runtime = &replayed{Runtime: runtime.NewMemory(runtime.Workflows{}), recorded: rec.outputs}
	out, err := agent.Loop(t.Context(), resumed, env, "")
	if err != nil {
		t.Fatal(err)
	}
	if out.Turns != 2 || out.Proposal.Reason != "budget_exhausted" || !strings.Contains(out.Proposal.Reasoning, "before turn 3") {
		t.Errorf("outcome = %+v, want a stop before turn 3", out)
	}
	if len(m.sent) != 0 || late.reads != 1 {
		t.Errorf("model calls %d, clock reads %d; want the recorded turns replayed and one fresh reading", len(m.sent), late.reads)
	}
	if len(out.Items) != 2 {
		t.Errorf("items = %d, want the recorded evidence kept", len(out.Items))
	}
}

// Replayed in full, an attempt the budget stopped reads no clock at all
// and ends the same way.
func TestAFullReplayReadsNoClock(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, _ := setup(t, a.srv.URL, httpTurns(4)...)
	start := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	cfg.Limit = budget.Limit{Budget: budget.Budget{MaxMinutes: 1}, Started: start,
		Now: (&ticker{now: start, step: 25 * time.Second}).Now}
	full := &kept{Runtime: cfg.Runtime, outputs: map[string]string{}}
	again := cfg
	again.Runtime = full
	want, err := agent.Loop(t.Context(), again, env, "")
	if err != nil {
		t.Fatal(err)
	}
	never := &ticker{now: start}
	replay := cfg
	replay.Runtime = &replayed{Runtime: runtime.NewMemory(runtime.Workflows{}), recorded: full.outputs}
	replay.Model = &scripted{}
	replay.Limit.Now = never.Now
	got, err := agent.Loop(t.Context(), replay, env, "")
	if err != nil {
		t.Fatal(err)
	}
	if never.reads != 0 || got.Turns != want.Turns || got.Proposal.Reasoning != want.Proposal.Reasoning || got.Stopped != want.Stopped {
		t.Errorf("replay read the clock %d times and ended %+v, want %+v", never.reads, got, want)
	}
}
