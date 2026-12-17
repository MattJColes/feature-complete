package gateway

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
)

const testToken = "0123456789abcdef0123456789abcdef"

const paymentsFake = `
- request: {method: POST, path: /v1/charges, body: {amount: 2000}}
  response: {status: 200, body: {id: ch_1, status: succeeded}}
- request: {method: POST, path: /v1/charges, body: {amount: 2000}}
  response: {status: 402, body: {error: declined}}
- request: {method: GET, path: /status}
  response: {status: 200, body_text: up}
`

// gw is a gateway on a test server with the payments fake loaded, an app
// client that uses it as its proxy and trusts its CA, and the runner's
// control client.
type gw struct {
	srv     *Server
	ts      *httptest.Server
	app     *http.Client
	control *Client
}

func start(t *testing.T, fakes ...string) *gw {
	t.Helper()
	srv, err := New(testToken)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(srv.CACert()) {
		t.Fatal("the CA certificate does not parse")
	}
	proxy, _ := url.Parse(ts.URL)
	app := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		Proxy:           http.ProxyURL(proxy),
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}
	t.Cleanup(app.CloseIdleConnections)
	g := &gw{srv: srv, ts: ts, app: app, control: &Client{Base: ts.URL, Token: testToken, HTTP: ts.Client()}}
	if len(fakes) > 0 {
		v, err := contract.NewValidator()
		if err != nil {
			t.Fatal(err)
		}
		var files []deps.FakeFile
		for i := 0; i+1 < len(fakes); i += 2 {
			f, err := deps.ParseFakeFile(fakes[i], []byte(fakes[i+1]), v)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		if err := g.control.LoadFakes(t.Context(), files); err != nil {
			t.Fatalf("LoadFakes: %v", err)
		}
	}
	return g
}

func (g *gw) calls(t *testing.T) []deps.Call {
	t.Helper()
	calls, _, err := g.control.Calls(t.Context(), 0)
	if err != nil {
		t.Fatalf("Calls: %v", err)
	}
	return calls
}

// answer is what a test reads from a response once post has closed it.
type answer struct {
	StatusCode int
	Header     http.Header
}

func post(t *testing.T, c *http.Client, target, body string) (answer, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk_test_placeholder_value_1234")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return answer{StatusCode: resp.StatusCode, Header: resp.Header}, string(b)
}

// TestFakeFileAnswersOverHTTPSAndHTTP is a call to a real host name, made
// through the proxy variables with the run's CA trusted: the gateway
// terminates TLS with a leaf for the host and answers from the fake file,
// in order, the last pair repeating.
func TestFakeFileAnswersOverHTTPSAndHTTP(t *testing.T) {
	g := start(t, "fc/fakes/api.payments.test.yml", paymentsFake)
	var got []int
	for range 3 {
		resp, body := post(t, g.app, "https://api.payments.test/v1/charges", `{"amount": 2000, "currency": "aud"}`)
		got = append(got, resp.StatusCode)
		if resp.StatusCode == 200 && body != `{"id":"ch_1","status":"succeeded"}` {
			t.Errorf("body %q", body)
		}
	}
	if want := []int{200, 402, 402}; !equal(got, want) {
		t.Errorf("statuses %v, want %v", got, want)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://api.payments.test/status", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := g.app.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || string(b) != "up" {
		t.Errorf("plain HTTP: %d %q", resp.StatusCode, b)
	}
	calls := g.calls(t)
	if len(calls) != 4 {
		t.Fatalf("logged %d calls, want 4: %+v", len(calls), calls)
	}
	c := calls[0]
	if c.Scheme != "https" || c.Host != "api.payments.test" || c.Method != "POST" || c.Path != "/v1/charges" ||
		c.Status != 200 || c.AnsweredBy != deps.AnsweredFake || c.FakeFile != "fc/fakes/api.payments.test.yml" {
		t.Errorf("first call logged as %+v", c)
	}
	if calls[3].Scheme != "http" || calls[3].Index != 3 {
		t.Errorf("plain call logged as %+v", calls[3])
	}
}

// TestRefusesAtOnce is a call no fake file answers: a 502 straight away,
// with a header and a body that name the host, and a log entry.
func TestRefusesAtOnce(t *testing.T) {
	g := start(t, "fc/fakes/api.payments.test.yml", paymentsFake)
	cases := []struct{ name, target, body, reason string }{
		{"no file for the host", "https://api.unknown.test/v1/x", `{}`, deps.RefusedNoFake},
		{"no pair in the file", "https://api.payments.test/v1/refunds", `{}`, deps.RefusedNoMatch},
		{"plain http", "http://api.unknown.test/", `{}`, deps.RefusedNoFake},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			began := time.Now()
			resp, body := post(t, g.app, c.target, c.body)
			if took := time.Since(began); took > 2*time.Second {
				t.Errorf("the refusal took %s", took)
			}
			if resp.StatusCode != http.StatusBadGateway || resp.Header.Get(RefusedHeader) != c.reason {
				t.Errorf("got %d with %s %q, want 502 and %q", resp.StatusCode, RefusedHeader, resp.Header.Get(RefusedHeader), c.reason)
			}
			u, _ := url.Parse(c.target)
			var doc map[string]string
			if err := json.Unmarshal([]byte(body), &doc); err != nil || doc["host"] != u.Hostname() {
				t.Errorf("body %q does not name the host", body)
			}
		})
	}
	calls := g.calls(t)
	if len(calls) != 3 || calls[0].AnsweredBy != deps.AnsweredRefused || calls[0].Status != 502 || calls[0].Reason != deps.RefusedNoFake {
		t.Errorf("logged %+v", calls)
	}
}

// TestControlPathNeedsTheToken: the app shares the run network, so every
// request that does not hold the token, and every request that is neither
// an outside call nor a control call, is refused and leaves the log as it
// was.
func TestControlPathNeedsTheToken(t *testing.T) {
	g := start(t, "fc/fakes/api.payments.test.yml", paymentsFake)
	post(t, g.app, "https://api.payments.test/v1/charges", `{"amount": 2000}`)
	cases := []struct{ name, method, path string }{
		{"no token", "GET", "/_fc/calls?since=0"},
		{"wrong token", "GET", "/_fc/ffffffffffffffffffffffffffffffff/calls?since=0"},
		{"token prefix", "GET", "/_fc/" + testToken[:16] + "/calls?since=0"},
		{"token plus more", "GET", "/_fc/" + testToken + "0/calls?since=0"},
		{"token in the query", "GET", "/_fc/calls?token=" + testToken},
		{"wrong token resets order", "POST", "/_fc/ffffffffffffffffffffffffffffffff/scope"},
		{"wrong token loads fakes", "PUT", "/_fc/ffffffffffffffffffffffffffffffff/fakes"},
		{"the root", "GET", "/"},
		{"any other path", "GET", "/calls"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req, _ := http.NewRequestWithContext(t.Context(), c.method, g.ts.URL+c.path, strings.NewReader(`[]`))
			resp, err := g.ts.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden || strings.Contains(string(b), "api.payments.test") {
				t.Errorf("got %d %q, want 403 with nothing from the log", resp.StatusCode, b)
			}
		})
	}
	// Through the proxy, the gateway's own name is an outside host like any
	// other: refused and logged, never served as control.
	resp, _ := post(t, g.app, "http://"+Alias+"/_fc/"+testToken+"/scope", `{"scope": "x"}`)
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("a proxied control call got %d", resp.StatusCode)
	}
	calls := g.calls(t)
	if len(calls) != 2 || calls[1].Host != Alias || calls[1].AnsweredBy != deps.AnsweredRefused {
		t.Errorf("the log is %+v, want the one call and the proxied attempt", calls)
	}
	if r, _ := post(t, g.app, "https://api.payments.test/v1/charges", `{"amount": 2000}`); r.StatusCode != 402 {
		t.Errorf("order was reset by a refused control call: got %d, want 402", r.StatusCode)
	}
}

func TestTokenMatches(t *testing.T) {
	cases := map[string]bool{
		testToken:                  true,
		"":                         false,
		testToken[:31]:             false,
		testToken + "0":            false,
		strings.ToUpper(testToken): false,
	}
	for got, want := range cases {
		if tokenMatches(got, testToken) != want {
			t.Errorf("tokenMatches(%q) = %v", got, !want)
		}
	}
	if tokenMatches("", "") {
		t.Error("an empty token matched an empty token")
	}
}

// TestLoggedBodiesAreRedacted: the log holds no secret header and no
// secret shape the redaction rules know, in requests or responses.
func TestLoggedBodiesAreRedacted(t *testing.T) {
	g := start(t, "fc/fakes/api.payments.test.yml", `
- request: {method: POST, path: /v1/keys}
  response: {status: 200, body: {secret: "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7\n-----END PRIVATE KEY-----"}}
`)
	post(t, g.app, "https://api.payments.test/v1/keys", `{"aws": "AKIAIOSFODNN7EXAMPLE", "password": "hunter2-hunter2"}`)
	raw, err := json.Marshal(g.calls(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"AKIAIOSFODNN7EXAMPLE", "sk_test_placeholder_value_1234", "MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("the log holds %q:\n%s", secret, raw)
		}
	}
}

// TestScopeStartsAnAttempt: marking a criterion attempt starts the pairs'
// order again and tags the calls after it.
func TestScopeStartsAnAttempt(t *testing.T) {
	g := start(t, "fc/fakes/api.payments.test.yml", paymentsFake)
	first, _ := post(t, g.app, "https://api.payments.test/v1/charges", `{"amount": 2000}`)
	next, err := g.control.Scope(t.Context(), "ac-1/a1")
	if err != nil {
		t.Fatalf("Scope: %v", err)
	}
	again, _ := post(t, g.app, "https://api.payments.test/v1/charges", `{"amount": 2000}`)
	if first.StatusCode != 200 || again.StatusCode != 200 {
		t.Errorf("statuses %d then %d; the scope did not start the order again", first.StatusCode, again.StatusCode)
	}
	calls, after, err := g.control.Calls(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].Scope != BootScope {
		t.Errorf("a call before any scope was logged %+v, want scope %s", calls, BootScope)
	}
	calls = calls[next:]
	if next != 1 || after != 2 || len(calls) != 1 || calls[0].Scope != "ac-1/a1" {
		t.Errorf("since %d: %+v, next %d", next, calls, after)
	}
}

// TestHandshakeFailureIsLogged is a client that does not trust the run's
// CA: it gives up on TLS, and the log names the host.
func TestHandshakeFailureIsLogged(t *testing.T) {
	g := start(t)
	proxy, _ := url.Parse(g.ts.URL)
	distrust := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://pinned.example.test/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := distrust.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a client without the run's CA completed TLS")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if calls := g.calls(t); len(calls) == 1 {
			if c := calls[0]; c.Host != "pinned.example.test" || c.AnsweredBy != deps.AnsweredHandshakeFailed || c.Reason == "" {
				t.Errorf("logged %+v", c)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the failed handshake was not logged")
}

func TestLeafCertificatesAreMadePerHostAndKept(t *testing.T) {
	g := start(t)
	a1, err := g.srv.leaf("api.a.test")
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := g.srv.leaf("api.a.test")
	b, _ := g.srv.leaf("api.b.test")
	ip, _ := g.srv.leaf("10.0.0.9")
	if a1 != a2 || a1 == b {
		t.Error("leaves are not kept per host")
	}
	cert, err := x509.ParseCertificate(a1.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(g.srv.CACert())
	if _, err := cert.Verify(x509.VerifyOptions{DNSName: "api.a.test", Roots: pool}); err != nil {
		t.Errorf("the leaf does not verify for its host: %v", err)
	}
	ipCert, _ := x509.ParseCertificate(ip.Certificate[0])
	if len(ipCert.IPAddresses) != 1 || len(ipCert.DNSNames) != 0 {
		t.Errorf("an IP host got DNS %v and IPs %v", ipCert.DNSNames, ipCert.IPAddresses)
	}
}

// TestOnlyTheCACertificateIsWritten: the CA's private key stays in the
// gateway's memory. WriteCA writes one file, holding one certificate and
// no key.
func TestOnlyTheCACertificateIsWritten(t *testing.T) {
	srv, err := New(testToken)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := srv.WriteCA(dir); err != nil {
		t.Fatalf("WriteCA: %v", err)
	}
	checkOnlyCert(t, dir)
}

func checkOnlyCert(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != CAFile {
		t.Fatalf("the CA folder holds %v, want only %s", entries, CAFile)
	}
	raw, err := os.ReadFile(filepath.Join(dir, CAFile))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("PRIVATE")) {
		t.Fatalf("%s holds a private key", CAFile)
	}
	var blocks []string
	for rest := raw; ; {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			if len(bytes.TrimSpace(rest)) > 0 {
				t.Errorf("%s holds more than PEM", CAFile)
			}
			break
		}
		blocks = append(blocks, b.Type)
	}
	if len(blocks) != 1 || blocks[0] != "CERTIFICATE" {
		t.Errorf("%s holds %v, want one CERTIFICATE", CAFile, blocks)
	}
	cert, err := tls.X509KeyPair(raw, raw)
	if err == nil || cert.PrivateKey != nil {
		t.Error("a key pair could be read from the CA file")
	}
}

// TestServeWritesTheCertificateThenListens is the helper's whole life:
// the token comes from the environment, the CA certificate is written,
// and the gateway serves until the context ends.
func TestServeWritesTheCertificateThenListens(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, ServeOptions{Listen: "127.0.0.1:0", CADir: dir, Token: testToken, Ready: ready, Log: io.Discard})
	}()
	var addr string
	select {
	case addr = <-ready:
	case err := <-done:
		t.Fatalf("Serve: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the gateway did not start")
	}
	checkOnlyCert(t, dir)
	c := &Client{Base: "http://" + addr, Token: testToken}
	if _, _, err := c.Calls(t.Context(), 0); err != nil {
		t.Errorf("Calls: %v", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve after cancel: %v", err)
	}
	if err := Serve(t.Context(), ServeOptions{Listen: "127.0.0.1:0", CADir: dir, Token: "short"}); err == nil {
		t.Error("Serve started with a short token")
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBrowserRequestsUseOnlyLoadedFakes(t *testing.T) {
	g := start(t, "fc/fakes/pay.test.yml", paymentsFake)
	for _, tc := range []struct {
		url  string
		fake bool
	}{
		{"https://pay.test/status", true},
		{"https://other.test/status", false},
		{"wss://pay.test/status", false},
		{"https://user@pay.test/status", false},
	} {
		if got := g.control.Fakes(tc.url); got != tc.fake {
			t.Errorf("Fakes(%q) = %v", tc.url, got)
		}
	}
	out, err := g.control.Browser(t.Context(), BrowserRequest{URL: "https://pay.test/status", Method: "GET"})
	if err != nil || out.Status != 200 || string(out.Body) != "up" {
		t.Fatalf("browser reply %+v, %v", out, err)
	}
	calls, _, err := g.control.Calls(t.Context(), 0)
	if err != nil || len(calls) != 1 || calls[0].AnsweredBy != deps.AnsweredFake {
		t.Fatalf("calls %+v, %v", calls, err)
	}
}
