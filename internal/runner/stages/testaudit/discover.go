// Package testaudit is the test audit stage: it runs the pull request's own
// tests in the sandbox, finds the tests the change added or changed, and runs
// those against base source in the revert check. A new test that still
// passes without the change is not testing it.
package testaudit

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// testName matches test file names by each language's convention.
var testName = regexp.MustCompile(`^(?:` +
	`.+_test\.go` + // Go
	`|test_.+\.py|.+_test\.py` + // Python
	`|.+\.(?:test|spec)\.(?:js|jsx|ts|tsx|mjs|cjs|mts|cts)` + // JavaScript and TypeScript
	`|.+_(?:spec|test)\.rb` + // Ruby
	`|.+Tests?\.(?:java|kt)` + // Java and Kotlin
	`)$`)

// scriptExt is a JavaScript or TypeScript source extension, for files under
// a __tests__ directory.
var scriptExt = regexp.MustCompile(`\.(?:js|jsx|ts|tsx|mjs|cjs|mts|cts)$`)

// IsTestFile reports whether p is a test file by its language's naming
// convention.
func IsTestFile(p string) bool {
	if testName.MatchString(path.Base(p)) {
		return true
	}
	return scriptExt.MatchString(p) && slices.Contains(strings.Split(path.Dir(p), "/"), "__tests__")
}

// hunkHeader is a unified diff hunk header; a missing count means one line.
var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// AddedLines reads a unified diff and returns, per new path, the line
// numbers the change added. A deleted file has no entry. The diff is
// untrusted: a line inside a hunk is content until the hunk's counts run
// out, whatever it looks like.
func AddedLines(diff string) map[string][]int {
	out := map[string][]int{}
	var (
		file          string
		oldLeft, left int
		line          int
	)
	for raw := range strings.SplitSeq(diff, "\n") {
		if oldLeft > 0 || left > 0 {
			switch {
			case strings.HasPrefix(raw, "+"):
				if file != "" {
					out[file] = append(out[file], line)
				}
				line++
				left--
			case strings.HasPrefix(raw, "-"):
				oldLeft--
			case strings.HasPrefix(raw, `\`):
			default:
				line++
				left--
				oldLeft--
			}
			continue
		}
		switch {
		case strings.HasPrefix(raw, "+++ "):
			file = diffPath(strings.TrimPrefix(raw, "+++ "))
		case strings.HasPrefix(raw, "@@ "):
			m := hunkHeader.FindStringSubmatch(raw)
			if m == nil {
				continue
			}
			oldLeft, left = count(m[1]), count(m[3])
			line, _ = strconv.Atoi(m[2])
		}
	}
	return out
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

// diffPath reads the path from a +++ line: b/path or a quoted "b/path". A
// deleted file's /dev/null needs no case: its hunks add nothing.
func diffPath(s string) string {
	s = strings.TrimSuffix(s, "\r")
	if i := strings.IndexByte(s, '\t'); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	return strings.TrimPrefix(s, "b/")
}

// TestFile is a test file the change added or modified.
type TestFile struct {
	Path string
	// Added is true when the change added the whole file.
	Added bool
	// Lines are the line numbers the change added, from the diff.
	Lines []int
}

// ChangedTests lists the test files the change added, modified or renamed,
// in the order the change lists them, with the lines it added to each.
func ChangedTests(files []contract.ChangedFile, diff string) []TestFile {
	added := AddedLines(diff)
	var out []TestFile
	for _, f := range files {
		if f.Status == "removed" || !IsTestFile(f.Path) {
			continue
		}
		out = append(out, TestFile{Path: f.Path, Added: f.Status == "added", Lines: added[f.Path]})
	}
	return out
}
