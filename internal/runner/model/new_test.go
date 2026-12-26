package model

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aoption "github.com/anthropics/anthropic-sdk-go/v2/option"
	ooption "github.com/openai/openai-go/v4/option"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestNewPicksTheAdapter(t *testing.T) {
	cases := []struct {
		choice contract.ModelChoice
		env    func(string) string
		want   Provider
	}{
		{contract.ModelChoice{Provider: "anthropic", Model: "m"}, envOf("ANTHROPIC_API_KEY", "k"), ProviderAnthropic},
		{contract.ModelChoice{Provider: "openai", Model: "m"}, envOf("OPENAI_API_KEY", "k"), ProviderOpenAI},
		{contract.ModelChoice{Provider: "openrouter", Model: "m"}, envOf("OPENROUTER_API_KEY", "k"), ProviderOpenRouter},
		{contract.ModelChoice{Provider: "zai", Model: "m"}, envOf("ZAI_API_KEY", "k"), ProviderZAI},
		{contract.ModelChoice{Provider: "ollama", Model: "m"}, envOf(), ProviderOllama},
		{contract.ModelChoice{Provider: "openai-compatible", Model: "m", APIBase: "http://localhost:8000/v1"}, envOf(), ProviderOpenAICompatible},
		{contract.ModelChoice{Provider: "azure", Model: "m"}, envOf("AZURE_API_BASE", "https://acme.openai.azure.com", "AZURE_API_KEY", "k"), ProviderAzure},
	}
	for _, tc := range cases {
		t.Run(tc.choice.Provider, func(t *testing.T) {
			c, err := New(t.Context(), tc.choice, tc.env)
			if err != nil {
				t.Fatal(err)
			}
			var got Provider
			switch c := c.(type) {
			case *anthropicClient:
				got = c.provider
			case *openaiClient:
				got = c.provider
			default:
				t.Fatalf("client %T", c)
			}
			if got != tc.want {
				t.Fatalf("provider %s, want %s", got, tc.want)
			}
		})
	}
}

// Without Google credentials, vertex is an error that says what to set, not
// a panic.
func TestVertexWithoutGoogleCredentialsIsAnError(t *testing.T) {
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", filepath.Join(t.TempDir(), "missing.json"))
	_, err := New(t.Context(), contract.ModelChoice{Provider: "vertex", Model: "m"},
		envOf("GOOGLE_CLOUD_PROJECT", "p", "CLOUD_ML_REGION", "us-east5"))
	if err == nil || !strings.Contains(err.Error(), "GOOGLE_APPLICATION_CREDENTIALS") {
		t.Fatalf("error %v, want one that names GOOGLE_APPLICATION_CREDENTIALS", err)
	}
}

func TestNewNamesAMissingKey(t *testing.T) {
	_, err := New(t.Context(), contract.ModelChoice{Provider: "openrouter", Model: "m"}, envOf())
	if err == nil || !strings.Contains(err.Error(), "OPENROUTER_API_KEY") {
		t.Fatalf("error %v, want it to name OPENROUTER_API_KEY", err)
	}
}

// A key the provider rejects is reported with the variable to check.
func TestARejectedKeyNamesTheVariable(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`))
	}))
	t.Cleanup(srv.Close)
	anth := newAnthropic("sk-ant-wrong", srv.URL, aoption.WithHTTPClient(srv.Client()), aoption.WithMaxRetries(0))
	oai, err := newOpenAI(ProviderOpenRouter, "sk-or-wrong", srv.URL+"/api/v1", ooption.WithHTTPClient(srv.Client()), ooption.WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	for want, c := range map[string]Client{"ANTHROPIC_API_KEY": anth, "OPENROUTER_API_KEY": oai} {
		_, err := c.Complete(t.Context(), scenario("m"))
		if err == nil || !strings.Contains(err.Error(), "rejected the credential (HTTP 401)") || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want a 401 that names %s", err, want)
		}
		if err != nil && strings.Contains(err.Error(), "wrong") {
			t.Errorf("the error repeats the key: %v", err)
		}
		var cred *CredentialError
		if !errors.As(err, &cred) || cred.Reason() != "no_model_credentials" {
			t.Errorf("error %v is not a CredentialError with reason no_model_credentials", err)
		}
	}
}

type modelTransport func(*http.Request) (*http.Response, error)

func (f modelTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestModelCallsBoundedWithoutTransportRetries(t *testing.T) {
	for _, provider := range []Provider{ProviderAnthropic, ProviderOpenAI} {
		for _, failure := range []string{"throttled", "timeout"} {
			t.Run(string(provider)+"/"+failure, func(t *testing.T) {
				ctx := t.Context()
				limit := 2 * time.Minute
				if failure == "timeout" {
					limit = 10 * time.Second
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, limit)
					defer cancel()
				}
				calls := 0
				hc := &http.Client{Transport: modelTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					defer r.Body.Close()
					if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > limit {
						t.Errorf("model request exceeds %v bound", limit)
					}
					if failure == "timeout" {
						return nil, context.DeadlineExceeded
					}
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Header:     http.Header{"Content-Type": {"application/json"}, "Retry-After-Ms": {"1"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":{"type":"rate_limit_error","message":"too many requests"}}`)),
						Request:    r,
					}, nil
				})}
				c := newAnthropic("test", "https://fixture.invalid", aoption.WithHTTPClient(hc))
				if provider == ProviderOpenAI {
					var err error
					c, err = newOpenAI(provider, "test", "https://fixture.invalid", ooption.WithHTTPClient(hc))
					if err != nil {
						t.Fatal(err)
					}
				}
				_, resp, err := CompleteJSON(ctx, c, structuredRequest("m"))
				if calls != 1 || err == nil || resp.Usage.Calls != calls || resp.Usage.Missing != 1 {
					t.Fatalf("requests %d, error %v, usage %+v", calls, err, resp.Usage)
				}
				if failure == "timeout" && !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("deadline error lost: %v", err)
				}
				if failure == "throttled" && !strings.Contains(err.Error(), "429") {
					t.Errorf("missing throttle status: %v", err)
				}
			})
		}
	}
}
