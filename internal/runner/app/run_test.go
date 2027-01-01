package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/live"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
)

// request writes the example request into a fresh run directory, after
// edit, and returns its path.
func request(t *testing.T, edit func(r map[string]any)) (path, dir string) {
	t.Helper()
	raw, err := os.ReadFile("../../../examples/contract/run-request.json")
	if err != nil {
		t.Fatal(err)
	}
	var r map[string]any
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	r["workspace"].(map[string]any)["dir"] = dir
	if edit != nil {
		edit(r)
	}
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "run-request.json")
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.diff"), []byte("diff --git a/README.md b/README.md\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, dir
}

func TestRunRefusesABadRequest(t *testing.T) {
	cases := map[string]struct {
		edit func(r map[string]any)
		want string
	}{
		"another major":  {func(r map[string]any) { r["contract_version"] = "4.5" }, "majors differ"},
		"not the schema": {func(r map[string]any) { delete(r, "run_key") }, "not valid"},
		"empty rerun":    {func(r map[string]any) { r["rerun"] = []int{} }, "prior evidence"},
		"unbound rerun":  {func(r map[string]any) { r["rerun"] = []int{2} }, "prior evidence"},
		"a folder outside the run directory": {func(r map[string]any) {
			r["workspace"].(map[string]any)["evidence_dir"] = "../elsewhere"
		}, "leaves the run directory"},
		"a relative run directory": {func(r map[string]any) { r["workspace"].(map[string]any)["dir"] = "run" }, "/workspace/dir"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path, dir := request(t, tc.edit)
			var stdout, stderr bytes.Buffer
			code := Execute(t.Context(), []string{"run", "--request", path}, &stdout, &stderr)
			if code == 0 || !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("exit %d, stderr %q: want a non-zero exit naming %q", code, stderr.String(), tc.want)
			}
			if _, err := os.Stat(filepath.Join(dir, run.ResultFile)); err == nil {
				t.Error("a refused request wrote a result")
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout %q, want nothing", stdout.String())
			}
		})
	}
}

func TestRunRefusesAMissingRequestFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Execute(t.Context(), []string{"run", "--request", filepath.Join(t.TempDir(), "none.json")}, &stdout, &stderr); code == 0 {
		t.Errorf("exit 0, stderr %q", stderr.String())
	}
}

// checkOutput validates the event stream and both written files, and
// returns the result.
func checkOutput(t *testing.T, stream []byte, dir string) (contract.Result, []contract.Event) {
	t.Helper()
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	var events []contract.Event
	sc := bufio.NewScanner(bytes.NewReader(stream))
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		if err := v.Validate(contract.KindEvent, sc.Bytes()); err != nil {
			t.Fatalf("stdout line %d is not an event: %v\n%s", len(events)+1, err, sc.Bytes())
		}
		var e contract.Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	if len(events) < 2 || events[0].Type != contract.EventRunStarted || events[len(events)-1].Type != contract.EventRunFinished {
		t.Fatalf("events %v: want run_started first and run_finished last", events)
	}
	raw, err := os.ReadFile(filepath.Join(dir, run.ResultFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindResult, raw); err != nil {
		t.Fatalf("run-result.json: %v", err)
	}
	idx, err := os.ReadFile(filepath.Join(dir, "evidence", "evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindEvidenceIndex, idx); err != nil {
		t.Fatalf("evidence.json: %v", err)
	}
	var res contract.Result
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	return res, events
}

// The notes archive demo stopped on truncated proposal JSON. Script just
// the provider boundary and exercise intent, retry, usage and result writing.
func TestNotesArchiveTruncatedProposal(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("../../../testdata/apps/notes-changes/archive", name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	desc := strings.TrimSpace(string(read("description.md")))
	title, body, _ := strings.Cut(desc, "\n")
	path, dir := request(t, func(r map[string]any) {
		delete(r, "feature_map_path")
		change := r["change"].(map[string]any)
		change["title"], change["body"] = title, strings.TrimSpace(body)
		change["commits"].([]any)[0].(map[string]any)["message"] = desc
		change["files"] = []contract.ChangedFile{{Path: "notes/app.py", Status: "modified"}}
	})
	if err := os.WriteFile(filepath.Join(dir, "change.diff"), read("change.diff"), 0600); err != nil {
		t.Fatal(err)
	}
	m := &replies{by: map[string]string{
		"classify_change":  `{"class":"runtime","reason":"Adds archive actions."}`,
		"propose_criteria": `{"criteria":[{"given":"private fixture fragment`,
	}}
	var stdout, stderr bytes.Buffer
	if err := runRequest(t.Context(), path, &stdout, &stderr, scriptedDeps(m)); err != nil {
		t.Fatal(err)
	}
	res, _ := checkOutput(t, stdout.Bytes(), dir)
	if res.Verdict != contract.VerdictNotRunnable || res.Reason != "no_criteria_attempted" || !slices.ContainsFunc(res.Warnings, func(w contract.Warning) bool { return w.Code == "intent_schema_failed" }) {
		t.Fatalf("unexpected verdict %s (%s), warnings %v", res.Verdict, res.Reason, res.Warnings)
	}
	if len(m.calls) != 3 || !strings.HasSuffix(m.calls[0], "/classify_change") || !strings.HasSuffix(m.calls[1], "/propose_criteria") || m.calls[2] != m.calls[1] {
		t.Fatalf("unexpected intent sequence: %v", m.calls)
	}
	if u := res.Usage; u == nil || u.ModelCalls == nil || *u.ModelCalls != 3 || u.InputTokens == nil || *u.InputTokens != 30 || u.OutputTokens == nil || *u.OutputTokens != 15 {
		t.Fatalf("calls %v usage %+v", m.calls, u)
	}
	if strings.Contains(stdout.String()+stderr.String()+fmt.Sprint(res), "private fixture fragment") {
		t.Fatal("raw model reply escaped")
	}
}

func TestRunWithoutModelCredentialsStillWritesAResult(t *testing.T) {
	path, dir := request(t, nil)
	var stdout, stderr bytes.Buffer
	deps := runDeps{
		getenv: func(string) string { return "" },
		newModel: func(context.Context, contract.ModelChoice, func(string) string) (model.Client, error) {
			return nil, errors.New("ANTHROPIC_API_KEY is not set")
		},
		stages: func(live.Options) run.Stages {
			t.Error("no stage runs without a model")
			return nil
		},
	}
	if err := runRequest(t.Context(), path, &stdout, &stderr, deps); err != nil {
		t.Fatalf("runRequest: %v", err)
	}
	res, _ := checkOutput(t, stdout.Bytes(), dir)
	if res.Verdict != contract.VerdictNotRunnable || res.Reason != "no_model_credentials" || res.VerdictRule != "V1" {
		t.Errorf("verdict %s (%s) by %s", res.Verdict, res.Reason, res.VerdictRule)
	}
	if !strings.Contains(stderr.String(), "ANTHROPIC_API_KEY") {
		t.Errorf("stderr %q does not say why", stderr.String())
	}
}

// noisy is a stage set whose intake prints to stdout, as a careless
// dependency might, then skips the change.
type noisy struct{}

func (noisy) Intent(context.Context, intent.Emitter) (intent.Outcome, error) {
	fmt.Println("a stray line on stdout") //nolint:forbidigo // the point of the test
	return intent.Outcome{Class: intent.DocsOnly, Skip: true, Reason: "docs_only"}, nil
}

func (noisy) Boot(context.Context) (run.Session, error) {
	return nil, errors.New("a skipped change never boots")
}

func TestAStrayPrintNeverReachesTheEventStream(t *testing.T) {
	path, dir := request(t, nil)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	real := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = real })
	deps := runDeps{
		getenv: func(string) string { return "" },
		newModel: func(context.Context, contract.ModelChoice, func(string) string) (model.Client, error) {
			return nil, nil
		},
		stages: func(live.Options) run.Stages { return noisy{} },
	}
	var stderr bytes.Buffer
	done := make(chan []byte)
	go func() {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		done <- buf.Bytes()
	}()
	runErr := runRequest(t.Context(), path, w, &stderr, deps)
	_ = w.Close()
	stream := <-done
	if runErr != nil {
		t.Fatalf("runRequest: %v", runErr)
	}
	if os.Stdout != w {
		t.Error("stdout was not restored")
	}
	res, _ := checkOutput(t, stream, dir)
	if res.Verdict != contract.VerdictNotApplicable || res.Reason != "docs_only" {
		t.Errorf("verdict %s (%s)", res.Verdict, res.Reason)
	}
}

func TestTheModelComesFromTheRequestThenTheManifest(t *testing.T) {
	manifest := contract.Manifest{Model: &contract.ModelConfig{Provider: "openrouter", Model: "m-manifest", TriageModel: "m-cheap", APIBase: "https://api.example"}}
	cases := map[string]struct {
		req  contract.Request
		want contract.ModelChoice
		ok   bool
	}{
		"the request's": {contract.Request{Model: &contract.ModelChoice{Provider: "anthropic", Model: "m-req"}, Manifest: manifest},
			contract.ModelChoice{Provider: "anthropic", Model: "m-req"}, true},
		"the manifest's": {contract.Request{Manifest: manifest},
			contract.ModelChoice{Provider: "openrouter", Model: "m-manifest", TriageModel: "m-cheap", APIBase: "https://api.example"}, true},
		"a request model without a provider": {contract.Request{Model: &contract.ModelChoice{Model: "m-req"}, Manifest: manifest},
			contract.ModelChoice{Provider: "openrouter", Model: "m-manifest", TriageModel: "m-cheap", APIBase: "https://api.example"}, true},
		"none": {contract.Request{}, contract.ModelChoice{}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := modelChoice(tc.req)
			if got != tc.want || ok != tc.ok {
				t.Errorf("modelChoice = %+v, %t; want %+v, %t", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestLiveOptionsNamesTheManifestModelOnTheRequest(t *testing.T) {
	manifest := contract.Manifest{Model: &contract.ModelConfig{Provider: "openrouter", Model: "m-manifest", TriageModel: "m-cheap", APIBase: "https://api.example"}}
	req := contract.Request{Manifest: manifest, Workspace: contract.Workspace{Dir: t.TempDir()}}
	deps := runDeps{
		getenv: func(string) string { return "" },
		newModel: func(context.Context, contract.ModelChoice, func(string) string) (model.Client, error) {
			return nil, nil
		},
	}
	var stderr bytes.Buffer
	o, reason := liveOptions(t.Context(), req, nil, &stderr, deps)
	if reason != "" {
		t.Fatalf("reason %q: %s", reason, stderr.String())
	}
	want := contract.ModelChoice{Provider: "openrouter", Model: "m-manifest", TriageModel: "m-cheap", APIBase: "https://api.example"}
	if o.Request.Model == nil || *o.Request.Model != want {
		t.Errorf("o.Request.Model = %+v, want %+v: the stages name the model on the request", o.Request.Model, want)
	}
}

func TestOperatorSettingsReachTheLiveStages(t *testing.T) {
	env := map[string]string{
		"FC_REGISTRY_MIRRORS": " mirror.one , ,mirror.two",
		"FC_REGISTRY_CA":      "/etc/fc/ca.crt",
		"FC_REQUIRE_GVISOR":   "1",
	}
	req := contract.Request{
		Model:     &contract.ModelChoice{Provider: "anthropic", Model: "m"},
		Workspace: contract.Workspace{Dir: "/run", StateDir: ".fc/state"},
	}
	var asked contract.ModelChoice
	deps := runDeps{
		getenv: func(k string) string { return env[k] },
		newModel: func(_ context.Context, c contract.ModelChoice, _ func(string) string) (model.Client, error) {
			asked = c
			return nil, nil
		},
	}
	var stderr bytes.Buffer
	o, reason := liveOptions(t.Context(), req, nil, &stderr, deps)
	if reason != "" {
		t.Fatalf("reason %q: %s", reason, stderr.String())
	}
	if !slices.Equal(o.RegistryMirrors, []string{"mirror.one", "mirror.two"}) {
		t.Errorf("mirrors %q", o.RegistryMirrors)
	}
	if o.RegistryCA != "/etc/fc/ca.crt" || !o.RequireGVisor {
		t.Errorf("CA %q, gVisor %t", o.RegistryCA, o.RequireGVisor)
	}
	if o.Scratch != "/run/.fc/state/scratch" || o.Helper == "" {
		t.Errorf("scratch %q, helper %q", o.Scratch, o.Helper)
	}
	if asked.Model != "m" {
		t.Errorf("the model client was built for %+v", asked)
	}
	env["FC_REQUIRE_GVISOR"] = "true"
	if o, _ := liveOptions(t.Context(), req, nil, &stderr, deps); o.RequireGVisor {
		t.Error(`FC_REQUIRE_GVISOR=true required gVisor; only "1" does`)
	}
}

func TestAnOversizedRequestIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run-request.json")
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), maxRequest+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRequest(path); err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("readRequest: %v, want it refused for size", err)
	}
}

func TestReadCorrectionBindsReplayState(t *testing.T) {
	path, _ := request(t, func(raw map[string]any) {
		hash := strings.Repeat("1", 64)
		raw["criteria"] = []any{map[string]any{"number": 1, "id": "ac-1", "given": "a cart", "when": "I pay", "then": "paid", "surface": "api", "risk": "medium", "source": "assumed", "edited_by_author": true, "expected": map[string]any{"kind": "unsupported"}}}
		raw["rerun"] = []int{1}
		raw["correction"] = map[string]any{"key": hash, "parent_digest": hash, "input_digest": hash, "comment_digest": hash, "comment_id": 1, "writer_id": 2, "repository_id": 3, "artifact_id": 4, "expires_at": "2099-01-01T00:00:00Z", "retained": []any{}, "items": []any{}}
	})
	req, err := readRequest(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(req.Workspace.StateDir, strings.Repeat("1", 64)) {
		t.Fatal("shared correction journal")
	}
}
