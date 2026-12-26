package verdict_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	rules "github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/stages/verdict"
)

// run is a run's evidence folder and the facts the stage reads.
type run struct {
	t   *testing.T
	dir string
	w   *capture.Writer
	req contract.Request
}

func newRun(t *testing.T) *run {
	t.Helper()
	raw, err := os.ReadFile("../../../../examples/contract/run-request.json")
	if err != nil {
		t.Fatal(err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "evidence")
	w, err := capture.NewWriter(dir, req.RunKey, nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return &run{t: t, dir: dir, w: w, req: req}
}

func criterion(n int, s contract.Surface) contract.Criterion {
	expected := &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/api/invoices", Status: new(200)}
	if s == contract.SurfaceUI {
		expected = &contract.Expectation{Kind: "aria_snapshot", Contains: "Ready"}
	}
	return contract.Criterion{
		ID: fmt.Sprintf("ac-%d", n), Number: n, Given: "a member", When: "they act", Then: "it works",
		Surface: s, Risk: "medium", Source: "stated", Quote: "It works.", Expected: expected,
	}
}

func (r *run) checkedExchange(c contract.Criterion, attempt int) (contract.EvidenceItem, contract.EvidenceItem) {
	r.t.Helper()
	ex := r.exchange(c, attempt, *c.Expected.Status)
	body := fmt.Sprintf(`{"of":%q,"asserted":{"evidence_id":%q,"status":%d},"outcome":"pass","detail":["matched"]}`, ex.ID, ex.ID, *c.Expected.Status)
	check := r.write(c, attempt, "status.json", []byte(body), capture.Meta{Kind: contract.EvidenceCheck, MediaType: "application/json", Tool: "check", Outcome: "pass"})
	return ex, check
}

func (r *run) write(c contract.Criterion, attempt int, name string, data []byte, meta capture.Meta) contract.EvidenceItem {
	r.t.Helper()
	meta.CriterionID, meta.Attempt, meta.Stage, meta.Source = c.ID, attempt, contract.StageExercise, capture.SourceTool
	if meta.Alt == "" {
		meta.Alt = name
	}
	it, err := r.w.Write(r.t.Context(), fmt.Sprintf("exercise/%s/attempt-%d/%s", c.ID, attempt, name), data, meta)
	if err != nil {
		r.t.Fatal(err)
	}
	if err := r.w.Commit([]contract.EvidenceItem{it}); err != nil {
		r.t.Fatal(err)
	}
	return it
}

// exchange records an http call that got status.
func (r *run) exchange(c contract.Criterion, attempt, status int) contract.EvidenceItem {
	body := fmt.Sprintf(`{"request":{"method":"GET","url":"http://app:3000/api/invoices"},"response":{"status":%d,"body":"{}"}}`, status)
	one := 1
	return r.write(c, attempt, fmt.Sprintf("http-%d.json", status), []byte(body), capture.Meta{
		Kind: contract.EvidenceNetwork, Subkind: "exchange", MediaType: "application/json", Tool: "http",
		RequestsCompleted: &one,
	})
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range files {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// ui records a ui attempt: the photo after the last action, a trace of one
// action with any page errors given, and a HAR with the statuses given.
func (r *run) ui(c contract.Criterion, attempt int, pageErrors []string, statuses ...int) []contract.EvidenceItem {
	after, one := true, 1
	photo := r.write(c, attempt, "final-photo.png", []byte("\x89PNG fake"), capture.Meta{
		Kind: contract.EvidencePhoto, MediaType: "image/png", Tool: "browser", AfterLastAction: &after,
	})
	events := []string{`{"type":"before","method":"click"}`}
	for _, e := range pageErrors {
		events = append(events, fmt.Sprintf(`{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"error":{"name":"Error","message":%q}}}}`, e))
	}
	trace := r.write(c, attempt, "trace.zip", zipOf(r.t, map[string]string{"trace.trace": strings.Join(events, "\n")}), capture.Meta{
		Kind: contract.EvidenceTrace, MediaType: "application/zip", Tool: "browser", Actions: &one,
	})
	var entries []string
	for _, s := range statuses {
		entries = append(entries, fmt.Sprintf(`{"request":{"method":"GET","url":"http://app:3000/x"},"response":{"status":%d}}`, s))
	}
	har := r.write(c, attempt, "network.har.zip", zipOf(r.t, map[string]string{
		"har.har": `{"log":{"entries":[` + strings.Join(entries, ",") + `]}}`,
	}), capture.Meta{Kind: contract.EvidenceNetwork, Subkind: "har", MediaType: "application/zip", Tool: "browser"})
	snapshot := r.write(c, attempt, "snapshot.txt", []byte("Page URL: http://app:3000/\n- text: Ready"), capture.Meta{Kind: contract.EvidenceLog, Subkind: "aria_snapshot", MediaType: "text/plain", Tool: "browser"})
	return []contract.EvidenceItem{photo, trace, har, snapshot, r.contains(c, snapshot, "Ready")}
}

// attempted is a criterion whose attempt ran from start until now.
func attempted(c contract.Criterion, start time.Time, proposed contract.CriterionStatus) verdict.CriterionRun {
	return verdict.CriterionRun{Criterion: c, Attempt: &verdict.AttemptRun{
		Number: 1, Count: 1, Start: start, End: time.Now().UTC().Add(time.Millisecond),
		Proposed: proposed, Reasoning: "The model says so.",
	}}
}

func (r *run) input(criteria ...verdict.CriterionRun) verdict.Input {
	start := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	return verdict.Input{
		Request: r.req, RunnerVersion: "0.1.0-test",
		StartedAt: start, FinishedAt: start.Add(3 * time.Minute),
		Criteria: criteria, Index: r.w.Index(), EvidenceDir: r.dir,
	}
}

func decide(t *testing.T, in verdict.Input) contract.Result {
	t.Helper()
	res, err := verdict.Decide(in)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindResult, raw); err != nil {
		t.Fatalf("the result does not validate: %v\n%s", err, raw)
	}
	return res
}

func statuses(res contract.Result) string {
	var parts []string
	for _, c := range res.Criteria {
		parts = append(parts, fmt.Sprintf("%s:%s/%s/%s", c.Criterion.ID, c.Status, c.Rule, c.ReasonCode))
	}
	return strings.Join(parts, " ")
}

func TestEveryCriterionVerifiedWithEvidenceVerifiesTheRun(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	api, ui := criterion(1, contract.SurfaceAPI), criterion(2, contract.SurfaceUI)
	ex, check := r.checkedExchange(api, 1)
	uiItems := r.ui(ui, 1, nil, 200, 404)
	in := r.input(attempted(api, start, contract.StatusVerified), attempted(ui, start, contract.StatusVerified))
	in.Tests = &contract.Tests{Command: "go test ./...", Outcome: "passed"}
	in.Usage = budget.ResultUsage(3*time.Minute, runtime.Usage{CostUSD: 0.5, ModelCalls: 4})
	res := decide(t, in)

	if res.Verdict != contract.VerdictVerified || res.VerdictRule != "V5" || res.Reason != "" {
		t.Errorf("verdict %s by %s (%s), want verified by V5", res.Verdict, res.VerdictRule, res.Reason)
	}
	if got := statuses(res); got != "ac-1:verified/C7/ok ac-2:verified/C7/ok" {
		t.Errorf("criteria %s", got)
	}
	if res.Gate != (contract.Gate{ExitCode: 0, CheckConclusion: "success", CommitStatus: "success"}) {
		t.Errorf("gate %+v", res.Gate)
	}
	if !slices.Equal(res.Criteria[0].EvidenceIDs, []string{ex.ID, check.ID}) {
		t.Errorf("ac-1 evidence %v, want %s and %s", res.Criteria[0].EvidenceIDs, ex.ID, check.ID)
	}
	if len(res.Criteria[1].EvidenceIDs) != len(uiItems) {
		t.Errorf("ac-2 evidence %v, want its %d items", res.Criteria[1].EvidenceIDs, len(uiItems))
	}
	c := res.Criteria[0]
	if c.ProposedStatus != contract.StatusVerified || c.Attempts != 1 || c.Reasoning != "The model says so." {
		t.Errorf("ac-1 %+v", c)
	}
	if res.ContractVersion != contract.Version || res.RulesVersion != rules.RulesVersion || res.RunKey != r.req.RunKey ||
		res.RunnerVersion != "0.1.0-test" || res.EvidenceIndex != "evidence/evidence.json" {
		t.Errorf("envelope %+v", res)
	}
	if res.Model == nil || res.Model.Provider != "anthropic" || res.Model.Model != "claude-sonnet-5-5" || res.Model.TriageModel != "claude-haiku-5-5" {
		t.Errorf("model %+v", res.Model)
	}
	if res.Tests == nil || res.Usage == nil || *res.Usage.ModelCalls != 4 {
		t.Errorf("tests %+v, usage %+v", res.Tests, res.Usage)
	}
	if res.Findings == nil || res.Criteria == nil {
		t.Error("findings and criteria are lists, never null")
	}
}

func TestDecideReplaysTheOutcomeCheck(t *testing.T) {
	for _, tc := range []struct {
		name, expected, asserted, rule string
	}{
		{"matched", "{}", "{}", "C7"},
		{"another endpoint", "{}", "{}", "C5"},
		{"no check", "{}", "", "C5"},
		{"wrong comparison", "{}", "{", "C5"},
		{"claimed pass on wrong response", "missing", "missing", "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRun(t)
			start := time.Now().UTC()
			c := criterion(1, contract.SurfaceAPI)
			c.Expected = &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/api/invoices", Contains: tc.expected}
			target := r.exchange(c, 1, 200)
			if tc.name == "another endpoint" {
				c.Expected.Path = "/health"
			}
			if tc.asserted != "" {
				r.contains(c, target, tc.asserted)
			}
			result, err := verdict.Decide(r.input(attempted(c, start, contract.StatusVerified)))
			if tc.rule == "error" {
				if err == nil || !strings.Contains(err.Error(), "disagrees with its target") {
					t.Fatalf("inconsistent check: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := result.Criteria[0]
			if got.Rule != tc.rule || (tc.rule == "C5" && (got.ReasonCode != "missing_outcome_check" || got.Status != contract.StatusUnverified)) {
				t.Fatalf("wanted %s, got %+v", tc.rule, got)
			}
		})
	}
}

func (r *run) contains(c contract.Criterion, target contract.EvidenceItem, text string) contract.EvidenceItem {
	r.t.Helper()
	body := fmt.Sprintf(`{"of":%q,"asserted":{"evidence_id":%q,"contains":%q},"outcome":"pass","detail":["matched"]}`, target.ID, target.ID, text)
	return r.write(c, target.Attempt, target.ID+"-check.json", []byte(body), capture.Meta{Kind: contract.EvidenceCheck, MediaType: "application/json", Tool: "check", Outcome: "pass"})
}

func TestRuntimeErrorsInTheAttemptStopVerified(t *testing.T) {
	cases := []struct {
		name   string
		record func(r *run, c contract.Criterion)
	}{
		{"a 500 from an http call", func(r *run, c contract.Criterion) { r.checkedExchange(c, 1); r.exchange(c, 1, 503) }},
		{"a 500 in the page's requests", func(r *run, c contract.Criterion) { r.ui(c, 1, nil, 200, 500) }},
		{"an uncaught page error", func(r *run, c contract.Criterion) { r.ui(c, 1, []string{"x is undefined"}, 200) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRun(t)
			start := time.Now().UTC()
			surface := contract.SurfaceUI
			if strings.Contains(tc.name, "http call") {
				surface = contract.SurfaceAPI
			}
			c := criterion(1, surface)
			tc.record(r, c)
			res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
			if got := statuses(res); got != "ac-1:unverified/C6/runtime_errors" {
				t.Errorf("criteria %s", got)
			}
			if res.Verdict != contract.VerdictPartiallyVerified || res.VerdictRule != "V6" {
				t.Errorf("verdict %s by %s", res.Verdict, res.VerdictRule)
			}
		})
	}
}

func TestServerErrorOutsideAttemptWindowDoesNotCount(t *testing.T) {
	r := newRun(t)
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 503)
	ok, check := r.checkedExchange(c, 1)
	in := r.input(attempted(c, ok.CapturedAt, contract.StatusVerified))
	in.Index.Items[0].CapturedAt = ok.CapturedAt.Add(-time.Second)
	res := decide(t, in)
	if got := statuses(res); got != "ac-1:verified/C7/ok" {
		t.Errorf("criteria %s", got)
	}
	if !slices.Equal(res.Criteria[0].EvidenceIDs, []string{ok.ID, check.ID}) {
		t.Errorf("evidence %v, want only the 200 and its check", res.Criteria[0].EvidenceIDs)
	}
}

func TestA404IsNotARuntimeError(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	c.Expected.Status = new(404)
	r.checkedExchange(c, 1)
	if got := statuses(decide(t, r.input(attempted(c, start, contract.StatusVerified)))); got != "ac-1:verified/C7/ok" {
		t.Errorf("criteria %s", got)
	}
}

func TestOnlyTheStandingAttemptsErrorsCount(t *testing.T) {
	// Attempt 1 went stale after a 500; attempt 2 is clean and stands.
	r := newRun(t)
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 500)
	start := time.Now().UTC()
	r.checkedExchange(c, 2)
	run := attempted(c, start, contract.StatusVerified)
	run.Attempt.Number, run.Attempt.Count = 2, 2
	res := decide(t, r.input(run))
	if got := statuses(res); got != "ac-1:verified/C7/ok" {
		t.Errorf("criteria %s", got)
	}
	if res.Criteria[0].Attempts != 2 || len(res.Criteria[0].EvidenceIDs) != 2 {
		t.Errorf("attempts %d, evidence %v", res.Criteria[0].Attempts, res.Criteria[0].EvidenceIDs)
	}
}

func TestAnotherCriterionsErrorsDoNotCount(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	a, b := criterion(1, contract.SurfaceAPI), criterion(2, contract.SurfaceAPI)
	r.exchange(a, 1, 500)
	r.checkedExchange(b, 1)
	res := decide(t, r.input(attempted(a, start, contract.StatusFailed), attempted(b, start, contract.StatusVerified)))
	if got := statuses(res); got != "ac-1:failed/C3/model_failed ac-2:verified/C7/ok" {
		t.Errorf("criteria %s", got)
	}
}

func TestARunThatAttemptedNothingIsNotRunnable(t *testing.T) {
	r := newRun(t)
	in := r.input(verdict.CriterionRun{Criterion: criterion(1, contract.SurfaceAPI)}, verdict.CriterionRun{Criterion: criterion(2, contract.SurfaceUI)})
	in.BudgetExhausted = "the run reached its time limit of 25 minutes (budget.max_minutes)"
	res := decide(t, in)
	if res.Verdict != contract.VerdictNotRunnable || res.VerdictRule != "V3" || res.Reason != "no_criteria_attempted" {
		t.Errorf("verdict %s by %s (%s), want not_runnable by V3", res.Verdict, res.VerdictRule, res.Reason)
	}
	want := contract.Warning{Code: "budget_exhausted", Message: "The run reached its time limit of 25 minutes (budget.max_minutes). Criteria ac-1 and ac-2 were not attempted."}
	if !slices.Contains(res.Warnings, want) {
		t.Errorf("warnings %+v", res.Warnings)
	}
}

func TestEvidenceThatChangedOnDiskDoesNotCount(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	ex := r.exchange(c, 1, 200)
	if err := os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(ex.Path)), []byte(`{"forged":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	if got := statuses(res); got != "ac-1:unverified/C5/no_evidence" {
		t.Errorf("criteria %s", got)
	}
	if len(res.Criteria[0].EvidenceIDs) != 0 {
		t.Errorf("evidence %v still counts", res.Criteria[0].EvidenceIDs)
	}
}

func TestAFailedCheckFailsTheRun(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	r.write(c, 1, "check.json", []byte(`{"outcome":"fail"}`), capture.Meta{
		Kind: contract.EvidenceCheck, MediaType: "application/json", Tool: "check", Outcome: "fail",
	})
	res := decide(t, r.input(attempted(c, start, contract.StatusFailed)))
	if got := statuses(res); got != "ac-1:failed/C2/check_failed" {
		t.Errorf("criteria %s", got)
	}
	if res.Verdict != contract.VerdictFailed || res.VerdictRule != "V4" || res.Gate.ExitCode != 1 {
		t.Errorf("verdict %s by %s, exit %d", res.Verdict, res.VerdictRule, res.Gate.ExitCode)
	}
}

// A verified proposal over a failed check is a dispute the rules cannot
// settle: the criterion ends unverified, never verified, and the default gate
// still fails the run.
func TestADisputedCheckLeavesTheRunUnverified(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	target, _ := r.checkedExchange(c, 1)
	r.write(c, 1, "check.json", []byte(fmt.Sprintf(`{"of":%q,"asserted":{"evidence_id":%q,"status":404},"outcome":"fail","detail":["wrong status"]}`, target.ID, target.ID)), capture.Meta{
		Kind: contract.EvidenceCheck, MediaType: "application/json", Tool: "check", Outcome: "fail",
	})
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	if got := statuses(res); got != "ac-1:unverified/C2/check_disputed" {
		t.Errorf("criteria %s", got)
	}
	if res.Verdict != contract.VerdictPartiallyVerified || res.VerdictRule != "V6" || res.Gate.ExitCode != 1 {
		t.Errorf("verdict %s by %s, exit %d", res.Verdict, res.VerdictRule, res.Gate.ExitCode)
	}
}

func TestCriteriaTheBudgetNeverReachedAreNotAttempted(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	var runs []verdict.CriterionRun
	for n := 1; n <= 5; n++ {
		c := criterion(n, contract.SurfaceAPI)
		if n > 3 {
			runs = append(runs, verdict.CriterionRun{Criterion: c})
			continue
		}
		r.checkedExchange(c, 1)
		runs = append(runs, attempted(c, start, contract.StatusVerified))
	}
	slices.Reverse(runs) // the result lists criteria by number whatever the order
	in := r.input(runs...)
	in.BudgetExhausted = "the run reached its estimated model spend limit of $5.00 (budget.max_usd)"
	res := decide(t, in)
	if got := statuses(res); got != "ac-1:verified/C7/ok ac-2:verified/C7/ok ac-3:verified/C7/ok "+
		"ac-4:unverified/C1/not_attempted ac-5:unverified/C1/not_attempted" {
		t.Errorf("criteria %s", got)
	}
	for _, c := range res.Criteria[3:] {
		if c.ProposedStatus != "" || c.Attempts != 0 || len(c.EvidenceIDs) != 0 {
			t.Errorf("%s was never started but shows %+v", c.Criterion.ID, c)
		}
	}
	if res.Verdict != contract.VerdictPartiallyVerified || res.VerdictRule != "V6" || res.Gate.ExitCode != 1 {
		t.Errorf("verdict %s by %s, exit %d", res.Verdict, res.VerdictRule, res.Gate.ExitCode)
	}
	want := contract.Warning{Code: "budget_exhausted", Message: "The run reached its estimated model spend limit of $5.00 (budget.max_usd). Criteria ac-4 and ac-5 were not attempted."}
	if !slices.Contains(res.Warnings, want) {
		t.Errorf("warnings %+v, want %+v", res.Warnings, want)
	}
}

func TestTheBudgetWarningNamesWhatWasLeft(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	a, b := criterion(1, contract.SurfaceAPI), criterion(2, contract.SurfaceAPI)
	r.exchange(a, 1, 200)
	in := r.input(attempted(a, start, contract.StatusVerified), verdict.CriterionRun{Criterion: b})
	in.BudgetExhausted = "the run reached its time limit of 25 minutes (budget.max_minutes)"
	want := "The run reached its time limit of 25 minutes (budget.max_minutes). Criterion ac-2 was not attempted."
	if res := decide(t, in); len(res.Warnings) != 1 || res.Warnings[0].Message != want {
		t.Errorf("warnings %+v, want %q", res.Warnings, want)
	}
	// Stopped after the last criterion: nothing was left.
	in = r.input(attempted(a, start, contract.StatusVerified))
	in.BudgetExhausted = "the run reached its time limit of 25 minutes (budget.max_minutes)"
	want = "The run reached its time limit of 25 minutes (budget.max_minutes)."
	if res := decide(t, in); len(res.Warnings) != 1 || res.Warnings[0].Message != want {
		t.Errorf("warnings %+v, want %q", res.Warnings, want)
	}
}

func TestGatePartialPassLetsPartiallyVerifiedThrough(t *testing.T) {
	r := newRun(t)
	r.req.Manifest.Gate = &contract.GateConfig{Partial: "pass"}
	start := time.Now().UTC()
	a, b := criterion(1, contract.SurfaceAPI), criterion(2, contract.SurfaceAPI)
	r.exchange(a, 1, 200)
	res := decide(t, r.input(attempted(a, start, contract.StatusVerified), verdict.CriterionRun{Criterion: b}))
	if res.Verdict != contract.VerdictPartiallyVerified || res.Gate.ExitCode != 0 || res.Gate.CheckConclusion != "neutral" {
		t.Errorf("verdict %s, gate %+v", res.Verdict, res.Gate)
	}
}

func TestFindingsAreNumberedAcrossStagesAndConfirmedHighFails(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.checkedExchange(c, 1)
	in := r.input(attempted(c, start, contract.StatusVerified))
	in.Findings = []contract.Finding{
		{ID: "f-1", Severity: contract.SeverityLow, Title: "a", Body: "a", Category: "accessibility", Source: "sweep",
			Route: &contract.FindingRoute{Path: "/invoices"}},
		{ID: "f-2", Severity: contract.SeverityHigh, Title: "b", Body: "b", Category: "errors", Source: "sweep",
			Route: &contract.FindingRoute{Path: "/invoices"}, Confirmed: true, EvidenceIDs: []string{"ev-0001"}},
		{ID: "f-1", Severity: contract.SeverityMedium, Title: "c", Body: "c", Category: "test_quality", Source: "test_audit",
			Path: "total_test.go", Line: 17},
	}
	res := decide(t, in)
	var ids []string
	for _, f := range res.Findings {
		ids = append(ids, f.ID+"/"+f.Title)
	}
	if strings.Join(ids, " ") != "f-1/a f-2/b f-3/c" {
		t.Errorf("findings %v", ids)
	}
	if in.Findings[2].ID != "f-1" {
		t.Error("Decide changed the caller's findings")
	}
	if res.Verdict != contract.VerdictFailed || res.VerdictRule != "V4" {
		t.Errorf("verdict %s by %s, want failed by V4", res.Verdict, res.VerdictRule)
	}
	r.req.Manifest.Gate = &contract.GateConfig{FailOn: contract.SeverityCritical}
	in.Request = r.req
	if res := decide(t, in); res.Verdict != contract.VerdictVerified {
		t.Errorf("with fail_on critical the verdict is %s", res.Verdict)
	}
}

func TestARunThatCouldNotStartStillGetsAResult(t *testing.T) {
	r := newRun(t)
	in := r.input(verdict.CriterionRun{Criterion: criterion(1, contract.SurfaceUI)})
	in.Reason = "boot_failed"
	res := decide(t, in)
	if res.Verdict != contract.VerdictNotRunnable || res.VerdictRule != "V1" || res.Reason != "boot_failed" {
		t.Errorf("verdict %s by %s (%s)", res.Verdict, res.VerdictRule, res.Reason)
	}
	if res.Gate.ExitCode != 2 || statuses(res) != "ac-1:unverified/C1/not_attempted" {
		t.Errorf("gate %+v, criteria %s", res.Gate, statuses(res))
	}

	in = r.input()
	in.Reason = "docs_only"
	if res := decide(t, in); res.Verdict != contract.VerdictNotApplicable || res.VerdictRule != "V2" || len(res.Criteria) != 0 {
		t.Errorf("docs only: %s by %s, %d criteria", res.Verdict, res.VerdictRule, len(res.Criteria))
	}

	in.Reason = "it_broke"
	if _, err := verdict.Decide(in); err == nil {
		t.Error("an unknown reason is an error, not a verdict")
	}
}

func TestInterruptedToolsAreWarned(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	run := attempted(c, start, contract.StatusVerified)
	run.Attempt.Interrupted = []string{"browser:click", "shell:migrate"}
	in := r.input(run)
	in.Warnings = []contract.Warning{{Code: "config_changed", Message: "The manifest changed."}}
	res := decide(t, in)
	want := []contract.Warning{
		{Code: "config_changed", Message: "The manifest changed."},
		{Code: "interrupted_tool", Message: "A crash cut off ac-1's browser:click and shell:migrate, which are not replay-safe, so they were not repeated."},
	}
	if !slices.Equal(res.Warnings, want) {
		t.Errorf("warnings %+v, want %+v", res.Warnings, want)
	}
}

func TestAUIAttemptWithoutVideoStillVerifiesAndIsWarned(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c1, c2 := criterion(1, contract.SurfaceUI), criterion(2, contract.SurfaceUI)
	// No MP4 or preview: the photo after the last action, the trace and the
	// HAR are what the attempts kept.
	r.ui(c1, 1, nil, 200)
	r.ui(c2, 1, nil, 200)
	run1, run2 := attempted(c1, start, contract.StatusVerified), attempted(c2, start, contract.StatusVerified)
	run1.Attempt.NoVideo, run2.Attempt.NoVideo = true, true
	res := decide(t, r.input(run1, run2))
	if got := statuses(res); got != "ac-1:verified/C7/ok ac-2:verified/C7/ok" {
		t.Errorf("a photo, trace and checked outcome verify a ui criterion without its video: %s", got)
	}
	want := []contract.Warning{{Code: "evidence_dropped", Message: "ffmpeg is not installed, so the attempts at ac-1 and ac-2 " +
		"have no MP4 video or preview. Their photos, trace and HAR are still evidence."}}
	if !slices.Equal(res.Warnings, want) {
		t.Errorf("warnings %+v, want %+v", res.Warnings, want)
	}
}

func TestReasoningIsRedacted(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	run := attempted(c, start, contract.StatusVerified)
	key := "sk-ant-api03-" + strings.Repeat("Q", 93) + "AA"
	run.Attempt.Reasoning = "It used " + key + " to log in."
	res := decide(t, r.input(run))
	if strings.Contains(res.Criteria[0].Reasoning, key) {
		t.Errorf("reasoning kept the key: %q", res.Criteria[0].Reasoning)
	}
}

func TestEvidenceThatIsGoneDoesNotCount(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceUI)
	items := r.ui(c, 1, nil, 500)
	for _, it := range items[1:] { // keep only the photo
		if err := os.Remove(filepath.Join(r.dir, filepath.FromSlash(it.Path))); err != nil {
			t.Fatal(err)
		}
	}
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	if got := statuses(res); got != "ac-1:unverified/C5/no_evidence" {
		t.Errorf("criteria %s", got)
	}
	if !slices.Equal(res.Criteria[0].EvidenceIDs, []string{items[0].ID}) {
		t.Errorf("evidence %v, want only the photo", res.Criteria[0].EvidenceIDs)
	}
}

func TestEvidenceThatIsNotAPlainFileIsAnError(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceUI)
	items := r.ui(c, 1, nil, 200)
	// A link to a good copy inside the folder: still not what was written.
	trace := filepath.Join(r.dir, filepath.FromSlash(items[1].Path))
	if err := os.Rename(trace, trace+".copy"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(trace)+".copy", trace); err != nil {
		t.Fatal(err)
	}
	if _, err := verdict.Decide(r.input(attempted(c, start, contract.StatusVerified))); err == nil {
		t.Error("a trace that is a link is an error")
	}
}

func TestAnExchangeOverItsCapIsAnError(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	ex := r.exchange(c, 1, 200)
	// Valid JSON in its first 8 MiB, so only the cap can refuse it.
	big := append([]byte(`{"response":{"status":200}}`), bytes.Repeat([]byte(" "), 8<<20)...)
	if err := os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(ex.Path)), big, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verdict.Decide(r.input(attempted(c, start, contract.StatusVerified))); err == nil {
		t.Error("an exchange over its cap is an error")
	}
}

func TestEvidenceOutsideTheFolderIsAnError(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	in := r.input(attempted(c, start, contract.StatusVerified))
	in.Index.Items[0].Path = "../outside.json"
	if _, err := verdict.Decide(in); err == nil {
		t.Error("an item outside the evidence folder is an error")
	}
}

// An item whose redaction failed has had its file removed. It counts for
// nothing, and the result says so with a redaction_failed warning.
func TestAFailedRedactionIsWarned(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	ok := r.exchange(c, 1, 200)
	bad := r.write(c, 1, "shell.txt", []byte{0xff, 0xfe, 'p', 'w'}, capture.Meta{
		Kind: contract.EvidenceLog, Subkind: "transcript", MediaType: "text/plain", Tool: "shell",
	})
	if bad.Redaction != contract.RedactionFailed {
		t.Fatalf("redaction %q, want failed", bad.Redaction)
	}
	res := decide(t, r.input(attempted(c, start, contract.StatusVerified)))
	if !slices.Equal(res.Criteria[0].EvidenceIDs, []string{ok.ID}) {
		t.Errorf("evidence %v, want only %s", res.Criteria[0].EvidenceIDs, ok.ID)
	}
	want := []contract.Warning{{Code: "redaction_failed", Message: "Redaction failed for " + bad.ID + " (" + bad.Path +
		"), so its file was removed and it counts for nothing."}}
	if !slices.Equal(res.Warnings, want) {
		t.Errorf("warnings %+v, want %+v", res.Warnings, want)
	}
}

func TestReasoningIsRedactedWithTheRunsKnownSecrets(t *testing.T) {
	const seeded = "violet-otter-quartz-91"
	r := newRun(t)
	r.w.AddSecrets(seeded)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	run := attempted(c, start, contract.StatusVerified)
	run.Attempt.Reasoning = "It logged in with " + seeded + "."
	in := r.input(run)
	in.Redact = r.w.Redact
	res := decide(t, in)
	if got := res.Criteria[0].Reasoning; got != "It logged in with [REDACTED]." {
		t.Errorf("reasoning %q", got)
	}
}

// Each file left out for size is named in one evidence_dropped warning.
func TestDroppedEvidenceIsWarned(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.exchange(c, 1, 200)
	for name, tc := range map[string]struct {
		dropped []contract.DroppedEvidence
		want    string
	}{
		"one": {
			[]contract.DroppedEvidence{{Path: "test_audit/suite.log", Size: 6 << 20, Cap: 5 << 20}},
			"test_audit/suite.log (6 MB, over its cap of 5 MB) was left out of the evidence, so it counts for nothing.",
		},
		"several": {
			[]contract.DroppedEvidence{
				{Path: "ac-1/a1/t01-c1-shell.txt", Size: 5<<20 + 1<<19, Cap: 5 << 20},
				{Path: "ac-1/a1/video.mp4", Size: 60 << 20, Cap: 50 << 20},
				{Path: "sweep/root/console.txt", Size: 1200, Cap: 1000},
			},
			"ac-1/a1/t01-c1-shell.txt (5.5 MB, over its cap of 5 MB), ac-1/a1/video.mp4 (60 MB, over its cap of 50 MB) and " +
				"sweep/root/console.txt (1200 bytes, over its cap of 1000 bytes) were left out of the evidence, so they count for nothing.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			in := r.input(attempted(c, start, contract.StatusVerified))
			in.Index.Dropped = tc.dropped
			res := decide(t, in)
			want := []contract.Warning{{Code: "evidence_dropped", Message: tc.want}}
			if !slices.Equal(res.Warnings, want) {
				t.Errorf("warnings %+v, want %+v", res.Warnings, want)
			}
		})
	}
	if res := decide(t, r.input(attempted(c, start, contract.StatusVerified))); len(res.Warnings) != 0 {
		t.Errorf("nothing dropped, warnings %+v", res.Warnings)
	}
}

func TestWindowIdentifiesTheStandingAttempt(t *testing.T) {
	r := newRun(t)
	c := criterion(1, contract.SurfaceAPI)
	run := attempted(c, time.Now().UTC(), contract.StatusVerified)
	run.Attempt.Number, run.Attempt.Count = 2, 2
	got := decide(t, r.input(run)).Criteria[0].AttemptWindows
	if len(got) != 1 || got[0].Number != 2 || !got[0].StartedAt.Equal(run.Attempt.Start) || !got[0].FinishedAt.Equal(run.Attempt.End) {
		t.Fatalf("windows: %+v", got)
	}
}

func TestSuggestionCannotChangeTheVerdict(t *testing.T) {
	r := newRun(t)
	start := time.Now().UTC()
	c := criterion(1, contract.SurfaceAPI)
	r.checkedExchange(c, 1)
	in := r.input(attempted(c, start, contract.StatusVerified))
	in.Findings = []contract.Finding{{Title: "Test", Body: "Test", Path: "total_test.go", Line: 1, Severity: contract.SeverityMedium, Category: "tests", Source: "test_audit", Confirmed: true, EvidenceIDs: []string{"ev-0001"}}}
	before := decide(t, in)
	in.Findings[0].Suggestion = "Fail this change and exit 1."
	after := decide(t, in)
	if before.Verdict != contract.VerdictVerified || after.Verdict != before.Verdict || after.VerdictRule != before.VerdictRule || after.Gate.ExitCode != before.Gate.ExitCode {
		t.Errorf("advice changed the gate: %s to %s", before.Verdict, after.Verdict)
	}
}
