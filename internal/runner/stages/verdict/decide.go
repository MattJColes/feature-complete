package verdict

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	rules "github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// evidenceIndexPath is where the result says the index is, relative to the
// run directory.
const evidenceIndexPath = "evidence/evidence.json"

// AttemptRun is the attempt whose proposal stands for a criterion.
type AttemptRun struct {
	// Number is the attempt's number. Earlier attempts went stale; their
	// evidence is outside this one's window, so it does not count.
	Number int
	// Count is how many attempts were started, stale ones included.
	Count      int
	Start, End time.Time
	// Proposed is the model's proposal, empty when it made none.
	Proposed  contract.CriterionStatus
	Reasoning string
	// Interrupted names unsafe tool calls a crash cut off.
	Interrupted []string
	// NoVideo is true when the attempt has no MP4 or preview because
	// ffmpeg is missing.
	NoVideo bool
}

// CriterionRun is one criterion as the exercise stage left it.
type CriterionRun struct {
	Criterion contract.Criterion
	// Attempt is nil when the criterion was never started.
	Attempt *AttemptRun
}

// Input is what the verdict stage reads.
type Input struct {
	Request               contract.Request
	RunnerVersion         string
	StartedAt, FinishedAt time.Time
	Resumed               *int
	// Reason is why an earlier stage stopped the run: a not_runnable
	// reason such as boot_failed, or the intake class for not_applicable.
	Reason   string
	Criteria []CriterionRun
	// Findings come from every stage, in stage order. They are numbered
	// again from f-1.
	Findings []contract.Finding
	Tests    *contract.Tests
	Sweep    *contract.Sweep
	Warnings []contract.Warning
	Usage    *contract.Usage
	// BudgetExhausted says why the run stopped starting new work, if it
	// did.
	BudgetExhausted string
	// Index is the evidence index, and EvidenceDir the folder it indexes.
	Index       contract.EvidenceIndex
	EvidenceDir string
	// Redact redacts the model's reasoning with the run's known secrets,
	// such as the evidence writer's Redact. Nil applies the pattern rules
	// only.
	Redact func(string) string
}

// Decide measures the evidence, applies the criterion rules to each
// criterion and the run rules to the run, and builds run-result.json. The
// model's proposals and reasoning are inputs; only the rules decide.
func Decide(in Input) (contract.Result, error) {
	root, err := os.OpenRoot(in.EvidenceDir)
	if err != nil {
		return contract.Result{}, fmt.Errorf("verdict: evidence folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	files, err := measure(root, in.Index.Items)
	if err != nil {
		return contract.Result{}, fmt.Errorf("verdict: %w", err)
	}
	idx := rules.Index{Items: in.Index.Items, Files: files}
	m := in.Request.Manifest
	lock := &browser.Lock{}
	if !m.CLIOnly() {
		lock, err = browser.NewLock(m.App.BaseURL, m.App.ExtraOrigins)
		if err != nil {
			return contract.Result{}, fmt.Errorf("verdict: %w", err)
		}
	}

	runs := slices.Clone(in.Criteria)
	slices.SortStableFunc(runs, func(a, b CriterionRun) int { return cmp.Compare(a.Criterion.Number, b.Criterion.Number) })
	criteria := make([]contract.CriterionResult, 0, len(runs))
	summaries := make([]rules.Summary, 0, len(runs))
	warnings := slices.Clone(in.Warnings)
	var notAttempted, noVideo []string
	for _, cr := range runs {
		res, err := decideCriterion(root, lock, idx, cr, m.App.BaseURL, in.Redact)
		if err != nil {
			return contract.Result{}, err
		}
		criteria = append(criteria, res)
		summaries = append(summaries, rules.Summary{Status: res.Status, Attempted: cr.Attempt != nil})
		if cr.Attempt != nil && cr.Attempt.NoVideo {
			noVideo = append(noVideo, cr.Criterion.ID)
		}
		if cr.Attempt == nil {
			notAttempted = append(notAttempted, cr.Criterion.ID)
		} else if len(cr.Attempt.Interrupted) > 0 {
			warnings = append(warnings, contract.Warning{Code: "interrupted_tool", Message: fmt.Sprintf(
				"A crash cut off %s's %s, which are not replay-safe, so they were not repeated.",
				cr.Criterion.ID, andList(cr.Attempt.Interrupted))})
		}
	}
	var marks synthesisMarks
	outside, refusedHosts, err := outsideCalls(root, in.Index.Items, files, in.Request.Change, &marks)
	if err != nil {
		return contract.Result{}, fmt.Errorf("verdict: %w", err)
	}
	warnings = marks.apply(criteria, warnings)
	if w, ok := RefusedWarning(refusedHosts); ok {
		warnings = append(warnings, w)
	}
	if w, ok := RedactionWarning(in.Index.Items); ok {
		warnings = append(warnings, w)
	}
	if w, ok := DroppedWarning(in.Index.Dropped); ok {
		warnings = append(warnings, w)
	}
	if len(noVideo) > 0 {
		subject := "the attempt at " + noVideo[0] + " has"
		if len(noVideo) > 1 {
			subject = "the attempts at " + andList(noVideo) + " have"
		}
		warnings = append(warnings, contract.Warning{Code: "evidence_dropped", Message: "ffmpeg is not installed, so " + subject +
			" no MP4 video or preview. Their photos, trace and HAR are still evidence."})
	}
	if in.BudgetExhausted != "" {
		msg := sentence(in.BudgetExhausted) + "."
		switch len(notAttempted) {
		case 0:
		case 1:
			msg += fmt.Sprintf(" Criterion %s was not attempted.", notAttempted[0])
		default:
			msg += fmt.Sprintf(" Criteria %s were not attempted.", andList(notAttempted))
		}
		warnings = append(warnings, contract.Warning{Code: "budget_exhausted", Message: msg})
	}

	findings := slices.Clone(in.Findings)
	if findings == nil {
		findings = []contract.Finding{}
	}
	for i := range findings {
		findings[i].ID = fmt.Sprintf("f-%d", i+1)
	}
	run, err := rules.RunRule(rules.RunInput{Reason: in.Reason, Criteria: summaries, Findings: findings, FailOn: m.FailOn()})
	if err != nil {
		return contract.Result{}, fmt.Errorf("verdict: %w", err)
	}
	gate, err := rules.Gate(run.Verdict, rules.Partial(m.Partial()))
	if err != nil {
		return contract.Result{}, fmt.Errorf("verdict: %w", err)
	}

	return contract.Result{
		ContractVersion: contract.Version,
		RulesVersion:    rules.RulesVersion,
		RunKey:          in.Request.RunKey,
		RunnerVersion:   in.RunnerVersion,
		StartedAt:       in.StartedAt.UTC(),
		FinishedAt:      in.FinishedAt.UTC(),
		Resumed:         in.Resumed,
		Verdict:         run.Verdict,
		VerdictRule:     string(run.Rule),
		Reason:          run.Reason,
		Gate:            gate,
		Model:           resultModel(in.Request),
		Criteria:        criteria,
		Findings:        findings,
		Tests:           in.Tests,
		Sweep:           in.Sweep,
		Usage:           in.Usage,
		OutsideCalls:    outside,
		Warnings:        warnings,
		EvidenceIndex:   evidenceIndexPath,
	}, nil
}

// decideCriterion gathers one criterion's facts and applies C1 to C8.
func decideCriterion(root *os.Root, lock *browser.Lock, idx rules.Index, cr CriterionRun, baseURL string, redactFn func(string) string) (contract.CriterionResult, error) {
	c := cr.Criterion
	res := contract.CriterionResult{Criterion: c, EvidenceIDs: []string{}}
	var attempts []rules.Attempt
	var proven bool
	if a := cr.Attempt; a != nil {
		var mine []contract.EvidenceItem
		for _, it := range idx.Items {
			// A file that is gone does not count, and has nothing to scan.
			if _, ok := idx.Files[it.Path]; ok && it.CriterionID == c.ID && it.Attempt == a.Number {
				mine = append(mine, it)
			}
		}
		errs, err := runtimeErrors(root, lock, mine)
		if err != nil {
			return res, fmt.Errorf("verdict: %s attempt %d: %w", c.ID, a.Number, err)
		}
		attempts = []rules.Attempt{{Number: a.Number, Start: a.Start, End: a.End}}
		// Inspect every file above, but only valid evidence can affect C6.
		valid := rules.ValidEvidence(c, attempts, idx)
		for _, it := range valid {
			res.EvidenceIDs = append(res.EvidenceIDs, it.ID)
			if errs[it.ID] {
				attempts[0].RuntimeErrors = true
			}
		}
		res.ProposedStatus = a.Proposed
		res.Reasoning = redactWith(redactFn, a.Reasoning)
		res.Attempts = max(a.Count, 1)
		res.AttemptWindows = []contract.AttemptWindow{{Number: a.Number, StartedAt: a.Start, FinishedAt: a.End}}
		proven, err = evidencefacts.VerifyOutcome(root, c, res.AttemptWindows[0], baseURL, valid)
		if err != nil {
			return res, fmt.Errorf("verdict: %s attempt %d: verify outcome: %w", c.ID, a.Number, err)
		}
	}
	out := rules.CriterionRule(rules.CriterionInput{Criterion: c, Proposed: res.ProposedStatus, Attempts: attempts, OutcomeProven: proven}, idx)
	res.Status, res.Rule, res.ReasonCode = out.Status, string(out.Rule), out.ReasonCode
	return res, nil
}

// resultModel names the models that answered: the request's choice after
// flags, else the manifest's.
func resultModel(req contract.Request) *contract.ResultModel {
	switch {
	case req.Model != nil && req.Model.Provider != "":
		return &contract.ResultModel{Provider: req.Model.Provider, Model: req.Model.Model, TriageModel: req.Model.TriageModel}
	case req.Manifest.Model != nil && req.Manifest.Model.Provider != "":
		mc := req.Manifest.Model
		return &contract.ResultModel{Provider: mc.Provider, Model: mc.Model, TriageModel: mc.TriageModel}
	}
	return nil
}

// andList joins names as "a", "a and b" or "a, b and c".
func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// RedactionWarning names the items whose redaction failed. Their files were
// removed, and the rules never count them.
func RedactionWarning(items []contract.EvidenceItem) (contract.Warning, bool) {
	var failed []string
	for _, it := range items {
		if it.Redaction == contract.RedactionFailed {
			failed = append(failed, it.ID+" ("+it.Path+")")
		}
	}
	switch len(failed) {
	case 0:
		return contract.Warning{}, false
	case 1:
		return contract.Warning{Code: "redaction_failed", Message: "Redaction failed for " + failed[0] +
			", so its file was removed and it counts for nothing."}, true
	default:
		return contract.Warning{Code: "redaction_failed", Message: "Redaction failed for " + andList(failed) +
			", so their files were removed and they count for nothing."}, true
	}
}

// DroppedWarning names each file left out of the evidence for size, with
// its size and the cap it broke. The rules never count them.
func DroppedWarning(dropped []contract.DroppedEvidence) (contract.Warning, bool) {
	names := make([]string, 0, len(dropped))
	for _, d := range dropped {
		names = append(names, fmt.Sprintf("%s (%s, over its cap of %s)", d.Path, sizeOf(d.Size), sizeOf(d.Cap)))
	}
	switch len(names) {
	case 0:
		return contract.Warning{}, false
	case 1:
		return contract.Warning{Code: "evidence_dropped", Message: names[0] +
			" was left out of the evidence, so it counts for nothing."}, true
	default:
		return contract.Warning{Code: "evidence_dropped", Message: andList(names) +
			" were left out of the evidence, so they count for nothing."}, true
	}
}

// sizeOf is a size in MB from 1 MB up, as the caps are given, else in bytes.
func sizeOf(n int64) string {
	const mb = 1 << 20
	switch {
	case n >= mb && n%mb == 0:
		return fmt.Sprintf("%d MB", n/mb)
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	default:
		return fmt.Sprintf("%d bytes", n)
	}
}

// redactWith redacts s with fn, or with the pattern rules alone when fn is
// nil.
func redactWith(fn func(string) string, s string) string {
	if fn == nil {
		return redact.Redact(s, nil)
	}
	return fn(s)
}

// sentence capitalises the first letter of s.
func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
