package artifact

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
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

	// maxBundleFiles bounds the walk itself: zero-byte files would
	// otherwise slip past the size cap. A default to tune.
	maxBundleFiles = 10000

	// zeroBytesSHA256 is the SHA-256 of no bytes. A redaction-failed item
	// carries it because the runner removed its file.
	zeroBytesSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// Bundle holds checked documents. A valid bundle is not proof of its verdict.
type Bundle struct {
	parentChecked bool
	record        *Lineage
	correction    *checkedCorrection
	local         bool
	dir           string
	digest        [sha256.Size]byte
	Result        contract.Result
	Index         contract.EvidenceIndex
}

// Open checks a private, freshly extracted directory before the post job
// uses it. No other process should be writing the directory.
func Open(dir string) (*Bundle, error) {
	return open(dir, evidencelimits.DefaultCaps().Bundle)
}

// Digest binds the original result and index, in order, by hashing their
// concatenated binary SHA-256 sums. The index pins each evidence file.
// It excludes rendered reports and does not authenticate the source.
func (b *Bundle) Digest() string {
	return hex.EncodeToString(b.digest[:])
}

// OpenParent checks a private directory as for Open, then replays the
// standing attempts. The caller must authenticate the prior post job,
// enforce expiry, and supply its digest, the current head's forge run key
// and the base gate. Replay does not establish that inputs are unchanged
// or make the original text and reports safe to publish.
func OpenParent(dir string, gate Gate, runKey, digest string) (*Bundle, error) {
	b, err := Open(dir)
	if err != nil {
		return nil, err
	}
	r := b.Result
	if r.RunKey != runKey || b.Digest() != digest {
		return nil, fmt.Errorf("correction parent run key or digest mismatch")
	}
	if r.ContractVersion != contract.Version {
		return nil, fmt.Errorf("unsupported correction parent contract %s", r.ContractVersion)
	}
	if len(r.Criteria) == 0 || len(b.Index.Dropped) != 0 || r.Verdict == contract.VerdictNotRunnable || r.Verdict == contract.VerdictNotApplicable {
		return nil, fmt.Errorf("incomplete correction parent")
	}
	if _, err := Recheck(b, gate); err != nil {
		return nil, fmt.Errorf("recheck correction parent: %w", err)
	}
	for _, c := range r.Criteria {
		if c.Attempts == 0 || len(c.EvidenceIDs) == 0 {
			return nil, fmt.Errorf("missing correction parent attempt or evidence for %s", c.Criterion.ID)
		}
		// Recheck requires exactly one standing window for attempted rows.
		w := c.AttemptWindows[0]
		if w.StartedAt.Before(r.StartedAt) || w.FinishedAt.After(r.FinishedAt) {
			return nil, fmt.Errorf("attempt outside correction parent run for %s", c.Criterion.ID)
		}
	}
	b.parentChecked = true
	return b, nil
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
	resultSum, err := document(root, files, v, resultName, contract.KindResult, &b.Result)
	if err != nil {
		return nil, err
	}
	indexSum, err := document(root, files, v, indexName, contract.KindEvidenceIndex, &b.Index)
	if err != nil {
		return nil, err
	}
	if b.Result.RunKey != b.Index.RunKey {
		return nil, fmt.Errorf("%s: run_key differs from %s", indexName, resultName)
	}
	if err := checkItems(root, files, b.Index.Items); err != nil {
		return nil, err
	}
	b.digest = sha256.Sum256(append(resultSum[:], indexSum[:]...))
	return &b, nil
}

// Count even the original reports, which the post job never reads.
func inventory(root *os.Root, remaining int64, local bool) (map[string]int64, error) {
	files := make(map[string]int64)
	count := 0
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
		count++
		if count > maxBundleFiles {
			return fmt.Errorf("%s: bundle exceeds %d file cap", name, maxBundleFiles)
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

func document(root *os.Root, files map[string]int64, v *contract.Validator, name string, kind contract.Kind, dst any) ([sha256.Size]byte, error) {
	// A separate parsing budget bounds the memory needed for JSON trees.
	const documentCap = 16 << 20
	raw, err := read(root, files, name, documentCap)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	if err := decode(v, kind, raw, dst); err != nil {
		return [sha256.Size]byte{}, fmt.Errorf("%s: %w", name, err)
	}
	return sha256.Sum256(raw), nil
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
	paths := make(map[string]bool)
	for _, item := range items {
		if ids[item.ID] {
			return fmt.Errorf("%s: duplicate evidence id", item.ID)
		}
		ids[item.ID] = true
		if paths[item.Path] {
			return fmt.Errorf("%s: duplicate evidence path", item.ID)
		}
		paths[item.Path] = true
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
	if !fs.ValidPath(item.Path) || strings.ContainsAny(item.Path, "\\:") {
		return fmt.Errorf("invalid evidence path")
	}
	if item.Redaction == contract.RedactionFailed {
		switch item.Kind {
		case contract.EvidenceVideo, contract.EvidencePreview, contract.EvidencePhoto:
			return fmt.Errorf("redaction failed on binary evidence")
		}
		// The runner removes the file and records the zero-bytes sum, so a
		// file, directory or other sum here is a forgery.
		if _, err := root.Lstat(filepath.FromSlash("evidence/" + item.Path)); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("redaction failed with the file present")
		}
		if item.SHA256 != zeroBytesSHA256 {
			return fmt.Errorf("redaction failed with a hash that is not the zero-bytes sum")
		}
		return nil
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
