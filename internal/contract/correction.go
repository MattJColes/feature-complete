package contract

import (
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"time"
)

// Correction is the host's receipt for a selective run. The key identifies
// this replay, the run key still identifies the pull request and head.
type Correction struct {
	Key           string            `json:"key"`
	ParentDigest  string            `json:"parent_digest"`
	InputDigest   string            `json:"input_digest"`
	CommentDigest string            `json:"comment_digest"`
	CommentID     int64             `json:"comment_id"`
	WriterID      int64             `json:"writer_id"`
	RepositoryID  int64             `json:"repository_id"`
	ArtifactID    int64             `json:"artifact_id"`
	ExpiresAt     time.Time         `json:"expires_at"`
	Retained      []CriterionResult `json:"retained"`
	Items         []EvidenceItem    `json:"items"`
}

// ValidateCorrection checks relationships after schema validation. The host
// must separately authenticate the receipt, verify files and replay verdicts.
func (r Request) ValidateCorrection(now time.Time) error {
	c := r.Correction
	if c == nil && r.Rerun == nil {
		return nil
	}
	if c == nil || len(r.Rerun) == 0 || c.Retained == nil || c.Items == nil {
		return fmt.Errorf("selective rerun requires a receipt and verified prior evidence")
	}
	if r.ContractVersion != Version || r.RulesVersion != RulesVersion || r.Mode != "ci" || r.ManifestSource != "base" || r.Forge == nil ||
		r.Forge.Kind != "github" || r.Forge.Host != "github.com" || r.Forge.FromFork == nil || *r.Forge.FromFork ||
		r.RunKey != fmt.Sprintf("fc/1/github/github.com/%s/%d/%s", r.Forge.Repo, r.Forge.Number, r.Head.SHA) {
		return fmt.Errorf("correction requires matching same-repository GitHub CI inputs")
	}
	if now.IsZero() || !now.Before(c.ExpiresAt) || c.CommentID <= 0 || c.WriterID <= 0 || c.RepositoryID <= 0 || c.ArtifactID <= 0 {
		return fmt.Errorf("invalid or expired correction receipt")
	}
	for _, digest := range []string{c.Key, c.ParentDigest, c.InputDigest, c.CommentDigest} {
		if !lowerDigest(digest) {
			return fmt.Errorf("invalid correction digest")
		}
	}
	if err := r.validateSelection(); err != nil {
		return err
	}
	return c.validateEvidence()
}

func lowerDigest(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}

func (r Request) validateSelection() error {
	selected, retained := 0, 0
	prior := r.Correction.Retained
	for i, c := range r.Criteria {
		if c.Number != i+1 || c.ID != fmt.Sprintf("ac-%d", i+1) || !r.Manifest.SurfaceOn(c.Surface) {
			return fmt.Errorf("invalid correction criterion %d", i+1)
		}
		if selected < len(r.Rerun) && r.Rerun[selected] == i+1 {
			if c.EditedByAuthor == nil || !*c.EditedByAuthor || c.Expected == nil || *c.Expected != (Expectation{Kind: "unsupported"}) {
				return fmt.Errorf("correction criterion %d needs a fresh expectation", i+1)
			}
			selected++
			continue
		}
		if retained >= len(prior) || !reflect.DeepEqual(c, prior[retained].Criterion) {
			return fmt.Errorf("correction criterion %d differs from retained result", i+1)
		}
		retained++
	}
	if selected != len(r.Rerun) || retained != len(prior) {
		return fmt.Errorf("correction selection does not cover the criteria exactly once")
	}
	return nil
}

func (c *Correction) validateEvidence() error {
	items := make(map[string]EvidenceItem, len(c.Items))
	paths := make(map[string]bool, len(c.Items))
	for _, it := range c.Items {
		if _, ok := items[it.ID]; ok || paths[it.Path] || !fs.ValidPath(it.Path) || it.Path == "." || !lowerDigest(it.SHA256) || it.Source != "tool" ||
			(it.Redaction != RedactionApplied && it.Redaction != RedactionNotNeeded) {
			return fmt.Errorf("invalid or duplicate correction evidence")
		}
		paths[it.Path] = true
		items[it.ID] = it
	}
	for _, r := range c.Retained {
		if r.Attempts < 1 || len(r.AttemptWindows) != 1 || len(r.EvidenceIDs) == 0 {
			return fmt.Errorf("missing retained attempt or proof")
		}
		w := r.AttemptWindows[0]
		if w.Number != r.Attempts || w.StartedAt.IsZero() || w.FinishedAt.Before(w.StartedAt) {
			return fmt.Errorf("invalid retained attempt window")
		}
		for _, id := range r.EvidenceIDs {
			it, ok := items[id]
			if !ok || it.CriterionID != r.Criterion.ID || it.Attempt != w.Number || it.CapturedAt.Before(w.StartedAt) || it.CapturedAt.After(w.FinishedAt) {
				return fmt.Errorf("evidence does not match retained attempt for criterion %d", r.Criterion.Number)
			}
			delete(items, id)
		}
	}
	if len(items) > 0 {
		return fmt.Errorf("uncited correction evidence")
	}
	return nil
}
