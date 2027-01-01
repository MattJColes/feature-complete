package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// appClientTimeout caps one request to the sandbox app. A default to tune.
const appClientTimeout = 30 * time.Second

// appClient is the session's HTTP client for the app: it dials on the run
// network, never through a proxy, and times each request out so a hung app
// cannot hold a tool call open.
func appClient(sb *sandbox.Sandbox) *http.Client {
	return &http.Client{Timeout: appClientTimeout, Transport: &http.Transport{Proxy: nil, DialContext: sb.DialContext}}
}

// session is the booted head app, its browser and each role's login.
type session struct {
	st      *Stages
	sb      *sandbox.Sandbox
	lock    *browser.Lock
	driver  string
	br      *browser.Browser
	base    string
	client  *http.Client
	states  map[string]*playwright.StorageState
	firstUI string
	// exercised tracks writes to this boot, irrespective of replayed results.
	exercised bool
	// secrets are the test users' passwords, for redacting anything the
	// session writes outside the evidence writer.
	secrets []string
	// out records the app's outside calls from the gateway's log; nil
	// when the sandbox has no gateway.
	out *outside
}

var _ run.Session = (*session)(nil)

// open starts the browser on sb's run network and logs each test user in.
func open(ctx context.Context, st *Stages, sb *sandbox.Sandbox) (*session, error) {
	m := st.o.Request.Manifest
	s := &session{st: st, sb: sb}
	if gw := sb.Gateway(); gw != nil && st.o.Evidence != nil {
		s.out = &outside{log: gw, w: st.o.Evidence}
	}
	if m.CLIOnly() {
		return s, nil
	}
	lock, err := browser.NewLock(m.App.BaseURL, m.App.ExtraOrigins)
	if err != nil {
		return nil, fmt.Errorf("live: %w", err)
	}
	driver, err := browser.InstallDriver(st.o.Log)
	if err != nil {
		return nil, &sandbox.UnavailableError{Err: fmt.Errorf("install the browser driver: %w", err)}
	}
	br, err := startBrowser(ctx, sb, lock, driver, st.o.Log, st.o.Headed)
	if err != nil {
		return nil, err
	}
	s.lock, s.driver, s.br = lock, driver, br
	s.base = strings.TrimSuffix(m.App.BaseURL, "/")
	s.client = appClient(sb)
	s.states = map[string]*playwright.StorageState{}
	if err := s.login(ctx, sb, br); err != nil {
		_ = br.Close()
		return nil, err
	}
	return s, nil
}

// startBrowser runs the Playwright server on sb's run network and
// connects to it.
func startBrowser(ctx context.Context, sb *sandbox.Sandbox, lock *browser.Lock, driver string, log io.Writer, headed bool) (*browser.Browser, error) {
	endpoint, err := sb.StartBrowser(ctx, sandbox.BrowserOptions{Headed: headed, DriverDir: driver, Hosts: lock.Hosts()})
	if err != nil {
		return nil, &sandbox.UnavailableError{Err: fmt.Errorf("start the browser: %w", err)}
	}
	connect := browser.Connect
	if headed {
		connect = browser.ConnectHeaded
	}
	br, err := connect(ctx, endpoint, driver, lock, log)
	if err != nil {
		return nil, &sandbox.UnavailableError{Err: fmt.Errorf("connect to the browser: %w", err)}
	}
	br.UseGateway(sb.Gateway())
	return br, nil
}

// login logs each seeded user in and keeps their storage state by role.
// The passwords join the evidence writer's secrets before anything else
// is recorded. A user who cannot log in means the app did not boot as the
// manifest says.
func (s *session) login(ctx context.Context, sb *sandbox.Sandbox, br *browser.Browser) error {
	auth := s.st.o.Request.Manifest.Auth
	if auth == nil {
		return nil
	}
	path := auth.LoginPath
	if path == "" {
		path = "/login"
	}
	for _, u := range auth.Users {
		token := sb.Token(u.Role)
		if token != "" {
			s.secrets = append(s.secrets, token)
			if s.st.o.Evidence != nil {
				s.st.o.Evidence.AddSecrets(token)
			}
		}
		if auth.Login == "token" {
			if auth.TokenIn == nil {
				return &sandbox.BootError{Step: "login", ExitCode: -1, Err: errors.New("missing auth.token_in")}
			}
			state, err := br.TokenState(s.base, *auth.TokenIn, token)
			if err != nil {
				return &sandbox.BootError{Step: "login", ExitCode: -1, Err: err}
			}
			s.states[u.Role] = state
			if s.firstUI == "" {
				s.firstUI = u.Role
			}
			continue
		}
		var pw string
		var err error
		if u.PasswordEnv != "" {
			pw, err = sb.Password(ctx, u)
		}
		if err != nil {
			return &sandbox.BootError{Step: "login", ExitCode: -1, Err: fmt.Errorf("read %s's password: %w", u.Role, err)}
		}
		s.secrets = append(s.secrets, pw)
		if s.st.o.Evidence != nil {
			s.st.o.Evidence.AddSecrets(pw)
		}
		state, err := br.Login(ctx, browser.LoginOptions{Role: u.Role, Mode: auth.Login, URL: s.base + path, Email: u.Email, Password: pw})
		if err != nil {
			return &sandbox.BootError{Step: "login", ExitCode: -1, Err: err}
		}
		s.states[u.Role] = state
		if s.firstUI == "" {
			s.firstUI = u.Role
		}
	}
	return nil
}

// Epoch names the sandbox. A new boot is a new project, so a resumed
// attempt from an old sandbox comes back stale.
func (s *session) Epoch() string { return s.sb.Project() }

// prepareAttempt only runs for child workflows that actually execute.
// A completed criterion replayed after a crash left no data in this boot.
func (s *session) prepareAttempt(ctx context.Context, dir string) error {
	if !s.exercised {
		s.exercised = true
		return nil
	}
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
	// Setup and login must not consume another attempt's ordered fakes.
	if err := s.out.begin(ctx, dir+"/setup"); err != nil {
		return err
	}
	if err := s.sb.ResetApp(ctx); err != nil {
		return fmt.Errorf("live: reset the app between criteria: %w", err)
	}
	if s.br == nil {
		return nil
	}
	clear(s.states)
	s.secrets = nil
	return s.login(ctx, s.sb, s.br)
}

// cookieHeader is the role's session cookies for the app, for the HTTP
// tool. An unknown role or no cookies gives no header.
func (s *session) cookieHeader(role string) http.Header {
	if a := s.st.o.Request.Manifest.Auth; a != nil && a.Login == "token" && a.TokenIn != nil && a.TokenIn.Header != "" {
		token := s.sb.Token(role)
		if token == "" {
			return nil
		}
		if strings.EqualFold(a.TokenIn.Header, "Authorization") {
			token = "Bearer " + token
		}
		return http.Header{a.TokenIn.Header: {token}}
	}
	state := s.states[role]
	if state == nil {
		return nil
	}
	var parts []string
	for _, c := range state.Cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	if len(parts) == 0 {
		return nil
	}
	return http.Header{"Cookie": {strings.Join(parts, "; ")}}
}

// Close stops the browser and removes the sandbox.
func (s *session) Close(ctx context.Context) error {
	if s.br == nil {
		return s.st.closeSandbox(ctx, s.sb)
	}
	return errors.Join(s.br.Close(), s.st.closeSandbox(ctx, s.sb))
}

// viewport is the first manifest viewport, for doctor's photos.
func (s *session) viewport() browser.Viewport {
	v := s.st.viewports()[0]
	return browser.Viewport{Width: v.Width, Height: v.Height}
}
