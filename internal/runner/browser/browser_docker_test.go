package browser_test

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// TestBrowserLockedAndRecorded boots the invoices app, starts the browser
// server on its run network and checks the target lock, the login and the
// recordings over BrowserType.Connect.
func TestBrowserLockedAndRecorded(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	m := opts.Manifest
	sb, err := sandbox.Boot(t.Context(), opts)
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	t.Cleanup(func() {
		// t.Context is cancelled before cleanups run.
		if err := sb.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Errorf("Close: %v", err)
		}
		if out, _ := sandboxtest.Docker(t, "ps", "-a", "-q", "--filter", "label=dev.feature-complete.sandbox="+sb.Project()); out != "" {
			t.Errorf("containers left behind: %s", out)
		}
	})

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
	t.Logf("browser server: %s", regexp.MustCompile(`/[0-9a-f]{32}$`).ReplaceAllString(endpoint, "/<token>"))

	t.Run("the browser container is hardened and on the run network only", func(t *testing.T) {
		out, err := sandboxtest.Docker(t, "inspect", "--format",
			`{{.Config.User}} {{.HostConfig.CapDrop}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.SecurityOpt}} {{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}`,
			sb.Project()+"-browser")
		if err != nil {
			t.Fatal(err)
		}
		want := "1001:1001 [ALL] true [no-new-privileges:true] " + sb.RunNetwork()
		if strings.TrimSpace(out) != want {
			t.Fatalf("inspect %q, want %q", out, want)
		}
		t.Logf("browser container: %s", out)
	})

	t.Run("the browser user can write its home, where Chrome keeps its profile and crash folder", func(t *testing.T) {
		// A root-owned home makes Chrome's crash handler exit with
		// "--database is required" on some hosts, closing the browser.
		if out, err := sandboxtest.Docker(t, "exec", sb.Project()+"-browser", "sh", "-c", `touch "$HOME/.fc-probe"`); err != nil {
			t.Fatalf("home is not writable: %v: %s", err, out)
		}
	})

	t.Run("the server refuses a client without the endpoint token", func(t *testing.T) {
		u, err := url.Parse(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`^/[0-9a-f]{32}$`).MatchString(u.Path) {
			t.Fatalf("endpoint path %q is not a random token", u.Path)
		}
		u.Path = "/"
		if b, err := browser.Connect(t.Context(), u.String(), driver, lock, log); err == nil {
			_ = b.Close()
			t.Fatal("connected without the token")
		}
	})

	b, err := browser.Connect(t.Context(), endpoint, driver, lock, log)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	validator, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	fake, err := deps.ParseFakeFile("fc/fakes/pay.test.yml", []byte(`
- request: {method: GET, path: /receipt}
  response:
    status: 200
    headers: {Access-Control-Allow-Origin: "*"}
    body_text: paid
`), validator)
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.Gateway().LoadFakes(t.Context(), []deps.FakeFile{fake}); err != nil {
		t.Fatal(err)
	}
	b.UseGateway(sb.Gateway())

	base := strings.TrimSuffix(m.App.BaseURL, "/")
	login := func(t *testing.T, role, mode string) (*playwright.StorageState, string, error) {
		t.Helper()
		user := findUser(t, m, role)
		pw, err := sb.Password(t.Context(), user)
		if err != nil {
			t.Fatal(err)
		}
		state, err := b.Login(t.Context(), browser.LoginOptions{
			Role: role, Mode: mode, URL: base + "/login", Email: user.Email, Password: pw,
		})
		return state, pw, err
	}

	admin, _, err := login(t, "admin", "ui")
	if err != nil {
		t.Fatalf("UI login as admin: %v", err)
	}
	member, _, err := login(t, "member", "api")
	if err != nil {
		t.Fatalf("API login as member: %v", err)
	}

	t.Run("a wrong password names the role and hides the password", func(t *testing.T) {
		user := findUser(t, m, "admin")
		_, err := b.Login(t.Context(), browser.LoginOptions{
			Role: "admin", Mode: "ui", URL: base + "/login", Email: user.Email, Password: "fc-wrong-password-5d2a",
		})
		var le *browser.LoginError
		if !errors.As(err, &le) || le.Role != "admin" {
			t.Fatalf("error %v, want a *LoginError for admin", err)
		}
		if strings.Contains(err.Error(), "fc-wrong-password-5d2a") {
			t.Fatalf("the error carries the password: %v", err)
		}
		if !strings.Contains(err.Error(), "answered 401") {
			t.Fatalf("the error %q does not say the app answered 401", err)
		}
		t.Logf("wrong password: %v", err)
	})

	t.Run("browser tool gestures", func(t *testing.T) {
		a, err := b.NewAttempt(t.Context(), browser.AttemptOptions{Dir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := a.Close(t.Context()); err != nil {
				t.Error(err)
			}
		}()
		if err := a.Goto(t.Context(), base+"/"); err != nil {
			t.Fatal(err)
		}
		page := tools.NewPage(a)
		t.Run("upload replaces the in-memory file", func(t *testing.T) {
			if err := a.Page().SetContent(`<button>Browse files</button>
				<input type="file" hidden onchange="const f=this.files[0]; f.text().then(text=>document.querySelector('output').textContent=f.name+' '+f.type+' '+btoa(text))">
				<output></output>`); err != nil {
				t.Fatal(err)
			}
			for _, fixture := range []struct{ input, encoded string }{
				{`{"action":"upload","value":"Hello"}`, "SGVsbG8="},
				{`{"action":"upload","value":"World"}`, "V29ybGQ="},
			} {
				got, err := tools.Browser{}.Call(t.Context(), &tools.Env{Page: page}, tools.Call{Input: json.RawMessage(fixture.input)})
				if err != nil || got.IsError || !got.Action {
					t.Fatalf("upload: %+v, %v", got, err)
				}
				if err := a.Page().GetByText("fixture.txt text/plain " + fixture.encoded).WaitFor(); err != nil {
					t.Fatal(err)
				}
			}
		})
		t.Run("upload refuses ambiguous inputs", func(t *testing.T) {
			if err := a.Page().SetContent(`<input type="file"><input type="file">`); err != nil {
				t.Fatal(err)
			}
			got, err := tools.Browser{}.Call(t.Context(), &tools.Env{Page: page}, tools.Call{Input: json.RawMessage(`{"action":"upload","value":"Hello"}`)})
			if err != nil || !got.IsError || !strings.Contains(got.Content, "strict mode violation") {
				t.Fatalf("ambiguous upload: %+v, %v", got, err)
			}
		})
		t.Run("resolve duplicate controls by reference", func(t *testing.T) {
			if err := a.Page().SetContent(`<label>Input <input aria-label="Please Input" value="start"></label><label>Output <input aria-label="Please Input" value="end"></label>`); err != nil {
				t.Fatal(err)
			}
			if _, err := page.Inspect(t.Context(), tools.Target{Role: "textbox", Name: "Please Input"}, "text"); err == nil {
				t.Fatal("ambiguous name accepted")
			}
			tree, err := page.Targets(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			refs := regexp.MustCompile(`textbox "Please Input" \[ref=(e[0-9]+)\]`).FindAllStringSubmatch(tree, -1)
			if len(refs) != 2 {
				t.Fatalf("missing targets: %s", tree)
			}
			if err := page.Fill(t.Context(), tools.Target{Role: "ref", Name: refs[1][1]}, "changed"); err != nil {
				t.Fatal(err)
			}
			snap, err := page.Snapshot(t.Context())
			if err != nil || !strings.Contains(snap, "start") || !strings.Contains(snap, "changed") || strings.Contains(snap, "[ref=") {
				t.Fatalf("unexpected snapshot: %s %v", snap, err)
			}
		})
		t.Run("exact visible snapshot text", func(t *testing.T) {
			if err := a.Page().SetContent(`<div hidden>English</div><span>English (US)</span><span onclick="this.textContent='French'">English</span>`); err != nil {
				t.Fatal(err)
			}
			target := tools.Target{Role: "text", Name: "English"}
			if err := page.Click(t.Context(), target); err != nil {
				t.Fatal(err)
			}
			target.Name = "French"
			value, err := page.Inspect(t.Context(), target, "text")
			if err != nil || value == nil || *value != "French" {
				t.Fatalf("text after click: %v, %v", value, err)
			}
		})
		t.Run("ambiguous text cannot click", func(t *testing.T) {
			if err := a.Page().SetContent(`<div>English</div><div>English</div>`); err != nil {
				t.Fatal(err)
			}
			if err := page.Click(t.Context(), tools.Target{Role: "text", Name: "English"}); err == nil {
				t.Fatal("ambiguous text clicked")
			}
		})
		t.Run("recorded UI checks", func(t *testing.T) {
			testRecordedUIChecks(t, a, page)
		})
		t.Run("autofocus before interaction", func(t *testing.T) {
			testAutofocus(t, a, page)
		})
		t.Run("textarea dimensions", func(t *testing.T) {
			testTextareaDimensions(t, a, page)
		})
		t.Run("literal text replaces the selection only in a focused editor", func(t *testing.T) {
			if err := a.Page().SetContent(`<input type="number" value="5"><textarea readonly>original</textarea><button>Save</button><input type="file">`); err != nil {
				t.Fatal(err)
			}
			number := a.Page().Locator("input[type=number]")
			if err := number.Focus(); err != nil {
				t.Fatal(err)
			}
			if err := page.Press(t.Context(), "Control+a"); err != nil {
				t.Fatal(err)
			}
			if err := page.InsertText(t.Context(), "500"); err != nil {
				t.Fatal(err)
			}
			if got, err := number.InputValue(); err != nil || got != "500" {
				t.Fatalf("typed %q: %v", got, err)
			}
			for _, selector := range []string{"textarea", "button", "input[type=file]"} {
				if err := a.Page().Locator(selector).Focus(); err != nil {
					t.Fatal(err)
				}
				if err := page.InsertText(t.Context(), "SGVsbG8="); err == nil {
					t.Errorf("insert accepted for %s", selector)
				}
			}
		})
		if err := a.Page().SetContent(`<button onmouseenter="document.querySelector('output').hidden=false">Help</button><output hidden>Hover tip</output>`); err != nil {
			t.Fatal(err)
		}
		if err := page.Hover(t.Context(), tools.Target{Role: "button", Name: "Help"}); err != nil {
			t.Fatal(err)
		}
		if tree, err := page.Snapshot(t.Context()); err != nil || !strings.Contains(tree, "Hover tip") {
			t.Fatalf("after hover: %s, %v", tree, err)
		}
		if err := a.Page().SetContent(`<button draggable="true" ondragstart="event.dataTransfer.setData('text/plain',this.textContent)">Invoice</button><button ondragover="event.preventDefault()" ondrop="event.preventDefault();this.textContent='Filed '+event.dataTransfer.getData('text/plain')">Archive</button>`); err != nil {
			t.Fatal(err)
		}
		if err := page.Drag(t.Context(), tools.Target{Role: "button", Name: "Invoice"}, tools.Target{Role: "button", Name: "Archive"}); err != nil {
			t.Fatal(err)
		}
		if tree, err := page.Snapshot(t.Context()); err != nil || !strings.Contains(tree, "Filed Invoice") {
			t.Fatalf("after drop: %s, %v", tree, err)
		}
		if err := a.Page().SetContent(`<title>Current title</title><button disabled style="text-align:right" aria-label="Save" title="">Submit</button><button>Cancel</button>`); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{"text": "Submit", "aria-label": "Save", "title": "", "disabled": "true", "text-align": "right", "document_title": "Current title"} {
			target := tools.Target{Role: "button", Name: "Save"}
			if key == "document_title" {
				target = tools.Target{}
			}
			got, err := page.Inspect(t.Context(), target, key)
			if err != nil || got == nil || *got != want {
				t.Fatalf("inspect %s: %v, %v", key, got, err)
			}
		}
		if v, err := page.Inspect(t.Context(), tools.Target{Role: "button", Name: "Cancel"}, "title"); err != nil || v != nil {
			t.Fatalf("missing title: %v %v", v, err)
		}
		if _, err := page.Inspect(t.Context(), tools.Target{Role: "button"}, "text"); err == nil {
			t.Fatal("ambiguous button selected")
		}
	})
	dir := t.TempDir()
	t.Run("a local storage token starts a signed-in session", func(t *testing.T) {
		state, err := b.TokenState(base, contract.TokenIn{LocalStorage: "session"}, "test-admin")
		if err != nil {
			t.Fatal(err)
		}
		session, err := b.NewAttempt(t.Context(), browser.AttemptOptions{Dir: t.TempDir(), State: state})
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := session.Close(t.Context()); err != nil {
				t.Error(err)
			}
		}()
		if err := session.Goto(t.Context(), base+"/token-test"); err != nil {
			t.Fatal(err)
		}
		got, err := session.Page().Locator("body").InnerText()
		if err != nil || strings.TrimSpace(got) != "Signed in as admin" {
			t.Fatalf("token page %q: %v", got, err)
		}
	})
	attempt, err := b.NewAttempt(t.Context(), browser.AttemptOptions{Dir: dir, State: admin})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("each role's storage state logs it in", func(t *testing.T) {
		if err := attempt.Goto(t.Context(), base+"/whoami"); err != nil {
			t.Fatal(err)
		}
		text, err := attempt.Page().Locator("body").TextContent()
		if err != nil || strings.TrimSpace(text) != "admin@fc.test" {
			t.Fatalf("whoami as admin: %q, %v", text, err)
		}
		other, err := b.NewAttempt(t.Context(), browser.AttemptOptions{Dir: t.TempDir(), State: member})
		if err != nil {
			t.Fatal(err)
		}
		if err := other.Goto(t.Context(), base+"/whoami"); err != nil {
			t.Fatal(err)
		}
		text, _ = other.Page().Locator("body").TextContent()
		if _, err := other.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(text) != "member@fc.test" {
			t.Fatalf("whoami as member: %q", text)
		}
	})

	t.Run("a WebSocket to an outside origin is blocked_origin and the app's own is let through", func(t *testing.T) {
		err := attempt.Goto(t.Context(), base+"/outside")
		var blocked *browser.BlockedError
		if !errors.As(err, &blocked) || blocked.Reason() != "blocked_origin" || blocked.URL != "wss://example.com/socket" {
			t.Fatalf("Goto /outside: %v, want blocked_origin for wss://example.com/socket", err)
		}
		t.Logf("page load: %v", err)
		if err := attempt.Page().Locator("#ws").Filter(playwright.LocatorFilterOptions{HasText: "hello from the app"}).WaitFor(); err != nil {
			t.Fatalf("the app's own WebSocket did not get through: %v", err)
		}
	})

	t.Run("a link to an outside origin is blocked_origin", func(t *testing.T) {
		err := attempt.Do(t.Context(), func(p playwright.Page) error {
			return p.Locator("#out").Click() //nolint:wrapcheck // Do wraps it
		})
		var blocked *browser.BlockedError
		if !errors.As(err, &blocked) || blocked.URL != "https://example.com/" {
			t.Fatalf("click: %v, want blocked_origin for https://example.com/", err)
		}
		t.Logf("click: %v", err)
	})

	t.Run("navigating off the lock is refused before the browser sees it", func(t *testing.T) {
		err := attempt.Goto(t.Context(), "http://localhost:3000/")
		var blocked *browser.BlockedError
		if !errors.As(err, &blocked) {
			t.Fatalf("Goto: %v, want blocked_origin", err)
		}
	})

	// An uncaught error, for the verdict rules' runtime error check (C6).
	t.Run("a browser fetch receives the fake through the gateway", func(t *testing.T) {
		if err := attempt.Goto(t.Context(), base+"/"); err != nil {
			t.Fatal(err)
		}
		got, err := attempt.Page().Evaluate(`() => fetch("https://pay.test/receipt").then(r=>r.text())`)
		if err != nil || got != "paid" {
			t.Fatalf("receipt %v: %v", got, err)
		}
	})
	t.Run("a fake does not open a WebSocket", func(t *testing.T) {
		err := attempt.Do(t.Context(), func(p playwright.Page) error {
			_, err := p.Evaluate(`()=>new Promise(done=>{const ws=new WebSocket("wss://pay.test/socket");ws.onclose=()=>done(true);ws.onerror=()=>done(false)})`)
			return err
		})
		var blocked *browser.BlockedError
		if !errors.As(err, &blocked) || blocked.URL != "wss://pay.test/socket" {
			t.Fatalf("socket: %v", err)
		}
	})
	if err := attempt.Do(t.Context(), func(p playwright.Page) error {
		_, err := p.Evaluate(`() => new Promise(done => { setTimeout(() => { throw new Error("fc-uncaught-7c1e") }, 0); setTimeout(done, 200) })`)
		return err
	}); err != nil {
		t.Fatalf("throw in the page: %v", err)
	}

	rec, err := attempt.Close(t.Context())
	if err != nil {
		t.Fatalf("Close: %v", err)
	}

	t.Run("the trace records the uncaught error", func(t *testing.T) {
		errs, err := browser.TracePageErrors(rec.Trace)
		if err != nil {
			t.Fatal(err)
		}
		if len(errs) != 1 || errs[0] != "Error: fc-uncaught-7c1e" {
			t.Fatalf("TracePageErrors = %q, want the one uncaught error", errs)
		}
	})

	t.Run("the video is a non-empty WebM", func(t *testing.T) {
		b, err := os.ReadFile(rec.Video)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) < 1024 || !bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) {
			t.Fatalf("video is %d bytes and does not start with the WebM header", len(b))
		}
		t.Logf("video: %s, %d bytes", filepath.Base(rec.Video), len(b))
	})

	t.Run("the trace has actions, no source files and service workers blocked", func(t *testing.T) {
		z, err := zip.OpenReader(rec.Trace)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		actions, serviceWorkers := 0, ""
		for _, f := range z.File {
			// Playwright stores sources as src/<sha1>.<ext>; older
			// versions used resources/src@<sha1>.
			if strings.HasPrefix(f.Name, "src/") || strings.Contains(f.Name, "src@") {
				t.Errorf("the trace holds a source file: %s", f.Name)
			}
			if f.Name != "trace.trace" {
				continue
			}
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			sc := bufio.NewScanner(r)
			sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
			for sc.Scan() {
				var ev struct {
					Type    string
					Options struct{ ServiceWorkers string }
				}
				if json.Unmarshal(sc.Bytes(), &ev) != nil {
					continue
				}
				switch ev.Type {
				case "before":
					actions++
				case "context-options":
					serviceWorkers = ev.Options.ServiceWorkers
				}
			}
			_ = r.Close()
		}
		if actions < 1 {
			t.Fatal("the trace has no actions")
		}
		if n, err := browser.TraceActions(rec.Trace); err != nil || n != actions {
			t.Errorf("TraceActions = %d, %v; the test counted %d", n, err, actions)
		}
		if serviceWorkers != "block" {
			t.Errorf("the context ran with serviceWorkers %q, want block", serviceWorkers)
		}
		t.Logf("trace: %d actions", actions)
	})

	t.Run("the HAR zip carries bodies", func(t *testing.T) {
		z, err := zip.OpenReader(rec.HAR)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		var har struct {
			Log struct {
				Entries []struct {
					Request  struct{ URL string }
					Response struct {
						Status  int
						Content struct {
							File string `json:"_file"`
						}
					}
				}
			}
		}
		names := map[string]bool{}
		for _, f := range z.File {
			names[f.Name] = true
			if f.Name == "har.har" {
				r, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				raw, _ := io.ReadAll(r)
				_ = r.Close()
				if err := json.Unmarshal(raw, &har); err != nil {
					t.Fatal(err)
				}
			}
		}
		found := false
		for _, e := range har.Log.Entries {
			if strings.HasSuffix(e.Request.URL, "/whoami") && e.Response.Status == 200 && names[e.Response.Content.File] {
				found = true
			}
		}
		if !found {
			t.Fatalf("no /whoami entry with its body file in the HAR (%d entries, files %v)", len(har.Log.Entries), names)
		}
		t.Logf("HAR: %d entries, %d files", len(har.Log.Entries), len(z.File))
	})
}

func findUser(t *testing.T, m contract.Manifest, role string) contract.TestUser {
	t.Helper()
	if m.Auth == nil {
		t.Fatal("the manifest has no auth")
	}
	for _, u := range m.Auth.Users {
		if u.Role == role {
			return u
		}
	}
	t.Fatalf("no %s user in the manifest", role)
	return contract.TestUser{}
}
