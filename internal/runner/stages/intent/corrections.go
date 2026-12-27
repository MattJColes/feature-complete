package intent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/core/injection"
)

const correctionSystem = blocksPreamble + `

The INTENT block contains author corrections in order. Return one criterion for each entry in that order. Copy given, when, then and surface exactly. Do not split, merge or rewrite them. Only expected will be used from each matching entry.
` + observationInstructions

// A correction already has an agreed list. Do not reclassify the change,
// regenerate the list or let a previous outcome steer the new observation.
func correct(ctx context.Context, s Stage, req contract.Request, numbers []int) (Outcome, error) {
	out := Outcome{Class: Runtime}
	criteria := slices.Clone(req.Criteria)
	selected, err := correctionRows(criteria, numbers, &req.Manifest)
	if err != nil {
		return out, err
	}
	rows := make([]contract.Criterion, 0, len(selected))
	for _, i := range selected {
		c := criteria[i]
		c.Expected = nil
		c.Quote = ""
		// JSON escapes can split a secret before the writer recognises it.
		// A redacted edit cannot be echoed exactly, so stop before sending it.
		for _, field := range []string{c.ID, c.Given, c.When, c.Then, string(c.Surface), c.Risk, c.Source, c.Route, c.Role} {
			if s.Evidence.Redact(field) != field {
				return out, fmt.Errorf("intent: correction %d requires redaction", c.Number)
			}
		}
		rows = append(rows, c)
		criteria[i].Expected = &contract.Expectation{Kind: "unsupported"}
	}
	if err := validate(criteria); err != nil {
		return out, err
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return out, fmt.Errorf("intent: encode corrections: %w", err)
	}
	payload := string(raw)
	if s.Evidence.Redact(payload) != payload {
		return out, errors.New("intent: correction payload requires redaction")
	}
	prompt := injection.Wrap(injection.Intent, payload)
	replies, usage, err := propose(ctx, s.Model, req.Model.Model, correctionSystem, prompt)
	out.spent(req.Model.Model, usage)
	if err != nil {
		return out, err
	}
	if len(replies) != len(rows) {
		return out, errors.New("intent: correction reply changed the number of criteria")
	}
	for j, p := range replies {
		c := rows[j]
		if c.Given != p.Given || c.When != p.When || c.Then != p.Then || c.Surface != p.Surface || !supportsObservation(c.Surface, p.Expected) {
			return out, fmt.Errorf("intent: correction %d lacks an exact match and supported outcome", c.Number)
		}
		criteria[selected[j]].Expected = p.Expected
	}
	out.Criteria = criteria
	return emitCriteria(ctx, s.Events, out)
}

func correctionRows(criteria []contract.Criterion, numbers []int, m *contract.Manifest) ([]int, error) {
	requested := make(map[int]bool)
	for _, n := range numbers {
		if n <= 0 || requested[n] {
			return nil, fmt.Errorf("intent: invalid or repeated correction %d", n)
		}
		requested[n] = true
	}
	var rows []int
	for i, c := range criteria {
		if c.Number != i+1 || c.ID != fmt.Sprintf("ac-%d", c.Number) || !m.SurfaceOn(c.Surface) {
			return nil, fmt.Errorf("intent: invalid or disabled criterion %d", c.Number)
		}
		if !requested[c.Number] {
			continue
		}
		if c.EditedByAuthor == nil || !*c.EditedByAuthor {
			return nil, fmt.Errorf("intent: criterion %d was not edited", c.Number)
		}
		rows = append(rows, i)
		delete(requested, c.Number)
	}
	if len(requested) != 0 {
		return nil, errors.New("intent: correction missing from supplied criteria")
	}
	return rows, nil
}

func supportsObservation(surface contract.Surface, e *contract.Expectation) bool {
	if e == nil {
		return false
	}
	switch evidencefacts.ObservationKind(e.Kind) {
	case evidencefacts.ExchangeKind:
		return surface == contract.SurfaceAPI
	case evidencefacts.PropertyKind, evidencefacts.SnapshotKind:
		return surface == contract.SurfaceUI
	case evidencefacts.TranscriptKind:
		return surface == contract.SurfaceCLI
	default:
		return false
	}
}
