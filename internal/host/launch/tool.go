package launch

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// ToolOptions configures a tool launch.
type ToolOptions struct {
	// Runner is the fc-runner binary. Empty finds it with FindRunner.
	Runner string
	// Environ is fcx's environment, filtered by BaseEnviron. Nil means
	// os.Environ().
	Environ []string
	// Args are fc-runner's command and flags. Tool adds --request.
	Args []string
	// Stdout and Stderr receive the runner's. Nil discards them.
	Stdout, Stderr io.Writer
}

// Tool writes the request into req.Workspace.Dir and runs fc-runner with
// opts.Args and --request. The runner gets the base environment only: no
// model credential, forge token or store credential, since a tool boots the
// app but calls no model. map init and doctor are tools. A runner that
// exits non-zero is an error that ends with its last words.
func Tool(ctx context.Context, req contract.Request, opts ToolOptions) error {
	v, err := contract.NewValidator()
	if err != nil {
		return err
	}
	reqPath, err := writeRequest(v, req.Workspace.Dir, req)
	if err != nil {
		return err
	}
	environ := opts.Environ
	if environ == nil {
		environ = os.Environ()
	}
	runner := opts.Runner
	if runner == "" {
		if runner, err = FindRunner(); err != nil {
			return err
		}
	}
	args := append(append([]string{}, opts.Args...), "--request", reqPath)
	cmd := exec.CommandContext(ctx, runner, args...) //nolint:gosec // our own runner binary, arguments fcx built
	cmd.Env = BaseEnviron(environ)
	cmd.Dir = req.Workspace.Dir
	cmd.WaitDelay = waitDelay
	cmd.Stdout = opts.Stdout
	tail := &tailBuffer{max: stderrTail}
	cmd.Stderr = tail
	if opts.Stderr != nil {
		cmd.Stderr = io.MultiWriter(opts.Stderr, tail)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("fc-runner %s failed (%w): %s", args[0], err, lastWords(tail.String()))
	}
	return nil
}

// lastWords is the last non-empty line of a runner's stderr, redacted.
func lastWords(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return redact.Redact(strings.TrimSpace(lines[len(lines)-1]), nil)
}

// BaseEnviron is the environment a tool starts with: the entries of
// environ that baseEnv allows, in their original order.
func BaseEnviron(environ []string) []string {
	var out []string
	for _, kv := range environ {
		name, _, ok := strings.Cut(kv, "=")
		if ok && name != "" && permitted(name, baseEnv()) {
			out = append(out, kv)
		}
	}
	return out
}
