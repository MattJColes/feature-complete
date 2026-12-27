package github

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"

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
	if err := g.checkWriter(ctx, o); err != nil {
		return err
	}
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
	if pr.Number != g.loc.Number || pr.State != "open" || pr.Head.SHA != o.Head || pr.Base.SHA != o.BaseTip ||
		!strings.EqualFold(pr.Base.Repo.FullName, g.loc.Repo) || !strings.EqualFold(pr.Head.Repo.FullName, g.loc.Repo) {
		return fmt.Errorf("correction needs the same open, same-repository pull request")
	}
	return nil
}

func (g *Gateway) checkWriter(ctx context.Context, o correctionSource) error {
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
		c.Created.IsZero() || !c.Created.Equal(c.Updated) || c.Body != o.Body || !strings.EqualFold(c.Issue, issue) {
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
	var run struct {
		ID                              int64
		Workflow                        int64 `json:"workflow_id"`
		Attempt                         int64 `json:"run_attempt"`
		Event, Path, Status, Conclusion string
		Branch                          string    `json:"head_branch"`
		SHA                             string    `json:"head_sha"`
		Started                         time.Time `json:"run_started_at"`
		Repository                      struct {
			ID   int64
			Name string `json:"full_name"`
		}
		HeadRepo struct{ ID int64 } `json:"head_repository"`
	}
	if err := g.get(ctx, fmt.Sprintf("/actions/runs/%d", o.PostRun), &run); err != nil {
		return err
	}
	if run.ID != o.PostRun || run.Workflow != o.WorkflowID || run.Attempt != o.Attempt || run.Event != "workflow_run" ||
		run.Path != ".github/workflows/fc-post.yml" || run.Status != "completed" || run.Conclusion != "success" ||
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
	return nil
}
