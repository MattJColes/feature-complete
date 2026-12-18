package s3

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestOnlyEnabledExpiryCoversPrefix(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture")
	for _, tc := range []struct {
		prefix, status string
		days           int
		ok             bool
	}{{"fc/", "Enabled", 30, true}, {"", "Enabled", 30, true}, {"fc/a/", "Enabled", 30, false}, {"other/", "Enabled", 30, false}, {"fc/", "Enabled", 31, false}, {"fc/", "Disabled", 30, false}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprintf(w, `<LifecycleConfiguration><Rule><Filter><Prefix>%s</Prefix></Filter><Status>%s</Status><Expiration><Days>%d</Days></Expiration></Rule></LifecycleConfiguration>`, tc.prefix, tc.status, tc.days)
		}))
		s, err := New(t.Context(), contract.StoreConfig{Kind: "s3", Bucket: "sample", Endpoint: server.URL, PublicBaseURL: "https://media.example.org", Region: "us-east-1"})
		if err != nil {
			t.Fatal(err)
		}
		err = s.CheckLifecycle(t.Context())
		server.Close()
		if (err == nil) != tc.ok {
			t.Errorf("rule %+v: %v", tc, err)
		}
	}
}
