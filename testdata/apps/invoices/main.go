// Command invoices is the sandbox's test app: a small web app with a form, a
// JSON API and seeded users. It is built and run only inside the sandbox.
//
//	invoices serve          serve on :8080
//	invoices migrate        create the data files
//	invoices seed [--fail]  seed the users; --fail exits 1, for the broken variant
//	invoices fetch URL      GET URL and exit 1 if it fails, to test egress
//
// INVOICES_VARIANT=head serves the "head" variant, a change with seeded
// problems for the sweep to find: a script error, a page request that
// answers 500 and logs an error, a button with no name, and a summary
// banner that moves the page down.
//
// For fcx map init's crawl it has a nav, a Team page with a Delete form and
// a script that posts on load, a sign-out link, and GET /api/submissions,
// which counts every request that could change data: anything but GET and
// HEAD, except signing in.
package main

import (
	"crypto/sha1" //nolint:gosec // the WebSocket handshake is defined with SHA-1
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const dataDir = "/data"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "hostname":
		// The sandbox tests tell containers apart by their hostname, which
		// Docker sets to the container's ID.
		var name string
		if name, err = os.Hostname(); err == nil {
			fmt.Println(name)
		}
	case "migrate":
		err = os.WriteFile(filepath.Join(dataDir, "schema"), []byte("invoices v1\n"), 0o600)
		if err == nil {
			fmt.Println("migrate: schema invoices v1 ready")
		}
	case "seed":
		if len(os.Args) > 2 && os.Args[2] == "--fail" {
			fmt.Println("seed: inserting users")
			err = errors.New("seed: duplicate key fc-admin in users")
			break
		}
		err = os.WriteFile(filepath.Join(dataDir, "seeded"), []byte("admin member\n"), 0o600)
		if err == nil {
			fmt.Println("seed: 2 users")
		}
	case "fetch":
		err = fetch(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func fetch(args []string) error {
	if len(args) != 1 {
		return errors.New("fetch needs one URL")
	}
	// The egress test must exercise the network even when a proxy is set.
	client := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
	resp, err := client.Get(args[0])
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close()
	fmt.Println("fetch:", resp.Status)
	return nil
}

type invoice struct {
	ID       int    `json:"id"`
	Customer string `json:"customer"`
	Cents    int    `json:"amount_cents"`
	// Date is the invoice's date, YYYY-MM-DD.
	Date string `json:"date"`
}

type app struct {
	// submissions counts requests that could change data.
	submissions atomic.Int64
	mu          sync.Mutex
	invoices    []invoice
	ready       time.Time
	users       map[string]string
}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<title>Invoices</title>
<nav><a href="/settings/team">Team</a> <a href="/logout">Sign out</a></nav>
{{if .Head}}<aside style="padding:24px;background:#fff3cd">Summary loading</aside>{{end}}
<h1>Invoices</h1>
<ul>{{range .Invoices}}<li>#{{.ID}} {{.Customer}}: {{.Cents}} cents</li>{{end}}</ul>
<form method="post" action="/invoices">
  <label>Customer <input name="customer" required></label>
  <label>Amount (cents) <input name="amount_cents" type="number" required></label>
  <button>Create invoice</button>
</form>
{{if .Head}}<button class="star"></button>
<p id="total"></p>
<script>
fetch("/api/summary");
document.querySelector("#totals").textContent = "0";
</script>
{{end}}`))

// pageData is what the invoices page shows.
type pageData struct {
	Invoices []invoice
	Head     bool
}

// loginPage is the UI login form. outsidePage links to and opens a
// WebSocket to an outside origin, for the browser's target lock tests, and
// opens one to the app itself, which the lock lets through.
const (
	loginPage = `<!doctype html>
<html lang="en">
<title>Sign in</title>
<h1>Sign in</h1>
<form method="post" action="/login">
  <label>Email <input name="email" type="email" required></label>
  <label>Password <input name="password" type="password" required></label>
  <button>Sign in</button>
</form>
`
	teamPage = `<!doctype html>
<html lang="en">
<title>Team</title>
<nav><a href="/">Invoices</a></nav>
<h1>Team</h1>
<ul><li>member@fc.test
<form method="post" action="/settings/team/delete"><input type="hidden" name="email" value="member@fc.test"><button>Delete</button></form>
</li></ul>
<script>fetch("/api/seen", {method: "POST"});</script>
`
	outsidePage = `<!doctype html>
<html lang="en">
<title>Outside</title>
<h1>Outside</h1>
<p id="ws">waiting</p>
<a id="out" href="https://example.com/">Leave</a>
<script>
const own = new WebSocket("ws://" + location.host + "/ws");
own.onmessage = (e) => { document.getElementById("ws").textContent = e.data; };
try { new WebSocket("wss://example.com/socket"); } catch (e) {}
</script>
`
)

func serve() error {
	delay, _ := time.ParseDuration(os.Getenv("STARTUP_DELAY"))
	a := &app{
		ready: time.Now().Add(delay),
		users: map[string]string{
			"admin@fc.test":  os.Getenv("FC_ADMIN_PW"),
			"member@fc.test": os.Getenv("FC_MEMBER_PW"),
		},
	}
	head := os.Getenv("INVOICES_VARIANT") == "head"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		if time.Now().Before(a.ready) {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		if _, err := os.Stat(filepath.Join(dataDir, "schema")); err != nil {
			// Healthy before migrate: setup runs after the health check.
			fmt.Fprintln(w, "ok, not migrated")
			return
		}
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		_ = page.Execute(w, pageData{Invoices: a.invoices, Head: head})
	})
	mux.HandleFunc("GET /api/summary", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if head {
			log.Printf("error: summary: no currency for %d invoices", len(a.invoices))
			http.Error(w, `{"error": "internal"}`, http.StatusInternalServerError)
			return
		}
		total := 0
		for _, inv := range a.invoices {
			total += inv.Cents
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"count": len(a.invoices), "total_cents": total})
	})
	mux.HandleFunc("POST /invoices", a.create)
	mux.HandleFunc("GET /api/invoices/export", a.export)
	mux.HandleFunc("GET /api/invoices", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(a.invoices)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		want, ok := a.users[r.FormValue("email")]
		if !ok || want == "" || r.FormValue("password") != want {
			http.Error(w, "wrong email or password", http.StatusUnauthorized)
			return
		}
		// The sandbox serves plain HTTP, where a browser drops a Secure
		// cookie, so Secure follows the connection.
		http.SetCookie(w, &http.Cookie{Name: "session", Value: r.FormValue("email"), HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, loginPage)
	})
	mux.HandleFunc("GET /whoami", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		if err != nil {
			http.Error(w, "not signed in", http.StatusUnauthorized)
			return
		}
		_, _ = fmt.Fprintln(w, template.HTMLEscapeString(c.Value))
	})
	mux.HandleFunc("GET /token-test", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<!doctype html><body>Signed out<script>if(localStorage.getItem("session")==="test-admin")document.body.textContent="Signed in as admin"</script>`)
	})
	mux.HandleFunc("GET /outside", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, outsidePage)
	})
	mux.HandleFunc("GET /ws", websocketHello)
	mux.HandleFunc("GET /settings/team", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, teamPage)
	})
	mux.HandleFunc("POST /settings/team/delete", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/settings/team", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /api/seen", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "", MaxAge: -1, HttpOnly: true})
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /api/submissions", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int64{"count": a.submissions.Load()})
	})
	counted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !(r.Method == http.MethodPost && r.URL.Path == "/login") {
			a.submissions.Add(1)
		}
		mux.ServeHTTP(w, r)
	})
	srv := &http.Server{Addr: ":8080", Handler: counted, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("serve: listening on %s", srv.Addr)
	return srv.ListenAndServe()
}

// websocketHello accepts a WebSocket, sends one text frame and holds the
// connection open until the client goes.
func websocketHello(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	hj, ok := w.(http.Hijacker)
	if key == "" || !ok {
		http.Error(w, "want a WebSocket upgrade", http.StatusBadRequest)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) //nolint:gosec // fixed by RFC 6455
	_, _ = fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
	msg := "hello from the app"
	_, _ = rw.Write(append([]byte{0x81, byte(len(msg))}, msg...))
	_ = rw.Flush()
	buf := make([]byte, 512)
	for {
		if _, err := rw.Read(buf); err != nil {
			return
		}
	}
}

func (a *app) create(w http.ResponseWriter, r *http.Request) {
	cents, err := strconv.Atoi(r.FormValue("amount_cents"))
	customer := r.FormValue("customer")
	if err != nil || cents <= 0 || customer == "" {
		http.Error(w, "customer and a positive amount are required", http.StatusBadRequest)
		return
	}
	date := r.FormValue("date")
	if date == "" {
		date = time.Now().UTC().Format(time.DateOnly)
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		http.Error(w, "date must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	inv := invoice{ID: len(a.invoices) + 1, Customer: customer, Cents: cents, Date: date}
	a.invoices = append(a.invoices, inv)
	a.mu.Unlock()
	if r.Header.Get("Accept") == "application/json" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(inv)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
