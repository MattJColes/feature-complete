package model

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	aoption "github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/google/go-cmp/cmp"
	ooption "github.com/openai/openai-go/v4/option"
)

// The replay fixtures hold one agent turn in each provider's wire format:
// the request the adapter must send and the reply the provider sends back.
// They follow each API's published format; no live model runs in CI.

func tools() []Tool {
	return []Tool{
		{Name: "browser_goto", Description: "Open a path on the app under test.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`)},
		{Name: "browser_click", Description: "Click the element a CSS selector names.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"selector":{"type":"string"}},"required":["selector"]}`)},
	}
}

func scenario(model string) Request {
	return Request{
		Model:  model,
		System: "You drive a browser to check one acceptance criterion.",
		Messages: []Message{
			{Role: RoleUser, Text: "Check ac-1: the invoice export honours the date filter."},
			{Role: RoleAssistant, Text: "Opening the invoices page.", ToolCalls: []ToolCall{
				{ID: "call_01", Name: "browser_goto", Input: json.RawMessage(`{"path":"/invoices"}`)},
			}},
			{Role: RoleUser, ToolResults: []ToolResult{{CallID: "call_01", Content: "Navigation timed out after 30s", IsError: true}}},
		},
		Tools:     tools(),
		MaxTokens: 1024,
	}
}

// wantReply is the reply every fixture maps to. cached is the prompt tokens
// served from the provider's cache; ollama reports none.
func wantReply(model string, cached int64) Response {
	return Response{
		Model: model,
		Text:  "The page was slow. Clicking export.",
		ToolCalls: []ToolCall{
			{ID: "call_02", Name: "browser_click", Input: json.RawMessage(`{"selector":"#export"}`)},
		},
		StopReason: StopToolUse,
		Usage:      Usage{InputTokens: 210, OutputTokens: 24, CacheReadTokens: cached},
	}
}

func readFixture(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sameJSON reports how two JSON documents differ, ignoring key order and
// spacing.
func sameJSON(t *testing.T, want, got []byte) string {
	t.Helper()
	var w, g any
	if err := json.Unmarshal(want, &w); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("request body is not JSON: %v\n%s", err, got)
	}
	return cmp.Diff(w, g)
}

// provider stands in for a provider: it checks the request against the
// fixture and answers with the recorded reply.
func provider(t *testing.T, dir, path string, auth func(http.Header) string) *httptest.Server {
	t.Helper()
	want := readFixture(t, dir, "request.json")
	reply := readFixture(t, dir, "response.json")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.Method != http.MethodPost || r.URL.Path != path:
			t.Errorf("%s %s, want POST %s", r.Method, r.URL.Path, path)
		case auth(r.Header) != "":
			t.Errorf("auth: %s", auth(r.Header))
		}
		if d := sameJSON(t, want, body); d != "" {
			t.Errorf("request differs from %s/request.json (-want +got):\n%s", dir, d)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(reply)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func header(name, want string) func(http.Header) string {
	return func(h http.Header) string {
		if got := h.Get(name); got != want {
			return name + " is " + got + ", want " + want
		}
		return ""
	}
}

func TestEachFixtureReplaysToTheSameResponse(t *testing.T) {
	cases := []struct {
		dir, model, path string
		cached           int64
		cost             float64 // what the provider reported the call cost, if it did
		reported         bool    // whether the provider reported a cost, even of nothing
		auth             func(http.Header) string
		client           func(base string, hc *http.Client) (Client, error)
	}{
		{
			dir: "replay/anthropic", cached: 150, model: "claude-sonnet-5-5", path: "/v1/messages",
			auth: header("Authorization", "Bearer sk-ant-test"),
			client: func(base string, hc *http.Client) (Client, error) {
				return newAnthropic("sk-ant-test", base, aoption.WithHTTPClient(hc)), nil
			},
		},
		{
			dir: "replay/bedrock", cached: 150, model: "us.anthropic.claude-sonnet-5-5-v1:0",
			path: "/model/us.anthropic.claude-sonnet-5-5-v1:0/invoke",
			auth: func(h http.Header) string {
				if !strings.HasPrefix(h.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AKIDTEST/") {
					return "not SigV4 signed: " + h.Get("Authorization")
				}
				return ""
			},
			client: func(base string, hc *http.Client) (Client, error) {
				cfg := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("AKIDTEST", "secret", "")}
				return newBedrock(cfg, base, aoption.WithHTTPClient(hc)), nil
			},
		},
		{
			dir: "replay/openai", cached: 150, model: "gpt-5", path: "/v1/chat/completions",
			auth: header("Authorization", "Bearer sk-test"),
			client: func(base string, hc *http.Client) (Client, error) {
				return newOpenAI(ProviderOpenAI, "sk-test", base+"/v1", ooption.WithHTTPClient(hc))
			},
		},
		{
			dir: "replay/openrouter", cached: 150, cost: 0.000546, reported: true, model: "anthropic/claude-sonnet-5.5", path: "/api/v1/chat/completions",
			auth: header("Authorization", "Bearer sk-or-test"),
			client: func(base string, hc *http.Client) (Client, error) {
				return newOpenAI(ProviderOpenRouter, "sk-or-test", base+"/api/v1", ooption.WithHTTPClient(hc))
			},
		},
		{
			dir: "replay/ollama", reported: true, model: "qwen3:8b", path: "/v1/chat/completions",
			auth: header("Authorization", ""),
			client: func(base string, hc *http.Client) (Client, error) {
				return newOpenAI(ProviderOllama, "", base+"/v1", ooption.WithHTTPClient(hc))
			},
		},
	}
	// Keys and endpoints for other routes in the environment must not leak
	// into a request: the adapters use only what they are given.
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-from-env")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "token-from-env")
	t.Setenv("ANTHROPIC_BASE_URL", "https://wrong.example")
	t.Setenv("OPENAI_API_KEY", "sk-from-env")
	for _, tc := range cases {
		t.Run(tc.dir, func(t *testing.T) {
			srv := provider(t, tc.dir, tc.path, tc.auth)
			c, err := tc.client(srv.URL, srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.Complete(t.Context(), scenario(tc.model))
			if err != nil {
				t.Fatal(err)
			}
			want := wantReply(tc.model, tc.cached)
			want.Usage.CostUSD, want.Usage.CostReported = tc.cost, tc.reported
			if d := cmp.Diff(want, got, jsonEqual()); d != "" {
				t.Errorf("response (-want +got):\n%s", d)
			}
		})
	}
}

// jsonEqual compares raw JSON by value.
func jsonEqual() cmp.Option {
	return cmp.Comparer(func(a, b json.RawMessage) bool {
		if len(a) == 0 || len(b) == 0 {
			return len(a) == len(b)
		}
		var x, y any
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
			return false
		}
		return cmp.Equal(x, y)
	})
}
