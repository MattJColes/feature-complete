package run

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/stages/verdict"
)

// Selection limits exercise to Numbers. Intent must supply the complete
// corrected list. The host must validate the parent and stage only the
// retained criteria's cited evidence in an isolated child workspace.
type Selection struct {
	Numbers  []int
	Retained []contract.CriterionResult
	Items    []contract.EvidenceItem
}

// selectExercise partitions the full intent list before any sandbox starts.
// Keep the original attempt windows and proposals, never the saved decisions.
func (r *Runner) selectExercise(s *state) ([]verdict.CriterionRun, error) {
	sel := r.d.Selection
	chosen := make(map[int]bool)
	for _, n := range sel.Numbers {
		if n <= 0 || chosen[n] {
			return nil, fmt.Errorf("selection: invalid or repeated criterion number %d", n)
		}
		chosen[n] = true
	}
	if len(chosen) == 0 {
		return nil, errors.New("selection: no criteria selected")
	}
	retained := make(map[int]contract.CriterionResult)
	for _, prior := range sel.Retained {
		n := prior.Criterion.Number
		if _, ok := retained[n]; ok || chosen[n] {
			return nil, fmt.Errorf("selection: repeated criterion %d", n)
		}
		retained[n] = prior
	}
	var fresh, kept []verdict.CriterionRun
	for _, cr := range s.in.Criteria {
		c := cr.Criterion
		if chosen[c.Number] {
			fresh = append(fresh, cr)
			continue
		}
		prior, ok := retained[c.Number]
		if !ok || c.ID == "" || c.Number <= 0 || c.Expected == nil || !reflect.DeepEqual(c, prior.Criterion) {
			return nil, fmt.Errorf("selection: missing or changed retained criterion %q", c.ID)
		}
		attempt, err := priorAttempt(prior, s.in.StartedAt)
		if err != nil {
			return nil, err
		}
		cr.Attempt = attempt
		kept = append(kept, cr)
	}
	if len(fresh) != len(chosen) || len(kept) != len(retained) {
		return nil, errors.New("selection: unknown criteria")
	}
	if err := sel.validateItems(); err != nil {
		return nil, err
	}
	if err := r.d.Evidence.Commit(sel.Items); err != nil {
		return nil, fmt.Errorf("selection: retain evidence: %w", err)
	}
	s.in.Criteria = fresh
	return kept, nil
}

func priorAttempt(prior contract.CriterionResult, started time.Time) (*verdict.AttemptRun, error) {
	if len(prior.AttemptWindows) != 1 || prior.Attempts <= 0 {
		return nil, fmt.Errorf("selection: missing unique attempt for %s", prior.Criterion.ID)
	}
	w := prior.AttemptWindows[0]
	if w.Number != prior.Attempts || w.StartedAt.IsZero() || w.FinishedAt.Before(w.StartedAt) || w.FinishedAt.After(started) {
		return nil, fmt.Errorf("selection: invalid attempt window for %s", prior.Criterion.ID)
	}
	return &verdict.AttemptRun{Number: w.Number, Count: prior.Attempts, Start: w.StartedAt, End: w.FinishedAt, Proposed: prior.ProposedStatus, Reasoning: prior.Reasoning}, nil
}

func (sel *Selection) validateItems() error {
	items := make(map[string]contract.EvidenceItem)
	paths := make(map[string]bool)
	for _, it := range sel.Items {
		if _, exists := items[it.ID]; exists || paths[it.Path] {
			return fmt.Errorf("selection: duplicate evidence %q", it.ID)
		}
		paths[it.Path] = true
		items[it.ID] = it
	}
	for _, prior := range sel.Retained {
		if len(prior.EvidenceIDs) == 0 {
			return fmt.Errorf("selection: missing evidence for %s", prior.Criterion.ID)
		}
		w := prior.AttemptWindows[0]
		for _, id := range prior.EvidenceIDs {
			it, ok := items[id]
			if !ok || it.Source != capture.SourceTool || (it.Redaction != contract.RedactionApplied && it.Redaction != contract.RedactionNotNeeded) ||
				it.Stage != contract.StageExercise || it.CriterionID != prior.Criterion.ID || it.Attempt != w.Number ||
				it.CapturedAt.Before(w.StartedAt) || it.CapturedAt.After(w.FinishedAt) {
				return fmt.Errorf("selection: invalid evidence %q for %s", id, prior.Criterion.ID)
			}
			delete(items, id)
		}
	}
	if len(items) != 0 {
		return errors.New("selection: uncited evidence")
	}
	return nil
}
