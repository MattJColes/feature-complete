package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// BrowserRequest carries a routed browser request as data. The runner never dials its URL.
type BrowserRequest struct {
	URL, Method string
	Headers     map[string]string
	Body        []byte
}

// BrowserReply is the response to fulfil in the page.
type BrowserReply struct {
	Status  int
	Headers map[string]string
	Body    []byte
}

// Fakes reports whether the URL is an HTTP target covered by a loaded file.
func (c *Client) Fakes(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && (u.Scheme == "http" || u.Scheme == "https") && c.fakes[strings.ToLower(u.Hostname())]
}

// Browser asks the gateway to match a browser request against its current book.
func (c *Client) Browser(ctx context.Context, in BrowserRequest) (BrowserReply, error) {
	var reply BrowserReply
	if !c.Fakes(in.URL) || len(in.Body) > maxBody {
		return reply, errors.New("gateway: invalid browser request")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return reply, fmt.Errorf("gateway browser: %w", err)
	}
	err = c.do(ctx, http.MethodPost, "browser", body, &reply)
	return reply, err
}

func (s *Server) browser(w http.ResponseWriter, r *http.Request) {
	var in BrowserRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&in); err != nil {
		http.Error(w, "invalid browser call", http.StatusBadRequest)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), in.Method, in.URL, bytes.NewReader(in.Body))
	if err != nil || req.URL.Hostname() == "" || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		http.Error(w, "invalid browser target", http.StatusBadRequest)
		return
	}
	for k, v := range in.Headers {
		req.Header.Set(k, v)
	}
	out := s.answer(req.URL.Scheme, strings.ToLower(req.URL.Hostname()), req)
	reply := BrowserReply{Status: out.status, Body: out.body, Headers: map[string]string{}}
	for k := range out.headers {
		reply.Headers[k] = out.headers.Get(k)
	}
	writeJSON(w, http.StatusOK, reply)
}
