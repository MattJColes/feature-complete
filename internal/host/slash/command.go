package slash

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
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

var criterionLine = regexp.MustCompile(`^([1-9][0-9]*)\. \[(ui|api|cli)\] Given ([^|]+) \| When ([^|]+) \| Then ([^|]+)$`)

// ValidCriteria checks syntax only. A prior verified run is needed to
// detect omissions or decide which criteria changed.
func ValidCriteria(body string) bool {
	_, ok := parseCriteria(body)
	return ok
}

type criterionText struct {
	surface           contract.Surface
	given, when, then string
}

func parseCriteria(body string) ([]criterionText, bool) {
	if !utf8.ValidString(body) || ParseCommand(body) != Criteria {
		return nil, false
	}
	_, list, _ := strings.Cut(strings.TrimSpace(body), "\n")
	var rows []criterionText
	for i, line := range strings.Split(list, "\n") {
		line = strings.TrimSuffix(line, "\r")
		match := criterionLine.FindStringSubmatch(line)
		if match == nil || match[1] != strconv.Itoa(i+1) || strings.IndexFunc(line, unicode.IsControl) >= 0 {
			return nil, false
		}
		for j := 3; j < len(match); j++ {
			match[j] = strings.TrimSpace(match[j])
			if match[j] == "" {
				return nil, false
			}
		}
		rows = append(rows, criterionText{contract.Surface(match[2]), match[3], match[4], match[5]})
	}
	return rows, true
}

// CompareCriteria selects edited and appended numbers against a trusted prior
// list. The result is untrusted intent and needs fresh outcome checks before use.
func CompareCriteria(body string, prior []contract.Criterion) ([]contract.Criterion, []int, bool) {
	rows, ok := parseCriteria(body)
	if !ok || len(prior) == 0 || len(rows) < len(prior) {
		return nil, nil, false
	}
	original := make(map[criterionText]bool, len(prior))
	for i, c := range prior {
		if c.Number != i+1 || c.ID != "ac-"+strconv.Itoa(i+1) {
			return nil, nil, false
		}
		original[criterionText{c.Surface, c.Given, c.When, c.Then}] = true
	}
	result := make([]contract.Criterion, len(rows))
	var changed []int
	for i, row := range rows {
		c := contract.Criterion{
			ID: "ac-" + strconv.Itoa(i+1), Number: i + 1, Surface: row.surface,
			Given: row.given, When: row.when, Then: row.then,
			Risk: "medium", Source: "assumed", EditedByAuthor: new(true),
		}
		if i < len(prior) {
			old := prior[i]
			if row == (criterionText{old.Surface, old.Given, old.When, old.Then}) {
				result[i] = old
				continue
			}
			// Only carry context forward. A changed claim cannot inherit proof.
			c.Risk, c.Route, c.Role = old.Risk, old.Route, old.Role
			c.Source, c.Quote = old.Source, old.Quote
		}
		if original[row] {
			return nil, nil, false // an earlier criterion moved to another number
		}
		result[i] = c
		changed = append(changed, c.Number)
	}
	return result, changed, true
}
