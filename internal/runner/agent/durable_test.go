package agent_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/runtime/dbos"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// These tests run a whole criterion under the DBOS runtime in a child
// process: this test binary, re-run with FC_AGENT_HELPER set. The app is an
// httptest server in the parent, so it outlives the runner. The parent sends SIGKILL
// during the first listing or after the unsafe submit reaches the server.

const agentHelperEnv = "FC_AGENT_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(agentHelperEnv) != "" {
		os.Exit(agentHelper())
	}
	os.Exit(m.Run())
}

type helperItem struct {
	ID      string `json:"id"`
	What    string `json:"what"`
	Attempt int    `json:"attempt"`
	Outcome string `json:"outcome,omitempty"`
}

type helperReport struct {
	RetryRefused bool         `json:"retry_refused"`
	Attempt      int          `json:"attempt"`
	Status       string       `json:"status"`
	Interrupted  []string     `json:"interrupted"`
	Items        []helperItem `json:"items"`
	Removed      []string     `json:"removed"`
	Error        string       `json:"error"`
}

var recordedAs = regexp.MustCompile(`Recorded as (ev-[0-9]{4,})`)

// script plays the model: list the invoices, void one, check the listing
// it recorded, then propose. It picks its move from the turns so far, so a
// resumed process carries on where the recorded turns stop.
type script struct{ retryRefused atomic.Bool }

func (s *script) Complete(_ context.Context, req model.Request) (model.Response, error) {
	turn, first := 0, ""
	interrupted := false
	for _, m := range req.Messages {
		if m.Role == model.RoleAssistant {
			turn++
		}
		for _, r := range m.ToolResults {
			if r.CallID == "call_2" && r.IsError && strings.Contains(r.Content, "earlier call was interrupted") {
				s.retryRefused.Store(true)
			}
			if r.IsError && strings.HasPrefix(r.Content, "interrupted:") {
				interrupted = true
			}
			if id := recordedAs.FindStringSubmatch(r.Content); id != nil && first == "" {
				first = id[1]
			}
		}
	}
	if turn == 2 && os.Getenv("FC_STOP_AFTER_TOOL") == "1" {
		os.Exit(77) // The POST step has returned, but its attempt has not finished.
	}
	calls := [][]model.ToolCall{
		{use("http", `{"url": "/api/invoices"}`)},
		{use("http", `{"method": "POST", "url": "/api/invoices/7/void"}`)},
		{use("check", fmt.Sprintf(`{"evidence_id": %q, "status": 200}`, first))},
		{use("propose", `{"status": "unverified", "evidence_ids": [], "reasoning": "the void's effect is unknown"}`)},
	}
	// A new tool call ID must not let the model submit again after recovery.
	if interrupted {
		calls = slices.Insert(calls, 2, calls[1])
	}
	if turn >= len(calls) {
		return model.Response{}, errors.New("script: no turn left")
	}
	c := calls[turn]
	c[0].ID = fmt.Sprintf("call_%d", turn)
	return model.Response{Model: req.Model, ToolCalls: c, StopReason: model.StopToolUse}, nil
}

func agentHelper() int {
	dir := os.Getenv("FC_DIR")
	app := os.Getenv("FC_APP")
	sandbox := os.Getenv("FC_SANDBOX_EPOCH")
	report := func(r helperReport) int {
		line, _ := json.Marshal(r)
		fmt.Println(string(line))
		return 0
	}

	w, err := capture.NewWriter(filepath.Join(dir, "evidence"), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		return report(helperReport{Error: err.Error()})
	}
	defer func() { _ = w.Close() }()
	lock, err := browser.NewLock(app, nil)
	if err != nil {
		return report(helperReport{Error: err.Error()})
	}
	crit := contract.Criterion{ID: "ac-2", Number: 2, Surface: contract.SurfaceAPI, Source: "assumed",
		Given: "invoice 7 exists", When: "a member voids it", Then: "the reply is 403"}

	// The workflows can be recovered while New is still launching, so they
	// wait until the runtime is there.
	var rt *dbos.Runtime
	var replies script
	ready := make(chan struct{})
	run := func(ctx context.Context, _ []byte) ([]byte, error) {
		<-ready
		var batch agent.Batch
		wait, err := batch.StartAttempts(ctx, rt, 2, agent.DefaultMaxAttempts, func(n int) ([]byte, error) {
			return json.Marshal(n)
		})
		if err != nil {
			return nil, err
		}
		res, err := wait()
		if err != nil {
			return nil, err
		}
		return json.Marshal(res)
	}
	attempt := func(ctx context.Context, in []byte) ([]byte, error) {
		<-ready
		var n int
		if err := json.Unmarshal(in, &n); err != nil {
			return nil, err
		}
		cfg := agent.Config{Runtime: rt, Model: &replies, ModelName: "main-model",
			Tools: tools.Set(tools.HTTP{}, tools.Check{}), MaxTurns: 6}
		env := &tools.Env{Criterion: crit, Attempt: n, BaseURL: app, Lock: lock, Evidence: w}
		res, err := agent.Attempt(ctx, cfg, env, "", sandbox)
		if err != nil {
			return nil, err
		}
		return json.Marshal(res)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rt, err = dbos.New(ctx, dbos.Options{StateDir: filepath.Join(dir, "state"), Version: "1.0.0+contract.1", Logs: os.Stderr},
		runtime.Workflows{Run: run, Attempt: attempt})
	if err != nil {
		return report(helperReport{Error: err.Error()})
	}
	close(ready)
	defer func() { _ = rt.Close(context.Background()) }()

	out, err := rt.Start(ctx, "fc/1/local/repo/abc/def", nil)
	if err != nil {
		return report(helperReport{Error: err.Error()})
	}
	var res agent.AttemptResult
	if err := json.Unmarshal(out.Output, &res); err != nil || res.Outcome == nil {
		return report(helperReport{Error: fmt.Sprintf("result %s: %v", out.Output, err)})
	}
	removed, err := w.RemoveUnindexed()
	if err != nil {
		return report(helperReport{Error: err.Error()})
	}
	r := helperReport{RetryRefused: replies.retryRefused.Load(), Attempt: res.Attempt, Status: string(res.Outcome.Proposal.Status),
		Interrupted: res.Outcome.Interrupted, Removed: removed}
	for _, it := range w.Index().Items {
		what := it.Subkind
		if what == "" {
			what = string(it.Kind)
		}
		r.Items = append(r.Items, helperItem{ID: it.ID, What: what, Attempt: it.Attempt, Outcome: it.Outcome})
	}
	return report(r)
}

// voidingApp blocks the first request of the chosen method until the client goes away.
type voidingApp struct {
	srv     *httptest.Server
	posts   atomic.Int32
	blocked chan struct{}
	gets    atomic.Int32
}

func newVoidingApp(t *testing.T, blockMethod string) *voidingApp {
	t.Helper()
	a := &voidingApp{blocked: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/invoices", func(w http.ResponseWriter, r *http.Request) {
		if a.gets.Add(1) == 1 && blockMethod == http.MethodGet {
			close(a.blocked)
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id": 7}]`)
	})
	mux.HandleFunc("POST /api/invoices/7/void", func(w http.ResponseWriter, r *http.Request) {
		if a.posts.Add(1) == 1 && blockMethod == http.MethodPost {
			close(a.blocked)
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error": "admins only"}`)
	})
	a.srv = httptest.NewServer(mux)
	t.Cleanup(a.srv.Close)
	return a
}

type runner struct {
	t   *testing.T
	dir string
	app *voidingApp
}

func (r *runner) cmd(ctx context.Context, sandbox string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // this test binary
	cmd.Env = append(os.Environ(), agentHelperEnv+"=1", "FC_DIR="+r.dir, "FC_APP="+r.app.srv.URL,
		"FC_SANDBOX_EPOCH="+sandbox)
	return cmd
}

// killDuringRequest starts the runner and kills it while the selected request is in flight.
func (r *runner) killDuringRequest(sandbox string) {
	r.t.Helper()
	cmd := r.cmd(r.t.Context(), sandbox)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	select {
	case <-r.app.blocked:
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		r.t.Fatalf("the selected request never reached the app\n%s", stderr.String())
	}
	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		r.t.Fatal(err)
	}
	_ = cmd.Wait()
}

func (r *runner) finish(sandbox string) helperReport {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), 40*time.Second)
	defer cancel()
	cmd := r.cmd(ctx, sandbox)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		r.t.Fatalf("runner: %v\n%s", err, stderr.String())
	}
	var last string
	for s := bufio.NewScanner(strings.NewReader(string(out))); s.Scan(); {
		last = s.Text()
	}
	var rep helperReport
	if err := json.Unmarshal([]byte(last), &rep); err != nil {
		r.t.Fatalf("runner printed %q: %v\n%s", out, err, stderr.String())
	}
	if rep.Error != "" {
		r.t.Fatalf("runner: %s\n%s", rep.Error, stderr.String())
	}
	return rep
}

func items(rep helperReport) string {
	var parts []string
	for _, it := range rep.Items {
		s := fmt.Sprintf("%s %s a%d", it.ID, it.What, it.Attempt)
		if it.Outcome != "" {
			s += " " + it.Outcome
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

func TestKilledMidSubmitResumesInterruptedWithOneSubmission(t *testing.T) {
	r := &runner{t: t, dir: t.TempDir(), app: newVoidingApp(t, http.MethodPost)}
	r.killDuringRequest("box-1")
	rep := r.finish("box-1")

	if got := r.app.posts.Load(); got != 1 {
		t.Errorf("the void reached the app %d times, want once", got)
	}
	if !rep.RetryRefused {
		t.Error("the model did not receive the refusal for the retry after resuming")
	}
	if rep.Attempt != 1 || strings.Join(rep.Interrupted, ",") != "http" || rep.Status != string(contract.StatusUnverified) {
		t.Errorf("report = %+v", rep)
	}
	// The listing recorded before the kill is still in the index, and the
	// check after the resume reads it.
	if got, want := items(rep), "ev-0001 exchange a1, ev-0002 check a1 pass"; got != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}

func TestAStaleSandboxRestartsTheAttempt(t *testing.T) {
	r := &runner{t: t, dir: t.TempDir(), app: newVoidingApp(t, http.MethodPost)}
	r.killDuringRequest("box-1")
	rep := r.finish("box-2")

	if rep.Attempt != 2 || strings.Join(rep.Interrupted, ",") != "http" || rep.Status != string(contract.StatusUnverified) {
		t.Errorf("report = %+v", rep)
	}
	if got := r.app.posts.Load(); got != 1 {
		t.Errorf("posts = %d, the fresh attempt repeated an interrupted void", got)
	}
	// Attempt 1's listing is kept, outside attempt 2's window.
	want := "ev-0001 exchange a1, ev-0002 exchange a2, ev-0003 check a2 pass"
	if got := items(rep); got != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}

func TestFreshAttemptCanSubmitAfterInterruptedRead(t *testing.T) {
	r := &runner{t: t, dir: t.TempDir(), app: newVoidingApp(t, http.MethodGet)}
	r.killDuringRequest("box-1")
	rep := r.finish("box-2")
	if got := r.app.posts.Load(); got != 1 || rep.Attempt != 2 || len(rep.Interrupted) != 0 {
		t.Fatalf("want one submission on the fresh attempt, got %d with %+v", got, rep)
	}
	if got, want := items(rep), "ev-0001 exchange a2, ev-0002 exchange a2, ev-0003 check a2 pass"; got != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}

func TestFreshAttemptDistinguishesRecordedInterruptionFromCompletedPost(t *testing.T) {
	for _, interrupted := range []bool{true, false} {
		t.Run(fmt.Sprintf("interrupted=%t", interrupted), func(t *testing.T) {
			block := ""
			if interrupted {
				block = http.MethodPost
			}
			r := &runner{t: t, dir: t.TempDir(), app: newVoidingApp(t, block)}
			if interrupted {
				r.killDuringRequest("box-1")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
			defer cancel()
			cmd := r.cmd(ctx, "box-1")
			cmd.Env = append(cmd.Env, "FC_STOP_AFTER_TOOL=1")
			if out, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState.ExitCode() != 77 {
				t.Fatalf("did not stop after POST: %v\n%s", err, out)
			}
			rep := r.finish("box-2")
			if rep.Attempt != 2 {
				t.Fatalf("expected fresh attempt: %+v", rep)
			}
			if interrupted {
				if got := r.app.posts.Load(); got != 1 || strings.Join(rep.Interrupted, ",") != "http" {
					t.Errorf("lost interruption, posts=%d report=%+v", got, rep)
				}
			} else if got := r.app.posts.Load(); got != 2 || len(rep.Interrupted) != 0 {
				t.Errorf("completed POST should allow a fresh attempt, posts=%d report=%+v", got, rep)
			}
		})
	}
}

func TestKilledBeforeSubmitResumesWithOneSubmission(t *testing.T) {
	r := &runner{t: t, dir: t.TempDir(), app: newVoidingApp(t, http.MethodGet)}
	r.killDuringRequest("box-1")
	if got := r.app.posts.Load(); got != 0 {
		t.Fatalf("unexpected submission before recovery: %d", got)
	}
	rep := r.finish("box-1")
	if got := r.app.gets.Load(); got != 2 {
		t.Errorf("listing reached the app %d times, want one interrupted and one completed", got)
	}
	if got := r.app.posts.Load(); got != 1 || rep.Attempt != 1 || len(rep.Interrupted) != 0 {
		t.Fatalf("want one submission on the original attempt, got %d with %+v", got, rep)
	}
	if got, want := items(rep), "ev-0001 exchange a1, ev-0002 exchange a1, ev-0003 check a1 pass"; got != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}
