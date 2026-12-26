package tests

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// chrome finds a local Chrome or Chromium to open report.html with:
// FC_TEST_CHROME, then the usual install paths. With FC_REQUIRE_BROWSER=1 a
// missing browser fails the test instead of skipping it.
func chrome(t *testing.T) string {
	t.Helper()
	candidates := []string{os.Getenv("FC_TEST_CHROME")}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, p)
		}
	}
	found, _ := filepath.Glob("/opt/pw-browsers/chromium-*/chrome-linux*/chrome")
	candidates = append(candidates, found...)
	candidates = append(candidates, "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium")
	for _, c := range candidates {
		if c == "" {
			continue
		}
		// LookPath checks an absolute path is an executable file.
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	if os.Getenv("FC_REQUIRE_BROWSER") == "1" {
		t.Fatal("FC_REQUIRE_BROWSER=1 but no Chrome or Chromium was found; set FC_TEST_CHROME")
	}
	t.Skip("no Chrome or Chromium; set FC_TEST_CHROME or FC_REQUIRE_BROWSER=1")
	return ""
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// TestReportHTMLOpensOffline renders the sample report next to its
// evidence, opens it from disk in a real browser and checks that it makes
// no network request, logs no console error, shows every photo, and shows a
// hostile reasoning as text without running it.
func TestReportHTMLOpensOffline(t *testing.T) {
	exe := chrome(t)
	sample, err := filepath.Abs(filepath.Join("..", "examples", "report"))
	if err != nil {
		t.Fatal(err)
	}
	var r contract.Result
	var idx contract.EvidenceIndex
	readJSON(t, filepath.Join(sample, "report.json"), &r)
	readJSON(t, filepath.Join(sample, "evidence", "evidence.json"), &idx)
	const hostile = `<script>window.pwned=1</script><img src=x onerror="window.pwned=2">`
	r.Criteria[0].Reasoning = hostile

	dir := t.TempDir()
	html, err := render.HTML(r, idx, render.HTMLOptions{Repo: "acme/ledgerly", Number: 482, Title: hostile})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.html"), html, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(sample, "evidence"), filepath.Join(dir, "evidence")); err != nil {
		t.Fatal(err)
	}

	driver, err := browser.InstallDriver(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	pw, err := playwright.Run(&playwright.RunOptions{DriverDirectory: driver, SkipInstallBrowsers: true, Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pw.Stop() })
	b, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{ExecutablePath: playwright.String(exe), Headless: playwright.Bool(true)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	page, err := b.NewPage()
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var requests, problems []string
	page.OnRequest(func(req playwright.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, req.URL())
	})
	page.OnConsole(func(m playwright.ConsoleMessage) {
		if m.Type() == "error" || m.Type() == "warning" {
			mu.Lock()
			defer mu.Unlock()
			problems = append(problems, m.Type()+": "+m.Text())
		}
	})
	page.OnPageError(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		problems = append(problems, "page error: "+err.Error())
	})

	report := (&url.URL{Scheme: "file", Path: filepath.Join(dir, "report.html")}).String()
	if _, err := page.Goto(report, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateLoad}); err != nil {
		t.Fatal(err)
	}
	expanded, err := page.Locator(`.crit[data-target="d-ac-2"]`).GetAttribute("aria-expanded")
	if err != nil {
		t.Fatal(err)
	}
	if expanded != "true" {
		t.Errorf("the page did not open the first failed criterion on load: aria-expanded=%q", expanded)
	}
	// Open every criterion card the script left closed, then bring each
	// lazy photo into view in turn and wait for it to load or fail.
	if _, err := page.Evaluate(`async () => {
		document.querySelectorAll('.crit[aria-expanded="false"]').forEach(r => r.click());
		for (const img of document.images) {
			img.scrollIntoView();
			await new Promise(done => {
				if (img.complete && img.naturalWidth > 0) return done();
				img.addEventListener('load', done, {once: true});
				img.addEventListener('error', done, {once: true});
				setTimeout(done, 5000);
			});
		}
	}`); err != nil {
		t.Fatal(err)
	}
	broken, err := page.Evaluate(`() => Array.from(document.images).filter(i => i.naturalWidth === 0).map(i => i.getAttribute('src'))`)
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := broken.([]any); len(list) > 0 {
		t.Errorf("photos that did not load: %v", list)
	}
	images, err := page.Evaluate(`() => document.images.length`)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := images.(int); n < 7 {
		t.Errorf("%v photos on the page, want the sample's 7", images)
	}

	pwned, err := page.Evaluate(`() => window.pwned === undefined ? 0 : window.pwned`)
	if err != nil {
		t.Fatal(err)
	}
	if pwned != 0 {
		t.Errorf("hostile text ran: window.pwned = %v", pwned)
	}
	text, err := page.Locator("#d-ac-1").InnerText()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "<script>window.pwned=1</script>") {
		t.Errorf("the hostile reasoning is not shown as text: %q", text)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(problems) > 0 {
		t.Errorf("console errors or warnings:\n%s", strings.Join(problems, "\n"))
	}
	prefix := (&url.URL{Scheme: "file", Path: dir + "/"}).String()
	for _, u := range requests {
		if !strings.HasPrefix(u, prefix) {
			t.Errorf("request outside the report folder: %s", u)
		}
	}
	if !slices.Contains(requests, report) || len(requests) < 8 {
		t.Errorf("only %d requests seen; the listener is not recording: %v", len(requests), requests)
	}
	t.Logf("%d requests, all under the report folder; %v photos loaded", len(requests), images)
}
