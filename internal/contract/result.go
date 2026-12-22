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
	Usage *Usage `json:"usage,omitempty"`
	// OutsideCalls are the app's calls to hosts outside the sandbox, which
	// the gateway answered or refused. Nil when there were none.
	OutsideCalls  *OutsideCalls `json:"outside_calls,omitempty"`
	Warnings      []Warning     `json:"warnings,omitzero"`
	EvidenceIndex string        `json:"evidence_index"`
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

// AttemptWindow bounds the evidence used for a verdict.
type AttemptWindow struct {
	Number     int       `json:"number"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
}

// CriterionResult is one criterion and what the rules decided for it.
type CriterionResult struct {
	Synthesised bool      `json:"synthesised,omitempty"`
	Criterion   Criterion `json:"criterion"`
	// ProposedStatus is what the model said, absent when never attempted.
	ProposedStatus CriterionStatus `json:"proposed_status,omitempty"`
	// Status is what the rules decided.
	Status CriterionStatus `json:"status"`
	// Rule is the criterion rule (C1 to C8) that decided Status.
	Rule           string          `json:"rule"`
	ReasonCode     string          `json:"reason_code"`
	Reasoning      string          `json:"reasoning,omitempty"`
	AttemptWindows []AttemptWindow `json:"attempt_windows,omitempty"`
	Attempts       int             `json:"attempts"`
	EvidenceIDs    []string        `json:"evidence_ids"`
}

// Tests is the test audit: the pull request's own tests, the revert check
// and the forward check.
type Tests struct {
	Command     string       `json:"command"`
	Outcome     string       `json:"outcome"`
	Passed      *int         `json:"passed,omitempty"`
	Failed      *int         `json:"failed,omitempty"`
	Skipped     *int         `json:"skipped,omitempty"`
	RevertCheck *RevertCheck `json:"revert_check,omitempty"`
	// ForwardCheck was added in 4.2.
	ForwardCheck *ForwardCheck `json:"forward_check,omitempty"`
	// UntestedCriteria lists the criteria no new test exercises.
	UntestedCriteria []string `json:"untested_criteria,omitzero"`
	// Mutation is the mutation check on changed lines. Added in 4.3.
	Mutation *Mutation `json:"mutation,omitempty"`
}

// Mutation summarises the mutation check. Counts cover only mutants on
// lines the change added or changed.
type Mutation struct {
	Ran      bool `json:"ran"`
	Mutants  *int `json:"mutants,omitempty"`
	Killed   *int `json:"killed,omitempty"`
	Survived *int `json:"survived,omitempty"`
	TimedOut *int `json:"timed_out,omitempty"`
	NotRun   *int `json:"not_run,omitempty"`
	// Partial is true when the budget stopped the check before every
	// selected mutant ran.
	Partial          bool     `json:"partial,omitempty"`
	SkippedReason    string   `json:"skipped_reason,omitempty"`
	StopReason       string   `json:"stop_reason,omitempty"`
	SkippedLanguages []string `json:"skipped_languages,omitzero"`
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

// ForwardCheck runs the base versions of the tests the change edited or
// deleted against the changed source.
type ForwardCheck struct {
	Ran bool `json:"ran"`
	// ChangedTests and DeletedTests count the edited and deleted tests whose
	// base versions ran.
	ChangedTests *int `json:"changed_tests,omitempty"`
	DeletedTests *int `json:"deleted_tests,omitempty"`
	// EditedToPass lists edited tests whose base version fails on the change
	// when no criterion asks for the new behaviour.
	EditedToPass []string `json:"edited_to_pass,omitzero"`
	// ChangedAsDescribed lists edited tests whose base version fails on the
	// change because a criterion asks for the new behaviour.
	ChangedAsDescribed []string `json:"changed_as_described,omitzero"`
	// DeletedFailing lists deleted tests that fail on the change.
	DeletedFailing []string `json:"deleted_failing,omitzero"`
	SkippedReason  string   `json:"skipped_reason,omitempty"`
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
	Excluded     []string       `json:"excluded,omitzero"`
	Skipped      []SkippedCheck `json:"skipped,omitzero"`
	Tools        []SecurityTool `json:"tools,omitzero"`
}

// SkippedCheck records why a check did not run, optionally for one route.
type SkippedCheck struct {
	Check  string `json:"check"`
	Route  string `json:"route,omitempty"`
	Reason string `json:"reason"`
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

// OutsideCalls are the app's outside calls and the fake files that
// answered them (ADR 0014).
type OutsideCalls struct {
	Calls []OutsideCall `json:"calls"`
	// Omitted counts calls left out past the cap; the evidence still holds
	// them.
	Omitted   int           `json:"omitted,omitempty"`
	FakeFiles []FakeFileUse `json:"fake_files,omitzero"`
}

// The ways an outside call was answered.
const (
	AnsweredByFake            = "fake"
	AnsweredBySynthesised     = "synthesised"
	AnsweredByRefused         = "refused"
	AnsweredByHandshakeFailed = "handshake_failed"
)

// OutsideCall is one call as the result lists it. Host, Method, Path and
// Reason come from the app, so they are untrusted text.
type OutsideCall struct {
	// CriterionID and Attempt name the attempt that made the call; both are
	// empty for a call during boot, the sweep or the test audit.
	CriterionID string `json:"criterion_id,omitempty"`
	Attempt     int    `json:"attempt,omitempty"`
	Stage       Stage  `json:"stage"`
	Host        string `json:"host"`
	Method      string `json:"method,omitempty"`
	Path        string `json:"path,omitempty"`
	// Status is what the app got back; 0 when the handshake failed.
	Status     int    `json:"status,omitempty"`
	AnsweredBy string `json:"answered_by"`
	FakeFile   string `json:"fake_file,omitempty"`
	Reason     string `json:"reason,omitempty"`
	// EvidenceID is the network item that logs the call.
	EvidenceID string `json:"evidence_id"`
}

// FakeFileUse is a fake file that answered a call, and whether the pull
// request added or changed it.
type FakeFileUse struct {
	Path    string `json:"path"`
	Changed bool   `json:"changed"`
}
