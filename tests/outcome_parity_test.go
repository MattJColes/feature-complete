package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	stage "github.com/MattJColes/feature-complete/internal/runner/stages/verdict"
)

type observation struct {
	name                 string
	surface              contract.Surface
	want                 contract.Expectation
	format, right, wrong string
}

func TestOutcomeParityAcrossTheArtifactBoundary(t *testing.T) {
	for _, o := range []observation{
		{"UI", contract.SurfaceUI, contract.Expectation{Kind: "browser_property", Role: "option", Name: "Blue", Property: "selected", Equals: new("true")},
			`{"role":"option","name":"Blue","property":"selected","value":"%s"}`, "true", "false"},
		{"HTTP", contract.SurfaceAPI, contract.Expectation{Kind: "exchange", Method: "GET", Path: "/invoice", Contains: "settled"},
			`{"request":{"method":"GET","url":"http://app:3000/invoice"},"response":{"status":200,"body":"%s"}}`, "settled", "pending"},
		{"CLI", contract.SurfaceCLI, contract.Expectation{Kind: "transcript", Contains: "3 rows"}, "$ export --expect \"3 rows\"\n%s\n[exit 0]\n", "3 rows", "0 rows"},
		{"worker", contract.SurfaceCLI, contract.Expectation{Kind: "transcript", Contains: "job 7 completed"}, "$ jobs\n%s\n[exit 0]\n", "job 7 completed", "job 7 queued"},
	} {
		for _, tc := range []struct {
			rule, reason, output, asserted string
			proposed, status               contract.CriterionStatus
		}{
			{"C7", "ok", o.right, o.right, contract.StatusVerified, contract.StatusVerified},
			{"C5", "missing_outcome_check", o.wrong, o.wrong, contract.StatusVerified, contract.StatusUnverified},
			{"C2", "check_disputed", o.wrong, o.right, contract.StatusVerified, contract.StatusUnverified},
			{"C2", "check_failed", o.wrong, o.right, contract.StatusFailed, contract.StatusFailed},
		} {
			t.Run(o.name+"/"+tc.reason, func(t *testing.T) {
				dir := t.TempDir()
				result := o.decide(t, dir, tc.output, tc.asserted, tc.proposed)
				got := result.Criteria[0]
				if got.Rule != tc.rule || got.Status != tc.status || got.ReasonCode != tc.reason {
					t.Fatalf("runner: got %s/%s/%s", got.Rule, got.Status, got.ReasonCode)
				}
				data, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "run-result.json"), data, 0o600); err != nil {
					t.Fatal(err)
				}
				bundle, err := artifact.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				gate := artifact.Gate{BaseURL: "http://app:3000", FailOn: contract.SeverityHigh, Partial: verdict.PartialFail}
				if _, err := artifact.Recheck(bundle, gate); err != nil {
					t.Fatalf("host disagrees: %v", err)
				}
			})
		}
	}
}

func (o observation) decide(t *testing.T, dir, output, asserted string, proposed contract.CriterionStatus) contract.Result {
	t.Helper()
	var req contract.Request
	readJSON(t, "../examples/contract/run-request.json", &req)
	evidence := filepath.Join(dir, "evidence")
	w, err := capture.NewWriter(evidence, req.RunKey, nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	start := time.Now().UTC()
	o.capture(t, w, req.Manifest.App.BaseURL, output, asserted)
	if err := w.Commit(w.Index().Items); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteIndex(); err != nil {
		t.Fatal(err)
	}
	end := time.Now().UTC()
	c := contract.Criterion{
		ID: "ac-1", Number: 1, Surface: o.surface, Given: "a member", When: "they act", Then: o.right,
		Source: "stated", Risk: "medium", Quote: o.right, Expected: &o.want,
	}
	attempt := &stage.AttemptRun{Number: 1, Count: 1, Start: start, End: end, Proposed: proposed, Reasoning: "Checked the observation."}
	result, err := stage.Decide(stage.Input{
		Request: req, RunnerVersion: "0.1.0-test", StartedAt: start, FinishedAt: end,
		Index: w.Index(), EvidenceDir: evidence, Criteria: []stage.CriterionRun{{Criterion: c, Attempt: attempt}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (o observation) capture(t *testing.T, w *capture.Writer, baseURL, output, asserted string) {
	t.Helper()
	write := func(name string, data []byte, m capture.Meta) contract.EvidenceItem {
		t.Helper()
		m.Stage, m.CriterionID, m.Attempt, m.Source, m.Alt = contract.StageExercise, "ac-1", 1, capture.SourceTool, name
		it, err := w.Write(t.Context(), "ac-1/a1/"+name, data, m)
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	data := []byte(fmt.Sprintf(o.format, output))
	meta := capture.Meta{Kind: contract.EvidenceLog, Subkind: o.want.Kind, Tool: "shell", MediaType: "text/plain"}
	name := "transcript.txt"
	switch o.surface {
	case contract.SurfaceUI:
		// Use the public example for the independent interaction requirement.
		const sample = "../examples/report/evidence/"
		var index contract.EvidenceIndex
		readJSON(t, sample+"evidence.json", &index)
		for _, it := range index.Items {
			if it.Path != "ac-1/a1/trace.zip" && it.Path != "ac-1/a1/final-photo.png" {
				continue
			}
			raw, err := os.ReadFile(sample + it.Path)
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Base(it.Path), raw, capture.Meta{
				Kind: it.Kind, Tool: it.Tool, MediaType: it.MediaType,
				Actions: it.Actions, AfterLastAction: it.AfterLastAction,
			})
		}
		meta.Tool, meta.MediaType, name = "browser", "application/json", "property.json"
	case contract.SurfaceAPI:
		meta.Kind, meta.Tool, meta.MediaType, meta.RequestsCompleted, name = contract.EvidenceNetwork, "http", "application/json", new(1), "exchange.json"
	}
	target := write(name, data, meta)
	assertion := evidencefacts.Assertion{EvidenceID: target.ID, Contains: asserted}
	if o.surface == contract.SurfaceUI {
		assertion.Contains, assertion.Equals = "", new(asserted)
	}
	record, err := assertion.Evaluate(target, data, o.surface, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write("check.json", raw, capture.Meta{Kind: contract.EvidenceCheck, MediaType: "application/json", Tool: "check", Outcome: record.Outcome})
}
