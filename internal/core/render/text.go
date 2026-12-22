package render

import (
	"cmp"
	"fmt"
	"strings"
	"unicode"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// The SGR codes Human writes when asked for colour.
const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
)

// HumanOptions shape the terminal summary.
type HumanOptions struct {
	// Colour turns on ANSI colour. The caller decides, from whether stdout
	// is a terminal and NO_COLOR; Human never detects it.
	Colour bool
	// ReportPath is where report.html was written, shown last. Empty shows
	// nothing.
	ReportPath string
}

// Agent renders --format agent: a header, then exactly one line per
// criterion and one per finding, each with its evidence paths relative to
// the run folder, for a coding agent to read and act on. It never writes
// colour, and every string from the result is put on one line with its
// control characters removed.
func Agent(r contract.Result, idx contract.EvidenceIndex) string {
	paths := evidencePaths(idx)
	var b strings.Builder
	fmt.Fprintf(&b, "feature-complete ran this change: %s, %d of %d criteria verified (rules v%d, rule %s, exit %d).\n",
		r.Verdict, verifiedCount(r), len(r.Criteria), r.RulesVersion, plain(r.VerdictRule), r.Gate.ExitCode)
	if r.Reason != "" {
		fmt.Fprintf(&b, "Reason: %s.\n", plainWords(r.Reason))
	}
	b.WriteString("Act as the developer: fix each criterion that is not verified and each confirmed finding below, " +
		"then re-run `fcx verify` to confirm. Evidence paths are relative to the run folder.\n")
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "warning %s: %s\n", plain(w.Code), plain(w.Message))
	}
	writeOutside(&b, r.OutsideCalls)
	if len(r.Criteria) > 0 || len(r.Findings) > 0 {
		b.WriteString("\n")
	}
	for _, c := range r.Criteria {
		k := c.Criterion
		fmt.Fprintf(&b, "criterion %d: %s (%s %s)", k.Number, c.Status, plain(c.Rule), plainWords(c.ReasonCode))
		if k.Source == "assumed" {
			b.WriteString(", assumed")
		}
		fmt.Fprintf(&b, ". Given %s, when %s, then %s.", plain(k.Given), plain(k.When), plain(k.Then))
		if c.Reasoning != "" {
			fmt.Fprintf(&b, " Model: %s", plain(c.Reasoning))
		}
		b.WriteString(evidenceSuffix(c.EvidenceIDs, paths) + "\n")
	}
	for _, f := range r.Findings {
		state := "confirmed"
		if !f.Confirmed {
			state = "unconfirmed"
		}
		fmt.Fprintf(&b, "finding %s: %s %s, %s", plain(f.ID), plain(string(f.Severity)), plain(f.Category), state)
		if where := plainWhere(f); where != "" {
			b.WriteString(", at " + where)
		}
		fmt.Fprintf(&b, ". %s.", strings.TrimSuffix(plain(f.Title), "."))
		if f.Body != "" {
			b.WriteString(" " + plain(f.Body))
		}
		if f.Suggestion != "" {
			b.WriteString(" Suggested fix: " + plain(f.Suggestion))
		}
		b.WriteString(evidenceSuffix(f.EvidenceIDs, paths) + "\n")
	}
	open := 0
	for _, c := range r.Criteria {
		if c.Status != contract.StatusVerified {
			open++
		}
	}
	fmt.Fprintf(&b, "\n%d %s not verified, %d %s.\n", open, plural(open, "criterion", "criteria"),
		len(r.Findings), plural(len(r.Findings), "finding", "findings"))
	return b.String()
}

// Human renders --format human: the terminal summary. It has the shape of
// report.md as plain text, colour only when o.Colour is set, and every
// string from the result on one line with its control characters removed,
// so a hostile title cannot move the cursor or rewrite the screen.
func Human(r contract.Result, idx contract.EvidenceIndex, o HumanOptions) string {
	paint := func(code, s string) string {
		if !o.Colour || code == "" {
			return s
		}
		return code + s + ansiReset
	}
	var b strings.Builder
	fmt.Fprintf(&b, "feature-complete: %s (%d of %d criteria verified)\n",
		paint(ansiBold+statusColour(string(r.Verdict)), string(r.Verdict)), verifiedCount(r), len(r.Criteria))
	if r.Reason != "" {
		fmt.Fprintf(&b, "Reason: %s.\n", plainWords(r.Reason))
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "Warning (%s): %s\n", plain(w.Code), plain(w.Message))
	}
	writeOutside(&b, r.OutsideCalls)
	if len(r.Criteria) > 0 {
		b.WriteString("\nCriteria\n")
		for _, c := range r.Criteria {
			line := plain(capitalise(c.Criterion.Then))
			if c.Criterion.Source == "assumed" {
				line += " (assumed)"
			}
			if c.ReasonCode != "" && c.ReasonCode != "ok" {
				line += " - " + plainWords(c.ReasonCode)
			}
			status := fmt.Sprintf("%-10s", c.Status)
			fmt.Fprintf(&b, "  %d  %s  %s\n", c.Criterion.Number, paint(statusColour(string(c.Status)), status), line)
		}
	}
	if len(r.Findings) > 0 {
		b.WriteString("\nFindings\n")
		for _, f := range sortedFindings(r.Findings) {
			sev := fmt.Sprintf("%-6s", strings.ToUpper(plain(string(f.Severity))))
			title := plain(f.Title)
			if !f.Confirmed {
				title += " (unconfirmed)"
			}
			fmt.Fprintf(&b, "  %s  %-13s  %s\n", paint(severityColour(f.Severity), sev), plain(f.Category), title)
			if where := plainWhere(f); where != "" {
				fmt.Fprintf(&b, "  %s  %s\n", strings.Repeat(" ", 6+2+13), paint(ansiDim, where))
			}
		}
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Tests     %s\n", plainTests(r))
	if r.Security != nil {
		fmt.Fprintf(&b, "Security  %s\n", plainSecurity(r))
	}
	fmt.Fprintf(&b, "Runtime   %s\n", runtimeLine(r.Sweep))
	b.WriteString("\n")
	if r.Model != nil && r.Model.Model != "" {
		fmt.Fprintf(&b, "Model %s. ", plain(r.Model.Model))
	}
	fmt.Fprintf(&b, "Rules v%d, rule %s. Exit %d.\n", r.RulesVersion, plain(r.VerdictRule), r.Gate.ExitCode)
	if o.ReportPath != "" {
		fmt.Fprintf(&b, "Report: %s\n", plain(o.ReportPath))
	}
	return b.String()
}

func statusColour(s string) string {
	switch s {
	case "verified":
		return ansiGreen
	case "failed":
		return ansiRed
	case "unverified", "partially_verified":
		return ansiYellow
	}
	return ansiDim
}

func severityColour(s contract.Severity) string {
	switch s {
	case contract.SeverityCritical, contract.SeverityHigh:
		return ansiRed
	case contract.SeverityMedium:
		return ansiYellow
	}
	return ansiDim
}

func verifiedCount(r contract.Result) int {
	n := 0
	for _, c := range r.Criteria {
		if c.Status == contract.StatusVerified {
			n++
		}
	}
	return n
}

// evidencePaths maps evidence ids to their paths from the run folder. A
// preview maps to nothing: its video stands for it.
func evidencePaths(idx contract.EvidenceIndex) map[string]string {
	out := make(map[string]string, len(idx.Items))
	for _, it := range idx.Items {
		if it.Kind == contract.EvidencePreview {
			out[it.ID] = ""
			continue
		}
		out[it.ID] = "evidence/" + it.Path
	}
	return out
}

func evidenceSuffix(ids []string, paths map[string]string) string {
	var list []string
	for _, id := range ids {
		p, ok := paths[id]
		switch {
		case !ok:
			list = append(list, plain(id)+" (not in the evidence index)")
		case p != "":
			list = append(list, plain(p))
		}
	}
	if len(list) == 0 {
		return " Evidence: none."
	}
	return " Evidence: " + strings.Join(list, ", ")
}

// plainWhere is where a finding points: its file and line, then its route.
func plainWhere(f contract.Finding) string {
	var parts []string
	switch {
	case f.Path != "" && f.Line > 0:
		parts = append(parts, fmt.Sprintf("%s:%d", plain(f.Path), f.Line))
	case f.Path != "":
		parts = append(parts, plain(f.Path))
	}
	if f.Route != nil {
		parts = append(parts, plain(routeName(f.Route)))
	}
	if len(parts) == 2 {
		return parts[0] + " (" + parts[1] + ")"
	}
	return strings.Join(parts, "")
}

func plainTests(r contract.Result) string {
	t := r.Tests
	if t == nil {
		return "not run."
	}
	s := plain(t.Command) + " " + plain(t.Outcome)
	if t.Passed != nil && t.Failed != nil {
		s += fmt.Sprintf(": %d passed, %d failed", *t.Passed, *t.Failed)
		if t.Skipped != nil {
			s += fmt.Sprintf(", %d skipped", *t.Skipped)
		}
	}
	s += "."
	if rc := t.RevertCheck; rc != nil {
		switch {
		case !rc.Ran:
			s += " The revert check did not run: " + plainWords(cmp.Or(rc.SkippedReason, "no reason given")) + "."
		case rc.NewTests != nil:
			n, k := *rc.NewTests, len(rc.PassWithoutChange)
			s += fmt.Sprintf(" %d of %d new %s fail without the change.", n-k, n, plural(n, "test", "tests"))
			if k > 0 {
				names := make([]string, k)
				for i, name := range rc.PassWithoutChange {
					names[i] = plain(name)
				}
				s += fmt.Sprintf(" %s %s without it.", strings.Join(names, ", "), plural(k, "passes", "pass"))
			}
		}
	}
	if fwd := forwardSentences(t.ForwardCheck, plain, plainWords); len(fwd) > 0 {
		s += " " + strings.Join(fwd, " ")
	}
	if mut := mutationSentences(t.Mutation, plainWords); len(mut) > 0 {
		s += " " + strings.Join(mut, " ")
	}
	if len(t.UntestedCriteria) > 0 {
		numbers := map[string]int{}
		for _, c := range r.Criteria {
			numbers[c.Criterion.ID] = c.Criterion.Number
		}
		names := make([]string, len(t.UntestedCriteria))
		for i, id := range t.UntestedCriteria {
			if n, ok := numbers[id]; ok {
				names[i] = fmt.Sprintf("criterion %d", n)
			} else {
				names[i] = plain(id)
			}
		}
		s += " No new test covers " + strings.Join(names, ", ") + "."
	}
	return s
}

// plainSecurity summarises the probe. Human calls it only when a probe ran.
func plainSecurity(r contract.Result) string {
	s := r.Security
	label := plain(s.Level) + ": "
	var hits []contract.Finding
	for _, f := range sortedFindings(r.Findings) {
		if f.Category == "security" && f.Confirmed {
			hits = append(hits, f)
		}
	}
	if len(hits) == 0 {
		if s.RoutesProbed != nil {
			return label + fmt.Sprintf("no confirmed hits on %d %s.", *s.RoutesProbed, plural(*s.RoutesProbed, "route", "routes"))
		}
		return label + "no confirmed hits."
	}
	counts := map[contract.Severity]int{}
	var order []contract.Severity
	for _, f := range hits {
		if counts[f.Severity] == 0 {
			order = append(order, f.Severity)
		}
		counts[f.Severity]++
	}
	parts := make([]string, len(order))
	for i, sev := range order {
		parts[i] = fmt.Sprintf("%d %s", counts[sev], plain(string(sev)))
	}
	worst := hits[0]
	line := label + strings.Join(parts, ", ") + " confirmed. Worst: "
	if worst.Route != nil {
		line += plain(routeName(worst.Route)) + ", "
	} else if where := plainWhere(worst); where != "" {
		line += where + ", "
	}
	return line + strings.TrimSuffix(plain(worst.Title), ".") + "."
}

// plain puts untrusted text on one line for a terminal. Invalid UTF-8
// becomes U+FFFD (strings.Map does this). Control characters (C0, DEL and
// C1, so no escape sequence survives), bidirectional marks and overrides,
// and line or paragraph separators become spaces, and runs of white space
// collapse to one.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f || r == 0x061c {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(s, pySpace), " ")
}

// plainWords turns a reason code such as boot_failed into "boot failed".
func plainWords(code string) string {
	return plain(strings.ReplaceAll(code, "_", " "))
}

// outsideLines keeps the terminal, posted and offline summaries in step.
// The host and path are app output. Each renderer also escapes its markup.
func outsideLines(out *contract.OutsideCalls) []string {
	if out == nil {
		return nil
	}
	var lines []string
	for _, c := range out.Calls {
		answer := plainWords(c.AnsweredBy)
		if c.AnsweredBy == contract.AnsweredByFake {
			answer = "fake file " + plain(c.FakeFile)
		}
		line := plain(c.Host) + " - " + answer
		if c.Status != 0 {
			line += fmt.Sprintf(" (HTTP %d)", c.Status)
		}
		if c.EvidenceID != "" {
			line += " [" + plain(c.EvidenceID) + "]"
		}
		lines = append(lines, line)
	}
	if out.Omitted > 0 {
		lines = append(lines, fmt.Sprintf("%d more in the network evidence", out.Omitted))
	}
	for _, f := range out.FakeFiles {
		if f.Changed {
			lines = append(lines, "Fake file changed in this PR: "+plain(f.Path))
		}
	}
	return lines
}

func writeOutside(b *strings.Builder, out *contract.OutsideCalls) {
	if lines := outsideLines(out); len(lines) > 0 {
		b.WriteString("\nOutside calls\n")
		for _, line := range lines {
			fmt.Fprintf(b, "  %s\n", line)
		}
	}
}
