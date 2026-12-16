// Package tools holds the tools the agent drives the app with: browser, http,
// shell and check. Each call declares its replay class, records what it saw
// as evidence, and reaches only the sandbox app.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Tool is one tool the agent can call.
type Tool interface {
	// Spec is what the model is told about the tool.
	Spec() model.Tool
	// Class is the replay class of one call: safe calls may run again when
	// a run resumes, unsafe ones never.
	Class(input json.RawMessage) runtime.Class
	// Call runs one call. A problem the agent should hear about, such as a
	// blocked origin or a missing element, is a Result with IsError set. An
	// error means the tool itself broke, and ends the attempt.
	Call(ctx context.Context, env *Env, call Call) (Result, error)
}

// Call is one tool call. Key is unique within the attempt and the same on
// every replay, so evidence file names are too.
type Call struct {
	Key   string
	Input json.RawMessage
}

// Result is what a call returns. It is recorded by the runtime, so it must
// hold everything a replay needs: the text for the model and the evidence
// items the call wrote.
type Result struct {
	// Content is the text the model sees. Anything from the app is inside
	// a PAGE or LOG marker block.
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitempty"`
	// Items are the evidence items the call wrote.
	Items []contract.EvidenceItem `json:"items,omitzero"`
	// Action is true for a browser call that acted on the page, so the
	// attempt can count actions.
	Action bool `json:"action,omitempty"`
}

// Env is what the calls of one attempt can reach.
type Env struct {
	Criterion contract.Criterion
	Attempt   int
	// BaseURL is app.base_url. A path such as /api/invoices is resolved
	// against it.
	BaseURL string
	// Lock refuses every origin but the sandbox app's.
	Lock *browser.Lock
	// Evidence records what the calls saw.
	Evidence *capture.Writer
	// Client sends http calls. Nil means a plain client with a timeout.
	Client *http.Client
	// Headers are sent with every http call, such as the role's session
	// cookie. They never reach the model or the evidence.
	Headers http.Header
	// Page is the attempt's browser page, nil when it has none.
	Page Page
	// Shell runs shell calls, nil when the cli surface is off.
	Shell Execer
	// Services are the containers shell calls may run in.
	Services []string
}

// Dir is the evidence folder of this attempt, such as ac-2/a1.
func (e *Env) Dir() string {
	return path.Join(e.Criterion.ID, fmt.Sprintf("a%d", e.Attempt))
}

func (e *Env) rel(call Call, name string) string {
	return path.Join(e.Dir(), call.Key+"-"+name)
}

func (e *Env) meta(kind contract.EvidenceKind, subkind, mediaType, tool, alt string) capture.Meta {
	return capture.Meta{
		Kind: kind, Subkind: subkind, MediaType: mediaType,
		CriterionID: e.Criterion.ID, Attempt: e.Attempt, Stage: contract.StageExercise,
		Source: "tool", Tool: tool, Alt: alt,
	}
}

// redact is text from the app, or an error that may quote it, made safe
// for the model: the run's known secrets and the pattern rules' shapes are
// replaced. An env with no evidence writer still gets the pattern rules.
func (e *Env) redact(text string) string {
	if e.Evidence == nil {
		return redact.Redact(text, nil)
	}
	return e.Evidence.Redact(text)
}

// failed is a Result the agent reads as a failed call.
func failed(format string, args ...any) Result {
	return Result{Content: fmt.Sprintf(format, args...), IsError: true}
}

// decode reads a call's input into v, or returns a Result telling the model
// what was wrong with it.
func decode(input json.RawMessage, v any) (Result, bool) {
	if err := json.Unmarshal(input, v); err != nil {
		return failed("the input is not valid: %v", err), false
	}
	return Result{}, true
}

// Set returns the tools by name.
func Set(tools ...Tool) map[string]Tool {
	out := make(map[string]Tool, len(tools))
	for _, t := range tools {
		out[t.Spec().Name] = t
	}
	return out
}
