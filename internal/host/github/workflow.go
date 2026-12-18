package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

type association struct {
	Number     int
	Head, Base revision
}

// WorkflowEvent supplies the posting target independently of the artifact.
type WorkflowEvent struct {
	Action     string
	Repository struct {
		Branch   string `json:"default_branch"`
		Private  *bool  `json:"private"`
		FullName string `json:"full_name"`
	}
	Run struct {
		Title                   string `json:"display_title"`
		Branch                  string `json:"head_branch"`
		ID                      int64
		Event, Path, Conclusion string
		Head                    string        `json:"head_sha"`
		Pulls                   []association `json:"pull_requests"`
	} `json:"workflow_run"`
}

// WorkflowEdited checks both sides of renames, including deleted local actions.
func WorkflowEdited(workflow string, files []contract.ChangedFile) bool {
	for _, file := range files {
		for _, name := range []string{file.Path, file.PreviousPath} {
			if name == workflow || strings.HasPrefix(name, ".github/actions/") {
				return true
			}
		}
	}
	return false
}

// Validate binds the CLI arguments to the completed workflow event.
func (e *WorkflowEvent) Validate(repo string, id int64, head string) error {
	r := e.Run
	if e.Action != "completed" || (r.Event != "pull_request" && r.Event != "workflow_dispatch") || repo == "" || !strings.EqualFold(e.Repository.FullName, repo) || id <= 0 || id != r.ID || head != r.Head || !fullSHA.MatchString(head) || !strings.HasPrefix(r.Path, ".github/workflows/") {
		return fmt.Errorf("expected a completed pull request workflow matching the repository, run ID and head SHA")
	}
	if r.Event == "workflow_dispatch" {
		return e.bindDispatch()
	}
	return nil
}

// Target resolves fork events with an empty pull_requests array by the
// commit association API. Ambiguous matches cannot safely receive a post.
func (e *WorkflowEvent) Target(ctx context.Context, opts Options) (*Gateway, error) {
	loc := forge.PRLocator{Kind: "github", Host: "github.com", Repo: e.Repository.FullName}
	pulls := e.Run.Pulls
	if len(pulls) == 0 {
		g, err := repositoryGateway(loc, opts)
		if err != nil {
			return nil, err
		}
		pulls, err = pages[association](ctx, g, "/commits/"+e.Run.Head+"/pulls")
		if err != nil {
			return nil, err
		}
	}
	for _, pr := range pulls {
		if pr.Head.SHA != e.Run.Head || pr.Number <= 0 {
			continue
		}
		if name := pr.Base.Repo.FullName; name != "" && !strings.EqualFold(name, loc.Repo) {
			continue
		}
		if loc.Number != 0 && loc.Number != pr.Number {
			return nil, fmt.Errorf("multiple pull requests match this workflow head")
		}
		loc.Number = pr.Number
	}
	if loc.Number == 0 {
		return nil, fmt.Errorf("no pull request matches this workflow head")
	}
	return New(loc, opts)
}

// Manifest reads raw content at the independently resolved merge base.
func (g *Gateway) Manifest(ctx context.Context, sha string) ([]byte, error) {
	raw, err := g.BaseFile(ctx, sha, ".feature-complete.yml")
	if err == nil && raw == nil {
		return nil, os.ErrNotExist
	}
	return raw, err
}

const rawFile = "application/vnd.github.raw+json"

// BaseFile reads optional configuration at a pinned commit for a shallow checkout.
func (g *Gateway) BaseFile(ctx context.Context, sha, name string) ([]byte, error) {
	if !fullSHA.MatchString(sha) || path.Clean(name) != name || name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) {
		return nil, fmt.Errorf("invalid base file or revision")
	}
	target := url.URL{Path: "/contents/" + name}
	raw, _, err := g.request(ctx, http.MethodGet, target.EscapedPath()+"?ref="+sha, rawFile, nil)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return raw, err
}

var dispatchName = regexp.MustCompile(`^fc verify ([1-9][0-9]*) ([0-9a-f]{40}(?:[0-9a-f]{24})?)$`)

// bindDispatch replaces the workflow commit with the pull request target
// from the trusted run name, never a value supplied by the artifact.
func (e *WorkflowEvent) bindDispatch() error {
	r := &e.Run
	m := dispatchName.FindStringSubmatch(r.Title)
	if len(m) != 3 || r.Path != ".github/workflows/fc-verify.yml" || r.Branch == "" || r.Branch != e.Repository.Branch {
		return fmt.Errorf("untrusted dispatch target")
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return fmt.Errorf("invalid dispatch pull request")
	}
	r.Head = m[2]
	r.Pulls = []association{{Number: n, Head: revision{SHA: r.Head}}}
	return nil
}

// PostEvent resolves the posting target without reading the result artifact.
// A token-dispatched workflow may have no follow-up workflow_run event.
// Its dependent post job runs in the original dispatch with a fresh token.
func PostEvent(ctx context.Context, repo string, id int64, head string) (*WorkflowEvent, error) {
	var event WorkflowEvent
	file := os.Getenv("GITHUB_EVENT_PATH")
	switch os.Getenv("GITHUB_EVENT_NAME") {
	case "workflow_run":
		if err := ReadEvent(file, &event); err != nil {
			return nil, err
		}
		if err := event.Validate(repo, id, head); err != nil {
			return nil, err
		}
	case "workflow_dispatch":
		if err := event.dispatchPost(ctx, file, repo, id, head); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("github post requires a workflow_run or workflow_dispatch event")
	}
	return &event, nil
}

func (e *WorkflowEvent) dispatchPost(ctx context.Context, file, repo string, id int64, head string) error {
	if id <= 0 || strconv.FormatInt(id, 10) != os.Getenv("GITHUB_RUN_ID") {
		return fmt.Errorf("post must use the current dispatch run")
	}
	approved, err := VerifyEvent(file, "workflow_dispatch")
	if err != nil {
		return err
	}
	loc, err := approved.Locator(repo)
	if err != nil {
		return err
	}
	if err := ReadEvent(file, e); err != nil {
		return err
	}
	g, err := New(loc, Options{Token: os.Getenv("GITHUB_TOKEN")})
	if err != nil {
		return err
	}
	if err := g.get(ctx, "/actions/runs/"+strconv.FormatInt(id, 10), &e.Run); err != nil {
		return err
	}
	if e.Run.ID != id || e.Run.Event != "workflow_dispatch" || e.Run.Head != head || !fullSHA.MatchString(head) {
		return fmt.Errorf("unexpected dispatch run or workflow commit")
	}
	if err := e.bindDispatch(); err != nil {
		return err
	}
	if e.Run.Head != approved.Pull.Head.SHA || e.Run.Pulls[0].Number != loc.Number {
		return fmt.Errorf("dispatch run name does not match approved pull request and head")
	}
	return nil
}
