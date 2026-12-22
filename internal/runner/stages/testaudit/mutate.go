package testaudit

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// MutantStatus is what running a mutant against the selected tests showed.
type MutantStatus string

// The statuses. A timed-out mutant counts as killed; a mutant that does
// not compile counts for nothing.
const (
	MutantNotRun    MutantStatus = ""
	MutantKilled    MutantStatus = "killed"
	MutantSurvived  MutantStatus = "survived"
	MutantTimedOut  MutantStatus = "timed_out"
	MutantNotViable MutantStatus = "not_viable"
)

// Mutant is one mutation a tool made.
type Mutant struct {
	// ID is the tool's own name for the mutant, used to run it alone.
	ID string `json:"id"`
	// Tool made the mutant and runs it: gremlins or mutmut.
	Tool string `json:"tool"`
	// Path is the file, as the tool names it until OnChangedLines maps it
	// to the repository path.
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column,omitempty"`
	Operator string `json:"operator"`
	// Original and Mutated are the line before and after, once it ran.
	Original string       `json:"original,omitempty"`
	Mutated  string       `json:"mutated,omitempty"`
	Status   MutantStatus `json:"status,omitempty"`
}

// language is the language of a source file, by its extension. Extensions
// of code the check has no tool for are listed too, so the result can name
// them as skipped; anything else, such as Markdown, is not code and is "".
func language(file string) string {
	switch path.Ext(file) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".rb":
		return "ruby"
	case ".java":
		return "java"
	case ".kt":
		return "kotlin"
	case ".rs":
		return "rust"
	case ".php":
		return "php"
	case ".cs":
		return "csharp"
	case ".swift":
		return "swift"
	case ".scala":
		return "scala"
	case ".c":
		return "c"
	case ".cc", ".cpp":
		return "cpp"
	default:
		return ""
	}
}

// mutated are the languages the check has an adapter for.
func mutated(lang string) bool {
	return toolFor(lang) != ""
}

// Targets are the lines the mutation check may mutate.
type Targets struct {
	// Lines are the added and changed lines of each non-test source file
	// in a language the check supports, by repository path.
	Lines map[string][]int
	// Languages are the supported languages with changed lines, sorted.
	Languages []string
	// Skipped are the other languages the change touched, sorted.
	Skipped []string
}

// MutationTargets reads the change for the lines to mutate: those the diff
// adds, in source files that are not tests.
func MutationTargets(files []contract.ChangedFile, diff string) Targets {
	added := AddedLines(diff)
	t := Targets{Lines: map[string][]int{}}
	for _, f := range files {
		lang := language(f.Path)
		if f.Status == "removed" || lang == "" || IsTestFile(f.Path) || len(added[f.Path]) == 0 {
			continue
		}
		if !mutated(lang) {
			if !slices.Contains(t.Skipped, lang) {
				t.Skipped = append(t.Skipped, lang)
			}
			continue
		}
		t.Lines[f.Path] = added[f.Path]
		if !slices.Contains(t.Languages, lang) {
			t.Languages = append(t.Languages, lang)
		}
	}
	slices.Sort(t.Languages)
	slices.Sort(t.Skipped)
	return t
}

// OnChangedLines is the rule every adapter's mutants pass through: it maps
// each mutant's file to the one changed file it can be, drops any mutant
// not on a changed line, and orders the rest by path, line, column and
// operator so a re-run picks the same ones. A tool names files from where
// it ran, which may be a folder of the repository, so a file maps to the
// changed path that is it or ends in it; a name two changed paths share is
// dropped.
func OnChangedLines(mutants []Mutant, lines map[string][]int) []Mutant {
	var kept []Mutant
	for _, m := range mutants {
		repoPath, ok := repoPathOf(m.Path, lines)
		if !ok || !slices.Contains(lines[repoPath], m.Line) {
			continue
		}
		m.Path = repoPath
		kept = append(kept, m)
	}
	slices.SortFunc(kept, func(a, b Mutant) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Column, b.Column), cmp.Compare(a.Operator, b.Operator), cmp.Compare(a.ID, b.ID))
	})
	return kept
}

func repoPathOf(name string, lines map[string][]int) (string, bool) {
	var found []string
	for p := range lines {
		if p == name || strings.HasSuffix(p, "/"+name) {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// gremlinsReport is the part of gremlins' JSON output the check reads.
type gremlinsReport struct {
	Files []struct {
		FileName  string `json:"file_name"`
		Mutations []struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Status   string `json:"status"`
			Line     int    `json:"line"`
			Column   int    `json:"column"`
			Original string `json:"original"`
			Mutated  string `json:"mutated"`
		} `json:"mutations"`
	} `json:"files"`
}

// ParseGremlins reads gremlins' JSON output, from a dry run's list or a
// run of one mutant. The output comes from the sandbox, so a file name
// that climbs out of the tree is refused.
func ParseGremlins(raw []byte) ([]Mutant, error) {
	var r gremlinsReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("read the gremlins report: %w", err)
	}
	var out []Mutant
	for _, f := range r.Files {
		name := path.Clean(f.FileName)
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return nil, fmt.Errorf("read the gremlins report: file %q is outside the tree", f.FileName)
		}
		for _, m := range f.Mutations {
			if m.ID == "" || m.Line < 1 {
				return nil, errors.New("read the gremlins report: a mutant has no ID or line")
			}
			out = append(out, Mutant{
				ID: m.ID, Tool: "gremlins", Path: name, Line: m.Line, Column: m.Column, Operator: m.Type,
				Original: m.Original, Mutated: m.Mutated, Status: gremlinsStatus(m.Status),
			})
		}
	}
	return out, nil
}

// gremlinsStatus maps gremlins' status. A mutant no selected test covers
// is not killed by them, so it survives.
func gremlinsStatus(s string) MutantStatus {
	switch s {
	case "KILLED":
		return MutantKilled
	case "LIVED", "NOT COVERED":
		return MutantSurvived
	case "TIMED OUT":
		return MutantTimedOut
	case "NOT VIABLE":
		return MutantNotViable
	default:
		return MutantNotRun
	}
}

// SurvivorFinding is the finding for a mutant the selected tests did not
// kill. It cites the mutation test result item; without one it is not
// confirmed.
func SurvivorFinding(m Mutant, criteria []string, item contract.EvidenceItem) contract.Finding {
	ran := "the tests mapped to the criteria"
	if len(criteria) > 0 {
		ran = "the tests for " + strings.Join(criteria, ", ")
	}
	switch m.Tool {
	case "gremlins":
		// gremlins cannot run named tests, so Go runs the package's tests.
		ran = "the tests of the mutated package"
		if len(criteria) > 0 {
			ran += ", which include the tests for " + strings.Join(criteria, ", ")
		}
	case "stryker":
		// Stryker selects test files, not single tests.
		ran = "the test files that hold the tests mapped to the criteria"
		if len(criteria) > 0 {
			ran = "the test files that hold the tests for " + strings.Join(criteria, ", ")
		}
	}
	// One line, no fence: the post job defangs fences in every string.
	change := fmt.Sprintf("changed line %d", m.Line)
	if m.Original != "" || m.Mutated != "" {
		change = fmt.Sprintf("changed line %d from `%s` to `%s`", m.Line, codeText(m.Original), codeText(m.Mutated))
	}
	body := fmt.Sprintf("The mutation check %s, and %s still passed, so they do not notice this line changing. ", change, ran)
	if m.Original == "" && m.Mutated == "" && m.Operator != "" {
		body += fmt.Sprintf("The mutation was %s. ", operatorWords(m.Operator))
	}
	body += "Tests outside the selection may still kill it. Some mutants cannot change behaviour at all; " +
		"if this is one, dismiss the finding."
	// mutmut names no operator; gremlins does.
	title := fmt.Sprintf("A mutant on line %d survives the tests", m.Line)
	if op := operatorWords(m.Operator); op != "" {
		article := "A"
		if strings.ContainsRune("aeiou", rune(op[0])) {
			article = "An"
		}
		title = fmt.Sprintf("%s %s mutant on line %d survives the tests", article, op, m.Line)
	}
	return cite(contract.Finding{
		Path:     m.Path,
		Line:     m.Line,
		Severity: contract.SeverityMedium,
		Title:    title,
		Body:     body,
		Category: "tests",
		Source:   string(contract.StageTestAudit),
		Rule:     "mutant-survived",
	}, item)
}

// codeText is a source line as one inline code span's text: spaces
// collapsed and backticks dropped, so the line cannot end the span.
func codeText(line string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(line), " "), "`", "")
}

// operatorWords turns gremlins' CONDITIONALS_BOUNDARY and Stryker's
// EqualityOperator into lower-case words.
func operatorWords(op string) string {
	var b strings.Builder
	for i, r := range op {
		switch {
		case r == '_':
			b.WriteRune(' ')
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(rune(op[i-1])):
			b.WriteRune(' ')
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// Summarise counts the mutants that ran for the result. A timed-out
// mutant is killed; one that did not compile is not counted. notRun is
// how many the budget left out.
func Summarise(ran []Mutant, notRun int, skipped []string) contract.Mutation {
	var mutants, killed, survived, timedOut int
	for _, m := range ran {
		switch m.Status {
		case MutantKilled:
			mutants++
			killed++
		case MutantTimedOut:
			mutants++
			killed++
			timedOut++
		case MutantSurvived:
			mutants++
			survived++
		case MutantNotRun:
			notRun++
		case MutantNotViable:
		}
	}
	return contract.Mutation{
		Ran: true, Mutants: &mutants, Killed: &killed, Survived: &survived, TimedOut: &timedOut, NotRun: &notRun,
		SkippedLanguages: skipped,
	}
}
