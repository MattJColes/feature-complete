package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// tailLines is how much of a failed step's output a boot_failed result
// keeps.
const tailLines = 200

// dockerCLI runs the docker command line with an environment fc-runner
// builds, never its own: no model credentials, a private DOCKER_CONFIG with
// no registry logins, and HOME pointing at a scratch directory.
type dockerCLI struct {
	bin string
	env []string
	dir string
	log io.Writer
}

// newDockerCLI builds the environment. environ is fc-runner's own; only the
// variables that say where the daemon is are taken from it.
func newDockerCLI(ctx context.Context, bin string, environ []string, stateDir, workDir string, log io.Writer) (*dockerCLI, error) {
	get := func(key string) string {
		for _, kv := range environ {
			if k, v, ok := strings.Cut(kv, "="); ok && k == key {
				return v
			}
		}
		return ""
	}
	userConfig := get("DOCKER_CONFIG")
	if userConfig == "" && get("HOME") != "" {
		userConfig = filepath.Join(get("HOME"), ".docker")
	}
	host := get("DOCKER_HOST")
	if host == "" {
		// A non-default context lives in the user's DOCKER_CONFIG, which the
		// sandbox does not use, so resolve it to a host first. The probe
		// gets only what docker needs to find the context, never fc-runner's
		// environment.
		cmd := exec.CommandContext(ctx, bin, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
		probe := []string{"PATH=" + get("PATH"), "HOME=" + get("HOME")}
		if userConfig != "" {
			probe = append(probe, "DOCKER_CONFIG="+userConfig)
		}
		for _, k := range []string{"DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
			if v := get(k); v != "" {
				probe = append(probe, k+"="+v)
			}
		}
		cmd.Env = probe
		out, err := cmd.Output()
		if err != nil {
			return nil, &UnavailableError{Err: fmt.Errorf("find the Docker daemon: %w", err)}
		}
		host = strings.TrimSpace(string(out))
	}
	config := filepath.Join(stateDir, "docker-config")
	home := filepath.Join(stateDir, "home")
	for _, d := range []string{config, home} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, fmt.Errorf("make %s: %w", d, err)
		}
	}
	// Keep plugins installed per user, such as compose in ~/.docker, findable.
	cfg := map[string]any{}
	if userConfig != "" {
		cfg["cliPluginsExtraDirs"] = []string{filepath.Join(userConfig, "cli-plugins")}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("write the docker config: %w", err)
	}
	if err := os.WriteFile(filepath.Join(config, "config.json"), b, 0o600); err != nil {
		return nil, fmt.Errorf("write the docker config: %w", err)
	}
	env := []string{
		"PATH=" + get("PATH"),
		"HOME=" + home,
		"DOCKER_CONFIG=" + config,
		"DOCKER_HOST=" + host,
		"COMPOSE_STATUS_STDOUT=1",
	}
	for _, k := range []string{"DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH", "TMPDIR"} {
		if v := get(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return &dockerCLI{bin: bin, env: env, dir: workDir, log: log}, nil
}

// result is what one docker call did.
type result struct {
	exit int
	tail string
}

// run runs docker with args, streams its output to the log and keeps the
// tail. A non-zero exit is a result, not an error; err is for a call that
// could not run at all.
func (d *dockerCLI) run(ctx context.Context, stdin io.Reader, args ...string) (result, error) {
	cmd := exec.CommandContext(ctx, d.bin, args...) //nolint:gosec // bin is the configured docker CLI and args are built by fc-runner
	cmd.Env = d.env
	cmd.Dir = d.dir
	cmd.Stdin = stdin
	tail := &lineTail{max: tailLines, w: d.log}
	cmd.Stdout = tail
	cmd.Stderr = tail
	err := cmd.Run()
	tail.flush()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return result{tail: tail.String()}, nil
	case errors.As(err, &exitErr):
		return result{exit: exitErr.ExitCode(), tail: tail.String()}, nil
	default:
		return result{exit: -1, tail: tail.String()}, fmt.Errorf("run docker %s: %w", firstWords(args), err)
	}
}

// capture runs docker quietly and keeps its output, stdout and stderr
// together, up to max bytes. A non-zero exit is a result, not an error.
func (d *dockerCLI) capture(ctx context.Context, max int, args ...string) (out []byte, truncated bool, exit int, err error) {
	cmd := exec.CommandContext(ctx, d.bin, args...) //nolint:gosec // as in run
	cmd.Env = d.env
	cmd.Dir = d.dir
	buf := &capped{max: max}
	cmd.Stdout = buf
	cmd.Stderr = buf
	err = cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return buf.buf.Bytes(), buf.truncated, 0, nil
	case errors.As(err, &exitErr):
		return buf.buf.Bytes(), buf.truncated, exitErr.ExitCode(), nil
	default:
		return buf.buf.Bytes(), buf.truncated, -1, fmt.Errorf("run docker %s: %w", firstWords(args), err)
	}
}

// outputCap bounds what output keeps of stdout and stderr, so a hostile
// PR's container cannot grow fc-runner's memory through the docker CLI.
const outputCap = 1 << 20

// output runs docker quietly and returns its stdout, failing on a non-zero
// exit. Both streams are capped.
func (d *dockerCLI) output(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, d.bin, args...) //nolint:gosec // as in run
	cmd.Env = d.env
	cmd.Dir = d.dir
	stdout := &capped{max: outputCap}
	stderr := &capped{max: outputCap}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", firstWords(args), err, strings.TrimSpace(stderr.buf.String()))
	}
	return strings.TrimSpace(stdout.buf.String()), nil
}

func firstWords(args []string) string {
	if len(args) > 3 {
		args = args[:3]
	}
	return strings.Join(args, " ")
}

// maxLineBytes bounds one line kept by lineTail, and so the partial line
// being built: untrusted build output can emit a line without a newline.
const maxLineBytes = 8 << 10

// lineTail copies output to w and keeps the last max lines.
type lineTail struct {
	mu      sync.Mutex
	max     int
	w       io.Writer
	lines   []string
	partial []byte
}

func (t *lineTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.w != nil {
		_, _ = t.w.Write(p)
	}
	t.partial = append(t.partial, p...)
	for {
		i := bytes.IndexByte(t.partial, '\n')
		if i < 0 {
			break
		}
		t.push(string(t.partial[:i]))
		t.partial = t.partial[i+1:]
	}
	if len(t.partial) > maxLineBytes {
		// Keep the end of an over-long line: the end of a failure says more
		// than its start, and the buffer must not grow without limit.
		t.partial = append(t.partial[:0], t.partial[len(t.partial)-maxLineBytes:]...)
	}
	return len(p), nil
}

func (t *lineTail) push(line string) {
	line = strings.TrimRight(line, "\r")
	if len(line) > maxLineBytes {
		line = line[:maxLineBytes]
	}
	t.lines = append(t.lines, line)
	if len(t.lines) > t.max {
		t.lines = t.lines[len(t.lines)-t.max:]
	}
}

func (t *lineTail) flush() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.partial) > 0 {
		if t.w != nil {
			_, _ = t.w.Write([]byte("\n"))
		}
		t.push(string(t.partial))
		t.partial = nil
	}
}

func (t *lineTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.lines, "\n")
}
