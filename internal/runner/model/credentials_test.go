package model

import (
	"strings"
	"testing"
)

func envOf(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

// A missing credential names the variable to set.
func TestMissingCredentialsNameTheVariable(t *testing.T) {
	cases := []struct {
		provider Provider
		env      func(string) string
		want     string
	}{
		{ProviderAnthropic, envOf(), "ANTHROPIC_API_KEY"},
		{ProviderOpenAI, envOf(), "OPENAI_API_KEY"},
		{ProviderOpenRouter, envOf(), "OPENROUTER_API_KEY"},
		{ProviderZAI, envOf(), "ZAI_API_KEY"},
		{ProviderAzure, envOf(), "AZURE_API_BASE"},
		{ProviderOpenAICompatible, envOf(), "OPENAI_COMPATIBLE_API_BASE"},
		{ProviderVertex, envOf("CLOUD_ML_REGION", "us-east5"), "GOOGLE_CLOUD_PROJECT"},
		{ProviderVertex, envOf("GOOGLE_CLOUD_PROJECT", "acme"), "CLOUD_ML_REGION"},
		{Provider("chatgpt"), envOf(), "not a supported provider"},
	}
	for _, tc := range cases {
		t.Run(string(tc.provider)+"/"+tc.want, func(t *testing.T) {
			_, err := ResolveCredentials(tc.provider, "", tc.env)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %v, want it to name %s", err, tc.want)
			}
		})
	}
}

func TestResolveCredentials(t *testing.T) {
	cases := []struct {
		name     string
		provider Provider
		apiBase  string
		env      func(string) string
		want     Auth
	}{
		{"anthropic key", ProviderAnthropic, "", envOf("ANTHROPIC_API_KEY", "sk-ant"),
			Auth{Provider: ProviderAnthropic, APIKey: "sk-ant"}},
		{"anthropic base from env", ProviderAnthropic, "", envOf("ANTHROPIC_API_KEY", "sk-ant", "ANTHROPIC_BASE_URL", "https://proxy.example"),
			Auth{Provider: ProviderAnthropic, APIKey: "sk-ant", APIBase: "https://proxy.example"}},
		{"manifest base wins", ProviderOpenAI, "https://gw.example/v1", envOf("OPENAI_API_KEY", "sk", "OPENAI_BASE_URL", "https://other.example"),
			Auth{Provider: ProviderOpenAI, APIKey: "sk", APIBase: "https://gw.example/v1"}},
		{"openrouter", ProviderOpenRouter, "", envOf("OPENROUTER_API_KEY", "sk-or"),
			Auth{Provider: ProviderOpenRouter, APIKey: "sk-or", APIBase: "https://openrouter.ai/api/v1"}},
		{"zai", ProviderZAI, "", envOf("ZAI_API_KEY", "z"),
			Auth{Provider: ProviderZAI, APIKey: "z", APIBase: "https://api.z.ai/api/paas/v4"}},
		{"zai china base", ProviderZAI, "", envOf("ZAI_API_KEY", "z", "ZAI_API_BASE", "https://open.bigmodel.cn/api/paas/v4"),
			Auth{Provider: ProviderZAI, APIKey: "z", APIBase: "https://open.bigmodel.cn/api/paas/v4"}},
		{"bedrock is keyless", ProviderBedrock, "", envOf(),
			Auth{Provider: ProviderBedrock, Keyless: true}},
		{"vertex", ProviderVertex, "", envOf("GCLOUD_PROJECT", "acme", "GOOGLE_CLOUD_LOCATION", "europe-west1"),
			Auth{Provider: ProviderVertex, Keyless: true, Project: "acme", Region: "europe-west1"}},
		{"azure key", ProviderAzure, "", envOf("AZURE_API_BASE", "https://acme.openai.azure.com", "AZURE_API_KEY", "az"),
			Auth{Provider: ProviderAzure, APIKey: "az", APIBase: "https://acme.openai.azure.com", APIVersion: defaultAzureAPIVersion}},
		{"azure keyless", ProviderAzure, "", envOf("AZURE_OPENAI_ENDPOINT", "https://acme.openai.azure.com", "AZURE_API_VERSION", "2025-04-01-preview"),
			Auth{Provider: ProviderAzure, Keyless: true, APIBase: "https://acme.openai.azure.com", APIVersion: "2025-04-01-preview"}},
		{"ollama default", ProviderOllama, "", envOf(),
			Auth{Provider: ProviderOllama, APIBase: "http://localhost:11434/v1"}},
		{"ollama host", ProviderOllama, "", envOf("OLLAMA_HOST", "http://host.docker.internal:11434"),
			Auth{Provider: ProviderOllama, APIBase: "http://host.docker.internal:11434/v1"}},
		{"ollama host without a scheme", ProviderOllama, "", envOf("OLLAMA_HOST", "127.0.0.1:11434"),
			Auth{Provider: ProviderOllama, APIBase: "http://127.0.0.1:11434/v1"}},
		{"ollama manifest base", ProviderOllama, "http://gpu.example:11434/v1", envOf("OLLAMA_HOST", "http://other:11434"),
			Auth{Provider: ProviderOllama, APIBase: "http://gpu.example:11434/v1"}},
		{"ollama manifest base without v1", ProviderOllama, "http://host.docker.internal:11434/", envOf(),
			Auth{Provider: ProviderOllama, APIBase: "http://host.docker.internal:11434/v1"}},
		{"openai-compatible without key", ProviderOpenAICompatible, "http://localhost:8000/v1", envOf(),
			Auth{Provider: ProviderOpenAICompatible, APIBase: "http://localhost:8000/v1"}},
		{"openai-compatible with key", ProviderOpenAICompatible, "", envOf("OPENAI_COMPATIBLE_API_BASE", "https://api.deepseek.com/v1", "OPENAI_COMPATIBLE_API_KEY", "ds"),
			Auth{Provider: ProviderOpenAICompatible, APIKey: "ds", APIBase: "https://api.deepseek.com/v1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveCredentials(tc.provider, tc.apiBase, tc.env)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// Auth prints without its key, so an error or log line cannot leak it.
func TestAuthDoesNotPrintTheKey(t *testing.T) {
	a := Auth{Provider: ProviderAnthropic, APIKey: "sk-ant-secret-value"} //nolint:gosec // a fake key
	for _, s := range []string{a.String(), a.GoString()} {
		if strings.Contains(s, "sk-ant-secret-value") {
			t.Fatalf("Auth printed its key: %s", s)
		}
	}
}
