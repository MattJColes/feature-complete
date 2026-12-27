package sandbox

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/evidencelimits"
)

func cliSandbox(t *testing.T, d *dockerCLI) *Sandbox {
	t.Helper()
	return &Sandbox{
		opts: Options{Workspace: "/ws", Log: &bytes.Buffer{}, OrphanAge: time.Hour}, project: "fc-cli0001",
		created: time.Unix(1797380000, 0), frozen: "/state/compose.frozen.yml", docker: d, owner: "boot/1/42/7",
	}
}

// TestRunMakesAFreshContainerForEachCommand checks the shell tool's command
// runs in a container made for that call alone: compose run from the frozen
// model, removed when it exits, started without the app's dependencies, with
// the program as its entrypoint and the sandbox's labels, so Close and the
// reaper find it if the call is cut off.
func TestRunMakesAFreshContainerForEachCommand(t *testing.T) {
	f, d := newFakeDocker(t, rule{pattern: "compose *", output: "seed: 2 users\n"})
	sb := cliSandbox(t, d)
	for i := range 2 {
		out, exit, err := sb.Run(t.Context(), "app", "/invoices", "seed", "--profile", "fc test")
		if err != nil || exit != 0 || !strings.Contains(out, "seed: 2 users") {
			t.Fatalf("call %d: %q, exit %d, %v", i+1, out, exit, err)
		}
	}
	calls := f.calls()
	if len(calls) != 2 {
		t.Fatalf("calls = %q, want one compose run per command", calls)
	}
	for i, c := range calls {
		for _, want := range []string{
			"compose --project-directory /ws -p fc-cli0001 -f /state/compose.frozen.yml run -T --rm --no-deps",
			"--entrypoint /invoices",
			"--label dev.feature-complete.sandbox=fc-cli0001",
			"--label dev.feature-complete.owner=boot/1/42/7",
		} {
			if !strings.Contains(c, want) {
				t.Errorf("call %d %q lacks %q", i+1, c, want)
			}
		}
		if name := "--name fc-cli0001-cli-" + string(rune('1'+i)); !strings.Contains(c, name) {
			t.Errorf("call %d %q is not named %q", i+1, c, name)
		}
		if !strings.HasSuffix(c, " app seed --profile fc test") {
			t.Errorf("call %d %q does not end with the service and the arguments", i+1, c)
		}
		if strings.Contains(c, " exec ") {
			t.Errorf("call %d %q runs inside a running container", i+1, c)
		}
	}
}

// TestRunRefusesAProgramComposeWouldSplit checks a program name compose
// would parse into several words, or none, never reaches docker.
func TestRunRefusesAProgramComposeWouldSplit(t *testing.T) {
	for _, program := range []string{"", "/bin/sh -c", "a'b", `a"b`, `a\b`, "$HOME/x", "`x`", "a\tb"} {
		f, d := newFakeDocker(t)
		if _, _, err := cliSandbox(t, d).Run(t.Context(), "app", program, "x"); err == nil {
			t.Errorf("program %q was accepted", program)
		}
		if n := len(f.calls()); n != 0 {
			t.Errorf("program %q reached docker in %d calls", program, n)
		}
	}
}

func TestRunKeepsOutputBeforeTheDiagnosticTail(t *testing.T) {
	want := "first row\n" + strings.Repeat("another row\n", tailLines)
	_, d := newFakeDocker(t, rule{pattern: "compose *", output: want, code: 2})
	got, exit, err := cliSandbox(t, d).Run(t.Context(), "app", "export")
	if err != nil || exit != 2 || got != want {
		t.Fatalf("got %d bytes, exit %d, %v; want all %d bytes and exit 2", len(got), exit, err, len(want))
	}
}

func TestRunWithholdsIncompleteCommandOutput(t *testing.T) {
	limit := int(evidencelimits.DefaultCaps().Log)
	_, d := newFakeDocker(t, rule{pattern: "compose *", output: strings.Repeat("x", limit+1)})
	got, exit, err := cliSandbox(t, d).Run(t.Context(), "app", "export")
	if err == nil || exit != -1 || got != "" {
		t.Fatalf("got %d bytes, exit %d, %v; want no transcript and an error", len(got), exit, err)
	}
}

func TestRunWithholdsOutputAfterTheClientIsSignalled(t *testing.T) {
	_, d := newFakeDocker(t)
	const interrupted = "#!/bin/sh\nprintf partial\nkill -TERM $$\n"
	if err := os.WriteFile(d.bin, []byte(interrupted), 0o700); err != nil { //nolint:gosec // executable fake Docker client in the test directory
		t.Fatal(err)
	}
	got, exit, err := cliSandbox(t, d).Run(t.Context(), "app", "export")
	if err == nil || exit != -1 || got != "" {
		t.Fatalf("got %d bytes, exit %d, %v; want no transcript and an error", len(got), exit, err)
	}
}

func TestLogStartUsesDockerTimeWithSubsecondPrecision(t *testing.T) {
	_, d := newFakeDocker(t, rule{pattern: "info --format {{.SystemTime}}", output: "2026-12-27T20:40:10.377094039+11:00\n"})
	start, err := cliSandbox(t, d).LogStart(t.Context())
	if err != nil || start.UTC().Format(time.RFC3339Nano) != "2026-12-27T09:40:10.377094039Z" {
		t.Fatalf("log start = %v, %v", start, err)
	}
}

func TestLogStartRefusesAnUnreadableDockerClock(t *testing.T) {
	_, d := newFakeDocker(t, rule{pattern: "info *", output: "unknown\n"})
	if _, err := cliSandbox(t, d).LogStart(t.Context()); err == nil {
		t.Fatal("expected a clock error instead of a host time fallback")
	}
}
