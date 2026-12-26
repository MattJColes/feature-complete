package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// ErrSchema is returned when a structured reply fails its schema twice.
var ErrSchema = errors.New("model reply does not match its schema")

// CompleteJSON makes a structured call: req.Output names the schema the
// reply must match. A reply that is not JSON or fails the schema is sent
// back once with the error; a second failure returns an error wrapping
// ErrSchema. Usage is summed across both calls. Prose is never parsed.
func CompleteJSON(ctx context.Context, c Client, req Request) (json.RawMessage, Response, error) {
	if req.Output == nil {
		return nil, Response{}, errors.New("CompleteJSON needs a request with an output schema")
	}
	schema, err := compileSchema(req.Output.Schema)
	if err != nil {
		return nil, Response{}, err
	}
	var usage Usage
	for attempt := 1; ; attempt++ {
		resp, err := c.Complete(ctx, req)
		resp.Usage.Calls = 1
		usage = usage.Add(resp.Usage)
		resp.Usage = usage
		if err != nil {
			return nil, resp, err
		}
		problem := check(schema, resp.JSON)
		if problem == nil {
			return resp.JSON, resp, nil
		}
		if attempt == 2 {
			return nil, resp, fmt.Errorf("%w after a retry: %w", ErrSchema, problem)
		}
		req.Messages = append(slices.Clone(req.Messages), correction(resp, problem)...)
	}
}

func compileSchema(raw []byte) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("output schema is not JSON: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("output.json", doc); err != nil {
		return nil, fmt.Errorf("output schema: %w", err)
	}
	s, err := c.Compile("output.json")
	if err != nil {
		return nil, fmt.Errorf("output schema: %w", err)
	}
	return s, nil
}

func check(s *jsonschema.Schema, reply []byte) error {
	if len(bytes.TrimSpace(reply)) == 0 {
		return errors.New("the reply held no JSON")
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(reply))
	if err != nil {
		return fmt.Errorf("the reply is not JSON: %w", err)
	}
	if err := s.Validate(inst); err != nil {
		return fmt.Errorf("the reply does not match the schema: %w", err)
	}
	return nil
}

// correction is the turn that sends a bad reply back with its error. A
// reply given as a tool call is answered with that call's error result.
func correction(resp Response, problem error) []Message {
	msg := problem.Error() + ". Reply again with JSON that matches the schema."
	assistant := Message{Role: RoleAssistant, Text: resp.Text, ToolCalls: resp.ToolCalls}
	if len(resp.ToolCalls) == 0 {
		return []Message{assistant, {Role: RoleUser, Text: msg}}
	}
	var results []ToolResult
	for _, tc := range resp.ToolCalls {
		results = append(results, ToolResult{CallID: tc.ID, Content: msg, IsError: true})
	}
	return []Message{assistant, {Role: RoleUser, ToolResults: results}}
}
