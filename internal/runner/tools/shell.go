package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/injection"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// CommandRunner runs one command in a fresh container of a sandbox
// service, never in a running one. *sandbox.Sandbox is one.
type CommandRunner interface {
	Run(ctx context.Context, service string, args ...string) (output string, exit int, err error)
}

// Shell runs one command in a fresh container of a named sandbox service
// and records the transcript.
type Shell struct{}

type shellInput struct {
	Service string   `json:"service"`
	Command []string `json:"command"`
}

// Spec describes the tool to the model.
func (Shell) Spec() model.Tool {
	return model.Tool{
		Name:        "shell",
		Description: "Run one command, such as the app's command line tool, in a fresh container of the named service, and record the transcript as evidence. Each call gets its own container, which shares the app's network and volumes but not its running processes or scratch files, and is removed when the command exits. command is the program and its arguments; no shell parses it.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["service", "command"],
  "properties": {
    "service": {"type": "string", "minLength": 1},
    "command": {"type": "array", "minItems": 1, "items": {"type": "string"}}
  }
}`),
	}
}

// Class is always unsafe: a command can change anything.
func (Shell) Class(json.RawMessage) runtime.Class { return runtime.Unsafe }

// Call runs the command in a fresh container of a service the manifest
// names.
func (Shell) Call(ctx context.Context, env *Env, call Call) (Result, error) {
	var in shellInput
	if r, ok := decode(call.Input, &in); !ok {
		return r, nil
	}
	if env.Shell == nil {
		return failed("the shell tool is off: the manifest does not turn on surfaces.cli"), nil
	}
	if !slices.Contains(env.Services, in.Service) {
		return failed("service %q is not one the shell tool may use: %s", in.Service, strings.Join(env.Services, ", ")), nil
	}
	if len(in.Command) == 0 {
		return failed("command is empty"), nil
	}
	out, exit, err := env.Shell.Run(ctx, in.Service, in.Command...)
	if err != nil && exit <= 0 {
		return failed("the command could not run: %s", env.redact(err.Error())), nil
	}
	// Keep the command on one line so arguments cannot become recorded output.
	command := strings.NewReplacer("\r", "\\r", "\n", "\\n").Replace(strings.Join(in.Command, " "))
	transcript := fmt.Sprintf("$ %s\n%s\n[exit %d]\n", command, out, exit)
	meta := env.meta(contract.EvidenceLog, "transcript", "text/plain", "shell",
		fmt.Sprintf("%s in %s exited %d", in.Command[0], in.Service, exit))
	item, note, werr := env.record(ctx, env.rel(call, "shell.txt"), []byte(transcript), meta, "the transcript")
	if werr != nil {
		return Result{}, fmt.Errorf("shell: record the transcript: %w", werr)
	}
	shown, cut := shownOf(item, env.redact(out))
	content := fmt.Sprintf("%s\nexit %d\n%s%s", note, exit, injection.Wrap(injection.Log, shown), cut)
	return Result{Content: content, Items: kept(item)}, nil
}
