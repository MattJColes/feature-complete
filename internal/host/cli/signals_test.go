//go:build unix

package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// TestMain runs fc-runner on the host, as on Linux, even when the tests
// run on a Mac, where container mode is the default; a test of container
// mode sets FC_RUNNER itself. It is also the child half of
// TestASecondInterruptQuitsAtOnce: it interrupts itself, waits for the
// context, then interrupts itself again and should die.
func TestMain(m *testing.M) {
	if os.Getenv("FC_RUNNER") == "" {
		_ = os.Setenv("FC_RUNNER", "host")
	}
	if os.Getenv("FC_TEST_SIGNAL_CHILD") == "1" {
		ctx, stop := SignalContext(context.Background())
		defer stop()
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		time.Sleep(10 * time.Second)
		os.Exit(0) // the second interrupt was swallowed
	}
	os.Exit(m.Run())
}

// While fc-runner removes its sandbox fcx waits for it, for minutes at
// worst. The first interrupt starts that; a second must quit at once.
func TestASecondInterruptQuitsAtOnce(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), "FC_TEST_SIGNAL_CHILD=1")
	started := time.Now()
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("child ended with %v, want death by the second interrupt", err)
	}
	ws, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGINT { //nolint:misspell // the standard library's name
		t.Errorf("child ended %v, want killed by SIGINT", err)
	}
	if took := time.Since(started); took > 8*time.Second {
		t.Errorf("child took %s to die", took)
	}
}
