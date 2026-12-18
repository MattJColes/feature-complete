package federation

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestWebIdentityExchange(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("audience") != "sts.amazonaws.com" || r.URL.Query().Get("api-version") != "2" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("incorrect token request")
		}
		fmt.Fprint(w, `{"value":"test-identity"}`)
	}))
	defer server.Close()
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL+"?api-version=2")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fixture")
	token, err := Token(t.Context(), server.Client(), "sts.amazonaws.com")
	if err != nil || token != "test-identity" {
		t.Fatalf("no identity: %v", err)
	}
}

func TestTokenErrorDoesNotExposeSecrets(t *testing.T) {
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "http://example.invalid/?key=secret")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "secret")
	_, err := Token(t.Context(), http.DefaultClient, "sts.amazonaws.com")
	if err == nil || strings.Contains(err.Error(), os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")) {
		t.Fatal("expected a safe error")
	}
}
