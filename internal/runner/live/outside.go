package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
)

// callLog is the gateway's control path as the session uses it.
type callLog interface {
	Scope(ctx context.Context, scope string) (int, error)
	Calls(ctx context.Context, since int) ([]deps.Call, int, error)
}

// outside turns the gateway's log into evidence, one network item per
// stretch of the run: boot, the sweep, each criterion attempt and the test
// audit. A nil *outside, for a session with no gateway, records nothing.
type outside struct {
	log callLog
	w   *capture.Writer
	// seen is the index of the first call no item holds yet.
	seen int
}

// begin starts a stretch: the gateway tags the calls after it with scope
// and starts its fake pairs' order again, as a clean page would.
func (o *outside) begin(ctx context.Context, scope string) error {
	if o == nil {
		return nil
	}
	if _, err := o.log.Scope(ctx, scope); err != nil {
		return fmt.Errorf("live: %w", err)
	}
	return nil
}

// flush records the calls since the last flush as one item under dir, such
// as ac-1/a1. It does not commit the item: the step that encloses the
// flush records it with the rest of its evidence, and the run commits
// them once that step is recorded, so a crash before the record leaves the
// file unindexed for the rerun to reclaim. It returns nil when there were
// none, or when the file was over its cap and left out: the writer lists
// that as dropped and the run warns of it.
func (o *outside) flush(ctx context.Context, dir string, stage contract.Stage, criterion string, attempt int) (*contract.EvidenceItem, error) {
	if o == nil {
		return nil, nil
	}
	calls, next, err := o.log.Calls(ctx, o.seen)
	if err != nil {
		return nil, fmt.Errorf("live: read the gateway's log: %w", err)
	}
	o.seen = next
	if len(calls) == 0 {
		return nil, nil
	}
	raw, err := json.MarshalIndent(deps.Log{Scope: dir, Calls: calls}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("live: encode the outside calls: %w", err)
	}
	zero := 0
	alt := fmt.Sprintf("The app's %d outside calls during %s, as the gateway answered them", len(calls), dir)
	if criterion != "" {
		alt = fmt.Sprintf("The app's %d outside calls during attempt %d of %s, as the gateway answered them", len(calls), attempt, criterion)
	}
	item, err := o.w.Write(ctx, path.Join(dir, deps.EvidenceFile), raw, capture.Meta{
		Kind: contract.EvidenceNetwork, Subkind: deps.EvidenceSubkind, MediaType: "application/json",
		CriterionID: criterion, Attempt: attempt, Stage: stage, Source: capture.SourceTool, Tool: "gateway",
		Alt: alt, RequestsCompleted: &zero,
	})
	if errors.Is(err, capture.ErrDropped) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("live: %w", err)
	}
	return &item, nil
}
