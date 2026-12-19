package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

type mergeRequest struct {
	IID                     int
	Title, Description, SHA string
	Source                  int64  `json:"source_project_id"`
	Target                  int64  `json:"target_project_id"`
	SourceBranch            string `json:"source_branch"`
	TargetBranch            string `json:"target_branch"`
	Count                   string `json:"changes_count"`
	Refs                    struct {
		Base  string `json:"base_sha"`
		Head  string `json:"head_sha"`
		Start string `json:"start_sha"`
	} `json:"diff_refs"`
}

func (g *Gateway) metadata(ctx context.Context) (mergeRequest, error) {
	var m mergeRequest
	raw, _, err := g.get(ctx, g.mr)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("decode merge request: %w", err)
	}
	if m.IID != g.loc.Number || m.Source <= 0 || m.Target <= 0 || m.SourceBranch == "" || m.TargetBranch == "" || m.SHA != m.Refs.Head {
		return m, fmt.Errorf("incomplete or inconsistent GitLab merge request")
	}
	return m, nil
}

type file struct {
	Path     string `json:"new_path"`
	Old      string `json:"old_path"`
	Added    bool   `json:"new_file"`
	Deleted  bool   `json:"deleted_file"`
	Renamed  bool   `json:"renamed_file"`
	TooLarge bool   `json:"too_large"`
}

func (f file) change() (contract.ChangedFile, error) {
	c := contract.ChangedFile{Path: f.Path, Status: "modified"}
	switch {
	case f.Added:
		c.Status = "added"
	case f.Deleted:
		c.Status, c.Path = "removed", f.Old
	case f.Renamed:
		c.Status, c.PreviousPath = "renamed", f.Old
	}
	if f.TooLarge || !validPath(c.Path) || (f.Renamed && !validPath(f.Old)) {
		return c, fmt.Errorf("invalid or incomplete GitLab file diff")
	}
	return c, nil
}

func validPath(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.ContainsAny(p, "\\\x00\r\n")
}

// PRContext reads the merge base, commits and patch without checking out code.
func (g *Gateway) PRContext(ctx context.Context) (*forge.PRContext, error) {
	m, err := g.metadata(ctx)
	if err != nil {
		return nil, err
	}
	count, err := strconv.Atoi(m.Count)
	if err != nil || count < 0 {
		return nil, fmt.Errorf("GitLab change count is unavailable or capped")
	}
	fork := m.Source != m.Target
	ref := &contract.ForgeRef{Kind: "gitlab", Host: g.loc.Host, Repo: g.loc.Repo, Number: g.loc.Number, URL: fmt.Sprintf("%s/%s/-/merge_requests/%d", g.origin, g.loc.Repo, g.loc.Number), FromFork: &fork}
	result := &forge.PRContext{Forge: ref, Title: m.Title, Body: m.Description, Base: contract.Revision{SHA: m.Refs.Base, Ref: m.TargetBranch}, Head: contract.Revision{SHA: m.Refs.Head, Ref: m.SourceBranch}}
	for _, sha := range []string{m.Refs.Head, m.Refs.Base} {
		if _, err := forge.PRRunKey(*ref, sha); err != nil {
			return nil, fmt.Errorf("GitLab revision: %w", err)
		}
	}
	commits, err := pages[struct{ ID, Message string }](ctx, g, g.mr+"/commits")
	if err != nil {
		return nil, err
	}
	slices.Reverse(commits)
	hasHead := false
	for _, c := range commits {
		hasHead = hasHead || c.ID == m.Refs.Head
		if _, err := forge.PRRunKey(*ref, c.ID); err != nil {
			return nil, fmt.Errorf("GitLab commit: %w", err)
		}
		result.Commits = append(result.Commits, contract.Commit{SHA: c.ID, Message: c.Message})
	}
	if !hasHead && count != 0 {
		return nil, fmt.Errorf("GitLab commits omit the merge request head")
	}
	files, err := pages[file](ctx, g, g.mr+"/diffs")
	if err != nil {
		return nil, err
	}
	if len(files) != count {
		return nil, fmt.Errorf("incomplete GitLab file list")
	}
	for _, f := range files {
		c, err := f.change()
		if err != nil {
			return nil, err
		}
		result.Files = append(result.Files, c)
	}
	slices.SortFunc(result.Files, func(a, b contract.ChangedFile) int { return strings.Compare(a.Path, b.Path) })
	raw, _, err := g.get(ctx, g.mr+"/raw_diffs")
	if err != nil {
		return nil, err
	}
	result.Diff = string(raw)
	patches := 0
	for line := range strings.Lines(result.Diff) {
		if strings.HasPrefix(line, "diff --git ") {
			patches++
		}
	}
	if patches != count {
		return nil, fmt.Errorf("incomplete GitLab patch")
	}
	// These endpoints are addressed by IID, so a push can mix revisions.
	current, err := g.metadata(ctx)
	if err != nil {
		return nil, err
	}
	if current != m {
		return nil, fmt.Errorf("merge request changed while reading context")
	}
	return result, nil
}

// Manifest reads the merge base configuration without a checkout.
func (g *Gateway) Manifest(ctx context.Context, sha string) ([]byte, error) {
	if (len(sha) != 40 && len(sha) != 64) || strings.Trim(sha, "0123456789abcdef") != "" {
		return nil, fmt.Errorf("invalid GitLab manifest revision")
	}
	raw, _, err := g.get(ctx, g.project+"/repository/files/.feature-complete.yml/raw?ref="+sha)
	return raw, err
}
