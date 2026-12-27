package artifact

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Lineage belongs to the trusted post job. The caller must authenticate this
// record separately from the runner's result, index and evidence files.
type Lineage struct {
	RunKey    string    `json:"run_key"`
	Digest    string    `json:"digest"`
	SourceID  int64     `json:"source_id"`
	ExpiresAt time.Time `json:"expires_at"`
	// Exercised lists the criterion numbers the post job checked as fresh.
	Exercised []int       `json:"exercised"`
	Rows      []RowOrigin `json:"rows"`
}

// RowOrigin identifies the run that actually exercised one criterion.
type RowOrigin struct {
	SourceID    int64     `json:"source_id"`
	StartedAt   time.Time `json:"started_at"`
	FinishedAt  time.Time `json:"finished_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	Fingerprint string    `json:"fingerprint"`
}

type checkedCorrection struct {
	parent   *Bundle
	retained map[string]bool
}

// CorrectionBundle returns the child checked against an approved correction.
// A report from ordinary Recheck has no such child.
func (t *Trusted) CorrectionBundle() *Bundle { return t.correction }

// Lineage records a full run after OpenParent. A correction must pass
// RecheckCorrection with a parent opened by OpenRecordedParent. Reload
// the checked documents because callers can edit the exported fields.
func (b *Bundle) Lineage(prior *Lineage, sourceID int64, expiry time.Time) (*Lineage, error) {
	if b == nil || (!b.parentChecked && b.correction == nil) || (b.correction == nil) != (prior == nil) {
		return nil, fmt.Errorf("lineage requires a checked parent or checked correction and its prior record")
	}
	checked, err := Open(b.dir)
	if err != nil {
		return nil, err
	}
	if checked.digest != b.digest {
		return nil, fmt.Errorf("checked documents changed before recording lineage")
	}
	r := checked.Result
	// JSON drops monotonic readings and zone names. Keep issued records
	// identical to their persisted form.
	expiry = expiry.UTC()
	if prior != nil {
		parent := b.correction.parent
		if parent.record == nil || !reflect.DeepEqual(parent.record, prior) {
			return nil, fmt.Errorf("correction parent record missing or changed")
		}
		prior = parent.record
		if err := prior.check(parent, r.FinishedAt); err != nil {
			return nil, err
		}
		if prior.SourceID == sourceID {
			return nil, fmt.Errorf("correction reused the parent run")
		}
		if prior.ExpiresAt.Before(expiry) {
			expiry = prior.ExpiresAt
		}
	}
	record := &Lineage{RunKey: r.RunKey, Digest: b.Digest(), SourceID: sourceID, ExpiresAt: expiry}
	items := indexedItems(checked)
	for i, row := range r.Criteria {
		source := RowOrigin{SourceID: sourceID, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, ExpiresAt: expiry}
		if prior != nil && b.correction.retained[row.Criterion.ID] {
			source = prior.Rows[i]
		} else {
			record.Exercised = append(record.Exercised, row.Criterion.Number)
			source.Fingerprint, err = source.fingerprint(row, items)
			if err != nil {
				return nil, err
			}
		}
		record.Rows = append(record.Rows, source)
	}
	if err := record.check(checked, r.FinishedAt); err != nil {
		return nil, err
	}
	return record, nil
}

// OpenRecordedParent rechecks every file and verdict. Only an authenticated
// source record can justify standing attempts before this run started.
func OpenRecordedParent(dir string, gate Gate, runKey, digest string, record *Lineage, now time.Time) (*Bundle, error) {
	if record == nil || record.Digest != digest || record.RunKey != runKey {
		return nil, fmt.Errorf("missing or mismatched correction lineage")
	}
	b, err := Open(dir)
	if err != nil {
		return nil, err
	}
	if err := record.check(b, now); err != nil {
		return nil, err
	}
	if _, err := Recheck(b, gate); err != nil {
		return nil, fmt.Errorf("recheck recorded correction parent: %w", err)
	}
	snapshot := *record
	snapshot.Rows = slices.Clone(record.Rows)
	snapshot.Exercised = slices.Clone(record.Exercised)
	b.record = &snapshot
	return b, nil
}

func (l *Lineage) check(b *Bundle, now time.Time) error {
	r := b.Result
	if l.RunKey != r.RunKey || l.Digest != b.Digest() || l.SourceID <= 0 || now.Before(r.FinishedAt) || !now.Before(l.ExpiresAt) {
		return fmt.Errorf("invalid or expired correction lineage")
	}
	if r.ContractVersion != contract.Version || len(r.Criteria) == 0 || len(l.Rows) != len(r.Criteria) || len(b.Index.Dropped) != 0 ||
		r.Verdict == contract.VerdictNotApplicable || r.Verdict == contract.VerdictNotRunnable {
		return fmt.Errorf("incomplete correction lineage")
	}
	items := indexedItems(b)
	var fresh []int
	for i, row := range r.Criteria {
		source := l.Rows[i]
		if source.SourceID <= 0 || source.StartedAt.IsZero() || source.FinishedAt.Before(source.StartedAt) || source.ExpiresAt.Before(l.ExpiresAt) ||
			row.Attempts <= 0 || len(row.AttemptWindows) != 1 || len(row.EvidenceIDs) == 0 {
			return fmt.Errorf("invalid correction source for criterion %d", i+1)
		}
		if source.SourceID == l.SourceID {
			if !source.StartedAt.Equal(r.StartedAt) || !source.FinishedAt.Equal(r.FinishedAt) || !source.ExpiresAt.Equal(l.ExpiresAt) {
				return fmt.Errorf("incorrect current run bounds")
			}
			fresh = append(fresh, row.Criterion.Number)
		} else if source.FinishedAt.After(r.StartedAt) {
			return fmt.Errorf("retained source overlaps current run")
		}
		w := row.AttemptWindows[0]
		if w.StartedAt.Before(source.StartedAt) || w.FinishedAt.After(source.FinishedAt) {
			return fmt.Errorf("attempt outside original run for criterion %d", i+1)
		}
		fingerprint, err := source.fingerprint(row, items)
		if err != nil {
			return err
		}
		if fingerprint != source.Fingerprint {
			return fmt.Errorf("changed correction lineage for criterion %d", i+1)
		}
	}
	if len(fresh) == 0 || !slices.Equal(fresh, l.Exercised) {
		return fmt.Errorf("correction lineage differs from the exercised criteria")
	}
	return nil
}

func indexedItems(b *Bundle) map[string]contract.EvidenceItem {
	items := make(map[string]contract.EvidenceItem, len(b.Index.Items))
	for _, it := range b.Index.Items {
		items[it.ID] = it
	}
	return items
}

func (source RowOrigin) fingerprint(row contract.CriterionResult, items map[string]contract.EvidenceItem) (string, error) {
	source.Fingerprint = ""
	var cited []contract.EvidenceItem
	for _, id := range row.EvidenceIDs {
		it, ok := items[id]
		if !ok || it.CriterionID != row.Criterion.ID || it.Stage != contract.StageExercise {
			return "", fmt.Errorf("missing exercise evidence for %s", row.Criterion.ID)
		}
		cited = append(cited, it)
	}
	data, err := json.Marshal(struct {
		Source RowOrigin
		Row    contract.CriterionResult
		Items  []contract.EvidenceItem
	}{source, row, cited})
	if err != nil {
		return "", fmt.Errorf("fingerprint criterion: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}
