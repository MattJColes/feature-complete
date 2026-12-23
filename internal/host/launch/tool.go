package launch

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// ToolOptions configures a tool launch.
type ToolOptions struct {
	// Runner is the fc-runner binary in host mode. Empty finds it with
	// FindRunner.
	Runner string
	// Placement says where fc-runner runs. Nil works it out with Place
	// from Environ.
	Placement *Placement
	// Docker is the docker CLI container mode runs. Empty means "docker".
	Docker string
	// Mounts are folders outside the run folder the tool writes in, such
	// as fcx doctor's output folder. Container mode mounts them at their
	// own paths.
	Mounts []string
	// Environ is fcx's environment, filtered by BaseEnviron. Nil means
	// os.Environ().
	Environ []string
	// Args are fc-runner's command and flags. Tool adds --request.
	Args []string
	// Stdout and Stderr receive the runner's. Nil discards them.
	Stdout, Stderr io.Writer
	Stdin          io.Reader
}

// Tool writes the request into req.Workspace.Dir and runs fc-runner with
// opts.Args and --request, on the host or in the release image. The runner gets the base environment only: no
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
	placement, err := placementOf(opts.Placement, environ, false)
	if err != nil {
		return err
	}
	env := BaseEnviron(environ)
	if placement.Mode.Container() {
		env = containerEnviron(env)
	}
	tail := &tailBuffer{max: stderrTail}
	var logs io.Writer = tail
	if opts.Stderr != nil {
		logs = io.MultiWriter(opts.Stderr, tail)
	}
	args := append(append([]string{}, opts.Args...), "--request", reqPath)
	cmd, err := command(ctx, commandSpec{
		placement: placement, runner: opts.Runner, docker: opts.Docker,
		environ: environ, env: env, dir: req.Workspace.Dir, mounts: opts.Mounts, args: args, log: logs,
	})
	if err != nil {
		return err
	}
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = logs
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
