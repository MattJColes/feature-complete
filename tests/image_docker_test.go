//go:build linux

package tests

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
)

// dockerSocket is where the image test finds the host's Docker.
const dockerSocket = "/var/run/docker.sock"

// TestTheImageRunsFcDoctorWithoutDownloading is task 24's acceptance test.
// It builds the release image from the repo's Dockerfile, as GoReleaser
// does for one platform, then runs fcx doctor --no-boot on the invoices app
// inside it, on an internal network whose only other member is a refusing
// proxy. Every HTTP and HTTPS request goes to that proxy, which logs it. The
// test passes when doctor passes and the proxy saw nothing, and it shows the
// proxy would have seen a download by starting a runner whose driver is
// missing.
//
// Doctor skips the boot because booting from the image needs fc-runner on
// the run network, which only the host can reach today (open question 10).
// TestDoctorPassesOnTheInvoicesApp boots the same app from the host.
func TestTheImageRunsFcDoctorWithoutDownloading(t *testing.T) {
	requireDocker(t)
	ctx := t.Context()
	image := buildImage(t)
	pullBrowserImage(t)

	id := randomID(t)
	network := "fc-imagetest-" + id
	proxy := network + "-proxy"
	mustDocker(t, "network", "create", "--internal", "--label", "dev.feature-complete.test=image", network)
	t.Cleanup(func() { cleanupDocker(t, "network", "rm", network) })
	mustDocker(t, "run", "-d", "--name", proxy, "--network", network, "--label", "dev.feature-complete.test=image",
		"--entrypoint", "fc-runner", image, "sandbox-proxy")
	t.Cleanup(func() { cleanupDocker(t, "rm", "-f", proxy) })
	proxyURL := "http://" + proxy + ":3128"
	run := func(args ...string) (string, error) {
		base := []string{"run", "--rm", "--network", network,
			"-e", "HTTPS_PROXY=" + proxyURL, "-e", "HTTP_PROXY=" + proxyURL,
			"-e", "https_proxy=" + proxyURL, "-e", "http_proxy=" + proxyURL}
		return dockerOut(ctx, append(base, args...)...)
	}

	invoices := filepath.Join(repoRootDir(t), "testdata", "apps", "invoices")
	out, err := run("-v", dockerSocket+":"+dockerSocket, "--group-add", socketGroup(t),
		"-v", invoices+":/repo:ro", image, "doctor", "--no-boot", "--output", "/tmp/doctor")
	if err != nil {
		t.Fatalf("fcx doctor in the image: %v\n%s", err, out)
	}
	for _, want := range []string{
		"pass  manifest", "pass  fc-runner", "pass  container runtime", "pass  ffmpeg", "pass  browser image",
		"fcx doctor: 5 passed, 0 failed, 1 skipped",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("fcx doctor has no %q:\n%s", want, out)
		}
	}
	if !regexp.MustCompile(`(?m)^skip  boot and login +--no-boot$`).MatchString(out) {
		t.Errorf("fcx doctor did not skip the boot for --no-boot:\n%s", out)
	}
	t.Logf("fcx doctor in the image:\n%s", out)

	out, err = run("--entrypoint", "fc-runner", image, "driver")
	if err != nil || !strings.Contains(out, "playwright driver: /opt/playwright-driver") {
		t.Fatalf("the runner's driver in the image: %v\n%s", err, out)
	}
	if log := proxyLog(t, proxy); strings.Contains(log, "refused") {
		t.Fatalf("the image asked the network for something:\n%s", log)
	}

	// The control: a runner whose driver is missing goes to npm, and the
	// proxy sees it.
	out, err = run("-e", "PLAYWRIGHT_DRIVER_PATH=/tmp/no-driver", "--entrypoint", "fc-runner", image, "driver")
	if err == nil {
		t.Fatalf("a runner with no driver succeeded:\n%s", out)
	}
	if log := proxyLog(t, proxy); !strings.Contains(log, "refused CONNECT registry.npmjs.org:443") {
		t.Errorf("the proxy did not see the control's download:\n%s", log)
	}
}

func requireDocker(t *testing.T) {
	t.Helper()
	err := exec.CommandContext(t.Context(), "docker", "version").Run()
	if err == nil {
		if _, err = os.Stat(dockerSocket); err == nil {
			return
		}
	}
	if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
		t.Fatalf("FC_REQUIRE_DOCKER=1 but Docker is not usable at %s: %v", dockerSocket, err)
	}
	t.Skipf("Docker is not usable at %s: %v", dockerSocket, err)
}

// buildImage builds both binaries for this machine's Linux architecture into
// GoReleaser's context layout and builds the image from the Dockerfile.
func buildImage(t *testing.T) string {
	t.Helper()
	root := repoRootDir(t)
	ctxDir := t.TempDir()
	platform := filepath.Join(ctxDir, "linux", runtime.GOARCH)
	for _, cmd := range []string{"fcx", "fc-runner"} {
		build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", filepath.Join(platform, cmd), "./cmd/"+cmd)
		build.Dir = root
		build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", cmd, err, out)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), raw, 0o600); err != nil { //nolint:gosec // a temp folder this test made
		t.Fatal(err)
	}
	image := "fc-imagetest:" + randomID(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	out, err := dockerOut(ctx, "build", "--platform", "linux/"+runtime.GOARCH,
		"--label", "dev.feature-complete.test=image", "-t", image, ctxDir)
	if err != nil {
		t.Fatalf("build the image: %v\n%s", err, out)
	}
	t.Cleanup(func() { cleanupDocker(t, "image", "rm", "-f", image) })
	return image
}

func pullBrowserImage(t *testing.T) {
	t.Helper()
	if _, err := dockerOut(t.Context(), "image", "inspect", buildinfo.BrowserImage); err == nil {
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	if out, err := dockerOut(ctx, "pull", buildinfo.BrowserImage); err != nil {
		t.Fatalf("pull the browser image: %v\n%s", err, out)
	}
}

// socketGroup is the Docker socket's group, so the image's non-root user
// can reach the daemon.
func socketGroup(t *testing.T) string {
	t.Helper()
	info, err := os.Stat(dockerSocket)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("no owner for %s", dockerSocket)
	}
	return strconv.FormatUint(uint64(st.Gid), 10)
}

func proxyLog(t *testing.T, name string) string {
	t.Helper()
	out, err := dockerOut(t.Context(), "logs", name)
	if err != nil {
		t.Fatalf("read the proxy's log: %v\n%s", err, out)
	}
	return out
}

func randomID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func dockerOut(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	return string(out), err //nolint:wrapcheck // the caller reports it with the output
}

func mustDocker(t *testing.T, args ...string) {
	t.Helper()
	if out, err := dockerOut(t.Context(), args...); err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// cleanupDocker runs in a cleanup, after the test's context is cancelled,
// and reports a failure rather than dropping it.
func cleanupDocker(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
	defer cancel()
	if out, err := dockerOut(ctx, args...); err != nil {
		t.Errorf("clean up: docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
