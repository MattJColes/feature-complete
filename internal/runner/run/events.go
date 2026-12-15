package run

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Stream writes run events to fcx as NDJSON, one per line, numbered from 0.
// Events are progress only; fcx never takes the verdict from them. It is safe
// for concurrent use.
type Stream struct {
	mu     sync.Mutex
	w      io.Writer
	runKey string
	now    func() time.Time
	seq    int64
}

// NewStream writes run runKey's events to w, stamped by now.
func NewStream(w io.Writer, runKey string, now func() time.Time) *Stream {
	return &Stream{w: w, runKey: runKey, now: now}
}

// Emit writes one event.
func (s *Stream) Emit(_ context.Context, data contract.EventData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := contract.Event{
		ContractVersion: contract.Version,
		RunKey:          s.runKey,
		Seq:             s.seq,
		TS:              s.now().UTC(),
		Type:            data.EventType(),
		Data:            data,
	}
	s.seq++
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", e.Type, err)
	}
	if _, err := s.w.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write %s event: %w", e.Type, err)
	}
	return nil
}

// Seq is the number the next event will carry.
func (s *Stream) Seq() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seq
}
