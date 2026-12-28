package runtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
)

// Memory is a Runtime with no durability, for unit tests of the stages. It
// runs every step once, keeps finished runs in memory, and has no
// recovery: a crash loses everything.
type Memory struct {
	wf    Workflows
	epoch string

	mu    sync.Mutex
	usage Usage
	done  map[string][]byte
}

var _ Runtime = (*Memory)(nil)

// idKey carries the running workflow's ID in its ctx.
type idKey struct{}

// NewMemory returns an in-memory runtime for wf.
func NewMemory(wf Workflows) *Memory {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &Memory{wf: wf, epoch: hex.EncodeToString(b), done: map[string][]byte{}}
}

// Start runs the workflow, or returns its output if runKey already finished
// in this process.
func (m *Memory) Start(ctx context.Context, runKey string, input []byte) (*Outcome, error) {
	if m.wf.Run == nil {
		return nil, errors.New("runtime: no run workflow")
	}
	m.mu.Lock()
	out, ok := m.done[runKey]
	m.mu.Unlock()
	if ok {
		return &Outcome{ID: runKey, Output: out, Replayed: true}, nil
	}
	out, err := m.wf.Run(context.WithValue(ctx, idKey{}, runKey), input)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.done[runKey] = out
	m.mu.Unlock()
	return &Outcome{ID: runKey, Output: out}, nil
}

// Step runs fn. Unsafe steps run too: in memory nothing is ever resumed.
func (m *Memory) Step(ctx context.Context, _ string, _ Class, fn StepFunc) ([]byte, error) {
	out, usage, err := fn(ctx)
	m.mu.Lock()
	m.usage = m.usage.Add(usage)
	m.mu.Unlock()
	return out, err
}

// ChildRun runs the attempt workflow under <parent id>/<suffix>.
func (m *Memory) ChildRun(ctx context.Context, suffix string, input []byte) (ChildResult, error) {
	if m.wf.Attempt == nil {
		return nil, errors.New("runtime: no attempt workflow")
	}
	parent, _ := ctx.Value(idKey{}).(string)
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		defer close(done)
		out, err = m.wf.Attempt(context.WithValue(ctx, idKey{}, parent+"/"+suffix), input)
	}()
	return func() ([]byte, error) { <-done; return out, err }, nil
}

// Recoveries is always 0: in memory nothing is ever resumed.
func (m *Memory) Recoveries(context.Context) (int, error) { return 0, nil }

// PendingUnsafe is empty because an in-memory run cannot survive a crash.
func (m *Memory) PendingUnsafe(context.Context, int) ([]string, error) { return nil, nil }

// Usage is the spend of every step so far.
func (m *Memory) Usage() Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.usage
}

// Epoch names this runtime.
func (m *Memory) Epoch() string { return m.epoch }

// Close does nothing.
func (m *Memory) Close(context.Context) error { return nil }

// WorkflowID is the ID of the workflow running in ctx, for a Memory runtime.
func WorkflowID(ctx context.Context) string {
	id, _ := ctx.Value(idKey{}).(string)
	return id
}
