package artifact

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/comment"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/core/evidencelimits"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
)

// Gate comes from the base branch. Allows checks the sandbox origins.
type Gate struct {
	FailOn  contract.Severity
	Partial verdict.Partial
	Allows  func(string) bool
	BaseURL string
}

// Trusted renders the independently checked verdict, never the supplied reports.
type Trusted struct {
	correction *Bundle
	result     contract.Result
	index      contract.EvidenceIndex
}

// Markdown builds the summary with the host's links and size limit.
func (t *Trusted) Markdown(o render.MarkdownOptions) string {
	return render.Markdown(t.result, t.index, o)
}

// HTML builds a fresh offline report.
func (t *Trusted) HTML(o render.HTMLOptions) ([]byte, error) {
	return render.HTML(t.result, t.index, o)
}

// ValidationNotice is the only comment allowed on a refusal.
func ValidationNotice(err error) string {
	if err == nil {
		return ""
	}
	msg := comment.Prose(comment.DefangFences(comment.StripMarkers(redact.Redact(err.Error(), nil))))
	if len(msg) > 256 {
		msg = strings.ToValidUTF8(msg[:256], "") + "…"
	}
	return "feature-complete could not validate the run. " + msg
}

// Recheck replays the criterion, run and gate rules over measured evidence.
func Recheck(b *Bundle, gate Gate) (*Trusted, error) {
	if b == nil || b.dir == "" {
		return nil, fmt.Errorf("missing opened bundle")
	}
	r := b.Result
	if r.RulesVersion != verdict.RulesVersion {
		return nil, fmt.Errorf("unsupported rules_version %d", r.RulesVersion)
	}
	root, err := os.OpenRoot(b.dir)
	if err != nil {
		return nil, fmt.Errorf("open bundle: %w", err)
	}
	defer root.Close()
	facts, err := measure(root, b, gate)
	if err != nil {
		return nil, err
	}
	evidence, err := root.OpenRoot("evidence")
	if err != nil {
		return nil, fmt.Errorf("open evidence: %w", err)
	}
	defer evidence.Close()
	if err := checkProbeFindings(r, facts.probe); err != nil {
		return nil, fmt.Errorf("runner %s: %w", r.RunnerVersion, err)
	}
	if err := checkMutation(r, facts.mutation, facts.mutationID); err != nil {
		return nil, fmt.Errorf("runner %s: %w", r.RunnerVersion, err)
	}
	in := verdict.RunInput{Reason: r.Reason, Findings: r.Findings, FailOn: gate.FailOn}
	seen := make(map[string]bool)
	for _, cr := range r.Criteria {
		id := cr.Criterion.ID
		if seen[id] {
			return nil, fmt.Errorf("duplicate criterion %s", id)
		}
		seen[id] = true
		if err := facts.check(evidence, cr, gate.BaseURL); err != nil {
			return nil, fmt.Errorf("runner %s, %s: %w", r.RunnerVersion, id, err)
		}
		in.Criteria = append(in.Criteria, verdict.Summary{Status: cr.Status, Attempted: cr.Attempts > 0})
	}
	run, err := verdict.RunRule(in)
	if err != nil {
		return nil, fmt.Errorf("check run verdict: %w", err)
	}
	if run.Verdict == contract.VerdictNotApplicable && slices.ContainsFunc(in.Criteria, func(c verdict.Summary) bool { return c.Attempted }) {
		return nil, fmt.Errorf("not_applicable conflicts with attempted criteria")
	}
	if run.Verdict == contract.VerdictNotRunnable && run.Rule == verdict.V1 && slices.ContainsFunc(in.Criteria, func(c verdict.Summary) bool { return c.Attempted }) {
		return nil, fmt.Errorf("not_runnable conflicts with attempted criteria")
	}
	if run.Verdict != r.Verdict || string(run.Rule) != r.VerdictRule || run.Reason != r.Reason {
		return nil, fmt.Errorf("verdict mismatch: expected %s by %s", run.Verdict, run.Rule)
	}
	want, err := verdict.Gate(run.Verdict, gate.Partial)
	if err != nil {
		return nil, fmt.Errorf("check gate: %w", err)
	}
	if want != r.Gate {
		return nil, fmt.Errorf("gate mismatch for %s", run.Verdict)
	}
	return trustedCopy(r, b.Index)
}

type measured struct {
	index   verdict.Index
	runtime map[string]bool
	probe   map[string]contract.FindingRoute
	// mutation is the mutation record, if the bundle has one.
	mutation   *mutationRecord
	mutationID string
}

func measure(root *os.Root, b *Bundle, gate Gate) (measured, error) {
	var m measured
	caps := evidencelimits.DefaultCaps()
	files, err := inventory(root, caps.Bundle, b.local)
	if err != nil {
		return m, err
	}
	m.index = verdict.Index{Items: b.Index.Items, Files: make(map[string]verdict.File)}
	m.runtime = make(map[string]bool)
	m.probe = make(map[string]contract.FindingRoute)
	for _, it := range b.Index.Items {
		if it.Redaction == contract.RedactionFailed {
			// The runner keeps no file for it; there is nothing to measure.
			continue
		}
		data, err := read(root, files, "evidence/"+it.Path, caps.For(it.Kind))
		if err != nil {
			return m, err
		}
		sum := sha256.Sum256(data)
		file := verdict.File{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}
		if file.SHA256 != it.SHA256 || file.Size != it.Size {
			return m, fmt.Errorf("%s: evidence changed after validation", it.ID)
		}
		m.index.Files[it.Path] = file
		if err := checkRedaction(data, it.MediaType); err != nil {
			return m, fmt.Errorf("%s: %w", it.ID, err)
		}
		if isMutationRecord(it) {
			if m.mutation != nil {
				return m, fmt.Errorf("%s: a second mutation record", it.ID)
			}
			if m.mutation, err = readMutationRecord(data); err != nil {
				return m, fmt.Errorf("%s: %w", it.ID, err)
			}
			m.mutationID = it.ID
		}
		if it.Stage == contract.StageProbe && it.Source == "tool" {
			route, err := probeRoute(it, data, gate)
			if err != nil {
				return m, fmt.Errorf("%s: %w", it.ID, err)
			}
			m.probe[it.ID] = route
		}
		if it.CriterionID != "" {
			if err := checkFacts(it, data, gate); err != nil {
				return m, fmt.Errorf("%s: %w", it.ID, err)
			}
		}
		if it.CriterionID == "" || !evidencefacts.RecordsRuntime(it) {
			continue
		}
		failures, err := evidencefacts.RuntimeErrors(bytes.NewReader(data), it, gate.Allows)
		if err != nil {
			return m, fmt.Errorf("%s: %w", it.ID, err)
		}
		m.runtime[it.ID] = len(failures) > 0
	}
	return m, nil
}

func (m measured) check(root *os.Root, cr contract.CriterionResult, baseURL string) error {
	var attempts []verdict.Attempt
	if cr.Attempts > 0 {
		if len(cr.AttemptWindows) != 1 {
			return fmt.Errorf("expected one standing attempt in attempt_windows")
		}
		w := cr.AttemptWindows[0]
		if w.Number != cr.Attempts || w.StartedAt.After(w.FinishedAt) {
			return fmt.Errorf("invalid standing attempt window")
		}
		attempts = []verdict.Attempt{{Number: w.Number, Start: w.StartedAt, End: w.FinishedAt}}
	} else if len(cr.AttemptWindows) != 0 {
		return fmt.Errorf("unexpected attempt_windows")
	}
	var ids []string
	valid := verdict.ValidEvidence(cr.Criterion, attempts, m.index)
	for _, it := range valid {
		ids = append(ids, it.ID)
		if m.runtime[it.ID] {
			attempts[0].RuntimeErrors = true
		}
	}
	input := verdict.CriterionInput{Criterion: cr.Criterion, Proposed: cr.ProposedStatus, Attempts: attempts}
	if len(attempts) > 0 {
		proven, err := evidencefacts.VerifyOutcome(root, cr.Criterion, cr.AttemptWindows[0], baseURL, valid)
		if err != nil {
			return fmt.Errorf("verify outcome: %w", err)
		}
		input.OutcomeProven = proven
	}
	out := verdict.CriterionRule(input, m.index)
	if out.Status != cr.Status || string(out.Rule) != cr.Rule || out.ReasonCode != cr.ReasonCode {
		return fmt.Errorf("expected %s by %s (%s)", out.Status, out.Rule, out.ReasonCode)
	}
	if !slices.Equal(ids, cr.EvidenceIDs) {
		return fmt.Errorf("evidence IDs differ from the attempt")
	}
	return nil
}
