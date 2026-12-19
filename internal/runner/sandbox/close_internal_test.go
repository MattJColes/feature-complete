package sandbox

import (
	"io"
	"os"
	"testing"
)

// booted is a sandbox in the state a build-and-start leaves: a frozen
// compose file, a builder, a proxy, a browser and three networks.
func booted(t *testing.T, d *dockerCLI) *Sandbox {
	t.Helper()
	state := t.TempDir()
	return &Sandbox{
		opts:     Options{Workspace: t.TempDir(), Log: io.Discard},
		project:  "fc-abcdef12",
		stateDir: state,
		frozen:   state + "/compose.frozen.yml",
		docker:   d,
		builder:  "fc-abcdef12",
		proxy:    "fc-abcdef12-proxy",
		browser:  "fc-abcdef12-browser",
		networks: []string{"fc-abcdef12-run", "fc-abcdef12-build", "fc-abcdef12-egress"},
	}
}

// TestCloseRemovesEverythingWithACancelledContext is the leak tests hit:
// t.Context() is done when cleanups run, so a Close that used it ran no
// docker command and left every container and network behind.
func TestCloseRemovesEverythingWithACancelledContext(t *testing.T) {
	f, d := newFakeDocker(t)
	sb := booted(t, d)
	if err := sb.Close(cancelled()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	calls := f.calls()
	for _, want := range []string{
		"rm -f fc-abcdef12-browser",
		"compose --project-directory",
		"buildx rm --force fc-abcdef12",
		"rm -f fc-abcdef12-proxy",
		"network rm fc-abcdef12-build",
		"network rm fc-abcdef12-egress",
		"network rm fc-abcdef12-run",
	} {
		if index(calls, want) < 0 {
			t.Errorf("Close never ran %q; calls:\n%v", want, calls)
		}
	}
	if _, err := os.Stat(sb.stateDir); !os.IsNotExist(err) {
		t.Errorf("the state directory survived: %v", err)
	}
}

// TestCloseKeepsWhatItCouldNotRemove checks a failed removal stays on the
// sandbox, so a second Close tries it again instead of forgetting it.
func TestCloseKeepsWhatItCouldNotRemove(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "buildx rm*", code: 1, once: "buildx"},
		rule{pattern: "rm -f fc-abcdef12-proxy", code: 1, once: "proxy"},
		rule{pattern: "rm -f fc-abcdef12-browser", code: 1, once: "browser"},
		rule{pattern: "compose *down*", code: 1, once: "down"},
		rule{pattern: "network rm fc-abcdef12-run", code: 1, once: "run"},
	)
	sb := booted(t, d)
	if err := sb.Close(t.Context()); err == nil {
		t.Fatal("the first Close reported no error")
	}
	if err := sb.Close(t.Context()); err != nil {
		t.Fatalf("the second Close: %v", err)
	}
	calls := f.calls()
	for _, c := range []string{"buildx rm --force fc-abcdef12", "rm -f fc-abcdef12-proxy", "rm -f fc-abcdef12-browser", "network rm fc-abcdef12-run"} {
		if n := count(calls, c); n != 2 {
			t.Errorf("%q ran %d times, want 2 (once failing, once on the retry)", c, n)
		}
	}
	if n := count(calls, "compose --project-directory"); n != 2 {
		t.Errorf("compose down ran %d times, want 2", n)
	}
	// What succeeded the first time is not repeated.
	if n := count(calls, "network rm fc-abcdef12-build"); n != 1 {
		t.Errorf("the build network was removed %d times, want 1", n)
	}
	if err := sb.Close(t.Context()); err != nil {
		t.Fatalf("a third Close: %v", err)
	}
	if n := len(f.calls()); n != len(calls) {
		t.Errorf("a Close after a clean one ran %d more calls", n-len(calls))
	}
}

// TestCloseRemovesContainersBeforeNetworks checks the order: a network with
// a container still attached cannot be removed.
func TestCloseRemovesContainersBeforeNetworks(t *testing.T) {
	f, d := newFakeDocker(t)
	if err := booted(t, d).Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	calls := f.calls()
	firstNet := index(calls, "network rm")
	for _, c := range []string{"rm -f fc-abcdef12-browser", "compose --project-directory", "buildx rm", "rm -f fc-abcdef12-proxy"} {
		if i := index(calls, c); i < 0 || i > firstNet {
			t.Errorf("%q at %d, after the first network rm at %d", c, i, firstNet)
		}
	}
}

// TestCloseRemovesTheProjectsImages checks the images compose built for the
// project go with it. compose down keeps them, since the frozen model names
// each one, and every run used to leave an app and a tests image behind.
func TestCloseRemovesTheProjectsImages(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "image ls -q --filter label=com.docker.compose.project=fc-abcdef12", output: "sha256:aa\nsha256:bb\nsha256:aa\n"},
		rule{pattern: "image rm*", code: 1, once: "rmi"},
	)
	sb := booted(t, d)
	if err := sb.Close(t.Context()); err == nil {
		t.Fatal("Close reported no error when the images stayed")
	}
	if err := sb.Close(t.Context()); err != nil {
		t.Fatalf("the second Close: %v", err)
	}
	calls := f.calls()
	if n := count(calls, "image rm -f sha256:aa sha256:bb"); n != 2 {
		t.Errorf("image rm of both images, once each, ran %d times, want 2; calls:\n%v", n, calls)
	}
	if down, rmi := index(calls, "compose --project-directory"), index(calls, "image rm"); rmi < down {
		t.Errorf("the images were removed at %d, before compose down at %d", rmi, down)
	}
}

// TestCloseRemovesEveryContainerItLabelled covers a container Close does
// not track by name, such as the health probe whose `docker run --rm` was
// killed when the run was stopped: the container outlives its CLI and
// keeps the run network in use. Close removes every container labelled
// with the project before it removes the networks.
func TestCloseRemovesEveryContainerItLabelled(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "ps -aq --filter label=dev.feature-complete.sandbox=fc-abcdef12", output: "c0ffee\nbeef42\n"},
	)
	if err := booted(t, d).Close(cancelled()); err != nil {
		t.Fatal(err)
	}
	calls := f.calls()
	rm := index(calls, "rm -f -v c0ffee beef42")
	if rm < 0 {
		t.Fatalf("Close never removed the labelled containers; calls:\n%v", calls)
	}
	if net := index(calls, "network rm fc-abcdef12-run"); net < rm {
		t.Errorf("the run network was removed at %d, before the labelled containers at %d", net, rm)
	}
}

func TestResetAppRefusesToStartWhenVolumesCannotBeRemoved(t *testing.T) {
	f, d := newFakeDocker(t, rule{pattern: "compose *down -v*", code: 1})
	sb := booted(t, d)
	if err := sb.ResetApp(t.Context()); err == nil {
		t.Fatal("reset succeeded after compose down failed")
	}
	if calls := f.calls(); len(calls) != 1 {
		t.Errorf("expected just compose down, got %v", calls)
	}
}
