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
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/slash"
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
	verifyCorrectionReport(t, parentDir, childDir, parent)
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
		if n == 2 {
			expected = "9 rows"
		}
		c := contract.Criterion{
			ID: fmt.Sprintf("ac-%d", n), Number: n, Surface: contract.SurfaceCLI,
			Given: "a member", When: fmt.Sprintf("export %d", n), Then: expected,
			Source: "stated", Risk: "medium", Quote: expected,
			Expected: &contract.Expectation{Kind: "transcript", Contains: expected},
		}
		out.Criteria = append(out.Criteria, c)
	}
	if s.edited {
		criteria, _, ok := slash.CompareCriteria(correctionBody, out.Criteria)
		if !ok {
			return out, fmt.Errorf("unexpected correction refusal")
		}
		criteria[1].Expected = &contract.Expectation{Kind: "transcript", Contains: "2 rows"}
		out.Criteria = criteria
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

func verifyCorrectionReport(t *testing.T, parentDir, childDir string, parent *artifact.Bundle) {
	t.Helper()
	var req contract.Request
	readJSON(t, "../examples/contract/run-request.json", &req)
	gate := artifact.Gate{BaseURL: req.Manifest.App.BaseURL, FailOn: req.Manifest.FailOn(), Partial: verdict.Partial(req.Manifest.Partial())}
	checked, err := artifact.OpenParent(parentDir, gate, req.RunKey, parent.Digest())
	if err != nil {
		t.Fatal(err)
	}
	report, err := artifact.RecheckCorrection(childDir, gate, checked, correctionBody)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(report.Markdown(render.MarkdownOptions{}), "edited by author") != 1 {
		t.Fatal("missing or repeated author edit")
	}
	if got, err := artifact.RecheckCorrection(childDir, gate, checked, strings.Replace(correctionBody, "2 rows", "7 rows", 1)); err == nil || !strings.Contains(err.Error(), "changed correction text for criterion 2") || got != nil {
		t.Fatal("accepted a different edit")
	}
	root, err := os.OpenRoot(childDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const result = "run-result.json"
	original, err := root.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(original), `"ac-2"`, `"ac-9"`, 1)
	if err := root.WriteFile(result, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := artifact.RecheckCorrection(childDir, gate, checked, correctionBody); err == nil || !strings.Contains(err.Error(), "changed correction text for criterion 2") || got != nil {
		t.Fatalf("renamed criterion: %v", err)
	}
	if err := root.WriteFile(result, original, 0600); err != nil {
		t.Fatal(err)
	}
	const index = "evidence/evidence.json"
	var idx contract.EvidenceIndex
	readJSON(t, filepath.Join(childDir, index), &idx)
	for i, it := range idx.Items {
		if it.CriterionID == "ac-1" {
			idx.Items[i].Alt = "different caption"
			break
		}
	}
	raw, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(index, raw, 0600); err != nil {
		t.Fatal(err)
	}
	b, err := artifact.Open(childDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := artifact.Recheck(b, gate); err != nil {
		t.Fatalf("expected otherwise valid child: %v", err)
	}
	if got, err := artifact.RecheckCorrection(childDir, gate, checked, correctionBody); err == nil || !strings.Contains(err.Error(), "altered retained evidence for ac-1") || got != nil {
		t.Fatal("accepted altered retained evidence")
	}
	again, err := artifact.Open(parentDir)
	if err != nil || again.Digest() != parent.Digest() {
		t.Fatalf("parent changed: %v", err)
	}
}

const correctionBody = `/fc criteria
1. [cli] Given a member | When export 1 | Then 1 rows
2. [cli] Given a member | When export 2 | Then 2 rows
3. [cli] Given a member | When export 3 | Then 3 rows`
