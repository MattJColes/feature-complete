package run_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/run"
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
	if os.Getenv("FC_BLOCK_TESTS") != "" {
		f.blockTests = filepath.Join(dir, "in-tests")
	}
	r := run.New(run.Deps{
		Request: req, Stages: f, Events: run.NewStream(io.Discard, req.RunKey, time.Now), Evidence: w,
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
	if _, err := r.Run(ctx, rt); err != nil {
		return fail(err)
	}
	return 0
}

// helperRun starts the helper in dir. With block set, it kills the helper
// once the test audit has started.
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
			t.Fatalf("the test audit never started\n%s", stderr.String())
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
func TestAResumedRunCountsTheAttemptsItDidNotRunAgain(t *testing.T) {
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
