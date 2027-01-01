// Package featuremap reads a repository's Feature Map: the Markdown index
// of features, with recipes for driving each, that the agent works from.
package featuremap

import (
	"regexp"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

var (
	codeSpan     = regexp.MustCompile("`([^`]+)`")
	subFeatureID = regexp.MustCompile("^\\s*[-*]\\s+`([a-z0-9][a-z0-9-]*)`")
	methodPrefix = regexp.MustCompile(`^(GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS)\s+`)
)

// section is one H2 of the map.
type section struct {
	title string
	text  string
	// feature is true for a feature entry: an H2 with a Sub-features H3.
	feature     bool
	routes      [][]string
	subFeatures []string
}

// parse splits the map into the text before its first H2 and its H2
// sections. A heading inside a fenced code block is not a heading.
func parse(md string) (string, []section) {
	var preamble strings.Builder
	var sections []section
	var cur *section
	var body strings.Builder
	var h3 string
	fenced := false
	flush := func() {
		if cur != nil {
			cur.text = body.String()
			sections = append(sections, *cur)
		}
		body.Reset()
	}
	for line := range strings.Lines(md) {
		trimmed := strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "```") {
			fenced = !fenced
		}
		switch {
		case !fenced && strings.HasPrefix(trimmed, "## "):
			flush()
			cur = &section{title: strings.TrimSpace(trimmed[3:])}
			h3 = ""
			// The heading itself is not part of the body: writers add
			// it back when they render the section.
			continue
		case !fenced && strings.HasPrefix(trimmed, "### ") && cur != nil:
			h3 = strings.TrimSpace(trimmed[4:])
			if h3 == "Sub-features" {
				cur.feature = true
			}
		case !fenced && cur != nil && h3 == "Sub-features":
			if m := subFeatureID.FindStringSubmatch(trimmed); m != nil {
				cur.subFeatures = append(cur.subFeatures, m[1])
			}
		case !fenced && cur != nil && strings.HasPrefix(h3, "How to Get to It"):
			for _, m := range codeSpan.FindAllStringSubmatch(trimmed, -1) {
				if r := route(m[1]); r != nil {
					cur.routes = append(cur.routes, r)
				}
			}
		}
		if cur == nil {
			preamble.WriteString(line)
		} else {
			body.WriteString(line)
		}
	}
	flush()
	return preamble.String(), sections
}

// route turns a path, with an optional method before it and a query after,
// into its segments. Anything that is not a path is nil.
func route(s string) []string {
	s = methodPrefix.ReplaceAllString(strings.TrimSpace(s), "")
	if !strings.HasPrefix(s, "/") || strings.ContainsAny(s, " \t") {
		return nil
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "/")
}

// matches reports whether path fits pattern, where a :name or {name}
// segment of the pattern matches any one segment.
func matches(pattern, path []string) bool {
	if len(pattern) != len(path) {
		return false
	}
	for i, p := range pattern {
		param := strings.HasPrefix(p, ":") || (strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}"))
		if path[i] == "" || (!param && p != path[i]) {
			return false
		}
	}
	return true
}

// mentions reports whether text names id as a whole word.
func mentions(text, id string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], id)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(id)
		if (start == 0 || !idChar(text[start-1])) && (end == len(text) || !idChar(text[end])) {
			return true
		}
		i = start + 1
	}
}

func idChar(b byte) bool {
	return b == '-' || ('a' <= b && b <= 'z') || ('0' <= b && b <= '9')
}

// Selection is the part of a map one criterion's agent is given.
type Selection struct {
	// Text is the map's opening, its general sections and the matching
	// feature entries, in the map's order.
	Text string
	// Entries are the titles of the matching feature entries.
	Entries []string
}

// ForCriterion picks the feature entries for c: those whose routes match
// its route, and those whose sub-feature IDs it names. The general
// sections always come along. With no match, the agent still gets the
// titles of the map's features.
func ForCriterion(md string, c contract.Criterion) Selection {
	if strings.TrimSpace(md) == "" {
		return Selection{}
	}
	preamble, sections := parse(md)
	want := route(c.Route)
	text := strings.Join([]string{c.Given, c.When, c.Then, c.Quote}, "\n")
	var b strings.Builder
	b.WriteString(preamble)
	var sel Selection
	var others []string
	for _, s := range sections {
		if !s.feature {
			b.WriteString("## " + s.title + "\n" + s.text)
			continue
		}
		hit := false
		for _, r := range s.routes {
			hit = hit || (want != nil && matches(r, want))
		}
		for _, id := range s.subFeatures {
			hit = hit || mentions(text, id)
		}
		if !hit {
			others = append(others, s.title)
			continue
		}
		b.WriteString("## " + s.title + "\n" + s.text)
		sel.Entries = append(sel.Entries, s.title)
	}
	if len(sel.Entries) == 0 && len(others) > 0 {
		b.WriteString("\n## Other Features\n\nNo entry matched this criterion. The map also covers: " +
			strings.Join(others, ", ") + ".\n")
	}
	sel.Text = b.String()
	return sel
}
