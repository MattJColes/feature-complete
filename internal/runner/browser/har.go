package browser

import (
	"fmt"
	"os"

	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

// HARServerErrors reads a local har archive.
func HARServerErrors(path string, lock *Lock) ([]FailedRequest, error) {
	f, err := os.Open(path) //nolint:gosec // the recording belongs to this browser session
	if err != nil {
		return nil, fmt.Errorf("open har: %w", err)
	}
	defer f.Close()
	return evidencefacts.HARServerErrors(f, evidencefacts.ArchiveLimit, lock.Allows)
}

// HARRequestsCompleted reads a local har archive.
func HARRequestsCompleted(path string, lock *Lock) (int, error) {
	f, err := os.Open(path) //nolint:gosec // the recording belongs to this browser session
	if err != nil {
		return 0, fmt.Errorf("open har: %w", err)
	}
	defer f.Close()
	return evidencefacts.HARRequestsCompleted(f, evidencefacts.ArchiveLimit, lock.Allows)
}
