//go:build unix

package launch

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
)

// socketGroup is the group that owns the Docker socket at path, which the
// runner's container joins so a non-root runner can reach the daemon.
func socketGroup(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("stat the Docker socket: %w", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("the Docker socket has no owner to read")
	}
	return strconv.FormatUint(uint64(st.Gid), 10), nil
}
