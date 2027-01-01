package azuredevops

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

type prMetadata struct {
	Title         string
	Description   string
	SourceRefName string          `json:"sourceRefName"`
	TargetRefName string          `json:"targetRefName"`
	ForkSource    json.RawMessage `json:"forkSource"`
}

type iteration struct {
	ID              int
	SourceRefCommit commitRef `json:"sourceRefCommit"`
	CommonRefCommit commitRef `json:"commonRefCommit"`
	TargetRefCommit commitRef `json:"targetRefCommit"`
}

type commitRef struct {
	CommitID string `json:"commitId"`
}

type changeEntry struct {
	Item struct {
		Path          string
		IsFolder      bool   `json:"isFolder"`
		GitObjectType string `json:"gitObjectType"`
	}
	OriginalPath string
	ChangeType   changeType
}

type changesResponse struct {
	ChangeEntries     []changeEntry `json:"changeEntries"`
	NextSkip          int           `json:"nextSkip"`
	ContinuationToken string        `json:"continuationToken"`
}

func (g *Gateway) metadata(ctx context.Context) (prMetadata, error) {
	var m prMetadata
	if err := g.getJSON(ctx, g.prURL, nil, &m); err != nil {
		return m, err
	}
	if m.SourceRefName == "" || m.TargetRefName == "" {
		return m, fmt.Errorf("incomplete Azure DevOps pull request")
	}
	return m, nil
}

func (g *Gateway) latestIteration(ctx context.Context) (iteration, error) {
	var response struct {
		Value []iteration `json:"value"`
	}
	if err := g.getJSON(ctx, g.pull("/iterations"), nil, &response); err != nil {
		return iteration{}, err
	}
	if len(response.Value) == 0 {
		return iteration{}, fmt.Errorf("no Azure DevOps iterations")
	}
	latest := response.Value[0]
	for _, candidate := range response.Value[1:] {
		if candidate.ID > latest.ID {
			latest = candidate
		}
	}
	if latest.ID <= 0 || latest.SourceRefCommit.CommitID == "" || latest.CommonRefCommit.CommitID == "" {
		return iteration{}, fmt.Errorf("incomplete Azure DevOps iteration")
	}
	return latest, nil
}

func (g *Gateway) changes(ctx context.Context, iterationID int, compareTo string) ([]change, error) {
	query := url.Values{"$top": {"301"}, "$compareTo": {compareTo}}
	var response changesResponse
	if err := g.getJSON(ctx, fmt.Sprintf("%s/iterations/%d/changes", g.prURL, iterationID), query, &response); err != nil {
		return nil, err
	}
	if response.NextSkip != 0 || response.ContinuationToken != "" {
		return nil, fmt.Errorf("change list for Azure DevOps is truncated")
	}
	if len(response.ChangeEntries) > 300 {
		return nil, fmt.Errorf("pull request changes more than 300 files in Azure DevOps")
	}
	var changes []change
	seen := map[string]bool{}
	for _, entry := range response.ChangeEntries {
		item := entry.Item
		if item.IsFolder || item.GitObjectType == "tree" {
			continue
		}
		path := strings.TrimPrefix(item.Path, "/")
		original := strings.TrimPrefix(entry.OriginalPath, "/")
		if path == "" {
			return nil, fmt.Errorf("invalid Azure DevOps changed path")
		}
		if !validRepoPath(path) || (entry.OriginalPath != "" && !validRepoPath(original)) {
			return nil, fmt.Errorf("invalid Azure DevOps changed path")
		}
		c, err := entry.change(path, original)
		if err != nil {
			return nil, err
		}
		if seen[c.path()] {
			return nil, fmt.Errorf("duplicate Azure DevOps changed path")
		}
		seen[c.path()] = true
		changes = append(changes, c)
	}
	return changes, nil
}

type change struct {
	oldPath, newPath string
	status           string
}

func (e changeEntry) change(path, original string) (change, error) {
	kinds := e.ChangeType.kinds()
	switch {
	case kinds["delete"]:
		return change{oldPath: path, status: "removed"}, nil
	case kinds["add"], kinds["undelete"]:
		return change{newPath: path, status: "added"}, nil
	case kinds["rename"] && original != "" && original != path:
		return change{oldPath: original, newPath: path, status: "renamed"}, nil
	default:
		return change{oldPath: path, newPath: path, status: "modified"}, nil
	}
}

func validRepoPath(path string) bool {
	if path == "" || path == "." || !fs.ValidPath(path) || strings.ContainsAny(path, "\\\x00\r\n") {
		return false
	}
	for _, r := range path {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

type changeType struct{ flags map[string]bool }

func (c changeType) kinds() map[string]bool { return c.flags }

func (c *changeType) UnmarshalJSON(data []byte) error {
	c.flags = map[string]bool{}
	var number int
	if err := json.Unmarshal(data, &number); err == nil {
		for name, bit := range map[string]int{"add": 1, "edit": 2, "rename": 8, "delete": 16, "undelete": 32} {
			c.flags[name] = number&bit != 0
		}
		return nil
	}
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return fmt.Errorf("invalid Azure DevOps change type")
	}
	for _, part := range strings.Split(text, ",") {
		if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
			c.flags[part] = true
		}
	}
	return nil
}

func branchRef(name string) string { return strings.TrimPrefix(name, "refs/heads/") }

// escapedRepo is loc.Repo with each segment percent-encoded: the run key
// rejects white space, so "acme/My Project/repo" becomes "acme/My%20Project/repo".
func escapedRepo(repo string) string {
	parts := strings.Split(repo, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// PRContext reads the pull request metadata, commits and synthesised diff.
func (g *Gateway) PRContext(ctx context.Context) (*forge.PRContext, error) {
	m, err := g.metadata(ctx)
	if err != nil {
		return nil, err
	}
	latest, err := g.latestIteration(ctx)
	if err != nil {
		return nil, err
	}
	headSHA, baseSHA := latest.SourceRefCommit.CommitID, latest.CommonRefCommit.CommitID
	baseTip := latest.TargetRefCommit.CommitID
	tipBefore := baseTip
	fork := len(m.ForkSource) > 0 && string(m.ForkSource) != "null"
	ref := &contract.ForgeRef{Kind: "azure-devops", Host: g.loc.Host, Repo: escapedRepo(g.loc.Repo), Number: g.loc.Number, URL: g.prWebURL(), FromFork: &fork}
	for _, sha := range []string{headSHA, baseSHA} {
		if _, err := forge.PRRunKey(*ref, sha); err != nil {
			return nil, fmt.Errorf("invalid Azure DevOps revision: %w", err)
		}
	}
	if _, err := forge.PRRunKey(*ref, baseTip); err != nil {
		baseTip = baseSHA
	}
	result := &forge.PRContext{
		BaseTip: baseTip, Forge: ref, Title: m.Title, Body: m.Description,
		Base: contract.Revision{Ref: branchRef(m.TargetRefName), SHA: baseSHA},
		Head: contract.Revision{Ref: branchRef(m.SourceRefName), SHA: headSHA},
	}
	changes, err := g.changes(ctx, latest.ID, "0")
	if err != nil {
		return nil, err
	}
	slices.SortFunc(changes, func(a, b change) int { return strings.Compare(a.path(), b.path()) })
	for _, c := range changes {
		previous := ""
		if c.status == "renamed" {
			previous = c.oldPath
		}
		result.Files = append(result.Files, contract.ChangedFile{Path: c.path(), PreviousPath: previous, Status: c.status})
	}
	diff, err := g.buildDiff(ctx, changes, baseSHA, headSHA)
	if err != nil {
		return nil, err
	}
	result.Diff = diff
	var commitsResponse struct {
		Value []struct {
			CommitID string `json:"commitId"`
			Comment  string
		} `json:"value"`
		ContinuationToken string `json:"continuationToken"`
	}
	if err := g.getJSON(ctx, g.pull("/commits"), nil, &commitsResponse); err != nil {
		return nil, err
	}
	if commitsResponse.ContinuationToken != "" {
		return nil, fmt.Errorf("commits for Azure DevOps pull request are truncated")
	}
	hasHead := false
	for _, commit := range commitsResponse.Value {
		if _, err := forge.PRRunKey(*ref, commit.CommitID); err != nil {
			return nil, fmt.Errorf("invalid Azure DevOps commit: %w", err)
		}
		hasHead = hasHead || commit.CommitID == headSHA
		result.Commits = append(result.Commits, contract.Commit{SHA: commit.CommitID, Message: commit.Comment})
	}
	// Azure lists commits newest first; the port requires oldest first.
	slices.Reverse(result.Commits)
	if !hasHead {
		return nil, fmt.Errorf("commits for Azure DevOps pull request omit head")
	}
	current, err := g.metadata(ctx)
	if err != nil {
		return nil, err
	}
	currentIteration, err := g.latestIteration(ctx)
	if err != nil {
		return nil, err
	}
	if current.Title != m.Title || current.Description != m.Description ||
		current.SourceRefName != m.SourceRefName || current.TargetRefName != m.TargetRefName ||
		string(current.ForkSource) != string(m.ForkSource) ||
		currentIteration.SourceRefCommit.CommitID != headSHA || currentIteration.CommonRefCommit.CommitID != baseSHA ||
		currentIteration.TargetRefCommit.CommitID != tipBefore {
		return nil, fmt.Errorf("pull request changed while reading context")
	}
	return result, nil
}

func (c change) path() string {
	if c.newPath != "" {
		return c.newPath
	}
	return c.oldPath
}

func (g *Gateway) prWebURL() string {
	parts := strings.Split(g.loc.Repo, "/")
	if g.loc.Host == "dev.azure.com" {
		return "https://dev.azure.com/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/_git/" + url.PathEscape(parts[2]) + "/pullrequest/" + fmt.Sprint(g.loc.Number)
	}
	return "https://" + g.loc.Host + "/" + url.PathEscape(parts[1]) + "/_git/" + url.PathEscape(parts[2]) + "/pullrequest/" + fmt.Sprint(g.loc.Number)
}

// requireHead confirms sha is the pull request's current head and returns the
// head's iteration id.
func (g *Gateway) requireHead(ctx context.Context, sha string) (int, error) {
	if len(sha) != 40 && len(sha) != 64 {
		return 0, fmt.Errorf("expected the current Azure DevOps pull request head")
	}
	for _, r := range sha {
		if r < '0' || r > 'f' || (r > '9' && r < 'a') {
			return 0, fmt.Errorf("expected the current Azure DevOps pull request head")
		}
	}
	latest, err := g.latestIteration(ctx)
	if err != nil {
		return 0, err
	}
	if latest.SourceRefCommit.CommitID != sha {
		return 0, fmt.Errorf("expected the current Azure DevOps pull request head")
	}
	return latest.ID, nil
}
