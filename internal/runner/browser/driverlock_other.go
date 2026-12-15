//go:build !unix

package browser

import "errors"

// lockFile is not built for this platform: fc-runner runs on Linux and
// macOS.
func lockFile(string) (func() error, error) {
	return nil, errors.New("fc-runner needs Linux or macOS to install the Playwright driver")
}
