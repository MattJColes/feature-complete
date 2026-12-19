package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/doctor"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

func names(env []string) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		out = append(out, name)
	}
	return out
}

func readArgs(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "args.json"))
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	return args
}

func readRequestIn(t *testing.T, dir string) contract.Request {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "run-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	return req
}

func manifestOf(t *testing.T, yaml string) *contract.Manifest {
	t.Helper()
	m, err := config.ParseManifest([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestDoctorBootsTheRepoOnDiskThroughFCRunner checks the boot checks come
// from fc-runner doctor, run on the repo as it is on disk, uncommitted
// edits included, with no model credential or forge token.
func TestDoctorBootsTheRepoOnDiskThroughFCRunner(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	writeFile(t, filepath.Join(root, "wip.txt"), "not committed\n")
	out := t.TempDir()
	var stderr bytes.Buffer
	checks, err := doctorBoot(root, out, &stderr)(t.Context(), manifestOf(t, manifestYAML))
	if err != nil {
		t.Fatalf("boot: %v\n%s", err, stderr.String())
	}
	var got []string
	for _, c := range checks {
		got = append(got, c.Name+":"+string(c.Status))
	}
	if want := "build:pass start:pass health:pass login:skip photo:pass"; strings.Join(got, " ") != want {
		t.Errorf("checks %q, want %q", strings.Join(got, " "), want)
	}
	run := filepath.Join(out, toolRun)
	seen := readSeen(t, run)
	for _, f := range []string{"wip.txt", "app.txt", ".feature-complete.yml"} {
		if !slices.Contains(seen.HeadFiles, f) {
			t.Errorf("the head has no %s: %v", f, seen.HeadFiles)
		}
	}
	if env := names(seen.Env); slices.Contains(env, "ANTHROPIC_API_KEY") || slices.Contains(env, "GITHUB_TOKEN") {
		t.Errorf("fc-runner doctor saw %v", env)
	}
	if args := readArgs(t, run); !slices.Equal(args[:3], []string{"doctor", "--output", out}) {
		t.Errorf("args %q", args)
	}
	req := readRequestIn(t, run)
	if req.ManifestSource != config.SourceHead || req.Model != nil || req.Workspace.BaseDir != "" {
		t.Errorf("request source %s, model %+v, base dir %q", req.ManifestSource, req.Model, req.Workspace.BaseDir)
	}
	if _, err := os.Stat(filepath.Join(run, headDir)); !os.IsNotExist(err) {
		t.Errorf("the head copy is still there: %v", err)
	}
	// The request names a diff, so there is one: empty, as a tool has no change.
	if diff, err := os.ReadFile(filepath.Join(run, req.Change.DiffPath)); err != nil || len(diff) != 0 {
		t.Errorf("the run folder's %s: %q, %v", req.Change.DiffPath, diff, err)
	}
	// The key is the repo on disk's, uncommitted edits included.
	gw, err := local.New(t.Context(), local.Options{Dir: root, Working: true})
	if err != nil {
		t.Fatal(err)
	}
	if key, err := gw.RunKey(t.Context()); err != nil || req.RunKey != key {
		t.Errorf("run key %s, want the working tree's %s (%v)", req.RunKey, key, err)
	}
	for _, f := range []string{runnerLog, contract.DoctorFile, "photos/logged-out.png"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Errorf("the output folder has no %s: %v", f, err)
		}
	}
}

func TestDoctorReportsAFailedBootStepWithItsFix(t *testing.T) {
	broken := strings.Replace(manifestYAML, "http://app:8080/health", "http://app:8080/broken", 1)
	root := repo(t, broken, "fake: verified", "")
	checks, err := doctorBoot(root, t.TempDir(), &bytes.Buffer{})(t.Context(), manifestOf(t, broken))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	doctor.Print(&b, checks)
	if !doctor.Failed(checks) || !strings.Contains(b.String(), "fail  health") || !strings.Contains(b.String(), "fix: check app.health") {
		t.Errorf("printed:\n%s", b.String())
	}
	if strings.Contains(b.String(), "\x1b") {
		t.Errorf("an escape from the app reached the terminal: %q", b.String())
	}
}

func TestDoctorSaysWhyFCRunnerFailed(t *testing.T) {
	crash := strings.Replace(manifestYAML, "http://app:8080/health", "http://app:8080/crash", 1)
	root := repo(t, crash, "fake: verified", "")
	out := t.TempDir()
	_, err := doctorBoot(root, out, &bytes.Buffer{})(t.Context(), manifestOf(t, crash))
	if err == nil || !strings.Contains(err.Error(), "no Docker") {
		t.Errorf("error %v, want fc-runner's last words", err)
	}
	if _, err := os.Stat(filepath.Join(out, toolRun, headDir)); !os.IsNotExist(err) {
		t.Errorf("a failed boot left the head copy: %v", err)
	}
}

// TestDoctorNeverReadsALastReport checks a runner that writes no report
// is an error, not the report a past run left.
func TestDoctorNeverReadsALastReport(t *testing.T) {
	quiet := strings.Replace(manifestYAML, "http://app:8080/health", "http://app:8080/noreport", 1)
	root := repo(t, quiet, "fake: verified", "")
	out := t.TempDir()
	writeFile(t, filepath.Join(out, contract.DoctorFile), `{"schema_version": "1.0", "checks": [], "photos": []}`)
	if _, err := doctorBoot(root, out, &bytes.Buffer{})(t.Context(), manifestOf(t, quiet)); err == nil || !strings.Contains(err.Error(), "no report") {
		t.Errorf("error %v, want no report", err)
	}
}

// TestDoctorKeepsItsOutputOutOfGit checks the default output folder does
// not show in git status.
func TestDoctorKeepsItsOutputOutOfGit(t *testing.T) {
	requireTool(t, "docker", "FC_REQUIRE_DOCKER")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "no-docker.sock"))
	t.Setenv("DOCKER_CONTEXT", "")
	root := repo(t, manifestYAML, "fake: verified", "")
	if out := fcx(t, "doctor"); out.code != 2 {
		t.Fatalf("exit %d, want 2: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".fc", "doctor", "doctor.log")); err != nil {
		t.Fatal(err)
	}
	if status := gitIn(t, root, "status", "--porcelain"); strings.Contains(status, ".fc") {
		t.Errorf("fcx doctor's output shows in git status:\n%s", status)
	}
}

func TestDoctorRefusesAnInvalidReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), contract.DoctorFile)
	writeFile(t, path, `{"schema_version": "1.0", "checks": [{"name": "build", "status": "fine", "detail": ""}], "photos": []}`)
	if _, err := readDoctorReport(path); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Errorf("error %v", err)
	}
	if _, err := readDoctorReport(filepath.Join(t.TempDir(), "none.json")); err == nil || !strings.Contains(err.Error(), "no report") {
		t.Errorf("error %v", err)
	}
}

// mapRun is the one map init run folder.
func mapRun(t *testing.T, root string) string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(root, ".fc", "map", "*"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("want one map run folder, got %v (%v)", dirs, err)
	}
	return dirs[0]
}

func TestMapInitDraftsTheMapFromTheHeadCommit(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	writeFile(t, filepath.Join(root, "wip.txt"), "not committed\n")
	out := fcx(t, "map", "init")
	if out.code != 0 {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", out.code, out.stdout, out.stderr)
	}
	target := filepath.Join(".feature-complete", "feature-map.md")
	if want := "Drafted 2 feature entries in " + target + ". Edit every TODO, then run fcx map lint.\n"; out.stdout != want {
		t.Errorf("stdout %q, want %q", out.stdout, want)
	}
	draft, err := os.ReadFile(filepath.Join(root, target))
	if err != nil {
		t.Fatal(err)
	}
	if problems := featuremap.Lint(string(draft)); len(problems) != 0 || !strings.Contains(string(draft), "## Team") {
		t.Errorf("the draft has %d problems:\n%s", len(problems), draft)
	}
	run := mapRun(t, root)
	seen := readSeen(t, run)
	if slices.Contains(seen.HeadFiles, "wip.txt") || !slices.Contains(seen.HeadFiles, "src/") {
		t.Errorf("the head is not the head commit: %v", seen.HeadFiles)
	}
	if env := names(seen.Env); slices.Contains(env, "ANTHROPIC_API_KEY") || slices.Contains(env, "GITHUB_TOKEN") {
		t.Errorf("fc-runner map init saw %v", env)
	}
	if args := readArgs(t, run); !slices.Equal(args[:2], []string{"map", "init"}) || !slices.Contains(args, "--max-pages") || args[slices.Index(args, "--max-pages")+1] != "50" {
		t.Errorf("args %q", args)
	}
	if req := readRequestIn(t, run); req.ManifestSource != config.SourceBase || req.Model != nil {
		t.Errorf("request source %s, model %+v", req.ManifestSource, req.Model)
	}
	if _, err := os.Stat(filepath.Join(run, headDir)); !os.IsNotExist(err) {
		t.Errorf("the head checkout is still there: %v", err)
	}
	if !strings.Contains(out.stderr, "runner.log") {
		t.Errorf("stderr does not say where the log is:\n%s", out.stderr)
	}
	if status := gitIn(t, root, "status", "--porcelain"); strings.Contains(status, ".fc") {
		t.Errorf("the run folder shows in git status:\n%s", status)
	}
}

func TestMapInitKeepsAnExistingMapUnlessForced(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	writeFile(t, filepath.Join(root, ".feature-complete", "feature-map.md"), "# mine\n")
	out := fcx(t, "map", "init")
	if out.code != 3 || !strings.Contains(out.stderr, "--force") {
		t.Errorf("exit %d, stderr %q", out.code, out.stderr)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".feature-complete", "feature-map.md")); string(b) != "# mine\n" {
		t.Errorf("the map was replaced:\n%s", b)
	}
	if out := fcx(t, "map", "init", "--force", "--max-pages", "3"); out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if args := readArgs(t, mapRun(t, root)); args[slices.Index(args, "--max-pages")+1] != "3" {
		t.Errorf("args %q", args)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".feature-complete", "feature-map.md")); string(b) == "# mine\n" {
		t.Error("--force kept the old map")
	}
	if out := fcx(t, "map", "init", "--output", "docs/map.md"); out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	// A new map is committed and read by everyone.
	if info, err := os.Stat(filepath.Join(root, "docs", "map.md")); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("--output: %v, %v", info, err)
	}
}

func TestMapInitFollowsTheManifestsFeatureMap(t *testing.T) {
	root := repo(t, manifestYAML+"feature_map: docs/features.md\n", "fake: verified", "")
	if out := fcx(t, "map", "init"); out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "features.md")); err != nil {
		t.Errorf("the manifest's feature_map was not written: %v", err)
	}
}

func TestMapInitNeedsAManifestOnTheBase(t *testing.T) {
	root := repo(t, "", "fake: verified", "")
	out := fcx(t, "map", "init")
	if out.code != 3 || !strings.Contains(out.stderr, "--use-head-manifest") {
		t.Errorf("exit %d, stderr %q", out.code, out.stderr)
	}
	// --use-head-manifest reads the head commit, which the crawl boots.
	writeFile(t, filepath.Join(root, ".feature-complete.yml"), manifestYAML)
	out = fcx(t, "map", "init", "--use-head-manifest")
	if out.code != 3 || !strings.Contains(out.stderr, "no .feature-complete.yml in the head commit") {
		t.Errorf("an uncommitted manifest: exit %d, stderr %q", out.code, out.stderr)
	}
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "--amend", "--no-edit")
	if out := fcx(t, "map", "init", "--use-head-manifest"); out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if req := readRequestIn(t, mapRun(t, root)); req.ManifestSource != config.SourceHead {
		t.Errorf("source %s, want head", req.ManifestSource)
	}
}

func TestMapInitRefusesBadFlagsAndSaysWhyItFailed(t *testing.T) {
	repo(t, manifestYAML, "fake: verified", "")
	if out := fcx(t, "map", "init", "--max-pages", "0"); out.code != 3 || !strings.Contains(out.stderr, "at least 1") {
		t.Errorf("--max-pages 0: exit %d, stderr %q", out.code, out.stderr)
	}
	t.Setenv("CI", "true")
	if out := fcx(t, "map", "init", "--use-head-manifest"); out.code != 3 {
		t.Errorf("--use-head-manifest in CI: exit %d, stderr %q", out.code, out.stderr)
	}
	t.Setenv("CI", "")
	crash := strings.Replace(manifestYAML, "http://app:8080/health", "http://app:8080/crash", 1)
	repo(t, crash, "fake: verified", "")
	if out := fcx(t, "map", "init"); out.code != 3 || !strings.Contains(out.stderr, "no Docker") {
		t.Errorf("a crash: exit %d, stderr %q", out.code, out.stderr)
	}
}

func TestMapRefreshProposesAnApplicablePatch(t *testing.T) {
	root := repo(t, manifestYAML, "initial", "")
	gitIn(t, root, "checkout", "main")
	path := filepath.Join(root, contract.DefaultFeatureMap)
	current := featuremap.Draft(featuremap.Crawl{Pages: []featuremap.Page{{Path: "/", Heading: "Home"}}}) + "\nA hand-written gotcha.\n"
	writeFile(t, path, current)
	gitIn(t, root, "add", contract.DefaultFeatureMap)
	gitIn(t, root, "commit", "-m", "docs: map the home page")
	out := fcx(t, "map", "refresh")
	if out.code != 0 || !strings.Contains(out.stdout, "+## Team") {
		t.Fatalf("exit %d: %s\n%s", out.code, out.stdout, out.stderr)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != current {
		t.Fatalf("changed original: %v", err)
	}
	patch := filepath.Join(t.TempDir(), "refresh.patch")
	writeFile(t, patch, out.stdout)
	gitIn(t, root, "apply", patch)
	gitIn(t, root, "commit", "-am", "docs: apply refresh")
	if out := fcx(t, "map", "refresh"); out.code != 0 || out.stdout != "" {
		t.Fatalf("second refresh: %+v", out)
	}
}

func TestMapRefreshRequiresDefaultBranch(t *testing.T) {
	repo(t, manifestYAML, "initial", "")
	if out := fcx(t, "map", "refresh"); out.code == 0 || !strings.Contains(out.stderr, "default branch") {
		t.Fatalf("unexpected result: %+v", out)
	}
}
