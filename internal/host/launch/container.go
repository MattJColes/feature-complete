package launch

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
)

// SelfContainerEnv tells fc-runner which container it runs in, so it can
// join that container to each run network it makes. fcx sets it in
// container mode; the CI job that runs the release image sets it there.
const SelfContainerEnv = "FC_SELF_CONTAINER"

// containerSocket is where the runner's container finds the daemon.
const containerSocket = "/var/run/docker.sock"

// containerHome is HOME in the runner's container. The runner may run as a
// user the image has no home for.
const containerHome = "/tmp"

// stopSlack is how long fcx waits past cleanupGrace for docker stop to
// finish before it kills the docker CLI. The container then still stops:
// docker stop kills it once the grace period ends.
const stopSlack = 15 * time.Second

// runnerLabel marks the runner's container, so one left behind can be
// found.
const runnerLabel = "dev.feature-complete.runner"

// mount is a folder or file of the host, mounted at its own path, so every
// path fc-runner hands the daemon means the same there as on the host.
type mount struct {
	Path     string
	ReadOnly bool
}

// container is one docker run of fc-runner in the release image.
type container struct {
	Name, Image string
	// Socket is the daemon's socket as the daemon sees it.
	Socket string
	// Identity is the user, groups and capabilities: see identity.
	Identity []string
	// Dir is the working folder, the run folder.
	Dir    string
	Mounts []mount
	// Env is passed by name only, so no value is on a command line that
	// other users of the machine can list. The docker CLI reads the values
	// from its own environment.
	Env []string
	// Args are fc-runner's command and flags.
	Args []string
}

// runArgs is the docker run command line. The container publishes no
// port: fcx reads the runner's events from its stdout, and nothing else
// talks to it.
func (c container) runArgs() []string {
	args := []string{
		"run", "-i", "--rm", "--init", "--name", c.Name,
		"--label", runnerLabel + "=" + c.Name,
		// A model or proxy on the host, such as ollama, is reachable at
		// host.docker.internal on every platform.
		"--add-host", "host.docker.internal:host-gateway",
		"--security-opt", "no-new-privileges:true",
	}
	args = append(args, c.Identity...)
	args = append(args, "--mount", mountFlag(mount{Path: c.Socket}, containerSocket))
	for _, m := range c.Mounts {
		args = append(args, "--mount", mountFlag(m, m.Path))
	}
	args = append(args, "-w", c.Dir,
		"-e", SelfContainerEnv+"="+c.Name, "-e", "HOME="+containerHome)
	for _, kv := range c.Env {
		name, _, _ := strings.Cut(kv, "=")
		args = append(args, "-e", name)
	}
	args = append(args, "--entrypoint", "fc-runner", c.Image)
	return append(args, c.Args...)
}

// mountFlag is a --mount value. docker reads it as one CSV record, so a
// path with a comma or a quote is quoted.
func mountFlag(m mount, target string) string {
	fields := []string{"type=bind", "source=" + m.Path, "target=" + target}
	if m.ReadOnly {
		fields = append(fields, "readonly")
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write(fields) // a bytes.Buffer never fails
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}

// hostOnly are the allowlisted variables that name a place on the host:
// its programs, home, temporary and runtime folders, its Docker endpoint
// and its Playwright driver. The image has its own, and the socket is
// mounted where the docker CLI looks by default.
func hostOnly() []string {
	return []string{
		"PATH", "HOME", "TMPDIR", "XDG_RUNTIME_DIR", "SSL_CERT_DIR",
		"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH",
		"PLAYWRIGHT_DRIVER_PATH", "PLAYWRIGHT_NODEJS_PATH", SelfContainerEnv,
	}
}

// credentialFiles name files that hold or lead to a model credential.
// Container mode mounts no credential file, so they would name nothing.
func credentialFiles() []string {
	return []string{
		"GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_CONFIG",
		"AZURE_CLIENT_CERTIFICATE_PATH", "AZURE_FEDERATED_TOKEN_FILE", "AZURE_CONFIG_DIR",
	}
}

// proxies are the proxy variables, whose loopback hosts mean the host.
func proxies() []string {
	return []string{"HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"}
}

// caFiles are CA bundles, which are not secrets: they are mounted read-only
// at their own paths when they exist.
func caFiles() []string {
	return []string{"SSL_CERT_FILE", "FC_REGISTRY_CA"}
}

// containerEnviron is the runner's environment in its container, from the
// allowlisted one: without hostOnly and credentialFiles, and with a proxy
// on the host's loopback reached through host.docker.internal.
func containerEnviron(env []string) []string {
	var out []string
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		switch {
		case slices.Contains(hostOnly(), name), slices.Contains(credentialFiles(), name):
		case slices.Contains(proxies(), name):
			out = append(out, name+"="+loopbackToHost(value))
		default:
			out = append(out, kv)
		}
	}
	return out
}

// loopbackToHost points a URL on the host's loopback at
// host.docker.internal instead. Anything else is left as it is.
func loopbackToHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return raw
	}
	if port := u.Port(); port != "" {
		u.Host = net.JoinHostPort("host.docker.internal", port)
	} else {
		u.Host = "host.docker.internal"
	}
	return u.String()
}

// daemonSocket is the socket to mount, as the daemon sees it, for the
// Docker endpoint host. On Linux the daemon shares the host's filesystem,
// so it is the endpoint's own path. On a Mac the daemon runs in a VM,
// which resolves a mount's source inside itself: Docker Desktop, OrbStack
// and Colima all serve the daemon there at /var/run/docker.sock.
func daemonSocket(goos, host string) (string, error) {
	path, ok := strings.CutPrefix(host, "unix://")
	if !ok || path == "" {
		return "", fmt.Errorf("container mode needs a Docker daemon on a local socket, and the Docker endpoint is %q: "+
			"switch to a local context with docker context use", host)
	}
	if goos == "linux" {
		return path, nil
	}
	return containerSocket, nil
}

// identity is who fc-runner is in its container. On Linux it is the host
// user, so what it writes in the run folder is theirs, with the socket's
// group and no capabilities. On a Mac the VM's file sharing makes what it
// writes the user's whoever writes it, and the VM's socket is root's, so
// it runs as root, which holds nothing the socket does not already give.
func identity(goos string, uid, gid int, socketGroup string) []string {
	if goos != "linux" {
		return []string{"--user", "0:0"}
	}
	return []string{"--user", fmt.Sprintf("%d:%d", uid, gid), "--group-add", socketGroup, "--cap-drop", "ALL"}
}

// AWSKeys are AWS credentials fcx resolved on the host.
type AWSKeys struct {
	AccessKeyID, SecretAccessKey, SessionToken, Region string
}

// HostAWS resolves the AWS SDK's default chain on the host: environment
// keys, a profile, an SSO login or a role. The keys it returns may be
// short-lived; a run that outlasts them fails its model calls.
func HostAWS(ctx context.Context) (AWSKeys, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return AWSKeys{}, fmt.Errorf("load the AWS configuration: %w", err)
	}
	if cfg.Credentials == nil {
		return AWSKeys{}, errors.New("the AWS configuration has no credentials")
	}
	creds, err := cfg.Credentials.Retrieve(ctx)
	if err != nil {
		return AWSKeys{}, fmt.Errorf("find AWS credentials: %w", err)
	}
	return AWSKeys{
		AccessKeyID: creds.AccessKeyID, SecretAccessKey: creds.SecretAccessKey,
		SessionToken: creds.SessionToken, Region: cfg.Region,
	}, nil
}

// withAWSKeys replaces every AWS variable in env with keys.
func withAWSKeys(env []string, keys AWSKeys) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return strings.HasPrefix(kv, "AWS_") })
	for _, kv := range [][2]string{
		{"AWS_ACCESS_KEY_ID", keys.AccessKeyID},
		{"AWS_SECRET_ACCESS_KEY", keys.SecretAccessKey},
		{"AWS_SESSION_TOKEN", keys.SessionToken},
		{"AWS_REGION", keys.Region},
	} {
		if kv[1] != "" {
			out = append(out, kv[0]+"="+kv[1])
		}
	}
	return out
}

// dockerCLIEnv is what the docker CLI on the host needs from fcx's
// environment to find the daemon and its context.
func dockerCLIEnv() []string {
	return []string{
		"PATH", "HOME", "USER", "LOGNAME", "TMPDIR", "LANG", "LC_ALL", "XDG_RUNTIME_DIR",
		"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH",
	}
}

// dockerEnviron is the docker CLI's environment: dockerCLIEnv from
// environ, then env, the runner's, whose values the CLI passes on by name.
func dockerEnviron(environ, env []string) []string {
	var out []string
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(dockerCLIEnv(), name) {
			out = append(out, kv)
		}
	}
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		out = slices.DeleteFunc(out, func(o string) bool { return strings.HasPrefix(o, name+"=") })
		out = append(out, kv)
	}
	return out
}

// containerSpec is what containerCommand needs.
type containerSpec struct {
	remote        bool
	image, docker string
	// environ is fcx's environment; env is the runner's.
	environ, env []string
	dir          string
	mounts       []string
	args         []string
	log          io.Writer
}

// containerCommand checks Docker answers, pulls the image if it is not
// here and returns the docker run that starts fc-runner. Cancelling ctx
// stops the container with docker stop, which gives the runner
// cleanupGrace to remove its sandbox. Trouble with Docker or the image is
// an *unavailableError that names the fix.
func containerCommand(ctx context.Context, s containerSpec) (*exec.Cmd, error) {
	cliEnv := dockerEnviron(s.environ, nil)
	var group string
	if s.remote {
		var err error
		group, err = remoteGroup(lookup(s.environ))
		if err != nil {
			return nil, &unavailableError{detail: err.Error()}
		}
	}
	// Bound Docker setup independently of the run budget. A default to tune.
	setup, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	docker := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(setup, s.docker, args...) //nolint:gosec // the docker CLI with arguments fcx built
		cmd.Env = cliEnv
		return cmd.CombinedOutput() //nolint:wrapcheck // callers name the step
	}
	if out, err := docker("version", "--format", "{{.Server.Version}}"); err != nil {
		return nil, &unavailableError{detail: fmt.Sprintf("Docker is not running, or fcx cannot reach it (%s): "+
			"start Docker Desktop, OrbStack or Colima, then try again", why(out, err))}
	}
	host := lookup(s.environ)("DOCKER_HOST")
	if host == "" {
		out, err := docker("context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
		if err != nil {
			return nil, &unavailableError{detail: fmt.Sprintf("find the current Docker context's endpoint (%s)", why(out, err))}
		}
		host = strings.TrimSpace(string(out))
	}
	socket, goos := containerSocket, runtime.GOOS
	if s.remote {
		goos = "linux"
	} else {
		var err error
		socket, err = daemonSocket(goos, host)
		if err != nil {
			return nil, &unavailableError{detail: err.Error()}
		}
		if goos == "linux" {
			if group, err = socketGroup(socket); err != nil {
				return nil, &unavailableError{detail: fmt.Sprintf("find the Docker socket's group: %v", err)}
			}
		}
	}
	if err := pullOnce(setup, s, cliEnv); err != nil {
		return nil, err
	}
	name, err := containerName()
	if err != nil {
		return nil, err
	}
	c := container{
		Name: name, Image: s.image, Socket: socket,
		Identity: identity(goos, os.Getuid(), os.Getgid(), group),
		Dir:      s.dir, Env: s.env, Args: s.args,
	}
	for _, p := range append([]string{s.dir}, s.mounts...) {
		if !slices.ContainsFunc(c.Mounts, func(m mount) bool { return m.Path == p }) {
			c.Mounts = append(c.Mounts, mount{Path: p})
		}
	}
	get := lookup(s.env)
	for _, name := range caFiles() {
		if p := get(name); p != "" && !slices.ContainsFunc(c.Mounts, func(m mount) bool { return m.Path == p }) {
			if _, err := os.Stat(p); err == nil {
				c.Mounts = append(c.Mounts, mount{Path: p, ReadOnly: true})
			}
		}
	}
	if s.remote {
		if err := checkSharedDir(c, docker); err != nil {
			return nil, &unavailableError{detail: err.Error()}
		}
	}
	cmd := exec.CommandContext(ctx, s.docker, c.runArgs()...) //nolint:gosec // the docker CLI with arguments fcx built
	cmd.Env = dockerEnviron(s.environ, s.env)
	cmd.Dir = s.dir
	stopContainer(ctx, cmd, s.docker, cliEnv, name)
	return cmd, nil
}

// pullOnce pulls the image unless it is here already.
func pullOnce(ctx context.Context, s containerSpec, cliEnv []string) error {
	inspect := exec.CommandContext(ctx, s.docker, "image", "inspect", "--format", "{{.Id}}", s.image) //nolint:gosec // as in containerCommand
	inspect.Env = cliEnv
	if inspect.Run() == nil {
		return nil
	}
	fmt.Fprintf(s.log, "fcx: pulling fc-runner's image %s\n", s.image)
	var out bytes.Buffer
	pull := exec.CommandContext(ctx, s.docker, "pull", s.image) //nolint:gosec // as in containerCommand
	pull.Env = cliEnv
	pull.Stdout = io.MultiWriter(s.log, &out)
	pull.Stderr = io.MultiWriter(s.log, &out)
	if err := pull.Run(); err != nil {
		return &unavailableError{detail: fmt.Sprintf("could not pull fc-runner's image %s (%s): "+
			"check this machine can reach its registry, or set %s to an image you have", s.image, why(out.Bytes(), err), ImageEnv)}
	}
	return nil
}

// stopContainer makes cancelling cmd's context stop the container with
// docker stop and the cleanup grace, as stopGently does for a process. The
// docker CLI is killed only once docker stop has had its time.
func stopContainer(ctx context.Context, cmd *exec.Cmd, docker string, cliEnv []string, name string) {
	cmd.Cancel = func() error {
		grace := strconv.Itoa(int(cleanupGrace / time.Second))
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupGrace+stopSlack)
		stop := exec.CommandContext(stopCtx, docker, "stop", "--time", grace, name) //nolint:gosec // as in containerCommand
		stop.Env = cliEnv
		if err := stop.Start(); err != nil {
			cancel()
			return cmd.Process.Kill() //nolint:wrapcheck // exec reports it as the cancel error
		}
		go func() { defer cancel(); _ = stop.Wait() }()
		return nil
	}
	cmd.WaitDelay = cleanupGrace + stopSlack
}

// containerName is a name no other run is using.
func containerName() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("name fc-runner's container: %w", err)
	}
	return "fc-runner-" + hex.EncodeToString(b), nil
}

// why is the last line a failed docker call printed, or its error.
func why(out []byte, err error) string {
	if line := lastWords(string(out)); line != "" {
		return line
	}
	return err.Error()
}
