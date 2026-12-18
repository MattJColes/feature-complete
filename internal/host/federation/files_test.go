package federation

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

func TestWorkloadFiles(t *testing.T) {
	const provider = "projects/123/locations/global/workloadIdentityPools/ci/providers/github"
	for _, tc := range []struct{ kind, variable, audience string }{
		{"azure_blob", "AZURE_FEDERATED_TOKEN_FILE", "api://AzureADTokenExchange"},
		{"gcs", "GOOGLE_APPLICATION_CREDENTIALS", "https://iam.googleapis.com/" + provider},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("audience") != tc.audience {
					t.Error("incorrect audience")
				}
				fmt.Fprint(w, `{"value":"fixture"}`)
			}))
			defer server.Close()
			t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL)
			t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fixture")
			t.Setenv("GCP_WIF_PROVIDER", provider)
			t.Setenv("AZURE_CLIENT_ID", "fixture")
			t.Setenv("AZURE_TENANT_ID", "fixture")
			t.Setenv(tc.variable, "")
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			cleanup, err := Prepare(t.Context(), server.Client(), tc.kind)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			path, err := filepath.Rel(dir, os.Getenv(tc.variable))
			if err != nil {
				t.Fatal(err)
			}
			if tc.kind == "gcs" {
				var cfg struct {
					Source   struct{ File string } `json:"credential_source"`
					Audience string
				}
				b, err := root.ReadFile(path)
				if err != nil || json.Unmarshal(b, &cfg) != nil || cfg.Audience != "//iam.googleapis.com/"+provider {
					t.Fatal("invalid external account")
				}
				path, err = filepath.Rel(dir, cfg.Source.File)
				if err != nil {
					t.Fatal(err)
				}
			} else if _, err := azidentity.NewWorkloadIdentityCredential(nil); err != nil {
				t.Fatal(err)
			}
			b, err := root.ReadFile(path)
			if err != nil || string(b) != "fixture" {
				t.Fatal("missing identity")
			}
			info, err := root.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal("unsafe token permissions")
			}
			cleanup()
			if _, err = root.Stat(path); !os.IsNotExist(err) || os.Getenv(tc.variable) != "" {
				t.Fatal("identity retained")
			}
		})
	}
}

func TestBedrockIdentity(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("audience") != "sts.amazonaws.com" {
			t.Error("wrong audience")
		}
		fmt.Fprint(w, `{"value":"fixture"}`)
	}))
	defer server.Close()
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL)
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fixture")
	t.Setenv("AWS_ROLE_ARN", "fixture")
	t.Setenv("AWS_WEB_IDENTITY_TOKEN_FILE", "")
	cleanup, err := Prepare(t.Context(), server.Client(), "bedrock")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE") == "" {
		t.Fatal("missing Bedrock token file")
	}
}
