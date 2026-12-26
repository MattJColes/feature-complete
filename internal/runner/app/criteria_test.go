package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
)

// replies is a model.Client that answers each structured call by its
// output name.
type replies struct {
	by    map[string]string
	calls []string
}

func (r *replies) Complete(_ context.Context, req model.Request) (model.Response, error) {
	name := ""
	if req.Output != nil {
		name = req.Output.Name
	}
	r.calls = append(r.calls, req.Model+"/"+name)
	reply, ok := r.by[name]
	if !ok {
		return model.Response{}, errors.New("unscripted call " + name)
	}
	return model.Response{Model: req.Model, JSON: json.RawMessage(reply), StopReason: model.StopToolUse,
		Usage: model.Usage{InputTokens: 10, OutputTokens: 5}}, nil
}

const twoCriteria = `{"criteria": [
	{"given": "a member", "when": "they export", "then": "the reply is CSV", "surface": "api", "risk": "medium",
	 "source": "stated", "quote": "export their invoices as CSV", "route": "/api/invoices/export", "role": "member"},
	{"given": "two invoices", "when": "they export March", "then": "only March is listed", "surface": "api", "risk": "high",
	 "source": "assumed", "diff_line":"+export(month)", "route": "/api/invoices/export", "role": "member"}]}`

// criteriaRequest is the example request with no Feature Map and a body
// the scripted criteria can quote.
func criteriaRequest(t *testing.T, edit func(r map[string]any)) (path, dir string) {
	t.Helper()
	path, dir = request(t, func(r map[string]any) {
		delete(r, "feature_map_path")
		r["change"].(map[string]any)["body"] = "Members can export their invoices as CSV."
		if edit != nil {
			edit(r)
		}
	})
	if err := os.WriteFile(filepath.Join(dir, "change.diff"), []byte("--- a/export.go\n+++ b/export.go\n@@ -0,0 +1 @@\n+export(month)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, dir
}

func scriptedDeps(m model.Client) runDeps {
	return runDeps{
		getenv: func(string) string { return "" },
		newModel: func(context.Context, contract.ModelChoice, func(string) string) (model.Client, error) {
			return m, nil
		},
	}
}

func events(t *testing.T, stream []byte) []contract.Event {
	t.Helper()
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	var out []contract.Event
	s := bufio.NewScanner(bytes.NewReader(stream))
	for s.Scan() {
		if err := v.Validate(contract.KindEvent, s.Bytes()); err != nil {
			t.Fatalf("invalid event %s: %v", s.Bytes(), err)
		}
		var e contract.Event
		if err := json.Unmarshal(s.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e.Seq != int64(len(out)) {
			t.Errorf("event %d has seq %d", len(out), e.Seq)
		}
		out = append(out, e)
	}
	return out
}

func TestCriteriaRunsOnlyTheIntentStage(t *testing.T) {
	path, dir := criteriaRequest(t, nil)
	m := &replies{by: map[string]string{"propose_criteria": twoCriteria,
		"classify_change": `{"class": "runtime", "reason": "an endpoint"}`}}
	var stdout, stderr bytes.Buffer
	if err := criteria(t.Context(), path, &stdout, &stderr, scriptedDeps(m)); err != nil {
		t.Fatalf("criteria: %v\n%s", err, stderr.String())
	}
	got := events(t, stdout.Bytes())
	var types []string
	var proposed []contract.Criterion
	for _, e := range got {
		types = append(types, string(e.Type))
		if c, ok := e.Data.(*contract.CriteriaProposed); ok {
			proposed = c.Criteria
		}
	}
	if want := "stage_started stage_finished"; strings.Join([]string{types[0], types[len(types)-1]}, " ") != want {
		t.Errorf("events %v, want stage_started first and stage_finished last", types)
	}
	if last, ok := got[len(got)-1].Data.(*contract.StageFinished); !ok || last.Stage != contract.StageIntent || last.Outcome != "ok" {
		t.Errorf("last event %+v, want intent finished ok", got[len(got)-1].Data)
	}
	if len(proposed) != 2 || proposed[0].ID != "ac-1" || proposed[1].Then != "only March is listed" {
		t.Errorf("criteria %+v, want the two scripted ones", proposed)
	}
	for _, name := range []string{run.ResultFile, "evidence", ".fc"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Errorf("criteria wrote %s; it runs only the intent stage", name)
		}
	}
	if strings.Join(m.calls, " ") != "claude-haiku-5-5/classify_change claude-sonnet-5-5/propose_criteria" {
		t.Errorf("model calls %v, want the triage call, then the criteria call", m.calls)
	}
}

func TestCriteriaForASkippedChangeSaysWhy(t *testing.T) {
	path, _ := criteriaRequest(t, func(r map[string]any) {
		r["change"].(map[string]any)["files"] = []map[string]any{{"path": "docs/guide.md", "status": "modified", "additions": 1, "deletions": 0}}
	})
	var stdout, stderr bytes.Buffer
	if err := criteria(t.Context(), path, &stdout, &stderr, scriptedDeps(&replies{})); err != nil {
		t.Fatalf("criteria: %v", err)
	}
	got := events(t, stdout.Bytes())
	last, ok := got[len(got)-1].Data.(*contract.StageFinished)
	if !ok || last.Outcome != "skipped" || last.Reason != "docs_only" {
		t.Errorf("last event %+v, want intent skipped for docs_only", got[len(got)-1].Data)
	}
}

func TestCriteriaSendsTheStageWarnings(t *testing.T) {
	path, _ := criteriaRequest(t, func(r map[string]any) {
		r["change"].(map[string]any)["files"] = []map[string]any{
			{"path": "src/export.go", "status": "added", "additions": 9, "deletions": 0},
			{"path": "infra/main.tf", "status": "modified", "additions": 1, "deletions": 1},
		}
	})
	m := &replies{by: map[string]string{"propose_criteria": twoCriteria, "classify_change": `{"class": "runtime", "reason": "code"}`}}
	var stdout, stderr bytes.Buffer
	if err := criteria(t.Context(), path, &stdout, &stderr, scriptedDeps(m)); err != nil {
		t.Fatalf("criteria: %v", err)
	}
	var codes []string
	for _, e := range events(t, stdout.Bytes()) {
		if w, ok := e.Data.(*contract.WarningRaised); ok {
			codes = append(codes, w.Code)
		}
	}
	if !strings.Contains(strings.Join(codes, " "), "infra_not_verified") {
		t.Errorf("warnings %v, want infra_not_verified", codes)
	}
}

func TestCriteriaFailsLoudly(t *testing.T) {
	for name, c := range map[string]struct {
		deps runDeps
		edit func(r map[string]any)
		want string
	}{
		"no credentials": {
			deps: runDeps{getenv: func(string) string { return "" },
				newModel: func(context.Context, contract.ModelChoice, func(string) string) (model.Client, error) {
					return nil, errors.New("anthropic needs an API key: set ANTHROPIC_API_KEY")
				}},
			want: "ANTHROPIC_API_KEY",
		},
		"no model named": {
			deps: scriptedDeps(&replies{}),
			edit: func(r map[string]any) { delete(r, "model"); delete(r["manifest"].(map[string]any), "model") },
			want: "name no model",
		},
		"no criterion for the response": {
			deps: scriptedDeps(&replies{by: map[string]string{"propose_criteria": twoCriteria, "classify_change": `{"class": "runtime", "reason": "code"}`}}),
			edit: func(r map[string]any) {
				r["change"].(map[string]any)["body"] = "GET /api/summary includes customer_count."
			},
			want: "API response",
		},
		"a model that fails": {
			deps: scriptedDeps(&replies{by: map[string]string{"classify_change": `{"class": "runtime", "reason": "code"}`}}),
			want: "unscripted call propose_criteria",
		},
	} {
		t.Run(name, func(t *testing.T) {
			path, _ := criteriaRequest(t, c.edit)
			var stdout, stderr bytes.Buffer
			code := executeWith(t, []string{"criteria", "--request", path}, &stdout, &stderr, c.deps)
			if code != exitToolFailure || !strings.Contains(stderr.String(), c.want) {
				t.Errorf("exit %d, stderr %q, want 3 naming %q", code, stderr.String(), c.want)
			}
			got := events(t, stdout.Bytes())
			last, ok := got[len(got)-1].Data.(*contract.StageFinished)
			if !ok || last.Outcome != "failed" || !strings.Contains(last.Reason, c.want) {
				t.Errorf("last event %+v, want the intent stage failed naming %q", got[len(got)-1].Data, c.want)
			}
		})
	}
}

// A request that names no model of its own uses the manifest's, and each
// call goes to that model, not a default.
func TestCriteriaCallsTheManifestsModel(t *testing.T) {
	path, _ := criteriaRequest(t, func(r map[string]any) {
		delete(r, "model")
		r["manifest"].(map[string]any)["model"] = map[string]any{
			"provider": "anthropic", "model": "claude-opus-5-5", "triage_model": "claude-fable-5-2"}
	})
	m := &replies{by: map[string]string{"propose_criteria": twoCriteria,
		"classify_change": `{"class": "runtime", "reason": "an endpoint"}`}}
	var stdout, stderr bytes.Buffer
	if err := criteria(t.Context(), path, &stdout, &stderr, scriptedDeps(m)); err != nil {
		t.Fatalf("criteria: %v", err)
	}
	if got := strings.Join(m.calls, " "); got != "claude-fable-5-2/classify_change claude-opus-5-5/propose_criteria" {
		t.Errorf("model calls %q, want the manifest's triage and main models", got)
	}
}

// executeWith runs the command tree with the criteria command's
// dependencies replaced.
func executeWith(t *testing.T, args []string, stdout, stderr *bytes.Buffer, deps runDeps) int {
	t.Helper()
	root := newRoot(stdout, stderr)
	for _, c := range root.Commands() {
		if c.Name() == "criteria" {
			root.RemoveCommand(c)
		}
	}
	root.AddCommand(criteriaCommand(stdout, stderr, deps))
	root.SetArgs(args)
	if err := root.ExecuteContext(t.Context()); err != nil {
		stderr.WriteString("fc-runner: " + err.Error() + "\n")
		return exitToolFailure
	}
	return 0
}

func TestRunStopsBeforeBootIfCriteriaMissTheClaimTwice(t *testing.T) {
	path, dir := criteriaRequest(t, func(r map[string]any) {
		r["change"].(map[string]any)["body"] = "GET /api/summary includes customer_count."
	})
	m := &replies{by: map[string]string{"propose_criteria": twoCriteria, "classify_change": `{"class": "runtime", "reason": "code"}`}}
	var stdout, stderr bytes.Buffer
	if err := runRequest(t.Context(), path, &stdout, &stderr, scriptedDeps(m)); err != nil {
		t.Fatalf("runRequest: %v\n%s", err, stderr.String())
	}
	res, _ := checkOutput(t, stdout.Bytes(), dir)
	if res.Verdict != contract.VerdictNotRunnable || res.VerdictRule != "V3" || res.Reason != "no_criteria_attempted" || len(m.calls) != 3 {
		t.Fatalf("verdict %s (%s) by %s after %v", res.Verdict, res.Reason, res.VerdictRule, m.calls)
	}
}
