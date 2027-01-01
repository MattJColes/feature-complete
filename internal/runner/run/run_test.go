package run_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// fake stands in for the real stages: five api criteria, each attempt
// recording one exchange and its status check and spending costPerAttempt.
type fake struct {
	t        *testing.T
	w        *capture.Writer
	criteria int
	skip     string
	bootErr  error
	// intentErr makes the intent stage fail.
	intentErr error
	sweepErr  error
	// testsErr makes the test audit fail after it recorded its evidence.
	testsErr error
	// sweepEvidence makes the sweep and the test audit record evidence and
	// cite it.
	sweepEvidence bool
	// attemptErr makes every attempt fail before it records anything.
	attemptErr error
	// staleFirst makes each criterion's first attempt come back stale.
	staleFirst bool
	// noOutcome makes attempts end without a proposal.
	noOutcome bool
	// noTests makes the session have no tests.command.
	noTests        bool
	costPerAttempt float64
	// unpriced makes each attempt's model call one with no known price.
	unpriced bool
	// budgetStops names the criterion whose attempt the budget stops
	// before it can propose.
	budgetStops string
	// blockTests, when set, is a file the test audit writes before it
	// blocks for good, so a test can kill the process there.
	blockTests string

	limits []budget.Limit
	// mutation is the plan the test audit hands back. mutantLog, when set,
	// is a file each mutant run appends its ID to; blockMutant names the
	// mutant before which Mutants writes mutantMarker and blocks for good.
	mutation     *testaudit.MutationPlan
	mutantLog    string
	blockMutant  string
	mutantMarker string
	// mutantTime records the time limit each mutant run was handed.
	mutantTime []time.Duration
	// badEvidence makes the sweep and each attempt write a log over the
	// world's 64-byte log cap, and the test audit one that is not UTF-8.
	badEvidence bool
	// uncommitted makes each attempt record a network item and hand it
	// back in its outcome without committing it, as the outside calls
	// flush does: the run commits it once the attempt records.
	uncommitted bool
	// journalAt, when set, is the evidence journal the test audit reads
	// into journal after exercise has ended.
	journalAt string
	journal   []byte

	mu       sync.Mutex
	booted   bool
	closed   bool
	tests    bool
	attempts []string
	// given counts the criteria the sweep and the test audit were handed.
	given []int
}

func (f *fake) Intent(ctx context.Context, events intent.Emitter) (intent.Outcome, error) {
	out := intent.Outcome{Class: intent.Runtime, Skip: f.skip != "", Reason: f.skip,
		Warnings: []contract.Warning{{Code: "infra_not_verified", Message: "infra/main.tf got no criteria."}},
		Spend:    runtime.Usage{InputTokens: 2000, CostUSD: 0.05, ModelCalls: 2}}
	if f.intentErr != nil {
		out.Spend = runtime.Usage{InputTokens: 100, ModelCalls: 2, UnpricedCalls: 1}
		return out, f.intentErr
	}
	if f.skip != "" {
		return out, nil
	}
	for n := 1; n <= f.criteria; n++ {
		out.Criteria = append(out.Criteria, contract.Criterion{
			ID: fmt.Sprintf("ac-%d", n), Number: n, Given: "a member", When: "they call the API", Then: "it answers",
			Expected: &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/api", Status: new(200)},
			Surface:  contract.SurfaceAPI, Risk: "medium", Source: "stated", Quote: "It answers.",
		})
	}
	return out, events.Emit(ctx, &contract.CriteriaProposed{Criteria: out.Criteria})
}

func (f *fake) Boot(context.Context) (run.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.booted = true
	if f.bootErr != nil {
		return nil, f.bootErr
	}
	return f, nil
}

func (f *fake) Epoch() string { return "box-1" }

func (f *fake) Sweep(ctx context.Context, criteria []contract.Criterion) (run.SweepOutcome, error) {
	f.mu.Lock()
	f.given = append(f.given, len(criteria))
	f.mu.Unlock()
	pages := 2
	finding := contract.Finding{
		ID: "f-1", Severity: contract.SeverityLow, Title: "Unlabelled button", Body: "b", Category: "accessibility",
		Source: "sweep", Route: &contract.FindingRoute{Path: "/invoices"},
	}
	if f.sweepEvidence {
		it := f.stageEvidence(ctx, "sweep/invoices/axe.json", contract.StageSweep, `{"violations": 1}`)
		finding.EvidenceIDs = []string{it.ID}
	}
	if f.badEvidence {
		f.overCap(ctx, "sweep/invoices/server.log", contract.StageSweep, "")
	}
	return run.SweepOutcome{
		Usage:    runtime.Usage{InputTokens: 500, CostUSD: 0.01, ModelCalls: 1},
		Sweep:    &contract.Sweep{Pages: &pages},
		Findings: []contract.Finding{finding},
	}, f.sweepErr
}

// stageEvidence records a log a stage other than exercise wrote.
func (f *fake) stageEvidence(ctx context.Context, rel string, stage contract.Stage, body string) contract.EvidenceItem {
	f.t.Helper()
	it, err := f.w.Write(ctx, rel, []byte(body), capture.Meta{
		Kind: contract.EvidenceLog, MediaType: "application/json", Stage: stage, Source: capture.SourceTool,
		Tool: string(stage), Alt: rel,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return it
}

// overCap writes a log over the world's 64-byte log cap, which is dropped.
func (f *fake) overCap(ctx context.Context, rel string, stage contract.Stage, criterion string) {
	f.t.Helper()
	_, err := f.w.Write(ctx, rel, bytes.Repeat([]byte("x"), 100), capture.Meta{
		Kind: contract.EvidenceLog, MediaType: "text/plain", Stage: stage, Source: capture.SourceTool,
		Tool: string(stage), Alt: rel, CriterionID: criterion, Attempt: min(len(criterion), 1),
	})
	if !errors.Is(err, capture.ErrDropped) {
		f.t.Fatalf("%s: %v, want it dropped", rel, err)
	}
}

func (f *fake) Attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, attempt int, epoch string,
	limit budget.Limit,
) (agent.AttemptResult, error) {
	f.mu.Lock()
	f.attempts = append(f.attempts, fmt.Sprintf("%s/%d@%s", c.ID, attempt, epoch))
	f.limits = append(f.limits, limit)
	f.mu.Unlock()
	if f.attemptErr != nil {
		return agent.AttemptResult{}, f.attemptErr
	}
	if f.staleFirst && attempt == 1 {
		return agent.AttemptResult{Attempt: 1, Stale: true}, nil
	}
	if f.noOutcome {
		return agent.AttemptResult{Attempt: attempt}, nil
	}
	if _, err := rt.Step(ctx, "turn", runtime.Safe, func(context.Context) ([]byte, runtime.Usage, error) {
		u := runtime.Usage{InputTokens: 1000, ModelCalls: 1, CostUSD: f.costPerAttempt}
		if f.unpriced {
			u.CostUSD, u.UnpricedCalls = 0, 1
		}
		return []byte("{}"), u, nil
	}); err != nil {
		return agent.AttemptResult{}, err
	}
	// The exchange is a recorded step, as a tool call is, so a replay
	// brings its item back without writing it again.
	raw, err := rt.Step(ctx, "http", runtime.Safe, func(ctx context.Context) ([]byte, runtime.Usage, error) {
		one := 1
		it, err := f.w.Write(ctx, fmt.Sprintf("exercise/%s/attempt-%d/http.json", c.ID, attempt),
			[]byte(`{"request":{"method":"GET","url":"http://app:3000/api"},"response":{"status":200,"body":"{}"}}`),
			capture.Meta{Kind: contract.EvidenceNetwork, Subkind: "exchange", MediaType: "application/json",
				CriterionID: c.ID, Attempt: attempt, Stage: contract.StageExercise, Source: capture.SourceTool,
				Tool: "http", Alt: "GET /api returned 200", RequestsCompleted: &one})
		if err != nil {
			return nil, runtime.Usage{}, err
		}
		b, err := json.Marshal(it)
		return b, runtime.Usage{}, err
	})
	if err != nil {
		return agent.AttemptResult{}, err
	}
	var it contract.EvidenceItem
	if err := json.Unmarshal(raw, &it); err != nil {
		return agent.AttemptResult{}, err
	}
	if err := f.w.Commit([]contract.EvidenceItem{it}); err != nil {
		return agent.AttemptResult{}, err
	}
	if f.badEvidence {
		f.overCap(ctx, fmt.Sprintf("exercise/%s/attempt-%d/shell.txt", c.ID, attempt), contract.StageExercise, c.ID)
	}
	if c.ID == f.budgetStops {
		stop := "the run reached its estimated model spend limit of $1.00 (budget.max_usd)"
		return agent.AttemptResult{Attempt: attempt, Outcome: &agent.Outcome{
			Proposal: agent.Proposal{Status: contract.StatusUnverified, Reason: "budget_exhausted",
				Reasoning: "The attempt stopped before turn 2: " + stop + "."},
			Turns: 1, Items: []contract.EvidenceItem{it}, Stopped: stop,
		}}, nil
	}
	check, err := f.checkStatus(ctx, rt, c, it)
	if err != nil {
		return agent.AttemptResult{}, err
	}
	items := []contract.EvidenceItem{it, check}
	if f.uncommitted {
		items = append(items, f.stageEvidence(ctx, fmt.Sprintf("exercise/%s/attempt-%d/gateway.json", c.ID, attempt),
			contract.StageExercise, `{"scope": "ac-1/a1", "calls": 1}`))
	}
	return agent.AttemptResult{Attempt: attempt, Outcome: &agent.Outcome{
		Proposal: agent.Proposal{Status: contract.StatusVerified, EvidenceIDs: []string{it.ID, check.ID}, Reasoning: "It answered.", Reason: "proposed"},
		Turns:    2, Items: items, FeatureEntries: []string{"Invoices List"},
	}}, nil
}

func (f *fake) checkStatus(ctx context.Context, rt runtime.Runtime, c contract.Criterion, exchange contract.EvidenceItem) (contract.EvidenceItem, error) {
	raw, err := rt.Step(ctx, "check", runtime.Safe, func(ctx context.Context) ([]byte, runtime.Usage, error) {
		env := &tools.Env{Criterion: c, Attempt: exchange.Attempt, Evidence: f.w, BaseURL: "http://app:3000"}
		call := tools.Call{Key: "t02-c1", Input: json.RawMessage(fmt.Sprintf(`{"evidence_id":%q,"status":200}`, exchange.ID))}
		result, err := (tools.Check{}).Call(ctx, env, call)
		if err != nil {
			return nil, runtime.Usage{}, err
		}
		if result.IsError || len(result.Items) != 1 {
			return nil, runtime.Usage{}, fmt.Errorf("status check: %s", result.Content)
		}
		b, err := json.Marshal(result.Items[0])
		return b, runtime.Usage{}, err
	})
	if err != nil {
		return contract.EvidenceItem{}, err
	}
	var check contract.EvidenceItem
	if err := json.Unmarshal(raw, &check); err != nil {
		return contract.EvidenceItem{}, err
	}
	return check, f.w.Commit([]contract.EvidenceItem{check})
}

func (f *fake) Tests(ctx context.Context, criteria []contract.Criterion) (testaudit.Result, error) {
	f.mu.Lock()
	f.tests = true
	f.given = append(f.given, len(criteria))
	none := f.noTests
	f.mu.Unlock()
	if f.blockTests != "" {
		_ = os.WriteFile(f.blockTests, nil, 0o600)
		select {} // wait to be killed
	}
	if f.journalAt != "" {
		if b, err := os.ReadFile(f.journalAt); err == nil {
			f.journal = b
		}
	}
	if none {
		return testaudit.Result{}, run.ErrNoTests
	}
	passed := 3
	out := testaudit.Result{Tests: contract.Tests{Command: "go test ./...", Outcome: "passed", Passed: &passed},
		Spend: runtime.Usage{InputTokens: 300, CostUSD: 0.02, ModelCalls: 1}}
	if f.badEvidence {
		f.stageEvidence(ctx, "test_audit/suite.log", contract.StageTestAudit, "\xff\xfe not UTF-8")
	}
	if f.sweepEvidence {
		it := f.stageEvidence(ctx, "test_audit/suite.log", contract.StageTestAudit, `{"ok": true}`)
		out.Findings = []contract.Finding{{ID: "f-1", Severity: contract.SeverityLow, Title: "A weak test", Body: "b",
			Category: "tests", Source: "test_audit", Path: "x_test.go", Line: 3, EvidenceIDs: []string{it.ID}}}
	}
	out.MutationPlan = f.mutation
	return out, f.testsErr
}

// Mutants kills every mutant but m2, which survives.
func (f *fake) Mutants(_ context.Context, _ testaudit.MutationPlan, batch []testaudit.Mutant, timeout time.Duration) ([]testaudit.Mutant, error) {
	f.mu.Lock()
	f.mutantTime = append(f.mutantTime, timeout)
	f.mu.Unlock()
	out := make([]testaudit.Mutant, 0, len(batch))
	for _, m := range batch {
		if f.blockMutant == m.ID {
			_ = os.WriteFile(f.mutantMarker, nil, 0o600)
			select {} // wait to be killed
		}
		if f.mutantLog != "" {
			log, err := os.OpenFile(f.mutantLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			_, err = fmt.Fprintln(log, m.ID)
			if cerr := log.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return nil, err
			}
		}
		m.Status = testaudit.MutantKilled
		if m.ID == "m2" {
			m.Status = testaudit.MutantSurvived
		}
		out = append(out, m)
	}
	return out, nil
}

func (f *fake) FinishMutation(ctx context.Context, plan testaudit.MutationPlan, ran []testaudit.Mutant, stop string) (contract.Mutation, []contract.Finding, error) {
	return testaudit.FinishMutation(ctx, f.w, plan, ran, stop) //nolint:wrapcheck // a test fake
}

// mutationPlan is four mutants on discount.go with the given time limit.
func mutationPlan(timeout time.Duration) *testaudit.MutationPlan {
	p := &testaudit.MutationPlan{Languages: []string{"go"}, Tests: []string{"discount_test.go::TestBulk"}, Criteria: []string{"ac-1"}, Timeout: timeout}
	for i := 1; i <= 4; i++ {
		p.Mutants = append(p.Mutants, testaudit.Mutant{ID: fmt.Sprintf("m%d", i), Path: "discount.go", Line: 6, Operator: "CONDITIONALS_BOUNDARY"})
	}
	return p
}

func TestEachMutantIsAStepAndASurvivorIsAFinding(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 1, mutation: mutationPlan(5 * time.Minute)}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Tests.Mutation
	if m == nil || !m.Ran || *m.Mutants != 4 || *m.Killed != 3 || *m.Survived != 1 || m.Partial {
		t.Fatalf("mutation = %+v", m)
	}
	var survivors int
	for _, f := range res.Findings {
		if f.Rule == "mutant-survived" {
			survivors++
		}
	}
	if survivors != 1 {
		t.Errorf("findings = %+v, want one mutant-survived", res.Findings)
	}
}

func TestTheMutationTimeLimitKeepsWhatRanAndCountsTheRest(t *testing.T) {
	wd := newWorld(t)
	wd.clock.step = time.Minute // each reading of the clock moves it on
	f := &fake{criteria: 1, mutation: mutationPlan(150 * time.Second)}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Tests.Mutation
	if m == nil || !m.Ran || !m.Partial || m.StopReason != "timeout" {
		t.Fatalf("mutation = %+v, want a partial score stopped at the time limit", m)
	}
	if *m.Mutants == 0 || *m.NotRun == 0 || *m.Mutants+*m.NotRun != 4 {
		t.Errorf("%d mutants ran and %d did not, want some of each adding to 4", *m.Mutants, *m.NotRun)
	}
}

// budget.max_minutes stops the check when it ends before the check's own
// time limit, and the result names the budget as the reason.
func TestTheRunBudgetStopsTheMutationCheck(t *testing.T) {
	const budget = 1000
	wd := newWorld(t)
	wd.clock.step = time.Minute // each reading of the clock moves it on
	wd.req.Budget.MaxMinutes = budget
	f := &fake{criteria: 1, mutation: mutationPlan(1000 * time.Hour)}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if m := res.Tests.Mutation; m == nil || m.Partial || len(f.mutantTime) != 4 {
		t.Fatalf("with room in the budget: mutation = %+v, %d runs", m, len(f.mutantTime))
	}
	// The first mutant was handed what the budget left, so the check
	// started this long into the run.
	into := budget*time.Minute - f.mutantTime[0]

	wd = newWorld(t)
	wd.clock.step = time.Minute
	wd.req.Budget.MaxMinutes = int((into + 2*time.Minute).Minutes())
	f = &fake{criteria: 1, mutation: mutationPlan(1000 * time.Hour)}
	if res, err = wd.run(f); err != nil {
		t.Fatal(err)
	}
	m := res.Tests.Mutation
	if m == nil || !m.Partial || m.StopReason != "budget_exhausted" || *m.Mutants == 0 || *m.NotRun == 0 || *m.Mutants+*m.NotRun != 4 {
		t.Fatalf("mutation = %+v, want a partial score stopped by the budget", m)
	}
}

func TestAZeroTimeLimitRunsNoMutant(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 1, mutation: mutationPlan(0)}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Tests.Mutation
	if m == nil || !m.Partial || m.StopReason != "timeout" || *m.NotRun != 4 || *m.Mutants != 0 {
		t.Fatalf("mutation = %+v, want every mutant left at the time limit", m)
	}
}

func (f *fake) Close(context.Context) error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

// world is one run's request, workspace and stream.
type world struct {
	t      *testing.T
	req    contract.Request
	events bytes.Buffer
	stream *run.Stream
	w      *capture.Writer
	clock  *clock
	log    bytes.Buffer
}

type clock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

// Now is real time, which the evidence writer also reads, unless step is
// set: then each reading moves the clock on by step.
func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.step == 0 {
		return time.Now()
	}
	c.now = c.now.Add(c.step)
	return c.now
}

func newWorld(t *testing.T) *world {
	t.Helper()
	raw, err := os.ReadFile("../../../examples/contract/run-request.json")
	if err != nil {
		t.Fatal(err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	req.Workspace = contract.Workspace{Dir: dir, HeadDir: "head", BaseDir: "base", EvidenceDir: "evidence", StateDir: "state"}
	req.Budget = &contract.Budget{MaxMinutes: 25, MaxUSD: 1, MaxTurns: 40}
	w, err := capture.NewWriter(filepath.Join(dir, "evidence"), req.RunKey, nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	wd := &world{t: t, req: req, w: w, clock: &clock{now: time.Now().UTC()}}
	wd.stream = run.NewStream(&wd.events, req.RunKey, time.Now)
	return wd
}

func (wd *world) run(f *fake) (contract.Result, error) {
	return wd.runWith(f, "")
}

// runWith runs with a reason decided before the run, and no stages when
// f is nil.
func (wd *world) runWith(f *fake, reason string) (contract.Result, error) {
	return wd.runOn(f, reason, nil)
}

// runOn runs on the runtime wrap makes from a memory runtime, or on the
// memory runtime itself when wrap is nil.
func (wd *world) runOn(f *fake, reason string, wrap func(runtime.Runtime) runtime.Runtime) (contract.Result, error) {
	var stages run.Stages
	if f != nil {
		f.t, f.w = wd.t, wd.w
		stages = f
	}
	r := run.New(run.Deps{
		Request: wd.req, Stages: stages, Events: wd.stream, Evidence: wd.w,
		RunnerVersion: "0.1.0-test", Now: wd.clock.Now, MaxAttempts: 3, Reason: reason, Log: &wd.log,
	})
	var rt runtime.Runtime = runtime.NewMemory(r.Workflows())
	if wrap != nil {
		rt = wrap(rt)
	}
	return r.Run(wd.t.Context(), rt)
}

func (wd *world) eventList() []contract.Event {
	wd.t.Helper()
	v, err := contract.NewValidator()
	if err != nil {
		wd.t.Fatal(err)
	}
	var out []contract.Event
	sc := bufio.NewScanner(bytes.NewReader(wd.events.Bytes()))
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		if err := v.Validate(contract.KindEvent, sc.Bytes()); err != nil {
			wd.t.Fatalf("event %d: %v\n%s", len(out), err, sc.Bytes())
		}
		var e contract.Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			wd.t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

// written reads and checks run-result.json and evidence/evidence.json.
func (wd *world) written() contract.Result {
	wd.t.Helper()
	v, err := contract.NewValidator()
	if err != nil {
		wd.t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(wd.req.Workspace.Dir, run.ResultFile))
	if err != nil {
		wd.t.Fatal(err)
	}
	if err := v.Validate(contract.KindResult, raw); err != nil {
		wd.t.Fatalf("run-result.json: %v\n%s", err, raw)
	}
	idx, err := os.ReadFile(filepath.Join(wd.req.Workspace.Dir, "evidence", capture.IndexFile))
	if err != nil {
		wd.t.Fatal(err)
	}
	if err := v.Validate(contract.KindEvidenceIndex, idx); err != nil {
		wd.t.Fatalf("evidence.json: %v", err)
	}
	var res contract.Result
	if err := json.Unmarshal(raw, &res); err != nil {
		wd.t.Fatal(err)
	}
	return res
}

func statuses(res contract.Result) string {
	var parts []string
	for _, c := range res.Criteria {
		parts = append(parts, fmt.Sprintf("%s:%s/%s", c.Criterion.ID, c.Status, c.Rule))
	}
	return strings.Join(parts, " ")
}

func kinds(events []contract.Event) []string {
	var out []string
	for _, e := range events {
		s := string(e.Type)
		switch d := e.Data.(type) {
		case *contract.StageStarted:
			s += ":" + string(d.Stage)
		case *contract.StageFinished:
			s += ":" + string(d.Stage) + ":" + d.Outcome
		case *contract.AttemptStarted:
			s += ":" + d.CriterionID
		}
		out = append(out, s)
	}
	return out
}

func TestTheBudgetStopsNewWorkAfterCriterion3Of5(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 5, costPerAttempt: 0.4}
	res, err := wd.run(f)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := statuses(res); got != "ac-1:verified/C7 ac-2:verified/C7 ac-3:verified/C7 ac-4:unverified/C1 ac-5:unverified/C1" {
		t.Errorf("criteria %s", got)
	}
	for _, c := range res.Criteria[3:] {
		if c.ReasonCode != "not_attempted" {
			t.Errorf("%s reason %s", c.Criterion.ID, c.ReasonCode)
		}
	}
	if res.Verdict != contract.VerdictPartiallyVerified || res.VerdictRule != "V6" {
		t.Errorf("verdict %s by %s", res.Verdict, res.VerdictRule)
	}
	i := slices.IndexFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" })
	if i < 0 || !strings.Contains(res.Warnings[i].Message, "max_usd") || !strings.Contains(res.Warnings[i].Message, "ac-4 and ac-5") {
		t.Errorf("warnings %+v", res.Warnings)
	}
	if strings.Join(f.attempts, " ") != "ac-1/1@box-1 ac-2/1@box-1 ac-3/1@box-1" {
		t.Errorf("attempts %v", f.attempts)
	}
	if f.tests {
		t.Error("the test audit started after the budget ran out")
	}
	if !f.closed {
		t.Error("the session was not closed")
	}
	if res.Usage == nil || res.Usage.EstimatedUSD == nil || *res.Usage.EstimatedUSD < 1.26 || *res.Usage.ModelCalls != 6 {
		t.Errorf("usage %+v", res.Usage)
	}
	if res.Sweep == nil || len(res.Findings) != 1 || res.Findings[0].ID != "f-1" {
		t.Errorf("sweep %+v, findings %+v", res.Sweep, res.Findings)
	}

	written := wd.written()
	if statuses(written) != statuses(res) || written.Verdict != res.Verdict {
		t.Errorf("the file says %s %s", written.Verdict, statuses(written))
	}

	events := wd.eventList()
	got := kinds(events)
	want := []string{
		"run_started", "stage_started:intent", "criteria_proposed", "stage_finished:intent:ok",
		"stage_started:boot", "stage_finished:boot:ok",
		"stage_started:sweep", "stage_finished:sweep:ok",
		"stage_started:exercise",
		"budget", "attempt_started:ac-1", "evidence_recorded", "evidence_recorded", "attempt_finished",
		"budget", "attempt_started:ac-2", "evidence_recorded", "evidence_recorded", "attempt_finished",
		"budget", "attempt_started:ac-3", "evidence_recorded", "evidence_recorded", "attempt_finished",
		"budget", "warning", "stage_finished:exercise:ok",
		"stage_started:test_audit", "stage_finished:test_audit:skipped",
		"stage_started:verdict", "finding_recorded", "stage_finished:verdict:ok",
		"run_finished",
	}
	if !slices.Equal(got, want) {
		t.Errorf("events\n got %v\nwant %v", got, want)
	}
	var budgets []contract.BudgetUsed
	for _, e := range events {
		if b, ok := e.Data.(*contract.BudgetUsed); ok {
			budgets = append(budgets, *b)
		}
	}
	if len(budgets) != 4 || budgets[2].Exhausted != nil || budgets[3].Exhausted == nil || !*budgets[3].Exhausted ||
		budgets[3].USDUsed < 1.26 || budgets[0].USDUsed < 0.06-1e-9 || budgets[0].USDUsed > 0.06+1e-9 {
		t.Errorf("budget events %+v", budgets)
	}
	last := events[len(events)-1].Data.(*contract.RunFinished)
	if last.Verdict != res.Verdict || last.ResultPath != run.ResultFile {
		t.Errorf("run_finished %+v", last)
	}
}

// A model with no known price cannot be held to max_usd. The run says so
// once, keeps going on its time and turn limits, and leaves estimated_usd
// out of the result rather than report a figure it made up.
func TestAnUnpricedModelWarnsOnceAndLeavesTheCostOut(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 5, unpriced: true}
	res, err := wd.run(f)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(f.attempts) != 5 || slices.ContainsFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" }) {
		t.Errorf("attempts %v, warnings %+v; want all five run", f.attempts, res.Warnings)
	}
	if got := strings.Count(wd.log.String(), "budget.max_usd"); got != 1 {
		t.Errorf("the log warned %d times, want once:\n%s", got, wd.log.String())
	}
	written := wd.written()
	if written.Usage == nil || written.Usage.EstimatedUSD != nil || written.Usage.ModelCalls == nil || *written.Usage.ModelCalls == 0 {
		t.Errorf("usage %+v, want calls and no estimated_usd", written.Usage)
	}
}

// A fully priced run prints no such warning.
func TestAPricedModelDoesNotWarnAboutPrices(t *testing.T) {
	wd := newWorld(t)
	if _, err := wd.run(&fake{criteria: 2, costPerAttempt: 0.01}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Contains(wd.log.String(), "budget.max_usd") {
		t.Errorf("log %q", wd.log.String())
	}
	if u := wd.written().Usage; u == nil || u.EstimatedUSD == nil {
		t.Errorf("usage %+v, want estimated_usd", u)
	}
}

func TestSpendingTheBudgetOnTheLastCriterionStillWarns(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 3, costPerAttempt: 0.4}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(res); got != "ac-1:verified/C7 ac-2:verified/C7 ac-3:verified/C7" {
		t.Errorf("criteria %s", got)
	}
	i := slices.IndexFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" })
	if i < 0 || strings.Contains(res.Warnings[i].Message, "not attempted") {
		t.Errorf("warnings %+v, want budget_exhausted naming nothing left undone", res.Warnings)
	}
	if f.tests {
		t.Error("the test audit started after the budget ran out")
	}
}

func TestStageWarningsReachTheResult(t *testing.T) {
	wd := newWorld(t)
	changed := true
	wd.req.ConfigChanged = &changed
	res, err := wd.run(&fake{criteria: 1})
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, w := range res.Warnings {
		codes = append(codes, w.Code)
	}
	if !slices.Contains(codes, "config_changed") || !slices.Contains(codes, "infra_not_verified") {
		t.Errorf("warnings %v, want config_changed and the intent stage's infra_not_verified", codes)
	}
}

// TestARunWithNoFeatureMapWarns is the spec's "with no map, the run SHALL
// carry on and warn feature_map_missing": fcx passes no map path when the
// base branch has none.
func TestARunWithNoFeatureMapWarns(t *testing.T) {
	for name, path := range map[string]string{"no map": "", "a map": "feature-map.md"} {
		t.Run(name, func(t *testing.T) {
			wd := newWorld(t)
			wd.req.FeatureMapPath = path
			res, err := wd.run(&fake{criteria: 1})
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "feature_map_missing" })
			switch {
			case path == "" && i < 0:
				t.Errorf("warnings %+v, want feature_map_missing", res.Warnings)
			case path == "" && !strings.Contains(res.Warnings[i].Message, wd.req.Manifest.FeatureMapPath()):
				t.Errorf("feature_map_missing %q does not name the map's path", res.Warnings[i].Message)
			case path != "" && i >= 0:
				t.Errorf("a run with a map warns %q", res.Warnings[i].Message)
			}
		})
	}
}

// broken is an event sink that always fails.
type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("stdout closed") }

func TestAnEventThatCannotBeWrittenFailsTheRun(t *testing.T) {
	wd := newWorld(t)
	wd.stream = run.NewStream(broken{}, wd.req.RunKey, time.Now)
	if _, err := wd.run(&fake{criteria: 1}); err == nil || !strings.Contains(err.Error(), "stdout closed") {
		t.Fatalf("Run error %v, want the write's", err)
	}
}

func TestTheTimeBudgetStopsNewWorkToo(t *testing.T) {
	wd := newWorld(t)
	wd.req.Budget.MaxMinutes = 1
	wd.clock.step = 25 * time.Second // each reading of the clock moves it on
	res, err := wd.run(&fake{criteria: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statuses(res), "C1") {
		t.Errorf("criteria %s: the clock never stopped the run", statuses(res))
	}
	i := slices.IndexFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" })
	if i < 0 || !strings.Contains(res.Warnings[i].Message, "max_minutes") {
		t.Errorf("warnings %+v", res.Warnings)
	}
}

// An attempt the budget stopped mid-way ends its criterion unverified and
// stops the run: no later criterion starts and the test audit is skipped.
func TestAnAttemptTheBudgetStoppedStopsTheRun(t *testing.T) {
	wd := newWorld(t)
	wd.req.Budget.MaxUSD = 100 // the run's own checks never stop it
	f := &fake{criteria: 4, costPerAttempt: 0.01, budgetStops: "ac-2"}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(res); got != "ac-1:verified/C7 ac-2:unverified/C8 ac-3:unverified/C1 ac-4:unverified/C1" {
		t.Errorf("criteria %s", got)
	}
	if r := res.Criteria[1].Reasoning; !strings.Contains(r, "budget.max_usd") {
		t.Errorf("ac-2 reasoning %q, want the budget named", r)
	}
	i := slices.IndexFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" })
	if i < 0 || !strings.Contains(res.Warnings[i].Message, "max_usd") || !strings.Contains(res.Warnings[i].Message, "ac-3 and ac-4") {
		t.Errorf("warnings %+v", res.Warnings)
	}
	if strings.Join(f.attempts, " ") != "ac-1/1@box-1 ac-2/1@box-1" || f.tests {
		t.Errorf("attempts %v, tests %v", f.attempts, f.tests)
	}
	var last *contract.BudgetUsed
	for _, e := range wd.eventList() {
		if b, ok := e.Data.(*contract.BudgetUsed); ok {
			last = b
		}
	}
	if last == nil || last.Exhausted == nil || !*last.Exhausted {
		t.Errorf("last budget event %+v, want it exhausted", last)
	}
}

// Each attempt gets the run's budget and the start the run recorded, so
// it can stop itself between model turns.
func TestEachAttemptGetsTheRunsBudget(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 2, costPerAttempt: 0.01}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.limits) != 2 {
		t.Fatalf("limits %+v", f.limits)
	}
	for _, l := range f.limits {
		if l.Budget != (budget.Budget{MaxMinutes: 25, MaxUSD: 1}) || !l.Started.Equal(res.StartedAt) || l.Now == nil {
			t.Errorf("limit %+v, want the request's budget from %v", l, res.StartedAt)
		}
	}
}

// replaying hands back recorded output for the steps it holds, as a
// resumed run would, and runs the rest.
type replaying struct {
	runtime.Runtime
	recorded map[string]string
	names    []string
}

func (r *replaying) Step(ctx context.Context, name string, class runtime.Class, fn runtime.StepFunc) ([]byte, error) {
	r.names = append(r.names, name)
	if out, ok := r.recorded[name]; ok {
		return []byte(out), nil
	}
	return r.Runtime.Step(ctx, name, class, fn)
}

// The run's own checks are recorded readings too. A resumed run whose
// recorded check before ac-2 was past max_minutes stops there again,
// whatever the clock reads now.
func TestTheRunsBudgetChecksReplayTheirReadings(t *testing.T) {
	wd := newWorld(t)
	start := time.Now().UTC()
	at, err := start.Add(30 * time.Minute).MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	began, err := start.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	rt := &replaying{recorded: map[string]string{
		"started":    string(began),
		"budget/c/2": fmt.Sprintf(`{"at": %q, "spent": {}}`, at),
	}}
	f := &fake{criteria: 3, costPerAttempt: 0.01}
	res, err := wd.runOn(f, "", func(m runtime.Runtime) runtime.Runtime { rt.Runtime = m; return rt })
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(res); got != "ac-1:verified/C7 ac-2:unverified/C1 ac-3:unverified/C1" {
		t.Errorf("criteria %s", got)
	}
	i := slices.IndexFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" })
	if i < 0 || !strings.Contains(res.Warnings[i].Message, "max_minutes") {
		t.Errorf("warnings %+v", res.Warnings)
	}
	if !slices.Contains(rt.names, "budget/c/1") {
		t.Errorf("steps %v, want a recorded check before ac-1", rt.names)
	}
}

func TestAFullRunAuditsTheTests(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 2, costPerAttempt: 0.01}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != contract.VerdictVerified || !f.tests || res.Tests == nil || *res.Tests.Passed != 3 {
		t.Errorf("verdict %s, tests %+v", res.Verdict, res.Tests)
	}
	if !slices.Equal(f.given, []int{2, 2}) {
		t.Errorf("the sweep and test audit were given %v criteria, want 2 each", f.given)
	}
	if r := res.Criteria[0].Reasoning; r != "It answered." {
		t.Errorf("reasoning %q, want the proposal's", r)
	}
	// intent 2, sweep 1, two attempts, test audit 1
	if res.Usage == nil || *res.Usage.ModelCalls != 6 || *res.Usage.InputTokens != 2000+500+2*1000+300 {
		t.Errorf("usage %+v, want every stage's spend counted", res.Usage)
	}
	if slices.ContainsFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "budget_exhausted" }) {
		t.Error("a run inside its budget warned budget_exhausted")
	}
}

func TestABootFailureStillWritesAResult(t *testing.T) {
	cases := []struct {
		err    error
		reason string
	}{
		{&sandbox.BootError{Step: "health", ExitCode: 1, Output: "app never answered", Err: errors.New("unhealthy")}, "boot_failed"},
		{&sandbox.UnavailableError{Err: errors.New("no docker")}, "sandbox_unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.reason, func(t *testing.T) {
			wd := newWorld(t)
			f := &fake{criteria: 2, bootErr: tc.err}
			res, err := wd.run(f)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.Verdict != contract.VerdictNotRunnable || res.VerdictRule != "V1" || res.Reason != tc.reason {
				t.Errorf("verdict %s by %s (%s)", res.Verdict, res.VerdictRule, res.Reason)
			}
			if statuses(res) != "ac-1:unverified/C1 ac-2:unverified/C1" || len(f.attempts) != 0 {
				t.Errorf("criteria %s, attempts %v", statuses(res), f.attempts)
			}
			if wd.written().Reason != tc.reason {
				t.Error("the file disagrees")
			}
			got := kinds(wd.eventList())
			if !slices.Contains(got, "stage_finished:boot:failed") || got[len(got)-1] != "run_finished" {
				t.Errorf("events %v", got)
			}
		})
	}
}

// reasonedErr is an error that names why the run cannot go ahead, as the
// model client's CredentialError does.
type reasonedErr struct{ reason, msg string }

func (e reasonedErr) Error() string  { return e.msg }
func (e reasonedErr) Reason() string { return e.reason }

// A model that rejects the key ends the run not_runnable with reason
// no_model_credentials and writes a result, instead of crashing fc-runner,
// which fcx then reports as sandbox_unavailable.
func TestARejectedModelKeyEndsTheRunNotRunnable(t *testing.T) {
	wd := newWorld(t)
	cause := reasonedErr{"no_model_credentials", "openrouter rejected the credential (HTTP 401): check OPENROUTER_API_KEY"}
	f := &fake{criteria: 2, intentErr: fmt.Errorf("intent: triage: %w", cause)}
	res, err := wd.run(f)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Verdict != contract.VerdictNotRunnable || res.Reason != "no_model_credentials" || f.booted {
		t.Errorf("verdict %s (%s), booted %v", res.Verdict, res.Reason, f.booted)
	}
	if u := wd.written().Usage; u == nil || u.ModelCalls == nil || *u.ModelCalls != 2 || u.InputTokens == nil || *u.InputTokens != 100 || u.EstimatedUSD != nil {
		t.Errorf("lost known usage or reported an incomplete cost: %+v", u)
	}
	if wd.written().Reason != "no_model_credentials" {
		t.Error("the file disagrees")
	}
	var finished *contract.StageFinished
	for _, e := range wd.eventList() {
		if sf, ok := e.Data.(*contract.StageFinished); ok && sf.Stage == contract.StageIntent {
			finished = sf
		}
	}
	if finished == nil || finished.Outcome != "failed" || !strings.Contains(finished.Reason, "OPENROUTER_API_KEY") {
		t.Errorf("intent stage finished %+v, want failed with the cause", finished)
	}
}

func TestAChangeIntakeSkipsNeverBoots(t *testing.T) {
	wd := newWorld(t)
	f := &fake{skip: "docs_only"}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != contract.VerdictNotApplicable || res.Reason != "docs_only" || f.booted {
		t.Errorf("verdict %s (%s), booted %v", res.Verdict, res.Reason, f.booted)
	}
	wd.written()
}

func TestAStaleAttemptIsStartedAgain(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 1, staleFirst: true, costPerAttempt: 0.01}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.attempts, " ") != "ac-1/1@box-1 ac-1/2@box-1" {
		t.Errorf("attempts %v", f.attempts)
	}
	if c := res.Criteria[0]; c.Status != contract.StatusVerified || c.Attempts != 2 {
		t.Errorf("ac-1 %+v", c)
	}
}

func TestAnAttemptWithoutAProposalIsUnverified(t *testing.T) {
	wd := newWorld(t)
	res, err := wd.run(&fake{criteria: 1, noOutcome: true})
	if err != nil {
		t.Fatal(err)
	}
	if c := res.Criteria[0]; c.Status != contract.StatusUnverified {
		t.Errorf("ac-1 %+v", c)
	}
	for _, e := range wd.eventList() { // each event validates
		if d, ok := e.Data.(*contract.AttemptFinished); ok && d.ProposedStatus != contract.StatusUnverified {
			t.Errorf("attempt_finished %+v", d)
		}
	}
}

// TestAttemptFinishedNamesTheFeatureMapEntriesUsed checks each attempt's
// event names the Feature Map entries its agent was given, so a reviewer
// can see whether the map matched.
func TestAttemptFinishedNamesTheFeatureMapEntriesUsed(t *testing.T) {
	wd := newWorld(t)
	if _, err := wd.run(&fake{criteria: 2}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range wd.eventList() { // each event validates
		if d, ok := e.Data.(*contract.AttemptFinished); ok {
			n++
			if len(d.FeatureEntries) != 1 || d.FeatureEntries[0] != "Invoices List" {
				t.Errorf("attempt_finished %+v", d)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d attempt_finished events, want 2", n)
	}
}

func TestAReasonKnownBeforeTheRunGoesStraightToTheVerdict(t *testing.T) {
	wd := newWorld(t)
	res, err := wd.runWith(nil, "no_model_credentials")
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != contract.VerdictNotRunnable || res.Reason != "no_model_credentials" || res.VerdictRule != "V1" {
		t.Errorf("verdict %s (%s) by %s", res.Verdict, res.Reason, res.VerdictRule)
	}
	wd.written()
	want := []string{"run_started", "stage_started:intent", "stage_finished:intent:skipped",
		"stage_started:verdict", "stage_finished:verdict:ok", "run_finished"}
	if got := kinds(wd.eventList()); !slices.Equal(got, want) {
		t.Errorf("events %v, want %v", got, want)
	}
}

func TestNoTestsCommandSkipsTheAudit(t *testing.T) {
	wd := newWorld(t)
	res, err := wd.run(&fake{criteria: 1, noTests: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Tests != nil || res.Verdict != contract.VerdictVerified {
		t.Errorf("verdict %s, tests %+v", res.Verdict, res.Tests)
	}
	if got := kinds(wd.eventList()); !slices.Contains(got, "stage_finished:test_audit:skipped") {
		t.Errorf("events %v", got)
	}
}

func TestAStageErrorEndsTheRunWithAnError(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 1, sweepErr: errors.New("browser went away")}
	if _, err := wd.run(f); err == nil || !strings.Contains(err.Error(), "browser went away") {
		t.Fatalf("Run error %v, want the sweep's", err)
	}
	if !f.closed {
		t.Error("the session was not closed after the error")
	}
}

// A file a dead process left in the evidence folder that no committed step
// recorded, such as part of a video or a HAR copied in before its redaction,
// is removed before the index is written, so nothing unindexed ships.
func TestUnindexedEvidenceIsRemovedBeforeTheIndexIsWritten(t *testing.T) {
	wd := newWorld(t)
	stray := filepath.Join(wd.req.Workspace.Dir, "evidence", "ac-1", "a1", "network.har.zip")
	if err := os.MkdirAll(filepath.Dir(stray), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("password=not-yet-redacted"), 0o600); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	f := &fake{t: t, w: wd.w, criteria: 1, costPerAttempt: 0.01}
	r := run.New(run.Deps{
		Request: wd.req, Stages: f, Events: wd.stream, Evidence: wd.w,
		RunnerVersion: "0.1.0-test", Now: wd.clock.Now, MaxAttempts: 3, Log: &log,
	})
	if _, err := r.Run(t.Context(), runtime.NewMemory(r.Workflows())); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stray); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the unindexed file is still in the evidence folder: %v", err)
	}
	wd.written()
	items := wd.w.Index().Items
	if len(items) == 0 {
		t.Fatal("the run recorded no evidence")
	}
	for _, it := range items {
		if _, err := os.Stat(filepath.Join(wd.req.Workspace.Dir, "evidence", filepath.FromSlash(it.Path))); err != nil {
			t.Errorf("indexed %s was removed: %v", it.Path, err)
		}
	}
	if !strings.Contains(log.String(), "ac-1/a1/network.har.zip") {
		t.Errorf("the operator is not told what was removed: %q", log.String())
	}
}

// A stage error can quote the app, such as a login failure. What the run
// tells the operator and the event stream is redacted with the run's
// known secrets, such as a test user's password.
func TestStageErrorsAreRedactedWithTheRunsKnownSecrets(t *testing.T) {
	const seeded = "violet-otter-quartz-91"
	for name, f := range map[string]*fake{
		"a boot failure": {criteria: 1, bootErr: &sandbox.BootError{Step: "login", ExitCode: -1,
			Err: errors.New("admin could not log in with " + seeded)}},
		"a stage error": {criteria: 1, sweepErr: errors.New("the page said " + seeded)},
	} {
		t.Run(name, func(t *testing.T) {
			wd := newWorld(t)
			wd.w.AddSecrets(seeded)
			var log bytes.Buffer
			f.t, f.w = t, wd.w
			r := run.New(run.Deps{
				Request: wd.req, Stages: f, Events: wd.stream, Evidence: wd.w,
				RunnerVersion: "0.1.0-test", Now: wd.clock.Now, MaxAttempts: 3, Log: &log,
			})
			_, _ = r.Run(t.Context(), runtime.NewMemory(r.Workflows()))
			if strings.Contains(log.String(), seeded) || strings.Contains(wd.events.String(), seeded) {
				t.Errorf("the seeded password reached the log or the events:\n%s\n%s", log.String(), wd.events.String())
			}
		})
	}
}

// replay is a runtime that keeps each step's output across processes, so a
// second runner on it replays what the first recorded, as a resume does.
type replay struct {
	runtime.Runtime
	recorded map[string][]byte
}

func (r *replay) Step(ctx context.Context, name string, class runtime.Class, fn runtime.StepFunc) ([]byte, error) {
	key := runtime.WorkflowID(ctx) + "/" + name
	if out, ok := r.recorded[key]; ok {
		return out, nil
	}
	out, err := r.Runtime.Step(ctx, name, class, fn)
	if err == nil {
		r.recorded[key] = out
	}
	return out, err
}

// The sweep's and the test audit's evidence is committed like a tool's. A
// resumed run keeps it in the index under the same IDs, so the findings
// still cite real items, no new item takes one of their IDs, and it is not
// removed as unindexed. That holds even when the process died before the
// commit, as the recorded step brings the items back.
func TestSweepAndTestAuditEvidenceSurvivesAResume(t *testing.T) {
	for name, loseJournal := range map[string]bool{"committed": false, "commit cut off": true} {
		t.Run(name, func(t *testing.T) {
			wd := newWorld(t)
			dir := filepath.Join(wd.req.Workspace.Dir, "evidence")
			recorded := map[string][]byte{}
			runOnce := func(w *capture.Writer, f *fake) (contract.Result, error) {
				f.t, f.w = t, w
				r := run.New(run.Deps{
					Request: wd.req, Stages: f, Events: wd.stream, Evidence: w,
					RunnerVersion: "0.1.0-test", Now: wd.clock.Now, MaxAttempts: 3,
				})
				return r.Run(t.Context(), &replay{Runtime: runtime.NewMemory(r.Workflows()), recorded: recorded})
			}

			// The first process sweeps, then dies in its first attempt.
			if _, err := runOnce(wd.w, &fake{criteria: 1, sweepEvidence: true, attemptErr: errors.New("killed")}); err == nil {
				t.Fatal("the first process should have failed")
			}
			first := wd.w.Index().Items
			if err := wd.w.Close(); err != nil {
				t.Fatal(err)
			}
			if loseJournal {
				if err := os.Remove(filepath.Join(dir, capture.JournalFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
			}

			// The second process resumes: the sweep is replayed, not run.
			w, err := capture.NewWriter(dir, wd.req.RunKey, nil, capture.DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			wd.w = w
			res, err := runOnce(w, &fake{criteria: 1, sweepEvidence: true})
			if err != nil {
				t.Fatal(err)
			}
			wd.written()

			raw, err := os.ReadFile(filepath.Join(dir, capture.IndexFile))
			if err != nil {
				t.Fatal(err)
			}
			var idx contract.EvidenceIndex
			if err := json.Unmarshal(raw, &idx); err != nil {
				t.Fatal(err)
			}
			byID := map[string]contract.EvidenceItem{}
			for _, it := range idx.Items {
				if _, dup := byID[it.ID]; dup {
					t.Errorf("ID %s is used twice", it.ID)
				}
				byID[it.ID] = it
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(it.Path))); err != nil {
					t.Errorf("indexed %s is gone: %v", it.Path, err)
				}
			}
			for _, it := range first {
				if got, ok := byID[it.ID]; !ok || got.Path != it.Path {
					t.Errorf("the first process's %s (%s) is not in the resumed index: %+v", it.ID, it.Path, idx.Items)
				}
			}
			if len(res.Findings) == 0 {
				t.Fatal("no findings")
			}
			for _, f := range res.Findings {
				for _, id := range f.EvidenceIDs {
					if _, ok := byID[id]; !ok {
						t.Errorf("finding %q cites %s, which the index does not hold", f.Title, id)
					}
				}
			}
		})
	}
}

// An item an attempt records and hands back without committing, as the
// outside calls flush does, reaches the journal once the attempt's recorded
// result comes back, so a resumed run keeps it. The run commits it exactly
// once.
func TestAnAttemptsUncommittedEvidenceIsCommittedOnce(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 1, uncommitted: true, costPerAttempt: 0.01,
		journalAt: filepath.Join(wd.req.Workspace.Dir, "evidence", capture.JournalFile)}
	if _, err := wd.run(f); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(f.journal), `"path":"exercise/ac-1/attempt-1/gateway.json"`); n != 1 {
		t.Errorf("the journal holds the attempt's uncommitted evidence %d times, want once:\n%s", n, f.journal)
	}
	var found int
	for _, it := range wd.w.Index().Items {
		if it.Path == "exercise/ac-1/attempt-1/gateway.json" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("%d items at the gateway path, want 1", found)
	}
}

// A file left out for size and an item whose redaction failed are each
// raised as a warning event when the stage that wrote them ends, and named
// in the result's warnings.
func TestEvidenceWarningsAreRaisedAsTheyHappen(t *testing.T) {
	wd := newWorld(t)
	caps := capture.DefaultCaps()
	caps.Log = 64
	w, err := capture.NewWriter(filepath.Join(wd.req.Workspace.Dir, "evidence"), wd.req.RunKey, nil, caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	wd.w = w
	res, err := wd.run(&fake{criteria: 1, badEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range wd.eventList() {
		switch d := e.Data.(type) {
		case *contract.StageFinished:
			got = append(got, "finished "+string(d.Stage))
		case *contract.WarningRaised:
			if d.Code == "evidence_dropped" || d.Code == "redaction_failed" {
				got = append(got, d.Code+": "+d.Message)
			}
		}
	}
	want := []string{
		"finished intent", "finished boot",
		"evidence_dropped: sweep/invoices/server.log (100 bytes, over its cap of 64 bytes) was left out of the evidence, so it counts for nothing.",
		"finished sweep",
		"evidence_dropped: exercise/ac-1/attempt-1/shell.txt (100 bytes, over its cap of 64 bytes) was left out of the evidence, so it counts for nothing.",
		"finished exercise",
		"redaction_failed: Redaction failed for ev-0003 (test_audit/suite.log), so its file was removed and it counts for nothing.",
		"finished test_audit", "finished verdict",
	}
	if !slices.Equal(got, want) {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	codes := map[string]string{}
	for _, w := range res.Warnings {
		codes[w.Code] = w.Message
	}
	if m := codes["evidence_dropped"]; !strings.Contains(m, "sweep/invoices/server.log") || !strings.Contains(m, "exercise/ac-1/attempt-1/shell.txt") {
		t.Errorf("evidence_dropped = %q, want each dropped file named", m)
	}
	if m := codes["redaction_failed"]; !strings.Contains(m, "test_audit/suite.log") {
		t.Errorf("redaction_failed = %q", m)
	}
	wd.written()
}

// A process that dies part-way through the sweep or the test audit leaves
// that stage's files but no recorded step. The resumed run runs the stage
// again, at the same paths, and replaces the dead process's files, which
// nothing indexed.
func TestAStageCutOffByACrashRunsAgainOverItsOwnFiles(t *testing.T) {
	killed := errors.New("killed")
	for name, first := range map[string]*fake{
		"sweep":      {criteria: 1, sweepEvidence: true, sweepErr: killed},
		"test audit": {criteria: 1, sweepEvidence: true, testsErr: killed},
	} {
		t.Run(name, func(t *testing.T) {
			wd := newWorld(t)
			dir := filepath.Join(wd.req.Workspace.Dir, "evidence")
			recorded := map[string][]byte{}
			runOnce := func(w *capture.Writer, f *fake) (contract.Result, error) {
				f.t, f.w = t, w
				r := run.New(run.Deps{
					Request: wd.req, Stages: f, Events: wd.stream, Evidence: w,
					RunnerVersion: "0.1.0-test", Now: wd.clock.Now, MaxAttempts: 3,
				})
				return r.Run(t.Context(), &replay{Runtime: runtime.NewMemory(r.Workflows()), recorded: recorded})
			}
			if _, err := runOnce(wd.w, first); !errors.Is(err, killed) {
				t.Fatalf("the first process: %v, want it killed", err)
			}
			if err := wd.w.Close(); err != nil {
				t.Fatal(err)
			}

			w, err := capture.NewWriter(dir, wd.req.RunKey, nil, capture.DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			wd.w = w
			res, err := runOnce(w, &fake{criteria: 1, sweepEvidence: true})
			if err != nil {
				t.Fatalf("the resumed run: %v", err)
			}
			wd.written()
			for _, f := range res.Findings {
				for _, id := range f.EvidenceIDs {
					if _, _, err := w.Read(id); err != nil {
						t.Errorf("finding %q cites %s: %v", f.Title, id, err)
					}
				}
			}
		})
	}
}

// recovered is an in-memory runtime whose workflow says it was resumed
// after n crashes.
type recovered struct {
	*runtime.Memory
	n int
}

func (r recovered) Recoveries(context.Context) (int, error) { return r.n, nil }

func TestAResumedRunSaysSoInTheStreamAndTheResult(t *testing.T) {
	for _, n := range []int{0, 3} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			wd := newWorld(t)
			f := &fake{criteria: 1}
			f.t, f.w = t, wd.w
			r := run.New(run.Deps{
				Request: wd.req, Stages: f, Events: wd.stream, Evidence: wd.w,
				RunnerVersion: "0.1.0-test", Now: wd.clock.Now, MaxAttempts: 3, Log: &wd.log,
			})
			res, err := r.Run(t.Context(), recovered{runtime.NewMemory(r.Workflows()), n})
			if err != nil {
				t.Fatal(err)
			}
			events := wd.eventList()
			resumed := slices.IndexFunc(events, func(e contract.Event) bool { return e.Type == contract.EventRunResumed })
			switch {
			case n == 0 && (resumed >= 0 || res.Resumed != nil):
				t.Errorf("a first run: events %v, resumed %v; want neither", kinds(events), res.Resumed)
			case n > 0 && resumed != 1:
				t.Errorf("events %v: want run_resumed right after run_started", kinds(events))
			case n > 0 && events[1].Data.(*contract.RunResumed).RecoveryAttempt != n:
				t.Errorf("recovery_attempt %d, want %d", events[1].Data.(*contract.RunResumed).RecoveryAttempt, n)
			case n > 0 && (res.Resumed == nil || *res.Resumed != n):
				t.Errorf("result resumed %v, want %d", res.Resumed, n)
			}
			if got := wd.written(); !reflect.DeepEqual(got.Resumed, res.Resumed) {
				t.Errorf("run-result.json resumed %v, want %v", got.Resumed, res.Resumed)
			}
		})
	}
}

// A boot that failed after the app's outside calls were refused warns
// dependency_refused naming the hosts.
func TestABootFailureNamesTheRefusedOutsideCalls(t *testing.T) {
	wd := newWorld(t)
	f := &fake{criteria: 1, bootErr: &sandbox.BootError{Step: "health", ExitCode: 1, Refused: []string{"api.payments.test"}}}
	res, err := wd.run(f)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var found bool
	for _, w := range res.Warnings {
		if w.Code == "dependency_refused" && strings.Contains(w.Message, "api.payments.test") {
			found = true
		}
	}
	if res.Reason != "boot_failed" || !found {
		t.Errorf("reason %s, warnings %+v", res.Reason, res.Warnings)
	}
}

func TestMalformedIntentRetainsUsageAndStopsBeforeBoot(t *testing.T) {
	wd := newWorld(t)
	f := &fake{intentErr: fmt.Errorf("%w: private reply text", model.ErrSchema)}
	res, err := wd.run(f)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != contract.VerdictNotRunnable || res.Reason != "no_criteria_attempted" || f.booted {
		t.Fatalf("verdict %s (%s), booted %v", res.Verdict, res.Reason, f.booted)
	}
	saved := wd.written()
	if u := saved.Usage; u == nil || u.ModelCalls == nil || *u.ModelCalls != 2 || u.InputTokens == nil || *u.InputTokens != 100 || u.EstimatedUSD != nil {
		t.Fatalf("incomplete usage: %+v", u)
	}
	if !slices.ContainsFunc(saved.Warnings, func(w contract.Warning) bool {
		return w.Code == "infra_not_verified" && w.Message == "infra/main.tf got no criteria."
	}) {
		t.Fatalf("lost infrastructure warning: %+v", saved.Warnings)
	}
	const diagnostic = "The intent reply failed its schema twice. Check the model and retry verification."
	if !slices.ContainsFunc(saved.Warnings, func(w contract.Warning) bool {
		return w.Code == "intent_schema_failed" && w.Message == diagnostic
	}) || strings.Contains(fmt.Sprint(saved), "private reply text") {
		t.Fatalf("missing or unsafe diagnostic: %+v", saved.Warnings)
	}
}
