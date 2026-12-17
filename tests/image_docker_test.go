//go:build linux

package tests

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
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
// Doctor skips the boot here, so that nothing but the image itself could
// ask the network for anything. TestTheImageBootsTheInvoicesApp boots the
// same app from the image.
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

// runNetwork is a sandbox's run network, fc-<id>-run.
var runNetwork = regexp.MustCompile(`^(fc-[a-z0-9]+)-run$`)

// TestTheImageBootsTheInvoicesApp is task 35's acceptance test. It runs
// fcx doctor in the release image on a git repo of the invoices app, with
// the Docker socket and the repo mounted at its host path, as CI and
// container mode run it. fc-runner, beside fcx in that container, joins
// the run network it makes and boots, logs in and photographs the app.
// While it does, a probe in the app's own network namespace finds no open
// port on the runner's container. Afterwards no network or container
// labelled with the sandbox is left.
func TestTheImageBootsTheInvoicesApp(t *testing.T) {
	requireDocker(t)
	image := buildImage(t)
	pullBrowserImage(t)
	repo := invoicesGitRepo(t)

	name := "fc-imagetest-" + randomID(t)
	t.Cleanup(func() { removeIfThere(t, name) })
	args := []string{"run", "--rm", "--name", name, "--label", "dev.feature-complete.test=image",
		"-e", "FC_SELF_CONTAINER=" + name, "-e", "HOME=/tmp",
		"--user", strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid()), "--group-add", socketGroup(t),
		"-v", dockerSocket + ":" + dockerSocket,
		"--mount", "type=bind,source=" + repo + ",target=" + repo, "-w", repo}
	args = append(args, registryArgs()...)
	args = append(args, image, "doctor")

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	var out string
	var err error
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		out, err = dockerOut(ctx, args...)
	}()
	project, probe := probeTheRunner(ctx, t, image, name, finished)
	<-finished
	if err != nil {
		log, _ := os.ReadFile(filepath.Join(repo, ".fc", "doctor", "runner.log"))
		t.Fatalf("fcx doctor in the image: %v\n%s\nrunner.log:\n%s", err, out, log)
	}
	t.Logf("fcx doctor in the image:\n%s", out)
	for _, want := range []string{
		"host mode: /usr/local/bin/fc-runner", "pass  build", "pass  start", "pass  health",
		"pass  setup[0]", "pass  setup[1]", "pass  login              admin, member logged in",
		"pass  photo admin", "pass  photo member", "pass  outside calls      no outside calls during boot", "fcx doctor: 14 passed, 0 failed, 0 skipped",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("fcx doctor has no %q", want)
		}
	}
	for _, photo := range []string{"admin.png", "member.png"} {
		if _, err := os.Stat(filepath.Join(repo, ".fc", "doctor", "photos", photo)); err != nil {
			t.Errorf("no photo on the host: %v", err)
		}
	}

	if project == "" {
		t.Fatal("the runner's container never joined a run network")
	}
	t.Logf("the probe from the app container:\n%s", probe)
	if strings.Contains(probe, "open ") || !strings.Contains(probe, "control open") || !strings.Contains(probe, "still up") {
		t.Errorf("want no open port on the runner, the app's own port open and the run still up while it probed")
	}
	leftovers(t, project)
}

// leftovers fails the test if any container or network labelled with the
// sandbox's project is left.
func leftovers(t *testing.T, project string) {
	t.Helper()
	label := "label=dev.feature-complete.sandbox=" + project
	for _, list := range [][]string{{"ps", "-aq", "--filter", label}, {"network", "ls", "-q", "--filter", label}} {
		if out, err := dockerOut(t.Context(), list...); err != nil || strings.TrimSpace(out) != "" {
			t.Errorf("docker %s after the run: %v\n%s", strings.Join(list, " "), err, out)
		}
	}
}

// probeTheRunner waits for the container named runner to join a run
// network, then tries every TCP port on its address there from inside the
// app container's network namespace. It returns the sandbox's project and
// what the probe printed: "open <port>" for each open port, "control open"
// once the app's own port answered, and "still up" when the runner was
// still on the network after the scan, so the scan proved something. It
// gives up when finished closes.
func probeTheRunner(ctx context.Context, t *testing.T, image, runner string, finished <-chan struct{}) (string, string) {
	t.Helper()
	var project, network, ip, app string
	for project == "" || app == "" {
		select {
		case <-finished:
			return project, "the run ended before the probe could start"
		case <-time.After(250 * time.Millisecond):
		}
		if project == "" {
			nets, err := dockerOut(ctx, "inspect", "--format",
				`{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{$v.IPAddress}}{{"\n"}}{{end}}`, runner)
			if err != nil {
				continue
			}
			for line := range strings.Lines(nets) {
				f := strings.Fields(line)
				if len(f) == 2 && runNetwork.MatchString(f[0]) {
					network, ip = f[0], f[1]
					project = runNetwork.FindStringSubmatch(network)[1]
				}
			}
			continue
		}
		ids, err := dockerOut(ctx, "ps", "-q", "--filter", "label=com.docker.compose.project="+project,
			"--filter", "label=com.docker.compose.service=app", "--filter", "status=running")
		if err == nil && strings.TrimSpace(ids) != "" {
			app = strings.Fields(ids)[0]
		}
	}
	script := `for i in $(seq 1 240); do { : 3<>/dev/tcp/127.0.0.1/8080; } 2>/dev/null && { echo control open; break; }; sleep 0.25; done
for p in $(seq 1 65535); do { : 3<>/dev/tcp/` + ip + `/$p; } 2>/dev/null && echo open $p; done; echo scanned`
	out, err := dockerOut(ctx, "run", "--rm", "--label", "dev.feature-complete.test=image",
		"--network", "container:"+app, "--entrypoint", "bash", image, "-c", script)
	if err != nil {
		return project, fmt.Sprintf("the probe failed: %v\n%s", err, out)
	}
	if nets, err := dockerOut(ctx, "inspect", "--format", `{{json .NetworkSettings.Networks}}`, runner); err == nil && strings.Contains(nets, `"`+network+`"`) {
		out += "still up\n"
	}
	return project, out
}

// invoicesGitRepo is a git repo of the invoices app in a temp folder,
// with no change made to the process: no working folder, PATH or setting.
func invoicesGitRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	copyTree(t, filepath.Join(repoRootDir(t), "testdata", "apps", "invoices"), repo)
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "The invoices app")
	return repo
}

// registryArgs pass the test registry mirror and CA, for hosts where
// Docker Hub limits pulls or the network re-signs TLS, into a container.
func registryArgs() []string {
	var args []string
	if m := os.Getenv("FC_TEST_REGISTRY_MIRROR"); m != "" {
		args = append(args, "-e", "FC_REGISTRY_MIRRORS="+m)
	}
	if ca := os.Getenv("FC_TEST_REGISTRY_CA"); ca != "" {
		args = append(args, "-e", "FC_REGISTRY_CA="+ca, "--mount", "type=bind,source="+ca+",target="+ca+",readonly")
	}
	return args
}

// removeIfThere removes a container the test named, if it is still there.
func removeIfThere(t *testing.T, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
	defer cancel()
	if out, err := dockerOut(ctx, "rm", "-f", name); err != nil && !strings.Contains(out, "No such container") {
		t.Errorf("clean up: docker rm -f %s: %v\n%s", name, err, out)
	}
}
