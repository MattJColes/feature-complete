package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/core/evidencelimits"
)

// Run runs args in a fresh container of service, made for this call alone
// from the frozen model and removed when it exits. args[0] is the program,
// run as the container's entrypoint, so no shell parses anything.
//
// The container is hardened like the app's and sits on the same internal
// network with the same volumes, as the app's own command line would. It
// never runs inside the app's running container, so a command cannot read
// or change the live app's processes, memory or scratch files, and nothing
// one command leaves behind outside a volume is there for the next. It
// carries the sandbox's labels, so Close and a later boot's reaper remove
// it if the call is cut off. An error means the command did not finish
// with an exit code or its output was too large for a complete transcript.
func (s *Sandbox) Run(ctx context.Context, service string, args ...string) (output string, exit int, err error) {
	if len(args) == 0 {
		return "", -1, errors.New("run a command: no program")
	}
	// compose splits --entrypoint into words, so a program it would split,
	// or read a quote or variable in, is refused rather than reinterpreted.
	if args[0] == "" || strings.ContainsAny(args[0], " \t\r\n'\"\\$`") {
		return "", -1, fmt.Errorf("run a command: program %q must be one word with no quotes, spaces or variables", args[0])
	}
	s.cliRuns++
	name := fmt.Sprintf("%s-cli-%d", s.project, s.cliRuns)
	flags := append([]string{"--rm", "--no-deps", "--name", name, "--entrypoint", args[0]}, s.labels()...)
	// A diagnostic tail cannot establish that text was absent from the output.
	cmd := s.inContainer(Command{Sub: "run", Flags: flags, Service: service, Args: args[1:]})
	limit := evidencelimits.DefaultCaps().Log
	data, truncated, exit, err := s.docker.capture(ctx, int(limit), cmd...)
	if ctx.Err() != nil {
		// The client was stopped, so --rm may not have run; the container
		// may still be going. Remove it now rather than leave it to Close.
		rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
		defer cancel()
		if _, rerr := s.docker.output(rmCtx, "rm", "-f", name); rerr != nil {
			fmt.Fprintf(s.opts.Log, "fc-sandbox: remove %s after its call was stopped: %v\n", name, rerr)
		}
	}
	if exit < 0 {
		if err == nil {
			err = errors.New("run a command: Docker client stopped without an exit code; transcript withheld")
		}
		return "", -1, err
	}
	if truncated {
		return "", -1, fmt.Errorf("run a command: output exceeded %d bytes; transcript withheld", limit)
	}
	return string(data), exit, err
}
