package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/mxschmitt/playwright-go"
)

// Scan is what one page offers a crawl: its title and first heading, its
// links and its forms. Every string came from the app.
type Scan struct {
	// URL is where the page ended up, after any redirect.
	URL     string
	Status  int
	Title   string
	Heading string
	Links   []ScanLink
	Forms   []ScanForm
	// Refused are requests other than GET and HEAD that the page tried to
	// make, which the scan aborted. A scan never changes the app's data.
	Refused []string
	// Blocked are URLs the target lock refused.
	Blocked []string
}

// ScanLink is a link on a page: its text and absolute URL.
type ScanLink struct {
	Text string `json:"text"`
	Href string `json:"href"`
}

// ScanForm is a form on a page. Action is absolute.
type ScanForm struct {
	Method string   `json:"method"`
	Action string   `json:"action"`
	Submit []string `json:"submit"`
	Fields []string `json:"fields"`
}

// ScanOptions configure one scan.
type ScanOptions struct {
	// State is the role's storage state from Login; nil means logged out.
	State *playwright.StorageState
}

// scanRead reads a page without touching it.
const scanRead = `() => {
  const text = (el) => ((el && (el.innerText || el.textContent)) || "").trim();
  return {
    title: document.title || "",
    heading: text(document.querySelector("h1")),
    links: Array.from(document.querySelectorAll("a[href]")).map((a) => ({
      text: text(a) || a.getAttribute("aria-label") || a.title || "",
      href: a.href,
    })),
    forms: Array.from(document.forms).map((f) => ({
      method: (f.getAttribute("method") || "get").toUpperCase(),
      action: f.action,
      submit: Array.from(f.querySelectorAll("button:not([type]), button[type=submit], input[type=submit], input[type=image]"))
        .map((b) => text(b) || b.value || b.getAttribute("aria-label") || ""),
      fields: Array.from(f.querySelectorAll("input:not([type=hidden]):not([type=submit]):not([type=button]):not([type=image]), select, textarea"))
        .map((i) => text(i.labels && i.labels[0]) || i.getAttribute("aria-label") || i.name || ""),
    })),
  };
}`

// Scan opens rawURL in a fresh context as the role in opts and reads its
// title, heading, links and forms. It clicks nothing and fills nothing.
// Any request other than GET or HEAD, such as a script posting on load, is
// aborted and listed in Refused, so a scan cannot submit a form.
func (b *Browser) Scan(ctx context.Context, rawURL string, opts ScanOptions) (Scan, error) {
	if err := b.lock.Check(rawURL); err != nil {
		return Scan{}, err
	}
	copts := playwright.BrowserNewContextOptions{}
	if opts.State != nil {
		copts.StorageState = opts.State.ToOptionalStorageState()
	}
	bctx, blocked, err := b.newContext(ctx, copts)
	if err != nil {
		return Scan{}, err
	}
	defer func() { _ = bctx.Close() }()

	var mu sync.Mutex
	var refused []string
	// A context route added later runs first; GET and HEAD fall back to the
	// target lock's route.
	err = bctx.Route("**", func(r playwright.Route) {
		req := r.Request()
		if m := req.Method(); m != "GET" && m != "HEAD" {
			mu.Lock()
			refused = append(refused, m+" "+req.URL())
			mu.Unlock()
			_ = r.Abort("blockedbyclient")
			return
		}
		_ = r.Fallback()
	})
	if err != nil {
		return Scan{}, fmt.Errorf("refuse writes in the scan context: %w", err)
	}
	page, err := bctx.NewPage()
	if err != nil {
		return Scan{}, fmt.Errorf("new page: %w", err)
	}
	s := Scan{URL: rawURL}
	resp, err := page.Goto(rawURL)
	if err != nil {
		return Scan{}, fmt.Errorf("scan %s: %w", rawURL, err)
	}
	if resp != nil {
		s.Status = resp.Status()
	}
	_ = page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateNetworkidle, Timeout: playwright.Float(3000)})
	s.URL = page.URL()
	raw, err := page.Evaluate(scanRead)
	if err != nil {
		return Scan{}, fmt.Errorf("read %s: %w", rawURL, err)
	}
	enc, err := json.Marshal(raw)
	if err != nil {
		return Scan{}, fmt.Errorf("read %s: %w", rawURL, err)
	}
	var read struct {
		Title   string     `json:"title"`
		Heading string     `json:"heading"`
		Links   []ScanLink `json:"links"`
		Forms   []ScanForm `json:"forms"`
	}
	if err := json.Unmarshal(enc, &read); err != nil {
		return Scan{}, fmt.Errorf("read %s: %w", rawURL, err)
	}
	s.Title, s.Heading, s.Links, s.Forms = read.Title, read.Heading, read.Links, read.Forms
	s.Blocked = blocked.take()
	mu.Lock()
	defer mu.Unlock()
	s.Refused = refused
	return s, nil
}
