package verdict

import (
	"fmt"
	"slices"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// RulesVersion is the version of the rules this package applies. A result
// records it, and a change to any rule bumps contract.RulesVersion.
const RulesVersion = contract.RulesVersion

// CheckRunName is the name of the check run on the forge, fixed so branch
// protection can require it.
const CheckRunName = "feature-complete"

// Rule identifies the rule that decided an outcome.
type Rule string

// The criterion rules, applied in order.
const (
	C1 Rule = "C1" // never attempted
	C2 Rule = "C2" // a valid check failed: failed, or unverified when the model still proposed verified
	C3 Rule = "C3" // proposed failed, with valid evidence
	C4 Rule = "C4" // proposed failed, without valid evidence
	C5 Rule = "C5" // proposed verified, without sufficient evidence
	C6 Rule = "C6" // proposed verified, but the attempt saw runtime errors
	C7 Rule = "C7" // proposed verified, with sufficient evidence
	C8 Rule = "C8" // anything else
)

// The run rules, applied in order.
const (
	V1 Rule = "V1" // the run could not start
	V2 Rule = "V2" // intake found nothing to run
	V3 Rule = "V3" // no criterion was attempted
	V4 Rule = "V4" // a criterion failed, or a confirmed finding is at or above fail_on
	V5 Rule = "V5" // every criterion verified
	V6 Rule = "V6" // anything else
)

// File is what was measured on disk for an evidence file.
type File struct {
	SHA256 string
	Size   int64
}

// Index is the evidence index with the measured files, keyed by the path
// each item names.
type Index struct {
	Items []contract.EvidenceItem
	Files map[string]File
}

// Attempt is one attempt at a criterion: its number, its window and whether
// the window saw an uncaught page error or a 5xx from the sandbox origin.
type Attempt struct {
	Number        int
	Start, End    time.Time
	RuntimeErrors bool
}

// ValidEvidence returns the index items that count for criterion c: its own
// items, whose file matches the index, whose redaction did not fail, captured
// inside their attempt's window, by a tool rather than the model.
//
// Every item in the index for c is a candidate, not only those the model
// cites, so the model cannot leave out a failed check.
func ValidEvidence(c contract.Criterion, attempts []Attempt, idx Index) []contract.EvidenceItem {
	var valid []contract.EvidenceItem
	for _, it := range idx.Items {
		if it.CriterionID != c.ID || it.Source != "tool" {
			continue
		}
		if it.Redaction != contract.RedactionApplied && it.Redaction != contract.RedactionNotNeeded {
			continue
		}
		if f, ok := idx.Files[it.Path]; !ok || f.SHA256 != it.SHA256 || f.Size != it.Size {
			continue
		}
		if !insideAttempt(it, attempts) {
			continue
		}
		valid = append(valid, it)
	}
	return valid
}

// insideAttempt reports whether the item was captured inside the window of
// the attempt it names, ends included.
func insideAttempt(it contract.EvidenceItem, attempts []Attempt) bool {
	for _, a := range attempts {
		if a.Number == it.Attempt {
			return !it.CapturedAt.Before(a.Start) && !it.CapturedAt.After(a.End)
		}
	}
	return false
}

// Sufficient reports whether valid evidence holds the kinds a criterion's
// surface needs: for ui, a photo after the last action and a video or trace
// of at least one action; for api, a network item with a completed request;
// for cli, a log transcript. The network tools reach only the sandbox origin,
// so a completed request is a request to it.
func Sufficient(s contract.Surface, valid []contract.EvidenceItem) bool {
	has := func(match func(contract.EvidenceItem) bool) bool { return slices.ContainsFunc(valid, match) }
	switch s {
	case contract.SurfaceUI:
		return has(func(it contract.EvidenceItem) bool {
			return it.Kind == contract.EvidencePhoto && it.AfterLastAction != nil && *it.AfterLastAction
		}) && has(func(it contract.EvidenceItem) bool {
			return (it.Kind == contract.EvidenceVideo || it.Kind == contract.EvidenceTrace) &&
				it.Actions != nil && *it.Actions >= 1
		})
	case contract.SurfaceAPI:
		return has(func(it contract.EvidenceItem) bool {
			return it.Kind == contract.EvidenceNetwork && it.RequestsCompleted != nil && *it.RequestsCompleted >= 1
		})
	case contract.SurfaceCLI:
		return has(func(it contract.EvidenceItem) bool {
			return it.Kind == contract.EvidenceLog && it.Subkind == "transcript"
		})
	}
	return false
}

// CriterionInput is what the criterion rules read: the criterion, the
// model's proposal (empty when it made none) and the attempts that ran.
type CriterionInput struct {
	Criterion     contract.Criterion
	Proposed      contract.CriterionStatus
	Attempts      []Attempt
	OutcomeProven bool
}

// CriterionOutcome is a criterion's final status, the rule that decided it
// and the rule's reason code.
type CriterionOutcome struct {
	Status     contract.CriterionStatus
	Rule       Rule
	ReasonCode string
}

// CriterionRule applies rules C1 to C8 in order; the first that matches
// decides. Only a verified proposal can end verified.
//
// C2 reads the proposal. A failed check fails the criterion, unless the model
// saw it and still proposed verified: the model writes its own checks, so the
// check may be the thing that is wrong, and the rules cannot tell which. The
// criterion then ends unverified (check_disputed), never verified.
func CriterionRule(in CriterionInput, idx Index) CriterionOutcome {
	if len(in.Attempts) == 0 {
		return CriterionOutcome{contract.StatusUnverified, C1, "not_attempted"}
	}
	valid := ValidEvidence(in.Criterion, in.Attempts, idx)
	if slices.ContainsFunc(valid, func(it contract.EvidenceItem) bool {
		return it.Kind == contract.EvidenceCheck && it.Outcome == "fail"
	}) {
		if in.Proposed == contract.StatusVerified {
			return CriterionOutcome{contract.StatusUnverified, C2, "check_disputed"}
		}
		return CriterionOutcome{contract.StatusFailed, C2, "check_failed"}
	}
	switch in.Proposed {
	case contract.StatusFailed:
		if len(valid) > 0 {
			return CriterionOutcome{contract.StatusFailed, C3, "model_failed"}
		}
		return CriterionOutcome{contract.StatusUnverified, C4, "no_evidence"}
	case contract.StatusVerified:
		if !Sufficient(in.Criterion.Surface, valid) {
			return CriterionOutcome{contract.StatusUnverified, C5, "no_evidence"}
		}
		if !in.OutcomeProven {
			return CriterionOutcome{contract.StatusUnverified, C5, "missing_outcome_check"}
		}
		if lastAttempt(in.Attempts).RuntimeErrors {
			return CriterionOutcome{contract.StatusUnverified, C6, "runtime_errors"}
		}
		return CriterionOutcome{contract.StatusVerified, C7, "ok"}
	}
	return CriterionOutcome{contract.StatusUnverified, C8, "model_unverified"}
}

// lastAttempt is the attempt whose proposal stands: the highest number.
func lastAttempt(attempts []Attempt) Attempt {
	return slices.MaxFunc(attempts, func(a, b Attempt) int { return a.Number - b.Number })
}

// Summary is what the run rules read about one criterion.
type Summary struct {
	Status    contract.CriterionStatus
	Attempted bool
}

// RunInput is what the run rules read. Reason is why an earlier stage
// stopped the run, if one did: a V1 reason such as boot_failed, or the intake
// class (V2) when the runtime stages were skipped. FailOn defaults to high.
type RunInput struct {
	Reason   string
	Criteria []Summary
	Findings []contract.Finding
	FailOn   contract.Severity
}

// RunOutcome is the run's verdict, the rule that decided it and, for
// not_runnable and not_applicable, the reason.
type RunOutcome struct {
	Verdict contract.Verdict
	Rule    Rule
	Reason  string
}

// noCriteriaAttempted is V3's reason. A result re-checked by the post job
// carries it as input, so it is accepted there too.
const noCriteriaAttempted = "no_criteria_attempted"

func notRunnableReason(r string) bool {
	switch r {
	case "no_manifest", "manifest_invalid", "boot_failed", "no_model_credentials", "sandbox_unavailable":
		return true
	}
	return false
}

func notApplicableReason(r string) bool {
	switch r {
	case "docs_only", "config_only", "infra_only", "library_internal":
		return true
	}
	return false
}

// severityRank orders severities from info to critical; 0 means unknown.
func severityRank(s contract.Severity) int {
	switch s {
	case contract.SeverityInfo:
		return 1
	case contract.SeverityLow:
		return 2
	case contract.SeverityMedium:
		return 3
	case contract.SeverityHigh:
		return 4
	case contract.SeverityCritical:
		return 5
	}
	return 0
}

// RunRule applies rules V1 to V6 in order; the first that matches decides.
// Assumed criteria count like stated ones. It refuses input it cannot judge:
// an unknown reason or severity, or a no_criteria_attempted reason on a run
// that attempted a criterion.
func RunRule(in RunInput) (RunOutcome, error) {
	switch {
	case notRunnableReason(in.Reason):
		return RunOutcome{contract.VerdictNotRunnable, V1, in.Reason}, nil
	case notApplicableReason(in.Reason):
		return RunOutcome{contract.VerdictNotApplicable, V2, in.Reason}, nil
	case in.Reason != "" && in.Reason != noCriteriaAttempted:
		return RunOutcome{}, fmt.Errorf("verdict: unknown run reason %q", in.Reason)
	}
	attempted := slices.ContainsFunc(in.Criteria, func(s Summary) bool { return s.Attempted })
	if !attempted {
		return RunOutcome{contract.VerdictNotRunnable, V3, noCriteriaAttempted}, nil
	}
	if in.Reason == noCriteriaAttempted {
		return RunOutcome{}, fmt.Errorf("verdict: reason %s on a run that attempted a criterion", noCriteriaAttempted)
	}

	failOn := in.FailOn
	if failOn == "" {
		failOn = contract.SeverityHigh
	}
	floor := severityRank(failOn)
	if floor == 0 {
		return RunOutcome{}, fmt.Errorf("verdict: unknown gate.fail_on %q", failOn)
	}
	badFinding := false
	for _, f := range in.Findings {
		rank := severityRank(f.Severity)
		if rank == 0 {
			return RunOutcome{}, fmt.Errorf("verdict: finding %s has unknown severity %q", f.ID, f.Severity)
		}
		if f.Confirmed && rank >= floor {
			badFinding = true
		}
	}

	failed := slices.ContainsFunc(in.Criteria, func(s Summary) bool { return s.Status == contract.StatusFailed })
	if failed || badFinding {
		return RunOutcome{contract.VerdictFailed, V4, ""}, nil
	}
	allVerified := !slices.ContainsFunc(in.Criteria, func(s Summary) bool { return s.Status != contract.StatusVerified })
	if allVerified {
		return RunOutcome{contract.VerdictVerified, V5, ""}, nil
	}
	return RunOutcome{contract.VerdictPartiallyVerified, V6, ""}, nil
}

// Partial is gate.partial: whether partially_verified fails the gate.
type Partial string

// The gate.partial values. The empty value means the default, fail.
const (
	PartialFail Partial = "fail"
	PartialPass Partial = "pass"
)

// Gate maps a verdict to the CLI exit code, the GitHub check run conclusion
// and the commit status. Exit code 3 is never a verdict: it means the tool
// itself failed.
func Gate(v contract.Verdict, partial Partial) (contract.Gate, error) {
	if partial != "" && partial != PartialFail && partial != PartialPass {
		return contract.Gate{}, fmt.Errorf("verdict: unknown gate.partial %q", partial)
	}
	switch v {
	case contract.VerdictVerified:
		return contract.Gate{ExitCode: 0, CheckConclusion: "success", CommitStatus: "success"}, nil
	case contract.VerdictNotApplicable:
		return contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"}, nil
	case contract.VerdictPartiallyVerified:
		if partial == PartialPass {
			return contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"}, nil
		}
		return contract.Gate{ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"}, nil
	case contract.VerdictFailed:
		return contract.Gate{ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"}, nil
	case contract.VerdictNotRunnable:
		return contract.Gate{ExitCode: 2, CheckConclusion: "action_required", CommitStatus: "error"}, nil
	}
	return contract.Gate{}, fmt.Errorf("verdict: unknown verdict %q", v)
}
