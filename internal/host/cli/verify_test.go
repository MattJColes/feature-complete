package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
)

// manifestYAML is a small valid manifest that names a model.
const manifestYAML = `version: 1
app:
  build: docker compose build
  start: docker compose up -d
  health: http://app:8080/health
  base_url: http://app:8080
model:
  provider: anthropic
  model: claude-sonnet-5-5
  triage_model: claude-haiku-5-5
`

// fakeRunnerDir builds the fake fc-runner once per test binary and returns
// the folder holding it.
func fakeRunnerDir(t *testing.T) string {
	t.Helper()
	fakeOnce.Do(func() {
		dir, err := os.MkdirTemp("", "fc-fake-runner-")
		if err != nil {
			fakeErr = err
			return
		}
		cmd := exec.Command("go", "build", "-o", filepath.Join(dir, "fc-runner"), "./testdata/fakerunner") //nolint:noctx // a test building this module
		if out, err := cmd.CombinedOutput(); err != nil {
			fakeErr = &buildError{err: err, out: string(out)}
			return
		}
		fakeDir = dir
	})
	if fakeErr != nil {
		t.Fatal(fakeErr)
	}
	return fakeDir
}

type buildError struct {
	err error
	out string
}

func (e *buildError) Error() string { return "build the fake runner: " + e.err.Error() + "\n" + e.out }

//nolint:gochecknoglobals // built once per test binary
var (
	fakeOnce sync.Once
	fakeDir  string
	fakeErr  error
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=fc", "GIT_AUTHOR_EMAIL=fc@example.invalid",
		"GIT_COMMITTER_NAME=fc", "GIT_COMMITTER_EMAIL=fc@example.invalid")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // a test writing in its own temp folder
		t.Fatal(err)
	}
}

// repo makes a git repo with the manifest and app.txt on main, then a
// branch feat with one commit whose subject is title and body is body. It
// changes into the repo and puts the fake runner on PATH.
func repo(t *testing.T, manifest, title, body string) string {
	t.Helper()
	runner := fakeRunnerDir(t) // before the Chdir: it builds from this package
	// git names the repo by its real path, and on macOS the temp folder is
	// behind a symlink (/var is /private/var), so the test uses the real one.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	if manifest != "" {
		writeFile(t, filepath.Join(dir, ".feature-complete.yml"), manifest)
	}
	writeFile(t, filepath.Join(dir, "app.txt"), "base\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	gitIn(t, dir, "checkout", "-q", "-b", "feat")
	writeFile(t, filepath.Join(dir, "app.txt"), "head\n")
	writeFile(t, filepath.Join(dir, "src", "new.txt"), "new file\n")
	gitIn(t, dir, "add", "-A")
	msg := title
	if body != "" {
		msg += "\n\n" + body
	}
	gitIn(t, dir, "commit", "-q", "-m", msg)
	t.Chdir(dir)
	t.Setenv("PATH", runner+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-test")
	t.Setenv("GITHUB_TOKEN", "ghp_forge_token")
	t.Setenv("CI", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return dir
}

type outcome struct {
	code           int
	stdout, stderr string
}

func fcx(t *testing.T, args ...string) outcome {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), args, &stdout, &stderr)
	return outcome{code, stdout.String(), stderr.String()}
}

// runDir is the one folder under .fc/runs.
func runDir(t *testing.T, root string) string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(root, ".fc", "runs", "*"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("want one run folder, got %v (%v)", dirs, err)
	}
	return dirs[0]
}

func readResult(t *testing.T, dir string) contract.Result {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "run-result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r contract.Result
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func readIndexFile(t *testing.T, dir string) contract.EvidenceIndex {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "evidence", "evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var idx contract.EvidenceIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	return idx
}

func readRequest(t *testing.T, dir string) contract.Request {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "run-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r contract.Request
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

type seenFile struct {
	HeadFiles []string          `json:"head_files"`
	BaseFiles []string          `json:"base_files"`
	Contents  map[string]string `json:"contents"`
	Diff      string            `json:"diff"`
	Env       []string          `json:"env"`
}

func readSeen(t *testing.T, dir string) seenFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "seen.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s seenFile
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyExitsWithTheGate(t *testing.T) {
	for _, policy := range []string{"fail", "pass"} {
		partial := contract.Gate{ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"}
		if policy == "pass" {
			partial = contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"}
		}
		manifest := manifestYAML + "gate:\n  partial: " + policy + "\n"
		for mode, want := range map[string]contract.Gate{
			"verified":           {ExitCode: 0, CheckConclusion: "success", CommitStatus: "success"},
			"not_applicable":     {ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"},
			"failed":             {ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"},
			"partially_verified": partial,
			"not_runnable":       {ExitCode: 2, CheckConclusion: "action_required", CommitStatus: "error"},
		} {
			t.Run(policy+"/"+mode, func(t *testing.T) {
				root := repo(t, manifest, "fake: "+mode, "")
				out := fcx(t, "verify")
				dir := runDir(t, root)
				r := readResult(t, dir)
				if out.code != want.ExitCode || r.Gate != want || string(r.Verdict) != mode {
					t.Fatalf("exit %d, verdict %s, gate %+v, want %s %+v\n%s", out.code, r.Verdict, r.Gate, mode, want, out.stderr)
				}
				reports := map[string]string{"terminal": out.stdout, "agent": render.Agent(r, readIndexFile(t, dir))}
				for _, name := range []string{"report.md", "report.html"} {
					raw, err := os.ReadFile(filepath.Join(dir, name))
					if err != nil {
						t.Fatal(err)
					}
					reports[name] = string(raw)
				}
				headlines := map[string]string{
					"terminal":    "feature-complete: " + mode + " (",
					"agent":       "feature-complete ran this change: " + mode + ",",
					"report.md":   "## feature-complete: " + mode + " (",
					"report.html": `<h1>feature-complete: <span class="badge ` + mode + `">` + mode + "</span>",
				}
				var expected []string
				if mode == "partially_verified" {
					expected = append(expected, "unverified", "gate.partial: "+policy, "fcx verify --output")
				}
				for name, report := range reports {
					for _, s := range append(expected, headlines[name]) {
						if !strings.Contains(report, s) {
							t.Errorf("%s missing %q", name, s)
						}
					}
				}
			})
		}
		t.Run(policy+"/process error", func(t *testing.T) {
			root := repo(t, manifest, "fake: crash once", "")
			out := fcx(t, "verify")
			if out.code != 3 || !strings.Contains(out.stderr, "fc-runner crashed") {
				t.Fatalf("exit %d, stderr %s", out.code, out.stderr)
			}
			dir := runDir(t, root)
			for _, name := range []string{"run-result.json", "report.md", "report.html"} {
				if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Errorf("crash left %s: %v", name, err)
				}
			}
		})
	}
}

func TestPartialDefaultsToFailureAndCanRetryInANewFolder(t *testing.T) {
	root := repo(t, manifestYAML, "fake: partially_verified", "")
	if out := fcx(t, "verify"); out.code != 1 {
		t.Fatalf("exit %d, stderr %s", out.code, out.stderr)
	}
	dir := runDir(t, root)
	if out := fcx(t, "verify", "--output", ".fc/retry"); out.code != 1 || strings.Contains(out.stderr, "reusing") {
		t.Fatalf("retry exit %d, stderr %s", out.code, out.stderr)
	}
	for _, path := range []string{dir, ".fc/retry"} {
		if r := readResult(t, path); r.Verdict != contract.VerdictPartiallyVerified || r.VerdictRule != "V6" {
			t.Errorf("%s got %s by %s", path, r.Verdict, r.VerdictRule)
		}
	}
}

func TestVerifyWritesTheRunFolder(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	out := fcx(t, "verify")
	dir := runDir(t, root)
	r := readResult(t, dir)
	if !regexp.MustCompile(`^[0-9a-f]{12}-[0-9a-f]{16}$`).MatchString(filepath.Base(dir)) {
		t.Errorf("run folder %q is not <head>-<digest>", filepath.Base(dir))
	}
	for _, name := range []string{"run-request.json", "run-result.json", "report.md", "report.html", "evidence/evidence.json", "evidence/ac-1/a1/requests.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, gone := range []string{"head", "base"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("the %s checkout is left behind: %v", gone, err)
		}
	}
	ignore, err := os.ReadFile(filepath.Join(root, ".fc", ".gitignore"))
	if err != nil || string(ignore) != "*\n" {
		t.Errorf(".fc/.gitignore = %q (%v), want *", ignore, err)
	}
	if status := gitIn(t, root, "status", "--porcelain"); status != "" {
		t.Errorf("the run left the worktree dirty:\n%s", status)
	}
	md, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	var idx contract.EvidenceIndex
	raw, err := os.ReadFile(filepath.Join(dir, "evidence", "evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	if want := render.Markdown(r, idx, render.MarkdownOptions{
		ReportPath: filepath.Join(".fc", "runs", filepath.Base(dir), "report.html"),
	}); string(md) != want {
		t.Errorf("report.md is not the rendered summary:\n%s", md)
	}
	html, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`<span class="badge failed">failed</span>`, `href="evidence/ac-1/a1/requests.json"`, "head <code>"} {
		if !strings.Contains(string(html), s) {
			t.Errorf("report.html has no %q", s)
		}
	}
	if !strings.Contains(out.stdout, filepath.Join(".fc", "runs", filepath.Base(dir), "report.html")) {
		t.Errorf("the summary does not point at report.html:\n%s", out.stdout)
	}
}

func TestVerifyBuildsTheRequestFromTheBranch(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "Adds a new file.")
	base := gitIn(t, root, "rev-parse", "main")
	head := gitIn(t, root, "rev-parse", "HEAD")
	out := fcx(t, "verify")
	if out.code != 0 {
		t.Fatalf("exit %d\n%s", out.code, out.stderr)
	}
	dir := runDir(t, root)
	req := readRequest(t, dir)
	if req.Mode != "local" || req.Forge != nil {
		t.Errorf("mode %q forge %v, want local and none", req.Mode, req.Forge)
	}
	if !regexp.MustCompile(`^fc/1/local/[0-9a-f]{16}/` + head + `/e3b0c44298fc1c14$`).MatchString(req.RunKey) {
		t.Errorf("run key %q", req.RunKey)
	}
	if req.Base.SHA != base || req.Base.Ref != "main" || req.Head.SHA != head || req.Head.Ref != "feat" {
		t.Errorf("base %+v head %+v", req.Base, req.Head)
	}
	if req.Change.Title != "fake: verified" || req.Change.Body == "" || req.Change.DiffPath != "change.diff" {
		t.Errorf("change %+v", req.Change)
	}
	var paths []string
	for _, f := range req.Change.Files {
		paths = append(paths, f.Path+":"+f.Status)
	}
	if !slices.Equal(paths, []string{"app.txt:modified", "src/new.txt:added"}) {
		t.Errorf("files %v", paths)
	}
	if req.ManifestSource != "base" || req.Manifest.App.BaseURL != "http://app:8080" {
		t.Errorf("manifest from %q: %+v", req.ManifestSource, req.Manifest.App)
	}
	if req.ConfigChanged == nil || *req.ConfigChanged {
		t.Errorf("config_changed %v, want false", req.ConfigChanged)
	}
	if req.Model == nil || req.Model.Provider != "anthropic" || req.Model.Model != "claude-sonnet-5-5" || req.Model.TriageModel != "claude-haiku-5-5" {
		t.Errorf("model %+v", req.Model)
	}
	if req.Budget == nil || req.Budget.MaxMinutes != 25 || req.Budget.MaxTurns != 40 || req.Budget.MaxUSD != 5 {
		t.Errorf("budget %+v, want the schema defaults", req.Budget)
	}
	ws := req.Workspace
	if ws.Dir != dir || ws.HeadDir != "head" || ws.BaseDir != "base" || ws.EvidenceDir != "evidence" || ws.StateDir != filepath.Join(".fc", "state") {
		t.Errorf("workspace %+v", ws)
	}

	s := readSeen(t, dir)
	if s.Contents["head/app.txt"] != "head\n" || s.Contents["base/app.txt"] != "base\n" {
		t.Errorf("checkouts hold head %q and base %q", s.Contents["head/app.txt"], s.Contents["base/app.txt"])
	}
	if !slices.Contains(s.HeadFiles, "src/new.txt") || slices.Contains(s.BaseFiles, "src/new.txt") {
		t.Errorf("head %v base %v", s.HeadFiles, s.BaseFiles)
	}
	for _, f := range append(slices.Clone(s.HeadFiles), s.BaseFiles...) {
		if strings.HasPrefix(f, ".git/") || strings.HasPrefix(f, ".fc/") {
			t.Errorf("a checkout holds %s", f)
		}
	}
	if !strings.Contains(s.Diff, "+++ b/src/new.txt") || !strings.Contains(s.Diff, "-base\n+head") {
		t.Errorf("change.diff:\n%s", s.Diff)
	}
	for _, kv := range s.Env {
		if strings.HasPrefix(kv, "GITHUB_TOKEN=") {
			t.Error("the runner got the forge token")
		}
	}
	if !slices.Contains(s.Env, "ANTHROPIC_API_KEY=sk-ant-test") {
		t.Error("the runner did not get the model key")
	}
}

func TestVerifyPrintsProgressOnStderr(t *testing.T) {
	repo(t, manifestYAML, "fake: verified", "")
	out := fcx(t, "verify")
	for _, s := range []string{"fcx: base main at ", "fcx: head feat at ", "fcx: run key fc/1/local/", "fcx: intent", "fcx: 1 criterion", "fcx: exercise ok", "fcx: warning feature_map_missing", "fcx: verified"} {
		if !strings.Contains(out.stderr, s) {
			t.Errorf("stderr has no %q:\n%s", s, out.stderr)
		}
	}
	if strings.Contains(out.stdout, "fcx: intent") {
		t.Error("progress went to stdout")
	}
	if n := strings.Count(out.stderr, "fcx: verified\n"); n != 1 {
		t.Errorf("stderr gives the verdict %d times, want once:\n%s", n, out.stderr)
	}
	quiet := fcx(t, "verify", "--quiet")
	if strings.Contains(quiet.stderr, "fcx: intent") || strings.Contains(quiet.stderr, "fcx: run key") {
		t.Errorf("--quiet still prints progress:\n%s", quiet.stderr)
	}
}

func TestVerifyKeepsControlCharactersOffTheTerminal(t *testing.T) {
	repo(t, manifestYAML, "fake: verified", "the \x1b]0;owned\x07title \x1b[2Jcleared")
	out := fcx(t, "verify")
	if strings.ContainsAny(out.stdout+out.stderr, "\x1b\x07") {
		t.Errorf("a control character reached the terminal:\nstdout %q\nstderr %q", out.stdout, out.stderr)
	}
	if !strings.Contains(out.stdout, "cleared") {
		t.Errorf("the criterion text is missing:\n%s", out.stdout)
	}
}

func TestVerifyFormats(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	js := fcx(t, "verify", "--format", "json")
	dir := runDir(t, root)
	want, err := render.JSON(readResult(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if js.code != 1 || js.stdout != string(want) {
		t.Errorf("--format json: exit %d, stdout is not the result:\n%s", js.code, js.stdout)
	}
	md := fcx(t, "verify", "--format", "markdown")
	file, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if md.code != 1 || md.stdout != string(file) {
		t.Errorf("--format markdown: exit %d, stdout is not report.md:\n%s", md.code, md.stdout)
	}
}

// TestVerifyAgentFormatAndSARIF checks --format agent prints the agent text
// and --sarif writes the SARIF log, both rendered from the run's result.
func TestVerifyAgentFormatAndSARIF(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	sarifPath := filepath.Join(t.TempDir(), "out.sarif")
	out := fcx(t, "verify", "--format", "agent", "--sarif", sarifPath)
	if out.code != 1 {
		t.Fatalf("exit %d, want 1\nstdout:\n%s\nstderr:\n%s", out.code, out.stdout, out.stderr)
	}
	dir := runDir(t, root)
	res := readResult(t, dir)
	idx := readIndexFile(t, dir)
	if want := render.Agent(res, idx); out.stdout != want {
		t.Errorf("--format agent is not the agent text:\n%s\nwant:\n%s", out.stdout, want)
	}
	got, err := os.ReadFile(sarifPath)
	if err != nil {
		t.Fatalf("--sarif wrote nothing: %v", err)
	}
	want, err := render.SARIF(res, idx, render.SARIFOptions{ToolVersion: res.RunnerVersion})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("--sarif is not the SARIF log:\n%s", got)
	}
	var log struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(got, &log); err != nil || log.Version != "2.1.0" {
		t.Errorf("--sarif is not SARIF 2.1.0 (version %q): %v", log.Version, err)
	}
}

// TestVerifyHumanFormatIsPlainOffATerminal checks the human format carries
// no colour codes when stdout is not a terminal, even with no flag set.
func TestVerifyHumanFormatIsPlainOffATerminal(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	out := fcx(t, "verify")
	dir := runDir(t, root)
	want := render.Human(readResult(t, dir), readIndexFile(t, dir), render.HumanOptions{
		ReportPath: filepath.Join(".fc", "runs", filepath.Base(dir), "report.html"),
	})
	if out.stdout != want {
		t.Errorf("the human format is not render.Human without colour:\n%q\nwant:\n%q", out.stdout, want)
	}
}

func TestVerifyRefusesBadFlagsWithExitThree(t *testing.T) {
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"unknown format":      {[]string{"--format", "yaml"}, "human, json, markdown, agent"},
		"pr":                  {[]string{"--pr", "482", "--working"}, "--working"},
		"post":                {[]string{"--post"}, "--pr"},
		"leads":               {[]string{"--leads", "leads.txt"}, "--leads"},
		"head manifest in CI": {[]string{"--use-head-manifest"}, "local only"},
		"a missing base":      {[]string{"--base", "nope"}, `base ref "nope" not found`},
		"an argument":         {[]string{"extra"}, "unknown command"},
	} {
		t.Run(name, func(t *testing.T) {
			root := repo(t, manifestYAML, "fake: verified", "")
			if name == "head manifest in CI" {
				t.Setenv("CI", "true")
			}
			out := fcx(t, append([]string{"verify"}, c.args...)...)
			if out.code != 3 || !strings.Contains(out.stderr, c.want) {
				t.Errorf("exit %d, stderr %q: want 3 naming %q", out.code, out.stderr, c.want)
			}
			if _, err := os.Stat(filepath.Join(root, ".fc", "runs")); err == nil {
				t.Error("a refused run wrote a run folder")
			}
		})
	}
}

func TestVerifyOutsideARepoExitsThree(t *testing.T) {
	t.Chdir(t.TempDir())
	if out := fcx(t, "verify"); out.code != 3 || !strings.Contains(out.stderr, "not a git repository") {
		t.Errorf("exit %d, stderr %q", out.code, out.stderr)
	}
}

func TestVerifyWritesToOutput(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	out := filepath.Join(t.TempDir(), "run")
	if res := fcx(t, "verify", "--output", out); res.code != 0 {
		t.Fatalf("exit %d\n%s", res.code, res.stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "report.html")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".fc")); !os.IsNotExist(err) {
		t.Errorf("--output still wrote under .fc: %v", err)
	}
	if req := readRequest(t, out); req.Workspace.Dir != out {
		t.Errorf("workspace dir %q, want %q", req.Workspace.Dir, out)
	}
}

func TestVerifyWorkingIncludesEditsAndMakesANewRun(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	writeFile(t, filepath.Join(root, "app.txt"), "edited\n")
	writeFile(t, filepath.Join(root, "untracked.txt"), "untracked\n")
	writeFile(t, filepath.Join(root, ".git", "info", "exclude"), "local.env\n")
	writeFile(t, filepath.Join(root, "local.env"), "SECRET=1\n")
	if out := fcx(t, "verify", "--working"); out.code != 0 {
		t.Fatalf("exit %d\n%s", out.code, out.stderr)
	}
	first := runDir(t, root)
	s := readSeen(t, first)
	if s.Contents["head/app.txt"] != "edited\n" || s.Contents["head/untracked.txt"] != "untracked\n" {
		t.Errorf("head checkout: %v", s.Contents)
	}
	if _, ok := s.Contents["head/local.env"]; ok {
		t.Error("a file git ignores was copied into the head checkout")
	}
	if strings.HasSuffix(readRequest(t, first).RunKey, "/e3b0c44298fc1c14") {
		t.Error("the run key has the empty digest with edits")
	}
	writeFile(t, filepath.Join(root, "app.txt"), "edited again\n")
	if out := fcx(t, "verify", "--working"); out.code != 0 {
		t.Fatalf("exit %d\n%s", out.code, out.stderr)
	}
	dirs, _ := filepath.Glob(filepath.Join(root, ".fc", "runs", "*"))
	if len(dirs) != 2 {
		t.Errorf("a second edit gave %d run folders, want 2", len(dirs))
	}
}

func TestVerifyReusesAFinishedRun(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	fcx(t, "verify")
	out := fcx(t, "verify")
	if out.code != 1 || !strings.Contains(out.stderr, "reusing the finished run") {
		t.Errorf("exit %d, stderr:\n%s", out.code, out.stderr)
	}
	runs, err := os.ReadFile(filepath.Join(runDir(t, root), "runs"))
	if err != nil || string(runs) != "1" {
		t.Errorf("the runner ran %q times, want once", runs)
	}
}

// A not_runnable run is not reused: what stopped it, such as a missing key
// or Docker being down, is usually fixed without a new commit. The next run
// starts from scratch, so the runner's durable state goes too: it would
// otherwise replay the recorded not_runnable result.
func TestVerifyRunsANotRunnableRunAgain(t *testing.T) {
	root := repo(t, manifestYAML, "fake: not_runnable", "")
	if out := fcx(t, "verify"); out.code != 2 {
		t.Fatalf("exit %d, want 2\n%s", out.code, out.stderr)
	}
	dir := runDir(t, root)
	state := filepath.Join(dir, ".fc", "state", "fc.db")
	stale := filepath.Join(dir, "evidence", "ac-9", "a1", "old.json")
	writeFile(t, state, "recorded run\n")
	writeFile(t, stale, "{}\n")

	out := fcx(t, "verify")
	if out.code != 2 || strings.Contains(out.stderr, "reusing") || !strings.Contains(out.stderr, "running it again") {
		t.Errorf("exit %d, want a fresh run that says why\n%s", out.code, out.stderr)
	}
	runs, err := os.ReadFile(filepath.Join(dir, "runs"))
	if err != nil || string(runs) != "2" {
		t.Errorf("the runner ran %q times, want twice", runs)
	}
	for _, p := range []string{state, stale} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s survived the fresh run: %v", p, err)
		}
	}
}

// A not_runnable result fcx wrote itself is not reused either: naming the
// model is enough for the next run to go ahead.
func TestVerifyRunsAgainOnceAModelIsNamed(t *testing.T) {
	root := repo(t, strings.Split(manifestYAML, "model:")[0], "fake: verified", "")
	notRunnable(t, root, "no_model_credentials", fcx(t, "verify"))
	for _, kv := range [][]string{{"model.provider", "anthropic"}, {"model.model", "claude-sonnet-5-5"}} {
		if out := fcx(t, "config", "set", kv[0], kv[1]); out.code != 0 {
			t.Fatalf("config set %s: exit %d\n%s", kv[0], out.code, out.stderr)
		}
	}
	if out := fcx(t, "verify"); out.code != 0 {
		t.Errorf("exit %d, want the run to go ahead\n%s", out.code, out.stderr)
	}
}

// The run key names the head, not the base. The same head against another
// base is another diff, read with another manifest and Feature Map, so a
// result or resume state from the old base is not used.
func TestVerifyRunsAgainWhenTheBaseChanges(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	gitIn(t, root, "branch", "older", "main")
	gitIn(t, root, "checkout", "-q", "main")
	writeFile(t, filepath.Join(root, "more.txt"), "more\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "more")
	gitIn(t, root, "checkout", "-q", "feat")
	gitIn(t, root, "rebase", "-q", "main")
	// Detached, so the title stays the head's subject with two commits.
	gitIn(t, root, "checkout", "-q", "--detach")

	if out := fcx(t, "verify", "--base", "main"); out.code != 1 {
		t.Fatalf("exit %d, want 1\n%s", out.code, out.stderr)
	}
	dir := runDir(t, root)
	state := filepath.Join(dir, ".fc", "state", "fc.db")
	writeFile(t, state, "recorded run\n")

	out := fcx(t, "verify", "--base", "older")
	if out.code != 1 || strings.Contains(out.stderr, "reusing") || !strings.Contains(out.stderr, "running it again") {
		t.Errorf("exit %d, want a fresh run that says why\n%s", out.code, out.stderr)
	}
	if runs, err := os.ReadFile(filepath.Join(dir, "runs")); err != nil || string(runs) != "2" {
		t.Errorf("the runner ran %q times, want twice", runs)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Errorf("the old base's state survived: %v", err)
	}
	if req := readRequest(t, dir); req.Base.Ref != "older" {
		t.Errorf("request base %+v, want older", req.Base)
	}
	if out := fcx(t, "verify", "--base", "older"); !strings.Contains(out.stderr, "reusing") {
		t.Errorf("the same base again did not reuse the run\n%s", out.stderr)
	}
}

// The run key names the head, not the flags. A run with another model, or
// with the head's manifest instead of the base's, is another run in the
// same folder, so neither its result nor its resume state is used.
func TestVerifyRunsAgainWhenAFlagChangesWhatRuns(t *testing.T) {
	for _, tc := range []struct {
		name        string
		first, next []string
		says        string
		check       func(contract.Request) bool
	}{
		{"model", []string{"verify"}, []string{"verify", "--model", "claude-opus-5-5"}, "not anthropic/claude-opus-5-5",
			func(r contract.Request) bool { return r.Model != nil && r.Model.Model == "claude-opus-5-5" }},
		{"model back", []string{"verify", "--model", "claude-opus-5-5"}, []string{"verify"}, "not anthropic/claude-sonnet-5-5",
			func(r contract.Request) bool { return r.Model != nil && r.Model.Model == "claude-sonnet-5-5" }},
		{"head manifest", []string{"verify"}, []string{"verify", "--use-head-manifest"}, "used the base's manifest, not the head's",
			func(r contract.Request) bool { return r.ManifestSource == "head" }},
		{"base manifest", []string{"verify", "--use-head-manifest"}, []string{"verify"}, "used the head's manifest, not the base's",
			func(r contract.Request) bool { return r.ManifestSource == "base" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := repo(t, manifestYAML, "fake: failed", "")
			if out := fcx(t, tc.first...); out.code != 1 {
				t.Fatalf("exit %d, want 1\n%s", out.code, out.stderr)
			}
			dir := runDir(t, root)
			state := filepath.Join(dir, ".fc", "state", "fc.db")
			writeFile(t, state, "recorded run\n")

			out := fcx(t, tc.next...)
			if out.code != 1 || strings.Contains(out.stderr, "reusing") ||
				!strings.Contains(out.stderr, "running it again") || !strings.Contains(out.stderr, tc.says) {
				t.Errorf("exit %d, want a fresh run that says it uses %s\n%s", out.code, tc.says, out.stderr)
			}
			if runs, err := os.ReadFile(filepath.Join(dir, "runs")); err != nil || string(runs) != "2" {
				t.Errorf("the runner ran %q times, want twice", runs)
			}
			if _, err := os.Stat(state); !os.IsNotExist(err) {
				t.Errorf("the other run's state survived: %v", err)
			}
			if req := readRequest(t, dir); !tc.check(req) {
				t.Errorf("the request is the old run's: model %+v, manifest from %s", req.Model, req.ManifestSource)
			}
			if out := fcx(t, tc.next...); !strings.Contains(out.stderr, "reusing") {
				t.Errorf("the same flags again did not reuse the run\n%s", out.stderr)
			}
		})
	}
}

// A model named with fcx config set changes what runs as --model does.
func TestVerifyRunsAgainWhenTheConfiguredModelChanges(t *testing.T) {
	root := repo(t, strings.Split(manifestYAML, "model:")[0], "fake: failed", "")
	for _, kv := range [][]string{{"model.provider", "anthropic"}, {"model.model", "claude-sonnet-5-5"}} {
		if out := fcx(t, "config", "set", kv[0], kv[1]); out.code != 0 {
			t.Fatalf("config set %s: exit %d\n%s", kv[0], out.code, out.stderr)
		}
	}
	if out := fcx(t, "verify"); out.code != 1 {
		t.Fatalf("exit %d, want 1\n%s", out.code, out.stderr)
	}
	if out := fcx(t, "config", "set", "model.model", "claude-opus-5-5"); out.code != 0 {
		t.Fatalf("config set: exit %d\n%s", out.code, out.stderr)
	}
	out := fcx(t, "verify")
	if strings.Contains(out.stderr, "reusing") || !strings.Contains(out.stderr, "running it again") {
		t.Errorf("exit %d, want a fresh run\n%s", out.code, out.stderr)
	}
	if req := readRequest(t, runDir(t, root)); req.Model == nil || req.Model.Model != "claude-opus-5-5" {
		t.Errorf("model %+v", req.Model)
	}
}

// A budget set with fcx config set changes what runs: a finished run with
// another budget is not reused.
func TestVerifyRunsAgainWhenTheBudgetChanges(t *testing.T) {
	root := repo(t, manifestYAML, "fake: failed", "")
	if out := fcx(t, "verify"); out.code != 1 {
		t.Fatalf("exit %d, want 1\n%s", out.code, out.stderr)
	}
	if out := fcx(t, "config", "set", "budget.max_usd", "7.5"); out.code != 0 {
		t.Fatalf("config set: exit %d\n%s", out.code, out.stderr)
	}
	out := fcx(t, "verify")
	if strings.Contains(out.stderr, "reusing") || !strings.Contains(out.stderr, "running it again") ||
		!strings.Contains(out.stderr, "max_usd 7.5") {
		t.Errorf("exit %d, want a fresh run that names the new budget\n%s", out.code, out.stderr)
	}
	if req := readRequest(t, runDir(t, root)); req.Budget == nil || req.Budget.MaxUSD != 7.5 {
		t.Errorf("budget %+v", req.Budget)
	}
	if out := fcx(t, "verify"); !strings.Contains(out.stderr, "reusing") {
		t.Errorf("the same budget again did not reuse the run\n%s", out.stderr)
	}
}

func TestVerifyHeadManifest(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	writeFile(t, filepath.Join(root, ".feature-complete.yml"), strings.Replace(manifestYAML, "app:8080", "web:8080", 2))
	gitIn(t, root, "commit", "-q", "-a", "--amend", "--no-edit")

	if out := fcx(t, "verify"); out.code != 0 || !strings.Contains(out.stderr, "config_changed") {
		t.Errorf("exit %d, stderr has no config_changed warning:\n%s", out.code, out.stderr)
	}
	req := readRequest(t, runDir(t, root))
	if req.ManifestSource != "base" || req.Manifest.App.BaseURL != "http://app:8080" || req.ConfigChanged == nil || !*req.ConfigChanged {
		t.Errorf("source %s base_url %s changed %v", req.ManifestSource, req.Manifest.App.BaseURL, req.ConfigChanged)
	}

	if err := os.RemoveAll(filepath.Join(root, ".fc")); err != nil {
		t.Fatal(err)
	}
	out := fcx(t, "verify", "--use-head-manifest")
	if out.code != 0 || !strings.Contains(out.stderr, "using the manifest from your head") {
		t.Errorf("exit %d, stderr:\n%s", out.code, out.stderr)
	}
	req = readRequest(t, runDir(t, root))
	if req.ManifestSource != "head" || req.Manifest.App.BaseURL != "http://web:8080" {
		t.Errorf("source %s base_url %s", req.ManifestSource, req.Manifest.App.BaseURL)
	}
}

// config_changed compares the head commit's manifest and Feature Map with
// the base's, as a pull request's would be: an edit to the map alone counts,
// and an uncommitted edit counts only with --working, which reads it.
func TestVerifyConfigChangedComparesTheHeadCommit(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	mapPath := filepath.Join(root, ".feature-complete", "feature-map.md")
	gitIn(t, root, "checkout", "-q", "main")
	writeFile(t, mapPath, "# base map\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "map")
	gitIn(t, root, "checkout", "-q", "feat")
	gitIn(t, root, "rebase", "-q", "main")

	verify := func(args ...string) (contract.Request, string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(root, ".fc")); err != nil {
			t.Fatal(err)
		}
		out := fcx(t, append([]string{"verify"}, args...)...)
		if out.code != 0 {
			t.Fatalf("%v: exit %d\n%s", args, out.code, out.stderr)
		}
		return readRequest(t, runDir(t, root)), out.stderr
	}
	changed := func(req contract.Request) bool { return req.ConfigChanged != nil && *req.ConfigChanged }

	// An uncommitted manifest edit is not part of the committed change.
	writeFile(t, filepath.Join(root, ".feature-complete.yml"), strings.Replace(manifestYAML, "app:8080", "web:8080", 2))
	if req, stderr := verify(); changed(req) || strings.Contains(stderr, "config_changed") {
		t.Errorf("an uncommitted edit set config_changed\n%s", stderr)
	}
	// --use-head-manifest reads the head commit, as the head checkout does.
	if req, _ := verify("--use-head-manifest"); req.Manifest.App.BaseURL != "http://app:8080" {
		t.Errorf("--use-head-manifest read the uncommitted edit: base_url %s", req.Manifest.App.BaseURL)
	}
	// --working reads the working tree, edit included.
	if req, stderr := verify("--working"); !changed(req) || !strings.Contains(stderr, "config_changed: your change edits .feature-complete.yml;") {
		t.Errorf("--working: config_changed %v\n%s", req.ConfigChanged, stderr)
	}
	gitIn(t, root, "checkout", "-q", "--", ".feature-complete.yml")

	// A committed edit to the Feature Map alone.
	writeFile(t, mapPath, "# head map\n")
	gitIn(t, root, "commit", "-q", "-a", "--amend", "--no-edit")
	if req, stderr := verify(); !changed(req) ||
		!strings.Contains(stderr, "config_changed: your change edits .feature-complete/feature-map.md;") {
		t.Errorf("a map edit: config_changed %v\n%s", req.ConfigChanged, stderr)
	}
}

func TestVerifyModelFlagOverridesTheManifest(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	if out := fcx(t, "verify", "--model", "claude-opus-5-5"); out.code != 0 {
		t.Fatalf("exit %d\n%s", out.code, out.stderr)
	}
	if req := readRequest(t, runDir(t, root)); req.Model == nil || req.Model.Model != "claude-opus-5-5" || req.Model.Provider != "anthropic" {
		t.Errorf("model %+v", req.Model)
	}
}

// notRunnable checks a run fcx ended itself without starting the runner.
func notRunnable(t *testing.T, root, reason string, out outcome) {
	t.Helper()
	if out.code != 2 {
		t.Fatalf("exit %d, want 2\n%s", out.code, out.stderr)
	}
	dir := runDir(t, root)
	r := readResult(t, dir)
	if r.Verdict != contract.VerdictNotRunnable || r.Reason != reason || r.VerdictRule != "V1" {
		t.Errorf("verdict %s (%s) by %s, want not_runnable (%s) by V1", r.Verdict, r.Reason, r.VerdictRule, reason)
	}
	for _, name := range []string{"report.md", "report.html", "evidence/evidence.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "runs")); err == nil {
		t.Error("the runner was started")
	}
	if !strings.Contains(out.stdout, "not_runnable") {
		t.Errorf("summary:\n%s", out.stdout)
	}
}

func TestVerifyWithNoManifestIsNotRunnable(t *testing.T) {
	root := repo(t, "", "fake: verified", "")
	out := fcx(t, "verify")
	notRunnable(t, root, "no_manifest", out)
	if !strings.Contains(out.stderr, "no .feature-complete.yml on the base branch") {
		t.Errorf("stderr:\n%s", out.stderr)
	}
}

func TestVerifyWithAnInvalidManifestIsNotRunnable(t *testing.T) {
	root := repo(t, "version: 1\napp: {}\n", "fake: verified", "")
	out := fcx(t, "verify")
	notRunnable(t, root, "manifest_invalid", out)
	if !strings.Contains(out.stderr, "is invalid") {
		t.Errorf("stderr does not list the problems:\n%s", out.stderr)
	}
}

func TestVerifyWithNoModelIsNotRunnable(t *testing.T) {
	root := repo(t, strings.Split(manifestYAML, "model:")[0], "fake: verified", "")
	out := fcx(t, "verify")
	notRunnable(t, root, "no_model_credentials", out)
	if !strings.Contains(out.stderr, "model.provider") {
		t.Errorf("stderr does not say how to name a model:\n%s", out.stderr)
	}
}

func TestVerifyWhenTheRunnerCrashes(t *testing.T) {
	root := repo(t, manifestYAML, "fake: crash", "")
	out := fcx(t, "verify")
	if out.code != 2 || !strings.Contains(out.stderr, "permission denied") {
		t.Fatalf("exit %d, stderr:\n%s", out.code, out.stderr)
	}
	if r := readResult(t, runDir(t, root)); r.Reason != "sandbox_unavailable" {
		t.Errorf("reason %q", r.Reason)
	}
}

// One Ctrl-C cancels fcx's context. fcx must not write a not_runnable
// result for the run it stopped: that would stand in for the run, and the
// next fcx verify could not resume it.
func TestVerifyWhenInterrupted(t *testing.T) {
	root := repo(t, manifestYAML, "fake: interrupt once", "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if started, _ := filepath.Glob(filepath.Join(root, ".fc", "runs", "*", "started")); len(started) > 0 {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	var stdout, stderr bytes.Buffer
	code := Execute(ctx, []string{"verify"}, &stdout, &stderr)
	if code != 3 || !strings.Contains(stderr.String(), "interrupted") ||
		!strings.Contains(stderr.String(), "run fcx verify again to resume it") {
		t.Fatalf("exit %d, want 3 saying the run was interrupted\n%s", code, stderr.String())
	}
	dir := runDir(t, root)
	if _, err := os.Stat(filepath.Join(dir, "run-result.json")); !os.IsNotExist(err) {
		t.Fatalf("an interrupted run left a result: %v", err)
	}
	if out := fcx(t, "verify"); out.code != 0 || strings.Contains(out.stderr, "reusing") {
		t.Errorf("exit %d, want the next run to go ahead\n%s", out.code, out.stderr)
	}
}

// A runner that crashes mid-run, rather than being stopped, has saved its
// progress. fcx writes no result, so the next fcx verify resumes the run
// instead of paying for finished model calls again.
func TestVerifyResumesAfterTheRunnerCrashes(t *testing.T) {
	root := repo(t, manifestYAML, "fake: crash once", "")
	out := fcx(t, "verify")
	if out.code != 3 || !strings.Contains(out.stderr, "fc-runner crashed") ||
		!strings.Contains(out.stderr, "run fcx verify again to resume it") || !strings.Contains(out.stderr, "runner.log") {
		t.Fatalf("exit %d, want 3 saying the runner crashed and how to resume\n%s", out.code, out.stderr)
	}
	dir := runDir(t, root)
	if _, err := os.Stat(filepath.Join(dir, "run-result.json")); !os.IsNotExist(err) {
		t.Fatalf("a crashed run left a result: %v", err)
	}
	out = fcx(t, "verify")
	if out.code != 0 || strings.Contains(out.stderr, "running it again") ||
		!strings.Contains(out.stderr, "resumed after a crash (recovery 1)") {
		t.Errorf("exit %d, want the run resumed\n%s", out.code, out.stderr)
	}
}

// A run that keeps crashing reaches the runner's recovery limit, which the
// runner reports as its own failure. That ends not_runnable, so the next
// fcx verify starts afresh rather than resuming for ever.
func TestVerifyEndsARunThatCrashesTooOften(t *testing.T) {
	root := repo(t, manifestYAML, "fake: crash too often", "")
	out := fcx(t, "verify")
	if out.code != 2 || !strings.Contains(out.stderr, "crashed too often") ||
		!strings.Contains(out.stderr, "recovery limit of 5") {
		t.Fatalf("exit %d, want 2 naming the recovery limit\n%s", out.code, out.stderr)
	}
	if r := readResult(t, runDir(t, root)); r.Reason != "sandbox_unavailable" {
		t.Errorf("reason %q", r.Reason)
	}
}

func TestRunID(t *testing.T) {
	for key, want := range map[string]string{
		"fc/1/local/2958cd35b45e63fe/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253/e3b0c44298fc1c14": "9f3c2a71d4e8-e3b0c44298fc1c14",
		"fc/1/github/github.com/acme/ledgerly/482/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253":     "", // hashed
		// A digest that is not hex could hold a path; it is hashed too.
		"fc/1/local/2958cd35b45e63fe/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253/..": "",
	} {
		got := runID(key)
		if want != "" && got != want {
			t.Errorf("runID(%q) = %q, want %q", key, got, want)
		}
		if !regexp.MustCompile(`^[0-9a-f-]{16,29}$`).MatchString(got) {
			t.Errorf("runID(%q) = %q is not a plain folder name", key, got)
		}
	}
}

func TestVerifyPassesTheFeatureMapFromWhereTheManifestCameFrom(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	if out := fcx(t, "verify"); out.code != 0 || readRequest(t, runDir(t, root)).FeatureMapPath != "" {
		t.Fatalf("exit %d: a repo with no Feature Map got one\n%s", out.code, out.stderr)
	}
	mapPath := filepath.Join(root, ".feature-complete", "feature-map.md")
	gitIn(t, root, "checkout", "-q", "main")
	writeFile(t, mapPath, "# base map\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "map")
	gitIn(t, root, "checkout", "-q", "feat")
	gitIn(t, root, "rebase", "-q", "main")
	writeFile(t, mapPath, "# head map\n")
	gitIn(t, root, "commit", "-q", "-a", "--amend", "--no-edit")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"verify"}, "# base map\n"},
		{[]string{"verify", "--use-head-manifest"}, "# head map\n"},
	} {
		if err := os.RemoveAll(filepath.Join(root, ".fc")); err != nil {
			t.Fatal(err)
		}
		if out := fcx(t, tc.args...); out.code != 0 {
			t.Fatalf("%v: exit %d\n%s", tc.args, out.code, out.stderr)
		}
		dir := runDir(t, root)
		req := readRequest(t, dir)
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(req.FeatureMapPath)))
		if req.FeatureMapPath == "" || err != nil || string(got) != tc.want {
			t.Errorf("%v: feature_map_path %q holds %q (%v), want %q", tc.args, req.FeatureMapPath, got, err, tc.want)
		}
	}
}

func TestVerifyDoesNotReuseAnotherChangesResult(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	out := filepath.Join(t.TempDir(), "out")
	if o := fcx(t, "verify", "--output", out); o.code != 0 {
		t.Fatalf("exit %d\n%s", o.code, o.stderr)
	}
	gitIn(t, root, "commit", "-q", "--amend", "-m", "fake: failed")
	if o := fcx(t, "verify", "--output", out); o.code != 1 || strings.Contains(o.stderr, "reusing") {
		t.Errorf("a new head in the same --output folder: exit %d, want a fresh run that fails\n%s", o.code, o.stderr)
	}
}

func TestVerifyRefusesAnEvidenceIndexFromAnotherRun(t *testing.T) {
	repo(t, manifestYAML, "fake: stale index", "")
	o := fcx(t, "verify")
	if o.code != 3 || !strings.Contains(o.stderr, "evidence.json is for run key") {
		t.Errorf("exit %d, want 3 naming the index's run key\n%s", o.code, o.stderr)
	}
}

func TestVerifyAgentLeads(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	file := filepath.Join(t.TempDir(), "review.txt")
	writeFile(t, file, "Code review findings for your local changes. Act as the developer and apply each correction below: open the file at the given path and line, fix the issue, and apply the suggested change where one is given.\n\n[1] api.go:42  (HIGH)  Missing permission\n    Issue: Guest can export invoices.\n    Suggested fix:\n        requireUser()\n\n1 finding(s) to address. After applying the fixes, re-run lgtmaybe to confirm they are resolved.\n")
	out := fcx(t, "verify", "--leads", file)
	if out.code != 0 {
		t.Fatal(out.stderr)
	}
	leads := readRequest(t, runDir(t, root)).Leads
	if len(leads) != 1 || leads[0].Line != 42 || leads[0].Body != "Guest can export invoices." || leads[0].Category != "runtime" || leads[0].Confirmed {
		t.Fatalf("leads %+v", leads)
	}
}

func TestVerifyPreservesAnEarlierContractRun(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	if o := fcx(t, "verify"); o.code != 0 {
		t.Fatal(o.stderr)
	}
	path := filepath.Join(runDir(t, root), requestFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := bytes.Replace(raw, []byte(`"6.0"`), []byte(`"4.5"`), 1)
	if bytes.Equal(raw, old) {
		t.Fatal("missing contract version")
	}
	writeFile(t, path, string(old))
	if o := fcx(t, "verify"); o.code != 3 || !strings.Contains(o.stderr, "--output") {
		t.Errorf("exit %d: %s", o.code, o.stderr)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(old, after) {
		t.Fatal("replaced an older run")
	}

	writeFile(t, filepath.Join(root, "another.txt"), "new head")
	gitIn(t, root, "add", "another.txt")
	gitIn(t, root, "commit", "-m", "test: change the head")
	if o := fcx(t, "verify", "--output", filepath.Dir(path)); o.code != 3 || !strings.Contains(o.stderr, "--output") {
		t.Errorf("different head, exit %d: %s", o.code, o.stderr)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(old, after) {
		t.Fatal("overwrote an older run for another key")
	}
}

func TestVerifyPreservesAnEarlierRequestlessResult(t *testing.T) {
	root := repo(t, "", "fake: verified", "")
	notRunnable(t, root, "no_manifest", fcx(t, "verify"))
	dir := runDir(t, root)
	if _, err := os.Stat(filepath.Join(dir, requestFile)); !os.IsNotExist(err) {
		t.Fatalf("expected a host refusal without a request: %v", err)
	}
	path := filepath.Join(dir, "run-result.json")
	result := readResult(t, dir)
	result.ContractVersion = "4.5"
	old, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(old))

	out := fcx(t, "verify")
	if out.code != 3 || !strings.Contains(out.stderr, "4.5") || !strings.Contains(out.stderr, "--output") {
		t.Errorf("exit %d: %s", out.code, out.stderr)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(old, after) {
		t.Fatal("replaced an older host result")
	}
}

func TestVerifyRequiresTheSavedRequestToReuseAResult(t *testing.T) {
	for _, broken := range []string{"missing", "truncated", "empty", "wrong key", "unversioned"} {
		t.Run(broken, func(t *testing.T) {
			root := repo(t, manifestYAML, "fake: verified", "")
			if out := fcx(t, "verify"); out.code != 0 {
				t.Fatal(out.stderr)
			}
			dir := runDir(t, root)
			request := filepath.Join(dir, requestFile)
			switch broken {
			case "missing":
				if err := os.Rename(request, request+".saved"); err != nil {
					t.Fatal(err)
				}
			case "truncated":
				writeFile(t, request, "{")
			case "empty":
				writeFile(t, request, "{}")
			case "wrong key", "unversioned":
				req := readRequest(t, dir)
				if broken == "wrong key" {
					req.RunKey += "other"
				} else {
					req.ContractVersion = ""
				}
				raw, err := json.Marshal(req)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, request, string(raw))
			}
			out := fcx(t, "verify", "--model", "different")
			if out.code != 3 || !strings.Contains(out.stderr, "--output") || strings.Contains(out.stderr, "reusing") {
				t.Errorf("exit %d: %s", out.code, out.stderr)
			}
			if runs, err := os.ReadFile(filepath.Join(dir, "runs")); err != nil || string(runs) != "1" {
				t.Fatal("launched the runner with unverified inputs")
			}
		})
	}
}

func TestVerifyPreservesInterruptedStateWithoutItsRequest(t *testing.T) {
	root := repo(t, manifestYAML, "fake: crash once", "")
	if out := fcx(t, "verify"); out.code != 3 || !strings.Contains(out.stderr, "fc-runner crashed") {
		t.Fatal(out.stderr)
	}
	dir := runDir(t, root)
	if err := os.Rename(filepath.Join(dir, requestFile), filepath.Join(dir, "lost")); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, stateDir(), "fc-runner.db")
	writeFile(t, state, "progress")

	if out := fcx(t, "verify"); out.code != 3 || !strings.Contains(out.stderr, "--output") {
		t.Errorf("exit %d: %s", out.code, out.stderr)
	}
	if runs, err := os.ReadFile(filepath.Join(dir, "runs")); err != nil || string(runs) != "1" {
		t.Fatal("restarted with unverified inputs")
	}
	if data, err := os.ReadFile(state); err != nil || string(data) != "progress" {
		t.Fatal("lost the interrupted state")
	}
}

func TestVerifyPreservesUnexpectedFilesInARequestlessRefusal(t *testing.T) {
	root := repo(t, "", "fake: verified", "")
	notRunnable(t, root, "no_manifest", fcx(t, "verify"))
	file := filepath.Join(runDir(t, root), evidenceDir, "unexpected.txt")
	writeFile(t, file, "saved")

	if out := fcx(t, "verify"); out.code != 3 || !strings.Contains(out.stderr, "--output") {
		t.Errorf("exit %d: %s", out.code, out.stderr)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "saved" {
		t.Fatal("discarded unrelated evidence")
	}
}

func TestVerifyKeepsRemoteCheckoutsUntilTheRunnerStops(t *testing.T) {
	for _, phase := range []string{"before", "after", "signal"} {
		t.Run(phase, func(t *testing.T) {
			title := "fake: verified"
			if phase == "after" {
				title = "fake: crash once"
			}
			root := repo(t, manifestYAML, title, "")
			dir := t.TempDir()
			docker := filepath.Join(dir, "docker")
			writeFile(t, docker, `#!/bin/sh
[ "$1" = run ] || exit 0
while [ "$#" -gt 0 ]; do
  case "$1" in
    /usr/bin/unlink) exec unlink "$3" ;;
    test:before|test:after|test:signal)
      image=$1
      shift
      if [ ! -e disconnected ]; then
        touch disconnected
        if [ "$image" = test:signal ]; then kill -KILL $$; fi
        if [ "$image" = test:after ]; then fc-runner "$@"; fi
        exit 125
      fi
      exec fc-runner "$@" ;;
  esac
  shift
done
exit 1
`)
			if err := os.Chmod(docker, 0700); err != nil { //nolint:gosec // executable fixture in a private directory
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("FC_RUNNER", "remote")
			t.Setenv("FC_RUNNER_IMAGE", "test:"+phase)
			t.Setenv("DOCKER_HOST", "ssh://builder")
			t.Setenv("DOCKER_CONTEXT", "")
			t.Setenv("FC_REMOTE_DOCKER_GID", "103")
			out := fcx(t, "verify")
			if out.code != 3 || !strings.Contains(out.stderr, "remote runner has stopped") {
				t.Errorf("exit %d, want instructions for SSH loss: %s", out.code, out.stderr)
			}
			run := runDir(t, root)
			for _, name := range []string{"base", "head"} {
				if _, err := os.Stat(filepath.Join(run, name, "app.txt")); err != nil {
					t.Error(err)
				}
			}
			if _, err := os.Stat(filepath.Join(run, "run-result.json")); !os.IsNotExist(err) {
				t.Errorf("unexpected result after SSH loss: %v", err)
			}
			if phase == "before" {
				// The remote process finished after the client lost contact.
				cmd := exec.CommandContext(t.Context(), "fc-runner", "run", "--request", filepath.Join(run, requestFile))
				cmd.Dir = run
				if err := cmd.Run(); err != nil {
					t.Fatal(err)
				}
			}
			out = fcx(t, "verify")
			if out.code != 0 || strings.Contains(out.stderr, "reusing") != (phase == "before") {
				t.Fatalf("retry exited %d: %s", out.code, out.stderr)
			}
			for _, name := range []string{"base", "head"} {
				if _, err := os.Stat(filepath.Join(run, name)); !os.IsNotExist(err) {
					t.Errorf("finished run left %s: %v", name, err)
				}
			}
			unrelated := filepath.Join(run, "head", "later.txt")
			writeFile(t, unrelated, "keep")
			if out := fcx(t, "verify"); out.code != 0 || !strings.Contains(out.stderr, "reusing") {
				t.Fatal(out.stderr)
			}
			if _, err := os.Stat(unrelated); err != nil {
				t.Errorf("cached result removed unrelated files: %v", err)
			}
		})
	}
}
