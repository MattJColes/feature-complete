package run_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/runtime/dbos"
)

// These tests run a whole run with the fake stages under the DBOS runtime
// in a child process: this test binary, re-run with FC_RUN_HELPER set, and
// wired as fc-runner wires it. The parent can kill it with SIGKILL in the
// test audit, after both criteria's attempts have finished, and start it
// again to resume.

const runHelperEnv = "FC_RUN_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(runHelperEnv) != "" {
		os.Exit(runHelper())
	}
	os.Exit(m.Run())
}

func runHelper() int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "helper:", err)
		return 1
	}
	dir := os.Getenv("FC_DIR")
	raw, err := os.ReadFile("../../../examples/contract/run-request.json")
	if err != nil {
		return fail(err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return fail(err)
	}
	req.Workspace = contract.Workspace{Dir: dir, HeadDir: "head", BaseDir: "base", EvidenceDir: "evidence", StateDir: "state"}
	req.Budget = &contract.Budget{MaxMinutes: 25, MaxUSD: 100, MaxTurns: 40}
	w, err := capture.NewWriter(filepath.Join(dir, "evidence"), req.RunKey, nil, capture.DefaultCaps())
	if err != nil {
		return fail(err)
	}
	defer func() { _ = w.Close() }()
	f := &fake{criteria: 2, costPerAttempt: 0.25, w: w}
	var stages run.Stages = f
	switch {
	case os.Getenv("FC_KILL_ATTEMPT") == "both":
		req.Manifest.Parallelism = 2
		stages = &interruptedStages{fake: f, dir: dir, block: os.Getenv("FC_BLOCK_TESTS") != "", peer: make(chan struct{})}
	case os.Getenv("FC_KILL_ATTEMPT") != "":
		stages = &interruptedStages{fake: f, dir: dir, block: os.Getenv("FC_BLOCK_TESTS") != ""}
	case os.Getenv("FC_MUTANTS") != "":
		f.mutation = mutationPlan(time.Hour)
		f.mutantLog = filepath.Join(dir, "mutants.log")
		if os.Getenv("FC_BLOCK_TESTS") != "" {
			f.blockMutant, f.mutantMarker = "m3", filepath.Join(dir, "in-tests")
		}
	case os.Getenv("FC_BLOCK_TESTS") != "":
		f.blockTests = filepath.Join(dir, "in-tests")
	}
	if os.Getenv("FC_KILL_ATTEMPT") == "parallel" {
		req.Manifest.Parallelism = 2
	}
	if os.Getenv("FC_PARALLEL_TEST") != "" {
		stages = &isolatedStages{fake: f}
		req.Manifest.Parallelism = 2
	}
	r := run.New(run.Deps{
		Request: req, Stages: stages, Events: run.NewStream(io.Discard, req.RunKey, time.Now), Evidence: w,
		RunnerVersion: "0.1.0-test", Log: os.Stderr,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rt, err := dbos.New(ctx, dbos.Options{StateDir: filepath.Join(dir, "state"), Version: "0.1.0-test+contract.1",
		Logs: os.Stderr}, r.Workflows())
	if err != nil {
		return fail(err)
	}
	defer func() { _ = rt.Close(context.WithoutCancel(ctx)) }()
	// DBOS resumes an unfinished run inside dbos.New. A pause here makes
	// that resume start before Run, every time, rather than now and then.
	time.Sleep(200 * time.Millisecond)
	var runnerRuntime runtime.Runtime = rt
	if os.Getenv("FC_KILL_ATTEMPT") == "parallel" {
		runnerRuntime = &finishSecondFirst{Runtime: rt, dir: dir, block: os.Getenv("FC_BLOCK_TESTS") != ""}
	}
	if _, err := r.Run(ctx, runnerRuntime); err != nil {
		return fail(err)
	}
	return 0
}

// helperRun starts the helper in dir. With block set, it kills the helper
// once the selected stage has started.
func helperRun(t *testing.T, dir string, block bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // this test binary
	cmd.Env = append(os.Environ(), runHelperEnv+"=1", "FC_DIR="+dir)
	if block {
		cmd.Env = append(cmd.Env, "FC_BLOCK_TESTS=1")
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if !block {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("helper: %v\n%s", err, stderr.String())
		}
		return
	}
	marker := filepath.Join(dir, "in-tests")
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if ctx.Err() != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("the selected stage never started\n%s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

func result(t *testing.T, dir string) contract.Result {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, run.ResultFile))
	if err != nil {
		t.Fatal(err)
	}
	var res contract.Result
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// DBOS resumes an unfinished run while the runtime is still starting,
// before Run has handed the runner its runtime. The resumed workflow waits
// for it, so a run killed in the test audit finishes with the verdict an
// uninterrupted run gets.
func TestARunKilledInTheTestAuditResumesToTheSameVerdict(t *testing.T) {
	whole := t.TempDir()
	helperRun(t, whole, false)
	want := result(t, whole)

	dir := t.TempDir()
	helperRun(t, dir, true)
	helperRun(t, dir, false)
	got := result(t, dir)
	if got.Verdict != want.Verdict || statuses(got) != statuses(want) || got.Tests == nil {
		t.Errorf("resumed: %s %s tests %+v; uninterrupted: %s %s", got.Verdict, statuses(got), got.Tests, want.Verdict, statuses(want))
	}
}

// A run killed after its attempts finished resumes with their recorded
// results, and its run-result.json still counts what they spent, as a run
// that was never interrupted does. Otherwise max_usd and the result
// undercount every attempt that finished before the crash.
func TestParallelResumeCountsEachChildOnce(t *testing.T) {
	t.Setenv("FC_PARALLEL_TEST", "1")
	checkResumedUsage(t)
}

func TestAResumedRunCountsTheAttemptsItDidNotRunAgain(t *testing.T) {
	checkResumedUsage(t)
}

func checkResumedUsage(t *testing.T) {
	t.Helper()
	whole := t.TempDir()
	helperRun(t, whole, false)
	want := result(t, whole).Usage

	dir := t.TempDir()
	helperRun(t, dir, true)
	helperRun(t, dir, false)
	got := result(t, dir).Usage

	for _, u := range []*contract.Usage{want, got} {
		if u == nil || u.ModelCalls == nil || u.InputTokens == nil || u.EstimatedUSD == nil {
			t.Fatalf("usage %+v", u)
		}
	}
	// intent 2, sweep 1, two attempts, test audit 1
	if *want.ModelCalls != 6 {
		t.Errorf("the uninterrupted run made %d calls, want 6", *want.ModelCalls)
	}
	if *got.ModelCalls != *want.ModelCalls || *got.InputTokens != *want.InputTokens ||
		*got.EstimatedUSD < *want.EstimatedUSD-1e-9 || *got.EstimatedUSD > *want.EstimatedUSD+1e-9 {
		t.Errorf("resumed usage: %d calls, %d input tokens, $%g; uninterrupted: %d calls, %d input tokens, $%g",
			*got.ModelCalls, *got.InputTokens, *got.EstimatedUSD, *want.ModelCalls, *want.InputTokens, *want.EstimatedUSD)
	}
}

// A run killed in the mutation check resumes with the mutants it already
// ran and runs only the rest: each mutant is its own step.
func TestAResumedMutationCheckRunsOnlyTheMutantsLeft(t *testing.T) {
	t.Setenv("FC_MUTANTS", "1")
	dir := t.TempDir()
	helperRun(t, dir, true)
	helperRun(t, dir, false)

	raw, err := os.ReadFile(filepath.Join(dir, "mutants.log"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(string(raw)); !slices.Equal(got, []string{"m1", "m2", "m3", "m4"}) {
		t.Errorf("mutants run %v, want each once", got)
	}
	m := result(t, dir).Tests.Mutation
	if m == nil || !m.Ran || m.Partial || *m.Mutants != 4 || *m.Killed != 3 || *m.Survived != 1 {
		t.Errorf("resumed mutation = %+v", m)
	}
}

// interruptedStages gives each process a distinct sandbox. A child workflow
// still in progress at SIGKILL belongs to the old sandbox on recovery.
type interruptedStages struct {
	*fake
	dir   string
	block bool
	peer  chan struct{}
}

// Wait for the second durable result before signalling the parent to kill
// the process. The first attempt stays blocked in its own sandbox.
type finishSecondFirst struct {
	runtime.Runtime
	dir   string
	block bool
}

func (r *finishSecondFirst) ChildRun(ctx context.Context, suffix string, input []byte) (runtime.ChildResult, error) {
	wait, err := r.Runtime.ChildRun(ctx, suffix, input)
	if err != nil || suffix != "c/2/a/1" {
		return wait, err
	}
	out, err := wait()
	if err != nil {
		return nil, err
	}
	if r.block {
		if err := os.WriteFile(filepath.Join(r.dir, "in-tests"), nil, 0o600); err != nil {
			return nil, err
		}
	}
	return func() ([]byte, error) { return out, nil }, nil
}

func (*interruptedStages) SupportsIsolatedSessions() bool { return true }

func (s *interruptedStages) Boot(ctx context.Context) (run.Session, error) {
	if _, err := s.fake.Boot(ctx); err != nil {
		return nil, err
	}
	return &interruptedStages{fake: &fake{w: s.w, costPerAttempt: s.costPerAttempt}, dir: s.dir, block: s.block, peer: s.peer}, nil
}

func (s *interruptedStages) Epoch() string {
	if s.block {
		return "before-kill"
	}
	return "after-kill"
}

func (s *interruptedStages) Attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, n int, epoch string, limit budget.Limit) (agent.AttemptResult, error) {
	if s.peer != nil {
		if epoch != s.Epoch() {
			return agent.AttemptResult{Attempt: n, Stale: true}, nil
		}
		// Neither child may finish before its peer has started. Only
		// signal the kill once both initial attempts are in flight.
		select {
		case s.peer <- struct{}{}:
		case <-s.peer:
		case <-ctx.Done():
			return agent.AttemptResult{}, ctx.Err()
		case <-time.After(5 * time.Second):
			return agent.AttemptResult{}, fmt.Errorf("attempt %d stalled waiting for the other criterion", n)
		}
		if s.block && c.Number == 1 {
			if err := os.WriteFile(filepath.Join(s.dir, "in-tests"), nil, 0o600); err != nil {
				return agent.AttemptResult{}, err
			}
		}
		if s.block {
			<-ctx.Done()
			return agent.AttemptResult{}, ctx.Err()
		}
		return s.fake.Attempt(ctx, rt, c, n, epoch, limit)
	}
	interrupted := 2
	if os.Getenv("FC_KILL_ATTEMPT") == "parallel" {
		interrupted = 1
		if s.block && c.Number == 1 {
			<-ctx.Done()
			return agent.AttemptResult{}, ctx.Err()
		}
	}
	if c.Number == interrupted && s.block {
		if err := os.WriteFile(filepath.Join(s.dir, "in-tests"), nil, 0o600); err != nil {
			return agent.AttemptResult{}, err
		}
		<-ctx.Done()
		return agent.AttemptResult{}, ctx.Err()
	}
	if c.Number != interrupted && !s.block {
		return agent.AttemptResult{}, fmt.Errorf("repeated completed criterion")
	}
	if epoch != s.Epoch() {
		return agent.AttemptResult{Attempt: n, Stale: true}, nil
	}
	return s.fake.Attempt(ctx, rt, c, n, epoch, limit)
}

func TestResumeRestartsBothStaleCriteriaInParallel(t *testing.T) {
	t.Setenv("FC_KILL_ATTEMPT", "both")
	checkAttemptRecovery(t, 2, 2)
}

func TestResumeAfterKillDuringSecondCriterion(t *testing.T) {
	t.Setenv("FC_KILL_ATTEMPT", "1")
	checkAttemptRecovery(t, 1, 2)
}

func TestResumeAfterSecondParallelChildFinishes(t *testing.T) {
	t.Setenv("FC_KILL_ATTEMPT", "parallel")
	checkAttemptRecovery(t, 2, 1)
}

func checkAttemptRecovery(t *testing.T, first, second int) {
	t.Helper()
	dir := t.TempDir()
	helperRun(t, dir, true)
	helperRun(t, dir, false)
	got := result(t, dir)
	if got.Resumed == nil || *got.Resumed != 1 {
		t.Fatalf("expected one recovery, got %v", got.Resumed)
	}
	if len(got.Criteria) != 2 || got.Criteria[0].Attempts != first || got.Criteria[1].Attempts != second ||
		got.Criteria[0].Status != contract.StatusVerified || got.Criteria[1].Status != contract.StatusVerified {
		t.Fatalf("want attempt counts %d and %d, got %+v", first, second, got.Criteria)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "evidence", capture.IndexFile))
	if err != nil {
		t.Fatal(err)
	}
	var index contract.EvidenceIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	for i, c := range got.Criteria {
		want := fmt.Sprintf("ac-%d", i+1)
		if c.Criterion.ID != want || len(c.EvidenceIDs) != 2 {
			t.Fatalf("expected %s with one exchange and its check, got %+v", want, c)
		}
		for j, tool := range []string{"http", "check"} {
			id := c.EvidenceIDs[j]
			if !slices.ContainsFunc(index.Items, func(item contract.EvidenceItem) bool {
				return item.ID == id && item.Tool == tool && item.CriterionID == want && item.Attempt == c.Attempts
			}) {
				t.Errorf("%s %s missing from %s attempt %d", tool, id, want, c.Attempts)
			}
		}
	}
}

// A crash between writing the final index and publishing the result leaves
// DBOS with a completed workflow and the evidence folder without a journal.
func TestReplayAfterIndexPublicationKeepsEvidence(t *testing.T) {
	dir := t.TempDir()
	helperRun(t, dir, false)
	before := result(t, dir)
	if len(before.Criteria) != 2 || before.Criteria[0].Status != contract.StatusVerified {
		t.Fatalf("expected a verified fixture, got %+v", before.Criteria)
	}
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "evidence", path))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	original := read(capture.IndexFile)
	var idx contract.EvidenceIndex
	if err := json.Unmarshal(original, &idx); err != nil || len(idx.Items) != 4 {
		t.Fatalf("want four items, got %d (%v)", len(idx.Items), err)
	}
	if err := os.Remove(filepath.Join(dir, run.ResultFile)); err != nil {
		t.Fatal(err)
	}
	helperRun(t, dir, false)
	if got := read(capture.IndexFile); !slices.Equal(got, original) {
		t.Fatalf("replay replaced the evidence index: %s", got)
	}
	for _, item := range idx.Items {
		if fmt.Sprintf("%x", sha256.Sum256(read(item.Path))) != item.SHA256 {
			t.Errorf("changed evidence %s", item.ID)
		}
	}
	after := result(t, dir)
	if len(after.Criteria) != len(before.Criteria) {
		t.Fatalf("replayed %d criteria, want %d", len(after.Criteria), len(before.Criteria))
	}
	for i, c := range after.Criteria {
		if c.Status != before.Criteria[i].Status || !slices.Equal(c.EvidenceIDs, before.Criteria[i].EvidenceIDs) {
			t.Errorf("changed evidence references for %s", c.Criterion.ID)
		}
	}
}

func TestReplayRefusesMissingIndexBeforeCleanup(t *testing.T) {
	dir := t.TempDir()
	helperRun(t, dir, false)
	if err := os.Remove(filepath.Join(dir, "evidence", capture.IndexFile)); err != nil {
		t.Fatal(err)
	}
	checkReplayRefused(t, dir)
}

func TestReplayRefusesEvidenceFromAnotherCriterion(t *testing.T) {
	dir := t.TempDir()
	helperRun(t, dir, false)
	path := filepath.Join(dir, "evidence", capture.IndexFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var idx contract.EvidenceIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	if len(idx.Items) == 0 || idx.Items[0].CriterionID != "ac-1" {
		t.Fatal("expected first evidence for ac-1")
	}
	idx.Items[0].CriterionID = "ac-2"
	raw, err = json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	checkReplayRefused(t, dir)
}

func checkReplayRefused(t *testing.T, dir string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, run.ResultFile)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // this test binary
	cmd.Env = append(os.Environ(), runHelperEnv+"=1", "FC_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "recorded evidence") {
		t.Fatalf("want a missing evidence error, got %v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, run.ResultFile)); !os.IsNotExist(err) {
		t.Fatalf("result must remain unpublished: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "evidence/exercise/ac-1/attempt-1/http.json")); err != nil {
		t.Fatalf("lost original evidence: %v", err)
	}
}
