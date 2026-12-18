package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

var providerPattern = regexp.MustCompile(`^projects/[0-9]+/locations/global/workloadIdentityPools/[a-zA-Z0-9_-]+/providers/[a-zA-Z0-9_-]+$`)

// Prepare installs credentials for one host command. Call cleanup after the
// SDK has finished reading them. Local commands retain their usual chain.
func Prepare(ctx context.Context, client *http.Client, kind string) (func(), error) {
	provider := os.Getenv("GCP_WIF_PROVIDER")
	var variable, audience string
	switch {
	case kind == "bedrock" && os.Getenv("AWS_ROLE_ARN") != "":
		variable, audience = "AWS_WEB_IDENTITY_TOKEN_FILE", "sts.amazonaws.com"
	case (kind == "gcs" || kind == "vertex") && provider != "":
		if !providerPattern.MatchString(provider) {
			return nil, fmt.Errorf("invalid GCP_WIF_PROVIDER")
		}
		variable, audience = "GOOGLE_APPLICATION_CREDENTIALS", "https://iam.googleapis.com/"+provider
	case (kind == "azure_blob" || kind == "azure") && os.Getenv("AZURE_CLIENT_ID") != "" && os.Getenv("AZURE_TENANT_ID") != "":
		variable, audience = "AZURE_FEDERATED_TOKEN_FILE", "api://AzureADTokenExchange"
	default:
		return func() {}, nil
	}
	if os.Getenv(variable) != "" || os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL") == "" {
		return func() {}, nil
	}
	token, err := Token(ctx, client, audience)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "fc-identity-")
	if err != nil {
		return nil, err
	}
	old, set := os.LookupEnv(variable)
	cleanup := func() {
		_ = os.RemoveAll(dir)
		if set {
			_ = os.Setenv(variable, old)
		} else {
			_ = os.Unsetenv(variable)
		}
	}
	path := filepath.Join(dir, "token")
	err = os.WriteFile(path, []byte(token), 0600)
	if err == nil && variable == "GOOGLE_APPLICATION_CREDENTIALS" {
		path, err = externalAccount(dir, path, provider)
	}
	if err == nil {
		err = os.Setenv(variable, path)
	}
	if err != nil {
		cleanup()
		return nil, err
	}
	return cleanup, nil
}

func externalAccount(dir, path, provider string) (string, error) {
	cfg := map[string]any{ //nolint:gosec // Public STS endpoint and token type, no credentials.
		"type": "external_account", "audience": "//iam.googleapis.com/" + provider,
		"subject_token_type": "urn:ietf:params:oauth:token-type:jwt", "token_url": "https://sts.googleapis.com/v1/token",
		"credential_source": map[string]string{"file": path}}
	if account := os.Getenv("GCP_SERVICE_ACCOUNT"); account != "" {
		if !regexp.MustCompile(`^[a-zA-Z0-9._-]+@[a-zA-Z0-9.-]+\.gserviceaccount\.com$`).MatchString(account) {
			return "", fmt.Errorf("invalid GCP_SERVICE_ACCOUNT")
		}
		cfg["service_account_impersonation_url"] = "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/" + account + ":generateAccessToken"
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	target := filepath.Join(dir, "credentials.json")
	return target, os.WriteFile(target, data, 0600)
}
