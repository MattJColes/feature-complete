package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/gateway"
)

// syncWriter is an output the command and the test read and write at once.
type syncWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p) //nolint:wrapcheck // a bytes.Buffer never fails
}

func (w *syncWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// waitFor waits for a line starting with prefix and returns the rest of it.
func waitFor(t *testing.T, w *syncWriter, prefix string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for line := range strings.Lines(w.String()) {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
				return rest
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no line starting %q in %q", prefix, w.String())
	return ""
}

func TestSandboxHealthExitsZeroWhenHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"sandbox-health", "--url", srv.URL, "--timeout", "2s"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestSandboxHealthExitsOneOnTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"sandbox-health", "--url", srv.URL, "--timeout", "200ms", "--interval", "20ms"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "503") {
		t.Errorf("stderr %q does not name the last answer", stderr.String())
	}
}

func TestSandboxProxyRefusesAnUnlistedHost(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stdout, stderr syncWriter
	done := make(chan int, 1)
	go func() {
		done <- Execute(ctx, []string{"sandbox-proxy", "--listen", "127.0.0.1:0", "--allow", "registry.example.com"}, &stdout, &stderr)
	}()
	addr := waitFor(t, &stdout, "fc-proxy: listening on ")
	proxyURL, err := url.Parse("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://evil.example.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status %d, want 403", resp.StatusCode)
	}
	if !strings.Contains(stderr.String(), "fc-proxy: refused GET evil.example.com:80") {
		t.Errorf("stderr %q does not log the refusal", stderr.String())
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit %d after cancel, stderr %q", code, stderr.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the proxy did not stop with its context")
	}
}

// TestSandboxGatewayServesWithTheTokenFromItsEnvironment is the gateway
// helper as its container runs it: the token from the environment, the CA
// certificate written to the volume, then the control path open.
func TestSandboxGatewayServesWithTheTokenFromItsEnvironment(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	t.Setenv(gateway.TokenEnv, token)
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	var stdout, stderr syncWriter
	done := make(chan int, 1)
	go func() {
		done <- Execute(ctx, []string{"sandbox-gateway", "--listen", "127.0.0.1:0", "--ca-dir", dir}, &stdout, &stderr)
	}()
	addr := waitFor(t, &stdout, "fc-gateway: listening on ")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != gateway.CAFile {
		t.Errorf("the CA folder holds %v (%v), want only %s", entries, err, gateway.CAFile)
	}
	c := &gateway.Client{Base: "http://" + addr, Token: token}
	if _, _, err := c.Calls(t.Context(), 0); err != nil {
		t.Errorf("Calls: %v", err)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("exit %d after cancel, stderr %q", code, stderr.String())
	}
}

func TestSandboxGatewayRefusesToStartWithoutAToken(t *testing.T) {
	t.Setenv(gateway.TokenEnv, "")
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"sandbox-gateway", "--listen", "127.0.0.1:0", "--ca-dir", t.TempDir()}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), gateway.TokenEnv) {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}
