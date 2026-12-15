package contract

// Severity ranks a finding. The gate compares it with gate.fail_on.
type Severity string

// The severities, lowest first.
const (
	SeverityInfo     Severity = "info"
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// Finding is a problem found while exercising, sweeping, auditing tests or
// probing (schemas/finding.schema.json). lgtmaybe leads use the same shape.
type Finding struct {
	ID              string        `json:"id"`
	Path            string        `json:"path,omitempty"`
	Line            int           `json:"line,omitempty"`
	Side            string        `json:"side,omitempty"`
	Anchor          string        `json:"anchor,omitempty"`
	Anchored        *bool         `json:"anchored,omitempty"`
	Severity        Severity      `json:"severity"`
	Title           string        `json:"title"`
	Body            string        `json:"body"`
	FailureScenario string        `json:"failure_scenario,omitempty"`
	Suggestion      string        `json:"suggestion,omitempty"`
	Confidence      *int          `json:"confidence,omitempty"`
	Category        string        `json:"category"`
	Route           *FindingRoute `json:"route,omitempty"`
	CriterionID     string        `json:"criterion_id,omitempty"`
	// Source is the stage that found it: exercise, sweep, test_audit or probe.
	Source string `json:"source"`
	Rule   string `json:"rule,omitempty"`
	// Confirmed findings carry evidence; only they can fail the gate.
	Confirmed   bool     `json:"confirmed"`
	EvidenceIDs []string `json:"evidence_ids,omitzero"`
}

// FindingRoute is the HTTP route a finding is about.
type FindingRoute struct {
	Method string `json:"method,omitempty"`
	Path   string `json:"path"`
}
