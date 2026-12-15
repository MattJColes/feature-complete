package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/runner/live"
)

func runMap(t *testing.T, deps mapDeps, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	root := newRoot(&out, &errb)
	// Swap the live map command for one with the test's deps.
	for _, c := range root.Commands() {
		if c.Name() == "map" {
			root.RemoveCommand(c)
		}
	}
	root.AddCommand(mapCommand(&out, &errb, deps))
	root.SetArgs(args)
	if err := root.ExecuteContext(t.Context()); err != nil {
		errb.WriteString("fc-runner: " + err.Error() + "\n")
		return exitToolFailure, out.String(), errb.String()
	}
	return 0, out.String(), errb.String()
}

func TestMapInitWritesTheDraft(t *testing.T) {
	path, dir := request(t, nil)
	var got struct {
		maxPages int
		o        live.Options
	}
	deps := mapDeps{
		getenv: func(k string) string {
			return map[string]string{envRegistryMirrors: " mirror.example ,", envRegistryCA: "/ca.pem"}[k]
		},
		mapInit: func(_ context.Context, o live.Options, maxPages int) (string, error) {
			got.o, got.maxPages = o, maxPages
			return featuremap.Draft(featuremap.Crawl{Pages: []featuremap.Page{{Path: "/", Heading: "Home"}, {Path: "/team", Heading: "Team"}}}), nil
		},
	}
	out := filepath.Join(dir, ".feature-complete", "feature-map.md")
	code, stdout, stderr := runMap(t, deps, "map", "init", "--request", path, "--output", out, "--max-pages", "7")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	draft, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(draft), "## Team\n") || len(featuremap.Lint(string(draft))) != 0 {
		t.Errorf("the draft written is not the crawl's:\n%s", draft)
	}
	if stdout != "Drafted 2 feature entries in "+out+". Edit every TODO, then run fcx map lint.\n" {
		t.Errorf("stdout %q", stdout)
	}
	if got.maxPages != 7 || got.o.Request.RunKey == "" || got.o.RegistryCA != "/ca.pem" ||
		len(got.o.RegistryMirrors) != 1 || got.o.RegistryMirrors[0] != "mirror.example" || got.o.Model != nil {
		t.Errorf("map init got maxPages %d, options %+v", got.maxPages, got.o)
	}
}

func TestMapInitDefaultsToFiftyPagesPerRole(t *testing.T) {
	path, dir := request(t, nil)
	var maxPages int
	deps := mapDeps{mapInit: func(_ context.Context, _ live.Options, n int) (string, error) {
		maxPages = n
		return "# Feature Map\n", nil
	}}
	if code, _, stderr := runMap(t, deps, "map", "init", "--request", path, "--output", filepath.Join(dir, "m.md")); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if maxPages != 50 {
		t.Errorf("max pages %d, want 50", maxPages)
	}
}

func TestMapInitFailures(t *testing.T) {
	path, dir := request(t, nil)
	never := mapDeps{mapInit: func(context.Context, live.Options, int) (string, error) {
		t.Error("the crawl ran")
		return "", nil
	}}
	for name, tc := range map[string]struct {
		deps mapDeps
		args []string
		want string
	}{
		"no output":     {never, []string{"map", "init", "--request", path}, `"output" not set`},
		"zero pages":    {never, []string{"map", "init", "--request", path, "--output", "x.md", "--max-pages", "0"}, "at least 1"},
		"a bad request": {never, []string{"map", "init", "--request", filepath.Join(dir, "none.json"), "--output", "x.md"}, "read the run request"},
		"a failed crawl": {mapDeps{mapInit: func(context.Context, live.Options, int) (string, error) {
			return "", errors.New("boot failed at setup[1]")
		}}, []string{"map", "init", "--request", path, "--output", filepath.Join(dir, "m.md")}, "map init: boot failed at setup[1]"},
	} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := runMap(t, tc.deps, tc.args...)
			if code != exitToolFailure || !strings.Contains(stderr, tc.want) {
				t.Errorf("exit %d, stderr %q, want 3 and %q", code, stderr, tc.want)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "m.md")); !os.IsNotExist(err) {
		t.Error("a failed crawl wrote a draft")
	}
}
