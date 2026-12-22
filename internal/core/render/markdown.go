package render

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/comment"
)

// MarkdownOptions shape report.md for where it is posted.
type MarkdownOptions struct {
	// Media maps checked evidence IDs to links from the configured store.
	Media        map[string]string
	StoreWarning string
	// Limit is the host's comment limit in bytes. Zero means no limit.
	Limit int
	// ReportURL links the full report, when the evidence store gives it
	// one. It comes from fcx's own configuration, never from the result.
	ReportURL string
	// ReportPath is where report.html is on this machine, for a report fcx
	// rendered for a local run. The evidence line then points at it. Empty,
	// as for a posted report, it says to open report.html from the run's
	// artifact. ReportURL wins when both are set.
	ReportPath string
}

// Markdown renders report.md: the verdict, a criteria table, one line each
// for tests, security (only when a probe ran) and runtime, the warnings, the findings in a collapsed
// block, the model and rules, and the run marker. Every string from the
// result is made safe with comment.Prose or comment.CodeSpan. It never shows
// a cost. Over the limit, findings are dropped from the end first, the least
// severe; if it still does not fit, the summary is cut with a note.
func Markdown(r contract.Result, idx contract.EvidenceIndex, o MarkdownOptions) string {
	link := reportLink(o.ReportURL)
	head := summaryHead(r, idx, o)
	tail := summaryTail(r, link, o.ReportPath)
	findings := sortedFindings(r.Findings)
	bullets := make([]string, len(findings))
	for i, f := range findings {
		bullets[i] = findingBullet(f)
	}

	full := head + findingsBlock(len(findings), bullets, "") + tail
	if o.Limit <= 0 || len(full) <= o.Limit {
		return full
	}
	for keep := len(bullets) - 1; keep >= 0; keep-- {
		more := fmt.Sprintf("- %d more %s in the %s.\n", len(bullets)-keep, plural(len(bullets)-keep, "finding", "findings"), link)
		md := head + findingsBlock(len(findings), bullets[:keep], more) + tail
		if len(md) <= o.Limit {
			return md
		}
	}
	note := fmt.Sprintf("\n*Summary cut to fit the comment limit. Open the %s.*\n\n", link)
	room := o.Limit - len(note) - len(tail)
	if room < 0 {
		room = 0
	}
	return cutAtLine(head, room) + note + tail
}

// JSON is the result as run-result.json holds it.
func JSON(r contract.Result) ([]byte, error) {
	out, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render: json: %w", err)
	}
	return append(out, '\n'), nil
}

// summaryHead is everything before the findings.
func summaryHead(r contract.Result, idx contract.EvidenceIndex, o MarkdownOptions) string {
	var b strings.Builder
	verified := 0
	for _, c := range r.Criteria {
		if c.Status == contract.StatusVerified {
			verified++
		}
	}
	fmt.Fprintf(&b, "## feature-complete: %s (%d of %d criteria verified)\n\n", r.Verdict, verified, len(r.Criteria))
	if r.Resumed != nil && *r.Resumed > 0 {
		fmt.Fprintf(&b, "Run resumed after an interruption (recovery %d).\n\n", *r.Resumed)
	}
	if r.Reason != "" {
		fmt.Fprintf(&b, "**Reason:** %s.\n\n", words(r.Reason))
	}
	if len(r.Criteria) > 0 {
		b.WriteString("| # | Criterion | Result | Evidence |\n|---|-----------|--------|----------|\n")
		kinds := kindsByCriterion(idx)
		for _, c := range r.Criteria {
			fmt.Fprintf(&b, "| %d | %s | %s | %s |\n", c.Criterion.Number, comment.Prose(capitalise(c.Criterion.Then)),
				resultCell(c), strings.Join(kinds(c.EvidenceIDs), ", "))
		}
		b.WriteString("\n")
	}
	inlineMedia(&b, r, idx, o.Media)
	if o.StoreWarning != "" {
		fmt.Fprintf(&b, "**Warning:** %s\n\n", comment.Prose(o.StoreWarning))
	}
	fmt.Fprintf(&b, "**Tests:** %s\n\n", testsLine(r))
	if r.Security != nil {
		b.WriteString(securityLine(r) + "\n\n")
	}
	fmt.Fprintf(&b, "**Runtime:** %s\n\n", runtimeLine(r.Sweep))
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "**Warning (%s):** %s\n\n", comment.Prose(w.Code), comment.Prose(w.Message))
	}
	if lines := outsideLines(r.OutsideCalls); len(lines) > 0 {
		b.WriteString("### Outside calls\n\n")
		for _, line := range lines {
			fmt.Fprintf(&b, "- %s\n", comment.Prose(line))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// summaryTail is the evidence link, the model and rules, and the marker.
// The link is the store's URL, else the local report.html at path, else the
// run's artifact, where a posted report's evidence is.
func summaryTail(r contract.Result, link, path string) string {
	var b strings.Builder
	b.WriteString("Evidence: ")
	switch {
	case strings.HasPrefix(link, "["):
		b.WriteString(link + ".")
	case path != "":
		b.WriteString("open " + comment.CodeSpan(path, false) + ".")
	default:
		b.WriteString("open `report.html` from the run's artifact.")
	}
	if r.Model != nil && r.Model.Model != "" {
		fmt.Fprintf(&b, " Model: %s.", comment.CodeSpan(r.Model.Model, false))
	}
	fmt.Fprintf(&b, " Rules v%d, rule %s.\n\n", r.RulesVersion, comment.Prose(r.VerdictRule))
	b.WriteString(comment.RunMarker(r.RunKey) + "\n")
	return b.String()
}

func findingsBlock(total int, bullets []string, more string) string {
	if total == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<details><summary>Findings (%d)</summary>\n\n", total)
	for _, line := range bullets {
		b.WriteString(line)
	}
	b.WriteString(more)
	b.WriteString("\n</details>\n\n")
	return b.String()
}

// reportLink is a Markdown link to the full report, or the words "full
// report" when there is no usable URL. Only http and https are linked, and
// characters that would end the link are escaped.
func reportLink(raw string) string {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "full report"
	}
	s := strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E").Replace(u.String())
	return "[full report](" + s + ")"
}

// sortedFindings orders findings by severity, worst first, keeping the
// result's order within a severity.
func sortedFindings(fs []contract.Finding) []contract.Finding {
	out := slices.Clone(fs)
	slices.SortStableFunc(out, func(a, b contract.Finding) int {
		return cmp.Compare(rank(a.Severity), rank(b.Severity))
	})
	return out
}

// rank orders severities, worst first. An unknown one sorts last.
func rank(s contract.Severity) int {
	switch s {
	case contract.SeverityCritical:
		return 0
	case contract.SeverityHigh:
		return 1
	case contract.SeverityMedium:
		return 2
	case contract.SeverityLow:
		return 3
	case contract.SeverityInfo:
		return 4
	}
	return 5
}

func findingBullet(f contract.Finding) string {
	tag := strings.ToUpper(comment.Prose(string(f.Severity))) + " · " + comment.Prose(f.Category)
	if !f.Confirmed {
		tag += " · unconfirmed"
	}
	line := fmt.Sprintf("- **[%s] %s**", tag, comment.Prose(f.Title))
	if loc := location(f); loc != "" {
		line += " (" + loc + ")"
	}
	line += "."
	if f.Body != "" {
		line += " " + comment.Prose(f.Body)
	}
	return line + "\n"
}

// location is where a finding points: a file and line, or a route.
func location(f contract.Finding) string {
	switch {
	case f.Path != "" && f.Line > 0:
		return comment.CodeSpan(fmt.Sprintf("%s:%d", f.Path, f.Line), false)
	case f.Path != "":
		return comment.CodeSpan(f.Path, false)
	case f.Route != nil:
		return comment.CodeSpan(strings.TrimSpace(f.Route.Method+" "+f.Route.Path), false)
	}
	return ""
}

func resultCell(c contract.CriterionResult) string {
	s := comment.Prose(string(c.Status))
	if c.Criterion.Source == "assumed" {
		s += " (assumed)"
	}
	if c.ReasonCode != "" && c.ReasonCode != "ok" {
		s += " - " + words(c.ReasonCode)
	}
	return s
}

// kindLabels names each evidence kind in the table, in the order shown. A
// preview stands for its video and is not listed.
type kindLabel struct {
	kind  contract.EvidenceKind
	label string
}

func kindLabels() []kindLabel {
	return []kindLabel{
		{contract.EvidenceVideo, "video"},
		{contract.EvidencePhoto, "photo"},
		{contract.EvidenceTrace, "trace"},
		{contract.EvidenceNetwork, "request log"},
		{contract.EvidenceLog, "log"},
		{contract.EvidenceTestResult, "test result"},
		{contract.EvidenceMetric, "metric"},
		{contract.EvidenceCheck, "check"},
	}
}

// kindsByCriterion returns a function that names the kinds of evidence
// behind a list of evidence ids. A check that failed shows as "failed
// check".
func kindsByCriterion(idx contract.EvidenceIndex) func(ids []string) []string {
	byID := make(map[string]contract.EvidenceItem, len(idx.Items))
	for _, it := range idx.Items {
		byID[it.ID] = it
	}
	return func(ids []string) []string {
		has := map[contract.EvidenceKind]bool{}
		failedCheck := false
		for _, id := range ids {
			it, ok := byID[id]
			if !ok {
				continue
			}
			has[it.Kind] = true
			if it.Kind == contract.EvidenceCheck && it.Outcome == "fail" {
				failedCheck = true
			}
		}
		var out []string
		for _, k := range kindLabels() {
			if !has[k.kind] {
				continue
			}
			if k.kind == contract.EvidenceCheck && failedCheck {
				out = append(out, "failed check")
				continue
			}
			out = append(out, k.label)
		}
		if len(out) == 0 {
			return []string{"none"}
		}
		return out
	}
}

func testsLine(r contract.Result) string {
	t := r.Tests
	if t == nil {
		return "not run."
	}
	var parts []string
	counts := fmt.Sprintf("%s %s", comment.CodeSpan(t.Command, false), comment.Prose(t.Outcome))
	if t.Passed != nil && t.Failed != nil {
		counts += fmt.Sprintf(": %d passed, %d failed", *t.Passed, *t.Failed)
		if t.Skipped != nil {
			counts += fmt.Sprintf(", %d skipped", *t.Skipped)
		}
	}
	parts = append(parts, counts+".")
	if rc := t.RevertCheck; rc != nil {
		switch {
		case !rc.Ran:
			parts = append(parts, "The revert check did not run: "+words(cmp.Or(rc.SkippedReason, "no reason given"))+".")
		case rc.NewTests != nil:
			n, k := *rc.NewTests, len(rc.PassWithoutChange)
			parts = append(parts, fmt.Sprintf("%d of %d new %s fail without the change.", n-k, n, plural(n, "test", "tests")))
			if k > 0 {
				spans := make([]string, k)
				for i, name := range rc.PassWithoutChange {
					spans[i] = comment.CodeSpan(name, false)
				}
				parts = append(parts, fmt.Sprintf("%d new %s %s without the change (%s).", k, plural(k, "test", "tests"), plural(k, "passes", "pass"), strings.Join(spans, ", ")))
			}
		}
	}
	parts = append(parts, forwardSentences(t.ForwardCheck, func(n string) string { return comment.CodeSpan(n, false) }, words)...)
	parts = append(parts, mutationSentences(t.Mutation, words)...)
	weak := 0
	for _, f := range r.Findings {
		if f.Rule == "weak-test" {
			weak++
		}
	}
	if weak > 0 {
		parts = append(parts, fmt.Sprintf("%d weak %s flagged.", weak, plural(weak, "test", "tests")))
	}
	if len(t.UntestedCriteria) > 0 {
		parts = append(parts, "No new test covers "+criterionNames(r, t.UntestedCriteria)+".")
	}
	return strings.Join(parts, " ")
}

// criterionNames names criteria by number where the result knows them.
func criterionNames(r contract.Result, ids []string) string {
	numbers := map[string]int{}
	for _, c := range r.Criteria {
		numbers[c.Criterion.ID] = c.Criterion.Number
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		if n, ok := numbers[id]; ok {
			names[i] = fmt.Sprintf("criterion %d", n)
		} else {
			names[i] = comment.Prose(id)
		}
	}
	return strings.Join(names, ", ")
}

// securityLine summarises the probe. Markdown calls it only when a probe
// ran: this version has no probe, so most reports have no security line.
func securityLine(r contract.Result) string {
	s := r.Security
	label := fmt.Sprintf("**Security (%s):** ", comment.Prose(s.Level))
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
	bySeverity := map[contract.Severity]int{}
	var order []contract.Severity
	for _, f := range hits {
		if bySeverity[f.Severity] == 0 {
			order = append(order, f.Severity)
		}
		bySeverity[f.Severity]++
	}
	counts := make([]string, len(order))
	for i, sev := range order {
		counts[i] = fmt.Sprintf("%d %s", bySeverity[sev], comment.Prose(string(sev)))
	}
	// A route says more about a security hit than a file does.
	worst := hits[0]
	loc := location(worst)
	if worst.Route != nil {
		loc = comment.CodeSpan(strings.TrimSpace(worst.Route.Method+" "+worst.Route.Path), false)
	}
	line := label + strings.Join(counts, ", ") + " confirmed. Worst: "
	if loc != "" {
		line += loc + ", "
	}
	return line + comment.Prose(worst.Title) + "."
}

func runtimeLine(s *contract.Sweep) string {
	if s == nil {
		return "no sweep."
	}
	var parts []string
	for _, c := range []struct {
		n            *int
		one, several string
	}{
		{s.Pages, "page", "pages"},
		{s.ConsoleErrors, "console error", "console errors"},
		{s.FailedRequests, "failed request", "failed requests"},
		{s.ServerLogErrors, "server log error", "server log errors"},
		{s.AxeViolations, "axe violation", "axe violations"},
		{s.VisualChanges, "visual change", "visual changes"},
	} {
		if c.n != nil {
			parts = append(parts, fmt.Sprintf("%d %s", *c.n, plural(*c.n, c.one, c.several)))
		}
	}
	if len(parts) == 0 {
		return "no sweep."
	}
	return strings.Join(parts, ", ") + "."
}

// words turns a reason code such as boot_failed into "boot failed".
func words(code string) string {
	return comment.Prose(strings.ReplaceAll(code, "_", " "))
}

func plural(n int, one, several string) string {
	if n == 1 {
		return one
	}
	return several
}

// capitalise upper-cases the first letter, for a criterion that starts a
// table cell.
func capitalise(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// cutAtLine cuts s to at most n bytes, at the last line break that fits.
func cutAtLine(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[:i+1]
	}
	return ""
}

// InlineLimit is the per-file cap for pull request comments.
const InlineLimit = 10_000_000

func inlineMedia(b *strings.Builder, r contract.Result, idx contract.EvidenceIndex, media map[string]string) {
	if media == nil {
		return
	}
	numbers := map[string]int{}
	for _, cr := range r.Criteria {
		numbers[cr.Criterion.ID] = cr.Criterion.Number
	}
	for _, item := range idx.Items {
		n := numbers[item.CriterionID]
		if n == 0 || (item.Kind != contract.EvidencePhoto && item.Kind != contract.EvidencePreview) {
			continue
		}
		if item.Size > InlineLimit {
			fmt.Fprintf(b, "Criterion %d: %s over 10 MB. See the full report.\n\n", n, item.Kind)
			continue
		}
		u, err := url.Parse(media[item.ID])
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			continue
		}
		alt := comment.Prose(item.Alt)
		if alt == "" {
			alt = string(item.Kind)
		}
		target := strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E").Replace(u.String())
		fmt.Fprintf(b, "![Criterion %d, %s](%s)\n\n", n, alt, target)
	}
}
