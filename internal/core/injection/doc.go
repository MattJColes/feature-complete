// Package injection wraps untrusted text in marker families before it reaches
// a model, and neutralises forged markers so the text cannot close its block
// early and pose as instructions.
//
// It is a port of lgtmaybe's src/lgtmaybe/engine/injection.py at commit
// 700e63c, with feature-complete's own families in place of lgtmaybe's. The
// parity test runs every case in testdata/lgtmaybe/injection/cases.json,
// generated from lgtmaybe's own code by scripts/gen_injection_fixtures.py, and
// requires byte-identical output.
//
// Wrapping lowers the odds that injected text steers the model. It does not
// make that impossible, so nothing that matters rests on it: the verdict rules
// decide the result, and they can only move it away from verified.
package injection
