package sweep_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
)

// headDiff is the change the head variant stands for: it adds the summary
// endpoint and a fetch of it from the invoices page.
const headDiff = `+++ b/main.go
+	mux.HandleFunc("GET /api/summary", summary)
+	mux.HandleFunc("POST /invoices", a.create)
+	fetch("/api/summary");
+	link := "/api/invoices"
`

// TestTheSweepFindsTheHeadVariantsSeededProblems boots the invoices app's
// head variant, which has a script error, a request that answers 500 and
// logs an error, and a button with no name, and sweeps the routes the
// change touches. Each seeded problem is one finding citing its evidence;
// the clean routes raise nothing.
func TestTheSweepFindsTheHeadVariantsSeededProblems(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, "head.feature-complete.yml", log)
	m := opts.Manifest
	sb, err := sandbox.Boot(t.Context(), opts)
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	t.Cleanup(func() { _ = sb.Close(context.WithoutCancel(t.Context())) })

	lock, err := browser.NewLock(m.App.BaseURL, m.App.ExtraOrigins)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := browser.InstallDriver(log)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := sb.StartBrowser(t.Context(), sandbox.BrowserOptions{DriverDir: driver, Hosts: lock.Hosts()})
	if err != nil {
		t.Fatalf("StartBrowser: %v\n%s", err, log)
	}
	b, err := browser.Connect(t.Context(), endpoint, driver, lock, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })

	base := strings.TrimSuffix(m.App.BaseURL, "/")
	admin := m.Auth.Users[0]
	pw, err := sb.Password(t.Context(), admin)
	if err != nil {
		t.Fatal(err)
	}
	state, err := b.Login(t.Context(), browser.LoginOptions{Role: admin.Role, Mode: "ui", URL: base + "/login", Email: admin.Email, Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	w, err := capture.NewWriter(dir, "fc/1/local/invoices/abc/def", []string{pw}, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })

	criteria := []contract.Criterion{{ID: "ac-1", Route: "/"}, {ID: "ac-2", Route: "GET /login"}}
	paths := sweep.Routes(headDiff, criteria)
	if want := []string{"/", "/api/invoices", "/api/summary", "/login"}; !slices.Equal(paths, want) {
		t.Fatalf("Routes = %v, want %v", paths, want)
	}
	out, err := sweep.Run(t.Context(), sweep.Deps{
		Browser: b, State: state,
		Client: &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: sb.DialContext}},
		Logs:   sb.Logs, Evidence: w, BaseURL: base, Lock: lock, Viewports: m.ViewportList(),
	}, paths)
	if err != nil {
		t.Fatalf("Run: %v\n%s", err, log)
	}

	byTitle := map[string]contract.Finding{}
	for _, f := range out.Findings {
		byTitle[f.Title] = f
		t.Logf("%s %s [%s] %v", f.ID, f.Severity, f.Title, f.EvidenceIDs)
	}
	want := map[string]contract.Severity{
		"Console errors on GET /":                           contract.SeverityMedium,
		"GET /api/summary answered 500 while loading GET /": contract.SeverityHigh,
		"Accessibility: button-name on GET /":               contract.SeverityMedium,
		"Server log errors while loading GET /":             contract.SeverityMedium,
		"GET /api/summary answered 500":                     contract.SeverityHigh,
	}
	if len(out.Findings) != len(want) {
		t.Errorf("got %d findings, want one per seeded problem (%d)", len(out.Findings), len(want))
	}
	for title, sev := range want {
		f, ok := byTitle[title]
		if !ok {
			t.Errorf("no finding %q", title)
			continue
		}
		if f.Severity != sev || f.Source != "sweep" || !f.Confirmed || f.Route == nil {
			t.Errorf("finding %q = %+v", title, f)
		}
	}
	if f := byTitle["Console errors on GET /"]; !strings.Contains(f.Body, "uncaught TypeError: Cannot set properties of null") {
		t.Errorf("the console finding must name the script error:\n%s", f.Body)
	}
	if f := byTitle["Accessibility: button-name on GET /"]; f.Rule != "axe:button-name" {
		t.Errorf("the axe finding's rule = %q", f.Rule)
	}
	if f := byTitle["GET /api/summary answered 500"]; len(f.EvidenceIDs) != 2 || !strings.Contains(f.Body, "no currency for") {
		t.Errorf("the 500 must cite its exchange and the server log line: %+v", f)
	}

	items := map[string]contract.EvidenceItem{}
	for _, it := range out.Items {
		items[it.ID] = it
	}
	for _, f := range out.Findings {
		for _, id := range f.EvidenceIDs {
			it, ok := items[id]
			if !ok {
				t.Errorf("%s cites %s, which the sweep did not record", f.ID, id)
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, it.Path))
			if err != nil || len(raw) == 0 || it.Stage != contract.StageSweep {
				t.Errorf("%s: %+v: %v", id, it, err)
			}
			if strings.Contains(string(raw), pw) {
				t.Errorf("%s holds the test user's password", id)
			}
		}
	}
}
