package capture

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencelimits"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// IndexFile is the evidence index, at the root of the evidence folder.
const IndexFile = "evidence.json"

// The evidence sources. Only tool items can verify a criterion.
const (
	SourceTool  = "tool"
	SourceModel = "model"
)

// ErrDropped is returned when a file is over its size cap. The file is
// removed and listed in the index's dropped list; the run carries on.
var ErrDropped = errors.New("evidence dropped: over its size cap")

// DropError is the error a file over its size cap returns. It wraps
// ErrDropped and names the drop, so the caller can carry on and say what
// was left out.
type DropError struct {
	Dropped contract.DroppedEvidence
}

func (e *DropError) Error() string {
	return fmt.Sprintf("%s is %d bytes, cap %d: %v", e.Dropped.Path, e.Dropped.Size, e.Dropped.Cap, ErrDropped)
}

// Unwrap makes errors.Is(err, ErrDropped) hold.
func (e *DropError) Unwrap() error { return ErrDropped }

// Caps limits capture and publication to the same sizes.
type Caps = evidencelimits.Caps

// DefaultCaps returns the shared evidence limits.
func DefaultCaps() Caps { return evidencelimits.DefaultCaps() }

// Meta describes an evidence file. The writer fills in the ID, path, hash,
// size, capture time and redaction state.
type Meta struct {
	Kind        contract.EvidenceKind
	Subkind     string
	MediaType   string
	CriterionID string
	Attempt     int
	Stage       contract.Stage
	Source      string
	Tool        string
	Alt         string
	Viewport    *contract.Viewport
	// Variant is base, head or diff for a visual comparison photo.
	Variant           string
	Actions           *int
	AfterLastAction   *bool
	RequestsCompleted *int
	Outcome           string
	PreviewOf         string
	DurationMS        *int64
}

var (
	relPattern       = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._/-]*$`)
	criterionPattern = regexp.MustCompile(`^ac-[1-9][0-9]*$`)
)

// Writer writes evidence files once, redacts the ones that can hold text,
// hashes and sizes them, and keeps the index. It is safe for concurrent use.
type Writer struct {
	root   *os.Root
	runKey string
	caps   Caps
	now    func() time.Time

	// smu guards secrets, which grow once the sandbox has booted and the
	// test users' passwords are known.
	smu     sync.RWMutex
	secrets []string

	mu      sync.Mutex
	next    int
	total   int64
	items   []contract.EvidenceItem
	dropped []contract.DroppedEvidence
	// journaled holds the IDs in JournalFile.
	journaled map[string]bool
	// leftover holds the files a dead process left that its journal did not
	// index: the rerun of a step that never recorded may replace them.
	leftover map[string]bool
}

// NewWriter writes evidence under dir. secrets are exact strings, such as
// the test users' passwords, redacted wherever they appear. Every file
// operation goes through an os.Root on dir, so a symlink cannot lead out of
// the evidence folder. A writer opened on a folder a dead process left
// starts from its journal (see JournalFile). Close the writer when the run
// ends.
func NewWriter(dir, runKey string, secrets []string, caps Caps) (*Writer, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("evidence folder: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("evidence folder: %w", err)
	}
	w := &Writer{root: root, runKey: runKey, secrets: slices.Clone(secrets), caps: caps, now: time.Now, next: 1,
		journaled: map[string]bool{}, leftover: map[string]bool{}}
	if err := w.load(); err != nil {
		_ = root.Close()
		return nil, err
	}
	if err := w.findLeftovers(); err != nil {
		_ = root.Close()
		return nil, err
	}
	return w, nil
}

// findLeftovers lists the regular files in the folder that the journal does
// not index, such as those a step wrote before a crash cut it off.
func (w *Writer) findLeftovers() error {
	indexed := map[string]bool{IndexFile: true, JournalFile: true}
	for _, it := range w.items {
		indexed[it.Path] = true
	}
	err := fs.WalkDir(w.root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && !indexed[rel] {
			w.leftover[rel] = true
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("evidence folder: %w", err)
	}
	return nil
}

// reclaim removes the file at rel when a dead process left it and no item
// indexes it, so the rerun of a step that never recorded can write its own
// file there again. It reports whether rel is free now. An indexed item's
// file, and any file this process wrote, is never removed.
func (w *Writer) reclaim(rel string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.leftover[rel] || slices.ContainsFunc(w.items, func(it contract.EvidenceItem) bool { return it.Path == rel }) {
		return false, nil
	}
	delete(w.leftover, rel)
	if err := w.root.Remove(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("replace evidence %s: %w", rel, err)
	}
	return true, nil
}

// AddSecrets adds exact strings to redact from every file written after
// it, such as a test user's password read from the booted sandbox. Empty
// strings are ignored.
func (w *Writer) AddSecrets(secrets ...string) {
	w.smu.Lock()
	defer w.smu.Unlock()
	for _, s := range secrets {
		if s != "" && !slices.Contains(w.secrets, s) {
			w.secrets = append(w.secrets, s)
		}
	}
}

// Redact returns text with the run's known secrets, such as the test
// users' passwords, and every shape the pattern rules know replaced. It is
// for text that leaves the runner without becoming an evidence file, such
// as a tool result the model reads. A nil writer knows no secrets, so it
// applies the pattern rules only.
func (w *Writer) Redact(text string) string {
	if w == nil {
		return redact.Redact(text, nil)
	}
	return redact.Redact(text, w.secretList())
}

func (w *Writer) secretList() []string {
	w.smu.RLock()
	defer w.smu.RUnlock()
	return slices.Clone(w.secrets)
}

// Close releases the evidence folder.
func (w *Writer) Close() error {
	if err := w.root.Close(); err != nil {
		return fmt.Errorf("close the evidence folder: %w", err)
	}
	return nil
}

// checkRel refuses any path that could leave the evidence folder or
// replace the index.
func checkRel(rel string) error {
	if !relPattern.MatchString(rel) || strings.Contains(rel, `\`) || path.Clean(rel) != rel ||
		slices.Contains(strings.Split(rel, "/"), "..") || rel == IndexFile {
		return fmt.Errorf("evidence path %q is not a plain relative path", rel)
	}
	return nil
}

func checkMeta(m Meta) error {
	switch {
	case m.Kind == "":
		return errors.New("evidence has no kind")
	case m.MediaType == "":
		return errors.New("evidence has no media type")
	case m.Stage == "":
		return errors.New("evidence has no stage")
	case m.Source != SourceTool && m.Source != SourceModel:
		return fmt.Errorf("evidence source %q is not tool or model", m.Source)
	case strings.TrimSpace(m.Alt) == "":
		return errors.New("evidence has no alt text")
	case m.CriterionID != "" && !criterionPattern.MatchString(m.CriterionID):
		return fmt.Errorf("criterion %q is not ac-<n>", m.CriterionID)
	}
	return nil
}

// textKind reports whether a kind's files can hold text and so are redacted.
func textKind(k contract.EvidenceKind) bool {
	switch k {
	case contract.EvidenceVideo, contract.EvidencePreview, contract.EvidencePhoto:
		return false
	default:
		return true
	}
}

// Write redacts data if its kind can hold text, writes it to rel once, and
// indexes it. Over its cap it is not written, and ErrDropped is returned.
// Data whose redaction failed is never written: its item is indexed as
// failed (see indexFailed).
func (w *Writer) Write(ctx context.Context, rel string, data []byte, meta Meta) (contract.EvidenceItem, error) {
	if err := checkRel(rel); err != nil {
		return contract.EvidenceItem{}, err
	}
	if err := checkMeta(meta); err != nil {
		return contract.EvidenceItem{}, err
	}
	return w.write(ctx, rel, data, meta)
}

func (w *Writer) write(_ context.Context, rel string, data []byte, meta Meta) (contract.EvidenceItem, error) {
	state := contract.RedactionNotNeeded
	if textKind(meta.Kind) {
		data, state = w.redactBytes(data, meta.MediaType, w.caps.For(meta.Kind))
	}
	if state == contract.RedactionFailed {
		if _, err := w.root.Lstat(rel); !errors.Is(err, fs.ErrNotExist) {
			if free, err := w.reclaim(rel); err != nil || !free {
				return contract.EvidenceItem{}, errors.Join(fmt.Errorf("write evidence %s: the path is taken", rel), err)
			}
		}
		return w.indexFailed(rel, meta, data)
	}
	if err := w.create(rel, bytes.NewReader(data)); err != nil {
		return contract.EvidenceItem{}, err
	}
	return w.index(rel, meta, state)
}

// Import copies a file a tool wrote outside the evidence folder, such as
// ffmpeg's output, to rel and indexes it like Add. The copy is created
// through the folder's root, so a symlink planted at rel cannot redirect it.
// A text kind is read and redacted before it is written, so an unredacted
// copy never lands in the folder.
func (w *Writer) Import(ctx context.Context, rel, src string, meta Meta) (contract.EvidenceItem, error) {
	if err := checkRel(rel); err != nil {
		return contract.EvidenceItem{}, err
	}
	if err := checkMeta(meta); err != nil {
		return contract.EvidenceItem{}, err
	}
	// Check the source before opening or reading it: a special file could
	// block, and a file over its kind's cap is dropped without being read
	// or copied whole into the evidence folder.
	linfo, err := os.Lstat(src)
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("import evidence %s: %w", rel, err)
	}
	if !linfo.Mode().IsRegular() {
		return contract.EvidenceItem{}, fmt.Errorf("import evidence %s: %s is not a regular file", rel, src)
	}
	f, err := os.Open(src) //nolint:gosec // a file the runner's own tool wrote
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("import evidence %s: %w", rel, err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("import evidence %s: %w", rel, err)
	}
	if !st.Mode().IsRegular() {
		return contract.EvidenceItem{}, fmt.Errorf("import evidence %s: %s is not a regular file", rel, src)
	}
	limit := w.caps.For(meta.Kind)
	if st.Size() > limit {
		return contract.EvidenceItem{}, w.drop(rel, st.Size(), limit)
	}
	if textKind(meta.Kind) {
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return contract.EvidenceItem{}, fmt.Errorf("import evidence %s: %w", rel, err)
		}
		if int64(len(data)) > limit {
			return contract.EvidenceItem{}, w.drop(rel, int64(len(data)), limit)
		}
		return w.write(ctx, rel, data, meta)
	}
	if err := w.create(rel, f); err != nil {
		return contract.EvidenceItem{}, err
	}
	return w.index(rel, meta, contract.RedactionNotNeeded)
}

// create writes r to a new file at rel, refusing one that exists unless a
// dead process left it unindexed (see reclaim).
func (w *Writer) create(rel string, r io.Reader) error {
	if dir := path.Dir(rel); dir != "." {
		if err := w.root.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("evidence folder: %w", err)
		}
	}
	f, err := w.root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		if free, rerr := w.reclaim(rel); rerr != nil {
			return rerr
		} else if free {
			f, err = w.root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		}
	}
	if err != nil {
		return fmt.Errorf("write evidence %s: %w", rel, err)
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return fmt.Errorf("write evidence %s: %w", rel, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write evidence %s: %w", rel, err)
	}
	return nil
}

// drop lists a file that was never kept because it was over cap, and
// returns the *DropError that says so. The drop is journaled at once: it
// leaves no file behind, so a resumed run keeps it whether or not the step
// that dropped it was recorded. A path already listed is listed once. An
// error that is not a *DropError means the journal could not be written.
func (w *Writer) drop(rel string, size, limit int64) error {
	d := contract.DroppedEvidence{Path: rel, Size: size, Cap: limit}
	w.mu.Lock()
	listed := slices.ContainsFunc(w.dropped, func(x contract.DroppedEvidence) bool { return x.Path == rel })
	if !listed {
		w.dropped = append(w.dropped, d)
	}
	w.mu.Unlock()
	if !listed {
		if err := w.journalDrop(d); err != nil {
			return err
		}
	}
	return &DropError{Dropped: d}
}

// Add indexes a file a tool already wrote under the evidence folder, such
// as a video or a HAR zip. Text kinds are redacted in place first; in a zip,
// every entry that is UTF-8 text is redacted and binary entries are kept.
func (w *Writer) Add(_ context.Context, rel string, meta Meta) (contract.EvidenceItem, error) {
	if err := checkRel(rel); err != nil {
		return contract.EvidenceItem{}, err
	}
	if err := checkMeta(meta); err != nil {
		return contract.EvidenceItem{}, err
	}
	st, err := w.root.Lstat(rel)
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("evidence %s: %w", rel, err)
	}
	if !st.Mode().IsRegular() {
		return contract.EvidenceItem{}, fmt.Errorf("evidence %s is not a regular file", rel)
	}
	if !textKind(meta.Kind) {
		return w.index(rel, meta, contract.RedactionNotNeeded)
	}
	// The size is checked before the file is read, so a file over its cap
	// never enters memory whole.
	if limit := w.caps.For(meta.Kind); st.Size() > limit {
		if err := w.root.Remove(rel); err != nil {
			return contract.EvidenceItem{}, fmt.Errorf("drop evidence %s: %w", rel, err)
		}
		return contract.EvidenceItem{}, w.drop(rel, st.Size(), limit)
	}
	data, err := w.root.ReadFile(rel)
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("evidence %s: %w", rel, err)
	}
	out, state := w.redactBytes(data, meta.MediaType, w.caps.For(meta.Kind))
	if state == contract.RedactionFailed {
		if err := w.root.Remove(rel); err != nil {
			return contract.EvidenceItem{}, fmt.Errorf("remove unredacted evidence %s: %w", rel, err)
		}
		return w.indexFailed(rel, meta, data)
	}
	if err := w.root.WriteFile(rel, out, 0o600); err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("write redacted evidence %s: %w", rel, err)
	}
	return w.index(rel, meta, state)
}

// redactBytes redacts data for its media type. limit bounds how much of a
// zip an entry decompresses to: an entry over it fails the redaction
// instead of allocating without bound.
func (w *Writer) redactBytes(data []byte, mediaType string, limit int64) ([]byte, contract.Redaction) {
	if mediaType == "application/zip" {
		out, err := w.redactZip(data, limit)
		if err != nil {
			return data, contract.RedactionFailed
		}
		return out, contract.RedactionApplied
	}
	if !utf8.Valid(data) {
		return data, contract.RedactionFailed
	}
	return []byte(redact.Redact(string(data), w.secretList())), contract.RedactionApplied
}

// zipExpandedCap bounds the total bytes redactZip decompresses across all
// entries of one archive. A default to tune, matching the documented
// 128 MiB per archive.
const zipExpandedCap = 128 << 20

// redactZip rewrites a zip with every UTF-8 text entry redacted. Each
// entry's declared size is checked before it is opened, each is read under
// limit+1 against a lying header, and the whole archive is decompressed
// under zipExpandedCap, so a zip many entries could expand without bound.
func (w *Writer) redactZip(data []byte, limit int64) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("read zip: %w", err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var expanded int64
	for _, f := range zr.File {
		if f.UncompressedSize64 > uint64(limit) { //nolint:gosec // limit is a positive cap
			return nil, fmt.Errorf("zip entry %s: declares %d bytes, over its %d byte cap", f.Name, f.UncompressedSize64, limit)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("zip entry %s: %w", f.Name, err)
		}
		body, err := io.ReadAll(io.LimitReader(rc, limit+1))
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("zip entry %s: %w", f.Name, err)
		}
		if int64(len(body)) > limit {
			return nil, fmt.Errorf("zip entry %s: over its %d byte cap", f.Name, limit)
		}
		expanded += int64(len(body))
		if expanded > zipExpandedCap {
			return nil, fmt.Errorf("zip entries expand over %d bytes", zipExpandedCap)
		}
		if utf8.Valid(body) {
			body = []byte(redact.Redact(string(body), w.secretList()))
		}
		hdr := f.FileHeader
		out, err := zw.CreateHeader(&zip.FileHeader{Name: hdr.Name, Method: hdr.Method, Modified: hdr.Modified})
		if err != nil {
			return nil, fmt.Errorf("zip entry %s: %w", f.Name, err)
		}
		if _, err := out.Write(body); err != nil {
			return nil, fmt.Errorf("zip entry %s: %w", f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("write zip: %w", err)
	}
	return buf.Bytes(), nil
}

// index hashes and sizes the file at rel and appends it, or drops it when
// it is over its kind's cap or the bundle cap.
func (w *Writer) index(rel string, meta Meta, state contract.Redaction) (contract.EvidenceItem, error) {
	f, err := w.root.Open(rel)
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("hash evidence %s: %w", rel, err)
	}
	h := sha256.New()
	size, err := io.Copy(h, f)
	_ = f.Close()
	if err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("hash evidence %s: %w", rel, err)
	}
	w.mu.Lock()
	limit := w.caps.For(meta.Kind)
	switch {
	case size > limit:
	case w.total+size > w.caps.Bundle:
		limit = w.caps.Bundle
	default:
		w.total += size
		item := w.appendItem(rel, meta, state, hex.EncodeToString(h.Sum(nil)), size)
		w.mu.Unlock()
		return item, nil
	}
	w.mu.Unlock()
	if err := w.root.Remove(rel); err != nil {
		return contract.EvidenceItem{}, fmt.Errorf("drop evidence %s: %w", rel, err)
	}
	return contract.EvidenceItem{}, w.drop(rel, size, limit)
}

// indexFailed indexes data whose redaction failed. It may still hold a
// secret, so it is not in the evidence folder: the caller never wrote it or
// removed it. The item names what was captured, is marked failed, and so
// never verifies anything. Over its kind's cap it is dropped, as a kept file
// would be; it takes nothing from the bundle cap.
//
// Its sha256 is the hash of no bytes, never the hash of data. No file is
// kept, so there is nothing to check a sum against, and publishing the hash
// of unredacted bytes would let a reader of the index confirm a guess at the
// secret they hold.
func (w *Writer) indexFailed(rel string, meta Meta, data []byte) (contract.EvidenceItem, error) {
	size := int64(len(data))
	if limit := w.caps.For(meta.Kind); size > limit {
		return contract.EvidenceItem{}, w.drop(rel, size, limit)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.appendItem(rel, meta, contract.RedactionFailed, noBytesSHA256, size), nil
}

// noBytesSHA256 is the SHA-256 of zero bytes: the sum an item carries when
// it has no file.
const noBytesSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// appendItem numbers and appends an item. The caller holds mu.
func (w *Writer) appendItem(rel string, meta Meta, state contract.Redaction, sum string, size int64) contract.EvidenceItem {
	item := contract.EvidenceItem{
		ID:                fmt.Sprintf("ev-%04d", w.next),
		Kind:              meta.Kind,
		Subkind:           meta.Subkind,
		Path:              rel,
		MediaType:         meta.MediaType,
		SHA256:            sum,
		Size:              size,
		CriterionID:       meta.CriterionID,
		Attempt:           meta.Attempt,
		Stage:             meta.Stage,
		CapturedAt:        w.now().UTC(),
		Source:            meta.Source,
		Tool:              meta.Tool,
		Redaction:         state,
		Alt:               meta.Alt,
		Viewport:          meta.Viewport,
		Variant:           meta.Variant,
		Actions:           meta.Actions,
		AfterLastAction:   meta.AfterLastAction,
		RequestsCompleted: meta.RequestsCompleted,
		Outcome:           meta.Outcome,
		PreviewOf:         meta.PreviewOf,
		DurationMS:        meta.DurationMS,
	}
	w.next++
	w.items = append(w.items, item)
	w.unlistDrop(rel)
	return item
}

// unlistDrop forgets a drop at rel once an item there is kept, as when a
// rerun keeps a file the dead process dropped. The caller holds mu.
func (w *Writer) unlistDrop(rel string) {
	w.dropped = slices.DeleteFunc(w.dropped, func(d contract.DroppedEvidence) bool { return d.Path == rel })
}

// Index returns a copy of the index so far.
func (w *Writer) Index() contract.EvidenceIndex {
	w.mu.Lock()
	defer w.mu.Unlock()
	return contract.EvidenceIndex{
		SchemaVersion: "1.0",
		RunKey:        w.runKey,
		CreatedAt:     w.now().UTC(),
		Items:         slices.Clone(w.items),
		Dropped:       slices.Clone(w.dropped),
	}
}

// WriteIndex writes evidence.json.
func (w *Writer) WriteIndex() error {
	idx := w.Index()
	if idx.Items == nil {
		idx.Items = []contract.EvidenceItem{}
	}
	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the evidence index: %w", err)
	}
	if err := w.root.WriteFile(IndexFile, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("write the evidence index: %w", err)
	}
	if err := w.root.Remove(JournalFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the evidence journal: %w", err)
	}
	return nil
}

// RemoveUnindexed removes every file under the evidence folder that the
// index does not list, such as a partial video from an interrupted attempt,
// so nothing unindexed ships. It returns the removed paths.
func (w *Writer) RemoveUnindexed() ([]string, error) {
	w.mu.Lock()
	keep := map[string]bool{IndexFile: true, JournalFile: true}
	for _, it := range w.items {
		keep[it.Path] = true
	}
	w.mu.Unlock()
	var removed []string
	err := fs.WalkDir(w.root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || keep[rel] {
			return nil
		}
		if err := w.root.Remove(rel); err != nil {
			return err //nolint:wrapcheck // os errors name the path
		}
		removed = append(removed, rel)
		return nil
	})
	if err != nil {
		return removed, fmt.Errorf("remove unindexed evidence: %w", err)
	}
	return removed, nil
}

// Read returns an indexed item and its file as written, after redaction. An
// ID the index does not hold is an error.
func (w *Writer) Read(id string) (contract.EvidenceItem, []byte, error) {
	w.mu.Lock()
	i := slices.IndexFunc(w.items, func(it contract.EvidenceItem) bool { return it.ID == id })
	var item contract.EvidenceItem
	if i >= 0 {
		item = w.items[i]
	}
	w.mu.Unlock()
	if i < 0 {
		return contract.EvidenceItem{}, nil, fmt.Errorf("no evidence item %s", id)
	}
	data, err := w.root.ReadFile(item.Path)
	if err != nil {
		return contract.EvidenceItem{}, nil, fmt.Errorf("read evidence %s: %w", id, err)
	}
	return item, data, nil
}
