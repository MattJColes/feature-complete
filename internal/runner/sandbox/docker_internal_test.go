package sandbox

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// buildSandbox is a sandbox with the state build needs.
func buildSandbox(t *testing.T, d *dockerCLI) *Sandbox {
	t.Helper()
	state := t.TempDir()
	return &Sandbox{
		opts:     Options{Workspace: t.TempDir(), Log: io.Discard, Limits: DefaultLimits()},
		project:  "fc-abcdef12",
		stateDir: state,
		docker:   d,
		helper:   "/fc-runner",
	}
}

// TestBuildFailsUnderRequiredGVisor: buildx creates buildkitd with no
// runtime option, so a run that requires gVisor must fail at the build
// instead of building on the host kernel.
func TestBuildFailsUnderRequiredGVisor(t *testing.T) {
	f, d := newFakeDocker(t)
	sb := buildSandbox(t, d)
	sb.opts.RequireGVisor = true
	err := sb.build(t.Context(), Command{Sub: "build"})
	var be *BootError
	if !errors.As(err, &be) || be.Step != StepBuild || !strings.Contains(err.Error(), "runsc") {
		t.Fatalf("build error %v, want boot_failed at build naming runsc", err)
	}
	if calls := f.calls(); len(calls) != 0 {
		t.Errorf("docker ran before the refusal: %q", calls)
	}
}

// TestBuildPassesTheLimitsBuildxAccepts: the docker-container driver takes
// only a few driver-opts, so the builder gets the memory and CPU limits
// helperArgs asks for, and the container buildx made is checked for them.
func TestBuildPassesTheLimitsBuildxAccepts(t *testing.T) {
	builder := `[{"HostConfig":{"Memory":4294967296,"CPUQuota":200000,"CPUPeriod":100000},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	f, d := newFakeDocker(t,
		rule{pattern: "inspect --format *fc-abcdef12-proxy", output: "172.20.0.2\n"},
		rule{pattern: "inspect buildx_buildkit_fc-abcdef120", output: builder},
	)
	sb := buildSandbox(t, d)
	if err := sb.build(t.Context(), Command{Sub: "build"}); err != nil {
		t.Fatal(err)
	}
	var create string
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "buildx create") {
			create = c
		}
	}
	if create == "" {
		t.Fatalf("no buildx create call in %q", f.calls())
	}
	for _, want := range []string{
		"--driver-opt network=fc-abcdef12-build",
		"--driver-opt memory=4g",
		"--driver-opt memory-swap=4g",
		"--driver-opt cpu-quota=200000",
		"--driver-opt cpu-period=100000",
	} {
		if !strings.Contains(create, want) {
			t.Errorf("buildx create lacks %q: %s", want, create)
		}
	}
	if index(f.calls(), "compose ") < 0 {
		t.Errorf("the build never ran compose build: %q", f.calls())
	}
}

func TestBuildRefusesABuilderWithoutLimits(t *testing.T) {
	unlimited := `[{"HostConfig":{"Memory":0,"CPUQuota":0,"CPUPeriod":0},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	f, d := newFakeDocker(t,
		rule{pattern: "inspect --format *fc-abcdef12-proxy", output: "172.20.0.2\n"},
		rule{pattern: "inspect buildx_buildkit_fc-abcdef120", output: unlimited},
	)
	sb := buildSandbox(t, d)
	err := sb.build(t.Context(), Command{Sub: "build"})
	var be *BootError
	if !errors.As(err, &be) || be.Step != StepBuild || !strings.Contains(err.Error(), "builder") {
		t.Fatalf("build error %v, want boot_failed at build naming the builder", err)
	}
	if index(f.calls(), "compose ") >= 0 {
		t.Errorf("compose build ran for a refused builder: %q", f.calls())
	}
}
