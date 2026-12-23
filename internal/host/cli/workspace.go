package cli

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// The run folder's layout. Paths are relative to the run folder, as the run
// request wants them.
const (
	headDir     = "head"
	baseDir     = "base"
	evidenceDir = "evidence"
	diffFile    = "change.diff"
	mapFile     = "feature-map.md"
	requestFile = "run-request.json"
	runnerLog   = "runner.log"
	reportMD    = "report.md"
	reportHTML  = "report.html"
)

// A checkout's modes are a git clone's. The app's build reads it as
// whoever its image runs as, which is often not the user fcx runs as.
const (
	checkoutDir  os.FileMode = 0o755
	checkoutFile os.FileMode = 0o644
	checkoutExec os.FileMode = 0o755
)

// stateDir is where fc-runner keeps durable state, inside the run folder.
func stateDir() string { return filepath.Join(".fc", "state") }

// runID names a run's folder under .fc/runs: the head commit's first 12
// digits and the worktree digest for a local key, else a hash of the key.
func runID(key string) string {
	parts := strings.Split(key, "/")
	if len(parts) == 6 && parts[2] == "local" && len(parts[4]) >= 12 && isHex(parts[4]) && isHex(parts[5]) {
		return parts[4][:12] + "-" + parts[5]
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:16]
}

func isHex(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return s != ""
}

// ignoreRuns writes .fc/.gitignore holding "*", so run folders never show
// as changes, and never join a later --working run's digest.
func ignoreRuns(root string) error {
	dir := filepath.Join(root, ".fc")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("make %s: %w", dir, err)
	}
	p := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	if err := os.WriteFile(p, []byte("*\n"), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", p, err)
	}
	return nil
}

// checkout writes the tree of commit into dir with git archive. Nothing in
// the tree runs: fcx only writes files, and every write goes through an
// os.Root, so a symlink in the change cannot make fcx write outside dir.
func checkout(ctx context.Context, repo, commit, dir string) error {
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "archive", "--format=tar", commit) //nolint:gosec // fixed binary; commit is a SHA git resolved
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("git archive: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git archive: %w", err)
	}
	extractErr := extract(out, dir)
	// Tar EOF can precede pipe EOF. Git cannot exit while a final block of
	// padding is stuck in a full pipe, even when extraction succeeded.
	_, drainErr := io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git archive %s: %s: %w", commit, strings.TrimSpace(stderr.String()), err)
	}
	if drainErr != nil {
		return errors.Join(extractErr, fmt.Errorf("drain git archive: %w", drainErr))
	}
	return extractErr
}

// extract unpacks a tar stream into dir through an os.Root.
func extract(r io.Reader, dir string) error {
	if err := os.MkdirAll(dir, checkoutDir); err != nil { //nolint:gosec // a checkout, readable as a git clone is
		return fmt.Errorf("make %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the checkout: %w", err)
		}
		name := path.Clean(h.Name)
		if name == "." || h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("the checkout holds a path that leaves it: %q", h.Name)
		}
		if err := writeEntry(root, filepath.FromSlash(name), h, tr); err != nil {
			return err
		}
	}
}

func writeEntry(root *os.Root, name string, h *tar.Header, r io.Reader) error {
	if dir := filepath.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, checkoutDir); err != nil {
			return fmt.Errorf("checkout %s: %w", name, err)
		}
	}
	switch h.Typeflag {
	case tar.TypeDir:
		if err := root.MkdirAll(name, checkoutDir); err != nil {
			return fmt.Errorf("checkout %s: %w", name, err)
		}
	case tar.TypeSymlink:
		if err := root.Symlink(h.Linkname, name); err != nil {
			return fmt.Errorf("checkout %s: %w", name, err)
		}
	case tar.TypeReg:
		mode := checkoutFile
		if h.Mode&0o111 != 0 {
			mode = checkoutExec
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return fmt.Errorf("checkout %s: %w", name, err)
		}
		_, cerr := io.Copy(f, r)
		if err := errors.Join(cerr, f.Close()); err != nil {
			return fmt.Errorf("checkout %s: %w", name, err)
		}
	}
	// Anything else, such as a submodule, is not part of the tree's files.
	return nil
}

// copyWorktree writes the files of the worktree as they are now into dir:
// every tracked file still on disk and every untracked file git does not
// ignore. It reads with Lstat and writes symlinks as symlinks, through an
// os.Root.
func copyWorktree(ctx context.Context, repo, dir string) error {
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "-c", "core.quotePath=false", //nolint:gosec // fixed binary and arguments
		"ls-files", "-z", "--cached", "--others", "--exclude-standard")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	if err := os.MkdirAll(dir, checkoutDir); err != nil { //nolint:gosec // a checkout, readable as a git clone is
		return fmt.Errorf("make %s: %w", dir, err)
	}
	src, err := os.OpenRoot(repo)
	if err != nil {
		return fmt.Errorf("open %s: %w", repo, err)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = dst.Close() }()
	seen := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		name := filepath.FromSlash(rel)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("git listed a path that leaves the worktree: %q", rel)
		}
		if err := copyOne(src, dst, name); err != nil {
			return err
		}
	}
	return nil
}

func copyOne(src, dst *os.Root, name string) error {
	info, err := src.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // deleted in the worktree
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := dst.MkdirAll(dir, checkoutDir); err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := src.Readlink(name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if err := dst.Symlink(target, name); err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
	case info.Mode().IsRegular():
		in, err := src.Open(name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		defer func() { _ = in.Close() }()
		mode := checkoutFile
		if info.Mode()&0o111 != 0 {
			mode = checkoutExec
		}
		outFile, err := dst.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
		_, cerr := io.Copy(outFile, in)
		if err := errors.Join(cerr, outFile.Close()); err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
	}
	// A submodule or other special file is not copied.
	return nil
}

// showAt returns the file at rel in commit, or nil when the commit has none.
func showAt(ctx context.Context, repo, commit, rel string) ([]byte, error) {
	listed, err := exec.CommandContext(ctx, "git", "-C", repo, "ls-tree", "--name-only", commit, "--", rel).Output() //nolint:gosec // fixed binary; arguments built here
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", rel, err)
	}
	if strings.TrimSpace(string(listed)) == "" {
		return nil, nil
	}
	out, err := exec.CommandContext(ctx, "git", "-C", repo, "show", commit+":"+rel).Output() //nolint:gosec // fixed binary; arguments built here
	if err != nil {
		return nil, fmt.Errorf("git show %s: %w", rel, err)
	}
	return out, nil
}
