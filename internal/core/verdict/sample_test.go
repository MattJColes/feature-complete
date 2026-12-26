package verdict

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

// TestSampleReportComesOutUnchanged re-runs the rules over
// examples/report, measuring every evidence file, and requires the statuses,
// rules, verdict and gate the report publishes.
func TestSampleReportComesOutUnchanged(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "examples", "report")
	var req contract.Request
	readJSON(t, filepath.Join(dir, "..", "contract", "run-request.json"), &req)
	root, err := os.OpenRoot(filepath.Join(dir, "evidence"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var result contract.Result
	readJSON(t, filepath.Join(dir, "report.json"), &result)
	var evidence contract.EvidenceIndex
	readJSON(t, filepath.Join(dir, "evidence", "evidence.json"), &evidence)

	idx := Index{Items: evidence.Items, Files: map[string]File{}}
	for _, it := range evidence.Items {
		data, err := root.ReadFile(filepath.FromSlash(it.Path))
		if err != nil {
			t.Fatalf("read %s: %v", it.Path, err)
		}
		sum := sha256.Sum256(data)
		idx.Files[it.Path] = File{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}
	}

	if result.RulesVersion != RulesVersion {
		t.Fatalf("the sample uses rules_version %d, this package is %d", result.RulesVersion, RulesVersion)
	}
	var summaries []Summary
	for _, cr := range result.Criteria {
		if len(cr.AttemptWindows) != 1 || cr.Attempts != 1 {
			t.Fatalf("%s: expected one recorded sample attempt", cr.Criterion.ID)
		}
		w := cr.AttemptWindows[0]
		attempts := []Attempt{{Number: w.Number, Start: w.StartedAt, End: w.FinishedAt}}
		valid := ValidEvidence(cr.Criterion, attempts, idx)
		proven, err := evidencefacts.VerifyOutcome(root, cr.Criterion, w, req.Manifest.App.BaseURL, valid)
		if err != nil {
			t.Fatalf("%s: replay outcome: %v", cr.Criterion.ID, err)
		}
		got := CriterionRule(CriterionInput{
			Criterion: cr.Criterion, Proposed: cr.ProposedStatus, Attempts: attempts, OutcomeProven: proven,
		}, idx)
		want := CriterionOutcome{Status: cr.Status, Rule: Rule(cr.Rule), ReasonCode: cr.ReasonCode}
		if got != want {
			t.Errorf("%s: rules give %+v, the report says %+v", cr.Criterion.ID, got, want)
		}
		summaries = append(summaries, Summary{Status: got.Status, Attempted: len(attempts) > 0})
	}

	run, err := RunRule(RunInput{Reason: result.Reason, Criteria: summaries, Findings: result.Findings, FailOn: contract.SeverityHigh})
	if err != nil {
		t.Fatalf("RunRule: %v", err)
	}
	if run.Verdict != result.Verdict || string(run.Rule) != result.VerdictRule || run.Reason != result.Reason {
		t.Errorf("rules give %+v, the report says %s by %s (reason %q)", run, result.Verdict, result.VerdictRule, result.Reason)
	}
	gate, err := Gate(run.Verdict, PartialFail)
	if err != nil {
		t.Fatalf("Gate: %v", err)
	}
	if gate != result.Gate {
		t.Errorf("gate %+v, the report says %+v", gate, result.Gate)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}
