package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// criteriaDir is the one folder under .fc/criteria.
func criteriaDir(t *testing.T, root string) string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(root, ".fc", "criteria", "*"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("want one criteria folder, got %v (%v)", dirs, err)
	}
	return dirs[0]
}

func TestCriteriaPrintsTheIntentStageAnswer(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "exports \x1b[2J only March")
	out := fcx(t, "criteria")
	if out.code != 0 {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", out.code, out.stdout, out.stderr)
	}
	for _, want := range []string{
		"1. Given the app is running, when a client calls it, then ",
		"only March.\n   [api, risk medium, assumed, /api/thing]\n",
		"Expected check: ", "exchange", "contains", `"method":"GET"`, `"path":"/api/thing"`,
		"Warning infra_not_verified: infra/",
	} {
		if !strings.Contains(out.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out.stdout)
		}
	}
	if strings.ContainsAny(out.stdout+out.stderr, "\x1b") {
		t.Errorf("a control character reached the terminal: %q", out.stdout)
	}
	if !strings.Contains(out.stderr, "fcx: intent ok") {
		t.Errorf("no progress on stderr:\n%s", out.stderr)
	}

	dir := criteriaDir(t, root)
	for _, gone := range []string{"head", "base", "run-result.json", "evidence"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("fcx criteria wrote %s; it needs only the diff", gone)
		}
	}
	var s seen
	raw, err := os.ReadFile(filepath.Join(dir, "seen.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Diff, "+new file") {
		t.Errorf("the runner saw no diff: %q", s.Diff)
	}
	if slices.ContainsFunc(s.Env, func(e string) bool { return strings.HasPrefix(e, "GITHUB_TOKEN=") }) {
		t.Error("the runner saw GITHUB_TOKEN")
	}
	if !slices.Contains(s.Env, "ANTHROPIC_API_KEY=sk-ant-test") {
		t.Error("the runner did not get the model key")
	}
}

// seen is the part of the fake runner's seen.json these tests read.
type seen struct {
	Diff string   `json:"diff"`
	Env  []string `json:"env"`
}

func TestCriteriaFormats(t *testing.T) {
	repo(t, manifestYAML, "fake: verified", "only March")
	js := fcx(t, "criteria", "--format", "json")
	var got struct {
		Criteria []contract.Criterion `json:"criteria"`
		Warnings []contract.Warning   `json:"warnings"`
		Skipped  bool                 `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(js.stdout), &got); err != nil {
		t.Fatalf("--format json: %v\n%s", err, js.stdout)
	}
	if len(got.Criteria) != 1 || !strings.HasSuffix(got.Criteria[0].Then, "only March") || len(got.Warnings) != 1 || got.Skipped {
		t.Errorf("--format json: %+v", got)
	}
	md := fcx(t, "criteria", "--format", "markdown")
	for _, want := range []string{"Expected check", "exchange", "contains", "method", "GET", "path", "/api/thing", "| # | Given | When | Then | Surface |", "| 1 | the app is running | a client calls it | fake: verified only March | api | medium | assumed |"} {
		if !strings.Contains(md.stdout, want) {
			t.Errorf("--format markdown lacks %q:\n%s", want, md.stdout)
		}
	}
}

func TestCriteriaForASkippedChange(t *testing.T) {
	repo(t, manifestYAML, "fake: docs", "")
	out := fcx(t, "criteria")
	if out.code != 0 || !strings.Contains(out.stdout, "No criteria: intake classed the change as docs only") {
		t.Errorf("exit %d, stdout %q", out.code, out.stdout)
	}
	js := fcx(t, "criteria", "--format", "json")
	for _, want := range []string{`"skipped": true`, `"reason": "docs_only"`, `"criteria": []`, `"warnings": []`} {
		if !strings.Contains(js.stdout, want) {
			t.Errorf("--format json lacks %s: %s", want, js.stdout)
		}
	}
}

// Each fcx criteria starts its folder clean, so a log or request left by an
// earlier look is never read as this one's.
func TestCriteriaStartsItsFolderClean(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "only March")
	if out := fcx(t, "criteria"); out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	stale := filepath.Join(criteriaDir(t, root), "stale.txt")
	writeFile(t, stale, "from an earlier look\n")
	if out := fcx(t, "criteria"); out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("fcx criteria kept a file from an earlier look")
	}
}

func TestAMissingRunnerExitsTwoForCriteriaAsForVerify(t *testing.T) {
	repo(t, manifestYAML, "fake: verified", "")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	// PATH holds git and nothing else, so fc-runner cannot be found.
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, cmd := range []string{"verify", "criteria"} {
		out := fcx(t, cmd)
		if out.code != 2 || !strings.Contains(out.stderr, "fc-runner not found") {
			t.Errorf("fcx %s: exit %d, stderr %q, want 2 naming the missing fc-runner", cmd, out.code, out.stderr)
		}
	}
}

func TestCriteriaThatCannotRun(t *testing.T) {
	for name, c := range map[string]struct {
		manifest, title string
		args            []string
		code            int
		want            string
	}{
		"no manifest":           {"", "fake: verified", nil, 2, ".feature-complete.yml"},
		"no model":              {strings.Split(manifestYAML, "model:")[0], "fake: verified", nil, 2, "no model named"},
		"a runner that fails":   {manifestYAML, "fake: crash", nil, 3, "ANTHROPIC_API_KEY"},
		"a remote pull request": {manifestYAML, "fake: verified", []string{"--pr", "482"}, 3, "phase 2"},
		"the agent format":      {manifestYAML, "fake: verified", []string{"--format", "agent"}, 3, "human, json, markdown"},
	} {
		t.Run(name, func(t *testing.T) {
			repo(t, c.manifest, c.title, "")
			out := fcx(t, append([]string{"criteria"}, c.args...)...)
			if out.code != c.code || !strings.Contains(out.stderr, c.want) {
				t.Errorf("exit %d, stderr %q, want %d naming %q", out.code, out.stderr, c.code, c.want)
			}
		})
	}
}
