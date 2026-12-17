package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/injection"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Caps on one HTTP exchange. Both are defaults to tune.
const (
	httpBodyCap = 64 << 10
	httpTimeout = 30 * time.Second
)

// HTTP sends one request to the sandbox app and records the exchange.
type HTTP struct{}

type httpInput struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// Spec describes the tool to the model.
func (HTTP) Spec() model.Tool {
	return model.Tool{
		Name:        "http",
		Description: "Send one HTTP request to the app and record the exchange as evidence. url is a path such as /api/invoices, or a full URL on the app. Requests to any other origin are refused.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["url"],
  "properties": {
    "method": {"enum": ["GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE"]},
    "url": {"type": "string", "minLength": 1},
    "headers": {"type": "object", "additionalProperties": {"type": "string"}},
    "body": {"type": "string"}
  }
}`),
	}
}

// Class is safe for GET, HEAD and OPTIONS, and unsafe for anything that can
// change the app's state.
func (HTTP) Class(input json.RawMessage) runtime.Class {
	var in httpInput
	_ = json.Unmarshal(input, &in)
	switch strings.ToUpper(in.Method) {
	case "", http.MethodGet, http.MethodHead, http.MethodOptions:
		return runtime.Safe
	default:
		return runtime.Unsafe
	}
}

// secretHeaders are the headers an exchange item never shows.
func secretHeader(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "x-auth-token", "x-csrf-token":
		return true
	}
	return false
}

// exchange is the JSON an exchange item holds.
type exchange struct {
	Request  exchangeRequest  `json:"request"`
	Response exchangeResponse `json:"response"`
}

type exchangeRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

type exchangeResponse struct {
	Status        int               `json:"status"`
	Headers       map[string]string `json:"headers,omitempty"`
	Body          string            `json:"body"`
	BodyTruncated bool              `json:"body_truncated,omitempty"`
}

// Call sends the request. The origin is checked before it is sent. A
// redirect is not followed: its status and Location are the evidence, and
// the agent can request the target itself, through the same check.
func (HTTP) Call(ctx context.Context, env *Env, call Call) (Result, error) {
	var in httpInput
	if r, ok := decode(call.Input, &in); !ok {
		return r, nil
	}
	method := strings.ToUpper(in.Method)
	if method == "" {
		method = http.MethodGet
	}
	target, err := resolve(env.BaseURL, in.URL)
	if err != nil {
		return failed("the url is not valid: %v", err), nil
	}
	if err := env.Lock.Check(target); err != nil {
		return blocked(env, err), nil
	}
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(in.Body))
	if err != nil {
		return failed("the request is not valid: %v", err), nil
	}
	for k, v := range in.Headers {
		req.Header.Set(k, v)
	}
	for k, vs := range env.Headers {
		req.Header[k] = slices.Clone(vs)
	}

	resp, err := lockedClient(env).Do(req)
	if err != nil {
		if b := (*browser.BlockedError)(nil); errors.As(err, &b) {
			return blocked(env, b), nil
		}
		return failed("the request failed: %s", env.redact(err.Error())), nil
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, httpBodyCap+1))
	if err != nil {
		return failed("reading the response failed: %s", env.redact(err.Error())), nil
	}
	truncated := len(body) > httpBodyCap
	if truncated {
		body = body[:httpBodyCap]
	}

	ex := exchange{
		Request: exchangeRequest{Method: method, URL: target, Headers: shown(req.Header), Body: in.Body},
		Response: exchangeResponse{
			Status: resp.StatusCode, Headers: shown(resp.Header), Body: string(body), BodyTruncated: truncated,
		},
	}
	raw, err := json.MarshalIndent(ex, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("http: encode the exchange: %w", err)
	}
	meta := env.meta(contract.EvidenceNetwork, "exchange", "application/json", "http",
		fmt.Sprintf("%s %s returned %d", method, req.URL.Path, resp.StatusCode))
	done := 1
	meta.RequestsCompleted = &done
	item, note, err := env.record(ctx, env.rel(call, "http.json"), raw, meta, "the exchange")
	if err != nil {
		return Result{}, fmt.Errorf("http: record the exchange: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\nHTTP %d\n", note, resp.StatusCode)
	for _, h := range []string{"Content-Type", "Location"} {
		if v := resp.Header.Get(h); v != "" {
			fmt.Fprintf(&b, "%s: %s\n", h, env.redact(v))
		}
	}
	if truncated {
		fmt.Fprintf(&b, "The body was cut at %d bytes.\n", httpBodyCap)
	}
	b.WriteString(injection.Wrap(injection.Page, env.redact(string(body))))
	return Result{Content: b.String(), Items: kept(item)}, nil
}

// resolve turns a path into a URL on the app. A full URL is kept as it is,
// for the lock to judge.
func resolve(base, raw string) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("app.base_url: %w", err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err //nolint:wrapcheck // reported to the model as is
	}
	return b.ResolveReference(u).String(), nil
}

// lockedClient is env's client, or a plain one, that never follows a
// redirect, so it sends only the request the lock checked.
func lockedClient(env *Env) *http.Client {
	c := http.Client{Timeout: httpTimeout}
	if env.Client != nil {
		c = *env.Client
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &c
}

// shown is the headers as an exchange item shows them: one value each, with
// credentials replaced.
func shown(h http.Header) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for k, vs := range h {
		v := strings.Join(vs, ", ")
		if secretHeader(k) {
			v = redact.Placeholder
		}
		out[strings.ToLower(k)] = v
	}
	return out
}

func blocked(env *Env, err error) Result {
	return failed("blocked_origin: %s", env.redact(err.Error()))
}
