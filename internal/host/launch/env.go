package launch

import (
	"fmt"
	"slices"
	"strings"
)

// baseEnv is what every runner gets: enough to find programs, write
// temporary files, reach a model through a proxy, and talk to the container
// runtime, and the runner's own settings, which hold no secret: registry
// mirrors, the registry CA, whether gVisor is required and where an
// installed Playwright driver and Node are, so the release image never
// downloads them at run time, and the container fc-runner runs in when fcx
// runs in one too. DOCKER_CONFIG is left out: it holds registry
// credentials.
func baseEnv() []string {
	return []string{
		"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "TZ",
		"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy",
		"SSL_CERT_FILE", "SSL_CERT_DIR",
		"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH",
		"XDG_RUNTIME_DIR",
		"FC_REGISTRY_MIRRORS", "FC_REGISTRY_CA", "FC_REQUIRE_GVISOR", "FC_FORCE_VERIFY", SelfContainerEnv,
		"PLAYWRIGHT_DRIVER_PATH", "PLAYWRIGHT_NODEJS_PATH",
	}
}

// providerEnv is each model provider's credential and endpoint variables,
// as its SDK and lgtmaybe's credential chain read them. A prefix ends in *.
func providerEnv() map[string][]string {
	return map[string][]string{
		"anthropic":  {"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL"},
		"openai":     {"OPENAI_API_KEY", "OPENAI_BASE_URL", "OPENAI_ORG_ID", "OPENAI_PROJECT_ID"},
		"openrouter": {"OPENROUTER_API_KEY"},
		"zai":        {"ZAI_API_KEY", "ZAI_API_BASE"},
		// The whole AWS credential chain: keys, session token, profile,
		// web identity and container credentials.
		"bedrock": {"AWS_*"},
		"vertex": {
			"GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_CLOUD_PROJECT", "GCLOUD_PROJECT",
			"CLOUDSDK_CORE_PROJECT", "CLOUDSDK_CONFIG", "VERTEXAI_PROJECT", "VERTEXAI_LOCATION",
			"GOOGLE_CLOUD_LOCATION", "GOOGLE_CLOUD_REGION", "CLOUD_ML_REGION",
		},
		// Named one by one: AZURE_STORAGE_* belongs to an evidence store.
		"azure": {
			"AZURE_API_KEY", "AZURE_API_BASE", "AZURE_API_VERSION",
			"AZURE_OPENAI_API_KEY", "AZURE_OPENAI_ENDPOINT",
			"AZURE_CLIENT_ID", "AZURE_TENANT_ID", "AZURE_CLIENT_SECRET",
			"AZURE_CLIENT_CERTIFICATE_PATH", "AZURE_FEDERATED_TOKEN_FILE",
			"AZURE_AUTHORITY_HOST", "AZURE_CONFIG_DIR",
			"IDENTITY_ENDPOINT", "IDENTITY_HEADER", "MSI_ENDPOINT", "MSI_SECRET",
		},
		"ollama":            {"OLLAMA_HOST", "OLLAMA_API_BASE"},
		"openai-compatible": {"OPENAI_COMPATIBLE_API_BASE", "OPENAI_COMPATIBLE_API_KEY"},
	}
}

// Providers lists the model providers Environ knows, sorted.
func Providers() []string {
	var out []string
	for p := range providerEnv() {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// Environ is the environment fc-runner starts with: the entries of environ
// that baseEnv or the provider's list allow, in their original order.
// Everything else is dropped, forge tokens and store credentials included.
func Environ(provider string, environ []string) ([]string, error) {
	allowed, ok := providerEnv()[provider]
	if !ok {
		return nil, fmt.Errorf("no environment allowlist for model provider %q", provider)
	}
	allowed = append(allowed, baseEnv()...)
	var out []string
	for _, kv := range environ {
		name, _, ok := strings.Cut(kv, "=")
		if ok && name != "" && permitted(name, allowed) {
			out = append(out, kv)
		}
	}
	return out, nil
}

func permitted(name string, allowed []string) bool {
	for _, a := range allowed {
		if prefix, ok := strings.CutSuffix(a, "*"); ok {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		} else if name == a {
			return true
		}
	}
	return false
}
