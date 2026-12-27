package sweep_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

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

// app is a booted invoices app with its browser, logged in as admin.
type app struct {
	sb      *sandbox.Sandbox
	browser *browser.Browser
	lock    *browser.Lock
	state   *playwright.StorageState
	base    string
	pw      string
	m       contract.Manifest
}

// close stops the browser and the sandbox.
func (a *app) close(ctx context.Context) error {
	return errors.Join(a.browser.Close(), a.sb.Close(ctx))
}

// bootApp boots the invoices app with the named manifest, starts its
// browser and logs in as admin. The caller closes it.
func bootApp(t *testing.T, manifest string, log *sandboxtest.LockedBuffer) (*app, error) {
	t.Helper()
	ctx := t.Context()
	opts := sandboxtest.Options(t, manifest, log)
	m := opts.Manifest
	sb, err := sandbox.Boot(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("boot %s: %w", manifest, err)
	}
	a := &app{sb: sb, m: m, base: strings.TrimSuffix(m.App.BaseURL, "/")}
	fail := func(err error) (*app, error) {
		_ = sb.Close(context.WithoutCancel(ctx))
		return nil, err
	}
	if a.lock, err = browser.NewLock(m.App.BaseURL, m.App.ExtraOrigins); err != nil {
		return fail(err)
	}
	driver, err := browser.InstallDriver(log)
	if err != nil {
		return fail(err)
	}
	endpoint, err := sb.StartBrowser(ctx, sandbox.BrowserOptions{DriverDir: driver, Hosts: a.lock.Hosts()})
	if err != nil {
		return fail(err)
	}
	if a.browser, err = browser.Connect(ctx, endpoint, driver, a.lock, log); err != nil {
		return fail(err)
	}
	admin := m.Auth.Users[0]
	if a.pw, err = sb.Password(ctx, admin); err != nil {
		return fail(errors.Join(err, a.browser.Close()))
	}
	a.state, err = a.browser.Login(ctx, browser.LoginOptions{Role: admin.Role, Mode: "ui", URL: a.base + "/login", Email: admin.Email, Password: a.pw})
	if err != nil {
		return fail(errors.Join(err, a.browser.Close()))
	}
	return a, nil
}

// TestTheSweepFindsTheHeadVariantsSeededProblems boots the invoices app's
// head variant, which has a script error, a request that answers 500 and
// logs an error, a button with no name and a banner that moves the page,
// and sweeps the routes the change touches. Each seeded problem is one
// finding citing its evidence; the clean routes raise nothing. Then the
// visual comparison boots base once, finds the moved page, and a second
// comparison on the same base takes its photos from the cache.
func TestTheSweepFindsTheHeadVariantsSeededProblems(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	head, err := bootApp(t, "head.feature-complete.yml", log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	t.Cleanup(func() { _ = head.close(context.WithoutCancel(t.Context())) })
	sb, b, m, pw := head.sb, head.browser, head.m, head.pw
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
		Browser: b, State: head.state,
		Client:   &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: sb.DialContext}},
		LogStart: sb.LogStart, Logs: sb.Logs, Evidence: w, BaseURL: head.base, Lock: head.lock, Viewports: m.ViewportList(),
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

	// Two pages at two viewports. The banner moves / at both; /login is
	// the same page on base and head.
	if len(out.Shots) != 4 {
		t.Fatalf("shots = %d, want / and /login at two viewports", len(out.Shots))
	}
	manifest, err := os.ReadFile(filepath.Join(sandboxtest.InvoicesDir(t), "head.feature-complete.yml"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(manifest)
	cache, err := sweep.NewPhotoCache(t.TempDir(), "github.com/MattJColes/invoices")
	if err != nil {
		t.Fatal(err)
	}
	boots := 0
	deps := sweep.VisualDeps{
		Cache: cache, BaseCommit: "invoices-base", ManifestHash: hex.EncodeToString(sum[:]), Evidence: w,
		Boot: func(context.Context) (sweep.BaseSession, error) {
			boots++
			base, err := bootApp(t, ".feature-complete.yml", log) //nolint:contextcheck // base boots on the test context, as head does
			if err != nil {
				return sweep.BaseSession{}, err
			}
			return sweep.BaseSession{Browser: base.browser, State: base.state, BaseURL: base.base, Close: base.close}, nil
		},
	}
	vis, err := sweep.Visual(t.Context(), deps, out.Shots)
	if err != nil {
		t.Fatalf("Visual: %v\n%s", err, log)
	}
	if len(vis.Warnings) != 0 || vis.Skipped != 0 {
		t.Fatalf("base booted, so nothing is skipped: %+v", vis.Warnings)
	}
	changes := vis.Changes
	for _, ch := range changes {
		t.Logf("changed: GET %s at %s, %.1f%% of pixels, %s %s %s", ch.Path, ch.Viewport.Name, ch.Ratio*100, ch.Base.ID, ch.Head.ID, ch.Diff.ID)
		if ch.Path != "/" || ch.Diff.Variant != "diff" || ch.Diff.Subkind != "visual_diff" {
			t.Errorf("change = %+v", ch)
		}
	}
	if len(changes) != 2 || boots != 1 {
		t.Fatalf("want / changed at both viewports after one base boot: %d changes, %d boots", len(changes), boots)
	}
	// The criteria explain the desktop change but not the mobile one, so
	// the mobile change is a finding. Each photo sent is a real PNG.
	judge := &judgeModel{replies: []string{
		`{"explained": true, "criteria": ["ac-1"], "reasoning": "The banner ac-1 describes moves the list down."}`,
		`{"explained": false, "criteria": [], "reasoning": "The banner wraps on mobile; no criterion covers it."}`,
	}}
	visual, _, err := sweep.Judge(t.Context(), sweep.JudgeDeps{Model: judge, ModelName: "main", Evidence: w,
		Criteria: []contract.Criterion{{ID: "ac-1", Given: "an admin", When: "they open /", Then: "a summary banner shows above the list"}}}, changes)
	if err != nil {
		t.Fatal(err)
	}
	if len(visual) != 1 || visual[0].Title != "Unexplained visual change on GET / at "+changes[1].Viewport.Name {
		t.Errorf("visual findings = %+v", visual)
	}
	for _, req := range judge.requests {
		for _, img := range req.Messages[0].Images {
			if _, err := png.DecodeConfig(bytes.NewReader(img.Data)); err != nil || img.MediaType != "image/png" {
				t.Errorf("an image sent to the model is not a PNG: %s, %v", img.MediaType, err)
			}
		}
	}

	// The second run is another pull request on the same base, with its own
	// evidence folder.
	if deps.Evidence, err = capture.NewWriter(t.TempDir(), "fc/1/local/invoices/abc/xyz", []string{pw}, capture.DefaultCaps()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deps.Evidence.Close() })
	againVis, err := sweep.Visual(t.Context(), deps, out.Shots)
	if err != nil {
		t.Fatal(err)
	}
	again := againVis.Changes
	if len(again) != 2 || boots != 1 {
		t.Errorf("a second run on the same base reuses the cached photos: %d changes, %d boots", len(again), boots)
	}
}
