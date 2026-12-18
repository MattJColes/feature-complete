package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
)

var agentHeader = regexp.MustCompile(`^\[([1-9][0-9]*)\] (.+):([1-9][0-9]*)  \((CRITICAL|HIGH|MEDIUM|LOW|INFO)\)  (.+)$`)

// readLeads reads lgtmaybe's agent exchange format. It has no category or
// confirmation, so these are hypotheses for the intent stage to assess.
func readLeads(path string) ([]contract.Finding, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path) //nolint:gosec // explicit CLI input
	if err != nil {
		return nil, fmt.Errorf("--leads: %w", err)
	}
	defer f.Close()
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("--leads: %w", err)
	}
	if len(raw) > limit || !utf8.Valid(raw) {
		return nil, fmt.Errorf("--leads: expected UTF-8 under 4 MiB")
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n"))
	if strings.HasPrefix(text, "No review findings: nothing to correct.") {
		return nil, nil
	}
	blocks := strings.Split(text, "\n\n")
	if len(blocks) < 3 || !strings.HasPrefix(blocks[0], "Code review findings for your local changes.") || !strings.HasPrefix(blocks[len(blocks)-1], fmt.Sprintf("%d finding(s) to address.", len(blocks)-2)) {
		return nil, fmt.Errorf("--leads: expected lgtmaybe --format agent output")
	}
	v, err := contract.NewValidator()
	if err != nil {
		return nil, err
	}
	var leads []contract.Finding
	for i, block := range blocks[1 : len(blocks)-1] {
		header, issue, ok := strings.Cut(block, "\n    Issue: ")
		m := agentHeader.FindStringSubmatch(header)
		if !ok || m == nil || m[1] != strconv.Itoa(i+1) {
			return nil, fmt.Errorf("--leads: invalid finding %d", i+1)
		}
		line, err := strconv.Atoi(m[3])
		if err != nil {
			return nil, fmt.Errorf("--leads: invalid line: %w", err)
		}
		body, _, _ := strings.Cut(issue, "\n    Suggested fix:")
		lead := contract.Finding{ID: "f-" + m[1], Path: m[2], Line: line, Severity: contract.Severity(strings.ToLower(m[4])), Title: m[5], Body: body, Category: "runtime", Source: "test_audit"}
		data, err := json.Marshal(lead)
		if err != nil {
			return nil, fmt.Errorf("encode lead: %w", err)
		}
		if err := v.Validate(contract.KindFinding, data); err != nil {
			return nil, fmt.Errorf("--leads: %w", err)
		}
		leads = append(leads, lead)
	}
	return leads, nil
}
