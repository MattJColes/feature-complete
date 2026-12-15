package local

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// gitTimeout caps one git command. It only stops a hung git, never a slow
// one. A default to tune, taken from lgtmaybe; not measured here.
const gitTimeout = 120 * time.Second

// idLength is how many hex digits of a SHA-256 the run key keeps for the
// repo ID and the worktree digest.
const idLength = 16

// diffArgs is git diff with its output shape pinned, so a user's
// diff.noprefix, colour, external diff or textconv settings cannot change
// what fcx reads.
func diffArgs(extra ...string) []string {
	return append([]string{"diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/"}, extra...)
}

// baseCandidates are tried in order when origin/HEAD is not set. Remote
// branches come before local ones, so a stale local main is the last resort.
func baseCandidates() []string {
	return []string{"origin/main", "origin/master", "main", "master"}
}

// Options says what to read from the worktree.
type Options struct {
	// Dir is any directory inside the worktree.
	Dir string
	// Base names the base ref. Empty resolves it as lgtmaybe does.
	Base string
	// Working adds uncommitted edits and untracked, non-ignored files.
	Working bool
}

// Gateway reads a local worktree as a change. It posts nothing: a local run
// writes its report to disk instead.
type Gateway struct {
	root    string
	baseRef string
	working bool
}

var _ forge.Gateway = (*Gateway)(nil)

// New opens the worktree containing opts.Dir and resolves its base.
func New(ctx context.Context, opts Options) (*Gateway, error) {
	out, err := git(ctx, opts.Dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a git repository (run fcx from inside one): %w", err)
	}
	g := &Gateway{root: strings.TrimSpace(string(out)), working: opts.Working}
	if _, err := g.git(ctx, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		return nil, fmt.Errorf("the repository has no commits yet: %w", err)
	}
	if opts.Base != "" {
		if !g.refExists(ctx, opts.Base) {
			return nil, fmt.Errorf("base ref %q not found; check the name, or run git fetch "+
				"and name the remote branch, such as --base origin/main", opts.Base)
		}
		g.baseRef = opts.Base
		return g, nil
	}
	g.baseRef = g.defaultBase(ctx)
	return g, nil
}

// Root is the worktree's top folder.
func (g *Gateway) Root() string { return g.root }

// defaultBase is origin/HEAD, else the first of baseCandidates that exists,
// else HEAD, which compares the branch with itself.
func (g *Gateway) defaultBase(ctx context.Context) string {
	if out, err := g.git(ctx, "rev-parse", "--abbrev-ref", "origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(string(out)); ref != "" && ref != "origin/HEAD" {
			return ref
		}
	}
	for _, ref := range baseCandidates() {
		if g.refExists(ctx, ref) {
			return ref
		}
	}
	return "HEAD"
}

func (g *Gateway) refExists(ctx context.Context, ref string) bool {
	_, err := g.git(ctx, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

// PRContext reads the change from git. Without Working it is the branch's
// commits since the merge base. With Working it is the worktree as it is
// now, untracked files included, against the same merge base.
func (g *Gateway) PRContext(ctx context.Context) (*forge.PRContext, error) {
	head, err := g.revParse(ctx, "HEAD")
	if err != nil {
		return nil, err
	}
	mergeBase, err := g.mergeBase(ctx)
	if err != nil {
		return nil, err
	}
	// Without Working, diff the merge base with HEAD; with it, diff the merge
	// base with the worktree.
	spec := []string{mergeBase, head}
	if g.working {
		spec = []string{mergeBase}
	}
	diff, err := g.git(ctx, diffArgs(append([]string{"-M"}, spec...)...)...)
	if err != nil {
		return nil, err
	}
	files, err := g.changedFiles(ctx, spec)
	if err != nil {
		return nil, err
	}
	if g.working {
		untracked, err := g.untracked(ctx)
		if err != nil {
			return nil, err
		}
		for _, path := range untracked {
			patch, err := g.newFilePatch(ctx, path)
			if err != nil {
				return nil, err
			}
			diff = append(diff, patch...)
			files = append(files, contract.ChangedFile{Path: path, Status: "added"})
		}
		slices.SortFunc(files, func(a, b contract.ChangedFile) int { return strings.Compare(a.Path, b.Path) })
	}
	commits, err := g.commits(ctx, mergeBase)
	if err != nil {
		return nil, err
	}
	branch := g.branch(ctx)
	return &forge.PRContext{
		Base:    contract.Revision{Ref: g.baseRef, SHA: mergeBase},
		Head:    contract.Revision{Ref: branch, SHA: head},
		Title:   title(commits, branch),
		Body:    body(commits),
		Commits: commits,
		Files:   files,
		Diff:    string(diff),
	}, nil
}

// revParse resolves ref to a full commit SHA.
func (g *Gateway) revParse(ctx context.Context, ref string) (string, error) {
	out, err := g.git(ctx, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// mergeBase is where HEAD left the base ref. Measuring from it, not from the
// base ref's tip, keeps commits that are only on the base from showing as
// reversed changes, and gives base photos the code the branch started from.
func (g *Gateway) mergeBase(ctx context.Context) (string, error) {
	out, err := g.git(ctx, "merge-base", g.baseRef, "HEAD")
	if err != nil {
		return "", fmt.Errorf("no merge base between %s and HEAD: %w", g.baseRef, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// changedFiles lists the files spec touches with their status and line
// counts, sorted by path.
func (g *Gateway) changedFiles(ctx context.Context, spec []string) ([]contract.ChangedFile, error) {
	status, err := g.git(ctx, append([]string{"diff", "--no-ext-diff", "--name-status", "-z", "-M"}, spec...)...)
	if err != nil {
		return nil, err
	}
	files, err := parseNameStatus(status)
	if err != nil {
		return nil, err
	}
	numstat, err := g.git(ctx, append([]string{"diff", "--no-ext-diff", "--no-textconv", "--numstat", "-z", "-M"}, spec...)...)
	if err != nil {
		return nil, err
	}
	counts, err := parseNumstat(numstat)
	if err != nil {
		return nil, err
	}
	for i := range files {
		if c, ok := counts[files[i].Path]; ok {
			files[i].Additions, files[i].Deletions = c[0], c[1]
		}
	}
	slices.SortFunc(files, func(a, b contract.ChangedFile) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// parseNameStatus reads git diff --name-status -z: a status field, then one
// path, or two for a rename or copy, each ending in NUL.
func parseNameStatus(out []byte) ([]contract.ChangedFile, error) {
	fields := splitNUL(out)
	var files []contract.ChangedFile
	for i := 0; i < len(fields); {
		code := fields[i]
		if code == "" {
			return nil, errors.New("git diff --name-status: empty status")
		}
		paths := 1
		if code[0] == 'R' || code[0] == 'C' {
			paths = 2
		}
		if i+paths >= len(fields) {
			return nil, fmt.Errorf("git diff --name-status: status %q without its path", code)
		}
		f := contract.ChangedFile{Path: fields[i+paths]}
		switch code[0] {
		case 'A', 'C':
			f.Status = "added"
		case 'D':
			f.Status = "removed"
		case 'R':
			f.Status, f.PreviousPath = "renamed", fields[i+1]
		default: // M, T (type change), U (unmerged)
			f.Status = "modified"
		}
		files = append(files, f)
		i += paths + 1
	}
	return files, nil
}

// parseNumstat reads git diff --numstat -z into added and deleted line counts
// by new path. A binary file has no counts. A rename's entry ends its count
// field with a NUL and then gives the old and new paths.
func parseNumstat(out []byte) (map[string][2]*int, error) {
	fields := splitNUL(out)
	counts := map[string][2]*int{}
	for i := 0; i < len(fields); i++ {
		parts := strings.SplitN(fields[i], "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("git diff --numstat: malformed entry %q", fields[i])
		}
		path := parts[2]
		if path == "" { // a rename: old and new paths follow
			if i+2 >= len(fields) {
				return nil, errors.New("git diff --numstat: rename without its paths")
			}
			path = fields[i+2]
			i += 2
		}
		counts[path] = [2]*int{count(parts[0]), count(parts[1])}
	}
	return counts, nil
}

func count(s string) *int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil // "-" for a binary file
	}
	return &n
}

func splitNUL(out []byte) []string {
	s := strings.TrimSuffix(string(out), "\x00")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x00")
}

// untracked lists untracked files git does not ignore, sorted.
func (g *Gateway) untracked(ctx context.Context) ([]string, error) {
	out, err := g.git(ctx, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	paths := splitNUL(out)
	slices.Sort(paths)
	return paths, nil
}

// newFilePatch is the patch git would show for path had it been added. git
// diff --no-index exits 1 when the inputs differ, which is the normal case.
func (g *Gateway) newFilePatch(ctx context.Context, path string) ([]byte, error) {
	out, err := g.git(ctx, diffArgs("--no-index", "--", os.DevNull, path)...)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return out, nil
	}
	return out, err
}

// commits are the change's commits, oldest first, with full messages.
func (g *Gateway) commits(ctx context.Context, mergeBase string) ([]contract.Commit, error) {
	out, err := g.git(ctx, "log", "-z", "--reverse", "--format=%H%x1f%B", mergeBase+"..HEAD")
	if err != nil {
		return nil, err
	}
	var commits []contract.Commit
	for _, entry := range splitNUL(out) {
		sha, msg, ok := strings.Cut(entry, "\x1f")
		if !ok {
			return nil, fmt.Errorf("git log: malformed entry %q", entry)
		}
		commits = append(commits, contract.Commit{SHA: sha, Message: strings.TrimSpace(msg)})
	}
	return commits, nil
}

// branch is the checked-out branch, or "" on a detached HEAD.
func (g *Gateway) branch(ctx context.Context) string {
	out, err := g.git(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	if b := strings.TrimSpace(string(out)); b != "HEAD" {
		return b
	}
	return ""
}

// title is the one commit's subject, else the branch name, else the newest
// commit's subject. A local change has no pull request title, and these are
// the closest thing to one.
func title(commits []contract.Commit, branch string) string {
	subject := func(c contract.Commit) string {
		s, _, _ := strings.Cut(c.Message, "\n")
		return s
	}
	switch {
	case len(commits) == 1:
		return subject(commits[0])
	case branch != "":
		return branch
	case len(commits) > 0:
		return subject(commits[len(commits)-1])
	}
	return "Uncommitted changes"
}

// body is every commit message, oldest first: locally the commits are the
// description.
func body(commits []contract.Commit) string {
	msgs := make([]string, len(commits))
	for i, c := range commits {
		msgs[i] = c.Message
	}
	return strings.Join(msgs, "\n\n")
}

// PostSummary posts nothing. A local run writes report.md instead.
func (g *Gateway) PostSummary(context.Context, forge.Summary) error { return nil }

// PostIssueComment posts nothing. A local run has no conversation.
func (g *Gateway) PostIssueComment(context.Context, string) error { return nil }

// RunKey is fc/1/local/<repo id>/<head sha>/<worktree digest>. The repo ID
// hashes the root commits, so every clone of a repo shares it. The worktree
// digest hashes what the run reads beyond HEAD: nothing without Working, and
// with it every path that differs from HEAD, untracked, non-ignored files
// included, so a new edit or a new file is a new run.
func (g *Gateway) RunKey(ctx context.Context) (string, error) {
	roots, err := g.git(ctx, "rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		return "", err
	}
	lines := strings.Fields(string(roots))
	slices.Sort(lines)
	repoID := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	head, err := g.revParse(ctx, "HEAD")
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	if g.working {
		if err := g.worktreeDigest(ctx, digest); err != nil {
			return "", err
		}
	}
	return strings.Join([]string{"fc/1/local",
		hex.EncodeToString(repoID[:])[:idLength], head,
		hex.EncodeToString(digest.Sum(nil))[:idLength]}, "/"), nil
}

// worktreeDigest writes one record per path that differs from HEAD into h:
// tracked paths git diff HEAD names, and untracked ones it misses (the
// spike's finding 8). Each record holds the path and what is on disk now,
// so a staged edit and the same edit unstaged give the same digest: the run
// reads the worktree, not the index. A clean worktree writes nothing.
func (g *Gateway) worktreeDigest(ctx context.Context, h io.Writer) error {
	tracked, err := g.git(ctx, "diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", "HEAD")
	if err != nil {
		return err
	}
	untracked, err := g.untracked(ctx)
	if err != nil {
		return err
	}
	paths := append(splitNUL(tracked), untracked...)
	slices.Sort(paths)
	for _, path := range slices.Compact(paths) {
		state, err := fileState(filepath.Join(g.root, filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(h, "%s\x00%s\n", path, state); err != nil {
			return fmt.Errorf("digest: %w", err)
		}
	}
	return nil
}

// fileState describes a path as it is on disk: deleted, a symlink and its
// target, or a file's executable bit and content hash. It never follows a
// link out of the worktree.
func fileState(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "deleted", nil
	}
	if err != nil {
		return "", fmt.Errorf("digest: %w", err)
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return "", fmt.Errorf("digest: %w", err)
		}
		return "symlink " + target, nil
	case info.Mode().IsRegular():
		f, err := os.Open(path) //nolint:gosec // a changed file inside the user's own worktree
		if err != nil {
			return "", fmt.Errorf("digest: %w", err)
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return "", fmt.Errorf("digest %s: %w", path, err)
		}
		kind := "file"
		if info.Mode()&0o111 != 0 {
			kind = "executable"
		}
		return kind + " " + hex.EncodeToString(h.Sum(nil)), nil
	}
	// A submodule or nested repo: its own commits are not the change.
	return info.Mode().Type().String(), nil
}

// Describe is the first lines fcx prints for a local run: the base it
// resolved, the head and how much changed, and the run key.
func Describe(pr *forge.PRContext, runKey string) string {
	short := func(sha string) string { return sha[:min(12, len(sha))] }
	head := pr.Head.Ref
	if head == "" {
		head = "detached HEAD"
	}
	noun := "files"
	if len(pr.Files) == 1 {
		noun = "file"
	}
	return fmt.Sprintf("fcx: base %s at %s\nfcx: head %s at %s, %d %s changed\nfcx: run key %s\n",
		pr.Base.Ref, short(pr.Base.SHA), head, short(pr.Head.SHA), len(pr.Files), noun, runKey)
}

func (g *Gateway) git(ctx context.Context, args ...string) ([]byte, error) {
	return git(ctx, g.root, args...)
}

// git runs git in dir with a timeout and returns stdout. A failure carries
// git's stderr; stdout is returned too, for commands whose exit code is data.
func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	// core.quotePath=false prints a non-ASCII path as itself, not as a quoted
	// octal string that no file system can open.
	full := append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...) //nolint:gosec // fixed binary; arguments built here, no shell
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s: timed out after %s: %w", strings.Join(args, " "), gitTimeout, ctx.Err())
		}
		return stdout.Bytes(), fmt.Errorf("git %s: %s: %w", strings.Join(args, " "),
			strings.TrimSpace(stderr.String()), err)
	}
	return stdout.Bytes(), nil
}
