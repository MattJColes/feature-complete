// Package crawl is fcx map init's crawl: breadth-first over the app's
// same-origin links as each role, reading each page's title, heading, links
// and forms for a draft Feature Map. It opens pages and nothing more: it
// never clicks, fills or submits, and the browser's scan refuses any write a
// page's own script tries.
package crawl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// DefaultMaxPages is how many pages a crawl opens for each role. A default
// to tune.
const DefaultMaxPages = 50

var (
	// signOut matches links that would end the role's session.
	signOut = regexp.MustCompile(`(?i)(log|sign)[-_]?(out|off)`)
	// download matches links to files rather than pages.
	download = regexp.MustCompile(`(?i)\.(csv|pdf|zip|gz|tar|xlsx?|docx?|json|xml|txt|png|jpe?g|gif|svg|mp4|webm)$`)
)

// ScanFunc opens one URL as a role ("" for logged out) and reads it.
type ScanFunc func(ctx context.Context, role, rawURL string) (browser.Scan, error)

// Options configure one crawl.
type Options struct {
	// Base is the app's base URL; the crawl starts at its root.
	Base string
	// LoginPath is never crawled, since the roles are already logged in.
	LoginPath string
	// Roles are crawled in order. None means one logged-out crawl.
	Roles []string
	// MaxPages caps the pages opened for each role. Zero means
	// DefaultMaxPages.
	MaxPages int
	// Lock is the target lock; nothing it refuses is opened.
	Lock *browser.Lock
	Scan ScanFunc
	// Log receives a line for each page that could not be read.
	Log io.Writer
}

// Run crawls the app and returns what it saw, pages in the order first
// reached. A page that fails or answers 4xx or 5xx is left out. A crawl that
// reaches no page at all is an error.
func Run(ctx context.Context, o Options) (featuremap.Crawl, error) {
	if o.Lock == nil || o.Scan == nil {
		return featuremap.Crawl{}, errors.New("crawl: no target lock or scanner")
	}
	root, err := url.Parse(o.Base)
	if err != nil || !o.Lock.Allows(o.Base) {
		return featuremap.Crawl{}, fmt.Errorf("crawl: the base URL %q is not the app", o.Base)
	}
	root.Path, root.RawQuery, root.Fragment = "/", "", ""
	if o.MaxPages <= 0 {
		o.MaxPages = DefaultMaxPages
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
	roles := o.Roles
	if len(roles) == 0 {
		roles = []string{""}
	}
	c := &crawler{o: o, root: root, index: map[string]int{}, skipped: map[string]bool{}}
	for _, role := range roles {
		if err := c.crawlAs(ctx, role); err != nil {
			return featuremap.Crawl{}, err
		}
	}
	if len(c.out.Pages) == 0 {
		return featuremap.Crawl{}, errors.New("crawl: no page could be read; check the base URL and the login")
	}
	c.out.Roles = slices.Clone(o.Roles)
	return c.out, nil
}

type crawler struct {
	o       Options
	root    *url.URL
	out     featuremap.Crawl
	index   map[string]int // path to its place in out.Pages
	skipped map[string]bool
}

// crawlAs runs one breadth-first crawl as role.
func (c *crawler) crawlAs(ctx context.Context, role string) error {
	queue := []string{"/"}
	queued := map[string]bool{"/": true}
	for opened := 0; len(queue) > 0 && opened < c.o.MaxPages; opened++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("crawl: %w", err)
		}
		p := queue[0]
		queue = queue[1:]
		target := *c.root
		target.Path = p
		s, err := c.o.Scan(ctx, role, target.String())
		if err != nil {
			fmt.Fprintf(c.o.Log, "crawl: %s %s: %v\n", who(role), p, err)
			continue
		}
		final, ok := c.samePath(s.URL)
		if !ok || s.Status >= 400 || c.ignored(final) {
			continue
		}
		queued[final] = true
		page := c.record(role, final, s)
		for _, l := range page.Links {
			if !queued[l.Path] {
				queued[l.Path] = true
				queue = append(queue, l.Path)
			}
		}
	}
	return nil
}

// record adds what role saw at p, or adds role to a page another role saw,
// and returns the page.
func (c *crawler) record(role, p string, s browser.Scan) featuremap.Page {
	page := featuremap.Page{Path: p, Title: s.Title, Heading: s.Heading}
	for _, l := range s.Links {
		lp, ok := c.samePath(l.Href)
		if !ok || lp == p {
			continue
		}
		if c.ignored(lp) || download.MatchString(lp) {
			if (signOut.MatchString(lp) || download.MatchString(lp)) && !c.skipped[lp] {
				c.skipped[lp] = true
				c.out.Skipped = append(c.out.Skipped, featuremap.Link{Text: l.Text, Path: lp})
			}
			continue
		}
		if !slices.ContainsFunc(page.Links, func(x featuremap.Link) bool { return x.Path == lp }) {
			page.Links = append(page.Links, featuremap.Link{Text: l.Text, Path: lp})
		}
	}
	for _, f := range s.Forms {
		action := f.Action
		if ap, ok := c.samePath(f.Action); ok {
			action = ap
		}
		page.Forms = append(page.Forms, featuremap.Form{Method: f.Method, Action: action, Submit: f.Submit, Fields: f.Fields})
	}
	if i, ok := c.index[p]; ok {
		if role != "" && !slices.Contains(c.out.Pages[i].Roles, role) {
			c.out.Pages[i].Roles = append(c.out.Pages[i].Roles, role)
		}
		return page
	}
	if role != "" {
		page.Roles = []string{role}
	}
	c.index[p] = len(c.out.Pages)
	c.out.Pages = append(c.out.Pages, page)
	return page
}

// samePath is the cleaned path of raw when it is on the app's own origin,
// with its query and fragment dropped, so a page is opened once.
func (c *crawler) samePath(raw string) (string, bool) {
	u, err := c.root.Parse(raw)
	if err != nil || u.Scheme != c.root.Scheme || u.Host != c.root.Host || !c.o.Lock.Allows(u.String()) {
		return "", false
	}
	p := path.Clean("/" + u.Path)
	return p, true
}

// ignored reports whether a path is never opened: the login page and
// anything that would sign the role out.
func (c *crawler) ignored(p string) bool {
	login := c.o.LoginPath
	if login != "" && strings.TrimSuffix(p, "/") == strings.TrimSuffix(path.Clean("/"+login), "/") {
		return true
	}
	return signOut.MatchString(p)
}

func who(role string) string {
	if role == "" {
		return "logged out"
	}
	return "as " + role
}
