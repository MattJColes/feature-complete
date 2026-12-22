package comment

import (
	"regexp"
	"strings"
	"unicode"
)

// zwsp is a zero-width space. Put inside a token, it stops Markdown or the
// forge reading the token, while the text looks the same.
const zwsp = "\u200b"

// pySpace is Python's str.isspace: Go's unicode.IsSpace plus the four
// information separators, \x1c to \x1f. The ports split white space the way
// lgtmaybe does.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// fields is Python's str.split() with no arguments.
func fields(s string) []string { return strings.FieldsFunc(s, pySpace) }

// anyMarker is every hidden feature-complete marker. Its \s is Python's,
// which also matches Unicode white space, as the lgtmaybe pattern does.
var anyMarker = regexp.MustCompile(`(?s)<!--[\t\n\v\f\r \x1c-\x1f\x{85}\p{Z}]*fc-.*?-->`)

// DefangFences breaks every run of three backticks with zero-width spaces,
// so text from the model cannot close a fence and inject content after it.
// A port of lgtmaybe's defang_fences.
func DefangFences(text string) string {
	return strings.ReplaceAll(text, "```", "`"+zwsp+"`"+zwsp+"`")
}

// StripMarkers removes every hidden fc marker from text. Untrusted text that
// carried one would read as a marker fc stamped, such as another run's key.
// It repeats until nothing matches, so stripping an inner marker cannot
// splice an outer one together. A port of lgtmaybe's strip_markers.
func StripMarkers(text string) string {
	for {
		stripped := anyMarker.ReplaceAllString(text, "")
		if stripped == text {
			return text
		}
		text = stripped
	}
}

// CodeSpan writes path as one inert inline code span. White space runs
// collapse to one space and backticks are dropped, so a path cannot end the
// span or the paragraph. With table, a pipe is escaped, since it ends a
// table cell even inside a code span. A port of lgtmaybe's code_span.
func CodeSpan(path string, table bool) string {
	text := strings.ReplaceAll(strings.Join(fields(path), " "), "`", "")
	// Marker readers see raw Markdown, including text inside code spans.
	text = strings.ReplaceAll(text, "<!--", "<! --")
	if table {
		text = strings.ReplaceAll(text, "|", `\|`)
	}
	return "`" + text + "`"
}

// escaped are the characters Prose escapes with a backslash: those that
// start a link, an image, HTML, code, emphasis, an entity, a heading or a
// table cell.
const escaped = "\\`*_[]<>~&|#"

// autolinks are the tokens a forge turns into links on its own. Prose puts a
// zero-width space inside each.
var autolinks = regexp.MustCompile(`(?i)://|www\.`)

// Prose makes untrusted text, from the pull request, the model or the app,
// safe to put in a comment as plain text on one line. Markers are removed,
// white space collapses, Markdown's special characters are escaped, and
// mentions, issue references and autolinks are broken with a zero-width
// space. The result is safe in a table cell too.
func Prose(text string) string {
	text = strings.Join(fields(StripMarkers(text)), " ")
	var b strings.Builder
	runes := []rune(text)
	for i, r := range runes {
		if strings.ContainsRune(escaped, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
		switch {
		case r == '@':
			b.WriteString(zwsp)
		case r == '#' && i+1 < len(runes) && unicode.IsDigit(runes[i+1]):
			b.WriteString(zwsp)
		}
	}
	return autolinks.ReplaceAllStringFunc(b.String(), func(m string) string {
		if m == "://" {
			return ":" + zwsp + "//"
		}
		return m[:3] + zwsp + m[3:] // www.
	})
}

// RunMarker is the hidden marker that names a run, so a later run updates
// the same comment. The run key is cleaned so it can neither close the
// comment early nor span lines.
func RunMarker(runKey string) string {
	key := strings.ReplaceAll(strings.Join(fields(runKey), " "), ">", "")
	for strings.Contains(key, "--") {
		key = strings.ReplaceAll(key, "--", "-")
	}
	return "<!-- fc-run:" + key + " -->"
}
