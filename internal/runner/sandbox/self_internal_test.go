package sandbox

import (
	"testing"
)

// TestARunnerInAContainerJoinsTheRunNetwork is task 35's unit test: when
// fc-runner runs in a container, the sandbox connects that container to
// the run network it creates, since the runner dials the app and the
// browser at their addresses there.
func TestARunnerInAContainerJoinsTheRunNetwork(t *testing.T) {
	f, d := newFakeDocker(t)
	sb := &Sandbox{opts: Options{Self: "fc-runner-1a2b3c"}, project: "fc-abcdef12", docker: d}
	if err := sb.network(t.Context(), sb.RunNetwork(), true); err != nil {
		t.Fatal(err)
	}
	if err := sb.join(t.Context(), sb.RunNetwork()); err != nil {
		t.Fatal(err)
	}
	calls := f.calls()
	create, connect := index(calls, "network create"), index(calls, "network connect fc-abcdef12-run fc-runner-1a2b3c")
	if create < 0 || connect < create {
		t.Errorf("network create at %d, connect at %d, want a connect after the create; calls:\n%v", create, connect, calls)
	}
}

// TestARunnerOnTheHostJoinsNothing: with no container to join, the sandbox
// makes no connect call at all.
func TestARunnerOnTheHostJoinsNothing(t *testing.T) {
	f, d := newFakeDocker(t)
	sb := &Sandbox{project: "fc-abcdef12", docker: d}
	if err := sb.join(t.Context(), sb.RunNetwork()); err != nil {
		t.Fatal(err)
	}
	if n := count(f.calls(), "network connect"); n != 0 {
		t.Errorf("a runner on the host made %d connect calls", n)
	}
}

// TestCloseLeavesTheRunNetworkBeforeRemovingIt: Docker refuses to remove a
// network with a container still on it, so Close disconnects the runner's
// own container first.
func TestCloseLeavesTheRunNetworkBeforeRemovingIt(t *testing.T) {
	f, d := newFakeDocker(t)
	sb := booted(t, d)
	sb.opts.Self = "fc-runner-1a2b3c"
	sb.joined = []string{"fc-abcdef12-run"}
	if err := sb.Close(cancelled()); err != nil {
		t.Fatal(err)
	}
	calls := f.calls()
	leave := index(calls, "network disconnect --force fc-abcdef12-run fc-runner-1a2b3c")
	rm := index(calls, "network rm fc-abcdef12-run")
	if leave < 0 || rm < leave {
		t.Errorf("disconnect at %d, network rm at %d, want the disconnect first; calls:\n%v", leave, rm, calls)
	}
}

// TestCloseRetriesALeaveThatFailed keeps a failed disconnect on the
// sandbox, so the second Close tries it again.
func TestCloseRetriesALeaveThatFailed(t *testing.T) {
	f, d := newFakeDocker(t, rule{pattern: "network disconnect*", code: 1, once: "leave"})
	sb := booted(t, d)
	sb.opts.Self = "fc-runner-1a2b3c"
	sb.joined = []string{"fc-abcdef12-run"}
	if err := sb.Close(t.Context()); err == nil {
		t.Fatal("the first Close reported no error")
	}
	if err := sb.Close(t.Context()); err != nil {
		t.Fatalf("the second Close: %v", err)
	}
	if n := count(f.calls(), "network disconnect --force fc-abcdef12-run fc-runner-1a2b3c"); n != 2 {
		t.Errorf("the disconnect ran %d times, want 2", n)
	}
}

// TestSelfComesFromTheEnvironment: whoever starts fc-runner in a container
// names that container in FC_SELF_CONTAINER.
func TestSelfComesFromTheEnvironment(t *testing.T) {
	for _, c := range []struct {
		name    string
		self    string
		environ []string
		want    string
	}{
		{"set by the caller", "fc-runner-aa", []string{"FC_SELF_CONTAINER=fc-runner-bb"}, "fc-runner-aa"},
		{"from the environment", "", []string{"PATH=/bin", "FC_SELF_CONTAINER=fc-runner-bb"}, "fc-runner-bb"},
		{"on the host", "", []string{"PATH=/bin"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := selfContainer(c.self, c.environ); got != c.want {
				t.Errorf("selfContainer = %q, want %q", got, c.want)
			}
		})
	}
}
