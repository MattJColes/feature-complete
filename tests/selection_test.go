package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

func TestHostRechecksChangedMiddleCriterionAndRetainedProof(t *testing.T) {
	parentDir := t.TempDir()
	parent := runCorrection(t, parentDir, nil)
	if parent.Result.Criteria[1].Status != contract.StatusUnverified {
		t.Fatal("expected the original second criterion to lack a matching check")
	}
	childDir := t.TempDir()
	sel := &run.Selection{
		Numbers:  []int{2},
		Retained: []contract.CriterionResult{parent.Result.Criteria[0], parent.Result.Criteria[2]},
	}
	src, err := os.OpenRoot(parentDir)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenRoot(childDir)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	for _, it := range parent.Index.Items {
		if it.CriterionID == "ac-2" {
			continue
		}
		path := "evidence/" + it.Path
		data, err := src.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := dst.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := dst.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		sel.Items = append(sel.Items, it)
	}
	child := runCorrection(t, childDir, sel)
	for _, i := range []int{0, 2} {
		if !reflect.DeepEqual(child.Result.Criteria[i], parent.Result.Criteria[i]) {
			t.Errorf("criterion %d changed", i+1)
		}
	}
	if len(sel.Items) != 4 || len(child.Index.Items) != 6 {
		t.Fatalf("retained %d, combined %d", len(sel.Items), len(child.Index.Items))
	}
	for _, old := range sel.Items {
		if !slices.ContainsFunc(child.Index.Items, func(it contract.EvidenceItem) bool { return reflect.DeepEqual(it, old) }) {
			t.Errorf("missing original %s with hash %s", old.ID, old.SHA256)
		}
	}
	changed := child.Result.Criteria[1]
	if changed.Criterion.Then != "2 rows" || changed.Status != contract.StatusVerified || len(changed.AttemptWindows) != 1 ||
		changed.AttemptWindows[0].StartedAt.Before(child.Result.StartedAt) || child.Result.Verdict != contract.VerdictVerified {
		t.Fatalf("correction did not verify: %+v", child.Result)
	}
}

func runCorrection(t *testing.T, dir string, sel *run.Selection) *artifact.Bundle {
	t.Helper()
	var req contract.Request
	readJSON(t, "../examples/contract/run-request.json", &req)
	req.Workspace = contract.Workspace{Dir: dir, EvidenceDir: "evidence"}
	w, err := capture.NewWriter(filepath.Join(dir, "evidence"), req.RunKey, nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s := &correctionStages{w: w, edited: sel != nil}
	r := run.New(run.Deps{
		Request: req, Selection: sel, Stages: s, Evidence: w,
		Events: run.NewStream(io.Discard, req.RunKey, time.Now), RunnerVersion: "0.1.0-test",
	})
	if _, err := r.Run(t.Context(), runtime.NewMemory(r.Workflows())); err != nil {
		t.Fatal(err)
	}
	want := []int{1, 2, 3}
	if sel != nil {
		want = sel.Numbers
	}
	if !slices.Equal(s.ran, want) {
		t.Fatalf("ran %v, want %v", s.ran, want)
	}
	bundle, err := artifact.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	gate := artifact.Gate{BaseURL: req.Manifest.App.BaseURL, FailOn: req.Manifest.FailOn(), Partial: verdict.Partial(req.Manifest.Partial())}
	if _, err := artifact.Recheck(bundle, gate); err != nil {
		t.Fatalf("host disagrees: %v", err)
	}
	return bundle
}

// Only sandbox and model interactions are scripted. The second export always
// produces two rows, even when the original intent expects nine.
type correctionStages struct {
	w      *capture.Writer
	edited bool
	ran    []int
}

func (s *correctionStages) Intent(ctx context.Context, events intent.Emitter) (intent.Outcome, error) {
	out := intent.Outcome{Class: intent.Runtime}
	for n := 1; n <= 3; n++ {
		expected := fmt.Sprintf("%d rows", n)
		if n == 2 && !s.edited {
			expected = "9 rows"
		}
		c := contract.Criterion{
			ID: fmt.Sprintf("ac-%d", n), Number: n, Surface: contract.SurfaceCLI,
			Given: "a member", When: fmt.Sprintf("export %d", n), Then: expected,
			Source: "stated", Risk: "medium", Quote: expected,
			Expected: &contract.Expectation{Kind: "transcript", Contains: expected},
		}
		if n == 2 && s.edited {
			c.EditedByAuthor = new(true)
		}
		out.Criteria = append(out.Criteria, c)
	}
	return out, events.Emit(ctx, &contract.CriteriaProposed{Criteria: out.Criteria})
}
func (s *correctionStages) Boot(context.Context) (run.Session, error) { return s, nil }
func (*correctionStages) Epoch() string                               { return "box-1" }
func (*correctionStages) Close(context.Context) error                 { return nil }
func (*correctionStages) Sweep(context.Context, []contract.Criterion) (run.SweepOutcome, error) {
	return run.SweepOutcome{}, nil
}
func (*correctionStages) Tests(context.Context, []contract.Criterion) (testaudit.Result, error) {
	return testaudit.Result{}, run.ErrNoTests
}
func (*correctionStages) Mutants(context.Context, testaudit.MutationPlan, []testaudit.Mutant, time.Duration) ([]testaudit.Mutant, error) {
	panic("no mutation plan")
}
func (*correctionStages) FinishMutation(context.Context, testaudit.MutationPlan, []testaudit.Mutant, string) (contract.Mutation, []contract.Finding, error) {
	panic("no mutation plan")
}
func (s *correctionStages) Attempt(ctx context.Context, _ runtime.Runtime, c contract.Criterion, n int, _ string, _ budget.Limit) (agent.AttemptResult, error) {
	s.ran = append(s.ran, c.Number)
	output := fmt.Sprintf("%d rows", c.Number)
	transcript, err := s.w.Write(ctx, c.ID+"/a1/transcript.txt", []byte("$ export\n"+output+"\n[exit 0]\n"), capture.Meta{
		Stage: contract.StageExercise, CriterionID: c.ID, Attempt: n, Source: capture.SourceTool,
		Alt: "export", Kind: contract.EvidenceLog, Subkind: "transcript", Tool: "shell", MediaType: "text/plain",
	})
	if err != nil {
		return agent.AttemptResult{}, err
	}
	env := &tools.Env{Criterion: c, Attempt: n, Evidence: s.w}
	call := tools.Call{Key: "t02-c1", Input: json.RawMessage(fmt.Sprintf(`{"evidence_id":%q,"contains":%q}`, transcript.ID, output))}
	check, err := (tools.Check{}).Call(ctx, env, call)
	if err != nil {
		return agent.AttemptResult{}, err
	}
	if check.IsError || len(check.Items) != 1 {
		return agent.AttemptResult{}, fmt.Errorf("check export: %s", check.Content)
	}
	items := []contract.EvidenceItem{transcript, check.Items[0]}
	if err := s.w.Commit(items); err != nil {
		return agent.AttemptResult{}, err
	}
	return agent.AttemptResult{Attempt: n, Outcome: &agent.Outcome{
		Proposal: agent.Proposal{Status: contract.StatusVerified, Reason: "proposed", Reasoning: "Checked the export."},
		Items:    items,
	}}, nil
}
