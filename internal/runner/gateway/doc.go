// Package gateway is fc-gateway: the forward proxy inside the run network
// that every outside HTTP and HTTPS call the app makes goes to (ADR 0014).
// It answers a call from the head's fake files, or refuses it at once with
// a 502. It has no upstream and never dials out.
//
// HTTPS calls arrive as CONNECT. The gateway terminates TLS with a leaf
// certificate for the requested host, signed by a CA it makes in its own
// memory at start. Only the CA certificate is written out, for the app's
// services to trust; the private key never leaves the process.
//
// The runner drives it over a control path under a random token: it loads
// the fake files, marks the start of each criterion attempt and reads the
// call log. The app shares the run network, so the token is the only guard,
// and it is compared in constant time.
package gateway
