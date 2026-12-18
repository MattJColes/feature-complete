// Package origin enforces the same sandbox origin rules during a run and its re-check.
package origin

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
)

// BlockedError is returned when a tool is asked to reach an origin that is
// not the sandbox app's.
type BlockedError struct {
	// URL is the first request refused.
	URL string
	// Also lists any others refused during the same action.
	Also []string
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("blocked_origin: %s is not the app's origin", e.URL)
}

// Reason is the tool result status for a blocked request.
func (e *BlockedError) Reason() string { return "blocked_origin" }

// Lock is the set of origins the browser and HTTP tools may reach:
// app.base_url and app.extra_origins, nothing else.
type Lock struct {
	origins []string
	hosts   []string
}

// NewLock builds the lock from the manifest's base URL and extra origins.
// Each must be an http or https origin with no path, query or user info.
func NewLock(baseURL string, extraOrigins []string) (*Lock, error) {
	l := &Lock{}
	for i, raw := range append([]string{baseURL}, extraOrigins...) {
		field := "app.base_url"
		if i > 0 {
			field = fmt.Sprintf("app.extra_origins[%d]", i-1)
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", field, raw, err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return nil, fmt.Errorf("%s %q: want an http:// or https:// origin", field, raw)
		}
		if u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("%s %q: want a bare origin such as http://app:3000", field, raw)
		}
		origin, host, ok := originOf(u)
		if !ok {
			return nil, fmt.Errorf("%s %q: not a valid origin", field, raw)
		}
		if !slices.Contains(l.origins, origin) {
			l.origins = append(l.origins, origin)
		}
		if !slices.Contains(l.hosts, host) {
			l.hosts = append(l.hosts, host)
		}
	}
	slices.Sort(l.hosts)
	return l, nil
}

// Allows reports whether rawURL is on an allowed origin. ws and wss count
// as the http and https origins they share a host and port with. Any other
// scheme, a relative URL or one that does not parse is refused.
func (l *Lock) Allows(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
	case "ws":
		u.Scheme = "http"
	case "wss":
		u.Scheme = "https"
	default:
		return false
	}
	origin, _, ok := originOf(u)
	return ok && slices.Contains(l.origins, origin)
}

// Check returns a *BlockedError when rawURL is not allowed.
func (l *Lock) Check(rawURL string) error {
	if l.Allows(rawURL) {
		return nil
	}
	return &BlockedError{URL: rawURL}
}

// Hosts returns the allowed host names, lower case and sorted, for the
// browser's HSTS bypass list.
func (l *Lock) Hosts() []string { return slices.Clone(l.hosts) }

// Origins returns the allowed origins in scheme://host:port form.
func (l *Lock) Origins() []string { return slices.Clone(l.origins) }

// originOf returns scheme://host:port with the host lower case, any trailing
// dot removed and the default port filled in.
func originOf(u *url.URL) (origin, host string, ok bool) {
	host = strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || strings.ContainsAny(host, "%@") {
		return "", "", false
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + net.JoinHostPort(host, port), host, true
}
