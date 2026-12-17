package gateway

import (
	"bufio"
	"bytes"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/auth"
)

const (
	// Port is the port the gateway listens on.
	Port = 3128
	// Alias is the gateway's name on the run network.
	Alias = "fc-gateway"
	// CAFile is the CA certificate's file name in the folder the gateway
	// writes it to.
	CAFile = "ca.pem"
	// TokenEnv carries the control token into the gateway's container.
	TokenEnv = "FC_GATEWAY_TOKEN"
	// RefusedHeader is on every refusal, with the reason.
	RefusedHeader = "X-FC-Refused"
)

// Caps, all defaults to tune.
const (
	// maxBody is how much of a request body is read to match it.
	maxBody = 1 << 20
	// maxCalls is how many calls the log holds; later ones are counted.
	maxCalls = 10000
	// handshakeTimeout and idleTimeout bound a CONNECT tunnel.
	handshakeTimeout = 15 * time.Second
	idleTimeout      = 60 * time.Second
	// minToken is the shortest control token the gateway accepts.
	minToken = 32
)

// controlPrefix starts every control path: /_fc/<token>/<action>.
const controlPrefix = "/_fc/"

// Server is the gateway. It is safe for concurrent use.
type Server struct {
	provider *auth.Provider
	token    string
	ca       *authority
	now      func() time.Time

	mu      sync.Mutex
	book    *deps.Book
	scope   string
	calls   []deps.Call
	next    int
	dropped int
	serial  uint64
	pending chan Pending
	waiting map[uint64]chan deps.Answer
}

// BootScope tags the calls before the runner names a scope: those the app
// makes while it builds, starts and is set up.
const BootScope = "boot"

// New makes a gateway with a new CA, guarded by token.
func New(token string) (*Server, error) {
	if len(token) < minToken {
		return nil, fmt.Errorf("gateway: the control token must be at least %d characters", minToken)
	}
	ca, err := newAuthority(time.Now())
	if err != nil {
		return nil, err
	}
	book, err := deps.NewBook(nil)
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	return &Server{pending: make(chan Pending), token: token, ca: ca, now: time.Now, book: book, scope: BootScope}, nil
}

// CACert is the CA certificate, PEM encoded.
func (s *Server) CACert() []byte { return bytes.Clone(s.ca.certPEM) }

// WriteCA writes the CA certificate, and only it, to dir/CAFile.
func (s *Server) WriteCA(dir string) error { return s.ca.writeCert(dir) }

func (s *Server) leaf(host string) (*tls.Certificate, error) { return s.ca.leaf(host, s.now()) }

// ServeHTTP routes a request: CONNECT opens a TLS tunnel, an absolute URI
// is a plain HTTP call, and anything else must be a control call holding
// the token.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodConnect:
		s.connect(w, r)
	case r.URL.IsAbs():
		s.plain(w, r)
	default:
		s.control(w, r)
	}
}

// tokenMatches compares a presented token with the real one in constant
// time, so the app cannot learn it a byte at a time.
func tokenMatches(got, want string) bool {
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// control serves the runner. A request without the token is refused and
// changes nothing.
func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	rest, ok := strings.CutPrefix(r.URL.Path, controlPrefix)
	token, action, _ := strings.Cut(rest, "/")
	if !ok || !tokenMatches(token, s.token) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch {
	case action == "provider" && r.Method == http.MethodPut:
		s.startProvider(w, r)
	case action == "browser" && r.Method == http.MethodPost:
		s.browser(w, r)
	case action == "synthesis" && r.Method == http.MethodPut:
		s.mu.Lock()
		if s.waiting == nil {
			s.waiting = make(map[uint64]chan deps.Answer)
		}
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case action == "pending" && r.Method == http.MethodGet:
		select {
		case p := <-s.pending:
			writeJSON(w, http.StatusOK, p)
		case <-time.After(2 * time.Second):
			writeJSON(w, http.StatusOK, Pending{})
		case <-r.Context().Done():
			return
		}
	case action == "resolve" && r.Method == http.MethodPost:
		s.resolve(w, r)
	case action == "fakes" && r.Method == http.MethodPut:
		var files []deps.FakeFile
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&files); err != nil {
			http.Error(w, "read the fake files: "+err.Error(), http.StatusBadRequest)
			return
		}
		book, err := deps.NewBook(files)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.book = book
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case action == "scope" && r.Method == http.MethodPost:
		var in struct {
			Scope string `json:"scope"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
			http.Error(w, "read the scope: "+err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.scope = in.Scope
		s.book.Reset()
		next := s.next
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]int{"next": next})
	case action == "calls" && r.Method == http.MethodGet:
		since, err := strconv.Atoi(r.URL.Query().Get("since"))
		if err != nil || since < 0 {
			http.Error(w, "since must be a call index", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.since(since))
	default:
		http.Error(w, "no such control call", http.StatusNotFound)
	}
}

// callsPage is the control path's answer to a log read.
type callsPage struct {
	Calls []deps.Call `json:"calls"`
	// Next is the index to read from next time.
	Next int `json:"next"`
	// Dropped counts calls past the log's cap, since the gateway started.
	Dropped int `json:"dropped,omitempty"`
}

func (s *Server) since(i int) callsPage {
	s.mu.Lock()
	defer s.mu.Unlock()
	page := callsPage{Calls: []deps.Call{}, Next: s.next, Dropped: s.dropped}
	for _, c := range s.calls {
		if c.Index >= i {
			page.Calls = append(page.Calls, c)
		}
	}
	return page
}

// record adds a call to the log and returns it with its index and scope.
func (s *Server) record(c deps.Call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.calls) >= maxCalls {
		s.dropped++
		return
	}
	c.Index, c.At = s.next, s.now().UTC()
	if c.Scope == "" {
		c.Scope = s.scope
	}
	s.next++
	s.calls = append(s.calls, c)
}

// outgoing is the gateway's answer to one call.
type outgoing struct {
	status  int
	headers http.Header
	body    []byte
}

// answer finds the response for one outside call and logs it.
func (s *Server) answer(scheme, host string, r *http.Request) outgoing {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		body = nil
	}
	in := deps.Incoming{
		Host: host, Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
		ContentType: r.Header.Get("Content-Type"), Body: body,
	}
	s.mu.Lock()
	provider := s.provider
	ans, refused := s.book.Answer(in)
	s.mu.Unlock()
	call := deps.Call{
		Scheme: scheme, Host: host, Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
		Request: deps.Record(r.Header, body),
	}
	if status, value := provider.Answer(host, r.Method, r.URL.Path, r.Header.Get("X-Amz-Target"), body); status != 0 {
		data, _ := json.Marshal(value)
		call.Status, call.AnsweredBy = status, "provider"
		call.Request.Body, call.Response.Body = deps.Hidden, deps.Hidden
		s.record(call)
		return outgoing{status: status, headers: http.Header{"Content-Type": {"application/json"}}, body: data}
	}
	call.AnsweredBy = deps.AnsweredFake
	if refused != "" {
		ans = s.park(r.Context(), call)
		if ans.Status >= 200 && ans.Status <= 599 {
			refused = ""
			call.AnsweredBy = deps.AnsweredSynthesised
		}
	}
	var out outgoing
	if refused != "" {
		out = refusal(host, refused)
		call.AnsweredBy, call.Reason = deps.AnsweredRefused, refused
	} else {
		out = outgoing{status: ans.Status, headers: http.Header{}, body: ans.Body}
		for k, v := range ans.Headers {
			out.headers.Set(k, v)
		}
		call.FakeFile = ans.File
	}
	if r.Method == http.MethodHead {
		out.body = nil
	}
	call.Status = out.status
	call.Response = deps.Record(out.headers, out.body)
	s.record(call)
	return out
}

func refusal(host, reason string) outgoing {
	body, _ := json.Marshal(map[string]string{
		"error":     "refused by the feature-complete gateway: no fake file answers this call",
		"host":      host,
		"reason":    reason,
		"fake_file": deps.FakesDir + "/" + host + ".yml",
	})
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set(RefusedHeader, reason)
	return outgoing{status: http.StatusBadGateway, headers: h, body: body}
}

// plain answers an HTTP call sent to the gateway as a proxy.
func (s *Server) plain(w http.ResponseWriter, r *http.Request) {
	out := s.answer(r.URL.Scheme, strings.ToLower(r.URL.Hostname()), r)
	for k, v := range out.headers {
		w.Header()[k] = v
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(out.body)))
	w.WriteHeader(out.status)
	_, _ = w.Write(out.body)
}

// connect opens a CONNECT tunnel, terminates TLS with a leaf for the host
// and answers the HTTP/1.1 calls inside it.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.URL.Hostname())
	if host == "" {
		host = strings.ToLower(hostOnly(r.Host))
	}
	hj, ok := w.(http.Hijacker)
	if !ok || host == "" {
		http.Error(w, "cannot open a tunnel", http.StatusBadRequest)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	if _, err := brw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	if err := brw.Flush(); err != nil {
		return
	}
	cert, err := s.leaf(host)
	if err != nil {
		s.record(deps.Call{Scheme: "https", Host: host, AnsweredBy: deps.AnsweredHandshakeFailed, Reason: err.Error()})
		return
	}
	tconn := tls.Server(&bufferedConn{Conn: conn, r: brw.Reader}, &tls.Config{
		Certificates: []tls.Certificate{*cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
	})
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	if err := tconn.HandshakeContext(r.Context()); err != nil {
		s.record(deps.Call{Scheme: "https", Host: host, AnsweredBy: deps.AnsweredHandshakeFailed, Reason: handshakeReason(err)})
		return
	}
	br := bufio.NewReader(tconn)
	for {
		_ = conn.SetDeadline(time.Now().Add(idleTimeout))
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		out := s.answer("https", host, req)
		_, _ = io.Copy(io.Discard, io.LimitReader(req.Body, maxBody))
		resp := &http.Response{
			StatusCode: out.status, ProtoMajor: 1, ProtoMinor: 1, Request: req,
			Header: out.headers, ContentLength: int64(len(out.body)), Body: io.NopCloser(bytes.NewReader(out.body)),
			Close: req.Close,
		}
		if resp.Header == nil {
			resp.Header = http.Header{}
		}
		if err := resp.Write(tconn); err != nil || req.Close {
			return
		}
	}
}

// handshakeReason is a handshake error as the log shows it.
func handshakeReason(err error) string {
	if errors.Is(err, io.EOF) {
		return "the client closed the connection during the TLS handshake; it may not trust the run's CA"
	}
	return err.Error()
}

// hostOnly drops the port from host:port.
func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}

// bufferedConn reads what the hijacked reader had buffered before the
// connection itself, so an early ClientHello is not lost.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) } //nolint:wrapcheck // a net.Conn's own errors

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
