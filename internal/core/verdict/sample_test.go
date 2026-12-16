package verdict

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// sampleWindows are the attempt windows of the sample report's criteria.
// examples/contract/run-events.ndjson records ac-1's attempt (09:05:32 to
// 09:06:14); the others are not in that excerpt, so their windows sit around
// the evidence each attempt recorded.
func sampleWindows() map[string][2]string {
	return map[string][2]string{
		"ac-1": {"2026-12-14T09:05:32Z", "2026-12-14T09:06:14Z"},
		"ac-2": {"2026-12-14T09:06:15Z", "2026-12-14T09:07:08Z"},
		"ac-3": {"2026-12-14T09:07:09Z", "2026-12-14T09:07:31Z"},
		"ac-4": {"2026-12-14T09:07:32Z", "2026-12-14T09:07:52Z"},
		"ac-5": {"2026-12-14T09:07:53Z", "2026-12-14T09:08:36Z"},
	}
}

// TestSampleReportComesOutUnchanged re-runs the rules over
// examples/report, measuring every evidence file, and requires the statuses,
// rules, verdict and gate the report publishes.
func TestSampleReportComesOutUnchanged(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "examples", "report")
	var result contract.Result
	readJSON(t, filepath.Join(dir, "report.json"), &result)
	var evidence contract.EvidenceIndex
	readJSON(t, filepath.Join(dir, "evidence", "evidence.json"), &evidence)

	idx := Index{Items: evidence.Items, Files: map[string]File{}}
	for _, it := range evidence.Items {
		data, err := os.ReadFile(filepath.Join(dir, "evidence", filepath.FromSlash(it.Path)))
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
		var attempts []Attempt
		if w, ok := sampleWindows()[cr.Criterion.ID]; ok && cr.Attempts > 0 {
			attempts = []Attempt{{Number: 1, Start: parseTime(t, w[0]), End: parseTime(t, w[1])}}
		}
		got := CriterionRule(CriterionInput{Criterion: cr.Criterion, Proposed: cr.ProposedStatus, Attempts: attempts}, idx)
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

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}
