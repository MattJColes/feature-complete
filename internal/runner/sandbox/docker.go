package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/gateway"
)

// DefaultBuildKitImage is the BuildKit image the build phase's builder runs.
const DefaultBuildKitImage = "moby/buildkit:buildx-stable-1"

// labelKey marks every network and container the sandbox makes, so a
// crashed run's leftovers can be found.
const labelKey = "dev.feature-complete.sandbox"

// closeTimeout bounds how long Close spends removing a sandbox once the
// caller's context is done. Five minutes is a default to tune.
const closeTimeout = 5 * time.Minute

// helperArgs harden the sandbox's own helper containers.
func helperArgs(runtime string) []string {
	args := []string{
		"--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--user", nonRootUser, "--memory", "256m", "--pids-limit", "128", "--cpus", "1",
	}
	if runtime != "" {
		args = append(args, "--runtime", runtime)
	}
	return args
}

// Options configure a sandbox boot.
type Options struct {
	ServeMisses func(context.Context, *gateway.Client) error
	// Workspace is the pull request checkout.
	Workspace string
	// Manifest is the base branch's manifest.
	Manifest contract.Manifest
	// ID names this sandbox's project, networks and builder: 6 to 32
	// lowercase letters and digits.
	ID string
	// Helper is a static Linux fc-runner binary for the helper image. Empty
	// means this process's own executable.
	Helper string
	// Docker is the docker CLI. Empty means "docker" on PATH.
	Docker string
	// Environ is fc-runner's environment, read only for where the daemon
	// is and FC_SELF_CONTAINER. Empty means os.Environ().
	Environ []string
	// Self is the container fc-runner runs in, which joins the run network
	// so the runner can reach the app and the browser. Empty reads
	// FC_SELF_CONTAINER from Environ; empty there too means the runner is
	// on the host.
	Self string
	// BuildKitImage is the builder image. Empty means DefaultBuildKitImage.
	BuildKitImage string
	// RegistryMirrors are tried before Docker Hub when the build pulls. The
	// build proxy lets each mirror's host through on top of egress.build.
	RegistryMirrors []string
	// RegistryCA is a PEM file the builder trusts for Docker Hub and the
	// mirrors, for networks that re-sign TLS. Empty trusts the system roots.
	RegistryCA string
	// RequireGVisor makes boot fail without runsc, as fork runs must.
	RequireGVisor bool
	// Limits bound each container. Zero means DefaultLimits.
	Limits Limits
	// BuildOnly stops the boot once the images are built: nothing starts.
	// The revert check boots its tree this way, since it runs only tests.
	BuildOnly bool
	// OrphanAge is how long this sandbox's resources may live before a
	// later Boot removes them as left behind by a killed run. Zero means
	// DefaultOrphanAge; anything under 30 minutes is raised to it.
	OrphanAge time.Duration
	// Log receives each step's output.
	Log io.Writer
}

// BootError ends a run not_runnable with reason boot_failed. It names the
// step, its exit code (-1 when the step never ran) and the last 200 lines of
// its output.
type BootError struct {
	Step     string
	ExitCode int
	Output   string
	Err      error
	// Refused names the outside hosts the gateway answered with nothing
	// before the step failed. They are the app's choice, so untrusted.
	Refused []string
}

func (e *BootError) Error() string {
	msg := "boot step " + e.Step + " failed"
	if e.ExitCode > 0 {
		msg += fmt.Sprintf(" with exit code %d", e.ExitCode)
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *BootError) Unwrap() error { return e.Err }

// Reason is the run result's reason.
func (e *BootError) Reason() string { return "boot_failed" }

// RefusedHosts names the outside hosts the gateway answered with nothing
// before the step failed.
func (e *BootError) RefusedHosts() []string { return e.Refused }

// UnavailableError ends a run not_runnable with reason sandbox_unavailable:
// there is no Docker, or no gVisor where it is required.
type UnavailableError struct{ Err error }

func (e *UnavailableError) Error() string { return "sandbox unavailable: " + e.Err.Error() }

func (e *UnavailableError) Unwrap() error { return e.Err }

// Reason is the run result's reason.
func (e *UnavailableError) Reason() string { return "sandbox_unavailable" }

// Sandbox is a booted app: its containers on the internal run network.
type Sandbox struct {
	tokens     map[string]string
	stopMisses context.CancelFunc
	missesDone chan error
	opts       Options
	project    string
	created    time.Time
	stateDir   string
	frozen     string
	docker     *dockerCLI
	runtime    string
	helper     string
	app        string
	networks   []string
	proxy      string
	builder    string
	// joined is the networks fc-runner's own container was connected to.
	joined []string
	// browser and browserImage are the Playwright server container and
	// its per-run image, once StartBrowser has run.
	browser      string
	browserImage string
	// gateway and gatewayVolume are fc-gateway's container and its CA
	// volume; gw is its control client.
	gateway       string
	gatewayVolume string
	gw            *gateway.Client
	// swept is set once Close has removed every labelled container, so a
	// later Close does not list them again.
	swept bool
	// plan is the manifest's commands; tests runs from it.
	plan plan
	// testRuns numbers the test runs, to name their containers.
	testRuns int
	// cliRuns numbers the shell tool's commands, to name their containers.
	cliRuns int
	// mutationRuns numbers the mutation containers; mutationVolume is the
	// volume holding their tree, once made.
	mutationRuns   int
	mutationVolume string
	// tools is the mutation tools image this sandbox prepared, once it has.
	tools *MutationTools
	// owner is the owner label for this process, empty where it cannot be
	// read; gone stands in for ownerGone in tests.
	owner string
	gone  func(string) bool
}

// plan is the manifest's commands, parsed.
type plan struct {
	login *Command
	build *Command
	start Command
	setup []Command
	tests *Command
}

var idPattern = regexp.MustCompile(`^[a-z0-9]{6,32}$`)

// Boot builds and starts the app from the workspace, waits for its health
// check and runs its setup commands. The build reaches only egress.build
// through the build proxy; the app runs hardened on an internal network. On
// failure it cleans up after itself and returns a *BootError or an
// *UnavailableError.
func Boot(ctx context.Context, opts Options) (*Sandbox, error) {
	if !idPattern.MatchString(opts.ID) {
		return nil, fmt.Errorf("sandbox ID %q must be 6 to 32 lowercase letters and digits", opts.ID)
	}
	p, err := parsePlan(opts.Manifest)
	if err != nil {
		return nil, err
	}
	ws, err := filepath.Abs(opts.Workspace)
	if err != nil {
		return nil, fmt.Errorf("workspace: %w", err)
	}
	opts.Workspace = ws
	if opts.Docker == "" {
		opts.Docker = "docker"
	}
	if opts.Environ == nil {
		opts.Environ = os.Environ()
	}
	opts.Self = selfContainer(opts.Self, opts.Environ)
	if opts.BuildKitImage == "" {
		opts.BuildKitImage = DefaultBuildKitImage
	}
	if opts.Limits == (Limits{}) {
		opts.Limits = DefaultLimits()
	}
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	if opts.Helper == "" {
		if opts.Helper, err = os.Executable(); err != nil {
			return nil, fmt.Errorf("find fc-runner for the helper image: %w", err)
		}
	}
	stateDir, err := os.MkdirTemp("", "fc-sandbox-")
	if err != nil {
		return nil, fmt.Errorf("make the sandbox state directory: %w", err)
	}
	s := &Sandbox{opts: opts, project: "fc-" + opts.ID, created: time.Now(), stateDir: stateDir, plan: p}
	if err := s.boot(ctx, p); err != nil {
		if be, ok := errors.AsType[*BootError](err); ok {
			be.Refused = s.refusedOutside(ctx)
		}
		if cerr := s.Close(context.WithoutCancel(ctx)); cerr != nil {
			fmt.Fprintf(opts.Log, "fc-sandbox: cleanup after a failed boot: %v\n", cerr)
		}
		return nil, err
	}
	return s, nil
}

func parsePlan(m contract.Manifest) (plan, error) {
	var p plan
	parse := func(step, s string) (Command, error) {
		c, err := ParseCommand(s)
		if err == nil {
			err = checkStep(step, c)
		}
		if err != nil {
			return Command{}, &BootError{Step: step, ExitCode: -1, Err: err}
		}
		return c, nil
	}
	var err error
	if p.start, err = parse(StepStart, m.App.Start); err != nil {
		return plan{}, err
	}
	same := func(step string, c Command) error {
		if !slices.Equal(c.Files, p.start.Files) || !slices.Equal(c.Profiles, p.start.Profiles) || c.EnvFile != p.start.EnvFile {
			return &BootError{Step: step, ExitCode: -1, Err: fmt.Errorf("%w: every command must name the same compose files, profiles and env file as app.start", ErrUnsupportedCommand)}
		}
		return nil
	}
	if m.App.Build != "" {
		c, err := parse(StepBuild, m.App.Build)
		if err != nil {
			return plan{}, err
		}
		if err := same(StepBuild, c); err != nil {
			return plan{}, err
		}
		p.build = &c
	}
	for i, s := range m.Setup {
		c, err := parse(StepSetup(i), s)
		if err != nil {
			return plan{}, err
		}
		if err := same(StepSetup(i), c); err != nil {
			return plan{}, err
		}
		p.setup = append(p.setup, c)
	}
	if m.Auth != nil && m.Auth.Command != "" {
		c, err := parse(StepSetup(len(m.Setup)), m.Auth.Command)
		if err != nil {
			return plan{}, err
		}
		if err := same("login", c); err != nil {
			return plan{}, err
		}
		p.login = &c
	}
	if m.Tests != nil {
		c, err := parse(StepTests, m.Tests.Command)
		if err != nil {
			return plan{}, err
		}
		if err := same(StepTests, c); err != nil {
			return plan{}, err
		}
		p.tests = &c
	}
	return p, nil
}

func (s *Sandbox) boot(ctx context.Context, p plan) error {
	var err error
	if s.docker, err = newDockerCLI(ctx, s.opts.Docker, s.opts.Environ, s.stateDir, s.opts.Workspace, s.opts.Log); err != nil {
		return err
	}
	runtimes, err := s.docker.output(ctx, "info", "--format", "{{json .Runtimes}}")
	if err != nil {
		return &UnavailableError{Err: fmt.Errorf("docker is not reachable: %w", err)}
	}
	s.owner = s.runnerOwner(ctx)
	s.reapOrphans(ctx, time.Now())
	if s.runtime, err = detectRuntime(runtimes, s.opts.RequireGVisor); err != nil {
		return err
	}
	if err := s.freeze(ctx, p); err != nil {
		return err
	}
	if s.helper, err = helperImage(ctx, s.docker, s.opts.Helper); err != nil {
		return &UnavailableError{Err: err}
	}
	if err := s.network(ctx, s.RunNetwork(), true); err != nil {
		return err
	}
	// Revert checks run tests without the app but still need the gateway.
	if err := s.join(ctx, s.RunNetwork()); err != nil {
		return err
	}
	if err := s.startGateway(ctx); err != nil {
		return err
	}
	if p.build != nil {
		if err := s.build(ctx, *p.build); err != nil {
			return err
		}
	}
	if s.opts.BuildOnly {
		if err := s.stopBuild(ctx); err != nil {
			return &BootError{Step: StepBuild, ExitCode: -1, Err: err}
		}
		return nil
	}
	return s.startApp(ctx, p)
}

// ResetApp replaces the app and its data without reopening build egress.
// The frozen compose model keeps the run network and gateway CA external.
func (s *Sandbox) ResetApp(ctx context.Context) error {
	if err := s.removeApp(ctx); err != nil {
		return err
	}
	return s.startApp(ctx, s.plan)
}

func (s *Sandbox) startApp(ctx context.Context, p plan) error {
	if err := s.start(ctx, p.start); err != nil {
		return err
	}
	if !s.opts.Manifest.CLIOnly() {
		if err := s.health(ctx); err != nil {
			return err
		}
	}
	for i, c := range p.setup {
		if err := s.step(ctx, StepSetup(i), s.inContainer(c)...); err != nil {
			return err
		}
	}
	if p.login != nil {
		return s.loadSessions(ctx, *p.login)
	}
	return nil
}

// detectRuntime picks gVisor when the daemon lists runsc among its
// runtimes, given as `docker info --format '{{json .Runtimes}}'`. A run that
// requires gVisor, such as a fork's, is unavailable without it.
func detectRuntime(runtimes string, require bool) (string, error) {
	var listed map[string]any
	if err := json.Unmarshal([]byte(runtimes), &listed); err != nil {
		return "", &UnavailableError{Err: fmt.Errorf("read the Docker runtimes: %w", err)}
	}
	if _, ok := listed["runsc"]; ok {
		return "runsc", nil
	}
	if require {
		return "", &UnavailableError{Err: errors.New("this run requires gVisor (runsc) and the Docker daemon does not have it")}
	}
	return "", nil
}

// freeze reads the compose model the start command names, checks it and
// writes the hardened model every later command runs from.
func (s *Sandbox) freeze(ctx context.Context, p plan) error {
	if err := checkComposeInputs(s.opts.Workspace, p.start.Files, p.start.EnvFile); err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: err}
	}
	args := []string{"compose", "--project-directory", s.opts.Workspace, "-p", s.project}
	for _, f := range p.start.Files {
		args = append(args, "-f", f)
	}
	for _, pr := range p.start.Profiles {
		args = append(args, "--profile", pr)
	}
	if p.start.EnvFile != "" {
		args = append(args, "--env-file", p.start.EnvFile)
	}
	read := func(extra ...string) ([]byte, error) {
		out, err := s.docker.output(ctx, append(append(args, "config", "--format", "json"), extra...)...)
		if err != nil {
			return nil, &BootError{Step: StepStart, ExitCode: -1, Err: fmt.Errorf("read the compose model: %w", err)}
		}
		return []byte(out), nil
	}
	unresolved, err := read("--no-env-resolution")
	if err != nil {
		return err
	}
	// The resolved config reads every env_file's contents, so their paths
	// are checked before it runs.
	if err := checkUnresolved(s.opts.Workspace, unresolved); err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: err}
	}
	resolved, err := read()
	if err != nil {
		return err
	}
	fo := FreezeOptions{
		Workspace:  s.opts.Workspace,
		Project:    s.project,
		RunNetwork: s.RunNetwork(),
		Runtime:    s.runtime,
		Limits:     s.opts.Limits,
		Gateway:    s.gatewayEnv(),
	}
	frozen, notes, err := Freeze(unresolved, resolved, fo)
	if err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: err}
	}
	for _, n := range notes {
		fmt.Fprintf(s.opts.Log, "fc-sandbox: %s\n", n)
	}
	var model struct {
		Services map[string]struct {
			Build any `json:"build"`
		} `json:"services"`
	}
	if err := json.Unmarshal(frozen, &model); err != nil {
		return fmt.Errorf("read the frozen model: %w", err)
	}
	for name, svc := range model.Services {
		if svc.Build != nil && p.build == nil {
			return &BootError{Step: StepStart, ExitCode: -1, Err: fmt.Errorf("service %s has a build section, so the manifest needs app.build", name)}
		}
	}
	base, err := url.Parse(s.opts.Manifest.App.BaseURL)
	if err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: fmt.Errorf("app.base_url: %w", err)}
	}
	s.app = base.Hostname()
	if s.opts.Manifest.CLIOnly() {
		s.app = s.opts.Manifest.Surfaces.CLI.Container
		if s.app == "" && len(model.Services) == 1 {
			for name := range model.Services {
				s.app = name
			}
		}
		if _, ok := model.Services[s.app]; !ok {
			return &BootError{Step: StepStart, ExitCode: -1, Err: errors.New("set surfaces.cli.container to a service in the compose model")}
		}
	} else if _, ok := model.Services[s.app]; !ok {
		return &BootError{Step: StepStart, ExitCode: -1, Err: fmt.Errorf("app.base_url host %q is not a service in the compose model", s.app)}
	}
	s.frozen = filepath.Join(s.stateDir, "compose.json")
	if err := os.WriteFile(s.frozen, frozen, 0o600); err != nil {
		return fmt.Errorf("write the frozen model: %w", err)
	}
	return nil
}

// compose is the start of every compose call after freezing: the frozen
// model only, never the repository's own files.
func (s *Sandbox) compose(args ...string) []string {
	return append([]string{"compose", "--project-directory", s.opts.Workspace, "-p", s.project, "-f", s.frozen}, args...)
}

func (s *Sandbox) network(ctx context.Context, name string, internal bool) error {
	args := append([]string{"network", "create"}, s.labels()...)
	if internal {
		args = append(args, "--internal")
	}
	if _, err := s.docker.output(ctx, append(args, name)...); err != nil {
		return &UnavailableError{Err: fmt.Errorf("create network %s: %w", name, err)}
	}
	s.networks = append(s.networks, name)
	return nil
}

// build runs the build phase: a BuildKit builder on an internal network
// whose only way out is the allowlisting proxy.
func (s *Sandbox) build(ctx context.Context, c Command) error {
	// buildx creates buildkitd with no runtime option, so a run that
	// requires gVisor must fail instead of building on the host kernel.
	if s.opts.RequireGVisor {
		return &BootError{Step: StepBuild, ExitCode: -1, Err: errors.New("this run requires gVisor (runsc) and buildx cannot run the build builder under it")}
	}
	buildNet, egressNet := s.project+"-build", s.project+"-egress"
	if err := s.network(ctx, buildNet, true); err != nil {
		return err
	}
	if err := s.network(ctx, egressNet, false); err != nil {
		return err
	}
	s.proxy = s.project + "-proxy"
	args := append([]string{"run", "-d", "--name", s.proxy}, s.labels()...)
	args = append(args, "--network", egressNet)
	args = append(args, helperArgs(s.runtime)...)
	args = append(args, s.helper, "sandbox-proxy")
	var egress []string
	if s.opts.Manifest.Egress != nil {
		egress = s.opts.Manifest.Egress.Build
	}
	for _, h := range buildAllowlist(egress, s.opts.RegistryMirrors) {
		args = append(args, "--allow", h)
	}
	if _, err := s.docker.output(ctx, args...); err != nil {
		return &BootError{Step: StepBuild, ExitCode: -1, Err: fmt.Errorf("start the build proxy: %w", err)}
	}
	if _, err := s.docker.output(ctx, "network", "connect", "--alias", "fc-proxy", buildNet, s.proxy); err != nil {
		return &BootError{Step: StepBuild, ExitCode: -1, Err: fmt.Errorf("attach the build proxy: %w", err)}
	}
	// BuildKit runs each RUN step with its own resolver, which cannot see
	// the network's names, so builds get the proxy by address. buildkitd
	// itself resolves the alias.
	ip, err := s.docker.output(ctx, "inspect", "--format",
		fmt.Sprintf("{{(index .NetworkSettings.Networks %q).IPAddress}}", buildNet), s.proxy)
	if err != nil || ip == "" {
		return &BootError{Step: StepBuild, ExitCode: -1, Err: fmt.Errorf("find the build proxy's address: %w", err)}
	}
	proxy := fmt.Sprintf("http://fc-proxy:%d", ProxyPort)
	runProxy := fmt.Sprintf("http://%s:%d", ip, ProxyPort)
	buildLimits := s.opts.Limits
	if buildLimits.Memory == "" {
		buildLimits.Memory = DefaultLimits().Memory
	}
	if buildLimits.CPUs <= 0 {
		buildLimits.CPUs = DefaultLimits().CPUs
	}
	s.builder = s.project
	create := []string{
		"buildx", "create", "--name", s.builder, "--driver", "docker-container",
		"--driver-opt", "network=" + buildNet,
		"--driver-opt", "image=" + s.opts.BuildKitImage,
		"--driver-opt", "env.http_proxy=" + proxy,
		"--driver-opt", "env.https_proxy=" + proxy,
		"--driver-opt", "env.HTTP_PROXY=" + proxy,
		"--driver-opt", "env.HTTPS_PROXY=" + proxy,
		// buildx's docker-container driver accepts only these keys and
		// creates buildkitd privileged with no runtime option, so the
		// memory and CPU limits are the hardening helperArgs asks for
		// that can be passed; checkBuilder checks what arrived. They match
		// the app's limits, since the builder runs the app's build.
		"--driver-opt", "memory=" + buildLimits.Memory,
		"--driver-opt", "memory-swap=" + buildLimits.Memory,
		"--driver-opt", "cpu-quota=" + strconv.FormatInt(int64(math.Round(buildLimits.CPUs*100000)), 10),
		"--driver-opt", "cpu-period=100000",
	}
	if toml := builderConfig(s.opts.RegistryMirrors, s.opts.RegistryCA); toml != "" {
		cfg := filepath.Join(s.stateDir, "buildkitd.toml")
		if err := os.WriteFile(cfg, []byte(toml), 0o600); err != nil {
			return fmt.Errorf("write the builder config: %w", err)
		}
		create = append(create, "--buildkitd-config", cfg)
	}
	if err := s.step(ctx, StepBuild, append(create, "--bootstrap")...); err != nil {
		return err
	}
	raw, err := s.docker.output(ctx, "inspect", "buildx_buildkit_"+s.builder+"0")
	if err != nil {
		return &BootError{Step: StepBuild, ExitCode: -1, Err: fmt.Errorf("inspect the builder: %w", err)}
	}
	if problems := checkBuilder([]byte(raw), buildNet); len(problems) > 0 {
		return &BootError{Step: StepBuild, ExitCode: -1, Err: fmt.Errorf("the builder container failed its checks: %s", strings.Join(problems, "; "))}
	}
	buildArgs := []string{"build", "--builder", s.builder}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		buildArgs = append(buildArgs, "--build-arg", k+"="+runProxy)
	}
	buildArgs = append(buildArgs, c.Flags...)
	buildErr := s.step(ctx, StepBuild, s.compose(append(buildArgs, c.Args...)...)...)
	// The proxy's refusals tell the author which hosts to list or stub.
	if _, err := s.docker.run(ctx, nil, "logs", s.proxy); err != nil {
		fmt.Fprintf(s.opts.Log, "fc-sandbox: read the build proxy's log: %v\n", err)
	}
	return buildErr
}

// buildAllowlist is the hosts the build proxy lets through: the manifest's
// egress.build, then the host of each registry mirror not already listed.
// The mirrors are fc-runner's own setting (FC_REGISTRY_MIRRORS, which fcx
// passes on), so neither the manifest nor the pull request can add one.
func buildAllowlist(egress, mirrors []string) []string {
	allow := slices.Clone(egress)
	for _, m := range mirrors {
		if h := MirrorHost(m); h != "" && !slices.Contains(allow, h) {
			allow = append(allow, h)
		}
	}
	return allow
}

// MirrorHost is a registry mirror's host name as the build proxy matches
// it: lower case, with no scheme, port, path or trailing dot. A mirror may
// be written mirror.gcr.io, mirror.gcr.io:443 or https://mirror.gcr.io. It
// is "" when the setting names no host.
func MirrorHost(mirror string) string {
	if !strings.Contains(mirror, "://") {
		mirror = "//" + mirror
	}
	u, err := url.Parse(mirror)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// builderConfig is buildkitd.toml for registry mirrors and an extra CA, or
// empty when neither is set.
func builderConfig(mirrors []string, ca string) string {
	if len(mirrors) == 0 && ca == "" {
		return ""
	}
	quote := func(xs []string) string {
		q := make([]string, len(xs))
		for i, x := range xs {
			q[i] = strconv.Quote(x)
		}
		return strings.Join(q, ", ")
	}
	var b strings.Builder
	for _, host := range append([]string{"docker.io"}, mirrors...) {
		fmt.Fprintf(&b, "[registry.%s]\n", strconv.Quote(host))
		if host == "docker.io" && len(mirrors) > 0 {
			fmt.Fprintf(&b, "  mirrors = [%s]\n", quote(mirrors))
		}
		if ca != "" {
			fmt.Fprintf(&b, "  ca = [%s]\n", strconv.Quote(ca))
		}
	}
	return b.String()
}

// start creates the containers, checks Docker gave them what the frozen
// model asked for, then starts them. The build proxy and builder are gone
// before anything starts.
func (s *Sandbox) start(ctx context.Context, c Command) error {
	if err := s.stopBuild(ctx); err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: err}
	}
	if err := s.step(ctx, StepStart, s.compose(append([]string{"create", "--no-build"}, c.Args...)...)...); err != nil {
		return err
	}
	ids, err := s.docker.output(ctx, s.compose("ps", "-a", "-q")...)
	if err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: err}
	}
	for _, id := range strings.Fields(ids) {
		raw, err := s.docker.output(ctx, "inspect", id)
		if err != nil {
			return &BootError{Step: StepStart, ExitCode: -1, Err: err}
		}
		if problems := checkContainer([]byte(raw), s.RunNetwork(), s.opts.Limits); len(problems) > 0 {
			return &BootError{Step: StepStart, ExitCode: -1, Err: fmt.Errorf("container %s is not hardened: %s", id, strings.Join(problems, "; "))}
		}
	}
	up := []string{"up", "-d", "--no-build"}
	for _, f := range c.Flags {
		if !slices.Contains([]string{"-d", "--detach", "--build", "--no-build"}, f) {
			up = append(up, f)
		}
	}
	return s.step(ctx, StepStart, s.compose(append(up, c.Args...)...)...)
}

// health polls app.health from a helper container on the run network,
// where the service names resolve.
func (s *Sandbox) health(ctx context.Context) error {
	m := s.opts.Manifest
	args := append([]string{"run", "--rm"}, s.labels()...)
	args = append(args, "--network", s.RunNetwork())
	args = append(args, helperArgs(s.runtime)...)
	args = append(args, s.helper, "sandbox-health", "--url", m.App.Health, "--timeout", m.BootTimeout().String())
	return s.step(ctx, StepHealth, args...)
}

// inContainer turns a setup command into a compose call on the frozen
// model. exec and run always go without a TTY.
func (s *Sandbox) inContainer(c Command) []string {
	args := []string{c.Sub}
	flags := c.Flags
	if !slices.Contains(flags, "-T") && !slices.Contains(flags, "--no-TTY") {
		args = append(args, "-T")
	}
	args = append(args, flags...)
	args = append(args, c.Service)
	return s.compose(append(args, c.Args...)...)
}

// step runs one docker call as a boot step, turning a failure into a
// *BootError.
func (s *Sandbox) step(ctx context.Context, step string, args ...string) error {
	fmt.Fprintf(s.opts.Log, "fc-sandbox: %s: docker %s\n", step, firstWords(args))
	res, err := s.docker.run(ctx, nil, args...)
	if err != nil {
		return &BootError{Step: step, ExitCode: -1, Output: res.tail, Err: err}
	}
	if res.exit != 0 {
		return &BootError{Step: step, ExitCode: res.exit, Output: res.tail}
	}
	return nil
}

// stopBuild removes the builder, the proxy and the build networks. The run
// phase has no way out.
func (s *Sandbox) stopBuild(ctx context.Context) error {
	var errs []error
	if s.builder != "" {
		if _, err := s.docker.output(ctx, "buildx", "rm", "--force", s.builder); err != nil {
			errs = append(errs, err)
		} else {
			s.builder = ""
		}
	}
	if s.proxy != "" {
		if _, err := s.docker.output(ctx, "rm", "-f", s.proxy); err != nil {
			errs = append(errs, err)
		} else {
			s.proxy = ""
		}
	}
	var kept []string
	for _, n := range s.networks {
		if n == s.RunNetwork() {
			kept = append(kept, n)
			continue
		}
		if _, err := s.docker.output(ctx, "network", "rm", n); err != nil {
			errs = append(errs, err)
			kept = append(kept, n)
		}
	}
	s.networks = kept
	return errors.Join(errs...)
}

// RunNetwork is the internal network the app runs on.
func (s *Sandbox) RunNetwork() string { return s.project + "-run" }

// Project is the compose project name.
func (s *Sandbox) Project() string { return s.project }

// AppService is the service selected from the frozen compose model.
func (s *Sandbox) AppService() string { return s.app }

// Container returns the ID of service's container.
func (s *Sandbox) Container(ctx context.Context, service string) (string, error) {
	id, err := s.docker.output(ctx, s.compose("ps", "-q", service)...)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", fmt.Errorf("service %s has no running container", service)
	}
	return strings.Fields(id)[0], nil
}

// Exec runs args in service's container, without a TTY, and returns its
// output and exit code. err is for a call that could not run.
func (s *Sandbox) Exec(ctx context.Context, service string, args ...string) (output string, exit int, err error) {
	res, err := s.docker.run(ctx, nil, s.compose(append([]string{"exec", "-T", service}, args...)...)...)
	return res.tail, res.exit, err
}

// LogStart takes the lower bound for --since on the daemon, whose clock
// can differ from the runner's when Docker runs in a VM or on another host.
func (s *Sandbox) LogStart(ctx context.Context) (time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := s.docker.output(ctx, "info", "--format", "{{.SystemTime}}")
	if err != nil {
		return time.Time{}, fmt.Errorf("read Docker clock: %w", err)
	}
	start, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse Docker clock: %w", err)
	}
	return start, nil
}

// Logs returns what the app service wrote to its output since a time,
// without colour or service prefixes. The sweep reads it for error lines.
func (s *Sandbox) Logs(ctx context.Context, since time.Time) (string, error) {
	return s.docker.output(ctx, s.compose("logs", "--no-color", "--no-log-prefix", "--since", since.UTC().Format(time.RFC3339Nano), s.app)...)
}

// Password reads a test user's seeded fake password from the app
// container's environment. The value never goes to the log or an error.
func (s *Sandbox) Password(ctx context.Context, u contract.TestUser) (string, error) {
	id, err := s.Container(ctx, s.app)
	if err != nil {
		return "", err
	}
	raw, err := s.docker.output(ctx, "inspect", "--format", "{{json .Config.Env}}", id)
	if err != nil {
		return "", err
	}
	var env []string
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return "", fmt.Errorf("read the app container's environment: %w", err)
	}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == u.PasswordEnv && v != "" {
			return v, nil
		}
	}
	return "", fmt.Errorf("role %s: %s is not set in the %s container", u.Role, u.PasswordEnv, s.app)
}

// Close removes the containers, volumes, networks, builder and proxy. It is
// safe to call more than once.
func (s *Sandbox) Close(ctx context.Context) error {
	if s.docker == nil {
		return os.RemoveAll(s.stateDir) //nolint:wrapcheck // a temp dir path is its own context
	}
	// A run that was cancelled must still clean up, so removal ignores the
	// caller's cancellation and runs to its own time limit instead.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	var errs []error
	if err := s.stopBrowser(ctx); err != nil {
		errs = append(errs, err)
	}
	if err := s.stopGatewayContainer(ctx); err != nil {
		errs = append(errs, err)
	}
	if s.frozen != "" {
		if err := s.down(ctx); err != nil {
			errs = append(errs, err)
		} else {
			s.frozen = ""
		}
	}
	if err := s.stopBuild(ctx); err != nil {
		errs = append(errs, err)
	}
	if err := s.removeLabelled(ctx); err != nil {
		errs = append(errs, err)
	}
	if err := s.removeGatewayVolume(ctx); err != nil {
		errs = append(errs, err)
	}
	if s.mutationVolume != "" {
		if _, err := s.docker.output(ctx, "volume", "rm", "-f", s.mutationVolume); err != nil {
			errs = append(errs, err)
		} else {
			s.mutationVolume = ""
		}
	}
	if err := s.leave(ctx); err != nil {
		errs = append(errs, err)
	}
	// Whatever could not be removed stays listed, so a second Close retries it.
	var kept []string
	for _, n := range s.networks {
		if _, err := s.docker.output(ctx, "network", "rm", n); err != nil {
			errs = append(errs, err)
			kept = append(kept, n)
		}
	}
	s.networks = kept
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if err := os.RemoveAll(s.stateDir); err != nil {
		return fmt.Errorf("remove the sandbox state: %w", err)
	}
	return nil
}

// removeLabelled removes every container still labelled with the project.
// Close tracks most by name, but not a one-off such as the health probe:
// when a stopped run kills its `docker run --rm`, the container outlives
// the CLI and holds the run network open.
func (s *Sandbox) removeLabelled(ctx context.Context) error {
	if s.swept {
		return nil
	}
	out, err := s.docker.output(ctx, "ps", "-aq", "--filter", "label="+labelKey+"="+s.project)
	if err != nil {
		return fmt.Errorf("list the sandbox's containers: %w", err)
	}
	if ids := strings.Fields(out); len(ids) > 0 {
		if _, err := s.docker.output(ctx, append([]string{"rm", "-f", "-v"}, ids...)...); err != nil {
			return fmt.Errorf("remove the sandbox's containers: %w", err)
		}
	}
	s.swept = true
	return nil
}

// down removes the app's containers and volumes, then the images compose
// built for it: down keeps those, since the frozen model names each one.
func (s *Sandbox) down(ctx context.Context) error {
	if err := s.removeApp(ctx); err != nil {
		return err
	}
	if _, err := removeImages(ctx, s.docker, composeProjectLabel+"="+s.project); err != nil {
		return err
	}
	return nil
}

func (s *Sandbox) removeApp(ctx context.Context) error {
	res, err := s.docker.run(ctx, nil, s.compose("down", "-v", "--remove-orphans", "-t", "5")...)
	if err != nil {
		return fmt.Errorf("compose down: %w", err)
	}
	if res.exit != 0 {
		return fmt.Errorf("compose down: exit %d", res.exit)
	}
	return nil
}

// checkBuilder reads the buildkitd container buildx created. buildx creates
// it privileged with no runtime option, so only the network and the resource
// limits can be checked here, unlike checkContainer for the app's own.
func checkBuilder(raw []byte, network string) []string {
	var got []struct {
		HostConfig struct {
			Memory    int64
			CPUQuota  int64
			CPUPeriod int64
		}
		NetworkSettings struct {
			Networks map[string]any
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got) != 1 {
		return []string{"docker inspect did not return one container"}
	}
	c := got[0]
	var p []string
	check := func(ok bool, what string) {
		if !ok {
			p = append(p, what)
		}
	}
	check(c.HostConfig.Memory > 0, "has no memory limit")
	check(c.HostConfig.CPUQuota > 0 && c.HostConfig.CPUPeriod > 0, "has no cpu limit")
	nets := make([]string, 0, len(c.NetworkSettings.Networks))
	for n := range c.NetworkSettings.Networks {
		nets = append(nets, n)
	}
	check(slices.Equal(nets, []string{network}), "joins a network other than the build network")
	return p
}

// checkContainer reads one `docker inspect` result and lists every way the
// container falls short of the hardening the frozen model asked for.
func checkContainer(raw []byte, runNetwork string, limits Limits) []string {
	var got []struct {
		Name   string
		Config struct {
			User string
		}
		HostConfig struct {
			Privileged     bool
			CapAdd         []string
			CapDrop        []string
			ReadonlyRootfs bool
			SecurityOpt    []string
			NetworkMode    string
			PidMode        string
			IpcMode        string
			UsernsMode     string
			Devices        []any
			PortBindings   map[string]any
			Memory         int64
			NanoCpus       int64
			PidsLimit      int64
		}
		NetworkSettings struct {
			Networks map[string]any
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got) != 1 {
		return []string{"docker inspect did not return one container"}
	}
	c := got[0]
	h := c.HostConfig
	var p []string
	check := func(ok bool, what string) {
		if !ok {
			p = append(p, what)
		}
	}
	check(!isRoot(c.Config.User), "runs as root")
	check(!h.Privileged, "privileged")
	check(len(h.CapAdd) == 0, "adds capabilities")
	check(slices.Equal(h.CapDrop, []string{"ALL"}), "does not drop all capabilities")
	check(h.ReadonlyRootfs, "root filesystem is writable")
	check(slices.Contains(h.SecurityOpt, "no-new-privileges:true"), "no-new-privileges is off")
	check(h.PidMode == "" && h.UsernsMode == "", "shares a host namespace")
	check(h.IpcMode == "" || h.IpcMode == "private" || h.IpcMode == "none", "shares IPC")
	check(len(h.Devices) == 0, "has host devices")
	check(len(h.PortBindings) == 0, "publishes ports")
	check(h.Memory > 0 && h.NanoCpus > 0 && h.PidsLimit > 0 && h.PidsLimit <= limits.PIDs, "has no resource limits")
	nets := make([]string, 0, len(c.NetworkSettings.Networks))
	for n := range c.NetworkSettings.Networks {
		nets = append(nets, n)
	}
	check(slices.Equal(nets, []string{runNetwork}), "joins a network other than the run network")
	return p
}
