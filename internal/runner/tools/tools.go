// Package tools holds the tools the agent drives the app with: browser, http,
// shell and check. Each call declares its replay class, records what it saw
// as evidence, and reaches only the sandbox app.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/injection"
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
	// UncountedFail is true for a check that failed but whose record was
	// left out for size. The rules cannot see it, so the attempt may not
	// end verified.
	UncountedFail bool `json:"uncounted_fail,omitempty"`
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
	Shell CommandRunner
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
		Source: "tool", Tool: tool, Alt: e.redact(alt),
	}
}

// redact is text from the app, or an error that may quote it, made safe
// for the model: the run's known secrets and the pattern rules' shapes are
// replaced. An env with no evidence writer still gets the pattern rules.
func (e *Env) redact(text string) string {
	return e.Evidence.Redact(text)
}

// defang is app text for a Result that sits outside a marker block, such as
// an error or a page URL: the run's secrets redacted and every forged marker
// token defanged, as the text inside a Wrap block would be.
func (e *Env) defang(text string) string {
	return injection.Neutralise(e.redact(text))
}

// droppedShown caps the output the model reads when its evidence was left
// out for size, as the whole of it could flood the model. A default to
// tune.
const droppedShown = 64 << 10

// record writes one evidence file of the call. A file over its size cap is
// left out, and the writer lists it as dropped: record returns no item, a
// note that tells the model so, and the call carries on. Any other error
// ends the attempt. what names the file for the model, such as "the
// transcript".
func (e *Env) record(ctx context.Context, rel string, data []byte, meta capture.Meta, what string) (contract.EvidenceItem, string, error) {
	item, err := e.Evidence.Write(ctx, rel, data, meta)
	var drop *capture.DropError
	switch {
	case errors.As(err, &drop):
		return contract.EvidenceItem{}, fmt.Sprintf("Not recorded: %s is %d bytes, over its size cap of %d bytes, "+
			"so it was left out of the evidence and cannot be cited.", what, drop.Dropped.Size, drop.Dropped.Cap), nil
	case err != nil:
		return contract.EvidenceItem{}, "", err //nolint:wrapcheck // the caller names the tool
	}
	return item, fmt.Sprintf("Recorded as %s.", item.ID), nil
}

// kept is the call's items: item, or none when it was left out.
func kept(item contract.EvidenceItem) []contract.EvidenceItem {
	if item.ID == "" {
		return nil
	}
	return []contract.EvidenceItem{item}
}

// clip cuts text the model reads to droppedShown bytes, on a rune
// boundary, and says whether it cut.
func clip(text string) (string, bool) {
	if len(text) <= droppedShown {
		return text, false
	}
	n := droppedShown
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n], true
}

// shownOf is text as the model reads it: whole when its item was recorded,
// else cut to droppedShown bytes with a line that says so after the block.
func shownOf(item contract.EvidenceItem, text string) (string, string) {
	if item.ID != "" {
		return text, ""
	}
	text, cut := clip(text)
	if !cut {
		return text, ""
	}
	return text, fmt.Sprintf("\nIt was cut at %d bytes.", droppedShown)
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
