package cli

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/origin"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

// maxCommentBytes keeps a posted comment under the forge's limit. GitHub's
// is 65,536 bytes; the cap leaves room for the note that points at the
// report. It is a default to tune, not a measured forge maximum.
const maxCommentBytes = 65000

// criteriaCutNote says the criteria table was cut; it is added after the cut.
const criteriaCutNote = "\n*Criteria cut to fit the comment limit; the run report holds them all.*\n"

type postingGateway interface {
	forge.Gateway
	forge.SupportsStickyComment
	forge.SupportsCheckRun
}

func (r *run) events(ctx context.Context) func(contract.Event) {
	show := progress(r.progress)
	return func(e contract.Event) {
		show(e)
		if proposed, ok := e.Data.(*contract.CriteriaProposed); ok && r.poster != nil && r.postErr == nil {
			r.postedCriteria = true
			r.postErr = r.postCriteria(ctx, proposed.Criteria)
		}
	}
}

func (r *run) postCriteria(ctx context.Context, criteria []contract.Criterion) error {
	var out strings.Builder
	if err := printCriteria(&out, "markdown", &launch.CriteriaOutcome{Criteria: criteria}); err != nil {
		return err
	}
	// Redact first: a redacted secret is longer than the bare value, so a
	// cut before redaction could end over the limit or split a secret.
	body := redact.Redact(out.String(), nil)
	if len(body) > maxCommentBytes {
		// The cut leaves room for the note, so the whole body stays under
		// maxCommentBytes.
		body = cutForComment(body, maxCommentBytes-len(criteriaCutNote)) + criteriaCutNote
	}
	return r.poster.UpsertStickyComment(ctx, "<!-- fc-criteria -->", body)
}

// cutForComment cuts s to at most n bytes: at the last line break that fits,
// else at a UTF-8 rune boundary.
func cutForComment(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if i := strings.LastIndexByte(s[:n], '\n'); i >= 0 {
		return s[:i+1]
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func checkedReport(b *artifact.Bundle, key string, m *contract.Manifest) (*artifact.Trusted, error) {
	if b.Result.RunKey != key {
		return nil, fmt.Errorf("artifact does not match the pull request head")
	}
	gate, err := reportGate(m)
	if err != nil {
		return nil, err
	}
	return artifact.Recheck(b, gate)
}
func reportGate(m *contract.Manifest) (artifact.Gate, error) {
	gate := artifact.Gate{BaseURL: m.App.BaseURL, FailOn: m.FailOn(), Partial: verdict.Partial(m.Partial())}
	if m.App.BaseURL != "" {
		lock, err := origin.NewLock(m.App.BaseURL, m.App.ExtraOrigins)
		if err != nil {
			return artifact.Gate{}, err
		}
		gate.Allows = lock.Allows
	}
	return gate, nil
}

func (r *run) publish(ctx context.Context, req contract.Request) error {
	if r.postErr != nil {
		return fmt.Errorf("post criteria: %w", r.postErr)
	}
	b, err := artifact.OpenRun(r.dir)
	if err != nil {
		return err
	}
	report, err := checkedReport(b, r.key, &req.Manifest)
	if err != nil {
		return err
	}
	if !r.postedCriteria && len(b.Result.Criteria) > 0 {
		var criteria []contract.Criterion
		for _, c := range b.Result.Criteria {
			criteria = append(criteria, c.Criterion)
		}
		if err := r.postCriteria(ctx, criteria); err != nil {
			return err
		}
	}
	return publishReport(ctx, r.poster, r.pr.Head.SHA, report, b.Result.Gate.CheckConclusion, render.MarkdownOptions{})
}

func publishReport(ctx context.Context, gw postingGateway, head string, report *artifact.Trusted, conclusion string, opts render.MarkdownOptions) error {
	link := opts.ReportURL
	body := reportBody(report, opts)
	if err := gw.PostSummary(ctx, forge.Summary{HeadSHA: head, Body: body}); err != nil {
		return err
	}
	return gw.SetCheckRun(ctx, forge.CheckRun{HeadSHA: head, Conclusion: conclusion, Summary: body, Title: "feature-complete", DetailsURL: link})
}

func reportBody(report *artifact.Trusted, opts render.MarkdownOptions) string {
	opts.Limit = maxCommentBytes
	link := opts.ReportURL
	body := report.Markdown(opts)
	if link != "" {
		body += "\n\nDownload `fc-report` from the linked run."
	}
	return body
}
