package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Check asserts a condition over an evidence item this attempt recorded and
// records the outcome as a check item. A failed check fails the criterion,
// whatever the model proposes.
type Check struct{}

// Spec describes the tool to the model.
func (Check) Spec() model.Tool {
	return model.Tool{
		Name:        "check",
		Description: "Assert conditions over evidence this attempt recorded. For inspected browser properties, equals compares the exact string value (including true or false as strings), missing checks attribute absence. contains and absent search the property value only. page_url compares the exact browser URL recorded in a snapshot, including query and fragment. Give a path starting with / or a full URL. status and header apply to an HTTP exchange only: header matches a response header by name in any case, and its contains is a substring of the value (omit it to assert the header is present). contains and absent look at an exchange's response body, or the text of a transcript or page snapshot, never at headers, the page URL or photos. On a snapshot with a textbox and code output, set scope to code for the single output or page for page-wide text. Use scope code and empty true for an empty result, never a page-wide absence search. The outcome is recorded; a failing check fails the criterion.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["evidence_id"],
  "properties": {
    "evidence_id": {"type": "string", "pattern": "^ev-[0-9]{4,}$"},
    "equals":{"type":"string"},
    "missing":{"type":"boolean"},
    "scope": {"type":"string","enum":["page","code"]},
    "empty": {"type":"boolean"},
    "page_url": {"type":"string","minLength":1},
    "status": {"type": "integer", "minimum": 100, "maximum": 599},
    "header": {
      "type": "object",
      "additionalProperties": false,
      "required": ["name"],
      "properties": {
        "name": {"type": "string", "minLength": 1},
        "contains": {"type": "string", "minLength": 1}
      }
    },
    "contains": {"type": "string", "minLength": 1},
    "absent": {"type": "string", "minLength": 1}
  }
}`),
	}
}

// Class is safe: it reads recorded data and writes a new item.
func (Check) Class(json.RawMessage) runtime.Class { return runtime.Safe }

// Call evaluates the conditions.
func (Check) Call(ctx context.Context, env *Env, call Call) (Result, error) {
	var in evidencefacts.Assertion
	if r, ok := decode(call.Input, &in); !ok {
		return r, nil
	}
	if err := in.Validate(); err != nil {
		return failed("%s", err), nil
	}
	item, data, err := env.Evidence.Read(in.EvidenceID)
	if err != nil {
		return failed("%s: %v", in.EvidenceID, err), nil
	}
	if item.CriterionID != env.Criterion.ID || item.Attempt != env.Attempt || item.Source != "tool" {
		return failed("%s was not recorded by a tool in this attempt", in.EvidenceID), nil
	}

	if in.PageURL != "" && strings.Contains(env.redact(in.PageURL), redact.Placeholder) {
		return failed("cannot compare a redacted page URL"), nil
	}
	record, err := in.Evaluate(item, data, env.Criterion.Surface, env.BaseURL)
	if refusal, ok := errors.AsType[evidencefacts.InvalidAssertion](err); ok {
		return failed("%s", refusal), nil
	}
	if err != nil {
		return Result{}, err
	}
	outcome, detail := record.Outcome, record.Detail
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("check: encode: %w", err)
	}
	meta := env.meta(contract.EvidenceCheck, "", "application/json", "check",
		fmt.Sprintf("Check over %s: %s", item.ID, outcome))
	meta.Outcome = outcome
	rec, note, err := env.record(ctx, env.rel(call, "check.json"), raw, meta, "the check's record")
	if err != nil {
		return Result{}, fmt.Errorf("check: record: %w", err)
	}
	if rec.ID == "" {
		// The rules never see a check that was not recorded, so it does
		// not count. A failed one still keeps the attempt from verifying.
		content := fmt.Sprintf("%s The check does not count. It saw: %s.\n%s", note, outcome, strings.Join(detail, "\n"))
		return Result{Content: content, IsError: true, UncountedFail: outcome == "fail"}, nil
	}
	content := fmt.Sprintf("Recorded as %s: %s.\n%s", rec.ID, outcome, strings.Join(detail, "\n"))
	return Result{Content: content, Items: []contract.EvidenceItem{rec}}, nil
}
