// Command fakerunner stands in for fc-runner in launch tests. It reads the
// file "mode" next to the request and behaves as told. It writes the
// environment it was given to env.json, so a test can see what fc passed.
// Any command but run is a tool: it also writes its arguments to
// args.json, prints "tool ok", and fails when the mode is "crash".
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) > 2 && os.Args[1] != "run" {
		tool(os.Args[1:])
		return
	}
	if len(os.Args) != 4 || os.Args[1] != "run" || os.Args[2] != "--request" {
		fmt.Fprintf(os.Stderr, "usage: fakerunner run --request <path>, got %q\n", os.Args[1:])
		os.Exit(64)
	}
	dir := filepath.Dir(os.Args[3])
	env, _ := json.Marshal(os.Environ())
	must(os.WriteFile(filepath.Join(dir, "env.json"), env, 0o600))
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
		replay(dir, req.RunKey, func(i int, line string) string {
			if i > 1 {
				return ""
			}
			return line
		})
		fmt.Fprintln(os.Stderr, "model call with key sk-ant-api03-"+strings.Repeat("Q", 93)+"AA")
		fmt.Fprintln(os.Stderr, "panic: docker: permission denied while trying to connect to the socket")
		os.Exit(2)
	case "no-result":
		replay(dir, req.RunKey, nil)
	case "major-2":
		replay(dir, req.RunKey, nil)
		writeResultWith(dir, req.RunKey, func(r map[string]any) { r["contract_version"] = "2.0" })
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
	if strings.TrimSpace(string(mode)) == "crash" {
		fmt.Fprintln(os.Stderr, "fc-runner: live: sandbox unavailable: no Docker")
		os.Exit(3)
	}
	fmt.Println("tool ok")
}
