package redact

import (
	"math"
	"strings"
)

// PEM private-key blocks. lgtmaybe matches them with one regex that leans on
// atomic groups and a lookahead:
//
//	KIND   = (?:RSA |EC |OPENSSH |DSA |PGP |ENCRYPTED )?
//	SEP    = (?:(?>[ \t]*)(?:\r?\n|(?:\\r)?\\n)|(?>[ \t]+)(?=[A-Za-z0-9+/=]{16}))
//	INDENT = (?>[ \t]*)(?:[+-](?>[ \t]*))?
//	LINE   = INDENT(?:(?>[A-Za-z0-9+/=]+)|(?:Proc-Type|DEK-Info):[^\n\\]*)?
//	-----BEGIN KIND PRIVATE KEY-----(?:SEP LINE)*?(?:SEP)?INDENT-----END KIND PRIVATE KEY-----
//
// RE2 has neither, so pemScanner walks the same choices in the same order a
// backtracking engine does and takes the first that succeeds. What follows a
// given position is always the same tail of the pattern, so its outcome is
// memoised per position and hostile input stays linear.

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
	memo      map[int]int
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
		memo:      map[int]int{},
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
	case strings.HasPrefix(rest, "\n"):
		return a + 1
	case strings.HasPrefix(rest, `\r\n`):
		return a + 4
	case strings.HasPrefix(rest, `\n`):
		return a + 2
	case a > i && s.base64(a)-a >= 16:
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

// body matches (?:SEP LINE)*?(?:SEP)?INDENT END from i. The lazy loop tries to
// finish before it takes another line.
func (s *pemScanner) body(i int) int {
	if e, ok := s.memo[i]; ok {
		return e
	}
	e := s.finish(i)
	if e < 0 {
		e = s.line(i)
	}
	s.memo[i] = e
	return e
}

// line takes one SEP LINE at i, trying every way LINE can end, then the rest
// of the body after it.
func (s *pemScanner) line(i int) int {
	q := s.sep(i)
	if q < 0 {
		return -1
	}
	for _, r := range s.indents(q) {
		if b := s.base64(r); b > r {
			if e := s.body(b); e >= 0 {
				return e
			}
		}
		if e := s.header(r); e >= 0 {
			return e
		}
		if e := s.body(r); e >= 0 {
			return e
		}
	}
	return -1
}

// header tries a Proc-Type or DEK-Info line at i. Its value, [^\n\\]*, is
// greedy, so the longest value is tried first.
func (s *pemScanner) header(i int) int {
	rest := s.text[i:]
	var h int
	switch {
	case strings.HasPrefix(rest, "Proc-Type:"):
		h = i + len("Proc-Type:")
	case strings.HasPrefix(rest, "DEK-Info:"):
		h = i + len("DEK-Info:")
	default:
		return -1
	}
	stop := len(s.text)
	if k := strings.IndexAny(s.text[h:], "\n\\"); k >= 0 {
		stop = h + k
	}
	for j := stop; j >= h; j-- {
		if j < len(s.text) && s.text[j]&0xC0 == 0x80 {
			continue // inside a multi-byte character
		}
		if e := s.body(j); e >= 0 {
			return e
		}
	}
	return -1
}
