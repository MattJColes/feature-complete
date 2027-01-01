package azuredevops

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func fixture(t *testing.T, handler http.HandlerFunc, opts ...Options) *Gateway {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	loc, err := forge.ParsePRURL("https://dev.azure.com/acme/project/_git/repo/pullrequest/7")
	if err != nil {
		t.Fatal(err)
	}
	options := Options{Token: "fixture"}
	if len(opts) > 0 {
		options = opts[0]
	}
	gateway, err := New(loc, options)
	if err != nil {
		t.Fatal(err)
	}
	gateway.collectionURL = server.URL
	gateway.repoURL = server.URL + "/acme/project/_apis/git/repositories/repo"
	gateway.connectionURL = server.URL + "/acme/_apis/connectionData"
	gateway.prURL = gateway.repoURL + "/pullRequests/7"
	gateway.client.Transport = server.Client().Transport
	return gateway
}

func TestNewValidatesLocator(t *testing.T) {
	valid, err := forge.ParsePRURL("https://dev.azure.com/acme/My%20Project/_git/repo/pullrequest/7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(valid, Options{Token: "token"}); err != nil {
		t.Fatalf("accepted dev.azure.com locator: %v", err)
	}
	legacy, err := forge.ParsePRURL("https://acme.visualstudio.com/project/_git/repo/pullrequest/7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(legacy, Options{Token: "token"}); err != nil {
		t.Fatalf("accepted legacy locator: %v", err)
	}
	for _, tc := range []struct {
		name string
		loc  forge.PRLocator
		opts Options
	}{
		{"wrong kind", forge.PRLocator{Kind: "github", Host: "dev.azure.com", Repo: "acme/project/repo", Number: 7}, Options{Token: "token"}},
		{"missing token", valid, Options{}},
		{"segment count", forge.PRLocator{Kind: "azure-devops", Host: "dev.azure.com", Repo: "acme/project", Number: 7}, Options{Token: "token"}},
		{"empty segment", forge.PRLocator{Kind: "azure-devops", Host: "dev.azure.com", Repo: "acme//repo", Number: 7}, Options{Token: "token"}},
		{"zero number", forge.PRLocator{Kind: "azure-devops", Host: "dev.azure.com", Repo: "acme/project/repo", Number: 0}, Options{Token: "token"}},
		{"unsupported host", forge.PRLocator{Kind: "azure-devops", Host: "example.com", Repo: "acme/project/repo", Number: 7}, Options{Token: "token"}},
		{"legacy mismatch", forge.PRLocator{Kind: "azure-devops", Host: "other.visualstudio.com", Repo: "acme/project/repo", Number: 7}, Options{Token: "token"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.loc, tc.opts); err == nil {
				t.Fatal("accepted invalid locator")
			}
		})
	}
}

func TestNewRoundTripsCanonicalURL(t *testing.T) {
	loc := forge.PRLocator{Kind: "azure-devops", Host: "DEV.azure.com", Repo: "acme/My Project/repo", Number: 7, Scheme: "http"}
	if _, err := New(loc, Options{Token: "token"}); err == nil {
		t.Fatal("accepted non-HTTPS locator")
	}
	loc.Scheme = "https"
	got, err := New(loc, Options{Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	if got.collectionURL != "https://dev.azure.com/acme" {
		t.Fatalf("collection URL = %q", got.collectionURL)
	}
	if got.repoURL != "https://dev.azure.com/acme/My%20Project/_apis/git/repositories/repo" {
		t.Fatalf("repository URL = %q", got.repoURL)
	}
	parsed, err := forge.ParsePRURL(got.prWebURL())
	if err != nil || parsed.Kind != "azure-devops" || parsed.Host != "dev.azure.com" || parsed.Repo != loc.Repo || parsed.Number != loc.Number {
		t.Fatalf("canonical URL did not round-trip: %+v %v", parsed, err)
	}
}

func TestGetRetriesRateLimitThenSucceeds(t *testing.T) {
	var gets int
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		gets++
		if gets == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"value":[]}`)
	})
	if _, err := gateway.RiskNotes(t.Context()); err != nil {
		t.Fatal(err)
	}
	if gets != 2 {
		t.Fatalf("gets = %d", gets)
	}
}

type flakyTransport struct {
	inner http.RoundTripper
	fails int
}

func (t *flakyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.fails > 0 {
		t.fails--
		return nil, errors.New("transport boom")
	}
	return t.inner.RoundTrip(r)
}

func TestGetRetriesTransportError(t *testing.T) {
	var gets int
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		gets++
		fmt.Fprint(w, `{"value":[]}`)
	})
	gateway.client.Transport = &flakyTransport{inner: gateway.client.Transport, fails: 1}
	if _, err := gateway.RiskNotes(t.Context()); err != nil {
		t.Fatal(err)
	}
	// The failed attempt never reached the handler; one handler hit proves the retry.
	if gets != 1 {
		t.Fatalf("gets = %d", gets)
	}
}

func TestRetryBackoffBounds(t *testing.T) {
	for _, tc := range []struct {
		attempt    int
		code       int
		retryAfter string
		want       time.Duration
	}{
		{0, http.StatusTooManyRequests, "3", 3 * time.Second},
		{0, http.StatusTooManyRequests, "999999", retryAfterCap},
		{0, http.StatusTooManyRequests, "99999999999999999999", retryWaitMin},
		{0, http.StatusServiceUnavailable, "", retryWaitMin},
		{5, http.StatusBadGateway, "", retryWaitMax},
	} {
		r := &http.Response{StatusCode: tc.code, Header: http.Header{}}
		if tc.retryAfter != "" {
			r.Header.Set("Retry-After", tc.retryAfter)
		}
		r.Body = http.NoBody
		defer r.Body.Close()
		if got := retryBackoff(retryWaitMin, retryWaitMax, tc.attempt, r); got != tc.want {
			t.Errorf("attempt %d retry-after %q = %v want %v", tc.attempt, tc.retryAfter, got, tc.want)
		}
	}
}

func TestAuthorizationAndAPIVersion(t *testing.T) {
	for _, tc := range []struct {
		bearer bool
		want   string
	}{
		{false, "Basic " + base64.StdEncoding.EncodeToString([]byte(":fixture"))},
		{true, "Bearer fixture"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var calls int
			gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Header.Get("Authorization") != tc.want || r.URL.Query().Get("api-version") != "7.1" || r.Header.Get("Accept") != "application/json" {
					t.Errorf("auth %q query %q accept %q", r.Header.Get("Authorization"), r.URL.Query().Encode(), r.Header.Get("Accept"))
				}
				if strings.Contains(r.URL.String(), "fixture") {
					t.Error("token appeared in URL")
				}
				fmt.Fprint(w, `{"value":[]}`)
			}, Options{Token: "fixture", Bearer: tc.bearer})
			if _, err := gateway.RiskNotes(t.Context()); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatalf("calls = %d", calls)
			}
		})
	}
}
