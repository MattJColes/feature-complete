package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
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
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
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
			if os.Getenv("FC_STAGES") == "stopping" {
				return stopping{dir: o.Request.Workspace.Dir}
			}
			return crashing{dir: o.Request.Workspace.Dir, crashes: crashes}
		},
	}
	// As fc-runner's main does: a SIGTERM or SIGINT cancels the context.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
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

// stopping is a stage set whose intent stage finishes, counting its calls
// in intent-calls, and whose boot waits to be stopped the first time. The
// next boot fails, so the resumed run ends not_runnable.
type stopping struct{ dir string }

func (s stopping) Intent(context.Context, intent.Emitter) (intent.Outcome, error) {
	path := filepath.Join(s.dir, "intent-calls")
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(raw, 'x'), 0o600); err != nil { //nolint:gosec // the test's own run folder
		return intent.Outcome{}, err
	}
	return intent.Outcome{Class: intent.Runtime, Spend: runtime.Usage{InputTokens: 2000, ModelCalls: 2}}, nil
}

func (s stopping) Boot(ctx context.Context) (run.Session, error) {
	marker := filepath.Join(s.dir, "boot-started")
	if _, err := os.Stat(marker); err == nil {
		return nil, bootFailed{}
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		return nil, err
	}
	<-ctx.Done()
	return nil, fmt.Errorf("boot: %w", ctx.Err())
}

// bootFailed is a boot error that ends the run not_runnable.
type bootFailed struct{}

func (bootFailed) Error() string  { return "the app did not boot" }
func (bootFailed) Reason() string { return "boot_failed" }

// runnerProc runs the helper on one request.
func runnerProc(ctx context.Context, path string, crashes int, env ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // this test binary
	cmd.Env = append(os.Environ(), helperEnv+"=1", "FC_REQUEST="+path, "FC_CRASHES="+strconv.Itoa(crashes))
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// A SIGTERM, as one Ctrl-C in fcx sends, stops the run without giving it
// up: the next start resumes it, and the intent stage's finished model
// calls are not made again.
func TestAStoppedRunResumes(t *testing.T) {
	path, dir := request(t, nil)
	cmd := runnerProc(t.Context(), path, 0, "FC_STAGES=stopping")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "boot-started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("boot never started\n%s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatalf("a stopped runner exited 0\n%s", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, run.ResultFile)); !os.IsNotExist(err) {
		t.Fatalf("a stopped run wrote a result: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	again := runnerProc(ctx, path, 0, "FC_STAGES=stopping")
	stderr.Reset()
	again.Stderr = &stderr
	stream, err := again.Output()
	if err != nil {
		t.Fatalf("the resumed run: %v\n%s", err, stderr.String())
	}
	res, events := checkOutput(t, stream, dir)
	if events[1].Type != contract.EventRunResumed {
		t.Fatalf("events %v: want run_resumed right after run_started", types(events))
	}
	if res.Resumed == nil || *res.Resumed != 1 || res.Reason != "boot_failed" {
		t.Errorf("result resumed %v, reason %q; want 1 and boot_failed", res.Resumed, res.Reason)
	}
	if calls, _ := os.ReadFile(filepath.Join(dir, "intent-calls")); string(calls) != "x" {
		t.Errorf("the intent stage ran %d times, want once: its recorded output is replayed", len(calls))
	}
	// The replayed intent step still counts what it spent.
	if u := res.Usage; u == nil || u.ModelCalls == nil || *u.ModelCalls != 2 {
		t.Errorf("usage %+v, want the intent stage's 2 model calls", res.Usage)
	}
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

// A run that crashes on every start reaches the recovery limit. The run
// result has no field for why, so the runner says it on stderr, naming the
// limit, and exits 3 without a result: fcx turns that into not_runnable
// with reason sandbox_unavailable and shows the line.
func TestARunPastTheRecoveryLimitNamesIt(t *testing.T) {
	path, dir := request(t, nil)
	for start := 1; start <= runtime.MaxRecoveryAttempts+3; start++ {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		cmd := runnerProc(ctx, path, 1000)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			cancel()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var exited, killed bool
		var err error
		for !exited {
			select {
			case err = <-done:
				exited = true
			case <-time.After(10 * time.Millisecond):
				if raw, _ := os.ReadFile(filepath.Join(dir, "intent-starts")); len(raw) >= start {
					_ = cmd.Process.Signal(syscall.SIGKILL)
					err, exited, killed = <-done, true, true
				}
			}
		}
		cancel()
		if killed {
			continue // in its intent stage
		}
		t.Logf("start %d ended: %v", start, err)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 3 {
			t.Fatalf("start %d: %v, want exit 3\n%s", start, err, stderr.String())
		}
		want := fmt.Sprintf("recovery limit of %d", runtime.MaxRecoveryAttempts)
		last := strings.TrimSpace(stderr.String())
		last = last[strings.LastIndex(last, "\n")+1:]
		if !strings.Contains(last, "crashed too often") || !strings.Contains(last, want) {
			t.Errorf("last stderr line %q, want it to say the run crashed too often and name the %s", last, want)
		}
		if _, err := os.Stat(filepath.Join(dir, run.ResultFile)); !os.IsNotExist(err) {
			t.Errorf("the runner wrote a result: %v", err)
		}
		return
	}
	t.Fatal("the run never reached its recovery limit")
}
