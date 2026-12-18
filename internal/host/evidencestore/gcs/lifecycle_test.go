package gcs

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestDoctorLifecycle(t *testing.T) {
	for _, tc := range []struct {
		condition string
		ok        bool
	}{
		{`"age":30,"matchesPrefix":["fc/"]`, true},
		{`"age":30`, true},
		{`"age":30,"matchesPrefix":["other/"]`, false},
		{`"age":31`, false},
		{`"age":30,"matchesSuffix":[".png"]`, false},
	} {
		t.Run(tc.condition, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/storage/v1/b/proof" {
					t.Error(r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"lifecycle":{"rule":[{"action":{"type":"Delete"},"condition":{%s}}]}}`, tc.condition)
			}))
			defer srv.Close()
			t.Setenv("STORAGE_EMULATOR_HOST", srv.URL)
			s, err := New(t.Context(), contract.StoreConfig{Bucket: "proof", Kind: "gcs"})
			if err != nil {
				t.Fatal(err)
			}
			if err = s.CheckLifecycle(t.Context()); (err == nil) != tc.ok {
				t.Fatalf("expiry: %v", err)
			}
		})
	}
}
