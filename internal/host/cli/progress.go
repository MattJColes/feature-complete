package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// terminal makes untrusted text safe to print: control characters, escape
// sequences' ESC included, are dropped, and line breaks and tabs become
// spaces, so text from a pull request or the app can neither move the
// cursor nor forge a line of fcx's own output.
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
				line += fmt.Sprintf("\nfcx:   %d. %s", c.Number, terminal(c.Then))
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
			// Evidence and budget events are not worth a line. fcx prints
			// the verdict of run_finished itself, once it has checked the
			// result.
			return
		}
		for i, l := range strings.Split(line, "\n") {
			if i == 0 {
				l = "fcx: " + l
			}
			_, _ = fmt.Fprintln(w, terminal(l))
		}
	}
}

// colour reports whether the human format is coloured: only on a terminal,
// and never with --no-color or a non-empty NO_COLOR (no-color.org).
func colour(noColour bool, noColorEnv string, w io.Writer) bool {
	return !noColour && noColorEnv == "" && isTerminal(w)
}

// isTerminal reports whether w is a character device, such as a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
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
