// Package redact removes secrets from text before it leaves the machine: in a
// model call, an evidence file or a posted report.
//
// It is a port of lgtmaybe's src/lgtmaybe/engine/redact.py at commit 700e63c.
// The parity test runs every case in testdata/lgtmaybe/redact/cases.json.gz,
// generated from lgtmaybe by scripts/gen_redact_fixtures.py, and requires
// byte-identical output.
//
// Go's regexp package (RE2) has no lookaround, atomic groups or
// backreferences, and its \s and (?i) cover less than Python's. The port
// keeps Python's behaviour exactly:
//
//   - Python's \s and case-insensitive letters are spelt out as classes
//     (pyWS, ci and ciLetters), never left to Go's narrower \s and (?i).
//   - The JWT and JWE lookbehind becomes a consumed "start or non-token
//     character" prefix, and only the token is replaced.
//   - The quoted-password backreference becomes one branch per quote type.
//   - The unquoted connection-string password, with its lookahead guard, is a
//     scanner that tries the separators in Python's backtracking order.
//   - The PEM block, written with atomic groups and a lookahead in Python, is
//     a memoised scanner that follows the regex's choice order, so hostile
//     input stays linear.
//
// Redaction is best-effort pattern matching. It complements keeping secrets
// out of the app and the repo; it does not replace it.
package redact
