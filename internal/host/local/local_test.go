package local

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/schemas"
)

// repo is a throwaway git repository for one test.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.git("config", "user.email", "fc@example.test")
	r.git("config", "user.name", "fc test")
	r.git("config", "commit.gpgsign", "false")
	// A user's diff settings must not change what fcx reads.
	r.git("config", "diff.noprefix", "true")
	r.git("config", "color.diff", "always")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", append([]string{"-C", r.dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_DATE=2026-01-02T03:04:05Z", "GIT_COMMITTER_DATE=2026-01-02T03:04:05Z")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) write(path, text string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commit(msg string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

// fixture is a repo with main at one commit and a feature branch one commit
// ahead, with origin/main pointing at main as a clone would leave it.
func fixture(t *testing.T) (r *repo, base, head string) {
	t.Helper()
	r = newRepo(t)
	r.write("app/page.tsx", "export default function Page() {}\n")
	r.write("app/old.tsx", "old\n")
	r.write(".gitignore", "node_modules/\n.env\n")
	base = r.commit("chore: start")
	r.git("update-ref", "refs/remotes/origin/main", base)
	r.git("checkout", "-q", "-b", "feat/export")
	r.write("app/page.tsx", "export default function Page() { return 1 }\n")
	r.write("app/export.ts", "export const csv = 1\nexport const tsv = 2\n")
	r.git("rm", "-q", "app/old.tsx")
	head = r.commit("feat: export invoices as CSV\n\nMembers can export invoices.")
	return r, base, head
}

func open(t *testing.T, r *repo, opts Options) *Gateway {
	t.Helper()
	opts.Dir = r.dir
	g, err := New(t.Context(), opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return g
}

func runKeyPattern(t *testing.T) *regexp.Regexp {
	t.Helper()
	raw, err := schemas.FS.ReadFile("run-request.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return regexp.MustCompile(s.Defs["run_key"].Pattern)
}

func ptr(n int) *int { return &n }

func TestLocalGatewayDeclaresNoPostingCapability(t *testing.T) {
	var g forge.Gateway = &Gateway{}
	if _, ok := g.(forge.SupportsStickyComment); ok {
		t.Error("local declares SupportsStickyComment")
	}
	if _, ok := g.(forge.SupportsEvidenceUpload); ok {
		t.Error("local declares SupportsEvidenceUpload")
	}
	if _, ok := g.(forge.SupportsInlineFindings); ok {
		t.Error("local declares SupportsInlineFindings")
	}
	if _, ok := g.(forge.SupportsCheckRun); ok {
		t.Error("local declares SupportsCheckRun")
	}
}

func TestBranchOneCommitAhead(t *testing.T) {
	r, base, head := fixture(t)
	g := open(t, r, Options{})
	pr, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pr.Forge != nil {
		t.Errorf("forge = %+v, want none locally", pr.Forge)
	}
	if want := (contract.Revision{Ref: "origin/main", SHA: base}); pr.Base != want {
		t.Errorf("base = %+v, want %+v", pr.Base, want)
	}
	if want := (contract.Revision{Ref: "feat/export", SHA: head}); pr.Head != want {
		t.Errorf("head = %+v, want %+v", pr.Head, want)
	}
	wantFiles := []contract.ChangedFile{
		{Path: "app/export.ts", Status: "added", Additions: ptr(2), Deletions: ptr(0)},
		{Path: "app/old.tsx", Status: "removed", Additions: ptr(0), Deletions: ptr(1)},
		{Path: "app/page.tsx", Status: "modified", Additions: ptr(1), Deletions: ptr(1)},
	}
	if d := cmp.Diff(wantFiles, pr.Files); d != "" {
		t.Errorf("files (-want +got):\n%s", d)
	}
	if pr.Title != "feat: export invoices as CSV" {
		t.Errorf("title = %q", pr.Title)
	}
	if !strings.Contains(pr.Body, "Members can export invoices.") {
		t.Errorf("body = %q", pr.Body)
	}
	if len(pr.Commits) != 1 || pr.Commits[0].SHA != head {
		t.Errorf("commits = %+v", pr.Commits)
	}
	for _, want := range []string{"diff --git a/app/export.ts b/app/export.ts", "+export const csv = 1"} {
		if !strings.Contains(pr.Diff, want) {
			t.Errorf("diff lacks %q:\n%s", want, pr.Diff)
		}
	}
	if strings.Contains(pr.Diff, "\x1b[") {
		t.Error("diff carries colour codes from the user's config")
	}
}

func TestBaseResolutionOrder(t *testing.T) {
	cases := []struct {
		name string
		refs []string // refs created at the base commit
		head bool     // also set origin/HEAD -> origin/trunk
		base string   // --base
		want string
	}{
		{"origin/HEAD wins", []string{"refs/remotes/origin/trunk", "refs/remotes/origin/main"}, true, "", "origin/trunk"},
		{"then origin/main", []string{"refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/master"}, false, "", "origin/main"},
		{"then origin/master", []string{"refs/remotes/origin/master", "refs/heads/master"}, false, "", "origin/master"},
		{"then main", nil, false, "", "main"},
		{"--base overrides", []string{"refs/remotes/origin/main", "refs/heads/release"}, false, "release", "release"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRepo(t)
			r.write("a.txt", "a\n")
			base := r.commit("chore: start")
			for _, ref := range c.refs {
				r.git("update-ref", ref, base)
			}
			if c.head {
				r.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
			}
			r.git("checkout", "-q", "-b", "feat")
			r.write("a.txt", "b\n")
			r.commit("feat: b")
			pr, err := open(t, r, Options{Base: c.base}).PRContext(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if pr.Base.Ref != c.want || pr.Base.SHA != base {
				t.Errorf("base = %+v, want %s at %s", pr.Base, c.want, base)
			}
		})
	}
}

func TestBaseIsTheMergeBase(t *testing.T) {
	r, base, _ := fixture(t)
	// main moves on after the branch was cut; the change is still measured
	// from where the branch left it.
	r.git("checkout", "-q", "main")
	r.write("unrelated.txt", "x\n")
	moved := r.commit("chore: unrelated")
	r.git("update-ref", "refs/remotes/origin/main", moved)
	r.git("checkout", "-q", "feat/export")
	pr, err := open(t, r, Options{}).PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pr.Base.SHA != base {
		t.Errorf("base sha = %s, want the merge base %s", pr.Base.SHA, base)
	}
	for _, f := range pr.Files {
		if f.Path == "unrelated.txt" {
			t.Error("a base-only commit shows as a reversed change")
		}
	}
}

func TestUnknownBaseIsRefused(t *testing.T) {
	r, _, _ := fixture(t)
	_, err := New(t.Context(), Options{Dir: r.dir, Base: "no-such-branch"})
	if err == nil || !strings.Contains(err.Error(), "no-such-branch") {
		t.Fatalf("err = %v, want one naming the ref", err)
	}
}

func TestNotARepoIsRefused(t *testing.T) {
	if _, err := New(t.Context(), Options{Dir: t.TempDir()}); err == nil {
		t.Fatal("accepted a directory that is not a git repo")
	}
}

func TestWorkingAddsUncommittedEditsAndUntrackedFiles(t *testing.T) {
	r, base, _ := fixture(t)
	r.write("app/page.tsx", "export default function Page() { return 2 }\n")
	r.write("app/new.css", "body {}\n")
	r.write(".env", "SECRET=1\n")           // ignored
	r.write("node_modules/x/index.js", "1") // ignored

	branch, err := open(t, r, Options{}).PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(branch.Diff, "return 2") || hasFile(branch.Files, "app/new.css") {
		t.Error("branch mode read uncommitted edits")
	}

	pr, err := open(t, r, Options{Working: true}).PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pr.Base.SHA != base {
		t.Errorf("base = %s, want %s", pr.Base.SHA, base)
	}
	got := paths(pr.Files)
	want := []string{"app/export.ts", "app/new.css", "app/old.tsx", "app/page.tsx"}
	if d := cmp.Diff(want, got); d != "" {
		t.Errorf("files (-want +got):\n%s", d)
	}
	for _, f := range pr.Files {
		if f.Path == "app/new.css" && f.Status != "added" {
			t.Errorf("untracked file status = %q", f.Status)
		}
	}
	for _, s := range []string{"return 2", "+body {}"} {
		if !strings.Contains(pr.Diff, s) {
			t.Errorf("working diff lacks %q", s)
		}
	}
	if strings.Contains(pr.Diff, "SECRET") {
		t.Error("an ignored file reached the diff")
	}
}

func TestRenameIsReported(t *testing.T) {
	r, _, _ := fixture(t)
	r.git("checkout", "-q", "main")
	r.write("lib/util.ts", strings.Repeat("export const line = 1\n", 20))
	base := r.commit("chore: util")
	r.git("update-ref", "refs/remotes/origin/main", base)
	r.git("checkout", "-q", "-b", "feat/rename")
	r.git("mv", "lib/util.ts", "lib/helpers.ts")
	r.commit("refactor: rename util")
	r.write("lib/helpers.ts", strings.Repeat("export const line = 1\n", 20)+"export const more = 2\n")
	r.commit("feat: one more helper")
	pr, err := open(t, r, Options{}).PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []contract.ChangedFile{{
		Path: "lib/helpers.ts", PreviousPath: "lib/util.ts", Status: "renamed",
		Additions: ptr(1), Deletions: ptr(0),
	}}
	if d := cmp.Diff(want, pr.Files); d != "" {
		t.Errorf("files (-want +got):\n%s", d)
	}
	if pr.Title != "feat/rename" {
		t.Errorf("title with two commits = %q, want the branch name", pr.Title)
	}
}

func TestRunKey(t *testing.T) {
	pattern := runKeyPattern(t)
	r, _, head := fixture(t)
	root := r.git("rev-list", "--max-parents=0", "HEAD")
	sum := sha256.Sum256([]byte(root + "\n"))
	repoID := hex.EncodeToString(sum[:])[:16]
	empty := sha256.Sum256(nil)
	emptyDigest := hex.EncodeToString(empty[:])[:16]

	key := func(opts Options) string {
		t.Helper()
		k, err := open(t, r, opts).RunKey(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !pattern.MatchString(k) {
			t.Errorf("run key %q does not match the schema", k)
		}
		return k
	}

	clean := key(Options{Working: true})
	if want := "fc/1/local/" + repoID + "/" + head + "/" + emptyDigest; clean != want {
		t.Errorf("clean worktree key = %q, want %q", clean, want)
	}
	if branch := key(Options{}); branch != clean {
		t.Errorf("branch key %q differs from a clean worktree's %q", branch, clean)
	}

	r.write("app/page.tsx", "edit 1\n")
	edit1 := key(Options{Working: true})
	if edit1 == clean {
		t.Error("an uncommitted edit did not change the key")
	}
	if key(Options{}) != clean {
		t.Error("branch mode key changed with an uncommitted edit it does not read")
	}
	if again := key(Options{Working: true}); again != edit1 {
		t.Errorf("the same worktree gave two keys: %q, %q", edit1, again)
	}
	r.write("app/page.tsx", "edit 2\n")
	edit2 := key(Options{Working: true})
	if edit2 == edit1 {
		t.Error("a second edit did not change the key")
	}

	// The spike's finding 8: git diff HEAD misses new files.
	r.write("app/brand-new.ts", "x\n")
	withNew := key(Options{Working: true})
	if withNew == edit2 {
		t.Error("a new untracked file did not change the key")
	}
	r.write("app/brand-new.ts", "y\n")
	if key(Options{Working: true}) == withNew {
		t.Error("editing an untracked file did not change the key")
	}

	r.write(".env", "SECRET=2\n")
	before := key(Options{Working: true})
	r.write(".env", "SECRET=3\n")
	if key(Options{Working: true}) != before {
		t.Error("an ignored file changed the key")
	}

	r.git("add", "app/brand-new.ts")
	if key(Options{Working: true}) != before {
		t.Error("staging a file changed the key, though the worktree is the same")
	}
}

func TestRunKeyNamesTheRepoNotTheCheckout(t *testing.T) {
	r, _, _ := fixture(t)
	clone := t.TempDir()
	r.git("clone", "-q", r.dir, clone)
	a, err := open(t, r, Options{}).RunKey(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(t.Context(), Options{Dir: clone, Base: "origin/main"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := g.RunKey(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("two checkouts of one commit gave %q and %q", a, b)
	}
}

func TestDescribeNamesTheBaseAndRunKey(t *testing.T) {
	r, base, _ := fixture(t)
	g := open(t, r, Options{})
	pr, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	key, err := g.RunKey(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := Describe(pr, key)
	want := "fcx: base origin/main at " + base[:12] + "\n" +
		"fcx: head feat/export at " + pr.Head.SHA[:12] + ", 3 files changed\n" +
		"fcx: run key " + key + "\n"
	if got != want {
		t.Errorf("Describe:\n%s\nwant:\n%s", got, want)
	}
}

func TestPostingIsANoOp(t *testing.T) {
	r, _, _ := fixture(t)
	g := open(t, r, Options{})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: "x", Body: "b"}); err != nil {
		t.Error(err)
	}
	if err := g.PostIssueComment(t.Context(), "hi"); err != nil {
		t.Error(err)
	}
}

func hasFile(files []contract.ChangedFile, path string) bool {
	for _, f := range files {
		if f.Path == path {
			return true
		}
	}
	return false
}

func paths(files []contract.ChangedFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

func TestRunKeySeesDeletesModesAndUndoneEdits(t *testing.T) {
	r, _, _ := fixture(t)
	key := func() string {
		t.Helper()
		k, err := open(t, r, Options{Working: true}).RunKey(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	clean := key()
	r.write("app/page.tsx", "edited\n")
	if key() == clean {
		t.Fatal("edit did not change the key")
	}
	r.git("checkout", "--", "app/page.tsx")
	if key() != clean {
		t.Error("undoing an edit did not restore the clean key")
	}
	if err := os.Remove(filepath.Join(r.dir, "app", "page.tsx")); err != nil {
		t.Fatal(err)
	}
	if key() == clean {
		t.Error("deleting a tracked file did not change the key")
	}
	r.git("checkout", "--", "app/page.tsx")
	if err := os.Chmod(filepath.Join(r.dir, "app", "page.tsx"), 0o700); err != nil { //nolint:gosec // the test needs an executable bit
		t.Fatal(err)
	}
	if key() == clean {
		t.Error("making a file executable did not change the key")
	}
}

func TestRunKeySeesTheExecutableBitOfANewFile(t *testing.T) {
	r, _, _ := fixture(t)
	r.write("bin/run.sh", "echo hi\n")
	key := func() string {
		t.Helper()
		k, err := open(t, r, Options{Working: true}).RunKey(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	plain := key()
	if err := os.Chmod(filepath.Join(r.dir, "bin", "run.sh"), 0o700); err != nil { //nolint:gosec // the test needs an executable bit
		t.Fatal(err)
	}
	if key() == plain {
		t.Error("making a new file executable did not change the key")
	}
}
