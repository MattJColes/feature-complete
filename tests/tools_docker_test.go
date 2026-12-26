package tests

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/host/cli"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
	"github.com/MattJColes/feature-complete/internal/runner/stages/crawl"
	"github.com/MattJColes/feature-complete/tests/testimage"
)

// invoicesRepo makes a git repo of the invoices app with manifest as its
// .feature-complete.yml, changes into it and puts the real fc-runner on
// PATH with the registry mirror settings.
func invoicesRepo(t *testing.T, manifest string) string {
	t.Helper()
	sandboxtest.RequireDocker(t)
	if runtime.GOOS == "darwin" {
		t.Setenv("FC_RUNNER_IMAGE", testimage.Build(t, repoRootDir(t)))
	}
	runner := sandboxtest.HelperBinary(t)
	app := sandboxtest.InvoicesDir(t)
	repo := t.TempDir()
	copyTree(t, app, repo)
	raw, err := os.ReadFile(filepath.Join(app, manifest))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".feature-complete.yml"), raw, 0o600); err != nil { //nolint:gosec // a temp folder this test made
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "The invoices app")
	t.Chdir(repo)
	t.Setenv("PATH", filepath.Dir(runner)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FC_REGISTRY_MIRRORS", os.Getenv("FC_TEST_REGISTRY_MIRROR"))
	t.Setenv("FC_REGISTRY_CA", os.Getenv("FC_TEST_REGISTRY_CA"))
	t.Setenv("CI", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return repo
}

// TestDoctorNamesTheHostARefusedBuildReached boots the invoices app with a
// Dockerfile that reaches example.com, which egress.build does not list.
// The build step fails, and its fix names the host to add.
func TestDoctorNamesTheHostARefusedBuildReached(t *testing.T) {
	invoicesRepo(t, "egress.feature-complete.yml")
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Execute(t.Context(), []string{"doctor", "--output", out}, &stdout, &stderr)
	if code != 2 {
		log, _ := os.ReadFile(filepath.Join(out, "runner.log"))
		t.Fatalf("exit %d, want 2\nstdout:\n%s\nstderr:\n%s\nrunner.log:\n%s", code, stdout.String(), stderr.String(), log)
	}
	for _, want := range []string{
		"fail  build", "fix: the build reached example.com, which egress.build does not allow",
		"skip  start              not reached",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout has no %q:\n%s", want, stdout.String())
		}
	}
	t.Logf("fcx doctor with a refused build host:\n%s", stdout.String())
}

// TestMapInitDraftsTheInvoicesMap runs fcx map init on the invoices app with
// the real fc-runner: an entry per page, the Delete form recorded as a
// gotcha it did not submit, and a draft that lints clean. The runner's own
// Docker test proves the crawl submits nothing, by the app's counter.
func TestMapInitDraftsTheInvoicesMap(t *testing.T) {
	repo := invoicesRepo(t, ".feature-complete.yml")
	// The app ships a hand-written map, which map init would not replace.
	gitRun(t, repo, "rm", "-r", "-q", ".feature-complete")
	gitRun(t, repo, "commit", "-q", "-m", "No Feature Map yet")
	var stdout, stderr bytes.Buffer
	code := cli.Execute(t.Context(), []string{"map", "init"}, &stdout, &stderr)
	if code != 0 {
		logs, _ := filepath.Glob(filepath.Join(repo, ".fc", "map", "*", "runner.log"))
		var log []byte
		if len(logs) == 1 {
			log, _ = os.ReadFile(logs[0])
		}
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s\nrunner.log:\n%s", code, stdout.String(), stderr.String(), log)
	}
	draft, err := os.ReadFile(filepath.Join(repo, ".feature-complete", "feature-map.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Invoices", "## Team", "`Delete` (`POST /settings/team/delete`) changes data; the crawl did not submit it."} {
		if !strings.Contains(string(draft), want) {
			t.Errorf("the draft has no %q:\n%s", want, draft)
		}
	}
	if problems := featuremap.Lint(string(draft)); len(problems) != 0 {
		t.Errorf("the draft has %d lint problems: %+v", len(problems), problems)
	}
	if !strings.HasPrefix(stdout.String(), "Drafted ") {
		t.Errorf("stdout %q", stdout.String())
	}
	t.Logf("stdout: %s", stdout.String())
}

func TestMapInitsDefaultPagesAreTheRunnersDefault(t *testing.T) {
	if cli.DefaultMapPages != crawl.DefaultMaxPages {
		t.Errorf("fcx map init defaults to %d pages, fc-runner to %d", cli.DefaultMapPages, crawl.DefaultMaxPages)
	}
}
