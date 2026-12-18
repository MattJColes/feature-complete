package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBotPostIdentity(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "default-token")
	t.Setenv("FC_POST_IDENTITY", "github-token")
	opts, err := PostIdentity(t.Context(), "acme/app")
	if err != nil || opts.Login != "github-actions[bot]" || opts.Token != "default-token" {
		t.Fatal("default job token not selected")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			if r.URL.Query().Get("audience") != BrokerAudience {
				t.Error("wrong audience")
			}
			fmt.Fprint(w, `{"value":"job-identity"}`)
			return
		}
		var data struct{ Repository string }
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer job-identity" || json.NewDecoder(r.Body).Decode(&data) != nil || data.Repository != "acme/app" {
			t.Error("bad exchange")
		}
		fmt.Fprint(w, `{"token":"fixture-installation"}`)
	}))
	defer server.Close()
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL)
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fixture")
	opts, err = exchange(t.Context(), server.Client(), server.URL, "acme/app")
	if err != nil || opts.Login != "feature-complete[bot]" || opts.Token != "fixture-installation" {
		t.Fatalf("missing bot identity: %v", err)
	}
}

func TestBrokerRefusalNeverFallsBack(t *testing.T) {
	t.Setenv("FC_POST_IDENTITY", "github-app")
	t.Setenv("GITHUB_TOKEN", "default-token")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "")
	opts, err := PostIdentity(t.Context(), "acme/app")
	if err == nil || opts.Token != "" {
		t.Fatal("identity downgrade")
	}
}
