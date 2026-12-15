package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Check asserts a condition over an evidence item this attempt recorded and
// records the outcome as a check item. A failed check fails the criterion,
// whatever the model proposes.
type Check struct{}

type checkInput struct {
	EvidenceID string `json:"evidence_id"`
	Status     *int   `json:"status,omitempty"`
	Contains   string `json:"contains,omitempty"`
	Absent     string `json:"absent,omitempty"`
}

// Spec describes the tool to the model.
func (Check) Spec() model.Tool {
	return model.Tool{
		Name:        "check",
		Description: "Assert a condition over evidence this attempt recorded: an HTTP exchange's status, or text that its body, a transcript or a page snapshot contains or must not contain. The outcome is recorded; a failing check fails the criterion.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["evidence_id"],
  "properties": {
    "evidence_id": {"type": "string", "pattern": "^ev-[0-9]{4,}$"},
    "status": {"type": "integer", "minimum": 100, "maximum": 599},
    "contains": {"type": "string", "minLength": 1},
    "absent": {"type": "string", "minLength": 1}
  }
}`),
	}
}

// Class is safe: it reads recorded data and writes a new item.
func (Check) Class(json.RawMessage) runtime.Class { return runtime.Safe }

type checkRecord struct {
	Of       string     `json:"of"`
	Asserted checkInput `json:"asserted"`
	Outcome  string     `json:"outcome"`
	Detail   []string   `json:"detail"`
}

// Call evaluates the conditions.
func (Check) Call(ctx context.Context, env *Env, call Call) (Result, error) {
	var in checkInput
	if r, ok := decode(call.Input, &in); !ok {
		return r, nil
	}
	if in.Status == nil && in.Contains == "" && in.Absent == "" {
		return failed("give at least one of status, contains or absent"), nil
	}
	item, data, err := env.Evidence.Read(in.EvidenceID)
	if err != nil {
		return failed("%s: %v", in.EvidenceID, err), nil
	}
	if item.CriterionID != env.Criterion.ID || item.Attempt != env.Attempt || item.Source != "tool" {
		return failed("%s was not recorded by a tool in this attempt", in.EvidenceID), nil
	}

	text := string(data)
	status := 0
	if item.Kind == contract.EvidenceNetwork && item.Subkind == "exchange" {
		var ex exchange
		if err := json.Unmarshal(data, &ex); err != nil {
			return Result{}, fmt.Errorf("check: read exchange %s: %w", item.ID, err)
		}
		text, status = ex.Response.Body, ex.Response.Status
	} else if in.Status != nil {
		return failed("%s is a %s item; only an HTTP exchange has a status", item.ID, item.Kind), nil
	}

	var detail []string
	pass := true
	if in.Status != nil {
		ok := status == *in.Status
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("status %d, want %d: %s", status, *in.Status, word(ok)))
	}
	if in.Contains != "" {
		ok := strings.Contains(text, in.Contains)
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("contains %q: %s", in.Contains, word(ok)))
	}
	if in.Absent != "" {
		ok := !strings.Contains(text, in.Absent)
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("does not contain %q: %s", in.Absent, word(ok)))
	}
	outcome := "fail"
	if pass {
		outcome = "pass"
	}

	raw, err := json.MarshalIndent(checkRecord{Of: item.ID, Asserted: in, Outcome: outcome, Detail: detail}, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("check: encode: %w", err)
	}
	meta := env.meta(contract.EvidenceCheck, "", "application/json", "check",
		fmt.Sprintf("Check over %s: %s", item.ID, outcome))
	meta.Outcome = outcome
	rec, err := env.Evidence.Write(ctx, env.rel(call, "check.json"), raw, meta)
	if err != nil {
		return Result{}, fmt.Errorf("check: record: %w", err)
	}
	content := fmt.Sprintf("Recorded as %s: %s.\n%s", rec.ID, outcome, strings.Join(detail, "\n"))
	return Result{Content: content, Items: []contract.EvidenceItem{rec}}, nil
}

func word(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}
