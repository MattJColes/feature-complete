package launch

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// TestContainerEnvironDropsWhatOnlyMeansSomethingOnTheHost: the host's
// PATH, HOME, temp folder, Docker endpoint and driver paths name places in
// the host's filesystem, and credential files are never mounted, so none
// of them goes into the runner's container. A proxy on the host's loopback
// is reached through host.docker.internal.
func TestContainerEnvironDropsWhatOnlyMeansSomethingOnTheHost(t *testing.T) {
	got := containerEnviron([]string{
		"PATH=/opt/homebrew/bin:/usr/bin",
		"HOME=/Users/dev",
		"TMPDIR=/var/folders/xy/T/",
		"LANG=en_AU.UTF-8",
		"DOCKER_HOST=unix:///Users/dev/.docker/run/docker.sock",
		"DOCKER_CONTEXT=desktop-linux",
		"XDG_RUNTIME_DIR=/run/user/501",
		"PLAYWRIGHT_DRIVER_PATH=/Users/dev/Library/Caches/ms-playwright-go",
		"SSL_CERT_DIR=/etc/ssl/certs",
		"SSL_CERT_FILE=/Users/dev/corp-ca.pem",
		"FC_REGISTRY_CA=/Users/dev/corp-ca.pem",
		"FC_REGISTRY_MIRRORS=mirror.gcr.io",
		"FC_SELF_CONTAINER=someone-else",
		"HTTPS_PROXY=http://user:pw@127.0.0.1:3128",
		"http_proxy=http://localhost:3128/",
		"NO_PROXY=localhost,.corp",
		"https_proxy=http://proxy.corp:8080",
		"ANTHROPIC_API_KEY=sk-ant-model",
		"GOOGLE_APPLICATION_CREDENTIALS=/Users/dev/key.json",
		"CLOUDSDK_CONFIG=/Users/dev/.config/gcloud",
		"GOOGLE_CLOUD_PROJECT=acme",
		"AZURE_CLIENT_CERTIFICATE_PATH=/Users/dev/az.pem",
		"AZURE_FEDERATED_TOKEN_FILE=/var/run/token",
		"AZURE_CONFIG_DIR=/Users/dev/.azure",
		"AZURE_CLIENT_ID=abc",
	})
	want := []string{
		"LANG=en_AU.UTF-8",
		"SSL_CERT_FILE=/Users/dev/corp-ca.pem",
		"FC_REGISTRY_CA=/Users/dev/corp-ca.pem",
		"FC_REGISTRY_MIRRORS=mirror.gcr.io",
		"HTTPS_PROXY=http://user:pw@host.docker.internal:3128",
		"http_proxy=http://host.docker.internal:3128/",
		"NO_PROXY=localhost,.corp",
		"https_proxy=http://proxy.corp:8080",
		"ANTHROPIC_API_KEY=sk-ant-model",
		"GOOGLE_CLOUD_PROJECT=acme",
		"AZURE_CLIENT_ID=abc",
	}
	if !slices.Equal(got, want) {
		t.Errorf("containerEnviron =\n%v\nwant\n%v", got, want)
	}
}

// TestDaemonSocket is the socket to mount into the runner's container, as
// the daemon sees it: on Linux the daemon shares the host's filesystem, so
// the context's own socket; on a Mac the daemon runs in a VM, which Docker
// Desktop, OrbStack and Colima all serve at /var/run/docker.sock.
func TestDaemonSocket(t *testing.T) {
	for _, c := range []struct {
		name, goos, host, want, err string
	}{
		{"Linux", "linux", "unix:///var/run/docker.sock", "/var/run/docker.sock", ""},
		{"rootless Linux", "linux", "unix:///run/user/1000/docker.sock", "/run/user/1000/docker.sock", ""},
		{"Docker Desktop", "darwin", "unix:///Users/dev/.docker/run/docker.sock", "/var/run/docker.sock", ""},
		{"OrbStack", "darwin", "unix:///Users/dev/.orbstack/run/docker.sock", "/var/run/docker.sock", ""},
		{"Colima", "darwin", "unix:///Users/dev/.colima/default/docker.sock", "/var/run/docker.sock", ""},
		{"a daemon over TCP", "linux", "tcp://10.0.0.5:2376", "", "local socket"},
		{"a daemon over SSH", "darwin", "ssh://dev@build", "", "local socket"},
		{"no endpoint", "linux", "", "", "local socket"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := daemonSocket(c.goos, c.host)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("daemonSocket = %q, %v, want an error naming %q", got, err, c.err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("daemonSocket = %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// TestIdentity is who the runner is in its container. On Linux it is the
// host user, so the files it writes in the run folder are theirs, with the
// socket's group and no capabilities. On a Mac the VM's file sharing makes
// every file the user's whoever writes it, and root is what can reach the
// VM's socket.
func TestIdentity(t *testing.T) {
	linux := identity("linux", 1000, 1000, "998")
	want := []string{"--user", "1000:1000", "--group-add", "998", "--cap-drop", "ALL"}
	if !slices.Equal(linux, want) {
		t.Errorf("identity on Linux = %v, want %v", linux, want)
	}
	if mac := identity("darwin", 501, 20, ""); !slices.Equal(mac, []string{"--user", "0:0"}) {
		t.Errorf("identity on a Mac = %v", mac)
	}
}

// TestRunArgs is the whole docker run: one named container that removes
// itself, holding the socket, the run folder and any CA file at their own
// paths, the environment passed by name only, so no value is on the
// command line, and fc-runner as the entrypoint. It publishes no port.
func TestRunArgs(t *testing.T) {
	c := container{
		Name:     "fc-runner-0a1b2c3d4e5f",
		Image:    "ghcr.io/mattjcoles/feature-complete:0.3.0",
		Socket:   "/var/run/docker.sock",
		Identity: []string{"--user", "0:0"},
		Dir:      "/Users/dev/app/.fc/runs/abc",
		Mounts:   []mount{{Path: "/Users/dev/app/.fc/runs/abc"}, {Path: "/Users/dev/corp,ca.pem", ReadOnly: true}},
		Env:      []string{"ANTHROPIC_API_KEY=sk-ant-model", "LANG=C"},
		Args:     []string{"run", "--request", "/Users/dev/app/.fc/runs/abc/run-request.json"},
	}
	want := []string{
		"run", "-i", "--rm", "--init", "--name", "fc-runner-0a1b2c3d4e5f",
		"--label", "dev.feature-complete.runner=fc-runner-0a1b2c3d4e5f",
		"--add-host", "host.docker.internal:host-gateway",
		"--security-opt", "no-new-privileges:true",
		"--user", "0:0",
		"--mount", "type=bind,source=/var/run/docker.sock,target=/var/run/docker.sock",
		"--mount", "type=bind,source=/Users/dev/app/.fc/runs/abc,target=/Users/dev/app/.fc/runs/abc",
		"--mount", `type=bind,"source=/Users/dev/corp,ca.pem","target=/Users/dev/corp,ca.pem",readonly`,
		"-w", "/Users/dev/app/.fc/runs/abc",
		"-e", "FC_SELF_CONTAINER=fc-runner-0a1b2c3d4e5f", "-e", "HOME=/tmp",
		"-e", "ANTHROPIC_API_KEY", "-e", "LANG",
		"--entrypoint", "fc-runner",
		"ghcr.io/mattjcoles/feature-complete:0.3.0",
		"run", "--request", "/Users/dev/app/.fc/runs/abc/run-request.json",
	}
	if got := c.runArgs(); !slices.Equal(got, want) {
		t.Errorf("runArgs =\n%q\nwant\n%q", got, want)
	}
	for _, a := range c.runArgs() {
		if strings.Contains(a, "sk-ant-model") || a == "-p" || a == "--publish" {
			t.Errorf("runArgs holds %q", a)
		}
	}
}

// TestWithAWSKeys: in container mode, a bedrock run gets the keys fcx
// resolved on the host in place of the whole AWS chain, since a profile or
// SSO cache is a file the container does not have.
func TestWithAWSKeys(t *testing.T) {
	got := withAWSKeys([]string{"LANG=C", "AWS_PROFILE=dev", "AWS_CONFIG_FILE=/Users/dev/.aws/config", "AWS_REGION=us-west-2"},
		AWSKeys{AccessKeyID: "ASIAEXAMPLE", SecretAccessKey: "secret", SessionToken: "token", Region: "us-east-1"})
	want := []string{"LANG=C", "AWS_ACCESS_KEY_ID=ASIAEXAMPLE", "AWS_SECRET_ACCESS_KEY=secret",
		"AWS_SESSION_TOKEN=token", "AWS_REGION=us-east-1"}
	if !slices.Equal(got, want) {
		t.Errorf("withAWSKeys = %v, want %v", got, want)
	}
	got = withAWSKeys(nil, AWSKeys{AccessKeyID: "AKIA", SecretAccessKey: "s"})
	if !slices.Equal(got, []string{"AWS_ACCESS_KEY_ID=AKIA", "AWS_SECRET_ACCESS_KEY=s"}) {
		t.Errorf("long-lived keys with no region = %v", got)
	}
}

// TestHostAWSResolvesAProfile reads a named profile from the shared files,
// as an `aws sso login` or `aws configure` leaves them, into plain keys.
func TestHostAWSResolvesAProfile(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config")
	creds := filepath.Join(dir, "credentials")
	if err := os.WriteFile(config, []byte("[profile dev]\nregion = ap-southeast-2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(creds, []byte("[dev]\naws_access_key_id = AKIAPROFILE\naws_secret_access_key = profile-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"AWS_CONFIG_FILE": config, "AWS_SHARED_CREDENTIALS_FILE": creds, "AWS_PROFILE": "dev",
		"AWS_ACCESS_KEY_ID": "", "AWS_SECRET_ACCESS_KEY": "", "AWS_SESSION_TOKEN": "",
		"AWS_REGION": "", "AWS_DEFAULT_REGION": "", "AWS_EC2_METADATA_DISABLED": "true",
	} {
		t.Setenv(k, v)
	}
	keys, err := HostAWS(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if keys.AccessKeyID != "AKIAPROFILE" || keys.SecretAccessKey != "profile-secret" || keys.Region != "ap-southeast-2" {
		t.Errorf("HostAWS = %+v", keys)
	}
}

// fakeDocker builds testdata/fakedocker into its own folder with cfg as
// its config, and returns the binary.
func fakeDocker(t *testing.T, cfg map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "docker")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./testdata/fakedocker")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the fake docker: %v\n%s", err, out)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return bin
}

// dockerCalls is each call the fake docker took, in order.
func dockerCalls(t *testing.T, bin string) [][]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(bin), "calls"))
	if err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	for line := range strings.Lines(string(raw)) {
		var c []string
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, c)
	}
	return calls
}

func callStarting(calls [][]string, prefix ...string) []string {
	for _, c := range calls {
		if len(c) >= len(prefix) && slices.Equal(c[:len(prefix)], prefix) {
			return c
		}
	}
	return nil
}

// containerEnv is a host environment in container mode with a socket the
// identity check can stat.
func containerEnv(t *testing.T) []string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "docker.sock")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env := slices.DeleteFunc(environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "DOCKER_HOST=") || strings.HasPrefix(kv, ModeEnv+"=")
	})
	return append(env, "DOCKER_HOST=unix://"+sock, ModeEnv+"=container", ImageEnv+"=fc-test:dev")
}

// TestContainerModeRunsTheRunnerInTheImage is a whole run in container
// mode against a fake docker: fcx checks Docker and the image, starts the
// runner in a container with the allowlisted environment, and reads its
// events and result exactly as it does from a runner on the host.
func TestContainerModeRunsTheRunnerInTheImage(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t)})
	var events int
	out, err := Launch(t.Context(), req, Options{
		Docker: docker, Environ: containerEnv(t),
		OnEvent: func(contract.Event) { events++ },
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if out.Synthesised || out.Result.RunKey != req.RunKey || events == 0 {
		t.Errorf("outcome %+v after %d events", out, events)
	}
	got := seen(t, dir)
	want := []string{"ANTHROPIC_API_KEY", "FC_REGISTRY_CA", "FC_REGISTRY_MIRRORS", "FC_REQUIRE_GVISOR", "FC_SELF_CONTAINER", "HOME"}
	if !slices.Equal(got, want) {
		t.Errorf("the runner in the container saw %v, want %v", got, want)
	}
	calls := dockerCalls(t, docker)
	run := callStarting(calls, "run")
	if run == nil {
		t.Fatalf("no docker run; calls %q", calls)
	}
	line := strings.Join(run, " ")
	for _, w := range []string{
		"--entrypoint fc-runner fc-test:dev run --request " + filepath.Join(dir, RequestFile),
		"type=bind,source=" + dir + ",target=" + dir,
		"-w " + dir,
	} {
		if !strings.Contains(line, w) {
			t.Errorf("docker run has no %q:\n%s", w, line)
		}
	}
	for _, secret := range []string{"sk-ant-model", "ghp_forge", "glpat-forge", "store-secret"} {
		if strings.Contains(line, secret) {
			t.Errorf("docker run's arguments hold %q", secret)
		}
	}
	if callStarting(calls, "version") == nil || callStarting(calls, "image", "inspect") == nil {
		t.Errorf("fcx did not check Docker and the image first; calls %q", calls)
	}
}

// TestContainerModeStopsTheContainerWhenCancelled: Ctrl-C stops the
// runner's container with docker stop and its grace period, so the runner
// removes its sandbox before it exits.
func TestContainerModeStopsTheContainerWhenCancelled(t *testing.T) {
	req, dir := setup(t, "wait-then-clean-up", "anthropic")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t)})
	_, err := Launch(cancelOnceStarted(t, dir), req, Options{Docker: docker, Environ: containerEnv(t)})
	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("err = %v, want ErrInterrupted", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Errorf("the runner was stopped without the chance to clean up: %v", err)
	}
	calls := dockerCalls(t, docker)
	stop := callStarting(calls, "stop")
	name := callStarting(calls, "run")
	if stop == nil || name == nil {
		t.Fatalf("calls %q, want a run and a stop", calls)
	}
	if want := []string{"stop", "--time", "120", name[slices.Index(name, "--name")+1]}; !slices.Equal(stop, want) {
		t.Errorf("stop = %q, want %q", stop, want)
	}
}

// TestContainerModeToolsRunInTheImageToo: fcx doctor's boot and fcx map
// init are tools; they run in the container with the base environment and
// the extra folders they write in.
func TestContainerModeToolsRunInTheImageToo(t *testing.T) {
	req, dir := setup(t, "", "anthropic")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t)})
	output := t.TempDir()
	var stdout strings.Builder
	err := Tool(t.Context(), req, ToolOptions{
		Docker: docker, Environ: containerEnv(t), Args: []string{"doctor", "--output", output},
		Mounts: []string{output}, Stdout: &stdout,
	})
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}
	if !strings.Contains(stdout.String(), "tool ok") {
		t.Errorf("stdout = %q", stdout.String())
	}
	line := strings.Join(callStarting(dockerCalls(t, docker), "run"), " ")
	for _, w := range []string{"source=" + dir + ",", "source=" + output + ",", "fc-test:dev doctor --output " + output} {
		if !strings.Contains(line, w) {
			t.Errorf("docker run has no %q:\n%s", w, line)
		}
	}
	if strings.Contains(line, "ANTHROPIC_API_KEY") {
		t.Errorf("a tool got a model key:\n%s", line)
	}
}

// TestContainerModeSaysWhatIsWrongWithDocker: a daemon that is not running
// or an image that cannot be pulled ends the run not_runnable, naming the
// image and the fix, and never starts a container.
func TestContainerModeSaysWhatIsWrongWithDocker(t *testing.T) {
	for _, c := range []struct {
		name string
		cfg  map[string]any
		want []string
	}{
		{"Docker is not running", map[string]any{"down": true}, []string{"Docker is not running", "start Docker Desktop, OrbStack or Colima"}},
		{"the pull fails", map[string]any{"no_image": true, "pull_fails": true}, []string{"pull fc-runner's image fc-test:dev", "denied", "FC_RUNNER_IMAGE"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			req, _ := setup(t, "ok", "anthropic")
			docker := fakeDocker(t, c.cfg)
			out, err := Launch(t.Context(), req, Options{Docker: docker, Environ: containerEnv(t)})
			if err != nil {
				t.Fatalf("Launch: %v", err)
			}
			if !out.Synthesised || out.Result.Reason != "sandbox_unavailable" {
				t.Fatalf("outcome %+v, want a synthesised sandbox_unavailable", out)
			}
			for _, w := range c.want {
				if !strings.Contains(out.Detail, w) {
					t.Errorf("detail %q does not name %q", out.Detail, w)
				}
			}
			if callStarting(dockerCalls(t, docker), "run") != nil {
				t.Error("a container was started anyway")
			}
		})
	}
}

// TestContainerModePullsAMissingImage: an image not on the machine yet is
// pulled before the run starts.
func TestContainerModePullsAMissingImage(t *testing.T) {
	req, _ := setup(t, "ok", "anthropic")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t), "no_image": true})
	if _, err := Launch(t.Context(), req, Options{Docker: docker, Environ: containerEnv(t)}); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	calls := dockerCalls(t, docker)
	if pull := callStarting(calls, "pull"); !slices.Equal(pull, []string{"pull", "fc-test:dev"}) {
		t.Errorf("pull = %q; calls %q", pull, calls)
	}
}

// TestContainerModeGivesBedrockTheHostsKeys: a bedrock run in container
// mode gets the keys fcx resolved on the host and none of the chain's
// files or profile names.
func TestContainerModeGivesBedrockTheHostsKeys(t *testing.T) {
	req, dir := setup(t, "ok", "bedrock")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t)})
	env := append(containerEnv(t), "AWS_PROFILE=dev", "AWS_CONFIG_FILE=/Users/dev/.aws/config")
	_, err := Launch(t.Context(), req, Options{
		Docker: docker, Environ: env,
		AWSCredentials: func(context.Context) (AWSKeys, error) {
			return AWSKeys{AccessKeyID: "ASIAHOST", SecretAccessKey: "host-secret", SessionToken: "host-token", Region: "us-east-1"}, nil
		},
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "env.json"))
	if err != nil {
		t.Fatal(err)
	}
	var seenEnv []string
	if err := json.Unmarshal(raw, &seenEnv); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"AWS_ACCESS_KEY_ID=ASIAHOST", "AWS_SECRET_ACCESS_KEY=host-secret", "AWS_SESSION_TOKEN=host-token", "AWS_REGION=us-east-1"} {
		if !slices.Contains(seenEnv, w) {
			t.Errorf("the runner did not get %s; it saw %v", w, seenEnv)
		}
	}
	for _, kv := range seenEnv {
		if strings.HasPrefix(kv, "AWS_PROFILE=") || strings.HasPrefix(kv, "AWS_CONFIG_FILE=") {
			t.Errorf("the runner got %s", kv)
		}
	}
}

// TestContainerModeSurfacesAnAWSFailure: keys fcx cannot resolve are an
// error naming the cause, not a runner left to fail without them.
func TestContainerModeSurfacesAnAWSFailure(t *testing.T) {
	req, _ := setup(t, "ok", "bedrock")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t)})
	_, err := Launch(t.Context(), req, Options{
		Docker: docker, Environ: containerEnv(t),
		AWSCredentials: func(context.Context) (AWSKeys, error) { return AWSKeys{}, errors.New("the SSO session has expired") },
	})
	if err == nil || !strings.Contains(err.Error(), "the SSO session has expired") {
		t.Fatalf("err = %v, want the AWS failure", err)
	}
}

// TestHostModePassesOnTheContainerItRunsIn: fcx itself may run in the
// release image, as CI runs it, and start fc-runner beside it there. The
// runner then joins the container fcx names to each run network.
func TestHostModePassesOnTheContainerItRunsIn(t *testing.T) {
	for _, env := range [][]string{
		must(Environ("anthropic", []string{"FC_SELF_CONTAINER=fc-ci-1", "GITHUB_TOKEN=ghp_forge"})),
		BaseEnviron([]string{"FC_SELF_CONTAINER=fc-ci-1", "GITHUB_TOKEN=ghp_forge"}),
	} {
		if !slices.Equal(env, []string{"FC_SELF_CONTAINER=fc-ci-1"}) {
			t.Errorf("the runner gets %v, want only FC_SELF_CONTAINER", env)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func remoteEnv() []string {
	env := slices.DeleteFunc(environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "DOCKER_HOST=") || strings.HasPrefix(kv, ModeEnv+"=")
	})
	return append(env, "FC_RUNNER=remote", "DOCKER_HOST=ssh://builder", "FC_REMOTE_DOCKER_GID=987", "FC_RUNNER_IMAGE=fc-test:dev")
}

func TestRemoteSandboxUsesSharedStateAndKeepsSSHOnHost(t *testing.T) {
	req, dir := setup(t, "crash-mid-run", "anthropic")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t), "remote": true})
	opts := Options{Docker: docker, Environ: remoteEnv()}
	if _, err := Launch(t.Context(), req, opts); !errors.Is(err, ErrCrashed) {
		t.Fatalf("lost runner: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mode"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := Launch(t.Context(), req, opts)
	if err != nil || out.Synthesised || out.Result.RunKey != req.RunKey {
		t.Fatalf("remote retry: %+v, %v", out, err)
	}
	var runs int
	for _, args := range dockerCalls(t, docker) {
		if slices.Contains(args, "/usr/bin/unlink") {
			for _, want := range []string{"--network none", "--read-only", "--cap-drop ALL", "--memory 32m", "--cpus 1", "--pids-limit 16", "--security-opt no-new-privileges:true"} {
				if !strings.Contains(strings.Join(args, " "), want) {
					t.Errorf("marker container missing %s", want)
				}
			}
		}
		if !slices.Contains(args, "fc-runner") {
			continue
		}
		runs++
		line := strings.Join(args, " ")
		for _, want := range []string{"--group-add 987", "--cap-drop ALL", "source=" + dir + ",target=" + dir, "source=/var/run/docker.sock,target=/var/run/docker.sock"} {
			if !strings.Contains(line, want) {
				t.Errorf("missing %q in %s", want, line)
			}
		}
	}
	if runs != 2 {
		t.Fatalf("got %d launches", runs)
	}
	for _, key := range seen(t, dir) {
		if strings.HasPrefix(key, "DOCKER_") || strings.HasPrefix(key, "SSH_") || key == "GITHUB_TOKEN" {
			t.Fatal(key)
		}
	}
}

func TestRemoteSandboxRefusesMissingShare(t *testing.T) {
	req, _ := setup(t, "ok", "anthropic")
	docker := fakeDocker(t, map[string]any{"remote": true, "missing_share": true})
	out, err := Launch(t.Context(), req, Options{Docker: docker, Environ: remoteEnv()})
	if err != nil || !out.Synthesised || out.Result.Verdict != contract.VerdictNotRunnable {
		t.Fatalf("missing share: %+v, %v", out, err)
	}
	for _, args := range dockerCalls(t, docker) {
		if slices.Contains(args, "fc-runner") || slices.Contains(args, "ANTHROPIC_API_KEY") {
			t.Fatalf("launched before share check: %q", args)
		}
	}
}

func TestRemoteSandboxStopsOnCancellation(t *testing.T) {
	req, dir := setup(t, "wait-then-clean-up", "anthropic")
	docker := fakeDocker(t, map[string]any{"runner": fakeRunner(t), "remote": true})
	if _, err := Launch(cancelOnceStarted(t, dir), req, Options{Docker: docker, Environ: remoteEnv()}); !errors.Is(err, ErrInterrupted) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Fatal(err)
	}
	if stop := callStarting(dockerCalls(t, docker), "stop"); len(stop) != 4 || stop[1] != "--time" || stop[2] != "120" {
		t.Fatalf("wrong stop grace: %v", stop)
	}
}

func TestRemoteSettingsFailClosed(t *testing.T) {
	for _, tc := range []struct{ host, group, context string }{
		{"", "987", ""}, {"tcp://builder", "987", ""}, {"ssh://builder", "987", "other"}, {"ssh://builder", "", ""}, {"ssh://builder", "0", ""}, {"ssh://-bad", "987", ""}, {"ssh://builder", "invalid", ""},
	} {
		if _, err := remoteGroup(getenv("DOCKER_HOST", tc.host, "FC_REMOTE_DOCKER_GID", tc.group, "DOCKER_CONTEXT", tc.context)); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestMarkerMustDisappearLocally(t *testing.T) {
	dir := t.TempDir()
	err := checkSharedDir(container{Dir: dir}, func(...string) ([]byte, error) { return nil, nil })
	if err == nil || !strings.Contains(err.Error(), "did not remove") {
		t.Fatalf("marker still present: %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("leftover markers: %v, %v", files, err)
	}
}

func TestDockerSetupHonoursEarlierDeadline(t *testing.T) {
	docker := fakeDocker(t, map[string]any{"hang": "version"})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := containerCommand(ctx, containerSpec{docker: docker, environ: containerEnv(t)})
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) || callStarting(dockerCalls(t, docker), "version") == nil {
		t.Fatalf("setup: %v, %v", err, ctx.Err())
	}
}

func TestHungDockerStopIsReaped(t *testing.T) {
	docker := fakeDocker(t, map[string]any{"hang": "stop"})
	cmd := exec.CommandContext(t.Context(), docker, "version")
	stopContainer(t.Context(), cmd, docker, nil, "test-runner")
	if cmd.WaitDelay != cleanupGrace+stopSlack {
		t.Fatalf("stop deadline %v", cmd.WaitDelay)
	}
	cmd.WaitDelay = time.Second
	if err := cmd.Cancel(); err != nil {
		t.Fatal(err)
	}
	var proc *os.Process
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if proc == nil {
			raw, err := os.ReadFile(filepath.Join(filepath.Dir(docker), "blocked"))
			if err != nil || len(raw) == 0 {
				continue
			}
			pid, err := strconv.Atoi(string(raw))
			if err != nil {
				t.Fatal(err)
			}
			proc, err = os.FindProcess(pid)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := proc.Release(); err != nil {
					t.Error(err)
				}
			}()
		}
		if err := proc.Signal(syscall.Signal(0)); errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
			return
		}
	}
	t.Fatal("docker stop did not start and exit within the bound")
}
