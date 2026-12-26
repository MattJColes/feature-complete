package verdict

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

func runtimeErrors(root *os.Root, lock *browser.Lock, items []contract.EvidenceItem) (map[string]bool, error) {
	errs := make(map[string]bool)
	for _, it := range items {
		if !evidencefacts.RecordsRuntime(it) {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(it.Path))
		if err != nil {
			return nil, fmt.Errorf("%s: inspect evidence: %w", it.ID, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s: evidence is not a regular file", it.ID)
		}
		f, err := root.Open(filepath.FromSlash(it.Path))
		if err != nil {
			return nil, fmt.Errorf("%s: open evidence: %w", it.ID, err)
		}
		failures, err := evidencefacts.RuntimeErrors(f, it, lock.Allows)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", it.ID, err)
		}
		errs[it.ID] = len(failures) > 0
	}
	return errs, nil
}
