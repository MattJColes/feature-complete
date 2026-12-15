// Package tests holds repo-wide checks that span packages.
package tests

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/MattJColes/feature-complete"

const (
	hostPkgs   = module + "/internal/host"
	runnerPkgs = module + "/internal/runner"
)

// TestTrustBoundary holds the import rule from ADR 0001: fcx never links
// runner code, fc-runner never links host code, and the shared packages link
// neither side. A side that links the other could carry its secrets or its
// sandbox duties across the boundary.
func TestTrustBoundary(t *testing.T) {
	rules := []struct {
		name      string
		pattern   string
		mustReach string
		forbidden []string
	}{
		{"fcx never reaches the runner", "./cmd/fcx", hostPkgs, []string{runnerPkgs}},
		{"fc-runner never reaches the host", "./cmd/fc-runner", runnerPkgs, []string{hostPkgs}},
		{"core reaches neither side", "./internal/core/...", "", []string{hostPkgs, runnerPkgs}},
		{"contract reaches neither side", "./internal/contract/...", "", []string{hostPkgs, runnerPkgs}},
	}
	for _, r := range rules {
		t.Run(r.name, func(t *testing.T) {
			deps := goListDeps(t, r.pattern)
			if bad := violations(deps, r.forbidden); len(bad) > 0 {
				t.Errorf("%s links packages across the trust boundary:\n  %s",
					r.pattern, strings.Join(bad, "\n  "))
			}
			// Guard against a vacuous pass: a command that links none of its
			// own side's packages would satisfy the rule while testing nothing.
			if r.mustReach != "" && len(violations(deps, []string{r.mustReach})) == 0 {
				t.Errorf("%s links no %s package, so the boundary check proves nothing",
					r.pattern, r.mustReach)
			}
		})
	}
}

// TestViolations checks the matcher on its own, so the rule cannot pass
// because the matcher stopped matching.
func TestViolations(t *testing.T) {
	cases := []struct {
		name      string
		deps      []string
		forbidden []string
		want      []string
	}{
		{
			name:      "a nested runner package is caught",
			deps:      []string{"fmt", hostPkgs + "/cli", runnerPkgs + "/model"},
			forbidden: []string{runnerPkgs},
			want:      []string{runnerPkgs + "/model"},
		},
		{
			name:      "the forbidden root itself is caught",
			deps:      []string{runnerPkgs},
			forbidden: []string{runnerPkgs},
			want:      []string{runnerPkgs},
		},
		{
			name:      "a sibling with a shared prefix is not caught",
			deps:      []string{runnerPkgs + "x/model", module + "/internal/core/verdict"},
			forbidden: []string{runnerPkgs},
			want:      nil,
		},
		{
			name:      "every forbidden root is checked",
			deps:      []string{hostPkgs + "/forge", runnerPkgs + "/agent"},
			forbidden: []string{hostPkgs, runnerPkgs},
			want:      []string{hostPkgs + "/forge", runnerPkgs + "/agent"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := violations(c.deps, c.forbidden); !slices.Equal(got, c.want) {
				t.Errorf("violations() = %q, want %q", got, c.want)
			}
		})
	}
}

// violations returns the packages in deps that are, or sit under, any of the
// forbidden import paths.
func violations(deps, forbidden []string) []string {
	var bad []string
	for _, d := range deps {
		for _, f := range forbidden {
			if d == f || strings.HasPrefix(d, f+"/") {
				bad = append(bad, d)
				break
			}
		}
	}
	return bad
}

// goListDeps returns every package the pattern links, run from the module
// root (this file's parent directory).
func goListDeps(t *testing.T, pattern string) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", pattern)
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			t.Fatalf("go list -deps %s: %v\n%s", pattern, err, exitErr.Stderr)
		}
		t.Fatalf("go list -deps %s: %v", pattern, err)
	}
	return strings.Fields(string(out))
}

// TestOnlyTheAdapterImportsDBOS holds the durability rule: nothing outside
// internal/runner/runtime/dbos imports DBOS, so the engine can change behind
// the Runtime interface.
func TestOnlyTheAdapterImportsDBOS(t *testing.T) {
	const adapter = runnerPkgs + "/runtime/dbos"
	const dbos = "github.com/dbos-inc/"
	cmd := exec.CommandContext(t.Context(), "go", "list", "-f",
		"{{.ImportPath}} {{join .Imports \" \"}} {{join .TestImports \" \"}} {{join .XTestImports \" \"}}", "./...")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	adapterImports := false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		pkg := fields[0]
		for _, imp := range fields[1:] {
			if !strings.HasPrefix(imp, dbos) {
				continue
			}
			if pkg == adapter {
				adapterImports = true
				continue
			}
			t.Errorf("%s imports %s; only %s may", pkg, imp, adapter)
		}
	}
	if !adapterImports {
		t.Errorf("%s imports no DBOS package, so this check proves nothing", adapter)
	}
}
