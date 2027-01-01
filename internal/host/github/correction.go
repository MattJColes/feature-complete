package github

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"

	"github.com/MattJColes/feature-complete/internal/host/slash"
)

// PostSource identifies a trusted post job independently of its download.
type PostSource struct {
	RepositoryID, WorkflowID, PostRun, Attempt, ArtifactID int64
	Branch, PostSHA, BaseTip, Head                         string
}

type correctionSource struct {
	PostSource
	CommentID, WriterID int64
	Writer, Body        string
}

// checkCorrectionOrigin rechecks the original writer, revisions and post
// artifact. This does not validate the artifact bytes or authorise dispatch.
func (g *Gateway) checkCorrectionOrigin(ctx context.Context, o correctionSource, req contract.Request, now time.Time) error {
	if o.RepositoryID <= 0 || o.WorkflowID <= 0 || o.PostRun <= 0 || o.Attempt <= 0 || o.ArtifactID <= 0 ||
		o.Branch == "" || !fullSHA.MatchString(o.PostSHA) || !fullSHA.MatchString(o.Head) || !fullSHA.MatchString(o.BaseTip) ||
		o.CommentID <= 0 || o.WriterID <= 0 || o.Writer == "" || !slash.ValidCriteria(o.Body) || now.IsZero() {
		return fmt.Errorf("incomplete correction origin")
	}
	if err := g.checkPostArtifact(ctx, o, now); err != nil {
		return err
	}
	return g.CheckCorrectionTarget(ctx, req, o.BaseTip)
}

// CheckCorrectionTarget requires unchanged live metadata and a same-repository open PR.
func (g *Gateway) CheckCorrectionTarget(ctx context.Context, req contract.Request, baseTip string) error {
	var pr struct {
		Number      int
		State       string
		Head, Base  revision
		Title, Body string
	}
	if err := g.get(ctx, g.pull(), &pr); err != nil {
		return err
	}
	if pr.Title != req.Change.Title || pr.Body != req.Change.Body || pr.Head.Ref != req.Head.Ref || pr.Base.Ref != req.Base.Ref {
		return fmt.Errorf("pull request changed while preparing correction")
	}
	if pr.Number != g.loc.Number || pr.State != "open" || pr.Head.SHA != req.Head.SHA || pr.Base.SHA != baseTip ||
		!strings.EqualFold(pr.Base.Repo.FullName, g.loc.Repo) || !strings.EqualFold(pr.Head.Repo.FullName, g.loc.Repo) {
		return fmt.Errorf("correction needs the same open, same-repository pull request")
	}
	return nil
}

func (g *Gateway) checkWriter(ctx context.Context, o correctionSource, published time.Time) error {
	var c struct {
		ID   int64
		User struct {
			ID          int64
			Login, Type string
		}
		Body    string
		Issue   string    `json:"issue_url"`
		Created time.Time `json:"created_at"`
		Updated time.Time `json:"updated_at"`
	}
	if err := g.get(ctx, fmt.Sprintf("/issues/comments/%d", o.CommentID), &c); err != nil {
		return err
	}
	issue := fmt.Sprintf("https://api.github.com/repos/%s/issues/%d", g.loc.Repo, g.loc.Number)
	if c.ID != o.CommentID || c.User.ID != o.WriterID || c.User.Type != "User" || !strings.EqualFold(c.User.Login, o.Writer) ||
		published.IsZero() || !c.Created.After(published) || !c.Created.Equal(c.Updated) || c.Body != o.Body || !strings.EqualFold(c.Issue, issue) {
		return fmt.Errorf("correction comment changed")
	}
	allowed, err := g.repoWrite(ctx, o.Writer)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("correction writer no longer has write access")
	}
	return nil
}

func (g *Gateway) checkPostArtifact(ctx context.Context, o correctionSource, now time.Time) error {
	var run correctionRun
	if err := g.get(ctx, fmt.Sprintf("/actions/runs/%d", o.PostRun), &run); err != nil {
		return err
	}
	trustedCorrection := run.Path == correctionWorkflowPath && (run.Event == "workflow_dispatch" || run.Event == "issue_comment") && run.Attempt == 1
	if run.ID != o.PostRun || run.Workflow != o.WorkflowID || run.Attempt != o.Attempt || !trustedCorrection ||
		run.Status != "completed" || run.Conclusion != "success" ||
		run.Repository.ID != o.RepositoryID || run.HeadRepo.ID != o.RepositoryID || !strings.EqualFold(run.Repository.Name, g.loc.Repo) ||
		run.Branch != o.Branch || run.SHA != o.PostSHA || run.Started.IsZero() {
		return fmt.Errorf("prior post workflow does not match")
	}
	var file struct {
		ID      int64
		Expired *bool
		Created time.Time `json:"created_at"`
		Expires time.Time `json:"expires_at"`
		Run     struct {
			ID         int64
			Repository int64  `json:"repository_id"`
			HeadRepo   int64  `json:"head_repository_id"`
			Branch     string `json:"head_branch"`
			SHA        string `json:"head_sha"`
		} `json:"workflow_run"`
	}
	if err := g.get(ctx, fmt.Sprintf("/actions/artifacts/%d", o.ArtifactID), &file); err != nil { //nolint:misspell // GitHub API path.
		return err
	}
	if file.ID != o.ArtifactID || file.Expired == nil || *file.Expired || !now.Before(file.Expires) ||
		file.Created.Before(run.Started) || file.Created.After(now) || file.Run.ID != o.PostRun ||
		file.Run.Repository != o.RepositoryID || file.Run.HeadRepo != o.RepositoryID || file.Run.Branch != o.Branch || file.Run.SHA != o.PostSHA {
		return fmt.Errorf("prior post artifact missing, expired or stale")
	}
	return g.checkWriter(ctx, o, run.Updated)
}

// SummaryDigest binds the visible report, independently of the sticky marker.
func SummaryDigest(body string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(body))))
}

// CheckPublishedSummary prevents fallback to a previous successful run
// after an interrupted publication or a replacement by another workflow.
func (g *Gateway) CheckPublishedSummary(ctx context.Context, digest string) error {
	_, actual, err := g.publishedSummary(ctx)
	if err != nil {
		return err
	}
	if actual != digest {
		return fmt.Errorf("published report differs from the checked receipt")
	}
	return nil
}

func (g *Gateway) publishedSummary(ctx context.Context) (int64, string, error) {
	rows, err := pages[posted](ctx, g, g.comments())
	if err != nil {
		return 0, "", err
	}
	var id int64
	var digest string
	for _, row := range rows {
		body, marked := strings.CutSuffix(strings.TrimSpace(row.Body), "\n"+g.marker("summary"))
		if !marked || row.User.Login != g.opts.Login {
			continue
		}
		if id != 0 || row.ID <= 0 || g.opts.Login == "" {
			return 0, "", fmt.Errorf("ambiguous published report")
		}
		id, digest = row.ID, SummaryDigest(body)
	}
	if id == 0 {
		return 0, "", fmt.Errorf("missing published report")
	}
	return id, digest, nil
}

// ReconcileCorrection can only finish the sticky edit for a check GitHub
// already accepted. It never creates a comment or resubmits a check.
func (g *Gateway) ReconcileCorrection(ctx context.Context, check forge.CheckRun, prior string) error {
	if !fullSHA.MatchString(check.HeadSHA) || check.DetailsURL == "" || check.Summary == "" {
		return fmt.Errorf("missing correction publication identity")
	}
	runs, err := pages[struct {
		ID                       int64
		Name, Status, Conclusion string
		Head                     string `json:"head_sha"`
		URL                      string `json:"details_url"`
		App                      struct{ Slug string }
		Output                   struct{ Title, Summary string }
	}](ctx, g, "/commits/"+check.HeadSHA+"/check-runs")
	if err != nil {
		return err
	}
	found := false
	// The check belongs to the posting app: its slug is the bot login without
	// the "[bot]" suffix.
	slug := strings.TrimSuffix(g.opts.Login, "[bot]")
	for _, r := range runs {
		if r.Name != g.opts.CheckName || r.App.Slug != slug {
			continue
		}
		if found || r.ID <= 0 || r.Head != check.HeadSHA || r.Status != "completed" || r.Conclusion != check.Conclusion || r.URL != check.DetailsURL || r.Output.Title != check.Title || r.Output.Summary != check.Summary {
			return fmt.Errorf("ambiguous or different correction check")
		}
		found = true
	}
	if !found {
		return fmt.Errorf("missing completed correction check")
	}
	id, current, err := g.publishedSummary(ctx)
	if err != nil {
		return err
	}
	want := SummaryDigest(check.Summary)
	if current == want {
		return nil
	}
	if current != prior {
		return fmt.Errorf("cannot replace an unrelated summary")
	}
	marker := g.marker("summary")
	body := stickyBody(marker, check.Summary)
	writeErr := g.write(ctx, http.MethodPatch, fmt.Sprintf("/issues/comments/%d", id), map[string]string{"body": body})
	if err := g.CheckPublishedSummary(ctx, want); err != nil {
		return errors.Join(writeErr, err)
	}
	return nil
}
