package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// replayed is a runtime whose named steps come back with recorded output,
// as a resume replays them, without running their bodies.
type replayed struct {
	runtime.Runtime
	recorded map[string]string
}

func (r *replayed) Step(ctx context.Context, name string, class runtime.Class, fn runtime.StepFunc) ([]byte, error) {
	if out, ok := r.recorded[name]; ok {
		return []byte(out), nil
	}
	return r.Runtime.Step(ctx, name, class, fn)
}

func TestAnAttemptRecordsItsSandboxFirst(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, rt := setup(t, a.srv.URL,
		[]model.ToolCall{use("propose", `{"status": "unverified", "evidence_ids": [], "reasoning": "nothing to see"}`)},
	)
	res, err := agent.Attempt(t.Context(), cfg, env, "", "box-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Stale || res.Attempt != 1 || res.Outcome == nil || res.Outcome.Proposal.Status != contract.StatusUnverified {
		t.Errorf("result = %+v", res)
	}
	if len(rt.names) == 0 || rt.names[0] != "sandbox safe" {
		t.Errorf("the sandbox epoch must be the attempt's first step, steps = %v", rt.names)
	}
}

func TestAnAttemptFromAnOldSandboxIsStale(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, m, _ := setup(t, a.srv.URL)
	cfg.Runtime = &replayed{Runtime: cfg.Runtime, recorded: map[string]string{"sandbox": "box-1"}}
	res, err := agent.Attempt(t.Context(), cfg, env, "", "box-2")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stale || res.Outcome != nil || len(m.sent) != 0 || a.posts.Load() != 0 {
		t.Errorf("a stale attempt stops before the model or the app is touched: %+v", res)
	}
}

// children answers ChildRun from a script keyed by suffix.
type children struct {
	runtime.Runtime
	answers map[string]agent.AttemptResult
	runs    []string
	waits   []string
	inputs  []string
}

func (c *children) ChildRun(_ context.Context, suffix string, input []byte) (runtime.ChildResult, error) {
	c.runs = append(c.runs, suffix)
	c.inputs = append(c.inputs, string(input))
	res, ok := c.answers[suffix]
	if !ok {
		return nil, fmt.Errorf("no answer for %s", suffix)
	}
	return func() ([]byte, error) { c.waits = append(c.waits, suffix); return json.Marshal(res) }, nil
}

func TestAStaleAttemptStartsTheNext(t *testing.T) {
	done := agent.AttemptResult{Attempt: 2, Outcome: &agent.Outcome{Proposal: agent.Proposal{Status: contract.StatusFailed}}}
	rt := &children{answers: map[string]agent.AttemptResult{
		"c/3/a/1": {Attempt: 1, Stale: true},
		"c/3/a/2": done,
	}}
	input := func(n int) ([]byte, error) { return fmt.Appendf(nil, "attempt %d", n), nil }
	attempts := func(rt runtime.Runtime, number, maxAttempts int, input func(int) ([]byte, error)) (agent.AttemptResult, error) {
		var batch agent.Batch
		wait, err := batch.StartAttempts(t.Context(), rt, number, maxAttempts, input)
		if err != nil {
			return agent.AttemptResult{}, err
		}
		return wait()
	}
	res, err := attempts(rt, 3, agent.DefaultMaxAttempts, input)
	if err != nil {
		t.Fatal(err)
	}
	if res.Attempt != 2 || res.Outcome.Proposal.Status != contract.StatusFailed {
		t.Errorf("result = %+v", res)
	}
	if strings.Join(rt.runs, " ") != "c/3/a/1 c/3/a/2" || strings.Join(rt.inputs, "|") != "attempt 1|attempt 2" {
		t.Errorf("runs = %v, inputs = %v", rt.runs, rt.inputs)
	}

	always := &children{answers: map[string]agent.AttemptResult{
		"c/3/a/1": {Attempt: 1, Stale: true}, "c/3/a/2": {Attempt: 2, Stale: true},
	}}
	if _, err := attempts(always, 3, 2, input); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Errorf("a sandbox that keeps dying ends the criterion with an error, got %v", err)
	}
	if _, err := attempts(always, 3, 0, input); err == nil || !strings.Contains(err.Error(), "at least 1") {
		t.Errorf("max attempts below 1 is an error, got %v", err)
	}
	last := &children{answers: map[string]agent.AttemptResult{"c/3/a/1": {Attempt: 1, Stale: true}, "c/3/a/2": done}}
	if res, err := attempts(last, 3, 2, input); err != nil || res.Attempt != 2 {
		t.Errorf("the last allowed attempt still runs: %+v, %v", res, err)
	}
}

func TestBatchWaitsInLaunchOrderAcrossRepeatedRecovery(t *testing.T) {
	rt := &children{answers: map[string]agent.AttemptResult{
		"c/1/a/1": {Attempt: 1, Stale: true}, "c/2/a/1": {Attempt: 1, Stale: true},
		"c/1/a/2": {Attempt: 2, Stale: true}, "c/2/a/2": {Attempt: 2},
		"c/1/a/3": {Attempt: 3},
	}}
	var batch agent.Batch
	input := func(int) ([]byte, error) { return nil, nil }
	first, err := batch.StartAttempts(t.Context(), rt, 1, 3, input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := batch.StartAttempts(t.Context(), rt, 2, 3, input)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := first(); err != nil || got.Attempt != 3 {
		t.Fatalf("first: %+v, %v", got, err)
	}
	if got, err := second(); err != nil || got.Attempt != 2 {
		t.Fatalf("second: %+v, %v", got, err)
	}
	const want = "c/1/a/1 c/2/a/1 c/1/a/2 c/2/a/2 c/1/a/3"
	if strings.Join(rt.runs, " ") != want || strings.Join(rt.waits, " ") != want {
		t.Errorf("launch order %v, wait order %v, want both %s", rt.runs, rt.waits, want)
	}
}

func TestTheLoopCommitsWhatItRecorded(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, _ := setup(t, a.srv.URL,
		[]model.ToolCall{use("http", `{"url": "/api/invoices"}`)},
		[]model.ToolCall{use("propose", `{"status": "unverified", "evidence_ids": [], "reasoning": "done"}`)},
	)
	dir := t.TempDir()
	w, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	env.Evidence = w
	if _, err := agent.Loop(t.Context(), cfg, env, ""); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	resumed, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resumed.Close() }()
	if items := resumed.Index().Items; len(items) != 1 || items[0].Subkind != "exchange" {
		t.Errorf("a resumed writer holds the exchange a finished step recorded: %+v", items)
	}
}

func TestAUIAttemptFromADeadProcessIsStaleOnTheSameSandbox(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, m, _ := setup(t, a.srv.URL)
	env.Criterion.Surface = contract.SurfaceUI
	// The browser context died with the process that began the attempt.
	cfg.Runtime = &replayed{Runtime: cfg.Runtime, recorded: map[string]string{"sandbox": "box-1/0123456789abcdef"}}
	res, err := agent.UIAttempt(t.Context(), cfg, env, "", "box-1", agent.UI{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stale || len(m.sent) != 0 {
		t.Errorf("result = %+v", res)
	}
}

// recording runs each step's body, keeps what it returned, and hands back
// "other" for the sandbox step, as a replay from another process would.
type recording struct {
	runtime.Runtime
	sandbox string
}

func (r *recording) Step(ctx context.Context, name string, class runtime.Class, fn runtime.StepFunc) ([]byte, error) {
	out, err := r.Runtime.Step(ctx, name, class, fn)
	if name == "sandbox" {
		r.sandbox = string(out)
		return []byte("other"), err
	}
	return out, err
}

func TestAUIAttemptRecordsTheProcessWithTheSandbox(t *testing.T) {
	a := newVoidApp(t)
	cfg, env, _, _ := setup(t, a.srv.URL)
	rec := &recording{Runtime: cfg.Runtime}
	cfg.Runtime = rec
	if _, err := agent.UIAttempt(t.Context(), cfg, env, "", "box-1", agent.UI{}); err != nil {
		t.Fatal(err)
	}
	if want := "box-1/" + rec.Epoch(); rec.sandbox != want || rec.Epoch() == "" {
		t.Errorf("recorded %q, want %q", rec.sandbox, want)
	}
}
