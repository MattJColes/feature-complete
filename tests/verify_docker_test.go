package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/cli"
	"github.com/MattJColes/feature-complete/internal/host/launch"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
	"github.com/MattJColes/feature-complete/tests/testimage"
)

// The seeded change's description. Its second sentence is the filter the
// change forgets to apply.
const (
	exportTitle = "Export invoices as CSV"
	exportBody  = "Members can export their invoices as CSV from GET /api/invoices/export. " +
		"Pass from and to, as YYYY-MM-DD, to export only the invoices dated in that range."
)

const exportFilterCriterion = `{"given": "invoices dated in January and March", "when": "a member exports with from=2026-03-01 and to=2026-03-31",
			 "expected": {"kind":"exchange","method":"GET","path":"/api/invoices/export?from=2026-03-01&to=2026-03-31","absent":"2026-01-10"},
			 "then": "the CSV lists only the March invoice", "surface": "api", "risk": "high",
			 "source": "stated", "quote": "to export only the invoices dated in that range", "route": "/api/invoices/export", "role": "member"}`

// exportModel is a scripted Anthropic Messages API for a whole run of the
// export change: triage, criteria, one tool loop per criterion, the test
// audit and any visual judgement.
type exportModel struct {
	criteria    string
	turns       []loopTurn
	byCriterion map[string][]loopTurn
	afterFirst  chan struct{}

	t     *testing.T
	mu    sync.Mutex
	calls []string
}

var evidenceID = regexp.MustCompile(`ev-[0-9]{4,}`)

// loopTurn is one scripted exercise turn: a tool and its input. "{{ev}}"
// becomes the last observation ID (even across consecutive checks) and "{{all}}" every ID
// recorded in the attempt.
type loopTurn struct{ tool, input string }

func exerciseScript(criterion string) []loopTurn {
	post := func(customer, date string) loopTurn {
		return loopTurn{"http", fmt.Sprintf(`{"method": "POST", "url": "/invoices",
			"headers": {"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"},
			"body": "customer=%s&amount_cents=500&date=%s"}`, customer, date)}
	}
	switch criterion {
	case "ac-1":
		return []loopTurn{
			post("Acme", "2026-01-10"),
			{"http", `{"url": "/api/invoices/export"}`},
			{"check", `{"evidence_id": "{{ev}}", "status": 200}`},
			{"check", `{"evidence_id": "{{ev}}", "contains": "Acme,500,2026-01-10"}`},
			{"propose", `{"status": "verified", "evidence_ids": {{all}}, "reasoning": "The export answered CSV with the new invoice."}`},
		}
	case "ac-2":
		return []loopTurn{
			{"http", `{"url": "/api/invoices"}`},
			{"check", `{"evidence_id": "{{ev}}", "status": 200, "absent": "Acme"}`},
			post("Acme", "2026-01-10"),
			post("Birch", "2026-03-15"),
			{"http", `{"url": "/api/invoices/export?from=2026-03-01&to=2026-03-31"}`},
			{"check", `{"evidence_id": "{{ev}}", "status": 200, "contains": "Birch"}`},
			{"check", `{"evidence_id": "{{ev}}", "absent": "2026-01-10"}`},
			{"propose", `{"status": "failed", "evidence_ids": {{all}}, "reasoning": "The March export still lists the January invoice."}`},
		}
	}
	return nil
}

type anthropicRequest struct {
	Model      string `json:"model"`
	ToolChoice struct {
		Name string `json:"name"`
	} `json:"tool_choice"`
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

func (m *exportModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req anthropicRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	name, input := req.ToolChoice.Name, ""
	switch name {
	case "classify_change":
		input = `{"class": "runtime", "reason": "Adds an export endpoint."}`
	case "propose_criteria":
		if m.criteria != "" {
			input = m.criteria
			break
		}
		input = `{"criteria": [
			{"given": "a member with an invoice", "when": "they call GET /api/invoices/export",
			 "expected": {"kind":"exchange","method":"GET","path":"/api/invoices/export","contains":"Acme,500,2026-01-10"},
			 "then": "the reply is CSV with a row for the invoice", "surface": "api", "risk": "medium",
			 "source": "stated", "quote": "Members can export their invoices as CSV", "route": "/api/invoices/export", "role": "member"},
			` + exportFilterCriterion + `]}`
	case "synthesised_answer":
		input = `{"status":201,"content_type":"application/json","body":"{\"receipt\":\"paid-500\"}"}`
	case "audit_tests":
		input = `{"tests": []}`
	case "judge_visual_change":
		input = `{"explained": true, "criteria": ["ac-1"], "reasoning": "The export is new."}`
	case "":
		name, input = m.exercise(r.Context(), req)
		if r.Context().Err() != nil {
			return
		}
	}
	m.mu.Lock()
	m.calls = append(m.calls, req.Model+"/"+name)
	m.mu.Unlock()
	if input == "" {
		m.t.Errorf("unscripted model call for %q", req.ToolChoice.Name)
		http.Error(w, "not scripted", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{
		"id": "msg_scripted", "type": "message", "role": "assistant", "model": req.Model,
		"content": []map[string]any{{
			"type": "tool_use", "id": fmt.Sprintf("toolu_%d", len(req.Messages)), "name": name,
			"input": json.RawMessage(input),
		}},
		"stop_reason": "tool_use", "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 1200, "output_tokens": 60},
	}); err != nil {
		m.t.Logf("scripted model response write failed: %T", err)
	}
}

// exercise answers a turn of a criterion's tool loop. The criterion comes
// from the opening message and the turn from the conversation's length, so
// a retried attempt follows the same script.
func (m *exportModel) exercise(ctx context.Context, req anthropicRequest) (string, string) {
	if len(req.Messages) == 0 {
		return "", ""
	}
	opening := regexp.MustCompile(`Criterion (ac-[0-9]+)`).FindStringSubmatch(string(req.Messages[0].Content))
	if opening == nil {
		return "", ""
	}
	script := m.turns
	if m.byCriterion != nil {
		script = m.byCriterion[opening[1]]
	}
	if m.byCriterion == nil && script == nil {
		script = exerciseScript(opening[1])
	}
	turn := len(req.Messages) / 2 // user, then assistant and user per turn
	if turn >= len(script) {
		return "", ""
	}
	// Rendezvous after ac-1 writes and before ac-2 reads. A shared
	// sandbox would expose the first criterion's state to the second.
	if m.afterFirst != nil {
		switch {
		case opening[1] == "ac-1" && turn == 1:
			select {
			case m.afterFirst <- struct{}{}:
			case <-ctx.Done():
				return "", ""
			}
		case opening[1] == "ac-2" && turn == 0:
			select {
			case <-m.afterFirst:
			case <-ctx.Done():
				return "", ""
			}
		}
	}
	var all []string
	var observation string
	for i, msg := range req.Messages[1:] {
		if msg.Role == "user" {
			ids := evidenceID.FindAllString(string(msg.Content), -1)
			all = append(all, ids...)
			if script[i/2].tool != "check" {
				observation = ""
				if len(ids) > 0 {
					observation = ids[len(ids)-1]
				}
			}
		}
	}
	step := script[turn]
	input := strings.ReplaceAll(step.input, "{{ev}}", observation)
	ids, _ := json.Marshal(all)
	input = strings.ReplaceAll(input, "{{all}}", string(ids))
	return step.tool, input
}

// copyTree copies a fixture app.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o750)
		}
		b, err := os.ReadFile(p) //nolint:gosec // a test fixture in this module
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o600) //nolint:gosec // copying this module's fixture into a temp dir
	})
	if err != nil {
		t.Fatal(err)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=dev@example.test",
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=dev@example.test")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// exportRun is one fc verify of the seeded export change.
type exportRun struct {
	model          *exportModel
	stdout, stderr bytes.Buffer
	dir            string
}

// verifyExport runs fcx verify in process on a repo holding the invoices app
// and the seeded export change, plus extra files committed with the change,
// with the real fc-runner against a scripted model. It fails the test unless
// fcx exits 1.
func verifyExport(t *testing.T, extra map[string]string) *exportRun {
	t.Helper()
	return verifyInvoices(t, exportOptions{extra: extra})
}

func verifyInvoices(t *testing.T, o exportOptions) *exportRun {
	t.Helper()
	return verifyFixture(t, o, fixtureChange{
		app: "invoices", change: "export", message: exportTitle + "\n\n" + exportBody,
		model: &exportModel{t: t}, exit: 1,
	})
}

// exportOptions vary the export run.
type exportOptions struct {
	disableSynthesis bool
	parallel         bool
	// extra are files committed with the change.
	extra map[string]string
}

type fixtureChange struct {
	app, change, message string
	model                *exportModel
	exit                 int
}

func TestContainerModelReleasesLoopbackListener(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	original := srv.Listener
	defer srv.Close()
	startContainerModel(t, srv)
	if err := original.Close(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("original listener was not closed: %v", err)
	}
}

func startContainerModel(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	if err := srv.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	// Every interface, since the runner's container must reach the scripted model.
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	srv.Listener = ln
	srv.Start()
	return fmt.Sprintf("http://host.docker.internal:%d", ln.Addr().(*net.TCPAddr).Port)
}

func verifyFixture(t *testing.T, o exportOptions, fixture fixtureChange) *exportRun {
	t.Helper()
	sandboxtest.RequireDocker(t)
	mode, err := launch.ModeFor(runtime.GOOS, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	r := &exportRun{model: fixture.model}
	if o.parallel {
		r.model.afterFirst = make(chan struct{})
	}
	srv := httptest.NewUnstartedServer(r.model)
	t.Cleanup(srv.Close)
	modelURL := ""
	if mode.Container() {
		if runtime.GOOS == "darwin" {
			t.Setenv("FC_RUNNER_IMAGE", testimage.Build(t, repoRootDir(t)))
		}

		modelURL = startContainerModel(t, srv)
	} else {
		runner := sandboxtest.HelperBinary(t)
		t.Setenv("PATH", filepath.Dir(runner)+string(os.PathListSeparator)+os.Getenv("PATH"))
		srv.Start()
		modelURL = srv.URL
	}
	apps := filepath.Dir(sandboxtest.InvoicesDir(t))
	app := filepath.Join(apps, fixture.app)
	change := filepath.Join(apps, fixture.app+"-changes", fixture.change)
	repo := t.TempDir()
	copyTree(t, app, repo)
	manifest, err := os.ReadFile(filepath.Join(app, ".feature-complete.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if o.parallel {
		manifest = append(manifest, "parallelism: 2\n"...)
	}
	if o.disableSynthesis {
		manifest = append(manifest, "dependencies: {synthesise: false}\n"...)
	}
	manifest = append(manifest, "model:\n  provider: anthropic\n  model: claude-sonnet-5-5\n  triage_model: claude-haiku-5-5\n"...)
	if err := os.WriteFile(filepath.Join(repo, ".feature-complete.yml"), manifest, 0o600); err != nil { //nolint:gosec // a temp folder this test made
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "The "+fixture.app+" app")
	gitRun(t, repo, "checkout", "-q", "-b", fixture.change)
	gitRun(t, repo, "apply", filepath.Join(change, "change.diff"))
	for name, body := range o.extra {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", fixture.message)

	t.Chdir(repo)
	for _, k := range []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(k, "")
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-scripted")
	t.Setenv("ANTHROPIC_BASE_URL", modelURL)
	t.Setenv("FC_REGISTRY_MIRRORS", os.Getenv("FC_TEST_REGISTRY_MIRROR"))
	t.Setenv("FC_REGISTRY_CA", os.Getenv("FC_TEST_REGISTRY_CA"))
	t.Setenv("CI", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	code := cli.Execute(t.Context(), []string{"verify", "--format", "json"}, &r.stdout, &r.stderr)
	runs, _ := filepath.Glob(filepath.Join(repo, ".fc", "runs", "*"))
	if len(runs) != 1 {
		t.Fatalf("exit %d, run folders %v\nstderr:\n%s", code, runs, r.stderr.String())
	}
	r.dir = runs[0]
	if code != fixture.exit {
		r.model.mu.Lock()
		t.Logf("scripted model calls: %d", len(r.model.calls))
		r.model.mu.Unlock()
		log, _ := os.ReadFile(filepath.Join(r.dir, "runner.log"))
		t.Fatalf("exit %d, want %d\nstderr:\n%s\nrunner.log:\n%s", code, fixture.exit, r.stderr.String(), log)
	}
	return r
}

// result is the run result fcx printed.
func (r *exportRun) result(t *testing.T) contract.Result {
	t.Helper()
	var res contract.Result
	if err := json.Unmarshal(r.stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout is not the result: %v\n%s", err, r.stdout.String())
	}
	return res
}

// TestVerifyACSVExportThatIgnoresItsFilter is task 20's acceptance test:
// fcx verify, run in process on a repo holding the invoices app and the
// seeded export change, starts the real fc-runner against a scripted model.
// The change exports CSV but ignores the date filter its description
// promises, so the run fails on that criterion, exits 1 and links evidence
// that exists.
func TestVerifyACSVExportThatIgnoresItsFilter(t *testing.T) {
	t.Run("serial", func(t *testing.T) { checkInvoiceIsolation(t, false) })
	t.Run("parallel", func(t *testing.T) { checkInvoiceIsolation(t, true) })
}

func checkInvoiceIsolation(t *testing.T, parallel bool) {
	t.Helper()
	r := verifyInvoices(t, exportOptions{disableSynthesis: true, parallel: parallel})
	checkInvoiceResult(t, r, parallel)
}

func checkInvoiceResult(t *testing.T, r *exportRun, parallel bool) (contract.CriterionResult, contract.EvidenceIndex) {
	t.Helper()
	dir, model, stderr := r.dir, r.model, &r.stderr
	res := r.result(t)
	if res.Verdict != contract.VerdictFailed || res.Gate.ExitCode != 1 {
		t.Errorf("verdict %s, exit code %d, want failed and 1", res.Verdict, res.Gate.ExitCode)
	}
	var idx contract.EvidenceIndex
	readJSON(t, filepath.Join(dir, "evidence", "evidence.json"), &idx)
	checkPairIsolation(t, res, idx, parallel)
	first, filter := res.Criteria[0], res.Criteria[1]
	if first.Status != contract.StatusVerified {
		t.Errorf("ac-1 is %s by %s (%s), want verified", first.Status, first.Rule, first.ReasonCode)
	}
	if filter.Status != contract.StatusFailed || filter.Rule != "C2" {
		t.Errorf("ac-2 is %s by %s (%s), want failed by C2", filter.Status, filter.Rule, filter.ReasonCode)
	}

	// The new test passes on the head. The revert check builds the tree
	// without the change and runs the test there, where it cannot compile,
	// so the check is skipped for that reason, not an earlier one.
	switch tests := res.Tests; {
	case tests == nil || tests.RevertCheck == nil:
		t.Errorf("tests %+v, want a test audit with a revert check", tests)
	case tests.Outcome != "passed" || !strings.HasPrefix(tests.RevertCheck.SkippedReason, "the tree without the change does not build"):
		t.Errorf("tests %+v, revert check %+v, want a passing suite and a revert check that ran the test", tests, tests.RevertCheck)
	}

	var checks []string
	for _, it := range idx.Items {
		if it.CriterionID == "ac-2" && it.Kind == contract.EvidenceCheck {
			checks = append(checks, it.Outcome)
		}
	}
	if !slices.Equal(checks, []string{"pass", "pass", "fail"}) {
		t.Errorf("ac-2 checks %v, want no invoice from ac-1, the March invoice and a failed January exclusion", checks)
	}

	html, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`(?:href|src)="([^"#:]+)"`).FindAllSubmatch(html, -1)
	var evidenceLinks int
	for _, l := range links {
		rel, err := url.PathUnescape(string(l[1]))
		if err != nil {
			t.Errorf("link %q: %v", l[1], err)
			continue
		}
		if strings.HasPrefix(rel, "evidence/") {
			evidenceLinks++
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil { //nolint:gosec // checking the report's own links
			t.Errorf("report.html links %q, which does not exist: %v", rel, err)
		}
	}
	if evidenceLinks == 0 {
		t.Error("report.html links no evidence")
	}
	for _, name := range []string{"run-request.json", "run-result.json", "report.md", "runner.log"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("the run folder has no %s: %v", name, err)
		}
	}
	for _, gone := range []string{"head", "base"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("the %s checkout is still in the run folder: %v", gone, err)
		}
	}
	if !strings.Contains(stderr.String(), "fcx: failed") {
		t.Errorf("stderr does not end with the verdict:\n%s", stderr.String())
	}
	t.Logf("stderr:\n%s", stderr.String())
	model.mu.Lock()
	t.Logf("model calls: %v", model.calls)
	model.mu.Unlock()
	return first, idx
}

func checkPairIsolation(t *testing.T, res contract.Result, idx contract.EvidenceIndex, parallel bool) {
	t.Helper()
	if len(res.Criteria) != 2 || res.Criteria[0].Criterion.ID != "ac-1" || res.Criteria[1].Criterion.ID != "ac-2" {
		t.Fatalf("expected ac-1 then ac-2, got %+v", res.Criteria)
	}
	first, second := res.Criteria[0], res.Criteria[1]
	if len(first.AttemptWindows) != 1 || len(second.AttemptWindows) != 1 {
		t.Fatalf("missing standing attempts: %v %v", first.AttemptWindows, second.AttemptWindows)
	}
	a, b := first.AttemptWindows[0], second.AttemptWindows[0]
	for _, w := range []contract.AttemptWindow{a, b} {
		if w.StartedAt.IsZero() || !w.StartedAt.Before(w.FinishedAt) {
			t.Fatalf("empty or reversed attempt window: %+v", w)
		}
	}
	if !parallel && b.StartedAt.Before(a.FinishedAt) {
		t.Fatalf("serial attempts ran out of order: %v %v", a, b)
	}
	if overlap := a.StartedAt.Before(b.FinishedAt) && b.StartedAt.Before(a.FinishedAt); overlap != parallel {
		t.Errorf("attempt overlap = %t, want %t: %v %v", overlap, parallel, a, b)
	}

	owners := make(map[string]string)
	for _, it := range idx.Items {
		owners[it.ID] = it.CriterionID
	}
	for _, c := range res.Criteria {
		if len(c.EvidenceIDs) == 0 {
			t.Errorf("no evidence for %s", c.Criterion.ID)
		}
		for _, id := range c.EvidenceIDs {
			if owners[id] != c.Criterion.ID {
				t.Errorf("%s cited %s owned by %q", c.Criterion.ID, id, owners[id])
			}
		}
	}
}

// brokenTest is a test the change adds that fails on the head build.
const brokenTest = `package main

import "testing"

func TestExportRoundsPence(t *testing.T) {
	t.Fatal("seeded failure: the change ships a failing test")
}
`

// TestVerifyAChangeWhoseTestsFailStillGetsAVerdict checks a failing suite
// is a finding, not a broken run: the suite-failed finding points at the
// failing test, so the result is valid and fcx exits by the gate.
func TestVerifyAChangeWhoseTestsFailStillGetsAVerdict(t *testing.T) {
	r := verifyExport(t, map[string]string{"broken_test.go": brokenTest})
	res := r.result(t)
	if res.Verdict != contract.VerdictFailed || res.Gate.ExitCode != 1 {
		t.Errorf("verdict %s, exit code %d, want failed and 1", res.Verdict, res.Gate.ExitCode)
	}
	if res.Tests == nil || res.Tests.Outcome != "failed" {
		t.Fatalf("tests %+v, want a failed suite", res.Tests)
	}
	var suite *contract.Finding
	for i, f := range res.Findings {
		if f.Rule == "suite-failed" {
			suite = &res.Findings[i]
		}
	}
	switch {
	case suite == nil:
		t.Fatalf("findings %+v, want a suite-failed finding", res.Findings)
	case suite.Path != "broken_test.go" || suite.Line != 5:
		t.Errorf("the suite finding points at %s:%d, want broken_test.go:5", suite.Path, suite.Line)
	case !strings.Contains(suite.Body, "TestExportRoundsPence"):
		t.Errorf("the suite finding does not name the failing test: %q", suite.Body)
	}
}

func TestCancelledParallelModelRequestStopsWaiting(t *testing.T) {
	m := exportModel{t: t, afterFirst: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var req anthropicRequest
	if err := json.Unmarshal([]byte(`{"messages":[{"role":"user","content":"Criterion ac-2"}]}`), &req); err != nil {
		t.Fatal(err)
	}
	if tool, _ := m.exercise(ctx, req); tool != "" {
		t.Fatalf("cancelled request ran %s", tool)
	}
}
