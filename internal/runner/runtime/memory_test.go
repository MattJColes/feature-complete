package runtime

import (
	"context"
	"testing"
)

func TestMemoryRunsStepsAndReplaysAFinishedRun(t *testing.T) {
	var m *Memory
	ran := 0
	var childID string
	m = NewMemory(Workflows{
		Run: func(ctx context.Context, in []byte) ([]byte, error) {
			for _, class := range []Class{Safe, Unsafe} {
				if _, err := m.Step(ctx, "s", class, func(context.Context) ([]byte, Usage, error) {
					ran++
					return nil, Usage{InputTokens: 5, ModelCalls: 1}, nil
				}); err != nil {
					return nil, err
				}
			}
			wait, err := m.ChildRun(ctx, "c/1/a/1", in)
			if err != nil {
				return nil, err
			}
			return wait()
		},
		Attempt: func(ctx context.Context, in []byte) ([]byte, error) {
			childID = WorkflowID(ctx)
			return append([]byte("attempt "), in...), nil
		},
	})
	first, err := m.Start(t.Context(), "fc/1/k", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first.Output) != "attempt x" || first.Replayed || ran != 2 {
		t.Errorf("first = %+v, ran %d", first, ran)
	}
	if childID != "fc/1/k/c/1/a/1" {
		t.Errorf("child ID = %q", childID)
	}
	if u := m.Usage(); u != (Usage{InputTokens: 10, ModelCalls: 2}) {
		t.Errorf("usage = %+v", u)
	}
	again, err := m.Start(t.Context(), "fc/1/k", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if !again.Replayed || string(again.Output) != "attempt x" || ran != 2 {
		t.Errorf("second start = %+v, ran %d", again, ran)
	}
	if m.Epoch() == "" || NewMemory(Workflows{}).Epoch() == m.Epoch() {
		t.Error("epochs are empty or shared")
	}
}

func TestMemoryNeedsItsWorkflows(t *testing.T) {
	m := NewMemory(Workflows{})
	if _, err := m.Start(t.Context(), "k", nil); err == nil {
		t.Error("started with no run workflow")
	}
	if _, err := m.ChildRun(t.Context(), "c/1/a/1", nil); err == nil {
		t.Error("ran a child with no attempt workflow")
	}
}

func TestUsageAdd(t *testing.T) {
	got := Usage{1, 2, 0.5, 1, 1}.Add(Usage{10, 20, 0.25, 2, 1})
	if got != (Usage{11, 22, 0.75, 3, 2}) {
		t.Errorf("Add = %+v", got)
	}
}
