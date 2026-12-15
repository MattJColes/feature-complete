package crawl_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/stages/crawl"
)

const base = "http://app:8080"

// site is a fake app: each path's scan, as any role sees it, unless a
// role-specific one exists under "role path".
type site struct {
	mu     sync.Mutex
	pages  map[string]browser.Scan
	visits []string // "role path"
}

func (s *site) scan(_ context.Context, role, rawURL string) (browser.Scan, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return browser.Scan{}, err
	}
	s.mu.Lock()
	s.visits = append(s.visits, role+" "+u.RequestURI())
	s.mu.Unlock()
	if p, ok := s.pages[role+" "+u.Path]; ok {
		return p, nil
	}
	if p, ok := s.pages[u.Path]; ok {
		if p.URL == "" {
			p.URL = base + u.Path
		}
		return p, nil
	}
	return browser.Scan{URL: rawURL, Status: 404}, nil
}

func links(hrefs ...string) []browser.ScanLink {
	var out []browser.ScanLink
	for _, h := range hrefs {
		text, href, _ := strings.Cut(h, "=")
		out = append(out, browser.ScanLink{Text: text, Href: href})
	}
	return out
}

func newSite() *site {
	return &site{pages: map[string]browser.Scan{
		"/": {Status: 200, Title: "Home", Heading: "Invoices", Links: links(
			"Team="+base+"/settings/team", "Invoice 1="+base+"/invoices/1?tab=lines#top", "Invoice 2="+base+"/invoices/2",
			"Sign out="+base+"/logout", "Elsewhere=https://example.com/elsewhere", "Mail=mailto:a@b.c", "Export="+base+"/invoices.csv",
			"Login="+base+"/login", "Self="+base+"/",
		), Forms: []browser.ScanForm{{Method: "POST", Action: base + "/invoices", Submit: []string{"Create invoice"}, Fields: []string{"Customer"}}}},
		"/settings/team": {Status: 200, Title: "Team", Heading: "Team", Links: links("Home="+base+"/", "Admin="+base+"/admin"),
			Forms: []browser.ScanForm{{Method: "POST", Action: base + "/settings/team/delete", Submit: []string{"Delete"}}}},
		"/invoices/1":   {Status: 200, Heading: "Invoice 1"},
		"/invoices/2":   {Status: 200, Heading: "Invoice 2"},
		"admin /admin":  {URL: base + "/admin", Status: 200, Heading: "Admin"},
		"member /admin": {URL: base + "/login?next=/admin", Status: 200, Heading: "Sign in"},
	}}
}

func lock(t *testing.T) *browser.Lock {
	t.Helper()
	l, err := browser.NewLock(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func paths(c featuremap.Crawl) []string {
	var out []string
	for _, p := range c.Pages {
		out = append(out, p.Path)
	}
	return out
}

func TestTheCrawlFollowsSameOriginLinksBreadthFirstAsEachRole(t *testing.T) {
	s := newSite()
	c, err := crawl.Run(t.Context(), crawl.Options{
		Base: base + "/", LoginPath: "/login", Roles: []string{"admin", "member"}, MaxPages: 50, Lock: lock(t), Scan: s.scan,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths(c), []string{"/", "/settings/team", "/invoices/1", "/invoices/2", "/admin"}; !slices.Equal(got, want) {
		t.Errorf("pages %v, want %v", got, want)
	}
	if !slices.Equal(c.Roles, []string{"admin", "member"}) {
		t.Errorf("roles %v", c.Roles)
	}
	byPath := map[string]featuremap.Page{}
	for _, p := range c.Pages {
		byPath[p.Path] = p
	}
	if r := byPath["/"].Roles; !slices.Equal(r, []string{"admin", "member"}) {
		t.Errorf("/ reached by %v", r)
	}
	if r := byPath["/admin"].Roles; !slices.Equal(r, []string{"admin"}) {
		t.Errorf("/admin reached by %v; a member was sent to the login page", r)
	}
	home := byPath["/"]
	if len(home.Forms) != 1 || home.Forms[0].Action != "/invoices" || home.Forms[0].Submit[0] != "Create invoice" {
		t.Errorf("forms on / = %+v", home.Forms)
	}
	if !slices.ContainsFunc(home.Links, func(l featuremap.Link) bool { return l.Text == "Team" && l.Path == "/settings/team" }) {
		t.Errorf("links on / = %+v", home.Links)
	}
	for _, v := range s.visits {
		for _, bad := range []string{"/logout", "/login", "example.com", "/elsewhere", "mailto", ".csv", "?tab", "#"} {
			if strings.Contains(v, bad) {
				t.Errorf("visited %s", v)
			}
		}
	}
	var skipped []string
	for _, l := range c.Skipped {
		skipped = append(skipped, l.Text+"="+l.Path)
	}
	if want := []string{"Sign out=/logout", "Export=/invoices.csv"}; !slices.Equal(skipped, want) {
		t.Errorf("skipped %v, want %v", skipped, want)
	}
}

func TestTheCrawlStopsAtMaxPagesForEachRole(t *testing.T) {
	s := newSite()
	c, err := crawl.Run(t.Context(), crawl.Options{
		Base: base, Roles: []string{"admin", "member"}, MaxPages: 2, Lock: lock(t), Scan: s.scan,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(c); !slices.Equal(got, []string{"/", "/settings/team"}) {
		t.Errorf("pages %v", got)
	}
	if len(s.visits) != 4 {
		t.Errorf("%d visits, want 2 per role: %v", len(s.visits), s.visits)
	}
}

func TestALoggedOutCrawlHasNoRoles(t *testing.T) {
	s := newSite()
	c, err := crawl.Run(t.Context(), crawl.Options{Base: base, MaxPages: 1, Lock: lock(t), Scan: s.scan})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Roles) != 0 || len(c.Pages) != 1 || len(c.Pages[0].Roles) != 0 || s.visits[0] != " /" {
		t.Errorf("crawl %+v, visits %v", c, s.visits)
	}
}

func TestAPageThatFailsIsLeftOutAndTheCrawlGoesOn(t *testing.T) {
	s := newSite()
	scan := func(ctx context.Context, role, rawURL string) (browser.Scan, error) {
		if strings.HasSuffix(rawURL, "/settings/team") {
			return browser.Scan{}, errors.New("timeout")
		}
		return s.scan(ctx, role, rawURL)
	}
	var log strings.Builder
	c, err := crawl.Run(t.Context(), crawl.Options{Base: base, MaxPages: 50, Lock: lock(t), Scan: scan, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(c); !slices.Equal(got, []string{"/", "/invoices/1", "/invoices/2"}) {
		t.Errorf("pages %v", got)
	}
	if !strings.Contains(log.String(), "/settings/team: timeout") {
		t.Errorf("the failure is not logged: %q", log.String())
	}
}

func TestACrawlThatReachesNothingIsAnError(t *testing.T) {
	scan := func(context.Context, string, string) (browser.Scan, error) {
		return browser.Scan{}, fmt.Errorf("refused")
	}
	_, err := crawl.Run(t.Context(), crawl.Options{Base: base, MaxPages: 5, Lock: lock(t), Scan: scan})
	if err == nil || !strings.Contains(err.Error(), "no page") {
		t.Errorf("err = %v", err)
	}
}

func TestTheCrawlNeedsALockAndAScanner(t *testing.T) {
	if _, err := crawl.Run(t.Context(), crawl.Options{Base: base, Scan: newSite().scan}); err == nil {
		t.Error("no error without a lock")
	}
	if _, err := crawl.Run(t.Context(), crawl.Options{Base: "http://elsewhere:1", Lock: lock(t), Scan: newSite().scan}); err == nil {
		t.Error("no error for a base the lock refuses")
	}
}
