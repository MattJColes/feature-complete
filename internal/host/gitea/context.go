package gitea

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

type pullRequest struct {
	Title, Body  string
	ChangedFiles *int   `json:"changed_files"`
	MergeBase    string `json:"merge_base"`
	Base, Head   struct {
		SHA, Ref string
		Repo     struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	}
}

func (g *Gateway) pulls() string { return g.api + "/pulls/" + strconv.Itoa(g.loc.Number) }

func (g *Gateway) metadata(ctx context.Context) (pullRequest, error) {
	var m pullRequest
	raw, _, err := g.get(ctx, g.pulls())
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("decode pull request: %w", err)
	}
	return m, nil
}

func validPath(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.ContainsAny(p, "\\\x00\r\n")
}

// unquoteValue decodes git's C-quoting (the syntax strconv.Unquote reads), as
// applied to a whole header value. A value git did not quote passes through;
// a malformed quote gives "", which fails validPath and so the patch.
func unquoteValue(value string) string {
	if !strings.HasPrefix(value, `"`) {
		return value
	}
	u, err := strconv.Unquote(value)
	if err != nil {
		return ""
	}
	return u
}

// unquoteSide decodes one diff side, quoted or plain, and strips its prefix.
func unquoteSide(side, prefix string) (string, bool) {
	v := unquoteValue(side)
	if !strings.HasPrefix(v, prefix) {
		return "", false
	}
	return strings.TrimPrefix(v, prefix), true
}

// sidePath is the path on a ---/+++ header line: a tab-delimited timestamp is
// dropped, git's quoting decoded and the prefix must match. /dev/null and
// other shapes give "".
func sidePath(value, prefix string) string {
	if i := strings.IndexByte(value, '\t'); i >= 0 {
		value = value[:i]
	}
	p, ok := unquoteSide(value, prefix)
	if !ok {
		return ""
	}
	return p
}

// cutQuoted splits a leading C-quoted string from the rest of s. A
// backslash-escaped byte never closes it; the escapes are left for
// strconv.Unquote to read.
func cutQuoted(s string) (quoted, rest string, ok bool) {
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '"' {
			return s[:i+1], s[i+1:], true
		}
	}
	return "", "", false
}

// splitGitLine splits "diff --git a/old b/new" into its two paths. C-quoted
// sides are unambiguous. Unquoted, an identical split wins; a single candidate
// is taken; several — a path holding " b/" with nothing else to disambiguate —
// fail closed for the rename and ---/+++ lines to resolve.
func splitGitLine(line string) (oldPath, newPath string, ok bool) {
	rest := strings.TrimPrefix(line, "diff --git ")
	if strings.HasPrefix(rest, `"`) {
		var q1, q2 string
		if q1, rest, ok = cutQuoted(rest); !ok {
			return "", "", false
		}
		if q2, rest, ok = cutQuoted(strings.TrimPrefix(rest, " ")); !ok || rest != "" {
			return "", "", false
		}
		var o, n string
		if o, ok = unquoteSide(q1, "a/"); !ok {
			return "", "", false
		}
		if n, ok = unquoteSide(q2, "b/"); !ok {
			return "", "", false
		}
		return o, n, true
	}
	body, found := strings.CutPrefix(rest, "a/")
	if !found {
		return "", "", false
	}
	firstOld, firstNew := "", ""
	candidates := 0
	for pos := 0; ; {
		j := strings.Index(body[pos:], " b/")
		if j < 0 {
			break
		}
		pos += j
		if pos > 0 && pos+3 < len(body) {
			candidates++
			if candidates == 1 {
				firstOld, firstNew = body[:pos], body[pos+3:]
			}
			if body[:pos] == body[pos+3:] {
				return body[:pos], body[pos+3:], true
			}
		}
		pos++
	}
	if candidates == 1 {
		return firstOld, firstNew, true
	}
	return "", "", false
}

// patchFile reads one file's patch header lines, which sit above its first
// hunk: content below a hunk can imitate a header but is never read as one.
func patchFile(patch string) (contract.ChangedFile, error) {
	var added, deleted, renamed bool
	oldPath, newPath := "", ""
	for line := range strings.Lines(patch) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "@@") {
			break
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			var parsed bool
			oldPath, newPath, parsed = splitGitLine(line)
			if !parsed {
				oldPath, newPath = "", ""
			}
		case strings.HasPrefix(line, "new file mode"):
			added = true
		case strings.HasPrefix(line, "deleted file mode"):
			deleted = true
		case strings.HasPrefix(line, "rename from "):
			oldPath, renamed = unquoteValue(strings.TrimPrefix(line, "rename from ")), true
		case strings.HasPrefix(line, "rename to "):
			newPath, renamed = unquoteValue(strings.TrimPrefix(line, "rename to ")), true
		case strings.HasPrefix(line, "--- "):
			oldPath = sidePath(strings.TrimPrefix(line, "--- "), "a/")
		case strings.HasPrefix(line, "+++ "):
			newPath = sidePath(strings.TrimPrefix(line, "+++ "), "b/")
		}
	}
	c := contract.ChangedFile{Path: newPath, Status: "modified"}
	switch {
	case deleted:
		c.Status, c.Path = "removed", oldPath
	case added:
		c.Status = "added"
	case renamed:
		c.Status, c.PreviousPath = "renamed", oldPath
	}
	if !validPath(c.Path) || (renamed && !validPath(oldPath)) {
		return c, fmt.Errorf("invalid or incomplete Gitea patch header")
	}
	return c, nil
}

// patchFiles lists the files a unified diff touches, sorted by path. A patch
// with no readable path, a repeated path or a path git would not emit fails
// closed: the file list must be complete and trustworthy.
func patchFiles(diff string) ([]contract.ChangedFile, error) {
	if diff != "" && !strings.HasPrefix(diff, "diff --git ") {
		return nil, fmt.Errorf("gitea comparison has no file header")
	}
	starts := patchStarts(diff)
	var files []contract.ChangedFile
	seen := map[string]bool{}
	for i, start := range starts {
		end := len(diff)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		c, err := patchFile(diff[start:end])
		if err != nil {
			return nil, err
		}
		if seen[c.Path] {
			return nil, fmt.Errorf("repeated Gitea patch path %q", c.Path)
		}
		seen[c.Path] = true
		files = append(files, c)
	}
	slices.SortFunc(files, func(a, b contract.ChangedFile) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// patchStarts is the offset of every line starting with "diff --git " in the
// diff. Only a line start counts: an added line whose content is itself a
// file header must not split the patch.
func patchStarts(diff string) []int {
	var starts []int
	for offset := 0; offset < len(diff); {
		end := strings.IndexByte(diff[offset:], '\n')
		line := diff[offset:]
		if end >= 0 {
			line = diff[offset : offset+end]
		}
		if strings.HasPrefix(line, "diff --git ") {
			starts = append(starts, offset)
		}
		if end < 0 {
			break
		}
		offset += end + 1
	}
	return starts
}

// PRContext reads the merge base, commits and patch without checking out code.
func (g *Gateway) PRContext(ctx context.Context) (*forge.PRContext, error) {
	m, err := g.metadata(ctx)
	if err != nil {
		return nil, err
	}
	if m.Base.Ref == "" || m.Head.Ref == "" {
		return nil, fmt.Errorf("incomplete Gitea pull request")
	}
	ref := &contract.ForgeRef{Kind: "gitea", Host: g.loc.Host, Repo: g.loc.Repo, Number: g.loc.Number, URL: fmt.Sprintf("%s/%s/pulls/%d", g.origin, g.loc.Repo, g.loc.Number)}
	fork := !strings.EqualFold(m.Head.Repo.FullName, g.loc.Repo)
	ref.FromFork = &fork
	for _, sha := range []string{m.Head.SHA, m.Base.SHA, m.MergeBase} {
		if _, err := forge.PRRunKey(*ref, sha); err != nil {
			return nil, fmt.Errorf("gitea revision: %w", err)
		}
	}
	result := &forge.PRContext{BaseTip: m.Base.SHA, Forge: ref, Title: m.Title, Body: m.Body, Base: contract.Revision{SHA: m.MergeBase, Ref: m.Base.Ref}, Head: contract.Revision{SHA: m.Head.SHA, Ref: m.Head.Ref}}
	// files=false keeps per-commit file lists out of the response; Gitea
	// answers newest first and forge.PRContext.Commits is oldest first.
	commits, err := pages[struct {
		SHA    string
		Commit struct{ Message string }
	}](ctx, g, g.pulls()+"/commits?files=false&verification=false")
	if err != nil {
		return nil, err
	}
	slices.Reverse(commits)
	hasHead := false
	for _, c := range commits {
		hasHead = hasHead || c.SHA == m.Head.SHA
		if _, err := forge.PRRunKey(*ref, c.SHA); err != nil {
			return nil, fmt.Errorf("gitea commit: %w", err)
		}
		result.Commits = append(result.Commits, contract.Commit{SHA: c.SHA, Message: c.Commit.Message})
	}
	if !hasHead {
		return nil, fmt.Errorf("gitea commits omit the pull request head")
	}
	raw, contentType, err := g.get(ctx, g.api+"/compare/"+m.Base.SHA+"..."+m.Head.SHA+"?output=diff&files=false&verification=false")
	if err != nil {
		return nil, err
	}
	if strings.Contains(contentType, "application/json") {
		return nil, fmt.Errorf("gitea comparison answered JSON, not a diff")
	}
	result.Diff = string(raw)
	files, err := patchFiles(result.Diff)
	if err != nil {
		return nil, err
	}
	if m.ChangedFiles != nil && len(files) != *m.ChangedFiles {
		return nil, fmt.Errorf("incomplete Gitea comparison: %d patches for %d files", len(files), *m.ChangedFiles)
	}
	result.Files = files
	// These endpoints are addressed by number, so a push can mix revisions.
	current, err := g.metadata(ctx)
	if err != nil {
		return nil, err
	}
	if current.Head.SHA != m.Head.SHA || current.Base.SHA != m.Base.SHA || current.MergeBase != m.MergeBase ||
		current.Title != m.Title || current.Body != m.Body || !sameCount(current.ChangedFiles, m.ChangedFiles) {
		return nil, fmt.Errorf("pull request changed while reading context")
	}
	return result, nil
}

// sameCount compares two optional counts; nil differs from any value.
func sameCount(a, b *int) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return a == nil || *a == *b
}
