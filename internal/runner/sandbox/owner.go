package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// ownerLabel names the process or runner container that made a sandbox resource.
const ownerLabel = "dev.feature-complete.owner"

const containerOwnerPrefix = "docker/"

var containerID = regexp.MustCompile(`^[a-f0-9]{64}$`)

// A later runner cannot check a PID in this container's namespace. Use the
// immutable ID on the shared daemon instead of a name which can be reused.
func (s *Sandbox) runnerOwner(ctx context.Context) string {
	if s.opts.Self == "" {
		owner, _ := ownerOf(os.Getpid())
		return owner
	}
	id, err := s.docker.output(ctx, "container", "inspect", "--format", "{{.Id}}", "--", s.opts.Self)
	if err != nil {
		fmt.Fprintf(s.opts.Log, "fc-sandbox: inspect the runner container: %v\n", err)
		return ""
	}
	if !containerID.MatchString(id) {
		fmt.Fprintln(s.opts.Log, "fc-sandbox: invalid runner container ID")
		return ""
	}
	return containerOwnerPrefix + id
}

// ownerOf is the owner label for process pid: this machine's boot ID, this
// process's PID namespace, the PID and the process's start time. The start
// time tells a PID that was reused apart from the process that made the
// sandbox. It reads /proc, so it fails where there is none, and the sandbox
// then relies on its max age alone.
func ownerOf(pid int) (string, error) {
	boot, ns, err := thisMachine()
	if err != nil {
		return "", err
	}
	start, err := startTime(pid)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{boot, ns, strconv.Itoa(pid), start}, "/"), nil
}

// ownerGone reports whether owner, a label ownerOf wrote, names a process
// that has exited. It is false whenever it cannot tell: no label, a label it
// cannot read, or a process on another machine or in another PID namespace,
// such as another container sharing the Docker daemon.
func ownerGone(owner string) bool {
	f := strings.Split(owner, "/")
	if len(f) != 4 {
		return false
	}
	pid, err := strconv.Atoi(f[2])
	if err != nil || pid <= 0 {
		return false
	}
	boot, ns, err := thisMachine()
	if err != nil || boot != f[0] || ns != f[1] {
		return false
	}
	start, err := startTime(pid)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	return start != f[3]
}

// thisMachine is the kernel's boot ID and this process's PID namespace.
func thisMachine() (boot, ns string, err error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", "", fmt.Errorf("read the boot ID: %w", err)
	}
	link, err := os.Readlink("/proc/self/ns/pid")
	if err != nil {
		return "", "", fmt.Errorf("read the PID namespace: %w", err)
	}
	ns = strings.TrimSuffix(strings.TrimPrefix(link, "pid:["), "]")
	if _, err := strconv.ParseUint(ns, 10, 64); err != nil {
		return "", "", fmt.Errorf("read the PID namespace %q: %w", link, err)
	}
	return strings.TrimSpace(string(b)), ns, nil
}

// startTime is when process pid started, in clock ticks since boot: field
// 22 of /proc/<pid>/stat. The fields are counted after the command name,
// which ends at the last ')' and may itself hold spaces.
func startTime(pid int) (string, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", fmt.Errorf("read process %d: %w", pid, err)
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return "", fmt.Errorf("read process %d: no command name in its stat", pid)
	}
	// After ") " come field 3 (state) onwards, so field 22 is the 20th.
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 20 {
		return "", fmt.Errorf("read process %d: its stat has %d fields after the name", pid, len(f))
	}
	if _, err := strconv.ParseUint(f[19], 10, 64); err != nil {
		return "", fmt.Errorf("read process %d's start time: %w", pid, err)
	}
	return f[19], nil
}
