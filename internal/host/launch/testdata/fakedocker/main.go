// Command fakedocker stands in for the docker CLI in launch's container
// mode tests. It reads config.json next to its own binary and appends each
// call's arguments, as a JSON array, to calls in the same folder.
//
// "run" starts the configured fake runner with the arguments after the
// image, the environment the -e flags name and the -w folder, as the
// release image would start fc-runner. It passes SIGTERM on to the runner
// and exits with its code. "stop" sends SIGTERM to the run of that name.
// "version", "context inspect", "image inspect" and "pull" answer as the
// config says.
package main

import (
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
	"time"
)

type config struct {
	Hang         string `json:"hang"`
	Remote       bool   `json:"remote"`
	MissingShare bool   `json:"missing_share"`
	Runner       string `json:"runner"`
	Down         bool   `json:"down"`
	NoImage      bool   `json:"no_image"`
	PullFails    bool   `json:"pull_fails"`
	Context      string `json:"context"`
}

func main() {
	self, err := os.Executable()
	must(err)
	dir := filepath.Dir(self)
	var cfg config
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	must(err)
	must(json.Unmarshal(raw, &cfg))
	args := os.Args[1:]
	if cfg.Remote && os.Getenv("DOCKER_HOST") != "ssh://builder" {
		os.Exit(1)
	}
	line, err := json.Marshal(args)
	must(err)
	f, err := os.OpenFile(filepath.Join(dir, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	must(err)
	_, err = f.Write(append(line, '\n'))
	must(err)
	must(f.Close())

	if args[0] == cfg.Hang {
		must(os.WriteFile(filepath.Join(dir, "blocked"), []byte(strconv.Itoa(os.Getpid())), 0600))
		time.Sleep(15 * time.Second)
		os.Exit(1)
	}
	sub := strings.Join(args[:min(2, len(args))], " ")
	switch {
	case cfg.Down && (args[0] == "version" || args[0] == "run" || args[0] == "image" || args[0] == "pull"):
		fmt.Fprintln(os.Stderr, "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?")
		os.Exit(1)
	case args[0] == "version":
		fmt.Println("29.0.0")
	case sub == "context inspect":
		fmt.Println(cfg.Context)
	case sub == "image inspect":
		if cfg.NoImage {
			fmt.Fprintln(os.Stderr, "Error: No such image")
			os.Exit(1)
		}
		fmt.Println("sha256:fake")
	case args[0] == "pull":
		if cfg.PullFails {
			fmt.Fprintln(os.Stderr, "Error response from daemon: denied")
			os.Exit(1)
		}
	case args[0] == "stop":
		name := args[len(args)-1]
		pid, err := os.ReadFile(filepath.Join(dir, name+".pid"))
		must(err)
		n, err := strconv.Atoi(string(pid))
		must(err)
		p, err := os.FindProcess(n)
		must(err)
		must(p.Signal(syscall.SIGTERM))
	case cfg.Remote && args[0] == "run" && strings.Contains(strings.Join(args, " "), "--entrypoint /usr/bin/unlink"):
		if cfg.MissingShare {
			os.Exit(1)
		}
		if err := os.Remove(args[len(args)-1]); err != nil {
			os.Exit(1)
		}
	case args[0] == "run":
		os.Exit(run(dir, cfg, args[1:]))
	default:
		fmt.Fprintf(os.Stderr, "fakedocker: unexpected call %q\n", args)
		os.Exit(64)
	}
}

// run starts the fake runner as the container would.
func run(dir string, cfg config, args []string) int {
	valued := map[string]bool{
		"--name": true, "-e": true, "--mount": true, "-w": true, "--entrypoint": true, "--user": true,
		"--group-add": true, "--label": true, "--add-host": true, "--security-opt": true, "--cap-drop": true,
	}
	var name, workdir string
	var env []string
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i], "-"); i++ {
		flag := args[i]
		if !valued[flag] {
			continue
		}
		i++
		switch flag {
		case "--name":
			name = args[i]
		case "-w":
			workdir = args[i]
		case "-e":
			if strings.Contains(args[i], "=") {
				env = append(env, args[i])
			} else if v, ok := os.LookupEnv(args[i]); ok {
				env = append(env, args[i]+"="+v)
			}
		}
	}
	if i >= len(args) {
		fmt.Fprintln(os.Stderr, "fakedocker: run names no image")
		return 125
	}
	must(os.WriteFile(filepath.Join(dir, name+".pid"), []byte(strconv.Itoa(os.Getpid())), 0o600))
	cmd := exec.Command(cfg.Runner, args[i+1:]...) //nolint:gosec,noctx // a test double starting the fake runner
	cmd.Env = env
	cmd.Dir = workdir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)
	must(cmd.Start())
	go func() {
		for s := range sigs {
			_ = cmd.Process.Signal(s)
		}
	}()
	err := cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	must(err)
	return 0
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakedocker:", err)
		os.Exit(70)
	}
}
