package verdict

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MattJColes/feature-complete/internal/contract"
	rules "github.com/MattJColes/feature-complete/internal/core/verdict"
)

// measure hashes and sizes every file the index names, as the rules need.
// A file that is gone is left out, so its item does not count. The root
// refuses a path that leaves the evidence folder.
func measure(root *os.Root, items []contract.EvidenceItem) (map[string]rules.File, error) {
	files := make(map[string]rules.File, len(items))
	for _, it := range items {
		if _, ok := files[it.Path]; ok {
			continue
		}
		f, err := root.Open(filepath.FromSlash(it.Path))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("evidence %s: %w", it.ID, err)
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("evidence %s: %w", it.ID, err)
		}
		files[it.Path] = rules.File{SHA256: hex.EncodeToString(h.Sum(nil)), Size: n}
	}
	return files, nil
}

// localPath is the file an item names, checked to stay inside the evidence
// folder, as a path the zip readers can open.
func localPath(root *os.Root, rel string) (string, error) {
	p := filepath.FromSlash(rel)
	if !filepath.IsLocal(p) {
		return "", fmt.Errorf("evidence path %q is outside the evidence folder", rel)
	}
	info, err := root.Lstat(p)
	if err != nil {
		return "", fmt.Errorf("evidence %s: %w", rel, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("evidence %s is not a regular file", rel)
	}
	return filepath.Join(root.Name(), p), nil
}

// readCapped reads a file inside the evidence folder, refusing one over max.
func readCapped(root *os.Root, rel string, limit int64) ([]byte, error) {
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, fmt.Errorf("evidence %s: %w", rel, err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("evidence %s: %w", rel, err)
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("evidence %s is over %d bytes", rel, limit)
	}
	return raw, nil
}
