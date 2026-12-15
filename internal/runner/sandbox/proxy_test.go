package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// syncBuffer is a log the proxy's goroutines can share.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, err := b.buf.Write(p)
	if err != nil {
		return n, fmt.Errorf("log: %w", err)
	}
	return n, nil
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testProxy serves a Proxy that resolves every name in hosts to loopback and
// treats loopback as public, so tests can reach local servers through it.
func testProxy(t *testing.T, allow []string, port int) (*url.URL, *syncBuffer) {
	t.Helper()
	logs := &syncBuffer{}
	p := &Proxy{
		Allow: allow,
		Ports: []int{port},
		Resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
			if strings.HasSuffix(host, ".test") {
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			}
			return nil, fmt.Errorf("no such host %s", host)
		},
		AllowAddr: func(netip.Addr) bool { return true },
		Log:       logs,
	}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u, logs
}

func serverPort(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	_, p, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestProxyTunnelsToAnAllowedHost(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "package index")
	}))
	defer upstream.Close()
	port := serverPort(t, upstream)
	proxyURL, _ := testProxy(t, []string{"registry.test"}, port)

	client := upstream.Client()
	transport := client.Transport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(proxyURL)
	transport.TLSClientConfig.ServerName = "example.com"
	client.Transport = transport

	resp, err := client.Do(get(t, fmt.Sprintf("https://REGISTRY.test.:%d/index", port)))
	if err != nil {
		t.Fatalf("GET through the proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "package index" {
		t.Fatalf("body %q", body)
	}
}

func TestProxyForwardsPlainHTTPToAnAllowedHost(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "plain "+r.URL.Path) //nolint:gosec // a test server echoing its path
	}))
	defer upstream.Close()
	port := serverPort(t, upstream)
	proxyURL, _ := testProxy(t, []string{"mirror.test"}, port)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}

	resp, err := client.Do(get(t, fmt.Sprintf("http://mirror.test:%d/simple/", port)))
	if err != nil {
		t.Fatalf("GET through the proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "plain /simple/" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestProxyRefuses(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("a refused request reached the upstream")
	}))
	defer upstream.Close()
	port := serverPort(t, upstream)
	tests := []struct {
		name   string
		method string
		target string
		reason string
		ports  int // the allowed port when it is not the upstream's
	}{
		{"an unlisted host", http.MethodConnect, fmt.Sprintf("evil.test:%d", port), "evil.test is not in egress.build", 0},
		{"an unlisted host over plain HTTP", http.MethodGet, fmt.Sprintf("http://evil.test:%d/x", port), "evil.test is not in egress.build", 0},
		{"a listed host on another port", http.MethodConnect, "registry.test:22", "port 22 is not allowed", 0},
		{"an IP literal", http.MethodConnect, fmt.Sprintf("127.0.0.1:%d", port), "127.0.0.1 is not in egress.build", 0},
		{"a host that does not resolve", http.MethodConnect, fmt.Sprintf("registry.invalid:%d", port), "resolve registry.invalid", 0},
		{"an origin-form request", http.MethodGet, "/x", "only absolute http:// URLs", 0},
		{"a port past 65535 that would wrap to the upstream", http.MethodConnect, fmt.Sprintf("registry.test:%d", port+65536), fmt.Sprintf("port %q", strconv.Itoa(port+65536)), port + 65536},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed := port
			if tt.ports != 0 {
				allowed = tt.ports
			}
			proxyURL, logs := testProxy(t, []string{"registry.test", "registry.invalid"}, allowed)
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", proxyURL.Host)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			host := tt.target
			if u, err := url.Parse(tt.target); err == nil && u.Host != "" {
				host = u.Host
			} else if strings.HasPrefix(tt.target, "/") {
				host = "fc-proxy"
			}
			fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\n\r\n", tt.method, tt.target, host)
			line, err := readStatusLine(conn)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(line, " 403 ") {
				t.Fatalf("status line %q, want 403", line)
			}
			if !strings.Contains(logs.String(), "fc-proxy: refused") || !strings.Contains(logs.String(), tt.reason) {
				t.Errorf("log %q does not give the reason %q", logs.String(), tt.reason)
			}
		})
	}
}

func TestProxyRefusesAnAllowedNameThatResolvesPrivate(t *testing.T) {
	logs := &syncBuffer{}
	p := &Proxy{
		Allow: []string{"registry.example.com"},
		Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
		},
		Log: logs,
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodConnect, "http://registry.example.com:443", nil)
	req.Host = "registry.example.com:443"
	req.URL = &url.URL{Host: "registry.example.com:443"}
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
	if !strings.Contains(logs.String(), "169.254.169.254") {
		t.Errorf("log %q does not name the refused address", logs.String())
	}
}

func TestPublicAddr(t *testing.T) {
	tests := map[string]bool{
		"8.8.8.8":           true,
		"104.16.0.1":        true,
		"2001:4860::8888":   true,
		"127.0.0.1":         false,
		"10.1.2.3":          false,
		"172.17.0.1":        false,
		"192.168.1.1":       false,
		"169.254.169.254":   false,
		"100.64.0.1":        false,
		"0.0.0.0":           false,
		"224.0.0.1":         false,
		"255.255.255.255":   false,
		"::1":               false,
		"fd00::1":           false,
		"fe80::1":           false,
		"::":                false,
		"::ffff:10.0.0.1":   false,
		"::ffff:8.8.8.8":    true,
		"::ffff:100.64.0.1": false,
		"fd00:ec2::254":     false,
		"198.18.0.1":        false,
		"192.0.0.1":         false,
		"64:ff9b::a00:1":    false,
		"2001:db8::1":       false,
		"240.0.0.1":         false,
		"203.0.113.7":       false,
		"100.100.100.200":   false,
		"192.88.99.1":       false,
		"2002:a00:1::1":     false,
		"ff02::1":           false,
		"fec0::1":           false,
		"64:ff9b:1::1":      false,
		"2001:10::1":        false,
		"2001::1":           false,
		"2620:0:2d0:200::":  true,
	}
	for addr, want := range tests {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("publicAddr(%s) = %v, want %v", addr, got, want)
		}
	}
}

func get(t *testing.T, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func readStatusLine(conn net.Conn) (string, error) {
	buf := make([]byte, 0, 64)
	one := make([]byte, 1)
	for len(buf) < 512 {
		if _, err := conn.Read(one); err != nil {
			return string(buf), fmt.Errorf("read status: %w", err)
		}
		if one[0] == '\n' {
			return string(buf), nil
		}
		buf = append(buf, one[0])
	}
	return string(buf), nil
}
