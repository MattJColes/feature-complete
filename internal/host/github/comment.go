package github

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/slash"
)

// CommentEvent contains the fields needed for a writer opt-in.
type CommentEvent struct {
	Action     string
	Repository struct {
		FullName string `json:"full_name"`
		Branch   string `json:"default_branch"`
	}
	Issue struct {
		Number int
		Pull   *struct{ URL string } `json:"pull_request"`
	}
	Sender  struct{ Login string }
	Comment struct {
		Body string
		User struct{ Login, Type string }
	}
}

// Handle dispatches only the trusted default branch workflow. A failed
// permission lookup must never be treated as a writer's opt-in.
func (e *CommentEvent) Handle(ctx context.Context, repo, token string) error {
	if e.Action != "created" || e.Issue.Pull == nil || slash.ParseCommand(e.Comment.Body) != slash.Verify {
		return nil
	}
	user := e.Comment.User
	if user.Type != "User" || user.Login == "" || !strings.EqualFold(e.Sender.Login, user.Login) || !strings.EqualFold(repo, e.Repository.FullName) || e.Repository.Branch == "" {
		return fmt.Errorf("invalid comment event")
	}
	g, err := New(forge.PRLocator{Kind: "github", Host: "github.com", Repo: repo, Number: e.Issue.Number}, Options{Token: token})
	if err != nil {
		return err
	}
	allowed, err := g.repoWrite(ctx, user.Login)
	if err != nil {
		return nil
	}
	if !allowed {
		return g.PostIssueComment(ctx, "The /fc verify command needs write access to this repository.")
	}
	return g.dispatch(ctx, e.Repository.Branch)
}

func (g *Gateway) dispatch(ctx context.Context, branch string) error {
	var pr struct {
		Head, Base revision
		State      string
	}
	if err := g.get(ctx, g.pull(), &pr); err != nil {
		return err
	}
	if pr.State != "open" || !strings.EqualFold(pr.Base.Repo.FullName, g.loc.Repo) || !fullSHA.MatchString(pr.Head.SHA) {
		return fmt.Errorf("expected an open pull request with a valid head")
	}
	inputs := map[string]string{"pr": strconv.Itoa(g.loc.Number), "head_sha": pr.Head.SHA}
	payload := map[string]any{"ref": branch, "inputs": inputs}
	if err := g.write(ctx, http.MethodPost, "/actions/workflows/fc-verify.yml/dispatches", payload); err != nil {
		return err
	}
	return g.PostIssueComment(ctx, "Started verification for "+pr.Head.SHA+".")
}
