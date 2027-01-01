package browser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/runner/gateway"
)

// Evidence file names inside an attempt's directory.
const (
	VideoFile = "video.webm"
	TraceFile = "trace.zip"
	HARFile   = "network.har.zip"
)

// serverVideoDir is where the Playwright server writes recordings before
// Video.SaveAs copies them back. It is inside the server container's tmpfs.
const serverVideoDir = "/tmp/fc-video"

// launchOptions asks the server for the full chromium channel: the headless
// shell reads no managed policy, and the policy carries the HSTS bypass and
// the no-proxy rule.
const launchOptions = `{"channel":"chromium","headless":true}`

// InstallDriver makes sure playwright-go's driver (Node and the Playwright
// package) is on disk and returns its directory. Browsers are not
// installed: they live in the server container. PLAYWRIGHT_DRIVER_PATH
// overrides the directory, for offline machines. Processes that install at
// once take turns, so none runs a driver another is still unpacking.
func InstallDriver(log io.Writer) (dir string, err error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("install the Playwright driver: %w", err)
	}
	unlock, err := lockFile(filepath.Join(cache, "feature-complete", "playwright-driver.lock"))
	if err != nil {
		return "", fmt.Errorf("install the Playwright driver: %w", err)
	}
	defer func() {
		if uerr := unlock(); uerr != nil && err == nil {
			err = fmt.Errorf("install the Playwright driver: %w", uerr)
		}
	}()
	opts := runOptions("", log)
	if err := playwright.Install(opts); err != nil {
		return "", fmt.Errorf("install the Playwright driver: %w", err)
	}
	return opts.DriverDirectory, nil
}

func runOptions(driverDir string, log io.Writer) *playwright.RunOptions {
	if log == nil {
		log = io.Discard
	}
	return &playwright.RunOptions{
		DriverDirectory:     driverDir,
		SkipInstallBrowsers: true,
		Verbose:             false,
		Stdout:              log,
		Stderr:              log,
		Logger:              slog.New(slog.NewTextHandler(log, nil)),
	}
}

// Browser is a connection to the sandbox's Playwright server with the
// target lock applied to every context it opens.
type Browser struct {
	headers map[*playwright.StorageState]map[string]string
	pw      *playwright.Playwright
	browser playwright.Browser
	lock    *Lock
	gw      *gateway.Client
}

// Connect starts the local driver and connects it to the Playwright server
// at endpoint.
func Connect(ctx context.Context, endpoint, driverDir string, lock *Lock, log io.Writer) (*Browser, error) {
	return connect(ctx, endpoint, driverDir, lock, log, launchOptions)
}

// ConnectHeaded opens the sandbox server with a visible Chromium window for drive.
func ConnectHeaded(ctx context.Context, endpoint, driverDir string, lock *Lock, log io.Writer) (*Browser, error) {
	return connect(ctx, endpoint, driverDir, lock, log, `{"channel":"chromium","headless":false}`)
}

func connect(_ context.Context, endpoint, driverDir string, lock *Lock, log io.Writer, options string) (*Browser, error) {
	if lock == nil {
		return nil, errors.New("connect the browser: no target lock")
	}
	pw, err := playwright.Run(runOptions(driverDir, log))
	if err != nil {
		return nil, fmt.Errorf("start the Playwright driver: %w", err)
	}
	b, err := pw.Chromium.Connect(endpoint, playwright.BrowserTypeConnectOptions{
		Timeout: playwright.Float(30000),
		Headers: map[string]string{"x-playwright-launch-options": options},
	})
	if err != nil {
		_ = pw.Stop()
		return nil, fmt.Errorf("connect to the browser server: %w", err)
	}
	return &Browser{pw: pw, browser: b, lock: lock}, nil
}

// Close disconnects from the server and stops the local driver.
func (b *Browser) Close() error {
	var errs []error
	if err := b.browser.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close the browser: %w", err))
	}
	if err := b.pw.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("stop the Playwright driver: %w", err))
	}
	return errors.Join(errs...)
}

// blockLog collects the URLs the lock refused in one context.
type blockLog struct {
	mu   sync.Mutex
	urls []string
}

func (l *blockLog) add(u string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.urls = append(l.urls, u)
}

func (l *blockLog) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	urls := l.urls
	l.urls = nil
	return urls
}

// newContext opens a context with service workers blocked, so routing sees
// every request, and the lock on every request and WebSocket.
func (b *Browser) newContext(ctx context.Context, opts playwright.BrowserNewContextOptions) (playwright.BrowserContext, *blockLog, error) {
	opts.ServiceWorkers = playwright.ServiceWorkerPolicyBlock
	bctx, err := b.browser.NewContext(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("new browser context: %w", err)
	}
	blocked := &blockLog{}
	err = bctx.Route("**", func(r playwright.Route) {
		if u := r.Request().URL(); !b.lock.Allows(u) {
			if b.gw != nil && b.gw.Fakes(u) && b.fulfil(ctx, r) {
				return
			}
			blocked.add(u)
			_ = r.Abort("blockedbyclient")
			return
		}
		_ = r.Continue()
	})
	if err == nil {
		err = bctx.RouteWebSocket("**", func(ws playwright.WebSocketRoute) {
			if u := ws.URL(); !b.lock.Allows(u) {
				blocked.add(u)
				ws.Close(playwright.WebSocketRouteCloseOptions{Code: playwright.Int(1008), Reason: playwright.String("blocked_origin")})
				return
			}
			_, _ = ws.ConnectToServer()
		})
	}
	if err != nil {
		_ = bctx.Close()
		return nil, nil, fmt.Errorf("lock the browser context: %w", err)
	}
	return bctx, blocked, nil
}

// Viewport is a page size in CSS pixels.
type Viewport struct {
	Width, Height int
}

// AttemptOptions configure one criterion attempt.
type AttemptOptions struct {
	// Dir receives the video, trace and HAR. It must exist.
	Dir string
	// State is the role's storage state from Login; nil means logged out.
	State *playwright.StorageState
	// Viewport is the page and video size. Zero means 1280 by 800.
	Viewport Viewport
}

// Attempt is one criterion attempt: a fresh context with video, HAR and
// tracing on, from NewAttempt until Close.
type Attempt struct {
	bctx    playwright.BrowserContext
	page    playwright.Page
	lock    *Lock
	blocked *blockLog
	dir     string
	closed  bool
}

// Recording is where an attempt's evidence landed.
type Recording struct {
	Video, Trace, HAR string
}

// NewAttempt opens a context for one attempt and starts recording.
func (b *Browser) NewAttempt(ctx context.Context, opts AttemptOptions) (*Attempt, error) {
	if opts.Dir == "" {
		return nil, errors.New("new attempt: no evidence directory")
	}
	vp := opts.Viewport
	if vp.Width == 0 || vp.Height == 0 {
		vp = Viewport{Width: 1280, Height: 800}
	}
	size := &playwright.Size{Width: vp.Width, Height: vp.Height}
	copts := playwright.BrowserNewContextOptions{
		Viewport:         size,
		RecordVideo:      &playwright.RecordVideo{Dir: playwright.String(serverVideoDir), Size: size},
		RecordHarPath:    playwright.String(filepath.Join(opts.Dir, HARFile)),
		RecordHarContent: playwright.HarContentPolicyAttach,
		RecordHarMode:    playwright.HarModeFull,
	}
	if opts.State != nil {
		b.applyState(&copts, opts.State)
	}
	bctx, blocked, err := b.newContext(ctx, copts)
	if err != nil {
		return nil, err
	}
	// Sources would copy fc-runner's own Go files into the trace.
	if err := bctx.Tracing().Start(playwright.TracingStartOptions{
		Screenshots: playwright.Bool(true),
		Snapshots:   playwright.Bool(true),
		Sources:     playwright.Bool(false),
	}); err != nil {
		_ = bctx.Close()
		return nil, fmt.Errorf("start tracing: %w", err)
	}
	page, err := bctx.NewPage()
	if err != nil {
		_ = bctx.Close()
		return nil, fmt.Errorf("new page: %w", err)
	}
	return &Attempt{bctx: bctx, page: page, lock: b.lock, blocked: blocked, dir: opts.Dir}, nil
}

// Page is the attempt's page, for the browser tool.
func (a *Attempt) Page() playwright.Page { return a.page }

// Goto navigates to rawURL. A URL off the lock is refused before the
// browser sees it.
func (a *Attempt) Goto(ctx context.Context, rawURL string) error {
	if err := a.lock.Check(rawURL); err != nil {
		return err
	}
	return a.Do(ctx, func(p playwright.Page) error {
		_, err := p.Goto(rawURL)
		return err //nolint:wrapcheck // Do wraps it
	})
}

// Do runs one browser action. If the lock refused any request or WebSocket
// while it ran, Do returns a *BlockedError naming the first, even when the
// action itself succeeded, so the tool reports blocked_origin.
func (a *Attempt) Do(ctx context.Context, action func(playwright.Page) error) error {
	// The Playwright API takes no context, so a cancelled caller stops the
	// action at the door rather than running it anyway.
	if err := ctx.Err(); err != nil {
		return err
	}
	a.blocked.take()
	err := action(a.page)
	if err == nil {
		// A request the page starts while loading, such as a WebSocket,
		// can reach the route handler after the load event, so wait for
		// the network to go quiet too. Pages that never go quiet cost
		// the timeout, a default to tune.
		_ = a.page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateLoad})
		_ = a.page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateNetworkidle, Timeout: playwright.Float(3000)})
	}
	if urls := a.blocked.take(); len(urls) > 0 {
		return &BlockedError{URL: urls[0], Also: urls[1:]}
	}
	if err != nil {
		return fmt.Errorf("browser action: %w", err)
	}
	return nil
}

// Close stops tracing, closes the context and saves the video. The files
// are complete only once Close returns.
func (a *Attempt) Close(_ context.Context) (Recording, error) {
	if a.closed {
		return Recording{}, errors.New("attempt already closed")
	}
	a.closed = true
	rec := Recording{
		Video: filepath.Join(a.dir, VideoFile),
		Trace: filepath.Join(a.dir, TraceFile),
		HAR:   filepath.Join(a.dir, HARFile),
	}
	var errs []error
	if err := a.bctx.Tracing().Stop(rec.Trace); err != nil {
		errs = append(errs, fmt.Errorf("save the trace: %w", err))
	}
	video := a.page.Video()
	if err := a.bctx.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close the context: %w", err))
	}
	if video == nil {
		errs = append(errs, errors.New("the page has no video"))
	} else {
		if err := video.SaveAs(rec.Video); err != nil {
			errs = append(errs, fmt.Errorf("save the video: %w", err))
		}
		_ = video.Delete()
	}
	return rec, errors.Join(errs...)
}

// LoginOptions describe one test user's login.
type LoginOptions struct {
	// Role names the user in errors.
	Role string
	// Mode is "ui" (fill the login form) or "api" (POST the form fields).
	Mode string
	// URL is the login page or endpoint on the app.
	URL string
	// Email and Password are the seeded fake credentials.
	Email, Password string
}

// LoginError is a test user who could not log in. Its message names the
// role and never carries the password.
type LoginError struct {
	Role string
	Msg  string
}

func (e *LoginError) Error() string { return fmt.Sprintf("log in as %s: %s", e.Role, e.Msg) }

// Login logs a test user in through a locked context and returns the
// storage state for that role's attempts. The state stays in memory.
func (b *Browser) Login(ctx context.Context, opts LoginOptions) (*playwright.StorageState, error) {
	fail := func(format string, args ...any) error {
		msg := fmt.Sprintf(format, args...)
		if opts.Password != "" {
			msg = strings.ReplaceAll(msg, opts.Password, "[REDACTED]")
		}
		return &LoginError{Role: opts.Role, Msg: msg}
	}
	if err := b.lock.Check(opts.URL); err != nil {
		return nil, fail("%v", err)
	}
	bctx, blocked, err := b.newContext(ctx, playwright.BrowserNewContextOptions{})
	if err != nil {
		return nil, fail("%v", err)
	}
	defer bctx.Close()
	switch opts.Mode {
	case "api":
		resp, err := bctx.Request().Post(opts.URL, playwright.APIRequestContextPostOptions{
			Form: map[string]any{"email": opts.Email, "password": opts.Password},
			// The API request context sits outside the route handlers, so a
			// redirect would leave the lock: follow none.
			MaxRedirects: playwright.Int(0),
		})
		if err != nil {
			return nil, fail("POST %s: %v", opts.URL, err)
		}
		if resp.Status() >= 400 {
			return nil, fail("POST %s answered %d", opts.URL, resp.Status())
		}
	case "ui":
		if err := loginUI(bctx, opts); err != nil {
			return nil, fail("%v", err)
		}
	default:
		return nil, fail("unknown login mode %q", opts.Mode)
	}
	if urls := blocked.take(); len(urls) > 0 {
		return nil, fail("the login tried to leave the app: %s", strings.Join(urls, ", "))
	}
	state, err := bctx.StorageState()
	if err != nil {
		return nil, fail("read the storage state: %v", err)
	}
	if len(state.Cookies) == 0 && len(state.Origins) == 0 {
		return nil, fail("the app kept no cookie or local storage after login")
	}
	return state, nil
}

// emailFields finds the login name field on a typical form.
const emailFields = `input[type=email], input[autocomplete=username], input[name*=email i], input[name*=user i], input[id*=email i], input[id*=user i], input[name*=login i]`

// loginUI fills the first email-like and password fields on the login page,
// submits with Enter and checks the page moved on with a status under 400.
func loginUI(bctx playwright.BrowserContext, opts LoginOptions) error {
	page, err := bctx.NewPage()
	if err != nil {
		return fmt.Errorf("new page: %w", err)
	}
	var mu sync.Mutex
	status := 0
	page.OnResponse(func(r playwright.Response) {
		if r.Request().IsNavigationRequest() && r.Frame() == page.MainFrame() {
			mu.Lock()
			status = r.Status()
			mu.Unlock()
		}
	})
	if _, err := page.Goto(opts.URL); err != nil {
		return fmt.Errorf("open the login page: %w", err)
	}
	timeout := playwright.Float(15000)
	email := page.Locator(emailFields).First()
	password := page.Locator("input[type=password]").First()
	if err := email.Fill(opts.Email, playwright.LocatorFillOptions{Timeout: timeout}); err != nil {
		return errors.New("found no email or username field on the login page")
	}
	if err := password.Fill(opts.Password, playwright.LocatorFillOptions{Timeout: timeout}); err != nil {
		return errors.New("found no password field on the login page")
	}
	if err := password.Press("Enter"); err != nil {
		return errors.New("could not submit the login form")
	}
	if err := password.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateDetached, Timeout: timeout}); err != nil {
		return errors.New("still on the login form after submitting")
	}
	_ = page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateLoad})
	mu.Lock()
	defer mu.Unlock()
	if status >= 400 || status == 0 {
		return fmt.Errorf("the login answered %d", status)
	}
	return nil
}

// UseGateway enables fake responses in subsequent contexts on this browser.
func (b *Browser) UseGateway(gw *gateway.Client) { b.gw = gw }

func (b *Browser) fulfil(ctx context.Context, route playwright.Route) bool {
	req := route.Request()
	data, err := req.PostDataBuffer()
	if err != nil {
		return false
	}
	reply, err := b.gw.Browser(ctx, gateway.BrowserRequest{URL: req.URL(), Method: req.Method(), Headers: req.Headers(), Body: data})
	if err != nil {
		return false
	}
	return route.Fulfill(playwright.RouteFulfillOptions{Status: playwright.Int(reply.Status), Headers: reply.Headers, Body: reply.Body}) == nil //nolint:misspell // Playwright names this method Fulfill.
}

// Drive opens an unrecorded page with the same routing rules as an attempt.
func (b *Browser) Drive(ctx context.Context, base string, state *playwright.StorageState) error {
	if err := b.lock.Check(base); err != nil {
		return err
	}
	opts := playwright.BrowserNewContextOptions{}
	if state != nil {
		b.applyState(&opts, state)
	}
	bc, _, err := b.newContext(ctx, opts)
	if err != nil {
		return err
	}
	page, err := bc.NewPage()
	if err != nil {
		_ = bc.Close()
		return fmt.Errorf("open viewer page: %w", err)
	}
	if _, err := page.Goto(base); err != nil {
		_ = bc.Close()
		return fmt.Errorf("open viewer app: %w", err)
	}
	return nil
}
