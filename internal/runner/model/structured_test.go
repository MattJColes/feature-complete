package model

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	aoption "github.com/anthropics/anthropic-sdk-go/v2/option"
	ooption "github.com/openai/openai-go/v4/option"
)

const criteriaSchema = `{"type":"object","properties":{"criteria":{"type":"array","items":{"type":"string"}}},"required":["criteria"],"additionalProperties":false}`

const wantCriteria = `{"criteria":["Given invoices in March and April, when I export March, then only March invoices are in the file."]}`

func structuredRequest(model string) Request {
	return Request{
		Model:     model,
		Messages:  []Message{{Role: RoleUser, Text: "Restate this pull request as criteria: adds a date filter to the invoice export."}},
		MaxTokens: 1024,
		Output:    &Output{Name: "criteria", Schema: json.RawMessage(criteriaSchema)},
	}
}

// Each adapter asks for structured output its provider's way and puts the
// JSON in Response.JSON.
func TestStructuredOutputPerProvider(t *testing.T) {
	cases := []struct {
		dir, model, path string
		auth             func(http.Header) string
		client           func(base string, hc *http.Client) (Client, error)
	}{
		{
			dir: "structured/anthropic", model: "claude-sonnet-5-5", path: "/v1/messages",
			auth: header("Authorization", "Bearer sk-ant-test"),
			client: func(base string, hc *http.Client) (Client, error) {
				return newAnthropic("sk-ant-test", base, aoption.WithHTTPClient(hc)), nil
			},
		},
		{
			dir: "structured/openai", model: "gpt-5", path: "/v1/chat/completions",
			auth: header("Authorization", "Bearer sk-test"),
			client: func(base string, hc *http.Client) (Client, error) {
				return newOpenAI(ProviderOpenAI, "sk-test", base+"/v1", ooption.WithHTTPClient(hc))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.dir, func(t *testing.T) {
			srv := provider(t, tc.dir, tc.path, tc.auth)
			c, err := tc.client(srv.URL, srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.Complete(t.Context(), structuredRequest(tc.model))
			if err != nil {
				t.Fatal(err)
			}
			if !cmp.Equal(json.RawMessage(wantCriteria), got.JSON, jsonEqual()) {
				t.Errorf("JSON %s, want %s", got.JSON, wantCriteria)
			}
			if got.Usage != (Usage{InputTokens: 90, OutputTokens: 40}) {
				t.Errorf("usage %+v", got.Usage)
			}
		})
	}
}

// scripted is a fake Client that answers from a list and records requests.
type scripted struct {
	replies  []Response
	requests []Request
}

func (s *scripted) Complete(_ context.Context, req Request) (Response, error) {
	s.requests = append(s.requests, req)
	if len(s.requests) > len(s.replies) {
		return Response{}, errors.New("no more scripted replies")
	}
	return s.replies[len(s.requests)-1], nil
}

func TestCompleteJSONAcceptsAValidReply(t *testing.T) {
	c := &scripted{replies: []Response{{JSON: json.RawMessage(wantCriteria), Usage: Usage{InputTokens: 5}}}}
	got, resp, err := CompleteJSON(t.Context(), c, structuredRequest("m"))
	if err != nil {
		t.Fatal(err)
	}
	if !cmp.Equal(json.RawMessage(wantCriteria), got, jsonEqual()) || resp.Usage.InputTokens != 5 || len(c.requests) != 1 {
		t.Fatalf("got %s, %+v after %d calls", got, resp, len(c.requests))
	}
}

func TestCompleteJSONRetriesOnceWithTheError(t *testing.T) {
	bad := Response{
		Text: `{"criteria": "one"}`, JSON: json.RawMessage(`{"criteria": "one"}`),
		Usage: Usage{InputTokens: 10, OutputTokens: 3},
	}
	good := Response{JSON: json.RawMessage(wantCriteria), Usage: Usage{InputTokens: 20, OutputTokens: 7}}
	c := &scripted{replies: []Response{bad, good}}
	got, resp, err := CompleteJSON(t.Context(), c, structuredRequest("m"))
	if err != nil {
		t.Fatal(err)
	}
	if !cmp.Equal(json.RawMessage(wantCriteria), got, jsonEqual()) {
		t.Fatalf("got %s", got)
	}
	if resp.Usage != (Usage{Calls: 2, InputTokens: 30, OutputTokens: 10}) {
		t.Errorf("usage %+v, want both calls summed", resp.Usage)
	}
	if len(c.requests) != 2 {
		t.Fatalf("%d calls, want 2", len(c.requests))
	}
	retry := c.requests[1].Messages
	if len(retry) != 3 || retry[1].Role != RoleAssistant || retry[1].Text != bad.Text ||
		retry[2].Role != RoleUser || !strings.Contains(retry[2].Text, "criteria") {
		t.Fatalf("retry messages %+v", retry)
	}
}

// When the reply came as a tool call (Anthropic), the correction goes back
// as that call's error result, as the API requires.
func TestCompleteJSONRetryAnswersAToolCall(t *testing.T) {
	call := ToolCall{ID: "toolu_01", Name: "criteria", Input: json.RawMessage(`{}`)}
	bad := Response{ToolCalls: []ToolCall{call}, JSON: call.Input}
	c := &scripted{replies: []Response{bad, {JSON: json.RawMessage(wantCriteria)}}}
	if _, _, err := CompleteJSON(t.Context(), c, structuredRequest("m")); err != nil {
		t.Fatal(err)
	}
	retry := c.requests[1].Messages
	if len(retry) != 3 || len(retry[1].ToolCalls) != 1 || len(retry[2].ToolResults) != 1 {
		t.Fatalf("retry messages %+v", retry)
	}
	res := retry[2].ToolResults[0]
	if res.CallID != "toolu_01" || !res.IsError || !strings.Contains(res.Content, "criteria") {
		t.Fatalf("tool result %+v", res)
	}
}

func TestCompleteJSONErrorsAfterTheRetry(t *testing.T) {
	bad := Response{JSON: json.RawMessage(`{"criteria": 3}`)}
	c := &scripted{replies: []Response{bad, bad, bad}}
	_, _, err := CompleteJSON(t.Context(), c, structuredRequest("m"))
	if !errors.Is(err, ErrSchema) {
		t.Fatalf("error %v, want ErrSchema", err)
	}
	if len(c.requests) != 2 {
		t.Fatalf("%d calls, want 2: one try and one retry", len(c.requests))
	}
}

func TestCompleteJSONRejectsNonJSON(t *testing.T) {
	c := &scripted{replies: []Response{{Text: "Sure! Here are the criteria."}, {Text: "Still prose."}}}
	_, _, err := CompleteJSON(t.Context(), c, structuredRequest("m"))
	if !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), "held no JSON") {
		t.Fatalf("error %v, want ErrSchema saying the reply held no JSON", err)
	}
	if !strings.Contains(c.requests[1].Messages[2].Text, "held no JSON") {
		t.Errorf("the retry did not tell the model what was wrong: %+v", c.requests[1].Messages)
	}
}

func TestCompleteJSONNeedsAnOutput(t *testing.T) {
	req := structuredRequest("m")
	req.Output = nil
	if _, _, err := CompleteJSON(t.Context(), &scripted{}, req); err == nil {
		t.Fatal("no error for a request with no output schema")
	}
}

func TestFailedSchemaCorrectionRetainsUsage(t *testing.T) {
	usage := Usage{InputTokens: 12, OutputTokens: 3}
	c := &scripted{replies: []Response{{JSON: json.RawMessage(`{}`), Usage: usage}}}
	_, resp, err := CompleteJSON(t.Context(), c, structuredRequest("m"))
	if err == nil || len(c.requests) != 2 || resp.Usage.Calls != 2 || resp.Usage.InputTokens != usage.InputTokens || resp.Usage.OutputTokens != usage.OutputTokens {
		t.Errorf("error %v, requests %d, usage %+v", err, len(c.requests), resp.Usage)
	}
}
