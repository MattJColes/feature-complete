package slash

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Command names the supported pull request commands.
type Command uint8

// Ignore unrecognised comments. Only Verify requests a writer-approved run.
const (
	Ignore Command = iota
	Verify
	Criteria
)

// ParseCommand requires a standalone command. Only criteria accepts a list.
func ParseCommand(body string) Command {
	fields := strings.Fields(strings.ToLower(body))
	if len(fields) == 2 && fields[0] == "/fc" && fields[1] == "verify" {
		return Verify
	}
	header, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	if strings.EqualFold(strings.TrimSpace(header), "/fc criteria") {
		return Criteria
	}
	return Ignore
}

var criterionLine = regexp.MustCompile(`^([1-9][0-9]*)\. \[(?:ui|api|cli)\] Given ([^|]+) \| When ([^|]+) \| Then ([^|]+)$`)

// ValidCriteria checks syntax only. A prior verified run is needed to
// detect omissions or decide which criteria changed.
func ValidCriteria(body string) bool {
	_, list, _ := strings.Cut(strings.TrimSpace(body), "\n")
	if list == "" {
		return false
	}
	for i, line := range strings.Split(list, "\n") {
		line = strings.TrimSuffix(line, "\r")
		match := criterionLine.FindStringSubmatch(line)
		if match == nil || match[1] != strconv.Itoa(i+1) || strings.IndexFunc(line, unicode.IsControl) >= 0 {
			return false
		}
		for _, clause := range match[2:] {
			if strings.TrimSpace(clause) == "" {
				return false
			}
		}
	}
	return true
}
