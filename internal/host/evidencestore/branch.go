package evidencestore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Branch publishes checked media in a separate, public Git history.
type Branch struct {
	Remote, Repo, Token string
	Private             bool
	Now                 time.Time
	TTLDays             int
}

const branchRef = "refs/heads/fc-evidence"

// Publish builds the index without checking out or running any remote files.
// A concurrent update fails as a non-fast-forward push and never loses data.
func (b Branch) Publish(ctx context.Context, run string, files []File) (map[string]MediaURL, error) {
	if b.Private {
		return nil, fmt.Errorf("cannot publish a private repository to the evidence branch")
	}
	if !filepath.IsAbs(b.Remote) && b.Remote != "https://github.com/"+b.Repo+".git" {
		return nil, fmt.Errorf("invalid evidence remote")
	}
	if b.TTLDays <= 0 {
		b.TTLDays = 30
	}
	if b.Now.IsZero() {
		b.Now = time.Now().UTC()
	}
	dir, err := os.MkdirTemp("", "fc-evidence-")
	if err != nil {
		return nil, fmt.Errorf("create git directory: %w", err)
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	g := branchGit{dir: dir, token: b.Token}
	if _, err := g.git(ctx, nil, "init", "--quiet"); err != nil {
		return nil, err
	}
	ref, err := g.git(ctx, nil, "ls-remote", "--heads", b.Remote, branchRef)
	if err != nil {
		return nil, err
	}
	var parent string
	if ref != "" {
		if _, err := g.git(ctx, nil, "fetch", "--no-tags", "--depth=1", b.Remote, branchRef); err != nil {
			return nil, err
		}
		parent = "FETCH_HEAD"
		if _, err := g.git(ctx, nil, "read-tree", parent); err != nil {
			return nil, err
		}
	}
	folder, created, err := g.prune(ctx, run, b.Now, b.TTLDays)
	if err != nil {
		return nil, err
	}
	links := map[string]MediaURL{}
	for _, f := range files {
		name, err := f.Name()
		if err != nil {
			return nil, err
		}
		hash, err := g.git(ctx, f.Data, "hash-object", "-w", "--stdin")
		if err != nil {
			return nil, err
		}
		key := folder + "/" + name
		if _, err := g.git(ctx, nil, "update-index", "--add", "--cacheinfo", "100644", hash, key); err != nil {
			return nil, err
		}
		links[f.Item.ID] = MediaURL{URL: "https://raw.githubusercontent.com/" + b.Repo + "/fc-evidence/" + key, Access: Public, ExpiresAt: created.AddDate(0, 0, b.TTLDays)}
	}
	if err := g.push(ctx, b.Remote, parent); err != nil {
		return nil, err
	}
	return links, nil
}

type branchGit struct{ dir, token string }

func (g branchGit) git(ctx context.Context, input []byte, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // private plumbing commands and content-addressed paths only
	cmd.Dir = g.dir
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=feature-complete", "GIT_AUTHOR_EMAIL=feature-complete@users.noreply.github.com", "GIT_COMMITTER_NAME=feature-complete", "GIT_COMMITTER_EMAIL=feature-complete@users.noreply.github.com"}
	if g.token != "" && (args[0] == "ls-remote" || args[0] == "fetch" || args[0] == "push") {
		auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + g.token))
		cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=http.https://github.com/.extraheader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+auth, "GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false")
	}
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("evidence git %s: %w", args[0], err)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

func (g branchGit) prune(ctx context.Context, run string, now time.Time, days int) (string, time.Time, error) {
	names, err := g.git(ctx, nil, "ls-files", "-z")
	if err != nil {
		return "", time.Time{}, err
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(run)))
	created := now
	var remove strings.Builder
	for _, name := range strings.Split(names, "\x00") {
		if name == "" {
			continue
		}
		folder, _, ok := strings.Cut(name, "/")
		stamp, id, sep := strings.Cut(folder, "-")
		seconds, err := strconv.ParseInt(stamp, 10, 64)
		if !ok || !sep || err != nil || len(id) != 64 {
			return "", time.Time{}, fmt.Errorf("unexpected file on fc-evidence branch")
		}
		when := time.Unix(seconds, 0).UTC()
		if id == key && when.AddDate(0, 0, days).After(now) {
			created = when
		}
		if id == key || !when.AddDate(0, 0, days).After(now) {
			remove.WriteString(name)
			remove.WriteByte(0)
		}
	}
	if remove.Len() > 0 {
		if _, err := g.git(ctx, []byte(remove.String()), "update-index", "--force-remove", "-z", "--stdin"); err != nil {
			return "", time.Time{}, err
		}
	}
	return fmt.Sprintf("%d-%s", created.Unix(), key), created, nil
}

func (g branchGit) push(ctx context.Context, remote, parent string) error {
	tree, err := g.git(ctx, nil, "write-tree")
	if err != nil {
		return err
	}
	args := []string{"commit-tree", tree, "-m", "chore: refresh verification evidence"}
	if parent != "" {
		old, err := g.git(ctx, nil, "rev-parse", parent+"^{tree}")
		if err != nil || tree == old {
			return err
		}
		args = append(args, "-p", parent)
	}
	commit, err := g.git(ctx, nil, args...)
	if err != nil {
		return err
	}
	_, err = g.git(ctx, nil, "push", remote, commit+":"+branchRef)
	return err
}
