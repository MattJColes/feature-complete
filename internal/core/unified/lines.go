// Package unified reads line locations from unified diffs.
package unified

import (
	"iter"
	"regexp"
	"strconv"
	"strings"
)

// Line uses the new path (old path for a deleted file) and the line number
// on the side where the content appears. Context belongs to the right.
type Line struct {
	Path           string
	Raw            string // Includes the hunk prefix.
	Number         int
	Added, Deleted bool
}

var header = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// Lines visits actual hunk content only. Even text that looks like a file
// header is content until the hunk's counts run out.
func Lines(diff string) iter.Seq[Line] {
	return func(yield func(Line) bool) {
		var file, previous string
		var old, next, removed, remaining int
		for raw := range strings.SplitSeq(diff, "\n") {
			if strings.HasPrefix(raw, "diff --git ") {
				file, previous = "", ""
				removed, remaining = 0, 0
				continue
			}
			if removed <= 0 && remaining <= 0 {
				switch {
				case strings.HasPrefix(raw, "--- "):
					previous = diffPath(raw[4:], "a/")
				case strings.HasPrefix(raw, "+++ "):
					file = diffPath(raw[4:], "b/")
					if raw == "+++ /dev/null" {
						file = previous
					}
				case strings.HasPrefix(raw, "@@ "):
					if m := header.FindStringSubmatch(raw); m != nil {
						old, _ = strconv.Atoi(m[1])
						next, _ = strconv.Atoi(m[3])
						removed, remaining = count(m[2]), count(m[4])
					}
				}
				continue
			}
			if raw == "" || raw[0] == '\\' {
				continue
			}
			line := Line{Path: file, Raw: raw, Number: next, Added: raw[0] == '+', Deleted: raw[0] == '-'}
			if line.Deleted {
				line.Number = old
			}
			if !line.Added {
				old++
				removed--
			}
			if !line.Deleted {
				next++
				remaining--
			}
			if file != "" && !yield(line) {
				return
			}
		}
	}
}

// count reads a hunk count, which is one when absent.
func count(s string) int {
	if s == "" {
		return 1
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func diffPath(s, prefix string) string {
	s = strings.TrimSuffix(s, "\r")
	if i := strings.IndexByte(s, '\t'); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	return strings.TrimPrefix(s, prefix)
}
