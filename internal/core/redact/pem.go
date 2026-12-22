package redact

import (
	"math"
	"regexp"
	"strings"
)

const (
	pemBegin = "-----BEGIN "
	pemEnd   = "-----END "
	pemTail  = "PRIVATE KEY-----"
)

// maxPEMScan is the longest text the scanner can index: it keeps positions
// as int32.
const maxPEMScan = math.MaxInt32 - 1

// redactPEM replaces each private-key block with one placeholder per line, so
// the text keeps its line count.
func redactPEM(text string) string {
	return redactPEMWithin(text, maxPEMScan)
}

// redactPEMWithin is redactPEM with the scan limit as a parameter, so a test
// can reach it. Text with a BEGIN marker that is too long to scan fails
// closed: all of it becomes one placeholder.
func redactPEMWithin(text string, limit int) string {
	if !strings.Contains(text, pemBegin) {
		return text
	}
	s, ok := newPEMScanner(text, limit)
	if !ok {
		return Placeholder
	}
	var b strings.Builder
	last, pos := 0, 0
	for {
		i := strings.Index(text[pos:], pemBegin)
		if i < 0 {
			break
		}
		start := pos + i
		end := -1
		if p := s.marker(start + len(pemBegin)); p >= 0 {
			end = s.body(p)
		}
		if end < 0 {
			pos = start + 1
			continue
		}
		b.WriteString(text[last:start])
		lines := strings.Count(text[start:end], "\n") + 1
		b.WriteString(strings.Repeat(Placeholder+"\n", lines-1) + Placeholder)
		last, pos = end, end
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

type pemScanner struct {
	text string
	// blankEnd[i] and base64End[i] are where a run of spaces and tabs, or of
	// [A-Za-z0-9+/=], starting at i ends. Precomputed so no run is rescanned.
	blankEnd  []int32
	base64End []int32
}

// newPEMScanner indexes text, or reports false when it is longer than limit
// or than an int32 position can hold.
func newPEMScanner(text string, limit int) (*pemScanner, bool) {
	n := len(text)
	if n > limit || n >= math.MaxInt32 {
		return nil, false
	}
	s := &pemScanner{
		text:      text,
		blankEnd:  make([]int32, n),
		base64End: make([]int32, n),
	}
	// Walk backwards, carrying where the runs from i+1 end. Past the last
	// byte, every run ends at the end of the text.
	blankNext, base64Next := int32(n), int32(n)
	for i := n - 1; i >= 0; i-- {
		c := text[i]
		s.blankEnd[i], s.base64End[i] = int32(i), int32(i)
		if c == ' ' || c == '\t' {
			s.blankEnd[i] = blankNext
		}
		if isBase64(c) {
			s.base64End[i] = base64Next
		}
		blankNext, base64Next = s.blankEnd[i], s.base64End[i]
	}
	return s, true
}

// blank is where the run of spaces and tabs starting at i ends. At the end
// of the text that is the end itself.
func (s *pemScanner) blank(i int) int {
	if i >= len(s.blankEnd) {
		return len(s.text)
	}
	return int(s.blankEnd[i])
}

// base64 is where the run of [A-Za-z0-9+/=] starting at i ends.
func (s *pemScanner) base64(i int) int {
	if i >= len(s.base64End) {
		return len(s.text)
	}
	return int(s.base64End[i])
}

func isBase64(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
		c == '+' || c == '/' || c == '='
}

// marker matches KIND then "PRIVATE KEY-----" at i, returning its end or -1.
func (s *pemScanner) marker(i int) int {
	rest := s.text[i:]
	for _, k := range [...]string{"RSA ", "EC ", "OPENSSH ", "DSA ", "PGP ", "ENCRYPTED "} {
		if strings.HasPrefix(rest, k+pemTail) {
			return i + len(k) + len(pemTail)
		}
	}
	if strings.HasPrefix(rest, pemTail) {
		return i + len(pemTail)
	}
	return -1
}

// endMarker matches the END line at i, returning its end or -1.
func (s *pemScanner) endMarker(i int) int {
	if !strings.HasPrefix(s.text[i:], pemEnd) {
		return -1
	}
	return s.marker(i + len(pemEnd))
}

// sep returns where SEP ends at i, or -1. Its two branches need a line break
// and a base64 character after the blanks, so at most one can match.
func (s *pemScanner) sep(i int) int {
	a := s.blank(i)
	rest := s.text[a:]
	switch {
	case strings.HasPrefix(rest, "\r\n"):
		return a + 2
	case strings.HasPrefix(rest, "\n"), strings.HasPrefix(rest, "\r"):
		return a + 1
	case strings.HasPrefix(rest, `\r\n`):
		return a + 4
	case strings.HasPrefix(rest, `\n`):
		return a + 2
	case a > i && s.base64(a)-a >= 16 &&
		(strings.HasSuffix(s.text[:i], "-----") || i >= 16 && s.base64(i-16) >= i):
		return a
	}
	return -1
}

// indents lists where INDENT can end at i, in the order a backtracking engine
// tries them: with a diff marker first, then without.
func (s *pemScanner) indents(i int) []int {
	a := s.blank(i)
	if a < len(s.text) && (s.text[a] == '+' || s.text[a] == '-') {
		return []int{s.blank(a + 1), a}
	}
	return []int{a}
}

// finish tries (?:SEP)?INDENT END at i: with the separator first.
func (s *pemScanner) finish(i int) int {
	starts := []int{i}
	if q := s.sep(i); q >= 0 {
		starts = []int{q, i}
	}
	for _, q := range starts {
		for _, r := range s.indents(q) {
			if e := s.endMarker(r); e >= 0 {
				return e
			}
		}
	}
	return -1
}

var pemLine = regexp.MustCompile(`^(?:Proc-Type:[ \t]*[0-9],[ \t]*[A-Z-]+|DEK-Info:[ \t]*[A-Za-z0-9-]+(?:[ \t]*,[ \t]*[0-9A-Fa-f]+)?|=?[A-Za-z0-9+/]*={0,2})`)

// Each line is atomic. Only the closing marker needs both interpretations
// of a leading minus (diff prefix or part of the marker).
func (s *pemScanner) body(i int) int {
	for {
		if end := s.finish(i); end >= 0 {
			return end
		}
		q := s.sep(i)
		if q < 0 {
			return -1
		}
		start := s.indents(q)[0]
		i = start + pemLine.FindStringIndex(s.text[start:])[1]
	}
}
