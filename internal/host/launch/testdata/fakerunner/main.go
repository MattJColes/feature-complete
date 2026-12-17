// Command fakerunner stands in for fc-runner in launch tests. It reads the
// file "mode" next to the request and behaves as told. It writes the
// environment it was given to env.json, so a test can see what fcx passed,
// and the subcommand it was started with to sub. Any command but run and
// criteria is a tool: it also writes its arguments to args.json, prints
// "tool ok", and fails when the mode is "crash".
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) > 2 && os.Args[1] != "run" && os.Args[1] != "criteria" {
		tool(os.Args[1:])
		return
	}
	if len(os.Args) != 4 || (os.Args[1] != "run" && os.Args[1] != "criteria") || os.Args[2] != "--request" {
		fmt.Fprintf(os.Stderr, "usage: fakerunner run|criteria --request <path>, got %q\n", os.Args[1:])
		os.Exit(64)
	}
	dir := filepath.Dir(os.Args[3])
	env, _ := json.Marshal(os.Environ())
	must(os.WriteFile(filepath.Join(dir, "env.json"), env, 0o600))
	must(os.WriteFile(filepath.Join(dir, "sub"), []byte(os.Args[1]), 0o600))
	var req struct {
		RunKey string `json:"run_key"`
	}
	raw, err := os.ReadFile(os.Args[3])
	must(err)
	must(json.Unmarshal(raw, &req))
	mode, err := os.ReadFile(filepath.Join(dir, "mode"))
	must(err)

	switch strings.TrimSpace(string(mode)) {
	case "ok":
		replay(dir, req.RunKey, nil)
		writeResult(dir, req.RunKey)
	case "bad-line":
		replay(dir, req.RunKey, func(i int, line string) string {
			if i == 2 {
				return "starting browser..."
			}
			return line
		})
		writeResult(dir, req.RunKey)
	case "seq-gap":
		replay(dir, req.RunKey, func(i int, line string) string {
			if i == 3 {
				return "" // drop one event
			}
			return line
		})
		writeResult(dir, req.RunKey)
	case "other-run":
		replay(dir, "fc/1/github/github.com/acme/other/1/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253", nil)
		writeResult(dir, req.RunKey)
	case "crash":
		// Dies before the run begins: no run_started, so nothing to resume.
		fmt.Fprintln(os.Stderr, "model call with key sk-ant-api03-"+strings.Repeat("Q", 93)+"AA")
		fmt.Fprintln(os.Stderr, "panic: docker: permission denied while trying to connect to the socket")
		os.Exit(2)
	case "crash-mid-run", "killed-mid-run", "fail-mid-run":
		replay(dir, req.RunKey, func(i int, line string) string {
			if i > 1 {
				return ""
			}
			return line
		})
		fmt.Fprintln(os.Stderr, "model call with key sk-ant-api03-"+strings.Repeat("Q", 93)+"AA")
		switch strings.TrimSpace(string(mode)) {
		case "crash-mid-run": // a Go panic exits 2
			fmt.Fprintln(os.Stderr, "panic: runtime error: invalid memory address or nil pointer dereference")
			os.Exit(2)
		case "killed-mid-run": // as the kernel's out-of-memory killer does
			must(syscall.Kill(os.Getpid(), syscall.SIGKILL))
			time.Sleep(time.Minute)
		}
		// fc-runner reports its own failure, such as the recovery limit,
		// with exit 3.
		fmt.Fprintln(os.Stderr, "fc-runner: the run crashed too often to finish: it passed its recovery limit of 5 recoveries, a default to tune: the run passed its recovery limit")
		os.Exit(3)
	case "bad-line-then-clean-up":
		// Like fc-runner with a sandbox up: a signal stops it, and it
		// removes the sandbox before it exits. A kill leaves no note.
		stop := signals()
		fmt.Println("starting browser...")
		cleanUpOn(dir, stop)
	case "no-result":
		replay(dir, req.RunKey, nil)
	case "wait-then-clean-up":
		// Like fc-runner told to stop mid-run: it cleans up and exits
		// without a result.
		stop := signals()
		replay(dir, req.RunKey, func(i int, line string) string {
			if i > 1 {
				return ""
			}
			return line
		})
		must(os.WriteFile(filepath.Join(dir, "started"), nil, 0o600))
		cleanUpOn(dir, stop)
	case "major-2":
		replay(dir, req.RunKey, nil)
		writeResultWith(dir, req.RunKey, func(r map[string]any) { r["contract_version"] = "2.0" })
	case "criteria-ok":
		emit(req.RunKey, `{"type": "stage_started", "data": {"stage": "intent"}}`,
			`{"type": "criteria_proposed", "data": {"criteria": `+criteria(dir)+`}}`,
			`{"type": "warning", "data": {"code": "infra_not_verified", "message": "infra/main.tf got no criteria"}}`,
			`{"type": "stage_finished", "data": {"stage": "intent", "outcome": "ok"}}`)
	case "criteria-skip":
		emit(req.RunKey, `{"type": "stage_started", "data": {"stage": "intent"}}`,
			`{"type": "stage_finished", "data": {"stage": "intent", "outcome": "skipped", "reason": "docs_only"}}`)
	case "criteria-fail":
		emit(req.RunKey, `{"type": "stage_started", "data": {"stage": "intent"}}`,
			`{"type": "stage_finished", "data": {"stage": "intent", "outcome": "failed", "reason": "triage: 529 overloaded"}}`)
		fmt.Fprintln(os.Stderr, "fc-runner: intent: triage: 529 overloaded, key sk-ant-api03-"+strings.Repeat("Q", 93)+"AA")
		os.Exit(3)
	case "criteria-unfinished":
		// A finished stage other than intent does not finish the intent stage.
		emit(req.RunKey, `{"type": "stage_started", "data": {"stage": "intent"}}`,
			`{"type": "criteria_proposed", "data": {"criteria": `+criteria(dir)+`}}`,
			`{"type": "stage_finished", "data": {"stage": "boot", "outcome": "ok"}}`)
	case "criteria-failed-stage":
		// A runner that reports the stage failed but exits 0 still fails.
		emit(req.RunKey, `{"type": "stage_started", "data": {"stage": "intent"}}`,
			`{"type": "stage_finished", "data": {"stage": "intent", "outcome": "failed", "reason": "propose: schema mismatch"}}`)
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q\n", mode)
		os.Exit(64)
	}
}

// replay writes events.ndjson to stdout with this run's key, passing each
// line through edit when it is set. An empty edited line is skipped.
func replay(dir, runKey string, edit func(int, string) string) {
	f, err := os.Open(filepath.Join(dir, "events.ndjson"))
	must(err)
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for i := 0; s.Scan(); i++ {
		var ev map[string]any
		must(json.Unmarshal(s.Bytes(), &ev))
		ev["run_key"] = runKey
		line, err := json.Marshal(ev)
		must(err)
		out := string(line)
		if edit != nil {
			out = edit(i, out)
		}
		if out != "" {
			fmt.Println(out)
		}
	}
	must(s.Err())
}

// emit writes each event, a JSON object holding type and data, with the
// envelope filled in.
func emit(runKey string, events ...string) {
	for i, e := range events {
		var ev map[string]any
		must(json.Unmarshal([]byte(e), &ev))
		ev["contract_version"] = "3.0"
		ev["run_key"] = runKey
		ev["seq"] = i
		ev["ts"] = "2026-12-15T10:00:00Z"
		line, err := json.Marshal(ev)
		must(err)
		fmt.Println(string(line))
	}
}

// criteria is the sample result's criteria, as a JSON array.
func criteria(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "result.json"))
	must(err)
	var r struct {
		Criteria []struct {
			Criterion json.RawMessage `json:"criterion"`
		} `json:"criteria"`
	}
	must(json.Unmarshal(raw, &r))
	var out []json.RawMessage
	for _, c := range r.Criteria {
		out = append(out, c.Criterion)
	}
	b, err := json.Marshal(out)
	must(err)
	return string(b)
}

func writeResult(dir, runKey string) { writeResultWith(dir, runKey, nil) }

func writeResultWith(dir, runKey string, edit func(map[string]any)) {
	raw, err := os.ReadFile(filepath.Join(dir, "result.json"))
	must(err)
	var r map[string]any
	must(json.Unmarshal(raw, &r))
	r["run_key"] = runKey
	if edit != nil {
		edit(r)
	}
	out, err := json.Marshal(r)
	must(err)
	must(os.WriteFile(filepath.Join(dir, "run-result.json"), out, 0o600))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakerunner:", err)
		os.Exit(70)
	}
}

// tool stands in for a tool command such as map init: args end with
// --request <path>.
func tool(args []string) {
	if len(args) < 2 || args[len(args)-2] != "--request" {
		fmt.Fprintf(os.Stderr, "usage: fakerunner <tool> ... --request <path>, got %q\n", args)
		os.Exit(64)
	}
	dir := filepath.Dir(args[len(args)-1])
	env, _ := json.Marshal(os.Environ())
	must(os.WriteFile(filepath.Join(dir, "env.json"), env, 0o600))
	raw, _ := json.Marshal(args)
	must(os.WriteFile(filepath.Join(dir, "args.json"), raw, 0o600))
	mode, err := os.ReadFile(filepath.Join(dir, "mode"))
	must(err)
	switch strings.TrimSpace(string(mode)) {
	case "crash":
		fmt.Fprintln(os.Stderr, "fc-runner: live: sandbox unavailable: no Docker")
		os.Exit(3)
	case "wait-then-clean-up":
		stop := signals()
		must(os.WriteFile(filepath.Join(dir, "started"), nil, 0o600))
		cleanUpOn(dir, stop)
	}
	fmt.Println("tool ok")
}

// signals is how fc-runner hears it should stop, set up before anything
// that could make fcx stop it.
func signals() chan os.Signal {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	return stop
}

// cleanUpOn waits for a signal, then writes the file "cleaned", as
// fc-runner removes its sandbox, and exits 1. A runner that hears nothing
// gives up after a minute without the note.
func cleanUpOn(dir string, stop chan os.Signal) {
	select {
	case <-stop:
		must(os.WriteFile(filepath.Join(dir, "cleaned"), nil, 0o600))
		os.Exit(1)
	case <-time.After(time.Minute):
		fmt.Fprintln(os.Stderr, "fakerunner: never told to stop")
		os.Exit(70)
	}
}
