package artifact

import (
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/host/slash"
)

// RecheckCorrection checks a child against the authenticated parent's
// exact documents and the approved edit. The caller must still check the
// live receipt, inputs and publication claim before posting.
func RecheckCorrection(dir string, gate Gate, parent *Bundle, body string) (*Trusted, error) {
	if parent == nil {
		return nil, fmt.Errorf("missing correction parent")
	}
	var prior *Bundle
	var err error
	if parent.record != nil {
		prior, err = OpenRecordedParent(parent.dir, gate, parent.record.RunKey, parent.Digest(), parent.record, time.Now())
	} else {
		prior, err = OpenParent(parent.dir, gate, parent.Result.RunKey, parent.Digest())
	}
	if err != nil {
		return nil, err
	}
	child, err := Open(dir)
	if err != nil {
		return nil, err
	}
	var original []contract.Criterion
	for _, row := range prior.Result.Criteria {
		original = append(original, row.Criterion)
	}
	want, numbers, ok := slash.CompareCriteria(body, original)
	r := child.Result
	if !ok || len(numbers) == 0 || len(r.Criteria) != len(want) || r.RunKey != prior.Result.RunKey || r.RunnerVersion != prior.Result.RunnerVersion ||
		r.ContractVersion != contract.Version || r.StartedAt.Before(prior.Result.FinishedAt) || len(child.Index.Dropped) != 0 {
		return nil, fmt.Errorf("correction does not match parent and edit")
	}
	retained := make(map[string]bool)
	for i, row := range r.Criteria {
		c := row.Criterion
		if slices.Contains(numbers, i+1) {
			if !evidencefacts.SupportsObservation(c.Surface, c.Expected) || row.Attempts < 1 || len(row.AttemptWindows) != 1 || row.AttemptWindows[0].StartedAt.Before(r.StartedAt) || row.AttemptWindows[0].FinishedAt.After(r.FinishedAt) {
				return nil, fmt.Errorf("missing fresh correction attempt for criterion %d", i+1)
			}
			// Only the outcome check is newly derived from the approved text.
			c.Expected = nil
			if !reflect.DeepEqual(c, want[i]) {
				return nil, fmt.Errorf("changed correction text for criterion %d", i+1)
			}
			continue
		}
		if !reflect.DeepEqual(row, prior.Result.Criteria[i]) {
			return nil, fmt.Errorf("changed retained criterion %d", i+1)
		}
		retained[c.ID] = true
	}
	if err := checkRetained(prior, child, retained); err != nil {
		return nil, err
	}
	report, err := Recheck(child, gate)
	if err != nil {
		return nil, err
	}
	child.correction = &checkedCorrection{prior, retained}
	report.correction = child
	return report, nil
}

func checkRetained(prior, child *Bundle, retained map[string]bool) error {
	cited := make(map[string]bool)
	for _, r := range prior.Result.Criteria {
		if retained[r.Criterion.ID] {
			for _, id := range r.EvidenceIDs {
				cited[id] = true
			}
		}
	}
	items := make(map[string]contract.EvidenceItem)
	for _, it := range prior.Index.Items {
		if cited[it.ID] {
			items[it.ID] = it
		}
	}
	for _, it := range child.Index.Items {
		if it.Stage == contract.StageExercise && retained[it.CriterionID] {
			if !reflect.DeepEqual(items[it.ID], it) {
				return fmt.Errorf("altered retained evidence for %s", it.CriterionID)
			}
			delete(cited, it.ID)
		}
	}
	if len(cited) != 0 {
		return fmt.Errorf("missing retained evidence")
	}
	return nil
}
