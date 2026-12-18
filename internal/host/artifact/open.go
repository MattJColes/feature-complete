package artifact

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sigs.k8s.io/json"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencelimits"
)

const (
	resultName = "run-result.json"
	indexName  = "evidence/evidence.json"
)

// Bundle holds checked documents. A valid bundle is not proof of its verdict.
type Bundle struct {
	local  bool
	dir    string
	Result contract.Result
	Index  contract.EvidenceIndex
}

// Open checks a private, freshly extracted directory before the post job
// uses it. No other process should be writing the directory.
func Open(dir string) (*Bundle, error) {
	return open(dir, evidencelimits.DefaultCaps().Bundle)
}

func open(dir string, limit int64) (*Bundle, error) {
	return inspect(dir, limit, false)
}

// OpenRun selects just the result and evidence from a local run folder.
// The durable state, logs and input checkouts stay private.
func OpenRun(dir string) (*Bundle, error) {
	return inspect(dir, evidencelimits.DefaultCaps().Bundle, true)
}

func inspect(dir string, limit int64, local bool) (*Bundle, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, fmt.Errorf("inspect bundle: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q: expected directory, links forbidden", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open bundle: %w", err)
	}
	defer root.Close()
	files, err := inventory(root, limit, local)
	if err != nil {
		return nil, err
	}
	v, err := contract.NewValidator()
	if err != nil {
		return nil, fmt.Errorf("load artifact schemas: %w", err)
	}
	b := Bundle{dir: dir, local: local}
	if err := document(root, files, v, resultName, contract.KindResult, &b.Result); err != nil {
		return nil, err
	}
	if err := document(root, files, v, indexName, contract.KindEvidenceIndex, &b.Index); err != nil {
		return nil, err
	}
	if b.Result.RunKey != b.Index.RunKey {
		return nil, fmt.Errorf("%s: run_key differs from %s", indexName, resultName)
	}
	if err := checkItems(root, files, b.Index.Items); err != nil {
		return nil, err
	}
	return &b, nil
}

// Count even the original reports, which the post job never reads.
func inventory(root *os.Root, remaining int64, local bool) (map[string]int64, error) {
	files := make(map[string]int64)
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if local && name != "." && name != resultName && name != "evidence" && !strings.HasPrefix(name, "evidence/") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("%s: stat: %w", name, err)
		}
		if !info.Mode().IsRegular() || linked(info) {
			return fmt.Errorf("%s: links and special files forbidden", name)
		}
		if info.Size() > remaining {
			return fmt.Errorf("%s: bundle exceeds size cap", name)
		}
		remaining -= info.Size()
		switch name {
		case "report.html", "report.json", "report.md", "report.sarif", "report.agent.txt", "report.human.txt":
		default:
			files[name] = info.Size()
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("inspect artifact: %w", err)
	}
	return files, nil
}

func read(root *os.Root, files map[string]int64, name string, limit int64) ([]byte, error) {
	size, ok := files[name]
	if !ok {
		return nil, fmt.Errorf("%s: missing file", name)
	}
	delete(files, name)
	if size > limit {
		return nil, fmt.Errorf("%s: exceeds size cap %d", name, limit)
	}
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, fmt.Errorf("%s: open: %w", name, err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", name, err)
	}
	if int64(len(raw)) != size {
		return nil, fmt.Errorf("%s: size changed during validation", name)
	}
	return raw, nil
}

func document(root *os.Root, files map[string]int64, v *contract.Validator, name string, kind contract.Kind, dst any) error {
	// A separate parsing budget bounds the memory needed for JSON trees.
	const documentCap = 16 << 20
	raw, err := read(root, files, name, documentCap)
	if err != nil {
		return err
	}
	if err := decode(v, kind, raw, dst); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func decode(v *contract.Validator, kind contract.Kind, raw []byte, dst any) error {
	if err := v.Validate(kind, raw); err != nil {
		return fmt.Errorf("validate schema: %w", err)
	}
	// Match schema keys exactly. A newer minor may contain unknown fields,
	// which must never overwrite known ones through case folding.
	problems, err := json.UnmarshalStrict(raw, dst, json.DisallowDuplicateFields)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("decode: %w", problems[0])
	}
	return nil
}

func checkItems(root *os.Root, files map[string]int64, items []contract.EvidenceItem) error {
	ids := make(map[string]bool)
	for _, item := range items {
		if ids[item.ID] {
			return fmt.Errorf("%s: duplicate evidence id", item.ID)
		}
		ids[item.ID] = true
		if err := checkItem(root, files, item); err != nil {
			return fmt.Errorf("%s (%s): %w", item.ID, item.Path, err)
		}
	}
	for name := range files {
		return fmt.Errorf("%s: unlisted file", name)
	}
	return nil
}

func checkItem(root *os.Root, files map[string]int64, item contract.EvidenceItem) error {
	if item.Redaction == contract.RedactionFailed {
		return fmt.Errorf("redaction failed")
	}
	if !fs.ValidPath(item.Path) || strings.ContainsAny(item.Path, "\\:") {
		return fmt.Errorf("invalid evidence path")
	}
	raw, err := read(root, files, "evidence/"+item.Path, evidencelimits.DefaultCaps().For(item.Kind))
	if err != nil {
		return err
	}
	if int64(len(raw)) != item.Size {
		return fmt.Errorf("size differs from index")
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != item.SHA256 {
		return fmt.Errorf("SHA-256 differs from index")
	}
	if !matches(raw, item.MediaType) {
		return fmt.Errorf("media_type %q does not match content", item.MediaType)
	}
	return nil
}
