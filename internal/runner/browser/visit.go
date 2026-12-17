package browser

import (
	"context"
	_ "embed" // axe-core is embedded
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/mxschmitt/playwright-go"
)

// axeSource is axe-core 4.14.1, vendored with its licence in axe/.
//
//go:embed axe/axe.min.js
var axeSource string

// AxeVersion is the vendored axe-core's version.
const AxeVersion = "4.14.1"

// axeRun runs axe-core over the page with the WCAG 2.x A and AA rules and
// returns each violation with the selectors of the elements that break it.
// Best-practice rules are left out: they are advice, not a standard.
const axeRun = `async () => {
  const r = await axe.run(document, {
    runOnly: {type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]},
    resultTypes: ["violations"],
  });
  return r.violations.map((v) => ({
    id: v.id, impact: v.impact || "", help: v.help, help_url: v.helpUrl,
    nodes: v.nodes.map((n) => n.target.join(" ")),
  }));
}`

// AxeViolation is one axe-core rule a page breaks.
type AxeViolation struct {
	ID      string   `json:"id"`
	Impact  string   `json:"impact"`
	Help    string   `json:"help"`
	HelpURL string   `json:"help_url"`
	Nodes   []string `json:"nodes"`
}

// FailedRequest is a request to the app that answered 4xx or 5xx.
type FailedRequest struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	Status int    `json:"status"`
}

// Visit is what one sweep visit saw.
type Visit struct {
	URL    string
	Status int
	// Console holds console errors and uncaught exceptions, in order.
	Console []string
	// Failed are requests to the app that answered 4xx or 5xx.
	Failed []FailedRequest
	// Blocked are URLs the target lock refused.
	Blocked    []string
	Violations []AxeViolation
	// Photo is a PNG of the whole page.
	Photo []byte
}

// VisitOptions configure one sweep visit.
type VisitOptions struct {
	// State is the role's storage state from Login; nil means logged out.
	State *playwright.StorageState
	// Viewport is the page size. Zero means 1280 by 800.
	Viewport Viewport
}

// Visit opens rawURL in a fresh context with no recording, waits for it to
// settle, runs axe-core and photographs the whole page. The page's own
// Content-Security-Policy is bypassed so axe-core can be injected.
func (b *Browser) Visit(ctx context.Context, rawURL string, opts VisitOptions) (Visit, error) {
	if err := b.lock.Check(rawURL); err != nil {
		return Visit{}, err
	}
	vp := opts.Viewport
	if vp.Width == 0 || vp.Height == 0 {
		vp = Viewport{Width: 1280, Height: 800}
	}
	copts := playwright.BrowserNewContextOptions{
		Viewport:  &playwright.Size{Width: vp.Width, Height: vp.Height},
		BypassCSP: playwright.Bool(true),
	}
	if opts.State != nil {
		copts.StorageState = opts.State.ToOptionalStorageState()
	}
	bctx, blocked, err := b.newContext(ctx, copts)
	if err != nil {
		return Visit{}, err
	}
	defer func() { _ = bctx.Close() }()
	page, err := bctx.NewPage()
	if err != nil {
		return Visit{}, fmt.Errorf("new page: %w", err)
	}

	v := Visit{URL: rawURL}
	var mu sync.Mutex
	page.OnConsole(func(m playwright.ConsoleMessage) {
		if m.Type() == "error" {
			mu.Lock()
			v.Console = append(v.Console, m.Text())
			mu.Unlock()
		}
	})
	page.OnPageError(func(err error) {
		mu.Lock()
		v.Console = append(v.Console, uncaught(err))
		mu.Unlock()
	})
	page.OnResponse(func(r playwright.Response) {
		if r.Status() >= 400 && b.lock.Allows(r.URL()) {
			mu.Lock()
			v.Failed = append(v.Failed, FailedRequest{Method: r.Request().Method(), URL: r.URL(), Status: r.Status()})
			mu.Unlock()
		}
	})

	resp, err := page.Goto(rawURL)
	if err != nil {
		return Visit{}, fmt.Errorf("visit %s: %w", rawURL, err)
	}
	if resp != nil {
		v.Status = resp.Status()
	}
	_ = page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateLoad})
	_ = page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateNetworkidle, Timeout: playwright.Float(3000)})

	if _, err := page.AddScriptTag(playwright.PageAddScriptTagOptions{Content: playwright.String(axeSource)}); err != nil {
		return Visit{}, fmt.Errorf("inject axe-core into %s: %w", rawURL, err)
	}
	raw, err := page.Evaluate(axeRun)
	if err != nil {
		return Visit{}, fmt.Errorf("run axe-core on %s: %w", rawURL, err)
	}
	if v.Violations, err = violations(raw); err != nil {
		return Visit{}, fmt.Errorf("read axe-core's answer on %s: %w", rawURL, err)
	}
	if v.Photo, err = page.Screenshot(playwright.PageScreenshotOptions{FullPage: playwright.Bool(true)}); err != nil {
		return Visit{}, fmt.Errorf("photograph %s: %w", rawURL, err)
	}
	v.Blocked = blocked.take()
	mu.Lock()
	defer mu.Unlock()
	return v, nil
}

// violations reads what axeRun returned.
func violations(raw any) ([]AxeViolation, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller wraps it
	}
	var out []AxeViolation
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err //nolint:wrapcheck // the caller wraps it
	}
	for _, v := range out {
		if v.ID == "" {
			return nil, errors.New("a violation has no rule ID")
		}
	}
	return out, nil
}

// uncaught is the console line for an error the page did not catch: its
// name and message, such as "uncaught TypeError: x is null".
func uncaught(err error) string {
	var pw *playwright.Error
	if errors.As(err, &pw) {
		if pw.Name != "" {
			return "uncaught " + pw.Name + ": " + pw.Message
		}
		return "uncaught: " + pw.Message
	}
	return "uncaught: " + err.Error()
}
