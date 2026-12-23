package launch

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
)

// Only the host's Docker CLI uses SSH. Credentials and host verification
// belong in the operator's SSH configuration for this alias.
func remoteGroup(get func(string) string) (string, error) {
	ok, err := regexp.MatchString(`^ssh://[a-zA-Z0-9][a-zA-Z0-9._-]*$`, get("DOCKER_HOST"))
	if err != nil || !ok || get("DOCKER_CONTEXT") != "" {
		return "", errors.New("remote mode requires DOCKER_HOST=ssh://<alias> and no DOCKER_CONTEXT")
	}
	group := get("FC_REMOTE_DOCKER_GID")
	gid, err := strconv.ParseUint(group, 10, 32)
	if err != nil || gid == 0 || gid >= 1<<32-1 {
		return "", errors.New("set FC_REMOTE_DOCKER_GID to the remote Docker socket's non-root group ID")
	}
	return group, nil
}

// Check the shared path before passing the runner any model credentials.
func checkSharedDir(c container, docker func(...string) ([]byte, error)) (err error) {
	marker, err := os.CreateTemp(c.Dir, ".fc-shared-*")
	if err != nil {
		return fmt.Errorf("create shared workspace marker: %w", err)
	}
	defer func() {
		if e := os.Remove(marker.Name()); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove shared workspace marker: %w", e))
		}
	}()
	if err := marker.Close(); err != nil {
		return fmt.Errorf("close shared workspace marker: %w", err)
	}
	// Defaults to tune for a single unlink process.
	args := []string{"run", "--rm", "--network", "none", "--memory", "32m", "--cpus", "1", "--pids-limit", "16", "--read-only", "--security-opt", "no-new-privileges:true"}
	args = append(args, c.Identity...)
	if _, err := docker(append(args, "--mount", mountFlag(mount{Path: c.Dir}, c.Dir), "--entrypoint", "/usr/bin/unlink", c.Image, marker.Name())...); err != nil {
		return fmt.Errorf("remote Docker needs the same writable run directory: %w", err)
	}
	if _, e := os.Stat(marker.Name()); !errors.Is(e, os.ErrNotExist) {
		return errors.New("remote Docker did not remove the shared workspace marker")
	}
	return nil
}
