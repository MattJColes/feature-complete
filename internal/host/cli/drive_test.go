package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDisplayProblem(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	for _, tc := range []struct {
		name, goos string
		vars       map[string]string
		refused    bool
	}{
		{"linux with no display", "linux", nil, true},
		{"linux with blank variables", "linux", map[string]string{"DISPLAY": " ", "WAYLAND_DISPLAY": ""}, true},
		{"linux with X", "linux", map[string]string{"DISPLAY": ":0"}, false},
		{"linux with Wayland", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, false},
		{"freebsd with no display", "freebsd", nil, true},
		{"macOS always has one", "darwin", nil, false},
		{"Windows always has one", "windows", nil, false},
		{"CI has none to hand over", "darwin", map[string]string{"CI": "true"}, true},
		{"CI false is not CI", "linux", map[string]string{"CI": "false", "DISPLAY": ":0"}, false},
		{"CI 0 is not CI", "linux", map[string]string{"CI": "0", "DISPLAY": ":0"}, false},
		{"CI in any case is CI", "linux", map[string]string{"CI": "True", "DISPLAY": ":0"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := displayProblem(tc.goos, env(tc.vars))
			if (got != "") != tc.refused {
				t.Fatalf("displayProblem = %q, want refused %v", got, tc.refused)
			}
		})
	}
}

const driveManifest = manifestYAML + `auth:
  login: ui
  users:
    - role: admin
      email: admin@example.test
      password_env: FC_ADMIN_PASSWORD
    - role: clerk
      email: clerk@example.test
      password_env: FC_CLERK_PASSWORD
`

// driveRepo makes a repo with test users and gives fcx a display.
func driveRepo(t *testing.T) string {
	t.Helper()
	root := repo(t, driveManifest, "fake: verified", "drive me")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("CI", "")
	return root
}

func TestDriveRefusesWithoutADisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux and BSD hosts can lack a display")
	}
	root := driveRepo(t)
	t.Setenv("DISPLAY", "")
	out := fcx(t, "drive")
	if out.code != 3 || !strings.Contains(out.stderr, "needs a display") {
		t.Fatalf("exit %d, want 3 naming the display\nstderr:\n%s", out.code, out.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".fc")); err == nil {
		t.Error("fcx drive wrote .fc before it knew it could open a browser")
	}
}

func TestDriveChecksTheRoleAgainstTheBaseManifest(t *testing.T) {
	driveRepo(t)
	out := fcx(t, "drive", "--role", "auditor")
	if out.code != 3 {
		t.Fatalf("exit %d, want 3\nstderr:\n%s", out.code, out.stderr)
	}
	for _, want := range []string{`no test user has role "auditor"`, "admin, clerk"} {
		if !strings.Contains(out.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, out.stderr)
		}
	}
}

func TestDriveRoleNeedsTestUsers(t *testing.T) {
	repo(t, manifestYAML, "fake: verified", "drive me")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("CI", "")
	out := fcx(t, "drive", "--role", "admin")
	if out.code != 3 || !strings.Contains(out.stderr, "names no test users") {
		t.Fatalf("exit %d, want 3 naming the missing users\nstderr:\n%s", out.code, out.stderr)
	}
}

func TestDriveWithNoManifestIsNotRunnable(t *testing.T) {
	repo(t, "", "fake: verified", "drive me")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("CI", "")
	out := fcx(t, "drive")
	if out.code != 2 {
		t.Fatalf("exit %d, want 2\nstderr:\n%s", out.code, out.stderr)
	}
}

func TestDriveRelaysOneLocalViewerAndCloses(t *testing.T) {
	driveRepo(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("FC_RUNNER", "host")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan error, 1)
	go func() { done <- drive(ctx, "", "clerk", runtime.GOOS, os.Getenv, w); _ = w.Close() }()
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var addr string
	if _, err := fmt.Sscanf(line, "VNC %s", &addr); err != nil || !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("viewer address %q", line)
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || line != "RFB 003.008\n" {
		t.Fatalf("VNC greeting %q: %v", line, err)
	}
	if _, err := io.WriteString(conn, "RFB 003.008\n"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if dirs, err := filepath.Glob(filepath.Join(tmp, "fc-drive-*")); err != nil || len(dirs) != 0 {
		t.Errorf("drive workspaces left: %v, %v", dirs, err)
	}
	if second, err := dialer.DialContext(ctx, "tcp", addr); err == nil {
		_ = second.Close()
		t.Fatal("listener survived disconnect")
	}
}

func TestViewerStopsWaitingOnCancellationOrDeadline(t *testing.T) {
	for _, cancelled := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		if cancelled {
			cancel()
		}
		v := viewer{ctx: ctx, out: io.Discard, wait: time.Millisecond}
		if cancelled {
			v.wait = time.Second
		}
		err := v.accept()
		cancel()
		if err == nil {
			v.close()
			t.Fatal("accepted without a viewer")
		}
		if cancelled && !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation: %v", err)
		}
		if !cancelled && !os.IsTimeout(err) && !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("expected accept timeout: %v", err)
		}
	}
}

func TestDriveRefusesAnEmptyStream(t *testing.T) {
	driveRepo(t)
	t.Setenv("FC_RUNNER", "host")
	err := drive(t.Context(), "", "admin", runtime.GOOS, os.Getenv, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "browser closed before") {
		t.Fatalf("empty stream: %v", err)
	}
}
