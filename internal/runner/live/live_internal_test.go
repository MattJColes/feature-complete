package live

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
)

func ptr[T any](v T) *T { return &v }

func TestMaxTurnsComesFromTheRequestThenTheManifest(t *testing.T) {
	cases := map[string]struct {
		req  contract.Request
		want int
	}{
		"the request's budget": {contract.Request{Budget: &contract.Budget{MaxTurns: 12},
			Manifest: contract.Manifest{Budget: &contract.BudgetConfig{MaxTurns: ptr(30)}}}, 12},
		"the manifest's budget": {contract.Request{Budget: &contract.Budget{},
			Manifest: contract.Manifest{Budget: &contract.BudgetConfig{MaxTurns: ptr(30)}}}, 30},
		"neither": {contract.Request{}, contract.DefaultMaxTurns},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := New(Options{Request: tc.req}).maxTurns(); got != tc.want {
				t.Errorf("maxTurns() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestViewportsDefaultToTheSchemaPair(t *testing.T) {
	got := New(Options{}).viewports()
	want := []contract.Viewport{{Name: "desktop", Width: 1280, Height: 800}, {Name: "mobile", Width: 390, Height: 844}}
	if !slices.Equal(got, want) {
		t.Errorf("default viewports %v, want %v", got, want)
	}
	own := []contract.Viewport{{Name: "tablet", Width: 820, Height: 1180}}
	if got := New(Options{Request: contract.Request{Manifest: contract.Manifest{Viewports: own}}}).viewports(); !slices.Equal(got, own) {
		t.Errorf("manifest viewports %v, want %v", got, own)
	}
}

func TestWorkspaceFoldersResolveAgainstTheRunDirectory(t *testing.T) {
	s := New(Options{Request: contract.Request{Workspace: contract.Workspace{Dir: "/run"}}})
	for in, want := range map[string]string{"head": "/run/head", "/abs/base": "/abs/base", "": ""} {
		if got := s.dir(in); got != want {
			t.Errorf("dir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTheManifestHashChangesWithTheManifest(t *testing.T) {
	a, err := New(Options{}).manifestHash()
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(Options{Request: contract.Request{Manifest: contract.Manifest{Version: 1}}}).manifestHash()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || len(a) != 64 {
		t.Errorf("hashes %q and %q: want two different SHA-256 sums", a, b)
	}
}

func TestEachBootGetsAFreshSandboxID(t *testing.T) {
	a, err := sandboxID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := sandboxID()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(a) {
		t.Errorf("ids %q and %q: want two different 8-hex-digit ids", a, b)
	}
}

func TestReadWorkspaceStaysInTheRunDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "change.diff"), []byte("diff"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readWorkspace(dir, "change.diff"); err != nil || got != "diff" {
		t.Errorf("readWorkspace = %q, %v", got, err)
	}
	if _, err := readWorkspace(filepath.Join(dir, "sub"), "../change.diff"); err == nil {
		t.Error("read a file outside the run directory")
	}
	if _, err := readWorkspace(dir, "missing"); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing file: %v", err)
	}
}

func TestNoTestsCommandIsReportedAsNoTests(t *testing.T) {
	for name, tests := range map[string]*contract.TestsConfig{"no tests block": nil, "an empty command": {}} {
		s := &session{st: New(Options{Request: contract.Request{Manifest: contract.Manifest{Tests: tests}}})}
		if _, err := s.Tests(t.Context(), nil); !errors.Is(err, run.ErrNoTests) {
			t.Errorf("%s: %v, want run.ErrNoTests", name, err)
		}
	}
}

func TestOrphanAgeIsTwiceTheTimeBudget(t *testing.T) {
	cases := map[string]struct {
		req  contract.Request
		want time.Duration
	}{
		"the request's budget": {contract.Request{Budget: &contract.Budget{MaxMinutes: 90}}, 180 * time.Minute},
		"the default budget":   {contract.Request{}, 2 * contract.DefaultMaxMinutes * time.Minute},
		"no time limit":        {contract.Request{Budget: &contract.Budget{MaxUSD: 1}}, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := New(Options{Request: tc.req}).orphanAge(); got != tc.want {
				t.Errorf("orphanAge() = %v, want %v", got, tc.want)
			}
			if got := New(Options{Request: tc.req}).sandboxOptions("dir", "abcdef12", false).OrphanAge; got != tc.want {
				t.Errorf("the sandbox's OrphanAge = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResumedAttemptFromOldProjectLeavesNewAppAlone(t *testing.T) {
	s := &session{sb: &sandbox.Sandbox{}, st: New(Options{})}
	got, err := s.Attempt(t.Context(), nil, contract.Criterion{}, 1, "old-project", budget.Limit{})
	if err != nil || !got.Stale || got.Attempt != 1 {
		t.Fatalf("old attempt returned %+v, %v", got, err)
	}
}

func TestHeadPhotosWithoutBaseDoNotClaimZeroChanges(t *testing.T) {
	s := &session{st: New(Options{})}
	vis, err := s.visual(t.Context(), make([]sweep.Shot, 2), nil)
	if err != nil {
		t.Fatal(err)
	}
	if vis.Count() != nil || vis.Skipped != 2 || len(vis.Warnings) != 1 || vis.Warnings[0].Code != sweep.WarnBasePhotosMissing {
		t.Errorf("missing base must skip both comparisons with one warning, got %+v", vis)
	}
}

func TestSharedSynthesisRequiresSerialAttempts(t *testing.T) {
	st := New(Options{})
	if !st.SupportsIsolatedSessions() {
		t.Fatal("independent Docker projects should be available")
	}
	st.synth = &synthesis{}
	if st.SupportsIsolatedSessions() {
		t.Fatal("shared synthesis would mix criteria")
	}
}
