package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

type revision struct {
	Ref, SHA string
	Repo     struct {
		FullName string `json:"full_name"`
	}
}

type changedFile struct {
	Filename, Status     string
	Previous             string `json:"previous_filename"`
	Additions, Deletions *int
}

// PRContext fetches the change without checking out the head.
func (g *Gateway) PRContext(ctx context.Context) (*forge.PRContext, error) {
	var pr struct {
		Title, Body  string
		Commits      *int
		ChangedFiles *int `json:"changed_files"`
		Head, Base   revision
	}
	if err := g.get(ctx, g.pull(), &pr); err != nil {
		return nil, err
	}
	ref := &contract.ForgeRef{Kind: "github", Host: "github.com", Repo: g.loc.Repo, Number: g.loc.Number, URL: fmt.Sprintf("https://github.com/%s/pull/%d", g.loc.Repo, g.loc.Number)}
	if _, err := forge.PRRunKey(*ref, pr.Head.SHA); err != nil {
		return nil, fmt.Errorf("invalid head: %w", err)
	}
	if _, err := forge.PRRunKey(*ref, pr.Base.SHA); err != nil {
		return nil, fmt.Errorf("invalid base: %w", err)
	}
	fork := !strings.EqualFold(pr.Head.Repo.FullName, g.loc.Repo)
	ref.FromFork = &fork
	var comparison struct {
		Base contract.Revision `json:"merge_base_commit"`
	}
	compare := "/compare/" + pr.Base.SHA + "..." + pr.Head.SHA
	if err := g.get(ctx, compare, &comparison); err != nil {
		return nil, err
	}
	if _, err := forge.PRRunKey(*ref, comparison.Base.SHA); err != nil {
		return nil, fmt.Errorf("invalid merge base: %w", err)
	}
	result := &forge.PRContext{BaseTip: pr.Base.SHA, Forge: ref, Title: pr.Title, Body: pr.Body, Base: contract.Revision{Ref: pr.Base.Ref, SHA: comparison.Base.SHA}, Head: contract.Revision{Ref: pr.Head.Ref, SHA: pr.Head.SHA}}
	commits, err := pages[struct {
		SHA    string
		Commit struct{ Message string }
	}](ctx, g, g.pull()+"/commits")
	if err != nil {
		return nil, err
	}
	if pr.Commits != nil && len(commits) != *pr.Commits {
		return nil, fmt.Errorf("incomplete GitHub commit list")
	}
	for _, c := range commits {
		result.Commits = append(result.Commits, contract.Commit{SHA: c.SHA, Message: c.Commit.Message})
	}
	files, err := pages[changedFile](ctx, g, g.pull()+"/files")
	if err != nil {
		return nil, err
	}
	if pr.ChangedFiles != nil && len(files) != *pr.ChangedFiles {
		return nil, fmt.Errorf("incomplete GitHub file list")
	}
	for _, f := range files {
		result.Files = append(result.Files, contract.ChangedFile{Path: f.Filename, PreviousPath: f.Previous, Status: f.Status, Additions: f.Additions, Deletions: f.Deletions})
	}
	slices.SortFunc(result.Files, func(a, b contract.ChangedFile) int { return strings.Compare(a.Path, b.Path) })
	diff, _, err := g.request(ctx, http.MethodGet, compare, "application/vnd.github.diff", nil)
	if err != nil {
		return nil, err
	}
	// The title and description can change without either branch moving.
	// Compare the original base tip here, even if the merge base is unchanged.
	var current struct {
		Title, Body string
		Head, Base  revision
	}
	if err := g.get(ctx, g.pull(), &current); err != nil {
		return nil, err
	}
	if current.Head.SHA != pr.Head.SHA || current.Base.SHA != pr.Base.SHA ||
		current.Title != pr.Title || current.Body != pr.Body {
		return nil, fmt.Errorf("pull request changed while reading context")
	}
	result.Diff = string(diff)
	count := strings.Count(result.Diff, "\ndiff --git ")
	if strings.HasPrefix(result.Diff, "diff --git ") {
		count++
	}
	if count != len(files) {
		return nil, fmt.Errorf("incomplete GitHub comparison: got %d patches for %d files", count, len(files))
	}
	return result, nil
}

// HasRepoWrite fails closed on unknown roles, malformed replies and API errors.
func (g *Gateway) HasRepoWrite(ctx context.Context, login string) bool {
	allowed, err := g.repoWrite(ctx, login)
	return err == nil && allowed
}

func (g *Gateway) repoWrite(ctx context.Context, login string) (bool, error) {
	if login == "" || login == "." || login == ".." || strings.ContainsAny(login, "/\\") {
		return false, fmt.Errorf("invalid login")
	}
	var p struct{ Permission string }
	err := g.get(ctx, "/collaborators/"+url.PathEscape(login)+"/permission", &p)
	return err == nil && (p.Permission == "write" || p.Permission == "admin" || p.Permission == "maintain"), err
}
