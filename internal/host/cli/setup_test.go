package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/tests/testimage"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// copyDir copies a fixture so a test can write into it.
func copyDir(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o750)
		}
		data, err := os.ReadFile(p) //nolint:gosec // a test fixture
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o600) //nolint:gosec // a copy of a fixture into the test temp dir
	})
	if err != nil {
		t.Fatal(err)
	}
	return to
}

func runFC(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestInitWritesADraftAndKeepsAnExistingManifest(t *testing.T) {
	dir := copyDir(t, filepath.Join(repoRoot(t), "testdata", "init", "rails"))
	t.Chdir(dir)
	code, stdout, stderr := runFC(t, "init")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "Wrote .feature-complete.yml") || !strings.Contains(stdout, "fcx doctor") {
		t.Errorf("stdout %q", stdout)
	}
	data, err := os.ReadFile(filepath.Join(dir, config.ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.ParseManifest(data); err != nil {
		t.Fatalf("the written draft does not validate: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, config.ManifestFile), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr = runFC(t, "init")
	if code != 3 || !strings.Contains(stderr, "--force") {
		t.Fatalf("second init: exit %d, stderr %q; want 3 naming --force", code, stderr)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, config.ManifestFile)); string(got) != "mine\n" {
		t.Fatalf("the manifest was overwritten: %q", got)
	}
	if code, _, stderr = runFC(t, "init", "--force"); code != 0 {
		t.Fatalf("init --force: exit %d, stderr %q", code, stderr)
	}
}

func TestInitReportsTheDockerfileItDrafts(t *testing.T) {
	dir := copyDir(t, filepath.Join(repoRoot(t), "testdata", "init", "go-nodocker"))
	t.Chdir(dir)
	code, stdout, stderr := runFC(t, "init")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "Wrote Dockerfile") || !strings.Contains(stdout, "Review it") {
		t.Errorf("stdout %q does not report the Dockerfile", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); err != nil {
		t.Error(err)
	}

	// A Dockerfile that is there is left alone and not reported.
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runFC(t, "init", "--force")
	if code != 0 || strings.Contains(stdout, "Dockerfile") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "Dockerfile")); string(got) != "FROM scratch\n" {
		t.Fatalf("the Dockerfile was changed: %q", got)
	}
}

func TestInitWithNothingToDetectExitsThree(t *testing.T) {
	t.Chdir(t.TempDir())
	code, _, stderr := runFC(t, "init")
	if code != 3 || !strings.Contains(stderr, "found no compose file") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

// requireTool skips a test that needs a tool unless the env var says the
// machine must have it.
func requireTool(t *testing.T, name, env string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		if os.Getenv(env) == "1" {
			t.Fatalf("%s=1 but %s is not on PATH", env, name)
		}
		t.Skipf("%s is not on PATH", name)
	}
}

// TestDoctorWithoutDockerSaysStartDocker is the spec scenario: the socket
// is unreachable, the runtime check fails with "start Docker", exit 2.
func TestDoctorWithoutDockerSaysStartDocker(t *testing.T) {
	requireTool(t, "docker", "FC_REQUIRE_DOCKER")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "no-docker.sock"))
	t.Setenv("DOCKER_CONTEXT", "")
	t.Chdir(filepath.Join(repoRoot(t), "testdata", "apps", "invoices"))
	out := t.TempDir()
	code, stdout, stderr := runFC(t, "doctor", "--output", out)
	if code != 2 {
		t.Fatalf("exit %d, want 2\nstdout:\n%s\nstderr: %s", code, stdout, stderr)
	}
	for _, want := range []string{"pass  manifest", "fail  container runtime", "      fix: start Docker", "skip  browser image"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout has no %q:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "1 check failed") && !strings.Contains(stderr, "checks failed") {
		t.Errorf("stderr %q", stderr)
	}
	log, err := os.ReadFile(filepath.Join(out, "doctor.log"))
	if err != nil {
		t.Fatal(err)
	}
	if string(log) != stdout {
		t.Errorf("doctor.log differs from what was printed:\n%s", log)
	}
}

// readyMachine makes this machine ready for every doctor check: Docker,
// ffmpeg, the browser image and a static fc-runner on PATH. It fails or
// skips the test, by FC_REQUIRE_DOCKER and FC_REQUIRE_FFMPEG, when it cannot.
func readyMachine(t *testing.T) {
	t.Helper()
	requireTool(t, "docker", "FC_REQUIRE_DOCKER")
	requireTool(t, "ffmpeg", "FC_REQUIRE_FFMPEG")
	if err := exec.CommandContext(t.Context(), "docker", "version").Run(); err != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatalf("FC_REQUIRE_DOCKER=1 but Docker does not answer: %v", err)
		}
		t.Skip("Docker does not answer")
	}
	if err := exec.CommandContext(t.Context(), "docker", "image", "inspect", buildinfo.BrowserImage).Run(); err != nil {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "docker", "pull", buildinfo.BrowserImage).CombinedOutput(); err != nil {
			t.Fatalf("pull the browser image: %v\n%s", err, out)
		}
	}
	bin := t.TempDir()
	build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(bin, "fc-runner"), "./cmd/fc-runner")
	build.Dir = repoRoot(t)
	// The sandbox mounts fc-runner as its helper, which must be static.
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fc-runner: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	t.Setenv("FC_REGISTRY_MIRRORS", os.Getenv("FC_TEST_REGISTRY_MIRROR"))
	t.Setenv("FC_REGISTRY_CA", os.Getenv("FC_TEST_REGISTRY_CA"))
}

// TestDoctorPassesOnTheInvoicesApp runs every check on a machine that has
// Docker, ffmpeg, the browser image and fc-runner.
func TestDoctorPassesOnTheInvoicesApp(t *testing.T) {
	readyMachine(t)
	// Use the platform default: the native Mac binary cannot serve as a Linux helper.
	t.Setenv("FC_RUNNER", "")
	if runtime.GOOS == "darwin" {
		t.Setenv("FC_RUNNER_IMAGE", testimage.Build(t, repoRoot(t)))
	}
	t.Chdir(filepath.Join(repoRoot(t), "testdata", "apps", "invoices"))
	out := t.TempDir()
	code, stdout, stderr := runFC(t, "doctor", "--output", out)
	if code != 0 {
		log, _ := os.ReadFile(filepath.Join(out, "runner.log"))
		t.Fatalf("exit %d\nstdout:\n%s\nstderr: %s\nrunner.log:\n%s", code, stdout, stderr, log)
	}
	for _, want := range []string{
		"pass  manifest", "pass  fc-runner", "pass  container runtime", "pass  ffmpeg", "pass  browser image",
		"pass  build", "pass  start", "pass  health", "pass  setup[0]", "pass  setup[1]",
		"pass  login              admin, member logged in", "pass  photo admin", "pass  photo member",
		"pass  outside calls      no outside calls during boot",
		"fcx doctor: 14 passed, 0 failed, 0 skipped",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout has no %q:\n%s", want, stdout)
		}
	}
	for _, photo := range []string{"admin.png", "member.png"} {
		raw, err := os.ReadFile(filepath.Join(out, "photos", photo))
		if err != nil || !bytes.HasPrefix(raw, []byte("\x89PNG")) {
			t.Errorf("photos/%s is not a PNG: %v", photo, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "run", "head")); !os.IsNotExist(err) {
		t.Errorf("the head copy is still in the output folder: %v", err)
	}
	t.Logf("fcx doctor on the invoices app:\n%s", stdout)
}

// noBootLine is how fcx doctor --no-boot reports the boot it skipped.
var noBootLine = regexp.MustCompile(`(?m)^skip  boot and login +--no-boot$`)

// TestDoctorNoBootChecksTheToolsWithoutARepo is fcx doctor --no-boot on a
// ready machine, in a folder that is not a git repo: the tool checks pass,
// the boot is skipped and named, nothing is booted and fcx exits 0.
func TestDoctorNoBootChecksTheToolsWithoutARepo(t *testing.T) {
	readyMachine(t)
	t.Setenv("FC_RUNNER", "")
	t.Setenv("FC_RUNNER_IMAGE", "")
	t.Chdir(copyDir(t, filepath.Join(repoRoot(t), "testdata", "apps", "invoices")))
	out := t.TempDir()
	code, stdout, stderr := runFC(t, "doctor", "--no-boot", "--output", out)
	if code != 0 {
		t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr: %s", code, stdout, stderr)
	}
	for _, want := range []string{
		"pass  manifest", "host mode:", "pass  container runtime", "pass  ffmpeg", "pass  browser image",
		"fcx doctor: 5 passed, 0 failed, 1 skipped",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout has no %q:\n%s", want, stdout)
		}
	}
	if !noBootLine.MatchString(stdout) {
		t.Errorf("stdout does not skip the boot for --no-boot:\n%s", stdout)
	}
	for _, f := range []string{"run", "runner.log"} {
		if _, err := os.Stat(filepath.Join(out, f)); !os.IsNotExist(err) {
			t.Errorf("--no-boot started fc-runner: %s is in the output folder (%v)", f, err)
		}
	}
}

// TestDoctorNoBootStillFailsAFailedCheck: skipping the boot does not hide a
// tool check that failed.
func TestDoctorNoBootStillFailsAFailedCheck(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "no-docker.sock"))
	t.Setenv("DOCKER_CONTEXT", "")
	t.Chdir(copyDir(t, filepath.Join(repoRoot(t), "testdata", "apps", "invoices")))
	code, stdout, stderr := runFC(t, "doctor", "--no-boot", "--output", t.TempDir())
	if code != 2 {
		t.Fatalf("exit %d, want 2\nstdout:\n%s\nstderr: %s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "fail  container runtime") || !noBootLine.MatchString(stdout) {
		t.Errorf("stdout:\n%s", stdout)
	}
}
