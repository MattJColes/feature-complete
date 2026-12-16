package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/live"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
)

// The resume tests run `fc-runner run` in a child process: this test
// binary, re-run with helperEnv set. Its intent stage blocks until it is
// killed for the first crashes it is told to, then skips the change, so
// the parent can kill the runner mid-run and start it again.
const helperEnv = "FC_RUNNER_APP_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		os.Exit(runHelper())
	}
	os.Exit(m.Run())
}

func runHelper() int {
	crashes, _ := strconv.Atoi(os.Getenv("FC_CRASHES"))
	deps := runDeps{
		getenv: func(string) string { return "" },
		newModel: func(context.Context, contract.ModelChoice, func(string) string) (model.Client, error) {
			return nil, nil
		},
		stages: func(o live.Options) run.Stages {
			return crashing{dir: o.Request.Workspace.Dir, crashes: crashes}
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := runRequest(ctx, os.Getenv("FC_REQUEST"), os.Stdout, os.Stderr, deps); err != nil {
		fmt.Fprintln(os.Stderr, "helper:", err)
		return 3
	}
	return 0
}

// crashing is a stage set whose intent stage counts its starts in
// intent-starts, then waits to be killed until it has started more than
// crashes times. After that it skips the change as docs only.
type crashing struct {
	dir     string
	crashes int
}

func (c crashing) Intent(context.Context, intent.Emitter) (intent.Outcome, error) {
	path := filepath.Join(c.dir, "intent-starts")
	raw, _ := os.ReadFile(path)
	n := len(raw) + 1
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), n), 0o600); err != nil { //nolint:gosec // the test's own run folder
		return intent.Outcome{}, err
	}
	if n <= c.crashes {
		select {} // wait to be killed
	}
	return intent.Outcome{Class: intent.DocsOnly, Skip: true, Reason: "docs_only"}, nil
}

func (crashing) Boot(context.Context) (run.Session, error) {
	return nil, errors.New("a skipped change never boots")
}

// runnerProc runs the helper on one request.
func runnerProc(ctx context.Context, path string, crashes int) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // this test binary
	cmd.Env = append(os.Environ(), helperEnv+"=1", "FC_REQUEST="+path, "FC_CRASHES="+strconv.Itoa(crashes))
	return cmd
}

// killInIntent starts the runner and kills it with SIGKILL once its intent
// stage has started for the nth time.
func killInIntent(t *testing.T, path, dir string, crashes, n int) {
	t.Helper()
	cmd := runnerProc(t.Context(), path, crashes)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if raw, _ := os.ReadFile(filepath.Join(dir, "intent-starts")); len(raw) >= n {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("intent start %d never came\n%s", n, stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

// A runner that picks up a run with saved progress says so: run_resumed
// with the recovery count, right after run_started, and resumed in the
// result.
func TestARunKilledTwiceResumesAndSaysSo(t *testing.T) {
	path, dir := request(t, nil)
	killInIntent(t, path, dir, 2, 1)
	killInIntent(t, path, dir, 2, 2)

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := runnerProc(ctx, path, 2)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stream, err := cmd.Output()
	if err != nil {
		t.Fatalf("the resumed run: %v\n%s", err, stderr.String())
	}
	res, events := checkOutput(t, stream, dir)
	if events[1].Type != contract.EventRunResumed {
		t.Fatalf("events %v: want run_resumed right after run_started", types(events))
	}
	if d := events[1].Data.(*contract.RunResumed); d.RecoveryAttempt != 2 {
		t.Errorf("recovery_attempt %d, want 2", d.RecoveryAttempt)
	}
	if res.Resumed == nil || *res.Resumed != 2 {
		t.Errorf("result resumed %v, want 2", res.Resumed)
	}
	if res.Verdict != contract.VerdictNotApplicable {
		t.Errorf("verdict %s, want not_applicable", res.Verdict)
	}
}

// A run that never crashed is not resumed, and says nothing about it.
func TestARunThatNeverCrashedIsNotResumed(t *testing.T) {
	path, dir := request(t, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := runnerProc(ctx, path, 0)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stream, err := cmd.Output()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	res, events := checkOutput(t, stream, dir)
	for _, e := range events {
		if e.Type == contract.EventRunResumed {
			t.Errorf("events %v: a fresh run said it resumed", types(events))
		}
	}
	if res.Resumed != nil {
		t.Errorf("result resumed %d, want none", *res.Resumed)
	}
}

func types(events []contract.Event) []contract.EventType {
	out := make([]contract.EventType, 0, len(events))
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}
