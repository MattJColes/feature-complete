package dbos

import (
	"bufio"
	"context"
	"encoding/json"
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

	transact "github.com/dbos-inc/dbos-transact-golang/dbos"

	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// The tests run a three-step workflow in a child process: this test binary,
// re-run with FC_RUNTIME_HELPER set. Each step appends a line to a log file,
// so the parent can count how often each body ran across process deaths.
// Step 2 signals that it has started and then blocks, so the parent can kill
// the process inside it with SIGKILL.

const helperEnv = "FC_RUNTIME_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		os.Exit(helper())
	}
	os.Exit(m.Run())
}

// helperResult is what the helper prints on its last stdout line.
type helperResult struct {
	ID       string `json:"id"`
	Restarts int    `json:"restarts"`
	Replayed bool   `json:"replayed"`
	Step2    string `json:"step2"`
	// Recoveries is what Recoveries said inside the run's last execution.
	Recoveries string        `json:"recoveries"`
	Child      string        `json:"child"`
	Budget     runtime.Usage `json:"budget"`
	Usage      int64         `json:"usage"`
	// ChildStatus is the status of <run id>/c/1/a/1, looked up by ID.
	ChildStatus string `json:"child_status"`
	Error       string `json:"error"`
}

func helper() int {
	dir := os.Getenv("FC_DIR")
	logPath := filepath.Join(dir, "steps.log")
	class := runtime.Class(os.Getenv("FC_CLASS"))
	blockAlways := os.Getenv("FC_BLOCK_ALWAYS") != ""
	// FC_CHILD_FIRST runs the child before step 2, so a kill in step 2
	// comes after a finished child. FC_NO_BLOCK never blocks in step 2.
	childFirst := os.Getenv("FC_CHILD_FIRST") != ""
	noBlock := os.Getenv("FC_NO_BLOCK") != ""

	var rt *Runtime
	ready := make(chan struct{})
	record := func(line string) {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // the test's own temp dir
		if err != nil {
			panic(err)
		}
		fmt.Fprintln(f, line, rt.Epoch())
		_ = f.Close()
	}
	count := func(prefix string) int {
		raw, _ := os.ReadFile(logPath) //nolint:gosec // the test's own temp dir
		n := 0
		for _, l := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(l, prefix+" ") {
				n++
			}
		}
		return n
	}
	step := func(name string) runtime.StepFunc {
		return func(context.Context) ([]byte, runtime.Usage, error) {
			record(name)
			return []byte(name + " done"), runtime.Usage{InputTokens: 10}, nil
		}
	}
	var budget runtime.Usage
	run := func(ctx context.Context, _ []byte) ([]byte, error) {
		// New may resume a queued workflow before it returns, so wait for
		// the runtime variable to be assigned first.
		<-ready
		r := rt
		recoveries, err := r.Recoveries(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := r.Step(ctx, "one", runtime.Safe, step("step1")); err != nil {
			return nil, err
		}
		runChild := func() ([]byte, error) {
			wait, err := r.ChildRun(ctx, "c/1/a/1", []byte("child in"))
			if err != nil {
				return nil, err
			}
			return wait()
		}
		var child []byte
		if childFirst {
			var err error
			if child, err = runChild(); err != nil {
				return nil, err
			}
		}
		budget = r.Usage()
		step2 := "ok"
		_, err = r.Step(ctx, "two", class, func(c context.Context) ([]byte, runtime.Usage, error) {
			first := count("step2") == 0
			record("step2")
			if (first || blockAlways) && !noBlock {
				_ = os.WriteFile(filepath.Join(dir, "in-step-2"), nil, 0o600) //nolint:gosec // the test's own temp dir
				<-c.Done()                                                    // wait to be killed or stopped
				return nil, runtime.Usage{}, c.Err()
			}
			return []byte("two done"), runtime.Usage{InputTokens: 10}, nil
		})
		switch {
		case errors.Is(err, runtime.ErrInterrupted):
			step2 = "interrupted"
		case err != nil:
			return nil, err
		}
		if !childFirst {
			if child, err = runChild(); err != nil {
				return nil, err
			}
		}
		if _, err := r.Step(ctx, "three", runtime.Safe, step("step3")); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]string{"step2": step2, "child": string(child), "recoveries": strconv.Itoa(recoveries)})
	}
	attempt := func(ctx context.Context, in []byte) ([]byte, error) {
		<-ready
		r := rt
		if os.Getenv("FC_STALE_CHILD") != "" {
			return []byte("stale"), nil
		}
		out, err := r.Step(ctx, "attempt", runtime.Safe, func(context.Context) ([]byte, runtime.Usage, error) {
			record("child")
			return append([]byte("child saw "), in...), runtime.Usage{InputTokens: 100, ModelCalls: 1, OutputTokens: 5, CostUSD: 1.25}, nil
		})
		if err == nil && os.Getenv("FC_KILL_CHILD") != "" {
			return r.Step(ctx, "pause", runtime.Unsafe, func(c context.Context) ([]byte, runtime.Usage, error) {
				_ = os.WriteFile(filepath.Join(dir, "in-step-2"), nil, 0o600) //nolint:gosec // the test's own temp dir
				<-c.Done()
				return nil, runtime.Usage{}, c.Err()
			})
		}
		return out, err
	}

	// As fc-runner's main does: a SIGTERM cancels the context.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var err error
	rt, err = New(ctx, Options{
		StateDir: filepath.Join(dir, "state"),
		Version:  os.Getenv("FC_VERSION"),
		Logs:     os.Stderr,
	}, runtime.Workflows{Run: run, Attempt: attempt})
	if err != nil {
		fmt.Fprintln(os.Stderr, "New:", err)
		return 1
	}
	close(ready)
	res := helperResult{}
	out, err := rt.Start(ctx, os.Getenv("FC_RUN_KEY"), []byte("input"))
	if err != nil {
		res.Error = err.Error()
		if errors.Is(err, runtime.ErrRecoveryLimit) {
			res.Error = "recovery limit"
		}
	} else {
		var body map[string]string
		_ = json.Unmarshal(out.Output, &body)
		res = helperResult{ID: out.ID, Restarts: out.Restarts, Replayed: out.Replayed,
			Step2: body["step2"], Child: body["child"], Recoveries: body["recoveries"], Budget: budget, Usage: rt.Usage().InputTokens}
		if h, err := transact.RetrieveWorkflow[[]byte](rt.ctx, out.ID+"/c/1/a/1"); err == nil {
			if st, err := h.GetStatus(); err == nil {
				res.ChildStatus = string(st.Status)
			}
		}
	}
	_ = rt.Close(context.Background())
	line, _ := json.Marshal(res)
	fmt.Println(string(line))
	return 0
}

type proc struct {
	t   *testing.T
	dir string
	key string
	// env is added to the helper's environment.
	env []string
}

func newProc(t *testing.T) *proc {
	t.Helper()
	return &proc{t: t, dir: t.TempDir(),
		key: "fc/1/local/0123456789abcdef/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253/e3b0c44298fc1c14"}
}

func (p *proc) cmd(ctx context.Context, version string, class runtime.Class, blockAlways bool) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // this test binary
	cmd.Env = append(os.Environ(), helperEnv+"=1", "FC_DIR="+p.dir, "FC_RUN_KEY="+p.key,
		"FC_VERSION="+version, "FC_CLASS="+string(class))
	if blockAlways {
		cmd.Env = append(cmd.Env, "FC_BLOCK_ALWAYS=1")
	}
	cmd.Env = append(cmd.Env, p.env...)
	return cmd
}

// killInStep2 starts the helper and kills it with SIGKILL once step 2 has
// started.
func (p *proc) killInStep2(version string, class runtime.Class, blockAlways bool) {
	p.t.Helper()
	p.signalInStep2(version, class, blockAlways, syscall.SIGKILL)
}

// signalInStep2 starts the helper and sends it sig once step 2 has started,
// then waits for it to end.
func (p *proc) signalInStep2(version string, class runtime.Class, blockAlways bool, sig syscall.Signal) {
	p.t.Helper()
	marker := filepath.Join(p.dir, "in-step-2")
	_ = os.Remove(marker)
	cmd := p.cmd(p.t.Context(), version, class, blockAlways)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		p.t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			p.t.Fatalf("step 2 never started\n%s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(sig); err != nil {
		p.t.Fatal(err)
	}
	_ = cmd.Wait()
}

// finish runs the helper to the end, within limit, and returns its result.
func (p *proc) finish(version string, class runtime.Class, limit time.Duration) helperResult {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), limit)
	defer cancel()
	cmd := p.cmd(ctx, version, class, false)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		p.t.Fatalf("the run did not finish within %s\n%s", limit, stderr.String())
	}
	if err != nil {
		p.t.Fatalf("helper: %v\n%s", err, stderr.String())
	}
	return p.result(out, stderr.String())
}

func (p *proc) result(out []byte, stderr string) helperResult {
	p.t.Helper()
	var last string
	s := bufio.NewScanner(strings.NewReader(string(out)))
	for s.Scan() {
		last = s.Text()
	}
	var r helperResult
	if err := json.Unmarshal([]byte(last), &r); err != nil {
		p.t.Fatalf("helper printed %q: %v\n%s", out, err, stderr)
	}
	return r
}

// counts is how often each step body ran.
func (p *proc) counts() map[string]int {
	p.t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.dir, "steps.log"))
	if err != nil {
		p.t.Fatal(err)
	}
	c := map[string]int{}
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, _, _ := strings.Cut(l, " ")
		c[name]++
	}
	return c
}

func TestSafeStepRunsAgainAfterAKill(t *testing.T) {
	p := newProc(t)
	p.killInStep2("1.0.0+contract.1", runtime.Safe, false)
	r := p.finish("1.0.0+contract.1", runtime.Safe, 20*time.Second)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	want := map[string]int{"step1": 1, "step2": 2, "child": 1, "step3": 1}
	if got := p.counts(); !equal(got, want) {
		t.Errorf("step bodies ran %v, want %v", got, want)
	}
	if r.ID != p.key || r.Step2 != "ok" || r.Child != "child saw child in" || r.ChildStatus != "SUCCESS" {
		t.Errorf("result = %+v", r)
	}
	if r.Recoveries != "1" {
		t.Errorf("recoveries = %q after one kill, want 1", r.Recoveries)
	}
	// Usage is summed from recorded steps, so the resumed process still
	// counts step 1, which it did not run.
	if r.Usage != 130 {
		t.Errorf("usage = %d input tokens, want 130", r.Usage)
	}
}

// A child attempt that finished before the crash is not run again on
// resume; its recorded result comes back. Its spend must still count, so
// the resumed run's usage matches a run that was never interrupted.
func TestAFinishedChildStillCountsAfterAKill(t *testing.T) {
	whole := newProc(t)
	whole.env = []string{"FC_CHILD_FIRST=1", "FC_NO_BLOCK=1"}
	want := whole.finish("1.0.0+contract.1", runtime.Safe, 20*time.Second)
	if want.Error != "" || want.Usage != 130 {
		t.Fatalf("uninterrupted run = %+v, want 130 input tokens", want)
	}

	p := newProc(t)
	p.env = []string{"FC_CHILD_FIRST=1"}
	p.killInStep2("1.0.0+contract.1", runtime.Safe, false)
	r := p.finish("1.0.0+contract.1", runtime.Safe, 20*time.Second)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	if got := p.counts(); got["child"] != 1 {
		t.Errorf("step bodies ran %v, want the child once", got)
	}
	if r.Usage != want.Usage {
		t.Errorf("resumed usage = %d input tokens, want %d as in an uninterrupted run", r.Usage, want.Usage)
	}
}

func TestPendingChildSpend(t *testing.T) {
	const version = "1.0.0+contract.1"
	for _, tc := range []struct {
		name, want string
		killAgain  bool
	}{
		{"ordinary replay", "child saw child in", false},
		{"stale without replay", "stale", false},
		{"cached stale result", "stale", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newProc(t)
			p.env = []string{"FC_CHILD_FIRST=1", "FC_KILL_CHILD=1"}
			p.killInStep2(version, runtime.Safe, false)
			p.env = []string{"FC_CHILD_FIRST=1"}
			if tc.want == "stale" {
				p.env = append(p.env, "FC_STALE_CHILD=1")
			}
			if tc.killAgain {
				p.killInStep2(version, runtime.Safe, false)
			}
			p.env = append(p.env, "FC_NO_BLOCK=1")
			r := p.finish(version, runtime.Safe, 20*time.Second)
			if r.Error != "" || r.Child != tc.want || p.counts()["child"] != 1 {
				t.Fatalf("result = %+v, calls = %v", r, p.counts())
			}
			want := runtime.Usage{InputTokens: 110, OutputTokens: 5, ModelCalls: 1, CostUSD: 1.25}
			if r.Budget != want || r.Usage != 130 {
				t.Errorf("before next step = %+v, want %+v, final tokens = %d, want 130", r.Budget, want, r.Usage)
			}
		})
	}
}

func TestRecoveriesCountsEachResume(t *testing.T) {
	p := newProc(t)
	p.killInStep2("1.0.0+contract.1", runtime.Safe, true)
	p.killInStep2("1.0.0+contract.1", runtime.Safe, true)
	r := p.finish("1.0.0+contract.1", runtime.Safe, 20*time.Second)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	if r.Recoveries != "2" {
		t.Errorf("after two kills: recoveries = %q, want 2", r.Recoveries)
	}
}

// A SIGTERM, as one Ctrl-C in fcx sends, stops the process without giving
// the run up: DBOS must not mark it cancelled, or the next start would begin
// again under /r/1 and pay for finished steps twice. The next start resumes
// it, and an unsafe step it stopped is interrupted, never repeated.
func TestAStoppedRunResumes(t *testing.T) {
	for _, class := range []runtime.Class{runtime.Safe, runtime.Unsafe} {
		t.Run(string(class), func(t *testing.T) {
			p := newProc(t)
			p.signalInStep2("1.0.0+contract.1", class, false, syscall.SIGTERM)
			r := p.finish("1.0.0+contract.1", class, 20*time.Second)
			if r.Error != "" {
				t.Fatal(r.Error)
			}
			if r.ID != p.key || r.Recoveries != "1" {
				t.Errorf("finished as %q after %s recoveries, want %q resumed once", r.ID, r.Recoveries, p.key)
			}
			want := map[string]int{"step1": 1, "step2": 2, "child": 1, "step3": 1}
			wantStep2 := "ok"
			if class == runtime.Unsafe {
				want["step2"], wantStep2 = 1, "interrupted"
			}
			if got := p.counts(); !equal(got, want) {
				t.Errorf("step bodies ran %v, want %v", got, want)
			}
			if r.Step2 != wantStep2 {
				t.Errorf("step 2 = %q, want %q", r.Step2, wantStep2)
			}
		})
	}
}

func TestUnsafeStepIsInterruptedNotRepeated(t *testing.T) {
	p := newProc(t)
	p.killInStep2("1.0.0+contract.1", runtime.Unsafe, false)
	r := p.finish("1.0.0+contract.1", runtime.Unsafe, 20*time.Second)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	want := map[string]int{"step1": 1, "step2": 1, "child": 1, "step3": 1}
	if got := p.counts(); !equal(got, want) {
		t.Errorf("step bodies ran %v, want %v", got, want)
	}
	if r.Step2 != "interrupted" {
		t.Errorf("step 2 = %q, want interrupted", r.Step2)
	}
}

func TestAFinishedRunReturnsItsRecordedResult(t *testing.T) {
	p := newProc(t)
	p.killInStep2("1.0.0+contract.1", runtime.Safe, false)
	first := p.finish("1.0.0+contract.1", runtime.Safe, 20*time.Second)
	before := p.counts()
	again := p.finish("1.0.0+contract.1", runtime.Safe, 20*time.Second)
	if !again.Replayed || again.Step2 != first.Step2 || again.ID != first.ID {
		t.Errorf("second start = %+v, want the recorded %+v", again, first)
	}
	if after := p.counts(); !equal(after, before) {
		t.Errorf("a finished run ran steps again: %v, then %v", before, after)
	}
}

func TestAVersionChangeStartsFreshUnderR1(t *testing.T) {
	p := newProc(t)
	p.killInStep2("0.3.0+contract.1", runtime.Safe, false)
	start := time.Now()
	r := p.finish("0.4.0+contract.1", runtime.Safe, 5*time.Second)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	if r.ID != p.key+"/r/1" || r.Restarts != 1 || r.ChildStatus != "SUCCESS" {
		t.Errorf("finished as %q (restarts %d), want %q", r.ID, r.Restarts, p.key+"/r/1")
	}
	// The fresh run is a first run, not a resume.
	if r.Recoveries != "0" {
		t.Errorf("recoveries = %q for the fresh run, want 0", r.Recoveries)
	}
	t.Logf("version change finished in %s", time.Since(start).Round(time.Millisecond))
	// The fresh run starts from step 1.
	if got := p.counts(); got["step1"] != 2 || got["step3"] != 1 {
		t.Errorf("step bodies ran %v", got)
	}
}

func TestACrashLoopEndsAtTheRecoveryLimit(t *testing.T) {
	p := newProc(t)
	var starts int
	var r helperResult
	for starts = 1; starts <= runtime.MaxRecoveryAttempts+3; starts++ {
		marker := filepath.Join(p.dir, "in-step-2")
		_ = os.Remove(marker)
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		cmd := p.cmd(ctx, "1.0.0+contract.1", runtime.Safe, true)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan []byte, 1)
		go func() {
			out := new(strings.Builder)
			_, _ = bufio.NewReader(stdout).WriteTo(out)
			done <- []byte(out.String())
		}()
		var out []byte
		ended := false
		for !ended {
			select {
			case out = <-done:
				ended = true
			case <-time.After(10 * time.Millisecond):
				if _, err := os.Stat(marker); err == nil {
					_ = cmd.Process.Signal(syscall.SIGKILL)
					out = <-done
					ended = true
				}
			}
		}
		_ = cmd.Wait()
		cancel()
		if len(out) > 0 {
			r = p.result(out, stderr.String())
			break
		}
	}
	if r.Error != "recovery limit" {
		t.Fatalf("after %d starts the run ended %+v, want the recovery limit", starts, r)
	}
	t.Logf("start %d ended at the recovery limit; step 2 ran %d times", starts, p.counts()["step2"])
	// The first run and MaxRecoveryAttempts recoveries each crash; the
	// next start gives up instead of running step 2 again.
	if want := runtime.MaxRecoveryAttempts + 2; starts != want {
		t.Errorf("start %d hit the limit, want start %d", starts, want)
	}
	if got, want := p.counts()["step2"], runtime.MaxRecoveryAttempts+1; got != want {
		t.Errorf("step 2 ran %d times, want %d", got, want)
	}
}

func TestOptionsAreRequired(t *testing.T) {
	wf := runtime.Workflows{
		Run:     func(context.Context, []byte) ([]byte, error) { return nil, nil },
		Attempt: func(context.Context, []byte) ([]byte, error) { return nil, nil },
	}
	for name, o := range map[string]Options{
		"no state dir": {Version: "1.0.0+contract.1"},
		"no version":   {StateDir: t.TempDir()},
	} {
		t.Run(name, func(t *testing.T) {
			if rt, err := New(t.Context(), o, wf); err == nil {
				_ = rt.Close(t.Context())
				t.Fatal("accepted")
			}
		})
	}
}

func equal(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestSynthesisReplaysWithoutCallingTheModelTwice(t *testing.T) {
	count := 0
	unused := func(context.Context, []byte) ([]byte, error) { return nil, nil }
	rt, err := New(t.Context(), Options{StateDir: t.TempDir(), Version: "test", Synthesis: func(_ context.Context, prompt string) ([]byte, runtime.Usage, error) {
		count++
		return []byte(prompt + " reply"), runtime.Usage{ModelCalls: 1}, nil
	}}, runtime.Workflows{Run: unused, Attempt: unused})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rt.Close(t.Context()) }()
	for range 2 {
		data, err := rt.Synthesise(t.Context(), "run", "create")
		if err != nil || string(data) != "create reply" {
			t.Fatalf("%q: %v", data, err)
		}
	}
	if count != 1 || rt.Usage().ModelCalls != 1 {
		t.Fatalf("calls %d usage %+v", count, rt.Usage())
	}
}
