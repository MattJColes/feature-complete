// Package deps holds what both sides know about the app's outside calls:
// the fake file format and how a call is matched against it, and the shape
// of one call in the gateway's log. The gateway itself, which answers the
// calls inside the run network, is internal/runner/gateway (ADR 0014).
package deps
