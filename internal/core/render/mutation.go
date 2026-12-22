package render

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// mutationSentences says what the mutation check found, a sentence each.
// reason formats a skipped reason, a stop reason and the skipped languages
// as each renderer escapes them. A result without a mutation check, from
// before contract 4.3, says nothing.
func mutationSentences(m *contract.Mutation, reason func(string) string) []string {
	if m == nil {
		return nil
	}
	if !m.Ran {
		return []string{"The mutation check did not run: " + reason(cmp.Or(m.SkippedReason, "no reason given")) + "."}
	}
	n := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	mutants, killed, survived, timedOut, notRun := n(m.Mutants), n(m.Killed), n(m.Survived), n(m.TimedOut), n(m.NotRun)
	var out []string
	if mutants == 0 {
		out = append(out, "Mutation check on the changed lines: no mutants ran.")
	} else {
		score := fmt.Sprintf("Mutation check on the changed lines: mutants %d/%d killed", killed, mutants)
		if timedOut > 0 {
			score += fmt.Sprintf(" (%d by timing out)", timedOut)
		}
		if survived > 0 {
			score += fmt.Sprintf(", %d survived", survived)
		}
		out = append(out, score+".")
	}
	switch {
	case m.Partial:
		out = append(out, fmt.Sprintf("The check stopped early (%s), and %d %s did not run.",
			reason(cmp.Or(m.StopReason, "no reason given")), notRun, plural(notRun, "mutant", "mutants")))
	case notRun > 0:
		out = append(out, fmt.Sprintf("%d %s did not run.", notRun, plural(notRun, "mutant", "mutants")))
	}
	if len(m.SkippedLanguages) > 0 {
		names := make([]string, len(m.SkippedLanguages))
		for i, l := range m.SkippedLanguages {
			names[i] = reason(l)
		}
		out = append(out, "Not checked: "+strings.Join(names, ", ")+".")
	}
	return out
}
