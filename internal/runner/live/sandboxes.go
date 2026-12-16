package live

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// errStopping refuses a boot once fc-runner has begun to wait for its
// sandboxes to close.
var errStopping = errors.New("fc-runner is stopping, so it boots no new sandbox")

// Sandboxes counts the sandboxes a run has begun to boot and not yet
// finished closing, so fc-runner can wait for their removal before it
// exits. A stopped run cancels its workflow, whose goroutine then removes
// the sandbox; without the wait, the process exits part way through and
// leaves the rest behind. The zero value is ready to use, and a nil
// *Sandboxes counts nothing.
type Sandboxes struct {
	mu       sync.Mutex
	open     int
	stopping bool
	idle     chan struct{}
}

// begin counts one more sandbox and returns the func that ends it, which
// counts only its first call. It refuses once Wait has begun.
func (t *Sandboxes) begin() (func(), error) {
	if t == nil {
		return func() {}, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopping {
		return nil, errStopping
	}
	t.open++
	var once sync.Once
	return func() { once.Do(t.end) }, nil
}

func (t *Sandboxes) end() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.open--
	if t.open == 0 && t.idle != nil {
		close(t.idle)
		t.idle = nil
	}
}

// Wait refuses any new boot, then waits until every sandbox has finished
// closing or ctx is done. Its error says how many were still closing.
func (t *Sandboxes) Wait(ctx context.Context) error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	t.stopping = true
	if t.open == 0 {
		t.mu.Unlock()
		return nil
	}
	if t.idle == nil {
		t.idle = make(chan struct{})
	}
	idle := t.idle
	t.mu.Unlock()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		t.mu.Lock()
		n := t.open
		t.mu.Unlock()
		noun := "sandboxes were"
		if n == 1 {
			noun = "sandbox was"
		}
		return fmt.Errorf("%d %s still closing: %w", n, noun, ctx.Err())
	}
}
