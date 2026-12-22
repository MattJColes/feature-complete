package render

import (
	"fmt"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func securitySummary(r contract.Result, format func(string) string, where func(contract.Finding) string) string {
	s := r.Security
	if s.Level == "off" {
		return "Probe disabled."
	}
	details := securityDetails(s, format)
	var hits []contract.Finding
	for _, f := range sortedFindings(r.Findings) {
		if f.Category == "security" && f.Confirmed {
			hits = append(hits, f)
		}
	}
	if len(hits) == 0 {
		if s.RoutesProbed != nil {
			return fmt.Sprintf("no confirmed hits on %d %s.", *s.RoutesProbed, plural(*s.RoutesProbed, "route", "routes")) + details
		}
		return "no confirmed hits." + details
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
		counts[i] = fmt.Sprintf("%d %s", bySeverity[sev], format(string(sev)))
	}
	// A route says more about a security hit than a file does.
	worst := hits[0]
	loc := where(worst)
	line := strings.Join(counts, ", ") + " confirmed."
	if s.RoutesProbed != nil {
		line += " " + routesProbed(*s.RoutesProbed) + "."
	}
	line += " Worst: "
	if loc != "" {
		line += loc + ", "
	}
	return line + strings.TrimSuffix(format(worst.Title), ".") + "." + details
}

func routesProbed(n int) string {
	return fmt.Sprintf("%d %s probed", n, plural(n, "route", "routes"))
}

func securityDetails(s *contract.Security, format func(string) string) string {
	var b strings.Builder
	if len(s.Excluded) > 0 {
		b.WriteString(" Excluded: " + format(strings.Join(s.Excluded, ", ")) + ".")
	}
	for _, skip := range s.Skipped {
		b.WriteString(" Skipped " + format(skip.Check))
		if skip.Route != "" {
			b.WriteString(" on " + format(skip.Route))
		}
		b.WriteString(": " + strings.TrimSuffix(format(skip.Reason), ".") + ".")
	}
	return b.String()
}
