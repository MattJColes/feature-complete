package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/gateway"
)

// Caps on the fake files read from the checkout. Defaults to tune.
const (
	maxFakeFile  = 1 << 20
	maxFakeFiles = 200
)

// gatewayCADirInContainer is where the gateway writes its CA certificate:
// the CA volume, mounted read-write in the gateway alone.
const gatewayCADirInContainer = "/fc-ca"

// gatewayWait bounds how long the gateway may take to listen. A default
// to tune.
const gatewayWait = 30 * time.Second

// gatewayVolumeName is the CA volume of this sandbox.
func (s *Sandbox) gatewayVolumeName() string { return s.project + "-gateway-ca" }

// gatewayEnv is what the frozen model gives each service to reach the
// gateway.
func (s *Sandbox) gatewayEnv() *GatewayEnv {
	return &GatewayEnv{Proxy: fmt.Sprintf("http://%s:%d", gateway.Alias, gateway.Port), CAVolume: s.gatewayVolumeName()}
}

// Gateway is the control client of the sandbox's gateway, nil before boot
// has started it.
func (s *Sandbox) Gateway() *gateway.Client { return s.gw }

// readFakes reads every fc/fakes/<host>.yml in the checkout ws, through an
// os.Root so a link cannot lead out of it. Other files in the folder are
// skipped, but a .yaml file is refused, since it looks like a fake file and
// would never answer.
func readFakes(ws string, v *contract.Validator) ([]deps.FakeFile, error) {
	root, err := os.OpenRoot(ws)
	if err != nil {
		return nil, fmt.Errorf("open the checkout: %w", err)
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), deps.FakesDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", deps.FakesDir, err)
	}
	var files []deps.FakeFile
	for _, e := range entries {
		name := path.Join(deps.FakesDir, e.Name())
		switch {
		case strings.HasSuffix(e.Name(), ".yaml"):
			return nil, fmt.Errorf("%s: a fake file's name ends in .yml", name)
		case !strings.HasSuffix(e.Name(), ".yml"):
			continue
		}
		if len(files) == maxFakeFiles {
			return nil, fmt.Errorf("%s holds more than %d fake files", deps.FakesDir, maxFakeFiles)
		}
		raw, err := readCappedFile(root, name)
		if err != nil {
			return nil, err
		}
		f, err := deps.ParseFakeFile(name, raw, v)
		if err != nil {
			return nil, err //nolint:wrapcheck // it names the file
		}
		files = append(files, f)
	}
	slices.SortFunc(files, func(a, b deps.FakeFile) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

func readCappedFile(root *os.Root, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxFakeFile+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(raw) > maxFakeFile {
		return nil, fmt.Errorf("%s is over %d bytes", name, maxFakeFile)
	}
	return raw, nil
}

// startGateway reads the head's fake files, then starts fc-gateway on the
// run network, hardened like every helper, with the CA volume as its only
// writable folder and the control token in its environment. It loads the
// fake files over the control path. The gateway has no other network, so
// it has no route out.
func (s *Sandbox) startGateway(ctx context.Context) error {
	v, err := contract.NewValidator()
	if err != nil {
		return fmt.Errorf("start the gateway: %w", err)
	}
	files, err := readFakes(s.opts.Workspace, v)
	if err != nil {
		return &BootError{Step: StepStart, ExitCode: -1, Err: fmt.Errorf("fake files: %w", err)}
	}
	unavailable := func(what string, err error) error {
		return &UnavailableError{Err: fmt.Errorf("%s: %w", what, err)}
	}
	vol := s.gatewayVolumeName()
	if _, err := s.docker.output(ctx, append(append([]string{"volume", "create"}, s.labels()...), vol)...); err != nil {
		return unavailable("create the gateway's CA volume", err)
	}
	s.gatewayVolume = vol
	token, err := randomToken()
	if err != nil {
		return unavailable("make the gateway's token", err)
	}
	name := s.project + "-gateway"
	args := []string{"create", "--name", name, "--network", s.RunNetwork(), "--network-alias", gateway.Alias}
	args = append(args, helperArgs(s.runtime)...)
	args = append(args, "-v", vol+":"+gatewayCADirInContainer, "-e", gateway.TokenEnv+"="+token)
	args = append(args, s.labels()...)
	args = append(args, s.helper, "sandbox-gateway", "--ca-dir", gatewayCADirInContainer)
	if _, err := s.docker.output(ctx, args...); err != nil {
		return unavailable("create the gateway container", err)
	}
	s.gateway = name
	raw, err := s.docker.output(ctx, "inspect", name)
	if err != nil {
		return unavailable("inspect the gateway container", err)
	}
	if problems := checkContainer([]byte(raw), s.RunNetwork(), s.opts.Limits); len(problems) > 0 {
		return unavailable("the gateway container is not hardened", errors.New(strings.Join(problems, "; ")))
	}
	if _, err := s.docker.output(ctx, "start", name); err != nil {
		return unavailable("start the gateway", err)
	}
	ip, err := s.docker.output(ctx, "inspect", "--format",
		"{{with index .NetworkSettings.Networks \""+s.RunNetwork()+"\"}}{{.IPAddress}}{{end}}", name)
	if err != nil {
		return unavailable("find the gateway's address", err)
	}
	addr, err := runNetworkAddr(ip, fmt.Sprint(gateway.Port))
	if err != nil {
		return unavailable("find the gateway's address", err)
	}
	if err := s.waitGateway(ctx, addr, gatewayWait); err != nil {
		return &UnavailableError{Err: err}
	}
	s.gw = &gateway.Client{Base: "http://" + addr, Token: token}
	if err := s.gw.LoadFakes(ctx, files); err != nil {
		return unavailable("load the fake files", err)
	}
	if a := s.opts.Manifest.Auth; a != nil && a.Provider != nil {
		s.tokens, err = s.gw.Provider(ctx, *a)
		if err != nil {
			return unavailable("configure the test provider", err)
		}
	}
	if serve := s.opts.ServeMisses; serve != nil {
		if err := s.gw.EnableSynthesis(ctx); err != nil {
			return unavailable("enable synthesis", err)
		}
		poll, cancel := context.WithCancel(context.WithoutCancel(ctx))
		s.stopMisses = cancel
		s.missesDone = make(chan error, 1)
		go func(gw *gateway.Client) { s.missesDone <- serve(poll, gw) }(s.gw)
	}
	if len(files) > 0 {
		fmt.Fprintf(s.opts.Log, "fc-sandbox: the gateway answers from %d fake files\n", len(files))
	}
	return nil
}

func (s *Sandbox) waitGateway(ctx context.Context, addr string, timeout time.Duration) error {
	err := waitListening(ctx, addr, timeout)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("wait for the gateway: %w", err)
	}
	return fmt.Errorf("could not reach the gateway (%s): %w", s.gatewayState(ctx), err)
}

// A dial timeout alone says nothing about whether the gateway started.
// Report only known states and the helper's own marker, never raw Docker
// output. The two commands share a short timeout, a default to tune.
func (s *Sandbox) gatewayState(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	state, cut, exit, err := s.docker.capture(ctx, 128, "inspect", "--format", "{{.State.Status}}", s.gateway)
	if err != nil || cut || exit != 0 {
		return "container state unavailable"
	}
	switch status := strings.TrimSpace(string(state)); status {
	case "running":
	case "created", "paused", "restarting", "removing", "exited", "dead":
		return "container " + status
	default:
		return "container state unavailable"
	}
	logs, cut, exit, err := s.docker.capture(ctx, 4096, "logs", "--tail", "10", s.gateway)
	if err != nil || cut || exit != 0 {
		return "container running, logs unavailable"
	}
	for line := range strings.SplitSeq(string(logs), "\n") {
		if line == fmt.Sprintf("fc-gateway: listening on [::]:%d", gateway.Port) || line == fmt.Sprintf("fc-gateway: listening on 0.0.0.0:%d", gateway.Port) {
			return "container running, reported listening"
		}
	}
	return "container running, no listening message"
}

// stopGatewayContainer removes the gateway. Its volume goes later, once
// the services that mount it are gone.
func (s *Sandbox) stopGatewayContainer(ctx context.Context) error {
	var pollErr error
	if s.stopMisses != nil {
		s.stopMisses()
		pollErr = <-s.missesDone
		s.stopMisses = nil
	}
	if s.gateway == "" {
		return nil
	}
	if _, err := s.docker.output(ctx, "rm", "-f", s.gateway); err != nil {
		return err
	}
	s.gateway, s.gw = "", nil
	return pollErr
}

// removeGatewayVolume removes the CA volume.
func (s *Sandbox) removeGatewayVolume(ctx context.Context) error {
	if s.gatewayVolume == "" {
		return nil
	}
	if _, err := s.docker.output(ctx, "volume", "rm", "-f", s.gatewayVolume); err != nil {
		return err
	}
	s.gatewayVolume = ""
	return nil
}

// refusedReadWait bounds reading the gateway's log after a failed boot.
const refusedReadWait = 5 * time.Second

// refusedOutside names the hosts the gateway answered with nothing so far,
// in the order the app first called them. Trouble reading the log is
// logged, not returned: the boot's own failure is the error that matters.
func (s *Sandbox) refusedOutside(ctx context.Context) []string {
	if s.gw == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refusedReadWait)
	defer cancel()
	calls, _, err := s.gw.Calls(ctx, 0)
	if err != nil {
		fmt.Fprintf(s.opts.Log, "fc-sandbox: read the gateway's log: %v\n", err)
		return nil
	}
	var hosts []string
	for _, c := range calls {
		if c.AnsweredBy != deps.AnsweredFake && !slices.Contains(hosts, c.Host) {
			hosts = append(hosts, c.Host)
		}
	}
	return hosts
}
