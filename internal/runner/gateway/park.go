package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/deps"
)

// Pending carries a redacted request. A zero ID means the poll expired.
type Pending struct {
	ID   uint64
	Call deps.Call
}

type resolution struct {
	ID     uint64
	Answer deps.Answer
}

// EnableSynthesis tells the gateway a runner is ready to handle misses.
func (c *Client) EnableSynthesis(ctx context.Context) error {
	return c.do(ctx, http.MethodPut, "synthesis", nil, nil)
}

// Next waits for a parked request, or a poll timeout.
func (c *Client) Next(ctx context.Context) (Pending, error) {
	var p Pending
	err := c.do(ctx, http.MethodGet, "pending", nil, &p)
	return p, err
}

// Resolve releases one parked request. An empty answer refuses it.
func (c *Client) Resolve(ctx context.Context, id uint64, answer deps.Answer) error {
	data, err := json.Marshal(resolution{id, answer})
	if err != nil {
		return fmt.Errorf("gateway resolve: %w", err)
	}
	return c.do(ctx, http.MethodPost, "resolve", data, nil)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	var in resolution
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&in); err != nil {
		http.Error(w, "invalid reply", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	ch := s.waiting[in.ID]
	delete(s.waiting, in.ID)
	s.mu.Unlock()
	if ch != nil {
		ch <- in.Answer
	}
	w.WriteHeader(http.StatusNoContent)
}

// Bound both the number of parked requests and the wait if the runner dies.
func (s *Server) park(ctx context.Context, call deps.Call) deps.Answer {
	s.mu.Lock()
	if s.waiting == nil || len(s.waiting) >= 16 {
		s.mu.Unlock()
		return deps.Answer{}
	}
	call.Scope = s.scope
	s.serial++
	id := s.serial
	ch := make(chan deps.Answer, 1)
	s.waiting[id] = ch
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.waiting, id); s.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	select {
	case s.pending <- Pending{id, call}:
	case <-ctx.Done():
		return deps.Answer{}
	}
	select {
	case answer := <-ch:
		return answer
	case <-ctx.Done():
		return deps.Answer{}
	}
}
