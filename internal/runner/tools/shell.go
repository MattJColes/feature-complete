package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/injection"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Execer runs a command in a sandbox container. *sandbox.Sandbox is one.
type Execer interface {
	Exec(ctx context.Context, service string, args ...string) (output string, exit int, err error)
}

// Shell runs one command in a named sandbox container and records the
// transcript.
type Shell struct{}

type shellInput struct {
	Service string   `json:"service"`
	Command []string `json:"command"`
}

// Spec describes the tool to the model.
func (Shell) Spec() model.Tool {
	return model.Tool{
		Name:        "shell",
		Description: "Run one command in a container of the app, such as its command line tool, and record the transcript as evidence. command is the program and its arguments; no shell parses it.",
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

// Call runs the command in a container the manifest names.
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
	out, exit, err := env.Shell.Exec(ctx, in.Service, in.Command...)
	if err != nil && exit <= 0 {
		return failed("the command could not run: %v", err), nil
	}
	transcript := fmt.Sprintf("$ %s\n%s\n[exit %d]\n", strings.Join(in.Command, " "), out, exit)
	meta := env.meta(contract.EvidenceLog, "transcript", "text/plain", "shell",
		fmt.Sprintf("%s in %s exited %d", in.Command[0], in.Service, exit))
	item, werr := env.Evidence.Write(ctx, env.rel(call, "shell.txt"), []byte(transcript), meta)
	if werr != nil {
		return Result{}, fmt.Errorf("shell: record the transcript: %w", werr)
	}
	content := fmt.Sprintf("Recorded as %s.\nexit %d\n%s", item.ID, exit,
		injection.Wrap(injection.Log, redact.Redact(out, nil)))
	return Result{Content: content, Items: []contract.EvidenceItem{item}}, nil
}
