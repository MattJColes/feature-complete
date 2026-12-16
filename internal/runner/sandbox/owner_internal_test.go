package sandbox

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func requireProc(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("a sandbox's owner is read from /proc, which only Linux has")
	}
}

// TestAnOwnerIsGoneOnceItsProcessExits checks the owner label of a running
// process reads as alive, and as gone once the process has exited.
func TestAnOwnerIsGoneOnceItsProcessExits(t *testing.T) {
	requireProc(t)
	cmd := exec.CommandContext(t.Context(), "sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	owner, err := ownerOf(cmd.Process.Pid)
	if err != nil {
		t.Fatalf("ownerOf: %v", err)
	}
	if ownerGone(owner) {
		t.Errorf("owner %s reads as gone while its process runs", owner)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if !ownerGone(owner) {
		t.Errorf("owner %s reads as alive after its process exited", owner)
	}
}

// TestOwnerGoneOnlyWhenItCanTell checks every case the reaper must leave to
// age alone: an owner on another machine, in another PID namespace, or one
// it cannot read. A PID reused by a newer process is gone.
func TestOwnerGoneOnlyWhenItCanTell(t *testing.T) {
	requireProc(t)
	self, err := ownerOf(os.Getpid())
	if err != nil {
		t.Fatalf("ownerOf: %v", err)
	}
	f := strings.Split(self, "/")
	if len(f) != 4 {
		t.Fatalf("owner %q has %d fields, want 4", self, len(f))
	}
	start, _ := strconv.ParseUint(f[3], 10, 64)
	for _, c := range []struct {
		name, owner string
		gone        bool
	}{
		{"this process", self, false},
		{"its PID reused by a newer process", strings.Join([]string{f[0], f[1], f[2], strconv.FormatUint(start+1, 10)}, "/"), true},
		{"another machine or boot", strings.Join([]string{"00000000-0000-0000-0000-000000000000", f[1], f[2], f[3]}, "/"), false},
		{"another PID namespace", strings.Join([]string{f[0], "1", f[2], f[3]}, "/"), false},
		{"no owner label", "", false},
		{"a label it cannot read", "not/an/owner", false},
		{"a PID that is not a number", strings.Join([]string{f[0], f[1], "x", f[3]}, "/"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ownerGone(c.owner); got != c.gone {
				t.Errorf("ownerGone(%q) = %v, want %v", c.owner, got, c.gone)
			}
		})
	}
}
