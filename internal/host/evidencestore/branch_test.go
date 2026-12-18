package evidencestore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func bareGit(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return out
}

func branchFixture(t *testing.T) (Branch, File) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_AUTHOR_NAME", "fc")
	t.Setenv("GIT_COMMITTER_NAME", "fc")
	t.Setenv("GIT_AUTHOR_EMAIL", "fc@example.invalid")
	t.Setenv("GIT_COMMITTER_EMAIL", "fc@example.invalid")
	dir := t.TempDir()
	bareGit(t, dir, "init", "--bare", "-b", "main")
	// A non-empty main distinguishes an orphan branch from an ordinary fork.
	tree := strings.TrimSpace(string(bareGit(t, dir, "mktree")))
	main := strings.TrimSpace(string(bareGit(t, dir, "commit-tree", tree, "-m", "application")))
	bareGit(t, dir, "update-ref", "refs/heads/main", main)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	b := Branch{Remote: dir, Repo: "acme/app", Token: "fc-test-only", Now: now, TTLDays: 3}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(buf.Bytes())
	item := contract.EvidenceItem{ID: "ev-0001", Kind: contract.EvidencePhoto, Path: "ac-1/a1/after.png", MediaType: "image/png", SHA256: hex.EncodeToString(digest[:]), Size: int64(buf.Len()), CapturedAt: now, Stage: contract.StageExercise, Source: "tool", CriterionID: "ac-1", Attempt: 1, Alt: "Criterion 1, after submit", Redaction: contract.RedactionNotNeeded}
	return b, File{Item: item, Data: buf.Bytes()}
}

func TestBranchRefusesPrivateRepository(t *testing.T) {
	b, file := branchFixture(t)
	b.Private = true
	urls, err := b.Publish(t.Context(), "123", []File{file})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "private") || len(urls) != 0 {
		t.Fatalf("private publish returned %v, %v", urls, err)
	}
	if refs := bareGit(t, b.Remote, "for-each-ref", "refs/heads/fc-evidence"); len(refs) != 0 {
		t.Fatal("private evidence pushed")
	}
}

func publishPhoto(t *testing.T, b Branch, run string, file File) string {
	t.Helper()
	urls, err := b.Publish(t.Context(), run, []File{file})
	if err != nil {
		t.Fatal(err)
	}
	link, ok := urls[file.Item.ID]
	const prefix = "https://raw.githubusercontent.com/acme/app/fc-evidence/"
	if !ok || len(urls) != 1 || link.Access != "public" || !link.ExpiresAt.Equal(b.Now.AddDate(0, 0, b.TTLDays)) || !strings.HasPrefix(link.URL, prefix) {
		t.Fatalf("unexpected media URLs %v", urls)
	}
	path := strings.TrimPrefix(link.URL, prefix)
	if !strings.Contains(path, "/") || strings.Contains(path, b.Token) {
		t.Fatalf("unexpected run path %q", path)
	}
	if got := bareGit(t, b.Remote, "show", "fc-evidence:"+path); !bytes.Equal(got, file.Data) {
		t.Fatal("published photo differs from evidence")
	}
	return path
}

func TestBranchPublishesOnceOnOrphanBranch(t *testing.T) {
	b, file := branchFixture(t)
	path := publishPhoto(t, b, "123", file)
	if count := strings.TrimSpace(string(bareGit(t, b.Remote, "rev-list", "--count", "fc-evidence"))); count != "1" {
		t.Fatalf("expected one orphan commit, got %s", count)
	}
	first := bareGit(t, b.Remote, "rev-parse", "fc-evidence")
	if again := publishPhoto(t, b, "123", file); again != path {
		t.Errorf("same run moved from %q to %q", path, again)
	}
	if !bytes.Equal(first, bareGit(t, b.Remote, "rev-parse", "fc-evidence")) {
		t.Error("identical publish created another commit")
	}
}

func TestBranchPrunesExpiredRunInPublishCommit(t *testing.T) {
	b, file := branchFixture(t)
	old := publishPhoto(t, b, "123", file)
	b.Now = b.Now.AddDate(0, 0, 2)
	recent := publishPhoto(t, b, "124", file)
	before := bareGit(t, b.Remote, "rev-parse", "fc-evidence")
	b.Now = b.Now.AddDate(0, 0, 2)
	latest := publishPhoto(t, b, "125", file)
	oldFolder, _, _ := strings.Cut(old, "/")
	latestFolder, _, _ := strings.Cut(latest, "/")
	if oldFolder == latestFolder {
		t.Fatal("the new run reused an expired run folder")
	}
	if !bytes.Equal(before, bareGit(t, b.Remote, "rev-parse", "fc-evidence^")) {
		t.Fatal("pruning and publishing took separate commits")
	}
	for _, revision := range []string{"fc-evidence^", "fc-evidence"} {
		paths := strings.Fields(string(bareGit(t, b.Remote, "ls-tree", "-r", "--name-only", revision)))
		folders := map[string]bool{}
		for _, path := range paths {
			if folder, _, ok := strings.Cut(path, "/"); ok {
				folders[folder] = true
			}
		}
		want := latest
		if revision == "fc-evidence^" {
			want = old
		}
		current, _, _ := strings.Cut(want, "/")
		kept, _, _ := strings.Cut(recent, "/")
		if current == kept || len(folders) != 2 || !folders[current] || !folders[kept] {
			t.Errorf("%s: got folders %v, want %s and %s", revision, folders, current, kept)
		}
	}
}
