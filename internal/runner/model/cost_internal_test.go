package model

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ooption "github.com/openai/openai-go/v4/option"
)

// openRouterUsage answers one chat completion whose usage object is the
// given JSON, and returns the usage the adapter read from it.
func openRouterUsage(t *testing.T, p Provider, usage string) Usage {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","object":"chat.completion","created":1,"model":"m",
			"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],
			"usage":` + usage + `}`))
	}))
	t.Cleanup(srv.Close)
	c, err := newOpenAI(p, "sk-test", srv.URL+"/api/v1", ooption.WithHTTPClient(srv.Client()), ooption.WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Complete(t.Context(), Request{Model: "m", Messages: []Message{{Role: RoleUser, Text: "hi"}}, MaxTokens: 8})
	if err != nil {
		t.Fatal(err)
	}
	return resp.Usage
}

// OpenRouter reports what each call cost, in US dollars, as usage.cost.
// The adapter keeps it when it is a number it can trust, and only from
// OpenRouter. A local ollama model costs nothing, whatever it says.
func TestOpenRouterReportsWhatACallCost(t *testing.T) {
	counts := `"prompt_tokens":100,"completion_tokens":20,"total_tokens":120`
	for _, tc := range []struct {
		name     string
		provider Provider
		usage    string
		cost     float64
		reported bool
	}{
		{"a cost", ProviderOpenRouter, `{` + counts + `,"cost":0.00042}`, 0.00042, true},
		{"a free call", ProviderOpenRouter, `{` + counts + `,"cost":0}`, 0, true},
		{"no cost", ProviderOpenRouter, `{` + counts + `}`, 0, false},
		{"a null cost", ProviderOpenRouter, `{` + counts + `,"cost":null}`, 0, false},
		{"a cost as text", ProviderOpenRouter, `{` + counts + `,"cost":"0.1"}`, 0, false},
		{"a negative cost", ProviderOpenRouter, `{` + counts + `,"cost":-1}`, 0, false},
		{"another provider's cost", ProviderOpenAICompatible, `{` + counts + `,"cost":0.00042}`, 0, false},
		{"OpenAI's cost", ProviderOpenAI, `{` + counts + `,"cost":0.00042}`, 0, false},
		{"ollama", ProviderOllama, `{` + counts + `}`, 0, true},
		{"ollama ignores a cost", ProviderOllama, `{` + counts + `,"cost":0.00042}`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := openRouterUsage(t, tc.provider, tc.usage)
			if u.CostUSD != tc.cost || u.CostReported != tc.reported || u.InputTokens != 100 || u.OutputTokens != 20 {
				t.Errorf("usage %+v, want cost %v reported %v", u, tc.cost, tc.reported)
			}
		})
	}
}

// OpenRouter is asked to account for usage, so its reply carries the cost.
func TestOpenRouterIsAskedForTheCost(t *testing.T) {
	for p, want := range map[Provider]bool{ProviderOpenRouter: true, ProviderOpenAI: false, ProviderOllama: false} {
		var body string
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b := new(strings.Builder)
			_, _ = io.Copy(b, r.Body)
			body = b.String()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"c1","object":"chat.completion","created":1,"model":"m",
				"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],
				"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
		}))
		key := "sk-test"
		if p == ProviderOllama {
			key = ""
		}
		c, err := newOpenAI(p, key, srv.URL+"/v1", ooption.WithHTTPClient(srv.Client()), ooption.WithMaxRetries(0))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Complete(t.Context(), Request{Model: "m", Messages: []Message{{Role: RoleUser, Text: "hi"}}, MaxTokens: 8}); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if got := strings.Contains(body, `"usage":{"include":true}`); got != want {
			t.Errorf("%s: asks for usage accounting %v, want %v\n%s", p, got, want, body)
		}
	}
}

// A sum of usage carries a reported cost only when every call reported
// one. Empty usage, the start of a sum, does not count against it.
func TestUsageSumsTheReportedCost(t *testing.T) {
	a := Usage{InputTokens: 10, CostUSD: 0.25, CostReported: true}
	b := Usage{InputTokens: 5, CostUSD: 0.5, CostReported: true}
	if got := (Usage{}).Add(a).Add(b); got != (Usage{InputTokens: 15, CostUSD: 0.75, CostReported: true}) {
		t.Errorf("reported + reported = %+v", got)
	}
	if got := a.Add(Usage{}); got != a {
		t.Errorf("adding nothing changed %+v to %+v", a, got)
	}
	unreported := Usage{OutputTokens: 7}
	if got := a.Add(unreported); got.CostReported {
		t.Errorf("reported + unreported = %+v, want it unreported", got)
	}
	if got := unreported.Add(a); got.CostReported {
		t.Errorf("unreported + reported = %+v, want it unreported", got)
	}
	// A call that reported a zero cost and used no tokens still reported.
	free := Usage{CostReported: true}
	if got := unreported.Add(free); got.CostReported {
		t.Errorf("unreported + a free report = %+v, want it unreported", got)
	}
}

func TestUsageAddAttemptOnlyMarksFailedCallsWithoutACostReportMissing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply Usage
		err   error
		want  Usage
	}{
		{"no report on error", Usage{}, io.ErrUnexpectedEOF, Usage{Calls: 1, Missing: 1}},
		{"paid on error", Usage{CostReported: true, CostUSD: 0.25}, io.ErrUnexpectedEOF, Usage{Calls: 1, CostReported: true, CostUSD: 0.25}},
		{"free on error", Usage{CostReported: true}, io.ErrUnexpectedEOF, Usage{Calls: 1, CostReported: true}},
		{"tokens on success", Usage{Calls: 1, InputTokens: 10}, nil, Usage{Calls: 1, InputTokens: 10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Usage{}).AddAttempt(tc.reply, tc.err); got != tc.want {
				t.Errorf("usage %+v, want %+v", got, tc.want)
			}
		})
	}
}
