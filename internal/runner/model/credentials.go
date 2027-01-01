package model

import (
	"cmp"
	"fmt"
	"strings"
)

// Provider is a model provider, as the manifest's model.provider names it.
type Provider string

// The providers. The manifest schema's provider enum lists the same set.
const (
	ProviderAnthropic        Provider = "anthropic"
	ProviderOpenAI           Provider = "openai"
	ProviderOpenRouter       Provider = "openrouter"
	ProviderZAI              Provider = "zai"
	ProviderBedrock          Provider = "bedrock"
	ProviderVertex           Provider = "vertex"
	ProviderAzure            Provider = "azure"
	ProviderOllama           Provider = "ollama"
	ProviderOpenAICompatible Provider = "openai-compatible"
)

const (
	openRouterBase = "https://openrouter.ai/api/v1"
	zaiBase        = "https://api.z.ai/api/paas/v4"
	ollamaBase     = "http://localhost:11434/v1"
	// defaultAzureAPIVersion is a default to tune, not a measured choice.
	defaultAzureAPIVersion = "2024-10-21"
)

// Auth is how to reach a provider. It never prints its key.
type Auth struct {
	Provider   Provider
	APIKey     string
	APIBase    string
	APIVersion string
	// Keyless means the provider's own SDK finds ambient cloud credentials:
	// the AWS chain, Google ADC or Azure's DefaultAzureCredential.
	Keyless bool
	Project string
	Region  string
}

func (a Auth) String() string {
	key := "none"
	if a.APIKey != "" {
		key = "set"
	}
	return fmt.Sprintf("Auth{Provider: %s, APIBase: %q, Keyless: %t, APIKey: %s}", a.Provider, a.APIBase, a.Keyless, key)
}

// GoString keeps %#v from printing the key too.
func (a Auth) GoString() string { return a.String() }

// first returns the first non-empty value of the named variables.
func first(env func(string) string, names ...string) string {
	for _, n := range names {
		if v := env(n); v != "" {
			return v
		}
	}
	return ""
}

// ResolveCredentials finds how to reach a provider, ported from lgtmaybe's
// credential chain: the manifest's api_base, then the provider's variables,
// then an error that names the variable to set. env is os.Getenv in
// fc-runner, whose environment fcx has already cut down to the provider's
// allowlist.
func ResolveCredentials(p Provider, apiBase string, env func(string) string) (Auth, error) {
	a := Auth{Provider: p}
	switch p {
	case ProviderAnthropic:
		return keyed(a, apiBase, env, "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "")
	case ProviderOpenAI:
		return keyed(a, apiBase, env, "OPENAI_API_KEY", "OPENAI_BASE_URL", "")
	case ProviderOpenRouter:
		return keyed(a, apiBase, env, "OPENROUTER_API_KEY", "", openRouterBase)
	case ProviderZAI:
		return keyed(a, apiBase, env, "ZAI_API_KEY", "ZAI_API_BASE", zaiBase)
	case ProviderBedrock:
		// The AWS SDK owns this chain: env keys, profiles, web identity,
		// container and instance credentials.
		a.Keyless = true
		return a, nil
	case ProviderVertex:
		a.Keyless = true
		a.Project = first(env, "GOOGLE_CLOUD_PROJECT", "GCLOUD_PROJECT", "CLOUDSDK_CORE_PROJECT", "VERTEXAI_PROJECT")
		a.Region = first(env, "CLOUD_ML_REGION", "GOOGLE_CLOUD_LOCATION", "GOOGLE_CLOUD_REGION", "VERTEXAI_LOCATION")
		switch {
		case a.Project == "":
			return Auth{}, fmt.Errorf("vertex needs a Google Cloud project: set GOOGLE_CLOUD_PROJECT")
		case a.Region == "":
			return Auth{}, fmt.Errorf("vertex needs a region: set CLOUD_ML_REGION, such as us-east5")
		}
		return a, nil
	case ProviderAzure:
		a.APIBase = cmp.Or(apiBase, first(env, "AZURE_API_BASE", "AZURE_OPENAI_ENDPOINT"))
		if a.APIBase == "" {
			return Auth{}, fmt.Errorf("azure needs the resource endpoint: set AZURE_API_BASE, such as https://<resource>.openai.azure.com, or model.api_base")
		}
		a.APIVersion = cmp.Or(env("AZURE_API_VERSION"), defaultAzureAPIVersion)
		// A key wins when one is set; otherwise DefaultAzureCredential finds
		// workload identity, a managed identity or an az login.
		a.APIKey = first(env, "AZURE_API_KEY", "AZURE_OPENAI_API_KEY")
		a.Keyless = a.APIKey == ""
		return a, nil
	case ProviderOllama:
		// ollama is spelt as its own address, http://host:11434; its
		// OpenAI-compatible API sits under /v1. OLLAMA_HOST's own default,
		// 127.0.0.1:11434, carries no scheme.
		a.APIBase = ollamaBase
		if base := cmp.Or(apiBase, first(env, "OLLAMA_API_BASE", "OLLAMA_HOST")); base != "" {
			if !strings.Contains(base, "://") {
				base = "http://" + base
			}
			base = strings.TrimSuffix(base, "/")
			if !strings.HasSuffix(base, "/v1") {
				base += "/v1"
			}
			a.APIBase = base
		}
		return a, nil
	case ProviderOpenAICompatible:
		a.APIBase = cmp.Or(apiBase, env("OPENAI_COMPATIBLE_API_BASE"))
		if a.APIBase == "" {
			return Auth{}, fmt.Errorf("openai-compatible needs a base URL: set model.api_base or OPENAI_COMPATIBLE_API_BASE, such as http://localhost:8000/v1")
		}
		// The key is optional: hosted endpoints need one, local servers do not.
		a.APIKey = env("OPENAI_COMPATIBLE_API_KEY")
		return a, nil
	default:
		return Auth{}, fmt.Errorf("model provider %q is not a supported provider", p)
	}
}

// keyed resolves a provider that takes an API key. A base URL from the
// manifest wins over one from the environment, which wins over def.
func keyed(a Auth, apiBase string, env func(string) string, keyVar, baseVar, def string) (Auth, error) {
	a.APIKey = env(keyVar)
	if a.APIKey == "" {
		return Auth{}, fmt.Errorf("%s needs an API key: set %s", a.Provider, keyVar)
	}
	a.APIBase = apiBase
	if a.APIBase == "" && baseVar != "" {
		a.APIBase = env(baseVar)
	}
	a.APIBase = cmp.Or(a.APIBase, def)
	return a, nil
}

// keyVar names the variable a provider's key comes from, for error hints.
func keyVar(p Provider) string {
	switch p {
	case ProviderAnthropic:
		return "ANTHROPIC_API_KEY"
	case ProviderOpenAI:
		return "OPENAI_API_KEY"
	case ProviderOpenRouter:
		return "OPENROUTER_API_KEY"
	case ProviderZAI:
		return "ZAI_API_KEY"
	case ProviderAzure:
		return "AZURE_API_KEY or the Azure identity"
	case ProviderBedrock:
		return "the AWS credentials"
	case ProviderVertex:
		return "the Google credentials"
	case ProviderOpenAICompatible:
		return "OPENAI_COMPATIBLE_API_KEY"
	default:
		return "the provider's credential"
	}
}

// CredentialError is a provider rejecting the key (HTTP 401 or 403). It
// names the variable to check and never the key. A run that meets it ends
// not_runnable with reason no_model_credentials.
type CredentialError struct {
	Provider Provider
	Status   int
	Err      error
}

func (e *CredentialError) Error() string {
	return fmt.Sprintf("%s rejected the credential (HTTP %d): check %s: %v", e.Provider, e.Status, keyVar(e.Provider), e.Err)
}

func (e *CredentialError) Unwrap() error { return e.Err }

// Reason is the not_runnable reason the run ends with.
func (e *CredentialError) Reason() string { return "no_model_credentials" }
