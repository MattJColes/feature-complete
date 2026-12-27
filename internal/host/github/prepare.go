package github

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/slash"
)

// CorrectionParent describes the private download from the trusted post
// job. Both digests must come from that job, never the verification upload.
type CorrectionParent struct {
	Record                         *artifact.Lineage
	Origin                         PostSource
	Dir, BundleDigest, InputDigest string
	Gate                           artifact.Gate
}

// CorrectionPlan is host-only. Its criteria are untrusted intent. The key
// identifies a retry but does not claim it or authorise a dispatch.
type CorrectionPlan struct {
	receipt  contract.Correction
	Key      string
	Criteria []contract.Criterion
	Numbers  []int
	Retained []contract.CriterionResult
	Items    []contract.EvidenceItem
}

// PrepareCorrection verifies a previously authenticated parent against
// independently resolved inputs, then rechecks the live GitHub coordinates.
func (g *Gateway) PrepareCorrection(ctx context.Context, e CommentEvent, in CorrectionInputs, parent CorrectionParent, now time.Time) (*CorrectionPlan, error) {
	o := correctionSource{PostSource: parent.Origin}
	user := e.Comment.User
	if e.Action != "created" || e.Issue.Pull == nil || e.Issue.Number != g.loc.Number ||
		e.Repository.ID != o.RepositoryID || e.Repository.Branch != o.Branch || !strings.EqualFold(e.Repository.FullName, g.loc.Repo) ||
		user.Type != "User" || e.Sender.ID != user.ID || !strings.EqualFold(e.Sender.Login, user.Login) {
		return nil, fmt.Errorf("expected a new correction on this pull request")
	}
	o.CommentID, o.Body = e.Comment.ID, e.Comment.Body
	o.WriterID, o.Writer = user.ID, user.Login
	digest, err := g.CorrectionInputDigest(in, o.BaseTip)
	if err != nil {
		return nil, err
	}
	if digest != parent.InputDigest || o.Head != in.Request.Head.SHA {
		return nil, fmt.Errorf("correction inputs changed")
	}
	var b *artifact.Bundle
	if parent.Record == nil {
		b, err = artifact.OpenParent(parent.Dir, parent.Gate, in.Request.RunKey, parent.BundleDigest)
	} else {
		if parent.Record.SourceID != o.PostRun {
			return nil, fmt.Errorf("different parent post run")
		}
		b, err = artifact.OpenRecordedParent(parent.Dir, parent.Gate, in.Request.RunKey, parent.BundleDigest, parent.Record, now)
	}
	if err != nil {
		return nil, fmt.Errorf("open correction parent: %w", err)
	}
	if b.Result.RunnerVersion != in.RunnerVersion {
		return nil, fmt.Errorf("correction runner changed")
	}
	if err := g.checkCorrectionOrigin(ctx, o, in.Request, now); err != nil {
		return nil, err
	}
	var prior []contract.Criterion
	for _, r := range b.Result.Criteria {
		prior = append(prior, r.Criterion)
	}
	criteria, numbers, ok := slash.CompareCriteria(o.Body, prior)
	if !ok || len(numbers) == 0 {
		return nil, fmt.Errorf("expected a complete, changed criteria list")
	}
	for _, c := range criteria {
		if !in.Request.Manifest.SurfaceOn(c.Surface) {
			return nil, fmt.Errorf("correction criterion %d uses a disabled surface", c.Number)
		}
	}
	plan := &CorrectionPlan{Criteria: criteria, Numbers: numbers}
	cited := make(map[string]bool)
	for _, r := range b.Result.Criteria {
		if slices.Contains(numbers, r.Criterion.Number) {
			continue
		}
		plan.Retained = append(plan.Retained, r)
		for _, id := range r.EvidenceIDs {
			cited[id] = true
		}
	}
	for _, it := range b.Index.Items {
		if cited[it.ID] {
			plan.Items = append(plan.Items, it)
		}
	}
	o.Body = fmt.Sprintf("%x", sha256.Sum256([]byte(o.Body)))
	raw, err := json.Marshal(struct {
		Format, Inputs, Bundle string
		Origin                 correctionSource
		Criteria               []contract.Criterion
		Numbers                []int
	}{"fc-correction-v1", digest, b.Digest(), o, criteria, numbers})
	if err != nil {
		return nil, fmt.Errorf("encode correction identity: %w", err)
	}
	plan.Key = fmt.Sprintf("%x", sha256.Sum256(raw))
	plan.receipt = contract.Correction{Key: plan.Key, ParentDigest: b.Digest(), InputDigest: digest, CommentDigest: o.Body, CommentID: o.CommentID, WriterID: o.WriterID, RepositoryID: o.RepositoryID, ArtifactID: o.ArtifactID, Retained: append([]contract.CriterionResult{}, plan.Retained...), Items: append([]contract.EvidenceItem{}, plan.Items...)}
	return plan, nil
}

// Request creates the runner input only after the host rechecks the source.
// Selected checks must be derived again before exercise.
func (p *CorrectionPlan) Request(req contract.Request, expires, now time.Time) (contract.Request, error) {
	receipt := p.receipt
	receipt.ExpiresAt = expires
	req.Correction = &receipt
	req.Rerun = slices.Clone(p.Numbers)
	req.Criteria = slices.Clone(p.Criteria)
	for _, n := range req.Rerun {
		if n <= 0 || n > len(req.Criteria) {
			return contract.Request{}, fmt.Errorf("invalid correction selection")
		}
		req.Criteria[n-1].Expected = &contract.Expectation{Kind: "unsupported"}
	}
	if err := req.ValidateCorrection(now); err != nil {
		return contract.Request{}, fmt.Errorf("prepare correction request: %w", err)
	}
	return req, nil
}
