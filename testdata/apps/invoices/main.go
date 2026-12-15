// Command invoices is the sandbox's test app: a small web app with a form, a
// JSON API and seeded users. It is built and run only inside the sandbox.
//
//	invoices serve          serve on :8080
//	invoices migrate        create the data files
//	invoices seed [--fail]  seed the users; --fail exits 1, for the broken variant
//	invoices fetch URL      GET URL and exit 1 if it fails, to test egress
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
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
	client := &http.Client{Timeout: 5 * time.Second}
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
}

type app struct {
	mu       sync.Mutex
	invoices []invoice
	ready    time.Time
	users    map[string]string
}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Invoices</title>
<h1>Invoices</h1>
<ul>{{range .}}<li>#{{.ID}} {{.Customer}}: {{.Cents}} cents</li>{{end}}</ul>
<form method="post" action="/invoices">
  <label>Customer <input name="customer" required></label>
  <label>Amount (cents) <input name="amount_cents" type="number" required></label>
  <button>Create invoice</button>
</form>
`))

func serve() error {
	delay, _ := time.ParseDuration(os.Getenv("STARTUP_DELAY"))
	a := &app{
		ready: time.Now().Add(delay),
		users: map[string]string{
			"admin@fc.test":  os.Getenv("FC_ADMIN_PW"),
			"member@fc.test": os.Getenv("FC_MEMBER_PW"),
		},
	}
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
		_ = page.Execute(w, a.invoices)
	})
	mux.HandleFunc("POST /invoices", a.create)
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
	srv := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	return srv.ListenAndServe()
}

func (a *app) create(w http.ResponseWriter, r *http.Request) {
	cents, err := strconv.Atoi(r.FormValue("amount_cents"))
	customer := r.FormValue("customer")
	if err != nil || cents <= 0 || customer == "" {
		http.Error(w, "customer and a positive amount are required", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	inv := invoice{ID: len(a.invoices) + 1, Customer: customer, Cents: cents}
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
