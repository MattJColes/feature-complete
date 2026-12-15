package contract

import "time"

// Verdict is the outcome of a run.
type Verdict string

// The five verdicts (ADR 0006).
const (
	VerdictVerified          Verdict = "verified"
	VerdictPartiallyVerified Verdict = "partially_verified"
	VerdictFailed            Verdict = "failed"
	VerdictNotRunnable       Verdict = "not_runnable"
	VerdictNotApplicable     Verdict = "not_applicable"
)

// CriterionStatus is the outcome of one criterion.
type CriterionStatus string

// The criterion statuses.
const (
	StatusVerified   CriterionStatus = "verified"
	StatusFailed     CriterionStatus = "failed"
	StatusUnverified CriterionStatus = "unverified"
)

// Result is run-result.json, written by fc-runner and re-checked by fcx
// (schemas/run-result.schema.json).
type Result struct {
	ContractVersion string    `json:"contract_version"`
	RulesVersion    int       `json:"rules_version"`
	RunKey          string    `json:"run_key"`
	RunnerVersion   string    `json:"runner_version"`
	StartedAt       time.Time `json:"started_at"`
	FinishedAt      time.Time `json:"finished_at"`
	Resumed         *int      `json:"resumed,omitempty"`
	Verdict         Verdict   `json:"verdict"`
	// VerdictRule is the run rule (V1 to V6) that decided the verdict.
	VerdictRule string `json:"verdict_rule"`
	// Reason is set for not_runnable and not_applicable.
	Reason   string            `json:"reason,omitempty"`
	Gate     Gate              `json:"gate"`
	Model    *ResultModel      `json:"model,omitempty"`
	Criteria []CriterionResult `json:"criteria"`
	Findings []Finding         `json:"findings"`
	Tests    *Tests            `json:"tests,omitempty"`
	Sweep    *Sweep            `json:"sweep,omitempty"`
	Security *Security         `json:"security,omitempty"`
	// Usage is for budgets and the operator. It is never posted.
	Usage         *Usage    `json:"usage,omitempty"`
	Warnings      []Warning `json:"warnings,omitzero"`
	EvidenceIndex string    `json:"evidence_index"`
}

// Gate is what the verdict means for CI.
type Gate struct {
	ExitCode        int    `json:"exit_code"`
	CheckConclusion string `json:"check_conclusion"`
	CommitStatus    string `json:"commit_status"`
}

// ResultModel names the models that answered. Cost is never posted.
type ResultModel struct {
	Provider    string `json:"provider"`
	Model       string `json:"model"`
	TriageModel string `json:"triage_model,omitempty"`
}

// Warning is a coded warning the report lists.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CriterionResult is one criterion and what the rules decided for it.
type CriterionResult struct {
	Criterion Criterion `json:"criterion"`
	// ProposedStatus is what the model said, absent when never attempted.
	ProposedStatus CriterionStatus `json:"proposed_status,omitempty"`
	// Status is what the rules decided.
	Status CriterionStatus `json:"status"`
	// Rule is the criterion rule (C1 to C8) that decided Status.
	Rule        string   `json:"rule"`
	ReasonCode  string   `json:"reason_code"`
	Reasoning   string   `json:"reasoning,omitempty"`
	Attempts    int      `json:"attempts"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// Tests is the test audit: the pull request's own tests and the revert check.
type Tests struct {
	Command     string       `json:"command"`
	Outcome     string       `json:"outcome"`
	Passed      *int         `json:"passed,omitempty"`
	Failed      *int         `json:"failed,omitempty"`
	Skipped     *int         `json:"skipped,omitempty"`
	RevertCheck *RevertCheck `json:"revert_check,omitempty"`
	// UntestedCriteria lists the criteria no new test exercises.
	UntestedCriteria []string `json:"untested_criteria,omitzero"`
}

// RevertCheck reruns the new tests with the source change reverted.
type RevertCheck struct {
	Ran      bool `json:"ran"`
	NewTests *int `json:"new_tests,omitempty"`
	// PassWithoutChange lists new tests that still pass without the change,
	// so they do not test it.
	PassWithoutChange []string `json:"pass_without_change,omitzero"`
	SkippedReason     string   `json:"skipped_reason,omitempty"`
}

// Sweep counts what the baseline sweep saw on every page it visited.
type Sweep struct {
	Pages           *int `json:"pages,omitempty"`
	ConsoleErrors   *int `json:"console_errors,omitempty"`
	FailedRequests  *int `json:"failed_requests,omitempty"`
	ServerLogErrors *int `json:"server_log_errors,omitempty"`
	AxeViolations   *int `json:"axe_violations,omitempty"`
	VisualChanges   *int `json:"visual_changes,omitempty"`
}

// Security summarises the security probe.
type Security struct {
	Level        string         `json:"level"`
	RoutesProbed *int           `json:"routes_probed,omitempty"`
	Tools        []SecurityTool `json:"tools,omitzero"`
}

// SecurityTool is a probe tool and the version that ran.
type SecurityTool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Usage is what the run spent.
type Usage struct {
	Minutes      *float64 `json:"minutes,omitempty"`
	ModelCalls   *int     `json:"model_calls,omitempty"`
	InputTokens  *int64   `json:"input_tokens,omitempty"`
	OutputTokens *int64   `json:"output_tokens,omitempty"`
	EstimatedUSD *float64 `json:"estimated_usd,omitempty"`
}
