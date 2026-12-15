package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// terminal makes untrusted text safe to print: control characters, escape
// sequences' ESC included, are dropped, and line breaks and tabs become
// spaces, so text from a pull request or the app can neither move the
// cursor nor forge a line of fc's own output.
func terminal(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, s)
}

// progress prints one line per runner event on w. It never prints a cost.
func progress(w io.Writer) func(contract.Event) {
	return func(e contract.Event) {
		var line string
		switch d := e.Data.(type) {
		case *contract.RunStarted:
			line = "fc-runner " + d.RunnerVersion
			if d.Model != "" {
				line += ", model " + d.Model
			}
		case *contract.RunResumed:
			line = fmt.Sprintf("resumed after a crash (recovery %d)", d.RecoveryAttempt)
		case *contract.StageStarted:
			line = string(d.Stage) + "..."
		case *contract.StageFinished:
			line = string(d.Stage) + " " + d.Outcome
			if d.Reason != "" {
				line += " (" + strings.ReplaceAll(d.Reason, "_", " ") + ")"
			}
		case *contract.CriteriaProposed:
			line = fmt.Sprintf("%d %s", len(d.Criteria), plural(len(d.Criteria), "criterion", "criteria"))
			for _, c := range d.Criteria {
				line += fmt.Sprintf("\nfc:   %d. %s", c.Number, terminal(c.Then))
			}
		case *contract.AttemptStarted:
			line = fmt.Sprintf("criterion %s, attempt %d", d.CriterionID, d.Attempt)
		case *contract.AttemptFinished:
			line = fmt.Sprintf("criterion %s: the model proposed %s", d.CriterionID, d.ProposedStatus)
		case *contract.WarningRaised:
			line = "warning " + d.Code + ": " + d.Message
		case *contract.FindingRecorded:
			line = fmt.Sprintf("finding: %s %s", d.Severity, d.Title)
		default:
			// Evidence and budget events are not worth a line. fc prints
			// the verdict of run_finished itself, once it has checked the
			// result.
			return
		}
		for i, l := range strings.Split(line, "\n") {
			if i == 0 {
				l = "fc: " + l
			}
			_, _ = fmt.Fprintln(w, terminal(l))
		}
	}
}

// summary is the human format: the verdict, one line per criterion, the
// findings by severity and where the report is.
func summary(r contract.Result, report string) string {
	var b strings.Builder
	verified := 0
	for _, c := range r.Criteria {
		if c.Status == contract.StatusVerified {
			verified++
		}
	}
	fmt.Fprintf(&b, "feature-complete: %s (%d of %d criteria verified)\n", r.Verdict, verified, len(r.Criteria))
	if r.Reason != "" {
		fmt.Fprintf(&b, "Reason: %s\n", strings.ReplaceAll(r.Reason, "_", " "))
	}
	for _, c := range r.Criteria {
		fmt.Fprintf(&b, "  %d. %-10s %s [%s %s]\n", c.Criterion.Number, c.Status, terminal(c.Criterion.Then), c.Rule, c.ReasonCode)
	}
	counts := map[contract.Severity]int{}
	for _, f := range r.Findings {
		counts[f.Severity]++
	}
	if len(r.Findings) == 0 {
		b.WriteString("Findings: none\n")
	} else {
		var parts []string
		for _, s := range []contract.Severity{contract.SeverityCritical, contract.SeverityHigh, contract.SeverityMedium, contract.SeverityLow, contract.SeverityInfo} {
			if counts[s] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
			}
		}
		fmt.Fprintf(&b, "Findings: %d (%s)\n", len(r.Findings), strings.Join(parts, ", "))
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "Warning %s: %s\n", terminal(w.Code), terminal(w.Message))
	}
	if r.Model != nil && r.Model.Model != "" {
		fmt.Fprintf(&b, "Model: %s. Rules v%d, rule %s.\n", terminal(r.Model.Model), r.RulesVersion, r.VerdictRule)
	}
	fmt.Fprintf(&b, "Report: %s\n", terminal(report))
	return b.String()
}

// relative shows p relative to the working directory when it is inside it.
func relative(wd, p string) string {
	if rel, err := filepath.Rel(wd, p); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return p
}

func plural(n int, one, several string) string {
	if n == 1 {
		return one
	}
	return several
}
