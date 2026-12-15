package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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

// TestDriveSaysWhereTheBrowserWaits pins the honest refusal: the headed
// browser has nowhere agreed to run until open question 25 is closed.
func TestDriveSaysWhereTheBrowserWaits(t *testing.T) {
	root := driveRepo(t)
	for _, args := range [][]string{{"drive"}, {"drive", "--role", "clerk"}} {
		out := fcx(t, args...)
		if out.code != 3 {
			t.Fatalf("%v: exit %d, want 3\nstderr:\n%s", args, out.code, out.stderr)
		}
		for _, want := range []string{"cannot hand you a browser yet", "open question 25", "0012"} {
			if !strings.Contains(out.stderr, want) {
				t.Errorf("%v: stderr lacks %q:\n%s", args, want, out.stderr)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".fc", "runs")); err == nil {
		t.Error("fcx drive made a run folder")
	}
}
