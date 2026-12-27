// Package sweep is the baseline sweep: after the criteria, the runner
// visits each page and endpoint the change touches and records console
// errors, failed requests, server log errors and accessibility violations.
// Every finding it raises is anchored to a route and cites its evidence.
package sweep

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
)

var (
	// quotedPath is a quoted path in source, with an optional method.
	quotedPath = regexp.MustCompile("[\"'`]((?:[A-Z]+ )?/[A-Za-z0-9._~:/{}-]*)[\"'`]")
	// methodPrefix is an HTTP method before a path.
	methodPrefix = regexp.MustCompile(`^([A-Z]+)\s+`)
	// serverError is a server log line that reports a failure. A default
	// to tune: apps word their errors in many ways.
	serverError = regexp.MustCompile(`(?i)\b(error|panic|fatal|exception|traceback)\b`)
	// notSlug is what a folder name built from a route cannot hold.
	notSlug = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

// staticFile is true for a path to an asset, never a page or an endpoint.
func staticFile(p string) bool {
	switch path.Ext(p) {
	case ".js", ".mjs", ".css", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp", ".woff", ".woff2", ".ttf":
		return true
	}
	return false
}

// normalise turns a route as written, with an optional method and query,
// into a GET path to visit, or "" when it is not one.
func normalise(raw string) string {
	raw = strings.TrimSpace(raw)
	if m := methodPrefix.FindStringSubmatch(raw); m != nil {
		if m[1] != http.MethodGet {
			return ""
		}
		raw = raw[len(m[0]):]
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.ContainsAny(raw, "{}:") || staticFile(raw) {
		return ""
	}
	if raw != "/" {
		raw = strings.TrimSuffix(raw, "/")
	}
	// A path with . or .. segments, or doubled slashes, is not swept: the
	// sweep visits only what the change names, never what it resolves to.
	if path.Clean(raw) != raw {
		return ""
	}
	return raw
}

// Routes returns the GET paths the change touches: each criterion's route
// and each quoted path on an added line of the diff. Paths with
// parameters, assets and other methods are left out, since the sweep never
// guesses an ID or sends anything but GET. From the diff, a bare "/" is
// too common to mean the home page; a criterion names it when it matters.
func Routes(diff string, criteria []contract.Criterion) []string {
	seen := map[string]bool{}
	for _, c := range criteria {
		if p := normalise(c.Route); p != "" {
			seen[p] = true
		}
	}
	for line := range strings.Lines(diff) {
		// A +++ header never matches: its quoted name starts a/ or b/.
		if !strings.HasPrefix(line, "+") {
			continue
		}
		for _, m := range quotedPath.FindAllStringSubmatch(line, -1) {
			if p := normalise(m[1]); p != "" && p != "/" {
				seen[p] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// Visitor opens a page in the browser. *browser.Browser is one.
type Visitor interface {
	Visit(ctx context.Context, rawURL string, opts browser.VisitOptions) (browser.Visit, error)
}

// Deps is what the sweep needs.
type Deps struct {
	Security *contract.SecurityConfig
	Browser  Visitor
	// State is the storage state of the role the sweep visits as.
	State *playwright.StorageState
	// Client reaches the app, such as one dialling through the sandbox.
	Client *http.Client
	// LogStart reads the clock that timestamps the app logs.
	LogStart func(context.Context) (time.Time, error)
	// Logs returns the app's server log since a time.
	Logs      func(ctx context.Context, since time.Time) (string, error)
	Evidence  *capture.Writer
	BaseURL   string
	Lock      *browser.Lock
	Viewports []contract.Viewport
}

// Outcome is what the sweep found.
type Outcome struct {
	Findings []contract.Finding
	Items    []contract.EvidenceItem
	// Shots are the head photos of each page at each viewport, for the
	// visual comparison. They are evidence only once they differ from base.
	Shots []Shot
	// Counts summarise what the sweep saw. A problem seen at several
	// viewports counts once. VisualChanges is the visual comparison's.
	Counts contract.Sweep
	// Warnings are for the report, such as a pre-existing check that was
	// skipped because base did not boot.
	Warnings []contract.Warning
	// fiveXXs are the 5xx findings, for PreExisting to check on base.
	fiveXXs []fiveXX
	// evidence redacts the base failures a warning quotes.
	evidence *capture.Writer
}

// fiveXX is a 5xx the sweep raised a finding for.
type fiveXX struct {
	finding int
	// path is the swept route.
	path string
	// request is "METHOD /path" of a request the page made, or "" for the
	// route's own answer.
	request string
	// viewport is the first one head saw it at.
	viewport contract.Viewport
}

// bodyCap is how much of an endpoint's answer the sweep keeps. A default
// to tune.
const bodyCap = 64 << 10

// sweeper holds one run's state.
type sweeper struct {
	deps Deps
	out  Outcome
	n    counts
}

// counts are what the sweep saw, summed over its routes.
type counts struct {
	pages, console, failed, server, axe int
	checked, redacted                   int
}

// Run sweeps each path. A path the lock refuses is skipped. A page is
// visited in the browser at each viewport; anything else is fetched once.
func Run(ctx context.Context, deps Deps, paths []string) (Outcome, error) {
	s := &sweeper{deps: deps}
	for _, raw := range paths {
		p := normalise(raw)
		if p == "" {
			continue
		}
		// p is a clean absolute path, so it only ever extends the base.
		target := strings.TrimSuffix(deps.BaseURL, "/") + p
		if deps.Lock.Check(target) != nil {
			continue
		}
		if err := s.route(ctx, p, target); err != nil {
			return Outcome{}, err
		}
	}
	if deps.Security != nil && deps.Security.Level != "off" {
		s.out.Warnings = append(s.out.Warnings, contract.Warning{
			Code:    "probe_tool_missing",
			Message: fmt.Sprintf("The security probe is unavailable. Only sweep response bodies were checked for redaction. Responses checked: %d. Redaction matches: %d.", s.n.checked, s.n.redacted),
		})
	}
	Renumber(s.out.Findings)
	s.out.evidence = deps.Evidence
	n := s.n
	s.out.Counts = contract.Sweep{Pages: &n.pages, ConsoleErrors: &n.console, FailedRequests: &n.failed,
		ServerLogErrors: &n.server, AxeViolations: &n.axe}
	return s.out, nil
}

// route sweeps one path.
func (s *sweeper) route(ctx context.Context, p, target string) error {
	since, err := s.deps.LogStart(ctx)
	if err != nil {
		return fmt.Errorf("sweep %s: start server log window: %w", p, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("sweep %s: %w", p, err)
	}
	resp, err := s.deps.Client.Do(req)
	if err != nil {
		return fmt.Errorf("sweep %s: %w", p, err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, bodyCap))
	_ = resp.Body.Close()
	s.n.pages++
	if resp.Request != nil && resp.Request.URL.String() == target {
		if err := s.checkRedaction(p, body); err != nil {
			return err
		}
	}

	html := strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html")
	failed := -1
	if !html && resp.StatusCode >= 400 {
		item, err := s.exchange(ctx, p, target, resp, body)
		if err != nil {
			return err
		}
		if resp.StatusCode >= 500 {
			failed = s.finding(p, "runtime", contract.SeverityHigh, fmt.Sprintf("GET %s answered %d", p, resp.StatusCode),
				fmt.Sprintf("A GET of %s, which the change touches, answered %d.", p, resp.StatusCode), "", item)
			s.out.fiveXXs = append(s.out.fiveXXs, fiveXX{finding: failed, path: p})
		}
	}
	if html {
		if err := s.pages(ctx, p, target); err != nil {
			return err
		}
	}
	return s.serverLog(ctx, p, since, failed)
}

// Check only the bounded response already read by the sweep. A redaction
// match alone says nothing about whether a security defect exists.
func (s *sweeper) checkRedaction(p string, body []byte) error {
	cfg := s.deps.Security
	if cfg == nil || cfg.Level == "off" {
		return nil
	}
	for _, pattern := range cfg.ExcludePaths {
		match, err := path.Match(pattern, p)
		if err != nil {
			return fmt.Errorf("invalid security exclusion: %w", err)
		}
		if match {
			return nil
		}
	}
	s.n.checked++
	if text := string(body); s.deps.Evidence.Redact(text) != text {
		s.n.redacted++
	}
	return nil
}

// pages visits a page at each viewport and raises one finding per problem
// across them.
func (s *sweeper) pages(ctx context.Context, p, target string) error {
	type seen struct {
		viewport   contract.Viewport
		console    []string
		failed     []browser.FailedRequest
		violations []browser.AxeViolation
	}
	var visits []seen
	for _, vp := range s.deps.Viewports {
		v, err := s.deps.Browser.Visit(ctx, target, browser.VisitOptions{
			State: s.deps.State, Viewport: browser.Viewport{Width: vp.Width, Height: vp.Height},
		})
		if err != nil {
			return fmt.Errorf("sweep %s at %s: %w", p, vp.Name, err)
		}
		visits = append(visits, seen{viewport: vp, console: v.Console, failed: v.Failed, violations: v.Violations})
		if len(v.Photo) > 0 {
			s.out.Shots = append(s.out.Shots, Shot{Path: p, Viewport: vp, PNG: v.Photo})
		}
	}

	var console strings.Builder
	var messages []string
	for _, v := range visits {
		for _, m := range v.console {
			fmt.Fprintf(&console, "[%s] %s\n", v.viewport.Name, m)
			if !slices.Contains(messages, m) {
				messages = append(messages, m)
			}
		}
	}
	s.n.console += len(messages)
	if len(messages) > 0 {
		item, err := s.write(ctx, p, "console.txt", contract.EvidenceLog, "console", "text/plain",
			"Console errors while loading GET "+p, []byte(console.String()))
		if err != nil {
			return err
		}
		s.finding(p, "runtime", contract.SeverityMedium, "Console errors on GET "+p,
			"Loading "+p+" logged:\n\n"+bullets(messages), "", item)
	}

	// Every request the page made itself that failed is recorded; one that
	// answered 5xx is a finding. A 4xx is often expected, such as a 401
	// before sign-in, so it is evidence only.
	type failedAt struct {
		Viewport string `json:"viewport"`
		browser.FailedRequest
	}
	type firstAt struct {
		browser.FailedRequest
		viewport contract.Viewport
	}
	var failed []failedAt
	byKey := map[string]firstAt{}
	distinct := map[string]bool{}
	for _, v := range visits {
		for _, f := range v.failed {
			failed = append(failed, failedAt{Viewport: v.viewport.Name, FailedRequest: f})
			distinct[fmt.Sprintf("%s %s %d", f.Method, f.URL, f.Status)] = true
			if key := requestKey(f); f.Status >= 500 {
				if _, ok := byKey[key]; !ok {
					byKey[key] = firstAt{FailedRequest: f, viewport: v.viewport}
				}
			}
		}
	}
	s.n.failed += len(distinct)
	if len(failed) > 0 {
		raw, _ := json.MarshalIndent(failed, "", "  ")
		item, err := s.write(ctx, p, "failed-requests.json", contract.EvidenceLog, "failed_requests", "application/json",
			"Requests from GET "+p+" that failed", raw)
		if err != nil {
			return err
		}
		for _, key := range slices.Sorted(maps.Keys(byKey)) {
			f := byKey[key]
			i := s.finding(p, "runtime", contract.SeverityHigh, fmt.Sprintf("%s answered %d while loading GET %s", key, f.Status, p),
				fmt.Sprintf("Loading %s made %s, which answered %d.", p, key, f.Status), "", item)
			s.out.fiveXXs = append(s.out.fiveXXs, fiveXX{finding: i, path: p, request: key, viewport: f.viewport})
		}
	}

	byRule := map[string][]browser.AxeViolation{}
	perViewport := map[string][]browser.AxeViolation{}
	for _, v := range visits {
		perViewport[v.viewport.Name] = v.violations
		for _, x := range v.violations {
			byRule[x.ID] = append(byRule[x.ID], x)
		}
	}
	s.n.axe += len(byRule)
	if len(byRule) == 0 {
		return nil
	}
	raw, _ := json.MarshalIndent(map[string]any{"axe_core": browser.AxeVersion, "violations": perViewport}, "", "  ")
	item, err := s.write(ctx, p, "axe.json", contract.EvidenceMetric, "axe", "application/json",
		"axe-core results for GET "+p, raw)
	if err != nil {
		return err
	}
	for _, rule := range slices.Sorted(maps.Keys(byRule)) {
		vs := byRule[rule]
		var nodes []string
		for _, x := range vs {
			for _, n := range x.Nodes {
				if !slices.Contains(nodes, n) {
					nodes = append(nodes, n)
				}
			}
		}
		sev := contract.SeverityLow
		if slices.ContainsFunc(vs, func(x browser.AxeViolation) bool { return x.Impact == "critical" || x.Impact == "serious" }) {
			sev = contract.SeverityMedium
		}
		body := cmp.Or(vs[0].Help, rule) + ".\n\nElements:\n\n" + bullets(nodes)
		if vs[0].HelpURL != "" {
			body += "\nSee " + vs[0].HelpURL
		}
		s.finding(p, "accessibility", sev, "Accessibility: "+rule+" on GET "+p, body, "axe:"+rule, item)
	}
	return nil
}

// serverLog records the server's error lines from the visit window. They
// join the route's 5xx finding, at index failed, when there is one, else
// make their own.
func (s *sweeper) serverLog(ctx context.Context, p string, since time.Time, failed int) error {
	logs, err := s.deps.Logs(ctx, since)
	if err != nil {
		return fmt.Errorf("sweep %s: server log: %w", p, err)
	}
	var errs []string
	for line := range strings.Lines(logs) {
		if serverError.MatchString(line) {
			errs = append(errs, strings.TrimRight(line, "\r\n"))
		}
	}
	s.n.server += len(errs)
	if len(errs) == 0 {
		return nil
	}
	item, err := s.write(ctx, p, "server.log", contract.EvidenceLog, "server", "text/plain",
		"Server log errors while loading GET "+p, []byte(strings.Join(errs, "\n")+"\n"))
	if err != nil {
		return err
	}
	if failed >= 0 {
		f := &s.out.Findings[failed]
		if item.ID != "" {
			f.EvidenceIDs = append(f.EvidenceIDs, item.ID)
		}
		f.Body += "\n\nThe server logged:\n\n" + s.deps.Evidence.Redact(bullets(errs))
		return nil
	}
	s.finding(p, "runtime", contract.SeverityMedium, "Server log errors while loading GET "+p,
		"While "+p+" loaded, the server logged:\n\n"+bullets(errs), "", item)
	return nil
}

// exchange records an endpoint's answer.
func (s *sweeper) exchange(ctx context.Context, p, target string, resp *http.Response, body []byte) (contract.EvidenceItem, error) {
	raw, _ := json.MarshalIndent(map[string]any{
		"request":  map[string]string{"method": http.MethodGet, "url": target},
		"response": map[string]any{"status": resp.StatusCode, "content_type": resp.Header.Get("Content-Type"), "body": string(body)},
	}, "", "  ")
	done := 1
	return s.writeMeta(ctx, p, "exchange.json", capture.Meta{
		Kind: contract.EvidenceNetwork, Subkind: "exchange", MediaType: "application/json",
		Alt: fmt.Sprintf("GET %s answered %d", p, resp.StatusCode), RequestsCompleted: &done,
	}, raw)
}

func (s *sweeper) write(ctx context.Context, p, name string, kind contract.EvidenceKind, subkind, mediaType, alt string, data []byte) (contract.EvidenceItem, error) {
	return s.writeMeta(ctx, p, name, capture.Meta{Kind: kind, Subkind: subkind, MediaType: mediaType, Alt: alt}, data)
}

// writeMeta records one file of the sweep. A file over its size cap is left
// out: the writer lists it as dropped, writeMeta returns no item, and the
// sweep carries on. Any other error fails the sweep.
func (s *sweeper) writeMeta(ctx context.Context, p, name string, meta capture.Meta, data []byte) (contract.EvidenceItem, error) {
	meta.Stage, meta.Source, meta.Tool = contract.StageSweep, capture.SourceTool, "sweep"
	item, err := s.deps.Evidence.Write(ctx, path.Join("sweep", slug(p), name), data, meta)
	if errors.Is(err, capture.ErrDropped) {
		return contract.EvidenceItem{}, nil
	}
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("sweep %s: %w", p, err)
	}
	s.out.Items = append(s.out.Items, item)
	return item, nil
}

// leftOut is what a finding's body says when its evidence was over the
// size cap.
const leftOut = "\n\nIts evidence was over the size cap and was left out, so this finding is not confirmed."

// finding adds a finding anchored to GET p and returns its index. It is
// confirmed when it cites item; an item left out for size leaves it
// unconfirmed, since a confirmed finding must cite its evidence.
func (s *sweeper) finding(p, category string, sev contract.Severity, title, body, rule string, item contract.EvidenceItem) int {
	f := contract.Finding{
		Severity: sev, Category: category, Title: title, Rule: rule,
		Route: &contract.FindingRoute{Method: http.MethodGet, Path: p}, Source: string(contract.StageSweep),
		Confirmed: true, EvidenceIDs: []string{item.ID},
	}
	if item.ID == "" {
		f.Confirmed, f.EvidenceIDs = false, []string{}
		body += leftOut
	}
	f.Body = s.deps.Evidence.Redact(body)
	s.out.Findings = append(s.out.Findings, f)
	return len(s.out.Findings) - 1
}

func bullets(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString("- " + l + "\n")
	}
	return b.String()
}

// requestKey names a request a page made by its method and path.
func requestKey(f browser.FailedRequest) string {
	return f.Method + " " + pathOf(f.URL)
}

func pathOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return cmp.Or(u.Path, "/")
}

// slug turns a route into a folder name.
func slug(p string) string {
	s := strings.Trim(notSlug.ReplaceAllString(p, "-"), "-")
	return cmp.Or(strings.ToLower(s), "root")
}
