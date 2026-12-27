package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/federation"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/github"
)

type correctionJob struct {
	*correctionIntake
	event        *correctionEvent
	request      contract.Request
	record       *artifact.Lineage
	priorSummary string
}

type parentRecord struct {
	Inputs  string
	Summary string
	*artifact.Lineage
}

func loadRecord(path string, source int64, digest string) (*parentRecord, error) {
	var record parentRecord
	if err := github.ReadEvent(path, &record); err != nil {
		return nil, err
	}
	if record.Inputs != digest || record.Lineage == nil || record.SourceID != source {
		return nil, fmt.Errorf("post record does not match source and inputs")
	}
	return &record, nil
}

func (i *correctionIntake) handle(ctx context.Context, phase string, out io.Writer, g *github.Gateway, e *correctionEvent, source github.PostSource, expires time.Time) error {
	job := correctionJob{correctionIntake: i, event: e, request: i.inputs.Request}
	binding, days := i.digest, 14
	if e.Comment.ID != 0 {
		if err := job.prepareEdit(ctx, g, source, expires); err != nil {
			return err
		}
		if phase != "reconcile" {
			if err := g.CheckPublishedSummary(ctx, job.priorSummary); err != nil {
				return err
			}
		}
		binding = job.request.Correction.Key
		// Reserve a day for queueing and execution. Copying prior evidence
		// must never extend its retention.
		days = int(time.Until(job.request.Correction.ExpiresAt)/(24*time.Hour)) - 1
		if days < 1 || days > 14 {
			return fmt.Errorf("insufficient parent retention for another correction")
		}
	}
	if phase == "prepare" {
		if e.Comment.ID != 0 {
			won, err := g.ClaimCorrection(ctx, e.Comment.ID)
			if err != nil {
				return err
			}
			if !won {
				return fmt.Errorf("correction already claimed")
			}
		}
		_, err := fmt.Fprintf(out, "head=%s\nbase=%s\nbinding=%s\ndays=%d\n", i.pr.Head.SHA, i.pr.Base.SHA, binding, days)
		return err
	}
	if os.Getenv("FC_BINDING") != binding {
		return fmt.Errorf("verification inputs or correction changed since intake")
	}
	switch phase {
	case "verify":
		return job.verify(ctx)
	case "check", "publish", "reconcile":
		report, err := job.check(phase == "check")
		if err != nil || phase == "check" {
			return err
		}
		if err := g.CheckCorrectionTarget(ctx, job.request, i.pr.BaseTip); err != nil {
			return err
		}
		link, body := job.summary(report.report)
		head := i.pr.Head.SHA
		check := forge.CheckRun{HeadSHA: head, Conclusion: report.conclusion, Summary: body, Title: "feature-complete", DetailsURL: link}
		if phase == "reconcile" {
			return g.ReconcileCorrection(ctx, check, job.priorSummary)
		}
		if err := g.SetCheckRun(ctx, check); err != nil {
			return err
		}
		if err := g.CheckCorrectionTarget(ctx, job.request, i.pr.BaseTip); err != nil {
			return err
		}
		// A lost response may follow a successful write. Read back the
		// exact receipt before accepting it, never repeat a blind POST.
		writeErr := g.PostSummary(ctx, forge.Summary{HeadSHA: head, Body: body})
		if err := g.CheckPublishedSummary(ctx, github.SummaryDigest(body)); err != nil {
			// Only this uncertain summary write can enter recovery. Start
			// from the event again so approvals and evidence are rechecked.
			if ctx.Err() != nil {
				return errors.Join(writeErr, err, ctx.Err())
			}
			if recoveryErr := runCorrectionJob(ctx, "reconcile", out); recoveryErr != nil {
				return errors.Join(writeErr, err, recoveryErr)
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown correction phase")
	}
}

func (j *correctionJob) prepareEdit(ctx context.Context, g *github.Gateway, source github.PostSource, expires time.Time) error {
	record, err := loadRecord("fc-parent/receipt.json", source.PostRun, j.digest)
	if err != nil {
		return err
	}
	j.priorSummary = record.Summary
	j.record = record.Lineage
	if record.ExpiresAt.Before(expires) {
		expires = record.ExpiresAt
	}
	source.Head, source.BaseTip = j.pr.Head.SHA, j.pr.BaseTip
	gate, err := reportGate(&j.request.Manifest)
	if err != nil {
		return err
	}
	parent := github.CorrectionParent{Origin: source, Dir: "fc-parent/bundle", BundleDigest: record.Digest, InputDigest: j.digest, Gate: gate, Record: record.Lineage}
	plan, err := g.PrepareCorrection(ctx, j.event.CommentEvent, j.inputs, parent, time.Now())
	if err != nil {
		return err
	}
	j.request, err = plan.Request(j.request, expires, time.Now())
	return err
}

func (j *correctionJob) verify(ctx context.Context) error {
	r := run{pr: j.pr, key: j.request.RunKey, repo: "base", headRepo: "head", dispatched: true, stdout: io.Discard, stderr: os.Stderr, progress: io.Discard}
	r.baseFile = func(_ context.Context, ref, path string) ([]byte, error) {
		if ref != j.request.Base.SHA || path != j.request.Manifest.FeatureMapPath() {
			return nil, fmt.Errorf("unexpected correction base file")
		}
		return j.inputs.FeatureMap, nil
	}
	if err := checkoutAt(ctx, r.repo, j.pr.Base.SHA); err != nil {
		return err
	}
	if err := checkoutAt(ctx, r.headRepo, j.pr.Head.SHA); err != nil {
		return err
	}
	if _, err := os.Lstat(".fc-verify"); !os.IsNotExist(err) {
		return fmt.Errorf("expected a fresh verification workspace")
	}
	cleanup, err := federation.Prepare(ctx, http.DefaultClient, j.request.Model.Provider)
	if err != nil {
		return err
	}
	defer cleanup()
	err = r.runCI(ctx, j.request, "", "fc-out")
	var gate *exitError
	// The independent post job must still inspect a failing product verdict.
	if errors.As(err, &gate) {
		return nil
	}
	return err
}

func (j *correctionJob) check(save bool) (*checkedPost, error) {
	gate, err := reportGate(&j.request.Manifest)
	if err != nil {
		return nil, err
	}
	b, err := artifact.Open("fc-in")
	if err != nil {
		return nil, err
	}
	if b.Result.RunnerVersion != j.inputs.RunnerVersion || b.Result.RunKey != j.request.RunKey {
		return nil, fmt.Errorf("incompatible runner result")
	}
	for _, it := range b.Index.Items {
		if !safeExtension(it.Path, it.MediaType) {
			return nil, fmt.Errorf("invalid evidence filename")
		}
	}
	var report *artifact.Trusted
	if j.record == nil {
		b, err = artifact.OpenParent("fc-in", gate, j.request.RunKey, b.Digest())
		if err != nil {
			return nil, err
		}
		report, err = artifact.Recheck(b, gate)
	} else {
		prior, openErr := artifact.OpenRecordedParent("fc-parent/bundle", gate, j.request.RunKey, j.record.Digest, j.record, time.Now())
		if openErr != nil {
			return nil, openErr
		}
		report, err = artifact.RecheckCorrection("fc-in", gate, prior, j.event.Comment.Body)
		if err == nil {
			b = report.CorrectionBundle()
		}
	}
	if err != nil {
		return nil, err
	}
	if save {
		if err := j.save(b, report); err != nil {
			return nil, err
		}
	} else {
		_, body := j.summary(report)
		saved, err := loadRecord("fc-checked/receipt.json", j.event.id, j.digest)
		if err != nil || saved.Digest != b.Digest() || saved.Summary != github.SummaryDigest(body) {
			return nil, fmt.Errorf("checked result changed before publication")
		}
	}
	return &checkedPost{report: report, conclusion: b.Result.Gate.CheckConclusion}, nil
}

func (j *correctionJob) save(b *artifact.Bundle, report *artifact.Trusted) error {
	expires := time.Now().UTC().Add(14 * 24 * time.Hour)
	if c := j.request.Correction; c != nil && c.ExpiresAt.Before(expires) {
		expires = c.ExpiresAt
	}
	lineage, err := b.Lineage(j.record, j.event.id, expires)
	if err != nil {
		return err
	}
	_, body := j.summary(report)
	raw, err := json.Marshal(parentRecord{Inputs: j.digest, Summary: github.SummaryDigest(body), Lineage: lineage})
	if err != nil {
		return fmt.Errorf("encode checked parent: %w", err)
	}
	if err := writeReportArtifact("fc-in", j.pr, report); err != nil {
		return err
	}
	if err := writeIn("fc-checked", "receipt.json", raw); err != nil {
		return err
	}
	result, err := os.ReadFile("fc-in/run-result.json")
	if err != nil {
		return fmt.Errorf("read checked result: %w", err)
	}
	if err := writeIn("fc-checked/bundle", "run-result.json", result); err != nil {
		return err
	}
	if err := os.CopyFS("fc-checked/bundle/evidence", os.DirFS("fc-in/evidence")); err != nil {
		return fmt.Errorf("save checked evidence: %w", err)
	}
	return nil
}

func (j *correctionJob) summary(report *artifact.Trusted) (string, string) {
	link := fmt.Sprintf("https://github.com/%s/actions/runs/%d#artifacts", j.event.Repository.FullName, j.event.id)
	return link, reportBody(report, render.MarkdownOptions{ReportURL: link})
}
