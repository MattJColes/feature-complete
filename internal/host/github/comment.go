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
		ID       int64
		FullName string `json:"full_name"`
		Branch   string `json:"default_branch"`
	}
	Issue struct {
		Number int
		Pull   *struct{ URL string } `json:"pull_request"`
	}
	Sender struct {
		ID    int64
		Login string
	}
	Comment struct {
		ID   int64
		Body string
		User struct {
			ID          int64
			Login, Type string
		}
	}
}

// Handle dispatches only the trusted default branch workflow. A failed
// permission lookup must never be treated as a writer's opt-in.
func (e *CommentEvent) Handle(ctx context.Context, repo, token string) error {
	if e.Action != "created" || e.Issue.Pull == nil {
		return nil
	}
	cmd := slash.ParseCommand(e.Comment.Body)
	if cmd != slash.Verify && cmd != slash.Criteria {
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
	if cmd == slash.Criteria {
		return g.criteriaReply(ctx, e.Comment.ID, e.Comment.Body, allowed)
	}
	if !allowed {
		return g.PostIssueComment(ctx, "The /fc verify command needs write access to this repository.")
	}
	head, err := g.openHead(ctx)
	if err != nil {
		return err
	}
	return g.dispatch(ctx, e.Repository.Branch, head)
}

func (g *Gateway) openHead(ctx context.Context) (string, error) {
	var pr struct {
		Head, Base revision
		State      string
	}
	if err := g.get(ctx, g.pull(), &pr); err != nil {
		return "", err
	}
	if pr.State != "open" || !strings.EqualFold(pr.Base.Repo.FullName, g.loc.Repo) || !fullSHA.MatchString(pr.Head.SHA) {
		return "", fmt.Errorf("expected an open pull request with a valid head")
	}
	return pr.Head.SHA, nil
}

func (g *Gateway) dispatch(ctx context.Context, branch, head string) error {
	inputs := map[string]string{"pr": strconv.Itoa(g.loc.Number), "head_sha": head}
	payload := map[string]any{"ref": branch, "inputs": inputs}
	if err := g.write(ctx, http.MethodPost, "/actions/workflows/fc-verify.yml/dispatches", payload); err != nil {
		return err
	}
	return g.PostIssueComment(ctx, "Started verification for "+head+".")
}

// A list is not authority to replace a verdict or reuse an earlier run.
func (g *Gateway) criteriaReply(ctx context.Context, id int64, body string, allowed bool) error {
	if id <= 0 {
		return fmt.Errorf("missing criteria comment ID")
	}
	reply := "The /fc criteria command needs write access to this repository."
	if allowed {
		if _, err := g.openHead(ctx); err != nil {
			return err
		}
		if !slash.ValidCriteria(body) {
			reply = "Use /fc criteria on its own line, then number every criterion from 1. Use ui, api or cli. For example,\n\n" +
				"    1. [api] Given an order | When I export | Then a CSV downloads\n\nNo criteria changed."
		} else {
			reply = "The list matches the expected format. Selective replay is unavailable because the earlier evidence cannot be verified for this edit. No criteria changed and no run started."
		}
	}
	marker := g.marker("correction:" + strconv.FormatInt(id, 10))
	login, err := g.viewer(ctx)
	if err != nil {
		return err
	}
	rows, err := pages[posted](ctx, g, g.comments())
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.User.Login == login && strings.HasSuffix(strings.TrimSpace(row.Body), "\n"+marker) {
			return nil
		}
	}
	return g.PostIssueComment(ctx, reply+"\n\n"+marker)
}
