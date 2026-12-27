// Command fakerunner stands in for fc-runner in the CLI tests. For doctor
// and map init it behaves as the manifest's app.health says: one holding
// "broken" fails the health step, "crash" makes the tool fail. For run and
// criteria it reads the request and behaves as the change's title says:
// "fake: <verdict>" writes a result with that verdict, "fake: crash" exits
// without one, and "fake: interrupt once" waits to be stopped on its first
// run and verifies on the next. "fake: crash once" panics mid-run on its
// first run and resumes on the next, and "fake: crash too often" reports
// the recovery limit as fc-runner does. Started as `criteria`, it runs only a fake intent stage, and
// "fake: docs" skips the change. It records what it saw of the checkouts in
// seen.json, and counts its runs in runs, so a test can check what fcx
// prepared.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
)

// seen is what the fake found in the workspace.
type seen struct {
	HeadFiles []string          `json:"head_files"`
	BaseFiles []string          `json:"base_files"`
	Contents  map[string]string `json:"contents"`
	Diff      string            `json:"diff"`
	Env       []string          `json:"env"`
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "doctor" || os.Args[1] == "map" || os.Args[1] == "drive") {
		tool(os.Args[1:])
		return
	}
	if len(os.Args) != 4 || (os.Args[1] != "run" && os.Args[1] != "criteria") || os.Args[2] != "--request" {
		fmt.Fprintf(os.Stderr, "usage: fakerunner run|criteria --request <path>, got %q\n", os.Args[1:])
		os.Exit(64)
	}
	raw, err := os.ReadFile(os.Args[3])
	must(err)
	var req contract.Request
	must(json.Unmarshal(raw, &req))
	dir := req.Workspace.Dir
	count(filepath.Join(dir, "runs"))
	record(dir, req)

	mode := strings.TrimSpace(strings.TrimPrefix(req.Change.Title, "fake:"))
	if os.Args[1] == "criteria" {
		criteria(req, mode)
		return
	}
	if mode == "crash" {
		fmt.Fprintln(os.Stderr, "panic: docker: permission denied while trying to connect to the socket")
		os.Exit(2)
	}
	if mode == "interrupt once" {
		// The first run waits to be stopped, as one Ctrl-C stops fc-runner,
		// and exits without a result. The next one verifies.
		if b, _ := os.ReadFile(filepath.Join(dir, "runs")); string(b) == "1" {
			stop := make(chan os.Signal, 1)
			signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
			must(os.WriteFile(filepath.Join(dir, "started"), nil, 0o600))
			select {
			case <-stop:
				os.Exit(1)
			case <-time.After(time.Minute):
				fmt.Fprintln(os.Stderr, "fakerunner: never told to stop")
				os.Exit(70)
			}
		}
	}
	v := contract.Verdict(mode)
	if mode == "" || strings.Contains(mode, " ") {
		v = contract.VerdictVerified
	}
	partial := verdict.Partial(req.Manifest.Partial())
	gate, err := verdict.Gate(v, partial)
	must(err)

	seq := int64(0)
	emit := func(data contract.EventData) {
		seq++
		line, err := json.Marshal(contract.Event{
			ContractVersion: contract.Version, RunKey: req.RunKey, Seq: seq,
			TS: time.Now().UTC(), Type: data.EventType(), Data: data,
		})
		must(err)
		fmt.Println(string(line))
	}
	model := ""
	if req.Model != nil {
		model = req.Model.Model
	}
	emit(&contract.RunStarted{RunnerVersion: "fake", Model: model})
	runs, _ := os.ReadFile(filepath.Join(dir, "runs"))
	switch {
	case mode == "ci crash":
		state := filepath.Join(dir, req.Workspace.StateDir, "fc-runner.db")
		evidence := filepath.Join(dir, req.Workspace.EvidenceDir, "first.txt")
		if _, err := os.Stat(state); os.IsNotExist(err) {
			for _, path := range []string{state, evidence} {
				must(os.MkdirAll(filepath.Dir(path), 0700))
				must(os.WriteFile(path, []byte("one"), 0600))
			}
			fmt.Fprintln(os.Stderr, "panic: simulated crash")
			os.Exit(2)
		}
		data, err := os.ReadFile(evidence)
		must(err)
		if string(data) != "one" {
			panic("lost evidence")
		}
		must(os.Remove(evidence))
		emit(&contract.RunResumed{RecoveryAttempt: 1})
	case mode == "crash once" && string(runs) == "1":
		emit(&contract.StageStarted{Stage: contract.StageIntent})
		fmt.Fprintln(os.Stderr, "panic: runtime error: invalid memory address or nil pointer dereference")
		os.Exit(2)
	case mode == "crash once":
		emit(&contract.RunResumed{RecoveryAttempt: 1})
	case mode == "crash too often":
		fmt.Fprintln(os.Stderr, "fc-runner: the run crashed too often to finish: it passed its recovery limit of 5 recoveries, a default to tune: the run passed its recovery limit")
		os.Exit(3)
	}
	emit(&contract.StageStarted{Stage: contract.StageIntent})
	// The criterion's Then is the change's body, so a test can put hostile
	// text in front of the terminal.
	then := strings.TrimSpace(req.Change.Body)
	if then == "" {
		then = "the change works"
	}
	crit := contract.Criterion{
		ID: "ac-1", Number: 1, Given: "the app is running", When: "a client calls it", Then: then,
		Expected: &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/", Contains: "ok"},
		Surface:  contract.SurfaceAPI, Risk: "medium", Source: "assumed",
	}
	emit(&contract.CriteriaProposed{Criteria: []contract.Criterion{crit}})
	if mode == "remote post" {
		// Block the result until the fixture forge sees the criteria.
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err := os.Stat(filepath.Join(dir, "criteria-posted")); err == nil {
				break
			}
			if time.Now().After(deadline) {
				must(fmt.Errorf("no criteria received before result"))
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	emit(&contract.StageFinished{Stage: contract.StageIntent, Outcome: "ok"})
	emit(&contract.StageStarted{Stage: contract.StageExercise})
	emit(&contract.AttemptStarted{CriterionID: "ac-1", Attempt: 1, SandboxEpoch: 1})
	emit(&contract.AttemptFinished{CriterionID: "ac-1", Attempt: 1, ProposedStatus: contract.StatusVerified})
	emit(&contract.WarningRaised{Code: "feature_map_missing", Message: "\x1b[31mred\x1b[0m warning"})
	emit(&contract.StageFinished{Stage: contract.StageExercise, Outcome: "ok"})

	status, rule, code := contract.StatusVerified, "C7", "ok"
	switch v {
	case contract.VerdictFailed:
		status, rule, code = contract.StatusFailed, "C2", "check_failed"
	case contract.VerdictPartiallyVerified:
		status, rule, code = contract.StatusUnverified, "C8", "model_unverified"
	case contract.VerdictNotRunnable, contract.VerdictNotApplicable:
		status, rule, code = contract.StatusUnverified, "C1", "not_attempted"
	}
	evidence, err := json.Marshal(evidencefacts.Exchange{
		Request:  evidencefacts.ExchangeRequest{Method: "GET", URL: strings.TrimRight(req.Manifest.App.BaseURL, "/") + "/"},
		Response: evidencefacts.ExchangeResponse{Status: 200, Body: "ok"},
	})
	must(err)
	sum := sha256.Sum256(evidence)
	evPath := filepath.Join(dir, req.Workspace.EvidenceDir, "ac-1", "a1", "requests.json")
	must(os.MkdirAll(filepath.Dir(evPath), 0o700))
	must(os.WriteFile(evPath, evidence, 0o600))
	now := time.Now().UTC()
	one := 1
	// "fake: stale index" leaves an evidence index from another run.
	indexKey := req.RunKey
	if mode == "stale index" {
		indexKey = "fc/1/local/0000000000000000/0000000000000000000000000000000000000000/e3b0c44298fc1c14"
	}
	index := contract.EvidenceIndex{
		SchemaVersion: "1.0", RunKey: indexKey, CreatedAt: now,
		Items: []contract.EvidenceItem{{
			ID: "ev-0001", Kind: contract.EvidenceNetwork, Subkind: "exchange", Path: "ac-1/a1/requests.json",
			MediaType: "application/json", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(evidence)),
			CriterionID: "ac-1", Attempt: 1, Stage: contract.StageExercise, CapturedAt: now, Source: "tool",
			Tool: "http", Redaction: contract.RedactionApplied, Alt: "GET / answered 200.", RequestsCompleted: &one,
		}},
	}
	if v == contract.VerdictVerified {
		check := []byte(`{"of":"ev-0001","asserted":{"evidence_id":"ev-0001","contains":"ok"},"outcome":"pass","detail":["contains ok: pass"]}`)
		must(os.WriteFile(filepath.Join(filepath.Dir(evPath), "check.json"), check, 0600))
		index.Items = append(index.Items, contract.EvidenceItem{ID: "ev-0002", Kind: contract.EvidenceCheck, Path: "ac-1/a1/check.json", MediaType: "application/json", SHA256: fmt.Sprintf("%x", sha256.Sum256(check)), Size: int64(len(check)), CriterionID: "ac-1", Attempt: 1, Stage: contract.StageExercise, CapturedAt: now, Source: "tool", Tool: "check", Redaction: contract.RedactionApplied, Alt: "Check response body", Outcome: "pass"})
	}
	res := contract.Result{
		ContractVersion: contract.Version, RulesVersion: verdict.RulesVersion, RunKey: req.RunKey,
		RunnerVersion: "fake", StartedAt: now, FinishedAt: now, Verdict: v, VerdictRule: "V4", Gate: gate,
		Model: &contract.ResultModel{Provider: "anthropic", Model: cmpOr(model, "claude-sonnet-5-5")},
		Criteria: []contract.CriterionResult{{
			Criterion: crit, ProposedStatus: contract.StatusVerified, Status: status, Rule: rule, ReasonCode: code,
			Reasoning: "Fake reasoning.", Attempts: 1, EvidenceIDs: []string{"ev-0001"},
		}},
		Findings:      []contract.Finding{},
		EvidenceIndex: "evidence/evidence.json",
	}
	switch v {
	case contract.VerdictVerified:
		res.VerdictRule = "V5"
		res.Criteria[0].EvidenceIDs = append(res.Criteria[0].EvidenceIDs, "ev-0002")
		res.Criteria[0].AttemptWindows = []contract.AttemptWindow{{Number: 1, StartedAt: now, FinishedAt: now}}
	case contract.VerdictPartiallyVerified:
		res.VerdictRule = "V6"
		res.Criteria[0].ProposedStatus = contract.StatusUnverified
	case contract.VerdictNotRunnable:
		res.VerdictRule, res.Reason = "V1", "boot_failed"
	case contract.VerdictNotApplicable:
		res.VerdictRule, res.Reason = "V2", "docs_only"
	}
	writeJSON(filepath.Join(dir, req.Workspace.EvidenceDir, "evidence.json"), index)
	writeJSON(filepath.Join(dir, "run-result.json"), res)
	emit(&contract.RunFinished{Verdict: v, ResultPath: "run-result.json"})
}

// criteria is the fake intent stage: one criterion whose Then is the
// change's body, and a warning.
func criteria(req contract.Request, mode string) {
	seq := int64(0)
	emit := func(data contract.EventData) {
		line, err := json.Marshal(contract.Event{
			ContractVersion: contract.Version, RunKey: req.RunKey, Seq: seq,
			TS: time.Now().UTC(), Type: data.EventType(), Data: data,
		})
		must(err)
		seq++
		fmt.Println(string(line))
	}
	emit(&contract.StageStarted{Stage: contract.StageIntent})
	switch mode {
	case "crash":
		fmt.Fprintln(os.Stderr, "fc-runner: anthropic needs an API key: set ANTHROPIC_API_KEY")
		emit(&contract.StageFinished{Stage: contract.StageIntent, Outcome: "failed", Reason: "no key"})
		os.Exit(3)
	case "docs":
		emit(&contract.StageFinished{Stage: contract.StageIntent, Outcome: "skipped", Reason: "docs_only"})
		return
	}
	then := strings.TrimSpace(req.Change.Body)
	if then == "" {
		then = "the change works"
	}
	emit(&contract.CriteriaProposed{Criteria: []contract.Criterion{{
		ID: "ac-1", Number: 1, Given: "the app is running", When: "a client calls it", Then: then,
		Expected: &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/api/thing", Contains: "ok"},
		Surface:  contract.SurfaceAPI, Risk: "medium", Source: "assumed", Route: "/api/thing",
	}}})
	emit(&contract.WarningRaised{Code: "infra_not_verified", Message: "infra/\x1b[31mmain.tf\x1b[0m got no criteria"})
	emit(&contract.StageFinished{Stage: contract.StageIntent, Outcome: "ok"})
}

// record writes seen.json: the files of each checkout, a few contents, the
// diff and the environment fcx passed.
func record(dir string, req contract.Request) {
	s := seen{Contents: map[string]string{}, Env: os.Environ()}
	list := func(root string) []string {
		var files []string
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || p == root {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			if d.IsDir() {
				files = append(files, rel+"/")
				return nil
			}
			files = append(files, rel)
			if b, err := os.ReadFile(p); err == nil && len(b) < 4096 {
				s.Contents[filepath.Base(root)+"/"+rel] = string(b)
			}
			return nil
		})
		slices.Sort(files)
		return files
	}
	s.HeadFiles = list(filepath.Join(dir, req.Workspace.HeadDir))
	if req.Workspace.BaseDir != "" {
		s.BaseFiles = list(filepath.Join(dir, req.Workspace.BaseDir))
	}
	if b, err := os.ReadFile(filepath.Join(dir, req.Change.DiffPath)); err == nil {
		s.Diff = string(b)
	}
	writeJSON(filepath.Join(dir, "seen.json"), s)
}

func count(path string) {
	n := 0
	if b, err := os.ReadFile(path); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	must(os.WriteFile(path, []byte(strconv.Itoa(n+1)), 0o600))
}

func writeJSON(path string, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	must(err)
	must(os.MkdirAll(filepath.Dir(path), 0o700))
	must(os.WriteFile(path, append(b, '\n'), 0o600))
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakerunner:", err)
		os.Exit(70)
	}
}

// tool stands in for fc-runner doctor and fc-runner map init. It records
// what it saw in seen.json next to the request, with its arguments.
func tool(args []string) {
	flag := func(name string) string {
		for i := range len(args) - 1 {
			if args[i] == name {
				return args[i+1]
			}
		}
		fmt.Fprintf(os.Stderr, "fakerunner: no %s in %q\n", name, args)
		os.Exit(64)
		return ""
	}
	raw, err := os.ReadFile(flag("--request"))
	must(err)
	var req contract.Request
	must(json.Unmarshal(raw, &req))
	dir := req.Workspace.Dir
	record(dir, req)
	writeJSON(filepath.Join(dir, "args.json"), args)
	if strings.Contains(req.Manifest.App.Health, "crash") {
		fmt.Fprintln(os.Stderr, "fc-runner: live: sandbox unavailable: no Docker")
		os.Exit(3)
	}
	if args[0] == "drive" {
		if flag("--role") == "admin" {
			return
		}
		if flag("--role") != "clerk" {
			os.Exit(2)
		}
		fmt.Println("RFB 003.008")
		buf := make([]byte, 12)
		_, err := io.ReadFull(os.Stdin, buf)
		must(err)
		if string(buf) != "RFB 003.008\n" {
			os.Exit(2)
		}
		return
	}
	if args[0] == "map" {
		draft := featuremap.Draft(featuremap.Crawl{Roles: []string{"admin"}, Pages: []featuremap.Page{
			{Path: "/", Heading: "Invoices", Roles: []string{"admin"}},
			{Path: "/settings/team", Heading: "Team", Roles: []string{"admin"}},
		}})
		must(os.WriteFile(flag("--output"), []byte(draft), 0o600))
		fmt.Println("Drafted 2 feature entries.")
		return
	}
	out := flag("--output")
	if strings.Contains(req.Manifest.App.Health, "noreport") {
		return
	}
	health := contract.DoctorCheck{Name: "health", Status: contract.DoctorPass, Detail: req.Manifest.App.Health + " answered"}
	rest := []contract.DoctorCheck{{Name: "login", Status: contract.DoctorSkip, Detail: "no auth.users to log in"}}
	photos := []string{}
	if strings.Contains(req.Manifest.App.Health, "broken") {
		health.Status, health.Detail, health.Fix = contract.DoctorFail, "exit code 7: \x1b[2Jcurl: (7) refused", "check app.health answers 2xx"
		rest[0].Detail = "not reached"
	} else {
		must(os.MkdirAll(filepath.Join(out, "photos"), 0o700))
		must(os.WriteFile(filepath.Join(out, "photos", "logged-out.png"), []byte("\x89PNG"), 0o600))
		photos = append(photos, "photos/logged-out.png")
		rest = append(rest, contract.DoctorCheck{Name: "photo", Status: contract.DoctorPass, Detail: "photos/logged-out.png"})
	}
	checks := append([]contract.DoctorCheck{
		{Name: "build", Status: contract.DoctorPass, Detail: req.Manifest.App.Build},
		{Name: "start", Status: contract.DoctorPass, Detail: req.Manifest.App.Start},
		health,
	}, rest...)
	writeJSON(filepath.Join(out, contract.DoctorFile), contract.DoctorReport{
		SchemaVersion: contract.DoctorSchemaVersion, Checks: checks, Photos: photos,
	})
}
