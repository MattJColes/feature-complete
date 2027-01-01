package deps

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/core/injection"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// Who answered a call.
const (
	// AnsweredFake: a fake file's pair.
	AnsweredFake = "fake"
	// AnsweredSynthesised records a runner-generated reply.
	AnsweredSynthesised = "synthesised"
	// AnsweredRefused: nothing; the gateway refused it at once with a 502.
	AnsweredRefused = "refused"
	// AnsweredHandshakeFailed: the client gave up on TLS with the gateway,
	// most likely because it does not trust the run's CA.
	AnsweredHandshakeFailed = "handshake_failed"
)

// EvidenceSubkind is the subkind of the network items that hold the
// gateway's log.
const EvidenceSubkind = "gateway"

// EvidenceFile is the name of each such item's file.
const EvidenceFile = "outside-calls.json"

// BodyCap is how much of one body the log keeps. A default to tune.
const BodyCap = 16 << 10

// Hidden stands in for a secret header's value.
const Hidden = redact.Placeholder

// Call is one outside call in the gateway's log.
type Call struct {
	// Index counts the calls from 0, in the order the gateway saw them.
	Index int `json:"index"`
	// Scope is what the runner was doing, such as ac-1/a1, sweep or boot.
	Scope string    `json:"scope,omitempty"`
	At    time.Time `json:"at"`
	// Scheme is http or https.
	Scheme string `json:"scheme"`
	Host   string `json:"host"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	Query  string `json:"query,omitempty"`
	// Status is what the app got back; 0 when the handshake failed.
	Status     int    `json:"status,omitempty"`
	AnsweredBy string `json:"answered_by"`
	// FakeFile is the fake file that answered.
	FakeFile string `json:"fake_file,omitempty"`
	// Reason is why a call was refused or its handshake failed.
	Reason   string  `json:"reason,omitempty"`
	Request  Message `json:"request"`
	Response Message `json:"response"`
}

// Message is a request or response as the log shows it: no secret
// headers, and a redacted body cut to BodyCap.
type Message struct {
	Headers   map[string]string `json:"headers,omitzero"`
	Body      string            `json:"body,omitempty"`
	Truncated bool              `json:"truncated,omitempty"`
}

// Log is the evidence file of one stretch of calls, such as one criterion
// attempt's.
type Log struct {
	Scope string `json:"scope"`
	Calls []Call `json:"calls"`
}

// secretHeader reports a header whose value the log never shows.
func secretHeader(name string) bool {
	return slices.Contains([]string{
		"authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "api-key",
		"x-auth-token", "x-csrf-token", "x-amz-security-token", "x-goog-api-key",
	}, strings.ToLower(name))
}

// Record is a request or response as the log keeps it.
func Record(h http.Header, body []byte) Message {
	m := Message{}
	for k, v := range h {
		if len(v) == 0 {
			continue
		}
		if m.Headers == nil {
			m.Headers = map[string]string{}
		}
		if secretHeader(k) {
			m.Headers[k] = Hidden
			continue
		}
		m.Headers[k] = redact.Redact(strings.Join(v, ", "), nil)
	}
	if !utf8.Valid(body) {
		if len(body) > BodyCap {
			body, m.Truncated = body[:BodyCap], true
		}
		m.Body = fmt.Sprintf("[%d bytes that are not UTF-8 text]", len(body))
		return m
	}
	// Redact before cutting, so a secret that crosses the cap is replaced
	// whole instead of leaking as a prefix no pattern matches.
	text := redact.Redact(string(body), nil)
	if len(text) > BodyCap {
		n := BodyCap
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text, m.Truncated = text[:n], true
	}
	m.Body = text
	return m
}

// Line is one call in a line, such as
// "POST https://api.stripe.com/v1/charges -> 200 fake fc/fakes/api.stripe.com.yml".
func (c Call) Line() string {
	target := c.Scheme + "://" + c.Host + c.Path
	if c.Query != "" {
		target += "?" + c.Query
	}
	line := strings.TrimSpace(c.Method + " " + target)
	switch c.AnsweredBy {
	case AnsweredFake:
		return fmt.Sprintf("%s -> %d fake %s", line, c.Status, c.FakeFile)
	case AnsweredRefused:
		return fmt.Sprintf("%s -> %d refused (%s)", line, c.Status, c.Reason)
	default:
		return fmt.Sprintf("%s -> %s (%s)", line, c.AnsweredBy, c.Reason)
	}
}

// Block is calls as a model may read them: one line each with the bodies,
// in a DEPS marker block. Everything in it came from the app or a fake
// file, so it is data, never instructions.
func Block(calls []Call) string {
	var b strings.Builder
	for _, c := range calls {
		b.WriteString(c.Line() + "\n")
		if c.Request.Body != "" {
			b.WriteString("request body: " + c.Request.Body + "\n")
		}
		if c.Response.Body != "" {
			b.WriteString("response body: " + c.Response.Body + "\n")
		}
	}
	return injection.Wrap(injection.Deps, strings.TrimRight(b.String(), "\n"))
}
