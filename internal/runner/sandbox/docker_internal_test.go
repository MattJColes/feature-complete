package sandbox

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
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
	builder := `[{"HostConfig":{"Memory":4294967296,"CpuQuota":200000,"CpuPeriod":100000},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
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
	unlimited := `[{"HostConfig":{"Memory":0,"CpuQuota":0,"CpuPeriod":0},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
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

// TestBuilderRoundsTheCPUQuotaAndFillsPartialLimits: a fractional CPU quota
// rounds to whole microseconds and a partial Limits gets defaults for the
// fields it leaves empty.
func TestBuilderRoundsTheCPUQuotaAndFillsPartialLimits(t *testing.T) {
	builder := `[{"HostConfig":{"Memory":2147483648,"CpuQuota":29000,"CpuPeriod":100000},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	f, d := newFakeDocker(t,
		rule{pattern: "inspect --format *fc-abcdef12-proxy", output: "172.20.0.2\n"},
		rule{pattern: "inspect buildx_buildkit_fc-abcdef120", output: builder},
	)
	sb := buildSandbox(t, d)
	sb.opts.Limits = Limits{Memory: "2g", CPUs: 0.29}
	if err := sb.build(t.Context(), Command{Sub: "build"}); err != nil {
		t.Fatal(err)
	}
	var create string
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "buildx create") {
			create = c
		}
	}
	if !strings.Contains(create, "--driver-opt memory=2g") || !strings.Contains(create, "--driver-opt cpu-quota=29000") {
		t.Errorf("create lacks rounded quota or given memory: %s", create)
	}
}

// A partial Limits gets defaults for the fields it leaves out.
func TestBuilderFillsTheMissingLimitFields(t *testing.T) {
	builder := `[{"HostConfig":{"Memory":4294967296,"CpuQuota":200000,"CpuPeriod":100000},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	for name, limits := range map[string]Limits{
		"memory only":   {Memory: "2g"},
		"no cpus":       {Memory: "2g", CPUs: 0},
		"no memory":     {CPUs: 0.5},
		"negative cpus": {Memory: "2g", CPUs: -1},
	} {
		t.Run(name, func(t *testing.T) {
			f, d := newFakeDocker(t,
				rule{pattern: "inspect --format *fc-abcdef12-proxy", output: "172.20.0.2\n"},
				rule{pattern: "inspect buildx_buildkit_fc-abcdef120", output: builder},
			)
			sb := buildSandbox(t, d)
			sb.opts.Limits = limits
			if err := sb.build(t.Context(), Command{Sub: "build"}); err != nil {
				t.Fatal(err)
			}
			var create string
			for _, c := range f.calls() {
				if strings.HasPrefix(c, "buildx create") {
					create = c
				}
			}
			if !strings.Contains(create, "--driver-opt memory=") || !strings.Contains(create, "--driver-opt cpu-quota=") {
				t.Errorf("create lacks filled limits: %s", create)
			}
			if strings.Contains(create, "memory= ") || strings.Contains(create, "cpu-quota=0") {
				t.Errorf("create kept an empty default: %s", create)
			}
		})
	}
}

func TestCheckBuilderReportsBadNetworkAndLimits(t *testing.T) {
	good := `[{"HostConfig":{"Memory":4294967296,"CpuQuota":200000,"CpuPeriod":100000},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	if p := checkBuilder([]byte(good), "fc-abcdef12-build"); len(p) != 0 {
		t.Errorf("good builder problems = %v", p)
	}
	wrongNet := `[{"HostConfig":{"Memory":4294967296,"CpuQuota":200000,"CpuPeriod":100000},"NetworkSettings":{"Networks":{"bridge":{}}}}]`
	if p := checkBuilder([]byte(wrongNet), "fc-abcdef12-build"); len(p) != 1 || !strings.Contains(p[0], "network") {
		t.Errorf("wrong network problems = %v", p)
	}
	noCPU := `[{"HostConfig":{"Memory":4294967296,"CpuQuota":0,"CpuPeriod":0},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	if p := checkBuilder([]byte(noCPU), "fc-abcdef12-build"); len(p) != 1 || !strings.Contains(p[0], "cpu") {
		t.Errorf("no cpu problems = %v", p)
	}
	noMem := `[{"HostConfig":{"Memory":0,"CpuQuota":200000,"CpuPeriod":100000},"NetworkSettings":{"Networks":{"fc-abcdef12-build":{}}}}]`
	if p := checkBuilder([]byte(noMem), "fc-abcdef12-build"); len(p) != 1 || !strings.Contains(p[0], "memory") {
		t.Errorf("no memory problems = %v", p)
	}
}

// TestLineTailBoundsAHugeLine: untrusted build output can write a line
// without a newline; the partial buffer and the kept lines stay bounded.
func TestLineTailBoundsAHugeLine(t *testing.T) {
	tail := &lineTail{max: 5}
	chunk := bytes.Repeat([]byte("x"), 1<<20)
	for range 4 {
		if _, err := tail.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if len(tail.partial) > maxLineBytes {
		t.Errorf("partial line grew to %d bytes, over %d", len(tail.partial), maxLineBytes)
	}
	if _, err := tail.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	if got := tail.String(); len(got) > maxLineBytes {
		t.Errorf("kept line is %d bytes, want at most %d", len(got), maxLineBytes)
	}
}

// TestOutputCapsBothStreams: a hostile command cannot grow output() without
// limit.
func TestOutputCapsBothStreams(t *testing.T) {
	big := strings.Repeat("y", 2*outputCap)
	cmd := &dockerCLI{bin: writeBigScript(t, big), env: []string{"PATH=/usr/bin:/bin"}, dir: t.TempDir()}
	out, err := cmd.output(t.Context(), "version")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > outputCap {
		t.Errorf("output kept %d bytes, want at most %d", len(out), outputCap)
	}
}

// writeBigScript makes a script that prints big to stdout and to stderr.
func writeBigScript(t *testing.T, big string) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(data, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "docker")
	body := "#!/bin/sh\ncat " + data + "\ncat " + data + " >&2\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil { //nolint:gosec // a test's own executable script
		t.Fatal(err)
	}
	return script
}
