package sweep_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
)

// baseApp is a base build: an HTTP server for endpoints and a browser for
// pages, which reach the same origin as head.
func baseApp(t *testing.T, summary int, pages map[string]browser.Visit) (*fakeBrowser, func(context.Context) (sweep.BaseSession, error), *int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/summary" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(summary)
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	fb := &fakeBrowser{pages: pages}
	boots := 0
	return fb, func(context.Context) (sweep.BaseSession, error) {
		boots++
		return sweep.BaseSession{Browser: fb, Client: srv.Client(), BaseURL: srv.URL, Close: func(context.Context) error { return nil }}, nil
	}, &boots
}

func TestA5xxBaseAlsoAnswersIsPreExisting(t *testing.T) {
	failedOn := func(status int, path string) map[string]browser.Visit {
		return map[string]browser.Visit{"/reports": {Status: 200, Failed: []browser.FailedRequest{
			{Method: "GET", URL: "http://app" + path + "?year=2026", Status: status},
		}}}
	}
	tests := []struct {
		name string
		// route is what head sweeps; head answers 500 on /api/summary and
		// loads /api/summary with a 502 from /reports.
		route string
		// baseSummary is base's answer to GET /api/summary; basePages what
		// base's browser sees.
		baseSummary int
		basePages   map[string]browser.Visit
		preExisting bool
	}{
		{"endpoint, base answers 500 too", "/api/summary", 500, nil, true},
		{"endpoint, base answers 503", "/api/summary", 503, nil, true},
		{"endpoint, base answers 200", "/api/summary", 200, nil, false},
		{"endpoint, base answers 404", "/api/summary", 404, nil, false},
		{"page request, base fails it too", "/reports", 200, failedOn(500, "/api/summary"), true},
		{"page request, base fails it with a 4xx", "/reports", 200, failedOn(401, "/api/summary"), false},
		{"page request, base fails another request", "/reports", 200, failedOn(500, "/api/other"), false},
		{"page request, base is clean", "/reports", 200, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps, fb, _ := newSweep(t)
			fb.pages = map[string]browser.Visit{"/reports": {Status: 200,
				Console: []string{"uncaught: TypeError"},
				Failed:  []browser.FailedRequest{{Method: "GET", URL: deps.BaseURL + "/api/summary?year=2026", Status: 502}},
			}}
			out, err := sweep.Run(t.Context(), deps, []string{tt.route})
			if err != nil {
				t.Fatal(err)
			}
			before := byTitle(out)
			_, boot, _ := baseApp(t, tt.baseSummary, tt.basePages)
			if err := sweep.PreExisting(t.Context(), boot, &out); err != nil {
				t.Fatal(err)
			}
			var fivexx []contract.Finding
			for _, f := range out.Findings {
				if strings.Contains(f.Title, "answered 5") {
					fivexx = append(fivexx, f)
					continue
				}
				// Only a 5xx finding is checked against base: a console
				// error is reported as it was.
				if was := before[f.Title]; f.Severity != was.Severity || f.Confirmed != was.Confirmed || f.Rule != was.Rule {
					t.Errorf("%q changed: %+v, was %+v", f.Title, f, was)
				}
			}
			if len(fivexx) != 1 {
				t.Fatalf("one 5xx finding, got %+v", out.Findings)
			}
			f := fivexx[0]
			if tt.preExisting {
				if f.Confirmed || f.Severity != contract.SeverityLow || f.Rule != "pre-existing" ||
					!strings.Contains(f.Body, "base branch") || len(f.EvidenceIDs) == 0 {
					t.Errorf("a 5xx base also gives was not introduced by the change: %+v", f)
				}
				return
			}
			if !f.Confirmed || f.Severity != contract.SeverityHigh || f.Rule != "" {
				t.Errorf("a 5xx base does not give stays a confirmed high finding: %+v", f)
			}
		})
	}
}

func TestPreExistingBootsBaseOnlyFor5xx(t *testing.T) {
	deps, fb, _ := newSweep(t)
	fb.pages = map[string]browser.Visit{"/reports": {Status: 200, Console: []string{"uncaught: TypeError"}}}
	out, err := sweep.Run(t.Context(), deps, []string{"/reports", "/api/invoices"})
	if err != nil {
		t.Fatal(err)
	}
	_, boot, boots := baseApp(t, 500, nil)
	if err := sweep.PreExisting(t.Context(), boot, &out); err != nil {
		t.Fatal(err)
	}
	if *boots != 0 {
		t.Errorf("base booted %d times with no 5xx to check", *boots)
	}

	// With two 5xx, base boots once.
	fb.pages["/reports"] = browser.Visit{Status: 200, Failed: []browser.FailedRequest{{Method: "GET", URL: deps.BaseURL + "/api/x", Status: 500}}}
	out, err = sweep.Run(t.Context(), deps, []string{"/reports", "/api/summary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sweep.PreExisting(t.Context(), boot, &out); err != nil {
		t.Fatal(err)
	}
	if *boots != 1 {
		t.Errorf("base booted %d times, want 1", *boots)
	}
}

func TestPreExistingSurfacesABaseThatWillNotBoot(t *testing.T) {
	deps, _, _ := newSweep(t)
	out, err := sweep.Run(t.Context(), deps, []string{"/api/summary"})
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("base build failed")
	err = sweep.PreExisting(t.Context(), func(context.Context) (sweep.BaseSession, error) { return sweep.BaseSession{}, boom }, &out)
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want the boot error", err)
	}
	if f := out.Findings[0]; !f.Confirmed || f.Severity != contract.SeverityHigh {
		t.Errorf("an unchecked 5xx stays confirmed high: %+v", f)
	}
}

func TestSharedBaseBootsOnceAndClosesOnce(t *testing.T) {
	boots, closes := 0, 0
	shared := sweep.NewSharedBase(func(context.Context) (sweep.BaseSession, error) {
		boots++
		return sweep.BaseSession{BaseURL: "http://app", Close: func(context.Context) error { closes++; return nil }}, nil
	})
	for range 2 {
		b, err := shared.Boot(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if boots != 1 || closes != 0 {
		t.Errorf("boots %d, closes %d before Close: a user's Close must not stop the shared base", boots, closes)
	}
	if err := shared.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if closes != 1 {
		t.Errorf("closes = %d, want 1", closes)
	}
	// A base never booted has nothing to close.
	if err := sweep.NewSharedBase(nil).Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}
