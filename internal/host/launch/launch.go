package launch

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
)

// File names inside the run directory.
const (
	RequestFile  = "run-request.json"
	ResultFile   = "run-result.json"
	EvidenceFile = "evidence/evidence.json"
)

// maxEventLine caps one NDJSON line. A default to tune: the largest example
// event is under 2 KiB, and criteria_proposed grows with the criteria.
const maxEventLine = 4 << 20

// stderrTail is how much of the runner's stderr a synthesised result keeps
// to explain itself.
const stderrTail = 4 << 10

// cleanupGrace is how long a runner fcx stopped has to remove its sandbox
// and exit before it is killed. A kill leaves the sandbox running until a
// later boot reaps it. A default to tune: removal usually takes seconds,
// and the runner's own limit on it is longer, at five minutes.
const cleanupGrace = 2 * time.Minute

// stopGently makes cancelling cmd's context ask the runner to stop with
// SIGTERM, which it handles by cleaning up, and kill it only once
// cleanupGrace has passed. Where a process cannot take SIGTERM, as on
// Windows, it is killed at once.
func stopGently(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			return cmd.Process.Kill() //nolint:wrapcheck // exec reports it as the cancel error
		}
		return nil
	}
	cmd.WaitDelay = cleanupGrace
}

// ErrInterrupted is Launch's error when its context was cancelled, as one
// Ctrl-C cancels fcx's, and the runner stopped without writing a result.
// Nothing is synthesised: the run's durable state is left as it is, so the
// next launch with the same request resumes it.
var ErrInterrupted = errors.New("the run was interrupted before fc-runner wrote a result")

// ErrCrashed is Launch's error when fc-runner died after its run began,
// from a panic or a signal fcx did not send, without writing a result.
// Nothing is synthesised: the run's durable state holds what finished, so
// the next launch with the same request resumes it. A run that keeps
// crashing reaches the runner's recovery limit, which the runner reports
// as its own failure, and that does get a not_runnable result.
var ErrCrashed = errors.New("fc-runner crashed before it wrote a result")

// ErrRemoteDisconnected means the Docker client failed and the remote
// runner may still be using the shared workspace.
var ErrRemoteDisconnected = errors.New("lost contact with the remote runner")

// exitRunnerFailed is the code fc-runner exits with when it reports its own
// failure, the recovery limit included. A Go panic exits 2, and a signal
// such as the out-of-memory killer's leaves no code.
const exitRunnerFailed = 3

// Options configures one launch.
type Options struct {
	// Runner is the fc-runner binary in host mode. Empty finds it with
	// FindRunner.
	Runner string
	// Placement says where fc-runner runs. Nil works it out with Place
	// from Environ.
	Placement *Placement
	// Docker is the docker CLI container mode runs. Empty means "docker".
	Docker string
	// AWSCredentials resolves the keys a bedrock run gets in container
	// mode. Nil means HostAWS.
	AWSCredentials func(context.Context) (AWSKeys, error)
	// Environ is fcx's environment, filtered by Environ before the runner
	// sees it. Nil means os.Environ().
	Environ []string
	// OnEvent is called with each event, in order, after it is checked.
	OnEvent func(contract.Event)
	// Stderr receives the runner's stderr, its logs. Nil discards them.
	Stderr io.Writer
}

// Outcome is what a launch produced.
type Outcome struct {
	Result *contract.Result
	// Synthesised is true when fcx wrote the result because the runner
	// failed without one.
	Synthesised bool
	// Detail says why a synthesised result is not_runnable, redacted.
	Detail string
}

// FindRunner looks for fc-runner next to the running fcx, then on PATH.
func FindRunner() (string, error) {
	if self, err := os.Executable(); err == nil {
		near := filepath.Join(filepath.Dir(self), "fc-runner")
		if info, err := os.Stat(near); err == nil && !info.IsDir() {
			return near, nil
		}
	}
	path, err := exec.LookPath("fc-runner")
	if err != nil {
		return "", fmt.Errorf("fc-runner not found next to fcx or on PATH: %w", err)
	}
	return path, nil
}

// Launch writes the request into req.Workspace.Dir, starts fc-runner with an
// allowlisted environment, checks every event it streams and reads its
// result. A runner that fails without a result gives a synthesised
// not_runnable result with reason sandbox_unavailable, unless ctx was
// cancelled, when the error is ErrInterrupted, or the runner crashed after
// its run began, when the error is ErrCrashed. Neither writes anything, so
// the next launch resumes the run. A broken stream or an invalid result is
// an error: fcx cannot trust that run.
func Launch(ctx context.Context, req contract.Request, opts Options) (*Outcome, error) {
	v, err := contract.NewValidator()
	if err != nil {
		return nil, err
	}
	started := time.Now().UTC()
	ran, err := start(ctx, v, req, opts, "run")
	var unavailable *unavailableError
	if errors.As(err, &unavailable) {
		if ctx.Err() != nil {
			return nil, ErrInterrupted
		}
		return synthesise(v, req, started, unavailable.detail)
	}
	if err != nil {
		return nil, err
	}
	if ran.streamErr != nil {
		return nil, ran.streamErr
	}
	dir := req.Workspace.Dir
	raw, readErr := os.ReadFile(filepath.Join(dir, ResultFile)) //nolint:gosec // inside the run directory fcx made
	switch {
	case errors.Is(readErr, os.ErrNotExist) && ctx.Err() != nil:
		return nil, ErrInterrupted
	case errors.Is(readErr, os.ErrNotExist) && ran.begun && crashed(ran.waitErr):
		return nil, fmt.Errorf("%w (%w)", ErrCrashed, ran.waitErr)
	case errors.Is(readErr, os.ErrNotExist) && ran.waitErr != nil:
		return synthesise(v, req, started,
			fmt.Sprintf("fc-runner failed without a result (%v): %s", ran.waitErr, ran.tail))
	case errors.Is(readErr, os.ErrNotExist):
		return nil, fmt.Errorf("fc-runner exited 0 without writing %s", ResultFile)
	case readErr != nil:
		return nil, fmt.Errorf("read %s: %w", ResultFile, readErr)
	}
	result, err := readResult(v, raw, req.RunKey)
	if err != nil {
		return nil, err
	}
	return &Outcome{Result: result}, nil
}

// CriteriaOutcome is what the intent stage decided for fcx criteria.
type CriteriaOutcome struct {
	Criteria []contract.Criterion
	// Warnings are the stage's warnings, such as infra_not_verified.
	Warnings []contract.Warning
	// Skipped is true when intake found nothing to run, for Reason. A full
	// run would end not_applicable.
	Skipped bool
	Reason  string
}

// Criteria writes the request into req.Workspace.Dir and starts `fc-runner
// criteria` with the same allowlisted environment as a run. It checks every
// event as Launch does and collects the intent stage's answer from them.
// Nothing is synthesised: a runner that fails, or ends without finishing
// the stage, is an error naming the end of its stderr, redacted. A runner
// fcx could not find or start is an error that matches
// ErrRunnerUnavailable.
func Criteria(ctx context.Context, req contract.Request, opts Options) (*CriteriaOutcome, error) {
	v, err := contract.NewValidator()
	if err != nil {
		return nil, err
	}
	out := &CriteriaOutcome{}
	var finished *contract.StageFinished
	onEvent := opts.OnEvent
	opts.OnEvent = func(e contract.Event) {
		switch d := e.Data.(type) {
		case *contract.CriteriaProposed:
			out.Criteria = d.Criteria
		case *contract.WarningRaised:
			out.Warnings = append(out.Warnings, contract.Warning{Code: d.Code, Message: d.Message})
		case *contract.StageFinished:
			if d.Stage == contract.StageIntent {
				finished = d
			}
		}
		if onEvent != nil {
			onEvent(e)
		}
	}
	ran, err := start(ctx, v, req, opts, "criteria")
	var unavailable *unavailableError
	if errors.As(err, &unavailable) {
		return nil, &unavailableError{detail: redact.Redact(unavailable.detail, nil)}
	}
	if err != nil {
		return nil, err
	}
	if ran.streamErr != nil {
		return nil, ran.streamErr
	}
	switch {
	case ran.waitErr != nil:
		return nil, fmt.Errorf("fc-runner criteria failed (%w): %s", ran.waitErr, redact.Redact(ran.tail, nil))
	case finished == nil:
		return nil, errors.New("fc-runner criteria exited without finishing the intent stage")
	case finished.Outcome == "failed":
		return nil, fmt.Errorf("the intent stage failed: %s", redact.Redact(finished.Reason, nil))
	case finished.Outcome == "skipped":
		out.Skipped, out.Reason = true, finished.Reason
	}
	return out, nil
}

// ran is how a runner process ended.
type ran struct {
	streamErr, waitErr error
	// tail is the end of its stderr, unredacted.
	tail string
	// begun is true once the runner said run_started: its durable state is
	// open and the run under way.
	begun bool
}

// crashed is true when the runner died rather than reported a failure: a
// panic's exit 2, or a signal.
func crashed(waitErr error) bool {
	var exit *exec.ExitError
	return errors.As(waitErr, &exit) && exit.ExitCode() != exitRunnerFailed
}

// ErrRunnerUnavailable matches the error Criteria returns when fcx could not
// find or start fc-runner. A run in that state ends not_runnable with reason
// sandbox_unavailable, so fcx criteria exits as fcx verify does.
var ErrRunnerUnavailable = errors.New("fc-runner is unavailable")

// unavailableError is a runner fcx could not find or start.
type unavailableError struct{ detail string }

func (e *unavailableError) Error() string { return e.detail }

func (e *unavailableError) Is(target error) bool { return target == ErrRunnerUnavailable }

// start writes the request, starts `fc-runner <sub> --request` with the
// allowlisted environment, on the host or in the release image, checks
// every event it streams and waits for it.
func start(ctx context.Context, v *contract.Validator, req contract.Request, opts Options, sub string) (ran, error) {
	dir := req.Workspace.Dir
	if !filepath.IsAbs(dir) {
		return ran{}, fmt.Errorf("workspace dir %q is not absolute", dir)
	}
	reqPath, err := writeRequest(v, dir, req)
	if err != nil {
		return ran{}, err
	}
	provider, err := providerOf(req)
	if err != nil {
		return ran{}, err
	}
	environ := opts.Environ
	if environ == nil {
		environ = os.Environ()
	}
	placement, err := placementOf(opts.Placement, environ, sub == "criteria")
	if err != nil {
		return ran{}, err
	}
	env, err := Environ(provider, environ)
	if err != nil {
		return ran{}, err
	}
	if placement.Mode.Container() {
		env = containerEnviron(env)
		if provider == "bedrock" {
			resolve := opts.AWSCredentials
			if resolve == nil {
				resolve = HostAWS
			}
			keys, err := resolve(ctx)
			if err != nil {
				return ran{}, fmt.Errorf("resolve AWS credentials on the host for fc-runner's container: %w", err)
			}
			env = withAWSKeys(env, keys)
		}
	}
	tail := &tailBuffer{max: stderrTail}
	var logs io.Writer = tail
	if opts.Stderr != nil {
		logs = io.MultiWriter(opts.Stderr, tail)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd, err := command(ctx, commandSpec{
		placement: placement, runner: opts.Runner, docker: opts.Docker,
		environ: environ, env: env, dir: dir, args: []string{sub, "--request", reqPath}, log: logs,
	})
	if err != nil {
		return ran{}, err
	}
	cmd.Stderr = logs
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ran{}, fmt.Errorf("fc-runner stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return ran{}, &unavailableError{detail: fmt.Sprintf("start %s: %v", cmd.Path, err)}
	}
	var begun bool
	streamErr := readEvents(v, stdout, req.RunKey, func(e contract.Event) {
		if e.Type == contract.EventRunStarted {
			begun = true
		}
		if opts.OnEvent != nil {
			opts.OnEvent(e)
		}
	})
	if streamErr != nil {
		cancel() // stop a runner whose stream fcx can no longer trust
		_, _ = io.Copy(io.Discard, stdout)
	}
	waitErr := cmd.Wait()
	// Docker exits 125 on transport failure, even if the runner has started
	// but its first event never arrived. Do not synthesise a competing result.
	var exit *exec.ExitError
	if placement.Mode == ModeRemote && errors.As(waitErr, &exit) && (exit.ExitCode() == 125 || exit.ExitCode() == -1) {
		return ran{}, errors.Join(fmt.Errorf("%w: %w", ErrRemoteDisconnected, waitErr), streamErr)
	}
	return ran{streamErr: streamErr, waitErr: waitErr, tail: tail.String(), begun: begun}, nil
}

// placementOf is p, or the placement Place works out from environ.
func placementOf(p *Placement, environ []string, noBoot bool) (Placement, error) {
	if p != nil {
		return *p, nil
	}
	if noBoot {
		return PlaceWithoutBoot(runtime.GOOS, buildinfo.Version(), lookup(environ))
	}
	return Place(runtime.GOOS, buildinfo.Version(), lookup(environ))
}

// commandSpec is what command needs.
type commandSpec struct {
	placement      Placement
	runner, docker string
	// environ is fcx's environment; env is the runner's, allowlisted.
	environ, env []string
	dir          string
	// mounts are folders besides dir the runner writes in.
	mounts []string
	args   []string
	// log receives what fcx does before the runner starts, such as a pull.
	log io.Writer
}

// command is the command that starts fc-runner with s.args: the binary on
// the host, or the release image in container mode. A runner fcx cannot
// find, or a Docker it cannot use, is an *unavailableError.
func command(ctx context.Context, s commandSpec) (*exec.Cmd, error) {
	if s.placement.Mode.Container() {
		docker := s.docker
		if docker == "" {
			docker = "docker"
		}
		return containerCommand(ctx, containerSpec{
			remote: s.placement.Mode == ModeRemote, image: s.placement.Image, docker: docker, environ: s.environ, env: s.env,
			dir: s.dir, mounts: s.mounts, args: s.args, log: s.log,
		})
	}
	runner := s.runner
	if runner == "" {
		var err error
		if runner, err = FindRunner(); err != nil {
			return nil, &unavailableError{detail: err.Error()}
		}
	}
	cmd := exec.CommandContext(ctx, runner, s.args...) //nolint:gosec // our own runner binary, arguments fcx built
	cmd.Env = s.env
	cmd.Dir = s.dir
	stopGently(cmd)
	return cmd, nil
}

// writeRequest checks req against the schema and writes it, so the runner
// never sees a request fcx would not accept.
func writeRequest(v *contract.Validator, dir string, req contract.Request) (string, error) {
	raw, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode request: %w", err)
	}
	if err := v.Validate(contract.KindRequest, raw); err != nil {
		return "", fmt.Errorf("refusing to write an invalid run request: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("run directory: %w", err)
	}
	path := filepath.Join(dir, RequestFile)
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("write request: %w", err)
	}
	return path, nil
}

// providerOf is the effective model provider: the request's choice after
// flags, else the manifest's.
func providerOf(req contract.Request) (string, error) {
	if req.Model != nil && req.Model.Provider != "" {
		return req.Model.Provider, nil
	}
	if req.Manifest.Model != nil && req.Manifest.Model.Provider != "" {
		return req.Manifest.Model.Provider, nil
	}
	return "", errors.New("the request names no model provider")
}

// readEvents checks each stdout line: valid JSON against the event schema,
// this run's key, and a seq one more than the last, starting at 0.
func readEvents(v *contract.Validator, r io.Reader, runKey string, onEvent func(contract.Event)) error {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64<<10), maxEventLine)
	var last int64
	var seen bool
	for n := 1; s.Scan(); n++ {
		line := s.Bytes()
		if err := v.Validate(contract.KindEvent, line); err != nil {
			return fmt.Errorf("fc-runner stdout line %d is not a valid event (%s): %q",
				n, strings.Join(contract.Problems(err), "; "), clip(line))
		}
		var e contract.Event
		if err := json.Unmarshal(line, &e); err != nil {
			return fmt.Errorf("fc-runner stdout line %d: %w", n, err)
		}
		if !sameRun(e.RunKey, runKey) {
			return fmt.Errorf("fc-runner stdout line %d is for run key %q, not %q", n, e.RunKey, runKey)
		}
		want := int64(0)
		if seen {
			want = last + 1
		}
		if e.Seq != want {
			return fmt.Errorf("fc-runner stdout line %d has seq %d, want %d", n, e.Seq, want)
		}
		seen, last = true, e.Seq
		if onEvent != nil {
			onEvent(e)
		}
	}
	if err := s.Err(); err != nil {
		return fmt.Errorf("read fc-runner stdout: %w", err)
	}
	return nil
}

// sameRun accepts the request's key, or that key restarted as <key>/r/<n>.
func sameRun(got, want string) bool {
	return got == want || strings.HasPrefix(got, want+"/r/")
}

func clip(b []byte) string {
	const max = 200
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return string(b)
}

// readResult checks the result against the schema, which refuses another
// contract major, and against this run's key.
func readResult(v *contract.Validator, raw []byte, runKey string) (*contract.Result, error) {
	if err := v.Validate(contract.KindResult, raw); err != nil {
		return nil, fmt.Errorf("%s is invalid: %w", ResultFile, err)
	}
	var r contract.Result
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("decode %s: %w", ResultFile, err)
	}
	if !sameRun(r.RunKey, runKey) {
		return nil, fmt.Errorf("%s is for run key %q, not %q", ResultFile, r.RunKey, runKey)
	}
	return &r, nil
}

// synthesise writes a not_runnable result with reason sandbox_unavailable,
// and an empty evidence index beside it, for a runner that never wrote its
// own. The verdict comes from the rules, as every verdict does.
func synthesise(v *contract.Validator, req contract.Request, started time.Time, detail string) (*Outcome, error) {
	run, err := verdict.RunRule(verdict.RunInput{Reason: "sandbox_unavailable"})
	if err != nil {
		return nil, err
	}
	gate, err := verdict.Gate(run.Verdict, "")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	r := &contract.Result{
		ContractVersion: contract.Version,
		RulesVersion:    verdict.RulesVersion,
		RunKey:          req.RunKey,
		RunnerVersion:   "unknown",
		StartedAt:       started,
		FinishedAt:      now,
		Verdict:         run.Verdict,
		VerdictRule:     string(run.Rule),
		Reason:          run.Reason,
		Gate:            gate,
		Criteria:        []contract.CriterionResult{},
		Findings:        []contract.Finding{},
		EvidenceIndex:   EvidenceFile,
	}
	index := map[string]any{
		"schema_version": "1.0", "run_key": req.RunKey,
		"created_at": now.Format(time.RFC3339), "items": []any{},
	}
	result, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", ResultFile, err)
	}
	if err := v.Validate(contract.KindResult, result); err != nil {
		return nil, fmt.Errorf("fcx %s built an invalid result: %w", buildinfo.Version(), err)
	}
	evidence, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", EvidenceFile, err)
	}
	for name, raw := range map[string][]byte{ResultFile: result, EvidenceFile: evidence} {
		path := filepath.Join(req.Workspace.Dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("write %s: %w", name, err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			return nil, fmt.Errorf("write %s: %w", name, err)
		}
	}
	return &Outcome{Result: r, Synthesised: true, Detail: redact.Redact(detail, nil)}, nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}
