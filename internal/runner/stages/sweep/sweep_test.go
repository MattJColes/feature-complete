package sweep_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
)

func TestRoutesComeFromTheDiffAndTheCriteria(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/main.go b/main.go",
		"--- a/main.go",
		"+++ b/main.go",
		`+	mux.HandleFunc("GET /api/summary", summary)`,
		`+	mux.HandleFunc("POST /invoices/void", void)`,
		`+	<a href="/reports">Reports</a>`,
		`+	<script src="/static/app.js"></script>`,
		`+	mux.HandleFunc("GET /invoices/{id}", one)`,
		`-	mux.HandleFunc("GET /removed", gone)`,
		`+	path := "/"`,
		`+	u := "//cdn.example.com/x"`,
		`+	up := "/reports/../../etc/passwd"`,
		`+	dot := "/reports/./x"`,
		` 	unchanged("/context")`,
	}, "\n")
	criteria := []contract.Criterion{{Route: "/"}, {Route: "GET /api/invoices?from=2026-03-01"}, {Route: "POST /invoices"}, {Route: "/settings/"}, {}}
	got := sweep.Routes(diff, criteria)
	want := "/ /api/invoices /api/summary /reports /settings"
	if strings.Join(got, " ") != want {
		t.Errorf("Routes = %v, want %s", got, want)
	}
	if got := sweep.Routes(diff, nil); slices.Contains(got, "/") {
		t.Errorf("a bare / in the diff is not the home page: %v", got)
	}
}

// fakeBrowser answers visits from a table and records them.
type fakeBrowser struct {
	mu     sync.Mutex
	pages  map[string]browser.Visit
	visits []string
}

func (f *fakeBrowser) Visit(_ context.Context, url string, opts browser.VisitOptions) (browser.Visit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.visits = append(f.visits, fmt.Sprintf("%s %dx%d", url, opts.Viewport.Width, opts.Viewport.Height))
	for path, v := range f.pages {
		if strings.HasSuffix(url, path) {
			v.URL = url
			return v, nil
		}
	}
	return browser.Visit{URL: url, Status: 200}, nil
}

type fakeLogs struct {
	mu    sync.Mutex
	lines []string
}

func (l *fakeLogs) add(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, s)
}

// Logs returns what was logged since the last call, as docker logs
// --since would for a window.
func (l *fakeLogs) Logs(context.Context, time.Time) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := strings.Join(l.lines, "\n")
	l.lines = nil
	return out, nil
}

func newSweep(t *testing.T) (sweep.Deps, *fakeBrowser, *fakeLogs) {
	t.Helper()
	logs := &fakeLogs{}
	mux := http.NewServeMux()
	page := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!doctype html><title>x</title>")
	}
	mux.HandleFunc("GET /{$}", page)
	mux.HandleFunc("GET /reports", page)
	mux.HandleFunc("GET /api/summary", func(w http.ResponseWriter, _ *http.Request) {
		logs.add("2026-12-15T05:00:00Z error: summary failed: division by zero")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"error": "internal"}`)
	})
	mux.HandleFunc("GET /api/invoices", func(w http.ResponseWriter, _ *http.Request) {
		logs.add("2026-12-15T05:00:01Z info: listed 2 invoices")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("GET /api/secret", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not signed in", http.StatusUnauthorized)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	lock, err := browser.NewLock(srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	fb := &fakeBrowser{pages: map[string]browser.Visit{
		"/": {Status: 200,
			Console: []string{"uncaught: TypeError: Cannot read properties of null (reading 'total')"},
			Violations: []browser.AxeViolation{{ID: "button-name", Impact: "critical", Help: "Buttons must have discernible text",
				HelpURL: "https://dequeuniversity.com/rules/axe/4.14/button-name", Nodes: []string{"#refresh"}}}},
	}}
	deps := sweep.Deps{
		LogStart: func(context.Context) (time.Time, error) { return time.Now(), nil },
		Browser:  fb, Client: srv.Client(), Logs: logs.Logs, Evidence: w, BaseURL: srv.URL, Lock: lock,
		Viewports: []contract.Viewport{{Name: "desktop", Width: 1280, Height: 800}, {Name: "mobile", Width: 390, Height: 844}},
	}
	return deps, fb, logs
}

func byTitle(out sweep.Outcome) map[string]contract.Finding {
	m := map[string]contract.Finding{}
	for _, f := range out.Findings {
		m[f.Title] = f
	}
	return m
}

func TestEachProblemIsOneFindingCitingItsEvidence(t *testing.T) {
	deps, fb, _ := newSweep(t)
	out, err := sweep.Run(t.Context(), deps, []string{"/", "/api/summary", "/api/invoices", "/api/secret", "/reports"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Findings) != 3 {
		t.Fatalf("findings = %+v", out.Findings)
	}
	items := map[string]contract.EvidenceItem{}
	for _, it := range out.Items {
		items[it.ID] = it
	}
	cites := func(f contract.Finding, kind contract.EvidenceKind, subkind string) bool {
		for _, id := range f.EvidenceIDs {
			if it := items[id]; it.Kind == kind && it.Subkind == subkind {
				return true
			}
		}
		return false
	}
	for _, f := range out.Findings {
		if f.Source != "sweep" || !f.Confirmed || f.Route == nil || f.Route.Method != "GET" || len(f.EvidenceIDs) == 0 {
			t.Errorf("finding %+v must be a confirmed sweep finding anchored to a GET route", f)
		}
		if !strings.HasPrefix(f.ID, "f-") {
			t.Errorf("id %q", f.ID)
		}
	}
	found := byTitle(out)
	console := found["Console errors on GET /"]
	if console.Category != "runtime" || console.Severity != contract.SeverityMedium || !cites(console, contract.EvidenceLog, "console") ||
		!strings.Contains(console.Body, "TypeError") {
		t.Errorf("console finding = %+v", console)
	}
	axe := found["Accessibility: button-name on GET /"]
	if axe.Category != "accessibility" || axe.Severity != contract.SeverityMedium || axe.Rule != "axe:button-name" ||
		!cites(axe, contract.EvidenceMetric, "axe") || !strings.Contains(axe.Body, "#refresh") {
		t.Errorf("axe finding = %+v", axe)
	}
	failed := found["GET /api/summary answered 500"]
	if failed.Category != "runtime" || failed.Severity != contract.SeverityHigh || failed.Route.Path != "/api/summary" ||
		!cites(failed, contract.EvidenceNetwork, "exchange") || !cites(failed, contract.EvidenceLog, "server") {
		t.Errorf("5xx finding = %+v", failed)
	}
	if want := 4; len(fb.visits) != want {
		t.Errorf("pages are visited at each viewport, endpoints are not: %v", fb.visits)
	} // One console error and one axe rule though / was seen at two
	// viewports, and one server log error: the info line is not one.
	want := contract.Sweep{Pages: ptr(5), ConsoleErrors: ptr(1), FailedRequests: ptr(0), ServerLogErrors: ptr(1), AxeViolations: ptr(1)}
	if got := out.Counts; !reflect.DeepEqual(got, want) {
		t.Errorf("counts = %s, want %s", show(got), show(want))
	}
}

func ptr(n int) *int { return &n }

func show(s contract.Sweep) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestAServerErrorWithoutA5xxIsItsOwnFinding(t *testing.T) {
	deps, fb, logs := newSweep(t)
	fb.pages = nil
	deps.Logs = func(ctx context.Context, since time.Time) (string, error) {
		logs.add("2026-12-15T05:00:02Z panic: runtime error: index out of range")
		return logs.Logs(ctx, since)
	}
	out, err := sweep.Run(t.Context(), deps, []string{"/reports"})
	if err != nil {
		t.Fatal(err)
	}
	f, ok := byTitle(out)["Server log errors while loading GET /reports"]
	if !ok || len(out.Findings) != 1 || f.Severity != contract.SeverityMedium {
		t.Fatalf("findings = %+v", out.Findings)
	}
}

func TestACleanSweepRecordsNothing(t *testing.T) {
	deps, fb, _ := newSweep(t)
	fb.pages = nil
	out, err := sweep.Run(t.Context(), deps, []string{"/reports", "/api/invoices", "/api/secret"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Findings) != 0 || len(out.Items) != 1 || out.Items[0].Subkind != "exchange" {
		t.Errorf("only the 401 exchange is kept: findings %+v, items %+v", out.Findings, out.Items)
	}
}

func TestTheSweepStaysOnTheApp(t *testing.T) {
	deps, fb, _ := newSweep(t)
	out, err := sweep.Run(t.Context(), deps, []string{"https://example.com/", "//example.com/x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(fb.visits) != 0 || len(out.Findings) != 0 {
		t.Errorf("visited %v", fb.visits)
	}

	// A base the lock does not allow is never fetched or visited.
	deps.Lock, err = browser.NewLock("http://other.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err = sweep.Run(t.Context(), deps, []string{"/", "/api/summary"})
	if err != nil {
		t.Fatal(err)
	}
	if len(fb.visits) != 0 || len(out.Findings) != 0 || len(out.Items) != 0 {
		t.Errorf("the lock refuses the base, yet the sweep visited %v and recorded %+v", fb.visits, out.Items)
	}
}

func TestAServerErrorJoinsTheFirstFinding(t *testing.T) {
	deps, _, _ := newSweep(t)
	out, err := sweep.Run(t.Context(), deps, []string{"/api/summary"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Findings) != 1 {
		t.Fatalf("findings = %+v", out.Findings)
	}
	f := out.Findings[0]
	if f.ID != "f-1" || len(f.EvidenceIDs) != 2 || !strings.Contains(f.Body, "- 2026-12-15T05:00:00Z error: summary failed: division by zero") {
		t.Errorf("the log line joins the 5xx finding: %+v", f)
	}
}

func TestFindingsAreNumberedAndTheirBodiesRedacted(t *testing.T) {
	deps, fb, _ := newSweep(t)
	token := "ghp_" + strings.Repeat("a1B2", 9)
	v := fb.pages["/"]
	v.Console = append(v.Console, "auth failed for "+token)
	fb.pages["/"] = v
	out, err := sweep.Run(t.Context(), deps, []string{"/", "/api/summary"})
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range out.Findings {
		if want := fmt.Sprintf("f-%d", i+1); f.ID != want {
			t.Errorf("finding %d has id %s, want %s", i, f.ID, want)
		}
		if strings.Contains(f.Body, token) {
			t.Errorf("%s holds the token:\n%s", f.ID, f.Body)
		}
	}
	console := byTitle(out)["Console errors on GET /"]
	if n := strings.Count(console.Body, "TypeError"); n != 1 {
		t.Errorf("a message seen at both viewports is listed once, got %d:\n%s", n, console.Body)
	}
}

func TestMinorAxeViolationsAreLow(t *testing.T) {
	deps, fb, _ := newSweep(t)
	fb.pages = map[string]browser.Visit{"/reports": {Status: 200, Violations: []browser.AxeViolation{
		{ID: "link-name", Impact: "serious", Nodes: []string{"p"}},
		{ID: "list", Impact: "moderate", Nodes: []string{"ul"}},
	}}}
	out, err := sweep.Run(t.Context(), deps, []string{"/reports"})
	if err != nil {
		t.Fatal(err)
	}
	found := byTitle(out)
	if found["Accessibility: link-name on GET /reports"].Severity != contract.SeverityMedium ||
		found["Accessibility: list on GET /reports"].Severity != contract.SeverityLow {
		t.Errorf("findings = %+v", out.Findings)
	}
	_, raw, err := deps.Evidence.Read(found["Accessibility: list on GET /reports"].EvidenceIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"axe_core": "`+browser.AxeVersion+`"`) || strings.Count(string(raw), `"id": "link-name"`) != 2 {
		t.Errorf("axe.json holds the version and each viewport's violations:\n%s", raw)
	}
}

func TestAPagesFailedRequestsAreAllRecordedAndA5xxIsAFinding(t *testing.T) {
	deps, fb, _ := newSweep(t)
	fb.pages = map[string]browser.Visit{"/reports": {Status: 200, Failed: []browser.FailedRequest{
		{Method: "GET", URL: deps.BaseURL + "/api/summary?year=2026", Status: 502},
		{Method: "GET", URL: deps.BaseURL + "/api/me", Status: 401},
	}}}
	out, err := sweep.Run(t.Context(), deps, []string{"/reports"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Findings) != 1 || len(out.Items) != 1 {
		t.Fatalf("one finding citing one item: findings %+v, items %+v", out.Findings, out.Items)
	}
	f, it := out.Findings[0], out.Items[0]
	if f.Title != "GET /api/summary answered 502 while loading GET /reports" || f.Severity != contract.SeverityHigh ||
		f.Route.Path != "/reports" || !slices.Equal(f.EvidenceIDs, []string{it.ID}) {
		t.Errorf("finding = %+v", f)
	}
	_, raw, err := deps.Evidence.Read(it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if it.Kind != contract.EvidenceLog || it.Subkind != "failed_requests" ||
		strings.Count(string(raw), "/api/me") != 2 || !strings.Contains(string(raw), `"viewport": "mobile"`) {
		t.Errorf("the item records every failed request at each viewport: %+v\n%s", it, raw)
	}
	if n := out.Counts.FailedRequests; n == nil || *n != 2 {
		t.Errorf("failed requests = %v, want 2: each counts once, whatever the viewport", n)
	}
}

func TestEachPageIsShotAtEachViewport(t *testing.T) {
	deps, fb, _ := newSweep(t)
	fb.pages = map[string]browser.Visit{"/reports": {Status: 200, Photo: []byte("png")}}
	out, err := sweep.Run(t.Context(), deps, []string{"/reports", "/api/invoices"})
	if err != nil {
		t.Fatal(err)
	}
	want := []sweep.Shot{
		{Path: "/reports", Viewport: deps.Viewports[0], PNG: []byte("png")},
		{Path: "/reports", Viewport: deps.Viewports[1], PNG: []byte("png")},
	}
	if !reflect.DeepEqual(out.Shots, want) {
		t.Errorf("shots = %+v, want %+v", out.Shots, want)
	}
}

// Evidence over its size cap is left out and the sweep carries on. A
// finding still stands, but one with nothing left to cite cannot be
// confirmed, and its body says why.
func TestEvidenceOverItsCapIsLeftOutAndTheSweepCarriesOn(t *testing.T) {
	deps, _, _ := newSweep(t)
	caps := capture.DefaultCaps()
	caps.Log = 8
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	deps.Evidence = w
	out, err := sweep.Run(t.Context(), deps, []string{"/", "/api/summary"})
	if err != nil {
		t.Fatalf("a drop failed the sweep: %v", err)
	}
	found := byTitle(out)
	console, ok := found["Console errors on GET /"]
	if !ok || console.Confirmed || len(console.EvidenceIDs) != 0 || !strings.Contains(console.Body, "left out") {
		t.Errorf("console finding = %+v, want it unconfirmed with no evidence", console)
	}
	if axe := found["Accessibility: button-name on GET /"]; !axe.Confirmed || len(axe.EvidenceIDs) != 1 {
		t.Errorf("a finding whose evidence fits is still confirmed: %+v", axe)
	}
	failed := found["GET /api/summary answered 500"]
	if !failed.Confirmed || len(failed.EvidenceIDs) != 1 || !strings.Contains(failed.Body, "division by zero") {
		t.Errorf("5xx finding = %+v, want the exchange cited and the log quoted", failed)
	}
	var dropped []string
	for _, d := range w.Index().Dropped {
		dropped = append(dropped, d.Path)
	}
	if want := []string{"sweep/root-8a5edab2/console.txt", "sweep/api-summary-d3bb4a47/server.log"}; !slices.Equal(dropped, want) {
		t.Errorf("dropped %v, want %v", dropped, want)
	}
	for _, it := range out.Items {
		if it.ID == "" {
			t.Errorf("a dropped item is listed as kept: %+v", it)
		}
	}
}

// Only a drop carries on. Any other failure to record fails the sweep.
func TestAWriteErrorThatIsNotADropFailsTheSweep(t *testing.T) {
	deps, _, _ := newSweep(t)
	dir := t.TempDir()
	w, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	deps.Evidence = w
	if err := os.MkdirAll(filepath.Join(dir, "sweep", "root-8a5edab2", "console.txt"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := sweep.Run(t.Context(), deps, []string{"/"}); err == nil {
		t.Error("a console log that could not be written did not fail the sweep")
	}
}

func TestPassiveCoverageOnlyCountsInScopeResponses(t *testing.T) {
	for _, tc := range []struct {
		name, level, want string
		exclude           []string
	}{
		{"one clean and one redacted", "baseline", "Responses checked: 2. Redaction matches: 1", nil},
		{"excluded", "standard", "Responses checked: 1. Redaction matches: 0", []string{"/api/sum*"}},
		{"disabled", "off", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps, _, _ := newSweep(t)
			deps.Security = &contract.SecurityConfig{Level: tc.level, ExcludePaths: tc.exclude}
			deps.Evidence.AddSecrets("internal")
			out, err := sweep.Run(t.Context(), deps, []string{"/api/summary", "/api/invoices", "//elsewhere"})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(out.Items, func(item contract.EvidenceItem) bool {
				return item.Kind == contract.EvidenceNetwork && item.Redaction == contract.RedactionApplied
			}) {
				t.Fatal("missing redacted exchange")
			}
			for _, item := range out.Items {
				_, data, err := deps.Evidence.Read(item.ID)
				if err != nil || strings.Contains(string(data), "internal") {
					t.Fatalf("unredacted %s or read error: %v", item.ID, err)
				}
			}
			if tc.want == "" {
				if len(out.Warnings) != 0 {
					t.Fatal(out.Warnings)
				}
				return
			}
			if len(out.Warnings) != 1 || out.Warnings[0].Code != "probe_tool_missing" ||
				!strings.Contains(out.Warnings[0].Message, "security probe is unavailable") ||
				!strings.Contains(out.Warnings[0].Message, tc.want) || strings.Contains(out.Warnings[0].Message, "internal") {
				t.Fatalf("coverage: %+v", out.Warnings)
			}
		})
	}
}

// Routes that differ only in punctuation must not share an evidence
// folder: the second write would fail on the path the first took.
func TestRoutesThatDifferOnlyInPunctuationGetTheirOwnFolders(t *testing.T) {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"error": "internal"}`)
	}
	mux.HandleFunc("GET /api/users", answer)
	mux.HandleFunc("GET /api-users", answer)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	lock, err := browser.NewLock(srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	deps := sweep.Deps{
		LogStart: func(context.Context) (time.Time, error) { return time.Now(), nil },
		Client:   srv.Client(),
		Logs:     func(context.Context, time.Time) (string, error) { return "", nil },
		Evidence: w, BaseURL: srv.URL, Lock: lock,
	}
	out, err := sweep.Run(t.Context(), deps, []string{"/api/users", "/api-users"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("items = %+v, want one exchange per route", out.Items)
	}
	if out.Items[0].Path == out.Items[1].Path {
		t.Errorf("both routes wrote %q", out.Items[0].Path)
	}
}

func TestSweepUsesTheLogClockForEachRoute(t *testing.T) {
	deps, _, logs := newSweep(t)
	start := time.Now().Add(-time.Hour)
	deps.LogStart = func(context.Context) (time.Time, error) { return start, nil }
	deps.Logs = func(ctx context.Context, since time.Time) (string, error) {
		lines, err := logs.Logs(ctx, since)
		if since.Before(start) {
			return "error: previous route\n" + lines, err
		}
		if since.After(start.Add(time.Millisecond)) {
			return "", err
		}
		start = start.Add(time.Second)
		return lines, err
	}
	out, err := sweep.Run(t.Context(), deps, []string{"/api/invoices", "/api/summary"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Findings) != 1 || len(out.Findings[0].EvidenceIDs) != 2 || strings.Contains(out.Findings[0].Body, "previous route") {
		t.Fatalf("expected only the current exchange and its log: %+v", out.Findings)
	}
}
