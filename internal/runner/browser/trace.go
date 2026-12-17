package browser

import (
	"fmt"
	"os"

	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

// TraceActions reads a local trace archive.
func TraceActions(path string) (int, error) {
	f, err := os.Open(path) //nolint:gosec // the recording belongs to this browser session
	if err != nil {
		return 0, fmt.Errorf("open trace: %w", err)
	}
	defer f.Close()
	return evidencefacts.TraceActions(f, evidencefacts.ArchiveLimit)
}

// TracePageErrors reads a local trace archive.
func TracePageErrors(path string) ([]string, error) {
	f, err := os.Open(path) //nolint:gosec // the recording belongs to this browser session
	if err != nil {
		return nil, fmt.Errorf("open trace: %w", err)
	}
	defer f.Close()
	return evidencefacts.TracePageErrors(f, evidencefacts.ArchiveLimit)
}
