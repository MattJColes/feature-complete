package launch

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// fakeRunner builds testdata/fakerunner for one test. The build cache makes
// every build after the first a link.
func fakeRunner(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fc-runner")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./testdata/fakerunner")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the fake runner: %v\n%s", err, out)
	}
	return bin
}

func example(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// setup gives a request for a fresh run directory, with the fake runner told
// to behave as mode, and provider as the model provider.
func setup(t *testing.T, mode, provider string) (contract.Request, string) {
	t.Helper()
	var req contract.Request
	if err := json.Unmarshal(example(t, "contract/run-request.json"), &req); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	req.Workspace.Dir = dir
	req.Model = &contract.ModelChoice{Provider: provider, Model: "some-model"}
	for name, src := range map[string]string{
		"mode":          "",
		"events.ndjson": "contract/run-events.ndjson",
		"result.json":   "report/report.json",
	} {
		data := []byte(mode)
		if src != "" {
			data = example(t, src)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return req, dir
}

func environ() []string {
	return []string{
		"PATH=/usr/bin:/bin",
		"HOME=/home/dev",
		"DOCKER_HOST=unix:///run/docker.sock",
		"GITHUB_TOKEN=ghp_forge",
		"GITLAB_TOKEN=glpat-forge",
		"FC_GITHUB_TOKEN=ghp_other",
		"ACTIONS_RUNTIME_TOKEN=actions",
		"AWS_ACCESS_KEY_ID=AKIAEXAMPLE",
		"AWS_SECRET_ACCESS_KEY=aws-secret",
		"AWS_SESSION_TOKEN=aws-session",
		"AWS_REGION=us-east-1",
		"ANTHROPIC_API_KEY=sk-ant-model",
		"OPENAI_API_KEY=sk-openai",
		"AZURE_STORAGE_KEY=store-secret",
		"GOOGLE_APPLICATION_CREDENTIALS=/creds.json",
		"DOCKER_CONFIG=/home/dev/.docker",
		"FC_REGISTRY_MIRRORS=mirror.example",
		"FC_REGISTRY_CA=/etc/ca.crt",
		"FC_REQUIRE_GVISOR=1",
		// The runner on the host, as on Linux, even when the tests run on
		// a Mac, where container mode is the default.
		"FC_RUNNER=host",
	}
}

func seen(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "env.json"))
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func run(t *testing.T, req contract.Request) (*Outcome, *strings.Builder, error) {
	t.Helper()
	var stderr strings.Builder
	out, err := Launch(t.Context(), req, Options{
		Runner:  fakeRunner(t),
		Environ: environ(),
		Stderr:  &stderr,
	})
	return out, &stderr, err
}

func TestAnthropicRunnerSeesOnlyItsKey(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	if _, stderr, err := run(t, req); err != nil {
		t.Fatalf("Launch: %v\n%s", err, stderr)
	}
	got := seen(t, dir)
	want := []string{"ANTHROPIC_API_KEY", "DOCKER_HOST",
		"FC_REGISTRY_CA", "FC_REGISTRY_MIRRORS", "FC_REQUIRE_GVISOR", "HOME", "PATH"}
	if !slices.Equal(got, want) {
		t.Errorf("runner saw %v, want %v", got, want)
	}
}

func TestBedrockRunnerSeesTheAWSChain(t *testing.T) {
	req, dir := setup(t, "ok", "bedrock")
	if _, stderr, err := run(t, req); err != nil {
		t.Fatalf("Launch: %v\n%s", err, stderr)
	}
	got := seen(t, dir)
	want := []string{"AWS_ACCESS_KEY_ID", "AWS_REGION", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
		"DOCKER_HOST", "FC_REGISTRY_CA", "FC_REGISTRY_MIRRORS", "FC_REQUIRE_GVISOR", "HOME", "PATH"}
	if !slices.Equal(got, want) {
		t.Errorf("runner saw %v, want %v", got, want)
	}
}

func TestNoProviderPassesAForgeOrStoreSecret(t *testing.T) {
	for _, p := range Providers() {
		t.Run(p, func(t *testing.T) {
			env, err := Environ(p, environ())
			if err != nil {
				t.Fatal(err)
			}
			for _, kv := range env {
				name, _, _ := strings.Cut(kv, "=")
				switch {
				case strings.Contains(name, "GITHUB"), strings.Contains(name, "GITLAB"),
					strings.HasPrefix(name, "ACTIONS_"), strings.HasPrefix(name, "AZURE_STORAGE"),
					name == "DOCKER_CONFIG":
					t.Errorf("%s passes %s", p, name)
				}
			}
		})
	}
}

func TestEnvironRefusesAnUnknownProvider(t *testing.T) {
	if _, err := Environ("chatgpt", environ()); err == nil {
		t.Fatal("accepted an unknown provider")
	}
}

func TestEventsAreValidatedAndPassedOn(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	var types []contract.EventType
	out, err := Launch(t.Context(), req, Options{
		Runner:  fakeRunner(t),
		Environ: environ(),
		OnEvent: func(e contract.Event) { types = append(types, e.Type) },
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Count(strings.TrimSpace(string(example(t, "contract/run-events.ndjson"))), "\n") + 1
	if len(types) != lines || types[0] != "run_started" {
		t.Errorf("got %d events starting %v, want %d starting run_started", len(types), types[:1], lines)
	}
	if out.Result.RunKey != req.RunKey || out.Synthesised {
		t.Errorf("result = %+v", out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, RequestFile))
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindRequest, raw); err != nil {
		t.Errorf("written request is invalid: %v", err)
	}
	if strings.Contains(string(raw), "sk-ant-model") {
		t.Error("the request holds a credential")
	}
}

func TestANonJSONLineFailsTheRun(t *testing.T) {
	req, _ := setup(t, "bad-line", "anthropic")
	_, _, err := run(t, req)
	if err == nil {
		t.Fatal("accepted a non-JSON line")
	}
	for _, want := range []string{"line 3", "not a valid event", "starting browser"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestStreamChecks(t *testing.T) {
	for mode, want := range map[string]string{
		"seq-gap":   "seq",
		"other-run": "run key",
	} {
		t.Run(mode, func(t *testing.T) {
			req, _ := setup(t, mode, "anthropic")
			_, _, err := run(t, req)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("err = %v, want one naming %q", err, want)
			}
		})
	}
}

// The first event must carry seq 0: any other first seq means the runner
// replayed events from elsewhere or the stream lost its head.
func TestTheFirstEventMustStartAtSeqZero(t *testing.T) {
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	first := strings.Split(strings.TrimSpace(string(example(t, "contract/run-events.ndjson"))), "\n")[0]
	var doc map[string]any
	if err := json.Unmarshal([]byte(first), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["seq"] != float64(0) {
		t.Fatalf("the example's first event has seq %v, want 0", doc["seq"])
	}
	runKey := doc["run_key"].(string)
	if err := readEvents(v, strings.NewReader(first+"\n"), runKey, nil); err != nil {
		t.Errorf("a first event with seq 0 was refused: %v", err)
	}
	doc["seq"] = float64(3)
	bad, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := readEvents(v, strings.NewReader(string(bad)+"\n"), runKey, nil); err == nil || !strings.Contains(err.Error(), "seq") {
		t.Errorf("a first event with seq 3: err = %v, want one naming seq", err)
	}
}

// A runner fcx stops is asked, not killed, so it removes its sandbox first.
// A kill left the sandbox running until a later boot reaped it.
func TestARejectedStreamLetsTheRunnerCleanUp(t *testing.T) {
	req, dir := setup(t, "bad-line-then-clean-up", "anthropic")
	_, _, err := run(t, req)
	if err == nil || !strings.Contains(err.Error(), "not a valid event") {
		t.Fatalf("err = %v, want the rejected line", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Errorf("the runner was stopped without the chance to clean up: %v", err)
	}
}

// cancelOnceStarted is a context cancelled, as one Ctrl-C cancels fcx's,
// once the fake runner in dir says it has started.
func cancelOnceStarted(t *testing.T, dir string) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	return ctx
}

func TestACancelledToolCleansUp(t *testing.T) {
	req, dir := setup(t, "wait-then-clean-up", "anthropic")
	ctx := cancelOnceStarted(t, dir)
	err := Tool(ctx, req, ToolOptions{Runner: fakeRunner(t), Environ: environ(), Args: []string{"map", "init"}})
	if err == nil {
		t.Fatal("a cancelled tool reported success")
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Errorf("the tool was stopped without the chance to clean up: %v", err)
	}
}

func TestACrashWithNoResultIsSandboxUnavailable(t *testing.T) {
	req, dir := setup(t, "crash", "anthropic")
	out, stderr, err := run(t, req)
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	r := out.Result
	if r.Verdict != contract.VerdictNotRunnable || r.Reason != "sandbox_unavailable" || r.VerdictRule != "V1" {
		t.Errorf("result = %s %s %s", r.Verdict, r.Reason, r.VerdictRule)
	}
	if r.Gate.ExitCode != 2 || !out.Synthesised {
		t.Errorf("gate = %+v, synthesised = %v", r.Gate, out.Synthesised)
	}
	if !strings.Contains(out.Detail, "exit status 2") || !strings.Contains(out.Detail, "permission denied") {
		t.Errorf("detail = %q", out.Detail)
	}
	if strings.Contains(out.Detail, "QQQQQQQQ") {
		t.Errorf("detail carries the runner's key: %q", out.Detail)
	}
	if !strings.Contains(stderr.String(), "permission denied") {
		t.Errorf("runner stderr was not passed on: %q", stderr)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	for kind, name := range map[contract.Kind]string{
		contract.KindResult:        ResultFile,
		contract.KindEvidenceIndex: filepath.Join("evidence", "evidence.json"),
	} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("no %s written: %v", name, err)
		}
		if err := v.Validate(kind, raw); err != nil {
			t.Errorf("%s is invalid: %v", name, err)
		}
	}
}

// A runner that crashes once its run has begun, by a panic or a signal
// fcx did not send, gets no synthesised result: its progress is saved, and
// the next launch resumes it rather than paying for finished work again.
func TestACrashMidRunWritesNothingSoTheNextRunResumes(t *testing.T) {
	for _, mode := range []string{"crash-mid-run", "killed-mid-run"} {
		t.Run(mode, func(t *testing.T) {
			req, dir := setup(t, mode, "anthropic")
			out, stderr, err := run(t, req)
			if !errors.Is(err, ErrCrashed) || out != nil {
				t.Fatalf("outcome %+v, err = %v, want ErrCrashed", out, err)
			}
			if strings.Contains(err.Error(), "QQQQQQQQ") {
				t.Errorf("the error carries the runner's key: %v", err)
			}
			if !strings.Contains(stderr.String(), "sk-ant-api03-") {
				t.Errorf("runner stderr was not passed on to its log: %q", stderr)
			}
			for _, name := range []string{ResultFile, filepath.FromSlash(EvidenceFile)} {
				if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Errorf("%s was written for a crashed run: %v", name, err)
				}
			}
		})
	}
}

// A runner that reports its own failure exits 3. That covers the recovery
// limit, so a run that keeps crashing ends not_runnable instead of asking
// to be resumed for ever.
func TestARunnerThatReportsItsFailureIsSandboxUnavailable(t *testing.T) {
	req, _ := setup(t, "fail-mid-run", "anthropic")
	out, _, err := run(t, req)
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if r := out.Result; !out.Synthesised || r.Reason != "sandbox_unavailable" ||
		!strings.Contains(out.Detail, "crashed too often") {
		t.Errorf("result %s (%s), synthesised %v, detail %q", r.Verdict, r.Reason, out.Synthesised, out.Detail)
	}
}

// An interrupted run gets no synthesised result. One would stand in for
// the run and stop the next fcx verify resuming it.
func TestAnInterruptedRunIsNotSynthesised(t *testing.T) {
	req, dir := setup(t, "wait-then-clean-up", "anthropic")
	out, err := Launch(cancelOnceStarted(t, dir), req, Options{Runner: fakeRunner(t), Environ: environ()})
	if !errors.Is(err, ErrInterrupted) || out != nil {
		t.Fatalf("outcome %+v, err = %v, want ErrInterrupted", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Errorf("the runner was stopped without the chance to clean up: %v", err)
	}
	for _, name := range []string{ResultFile, filepath.FromSlash(EvidenceFile)} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s was written for an interrupted run: %v", name, err)
		}
	}
}

func TestACancelledLaunchIsInterruptedNotUnavailable(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	out, err := Launch(ctx, req, Options{Runner: fakeRunner(t), Environ: environ()})
	if !errors.Is(err, ErrInterrupted) || out != nil {
		t.Fatalf("outcome %+v, err = %v, want ErrInterrupted", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ResultFile)); !os.IsNotExist(err) {
		t.Errorf("%s was written for an interrupted run: %v", ResultFile, err)
	}
}

func TestExitZeroWithoutAResultIsAnError(t *testing.T) {
	req, _ := setup(t, "no-result", "anthropic")
	if _, _, err := run(t, req); err == nil || !strings.Contains(err.Error(), ResultFile) {
		t.Fatalf("err = %v, want one naming %s", err, ResultFile)
	}
}

func TestAResultFromAnotherMajorIsRefused(t *testing.T) {
	req, _ := setup(t, "major-2", "anthropic")
	_, _, err := run(t, req)
	if err == nil || !strings.Contains(err.Error(), "2.0") {
		t.Fatalf("err = %v, want one naming 2.0", err)
	}
}

func TestAMissingRunnerIsSandboxUnavailable(t *testing.T) {
	req, _ := setup(t, "ok", "anthropic")
	out, err := Launch(t.Context(), req, Options{Runner: filepath.Join(t.TempDir(), "nope"), Environ: environ()})
	if err != nil {
		t.Fatal(err)
	}
	if out.Result.Reason != "sandbox_unavailable" || !strings.Contains(out.Detail, "nope") {
		t.Errorf("outcome = %+v", out)
	}
}

func TestAnInvalidRequestIsNotWritten(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	req.RunKey = "not a key"
	if _, _, err := run(t, req); err == nil {
		t.Fatal("launched with an invalid request")
	}
	if _, err := os.Stat(filepath.Join(dir, RequestFile)); err == nil {
		t.Error("an invalid request was written")
	}
}

func TestAToolSeesNoModelCredentialAndGetsItsArgs(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	var stdout, stderr strings.Builder
	err := Tool(t.Context(), req, ToolOptions{
		Runner: fakeRunner(t), Environ: environ(), Args: []string{"map", "init", "--max-pages", "3"},
		Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("Tool: %v\n%s", err, stderr.String())
	}
	got := seen(t, dir)
	want := []string{"DOCKER_HOST", "FC_REGISTRY_CA", "FC_REGISTRY_MIRRORS", "FC_REQUIRE_GVISOR", "HOME", "PATH"}
	if !slices.Equal(got, want) {
		t.Errorf("the tool saw %v, want %v", got, want)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "args.json"))
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	if want := []string{"map", "init", "--max-pages", "3", "--request", filepath.Join(dir, RequestFile)}; !slices.Equal(args, want) {
		t.Errorf("args %q, want %q", args, want)
	}
	if stdout.String() != "tool ok\n" {
		t.Errorf("stdout %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(dir, RequestFile)); err != nil {
		t.Errorf("the request was not written: %v", err)
	}
}

func TestAToolThatFailsSaysWhy(t *testing.T) {
	req, _ := setup(t, "crash", "anthropic")
	var stderr strings.Builder
	err := Tool(t.Context(), req, ToolOptions{Runner: fakeRunner(t), Environ: environ(), Args: []string{"doctor"}, Stderr: &stderr})
	if err == nil || !strings.Contains(err.Error(), "sandbox unavailable: no Docker") {
		t.Errorf("Tool error %v, want the runner's last words", err)
	}
	if !strings.Contains(stderr.String(), "no Docker") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestAToolWithAnInvalidRequestDoesNotStart(t *testing.T) {
	req, dir := setup(t, "ok", "anthropic")
	req.RunKey = "not a key"
	if err := Tool(t.Context(), req, ToolOptions{Runner: fakeRunner(t), Environ: environ(), Args: []string{"doctor"}}); err == nil {
		t.Fatal("an invalid request was launched")
	}
	if _, err := os.Stat(filepath.Join(dir, "env.json")); !os.IsNotExist(err) {
		t.Errorf("the runner started: %v", err)
	}
}

// A tool's last words reach fcx's error and the terminal, so a key the
// sandbox printed is redacted first.
func TestAToolsLastWordsAreRedacted(t *testing.T) {
	got := lastWords("booting\nfc-runner: build failed: token AKIAIOSFODNN7EXAMPLE refused\n\n")
	if strings.Contains(got, "AKIAIOSFODNN7EXAMPLE") || !strings.Contains(got, "build failed") {
		t.Errorf("last words %q", got)
	}
}

func criteriaRun(t *testing.T, mode string) (*CriteriaOutcome, string, string, error) {
	t.Helper()
	req, dir := setup(t, mode, "anthropic")
	var stderr strings.Builder
	var events int
	out, err := Criteria(t.Context(), req, Options{
		Runner: fakeRunner(t), Environ: environ(), Stderr: &stderr,
		OnEvent: func(contract.Event) { events++ },
	})
	if err == nil && events == 0 {
		t.Error("no event reached OnEvent")
	}
	return out, dir, stderr.String(), err
}

func TestCriteriaCollectsTheIntentStage(t *testing.T) {
	out, dir, _, err := criteriaRun(t, "criteria-ok")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Criteria) != 5 || out.Criteria[0].ID != "ac-1" || out.Skipped {
		t.Errorf("outcome %+v, want the sample's five criteria", out)
	}
	if len(out.Warnings) != 1 || out.Warnings[0].Code != "infra_not_verified" {
		t.Errorf("warnings %+v", out.Warnings)
	}
	if sub, _ := os.ReadFile(filepath.Join(dir, "sub")); string(sub) != "criteria" {
		t.Errorf("the runner was started with %q, want criteria", sub)
	}
	// The same allowlist as a run: the forge token never reaches it.
	if env := seen(t, dir); slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, "GITHUB_TOKEN=") }) {
		t.Error("the criteria runner saw GITHUB_TOKEN")
	}
	if _, err := os.Stat(filepath.Join(dir, ResultFile)); err == nil {
		t.Error("criteria left a result")
	}
}

func TestCriteriaForASkippedChange(t *testing.T) {
	out, _, _, err := criteriaRun(t, "criteria-skip")
	if err != nil {
		t.Fatal(err)
	}
	if !out.Skipped || out.Reason != "docs_only" || len(out.Criteria) != 0 {
		t.Errorf("outcome %+v, want skipped for docs_only", out)
	}
}

func TestCriteriaFailuresAreErrors(t *testing.T) {
	for mode, want := range map[string]string{
		"criteria-fail":         "529 overloaded",
		"criteria-unfinished":   "without finishing the intent stage",
		"criteria-failed-stage": "the intent stage failed: propose: schema mismatch",
		"bad-line":              "not a valid event",
	} {
		t.Run(mode, func(t *testing.T) {
			_, _, stderr, err := criteriaRun(t, mode)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("err = %v, want one naming %q", err, want)
			}
			if strings.Contains(err.Error(), "QQQQQQQQ") {
				t.Errorf("the error carries the runner's key: %v", err)
			}
			if mode == "criteria-fail" && !strings.Contains(stderr, "529") {
				t.Errorf("runner stderr was not passed on: %q", stderr)
			}
		})
	}
}

// TestEveryRunnerFindsAnInstalledPlaywrightDriver checks the driver's paths
// reach the runner. Without them the runner in the release image would
// download the driver from npm and nodejs.org at run time.
func TestEveryRunnerFindsAnInstalledPlaywrightDriver(t *testing.T) {
	in := []string{"PLAYWRIGHT_DRIVER_PATH=/opt/playwright-driver", "PLAYWRIGHT_NODEJS_PATH=/opt/node"}
	for _, p := range Providers() {
		t.Run(p, func(t *testing.T) {
			env, err := Environ(p, in)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(env, in) {
				t.Errorf("runner gets %v, want %v", env, in)
			}
		})
	}
}

func TestCriteriaWithNoRunnerIsAnError(t *testing.T) {
	req, _ := setup(t, "criteria-ok", "anthropic")
	_, err := Criteria(t.Context(), req, Options{Runner: filepath.Join(t.TempDir(), "nope"), Environ: environ()})
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v, want one naming the missing runner", err)
	}
	if !errors.Is(err, ErrRunnerUnavailable) {
		t.Errorf("err = %v, want ErrRunnerUnavailable", err)
	}
}
