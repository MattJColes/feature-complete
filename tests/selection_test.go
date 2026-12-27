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
	sel := stageCorrection(t, parentDir, childDir, parent, 2)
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
	s := &correctionStages{w: w, selection: sel}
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
	w         *capture.Writer
	selection *run.Selection
	ran       []int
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
	if s.selection != nil {
		criteria, _, ok := slash.CompareCriteria(correctionBody, out.Criteria)
		if !ok {
			return out, fmt.Errorf("unexpected correction refusal")
		}
		criteria[1].Expected = &contract.Expectation{Kind: "transcript", Contains: "2 rows"}
		out.Criteria = criteria
		if s.selection.Numbers[0] == 3 {
			criteria, _, ok = slash.CompareCriteria(thirdBody(), out.Criteria)
			if !ok {
				return out, fmt.Errorf("invalid third correction")
			}
			criteria[2].Expected = &contract.Expectation{Kind: "transcript", Contains: "3 rows"}
			out.Criteria = criteria
		}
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
	var noOutcome contract.Result
	if err := json.Unmarshal(original, &noOutcome); err != nil {
		t.Fatal(err)
	}
	noOutcome.Criteria[1].Criterion.Expected = &contract.Expectation{Kind: "unsupported"}
	row, old := &noOutcome.Criteria[1], parent.Result.Criteria[1]
	row.Status, row.Rule, row.ReasonCode = old.Status, old.Rule, old.ReasonCode
	noOutcome.Gate, noOutcome.Verdict, noOutcome.VerdictRule = parent.Result.Gate, parent.Result.Verdict, parent.Result.VerdictRule
	altered, err := json.Marshal(noOutcome)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(result, altered, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := artifact.RecheckCorrection(childDir, gate, checked, correctionBody); err == nil || got != nil || !strings.Contains(err.Error(), "missing fresh correction attempt for criterion 2") {
		t.Fatalf("unerased placeholder: %v", err)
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

func thirdBody() string {
	return strings.Replace(correctionBody, "export 3", "export the third report", 1)
}

func stageCorrection(t *testing.T, parentDir, childDir string, parent *artifact.Bundle, number int) *run.Selection {
	t.Helper()
	sel := &run.Selection{Numbers: []int{number}}
	for _, row := range parent.Result.Criteria {
		if row.Criterion.Number != number {
			sel.Retained = append(sel.Retained, row)
		}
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
		if it.CriterionID == fmt.Sprintf("ac-%d", number) {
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
	return sel
}

func TestThirdRunPreservesSourceWindowsAndExpiry(t *testing.T) {
	var req contract.Request
	readJSON(t, "../examples/contract/run-request.json", &req)
	gate := artifact.Gate{BaseURL: req.Manifest.App.BaseURL, FailOn: req.Manifest.FailOn(), Partial: verdict.Partial(req.Manifest.Partial())}
	first, second, third := t.TempDir(), t.TempDir(), t.TempDir()
	raw := runCorrection(t, first, nil)
	expiry := time.Now().Add(time.Hour)
	if _, err := raw.Lineage(nil, 11, expiry); err == nil {
		t.Fatal("issued lineage without a checked parent")
	}
	root, err := artifact.OpenParent(first, gate, req.RunKey, raw.Digest())
	if err != nil {
		t.Fatal(err)
	}
	original, err := root.Lineage(nil, 11, expiry)
	if err != nil {
		t.Fatal(err)
	}
	child := runCorrection(t, second, stageCorrection(t, first, second, root, 2))
	if _, err := artifact.OpenParent(second, gate, req.RunKey, child.Digest()); err == nil {
		t.Fatal("accepted older evidence without a record")
	}
	report, err := artifact.RecheckCorrection(second, gate, root, correctionBody)
	if err != nil {
		t.Fatal(err)
	}
	alternate, err := root.Lineage(nil, 44, expiry.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := report.CorrectionBundle().Lineage(alternate, 22, expiry); err == nil {
		t.Error("issued correction lineage without opening the recorded parent")
	}
	bound, err := artifact.OpenRecordedParent(first, gate, req.RunKey, root.Digest(), original, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	report, err = artifact.RecheckCorrection(second, gate, bound, correctionBody)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := report.CorrectionBundle().Lineage(alternate, 22, expiry); err == nil {
		t.Error("replaced the original with another internally valid record")
	}
	if _, err := report.CorrectionBundle().Lineage(original, original.SourceID, expiry); err == nil || !strings.Contains(err.Error(), "reused the parent run") {
		t.Errorf("parent run ID reuse: %v", err)
	}
	recorded, err := report.CorrectionBundle().Lineage(original, 22, expiry.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recorded.Exercised, []int{2}) {
		t.Errorf("wrong correction selection %v", recorded.Exercised)
	}
	if !recorded.ExpiresAt.Equal(expiry) {
		t.Fatal("expiry was extended")
	}
	now := time.Now().UTC()
	verifyLineageRefusals(t, second, gate, child, recorded, now)
	encoded, err := json.Marshal(recorded)
	if err != nil {
		t.Fatal(err)
	}
	var restored artifact.Lineage
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	parent, err := artifact.OpenRecordedParent(second, gate, req.RunKey, child.Digest(), &restored, now)
	if err != nil {
		t.Fatal(err)
	}
	combined := runCorrection(t, third, stageCorrection(t, second, third, parent, 3))
	parent.Result.Criteria[0].Reasoning = "changed in memory"
	restored.Rows[0].SourceID = 77
	if len(restored.Exercised) > 0 {
		restored.Exercised[0] = 1
	}
	checked, err := artifact.RecheckCorrection(third, gate, parent, thirdBody())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checked.CorrectionBundle().Lineage(&restored, 33, expiry); err == nil {
		t.Fatal("issued record from altered ancestry")
	}
	record, err := checked.CorrectionBundle().Lineage(recorded, 33, expiry.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []int64{11, 22, 33} {
		if record.Rows[i].SourceID != id {
			t.Fatalf("wrong origin for row %d", i+1)
		}
	}
	if _, err := artifact.OpenRecordedParent(third, gate, req.RunKey, combined.Digest(), record, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := artifact.OpenRecordedParent(third, gate, req.RunKey, combined.Digest(), record, expiry); err == nil {
		t.Fatal("accepted expired ancestor")
	}
	verifyChangedIndexRefused(t, third, gate, combined, record)
}

func verifyLineageRefusals(t *testing.T, dir string, gate artifact.Gate, b *artifact.Bundle, record *artifact.Lineage, now time.Time) {
	t.Helper()
	for name, change := range map[string]func(*artifact.Lineage){
		"no rows":              func(r *artifact.Lineage) { r.Rows = nil },
		"swapped":              func(r *artifact.Lineage) { r.Rows[0], r.Rows[2] = r.Rows[2], r.Rows[0] },
		"missing source":       func(r *artifact.Lineage) { r.Rows[0].SourceID = 0 },
		"wrong bounds":         func(r *artifact.Lineage) { r.Rows[0].StartedAt = b.Result.StartedAt },
		"wrong parent":         func(r *artifact.Lineage) { r.Digest = "wrong" },
		"wrong run":            func(r *artifact.Lineage) { r.SourceID++ },
		"extension":            func(r *artifact.Lineage) { r.ExpiresAt = r.ExpiresAt.Add(time.Hour) },
		"older edit":           func(r *artifact.Lineage) { r.Rows[1] = r.Rows[0] },
		"wrong exercise set":   func(r *artifact.Lineage) { r.Exercised = []int{1, 2} },
		"missing exercise set": func(r *artifact.Lineage) { r.Exercised = nil },
		"duplicate exercise":   func(r *artifact.Lineage) { r.Exercised = []int{2, 2} },
		"retained as current": func(r *artifact.Lineage) {
			r.Rows[0].SourceID = r.SourceID
			r.Rows[0].StartedAt = b.Result.StartedAt
			r.Rows[0].FinishedAt = b.Result.FinishedAt
		},
		"fingerprint": func(r *artifact.Lineage) { r.Rows[0].Fingerprint = r.Rows[1].Fingerprint },
	} {
		t.Run(name, func(t *testing.T) {
			clone := *record
			clone.Rows = slices.Clone(record.Rows)
			change(&clone)
			if _, err := artifact.OpenRecordedParent(dir, gate, b.Result.RunKey, b.Digest(), &clone, now); err == nil {
				t.Fatal("accepted malformed record")
			}
		})
	}
}

// An otherwise valid bundle and its new digest cannot replace an older
// observation in the post job's authenticated per-criterion record.
func verifyChangedIndexRefused(t *testing.T, dir string, gate artifact.Gate, b *artifact.Bundle, record *artifact.Lineage) {
	t.Helper()
	b.Index.Items[0].Alt = "rewritten caption"
	data, err := json.Marshal(b.Index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evidence", "evidence.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	altered, err := artifact.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := artifact.Recheck(altered, gate); err != nil {
		t.Fatalf("fixture no longer replays: %v", err)
	}
	updated := *record
	updated.Digest = altered.Digest()
	if _, err := artifact.OpenRecordedParent(dir, gate, b.Result.RunKey, updated.Digest, &updated, time.Now()); err == nil || !strings.Contains(err.Error(), "changed correction lineage") {
		t.Fatalf("changed index: %v", err)
	}
}

// The hosted rehearsal sends only a synthetic checked parent to another job.
// No production workflow uses this artifact as a receipt.
func TestCorrectionHandoff(t *testing.T) {
	var req contract.Request
	readJSON(t, "../examples/contract/run-request.json", &req)
	gate := artifact.Gate{BaseURL: req.Manifest.App.BaseURL, FailOn: req.Manifest.FailOn(), Partial: verdict.Partial(req.Manifest.Partial())}
	dir := os.Getenv("FC_FIXTURE_FROM")
	if dir == "" {
		dir = t.TempDir()
		parentDir := filepath.Join(dir, "bundle")
		if err := os.Mkdir(parentDir, 0700); err != nil {
			t.Fatal(err)
		}
		raw := runCorrection(t, parentDir, nil)
		parent, err := artifact.OpenParent(parentDir, gate, req.RunKey, raw.Digest())
		if err != nil {
			t.Fatal(err)
		}
		record, err := parent.Lineage(nil, 11, time.Now().UTC().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "lineage.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if dest := os.Getenv("FC_FIXTURE_TO"); dest != "" {
			if err := os.CopyFS(dest, os.DirFS(dir)); err != nil {
				t.Fatal(err)
			}
		}
	}
	var record artifact.Lineage
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	data, err := root.ReadFile("lineage.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	parentDir := filepath.Join(dir, "bundle")
	parent, err := artifact.OpenRecordedParent(parentDir, gate, req.RunKey, record.Digest, &record, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	childDir := t.TempDir()
	selection := stageCorrection(t, parentDir, childDir, parent, 2)
	child := runCorrection(t, childDir, selection)
	report, err := artifact.RecheckCorrection(childDir, gate, parent, correctionBody)
	if err != nil {
		t.Fatal(err)
	}
	if len(selection.Items) != 4 || strings.Count(report.Markdown(render.MarkdownOptions{}), "edited by author") != 1 || child.Result.Verdict != contract.VerdictVerified {
		t.Fatal("failed one-of-three replay")
	}
	for _, it := range selection.Items {
		t.Logf("retained %s %s sha256 %s", it.CriterionID, it.ID, it.SHA256)
	}
	t.Logf("parent %s child %s fresh %v", parent.Digest(), child.Digest(), selection.Numbers)
}
