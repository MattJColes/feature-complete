package live

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

// submissions reads the invoices app's count of requests that could change
// data.
func submissions(t *testing.T, s *session) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.base+"/api/submissions", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Count
}

// TestMapInitDraftsTheInvoicesAppWithoutSubmittingAnything boots the
// invoices app, crawls it as admin and member, and checks the draft: one
// entry per page, the Delete form recorded and not submitted, sign out
// skipped, and the app's count of data-changing requests still 0, though
// the Team page's own script tries to post on load. A direct post after
// the crawl moves the count, so the counter is live.
func TestMapInitDraftsTheInvoicesAppWithoutSubmittingAnything(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	st := New(Options{
		Request: contract.Request{
			RunKey:    "fc/1/local/map-init",
			Workspace: contract.Workspace{Dir: t.TempDir(), HeadDir: opts.Workspace},
			Manifest:  opts.Manifest,
		},
		Helper: opts.Helper, RegistryMirrors: opts.RegistryMirrors, RegistryCA: opts.RegistryCA, Log: log,
	})
	sess, err := st.Boot(t.Context())
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	s := sess.(*session)
	t.Cleanup(func() {
		if err := s.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	if n := submissions(t, s); n != 0 {
		t.Fatalf("%d submissions before the crawl", n)
	}

	start := time.Now()
	draft, err := s.mapInit(t.Context(), 0)
	if err != nil {
		t.Fatalf("mapInit: %v\n%s", err, log)
	}
	t.Logf("crawl and draft took %s", time.Since(start).Round(100*time.Millisecond))
	t.Logf("draft:\n%s", draft)

	if n := submissions(t, s); n != 0 {
		t.Errorf("the crawl made %d data-changing requests, want 0", n)
	}
	if problems := featuremap.Lint(draft); len(problems) != 0 {
		t.Errorf("the draft does not lint clean: %v", problems)
	}
	for _, want := range []string{
		"crawled as `admin`, `member`",
		"## Invoices\n",
		"## Team\n",
		"## Sign in\n",
		"- Go to `/settings/team` directly.",
		"- Choose `Team` on the Invoices page.",
		"`Delete` (`POST /settings/team/delete`) changes data; the crawl did not submit it.",
		"`Create invoice` (`POST /invoices`, fields Customer, Amount (cents))",
		"Skipped while crawling: `Sign out` (`/logout`).",
		"- Logged in as `admin` or `member`.",
	} {
		if want == "## Sign in\n" {
			// The login page is never crawled.
			if strings.Contains(draft, want) {
				t.Error("the draft has an entry for the login page")
			}
			continue
		}
		if !strings.Contains(draft, want) {
			t.Errorf("the draft has no %q", want)
		}
	}
	for _, u := range opts.Manifest.Auth.Users {
		pw, err := s.sb.Password(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(draft, pw) {
			t.Errorf("the draft holds %s's password", u.Role)
		}
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.base+"/settings/team/delete", strings.NewReader("email=x"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if n := submissions(t, s); n != 1 {
		t.Errorf("a direct post left the count at %d, want 1: the counter is not live", n)
	}
}
