package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProxyPort is the port the build proxy listens on inside its container.
const ProxyPort = 3128

// Proxy is the build phase's allowlisting proxy. It serves CONNECT tunnels
// and plain HTTP to the hosts in Allow and nothing else. Each name is
// resolved once and dialled by address, and an address that is not public
// unicast (loopback, private, link-local, cloud metadata and the like) is
// refused even when its name is listed.
type Proxy struct {
	// Allow is the exact host names: the manifest's egress.build and the
	// hosts of fc-runner's own registry mirrors.
	Allow []string
	// Ports are the destination ports allowed. Empty means 80 and 443.
	Ports []int
	// Resolve looks a name up. Empty means the system resolver.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	// AllowAddr says whether an address may be dialled. Empty means public
	// unicast only.
	AllowAddr func(netip.Addr) bool
	// Log receives one line per refused request.
	Log io.Writer

	logMu sync.Mutex
}

// errRefused marks a request the allowlist turned away.
var errRefused = errors.New("refused")

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.connect(w, r)
		return
	}
	p.forward(w, r)
}

func (p *Proxy) connect(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Host
	if target == "" {
		target = r.Host
	}
	upstream, err := p.dial(r.Context(), target)
	if err != nil {
		p.refuse(w, r, target, err)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "fc-proxy: tunnelling not supported", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	go splice(upstream, io.MultiReader(buffered, client), client)
	splice(client, upstream, upstream)
}

// splice copies src to dst, then closes closer so the other direction ends.
func splice(dst io.Writer, src io.Reader, closer io.Closer) {
	_, _ = io.Copy(dst, src)
	_ = closer.Close()
}

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request) {
	if !r.URL.IsAbs() || r.URL.Scheme != "http" {
		p.refuse(w, r, r.URL.String(), fmt.Errorf("%w: only absolute http:// URLs are proxied", errRefused))
		return
	}
	target := r.URL.Host
	if r.URL.Port() == "" {
		target = net.JoinHostPort(r.URL.Hostname(), "80")
	}
	conn, err := p.dial(r.Context(), target)
	if err != nil {
		p.refuse(w, r, target, err)
		return
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
		DisableKeepAlives: true,
	}
	defer transport.CloseIdleConnections()
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Keep-Alive"} {
		out.Header.Del(h)
	}
	resp, err := transport.RoundTrip(out)
	if err != nil {
		http.Error(w, "fc-proxy: upstream failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// dial checks target against the allowlist, resolves it and connects to the
// first address that may be dialled.
func (p *Proxy) dial(ctx context.Context, target string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(target)
	if err != nil {
		return nil, fmt.Errorf("%w: %q is not host:port", errRefused, target)
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	port16, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("%w: port %q", errRefused, portText)
	}
	port := int(port16)
	ports := p.Ports
	if len(ports) == 0 {
		ports = []int{80, 443}
	}
	if !slices.Contains(ports, port) {
		return nil, fmt.Errorf("%w: port %d is not allowed", errRefused, port)
	}
	if !slices.Contains(p.Allow, host) {
		return nil, fmt.Errorf("%w: %s is not in egress.build", errRefused, host)
	}
	resolve := p.Resolve
	if resolve == nil {
		resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, fmt.Errorf("lookup: %w", err)
			}
			return addrs, nil
		}
	}
	addrs, err := resolve(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve %s: %w", errRefused, host, err)
	}
	allowAddr := p.AllowAddr
	if allowAddr == nil {
		allowAddr = publicAddr
	}
	var refused []string
	dialer := net.Dialer{Timeout: 15 * time.Second}
	for _, addr := range addrs {
		addr = addr.Unmap()
		if !allowAddr(addr) {
			refused = append(refused, addr.String())
			continue
		}
		conn, err := dialer.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, uint16(port16)).String())
		if err == nil {
			return conn, nil
		}
	}
	if len(refused) > 0 {
		return nil, fmt.Errorf("%w: %s resolves to %s, which is not public", errRefused, host, strings.Join(refused, ", "))
	}
	return nil, fmt.Errorf("%w: could not connect to %s", errRefused, host)
}

func (p *Proxy) refuse(w http.ResponseWriter, r *http.Request, target string, err error) {
	if p.Log != nil {
		p.logMu.Lock()
		fmt.Fprintf(p.Log, "fc-proxy: refused %s %s: %v\n", r.Method, target, err)
		p.logMu.Unlock()
	}
	http.Error(w, "fc-proxy: refused by the build allowlist", http.StatusForbidden)
}

// publicAddr reports whether addr is public unicast: not loopback, private,
// link-local, shared, multicast, documentation, benchmarking, translation
// or another special-purpose block from the IANA registries.
func publicAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, block := range specialBlocks() {
		if block.Contains(addr) {
			return false
		}
	}
	return true
}

func specialBlocks() []netip.Prefix {
	blocks := []string{
		"0.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "192.0.0.0/24",
		"192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23",
		"2001:db8::/32", "2002::/16", "fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
	}
	out := make([]netip.Prefix, len(blocks))
	for i, b := range blocks {
		out[i] = netip.MustParsePrefix(b)
	}
	return out
}
