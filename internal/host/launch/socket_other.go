//go:build !unix

package launch

import "errors"

// socketGroup is only needed on Linux, which container mode runs on.
func socketGroup(string) (string, error) {
	return "", errors.New("container mode runs on Linux and macOS")
}
