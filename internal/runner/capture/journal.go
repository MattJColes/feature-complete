package capture

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// JournalFile lists, one JSON line each, the items a finished step
// recorded and every drop, as {"dropped": {...}}. A resumed writer starts
// from it, so evidence from steps that will not run again, such as a stale
// attempt's, stays in the index. An item written but never committed is gone
// on resume, and RemoveUnindexed removes its file. WriteIndex removes the
// journal: it never ships.
const JournalFile = ".journal.jsonl"

// dropLine is a journal line that lists a drop.
type dropLine struct {
	Dropped *contract.DroppedEvidence `json:"dropped"`
}

// load reads the journal a dead process left, checking each file against
// its recorded hash. A crash mid-append can leave a partial last line: the
// bytes after the last newline. They are no record, and the next append
// would join them to its own line, so the journal is cut back to its last
// complete line. A corrupt complete line is still an error.
func (w *Writer) load() error {
	raw, err := w.root.ReadFile(JournalFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the evidence journal: %w", err)
	}
	keep := raw
	if i := bytes.LastIndexByte(raw, '\n'); i >= 0 {
		keep = raw[:i+1]
	} else if len(raw) > 0 {
		// A torn line and nothing else: no complete record.
		keep = nil
	}
	s := bufio.NewScanner(bytes.NewReader(keep))
	s.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for s.Scan() {
		if len(bytes.TrimSpace(s.Bytes())) == 0 {
			continue
		}
		var drop dropLine
		if err := json.Unmarshal(s.Bytes(), &drop); err != nil {
			return fmt.Errorf("read the evidence journal: %w", err)
		}
		if d := drop.Dropped; d != nil {
			if !slices.ContainsFunc(w.dropped, func(x contract.DroppedEvidence) bool { return x.Path == d.Path }) {
				w.dropped = append(w.dropped, *d)
			}
			continue
		}
		var item contract.EvidenceItem
		if err := json.Unmarshal(s.Bytes(), &item); err != nil {
			return fmt.Errorf("read the evidence journal: %w", err)
		}
		if err := w.adopt(item); err != nil {
			return err
		}
		w.journaled[item.ID] = true
	}
	if err := s.Err(); err != nil {
		return fmt.Errorf("read the evidence journal: %w", err)
	}
	if len(keep) == len(raw) {
		return nil
	}
	// Cut the torn tail only after every complete line was read and
	// adopted, and cut in place: a crash during the cut leaves at worst the
	// same torn tail, never a lost or half-written complete record.
	f, err := w.root.OpenFile(JournalFile, os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("cut the evidence journal back to its last complete line: %w", err)
	}
	terr := f.Truncate(int64(len(keep)))
	cerr := f.Close()
	if err := errors.Join(terr, cerr); err != nil {
		return fmt.Errorf("cut the evidence journal back to its last complete line: %w", err)
	}
	return nil
}

// Commit records items as kept, once the step that wrote them is recorded.
// An item this writer indexed must match it. An item it does not hold came
// back from a replayed step whose commit a crash cut off: its file must
// still be there with the recorded hash, and it is indexed under its
// recorded ID.
func (w *Writer) Commit(items []contract.EvidenceItem) error {
	for _, item := range items {
		w.mu.Lock()
		done := w.journaled[item.ID]
		i := slices.IndexFunc(w.items, func(it contract.EvidenceItem) bool { return it.ID == item.ID })
		var held contract.EvidenceItem
		if i >= 0 {
			held = w.items[i]
		}
		w.mu.Unlock()
		switch {
		case i >= 0 && (held.SHA256 != item.SHA256 || held.Path != item.Path):
			return fmt.Errorf("commit %s: it does not match the indexed item %s", item.ID, held.Path)
		case done:
			continue
		case i < 0:
			if err := w.adopt(item); err != nil {
				return err
			}
		}
		if err := w.journal(item); err != nil {
			return err
		}
	}
	return nil
}

// adopt indexes an item recorded by another process, after checking its
// file. An item whose redaction failed has no file to check.
func (w *Writer) adopt(item contract.EvidenceItem) error {
	n, err := idNumber(item.ID)
	if err != nil {
		return fmt.Errorf("adopt %s: %w", item.ID, err)
	}
	if err := checkRel(item.Path); err != nil {
		return fmt.Errorf("adopt %s: %w", item.ID, err)
	}
	if item.Redaction == contract.RedactionFailed {
		return w.adoptChecked(item, n, 0)
	}
	f, err := w.root.Open(item.Path)
	if err != nil {
		return fmt.Errorf("adopt %s: %w", item.ID, err)
	}
	h := sha256.New()
	size, err := io.Copy(h, f)
	_ = f.Close()
	if err != nil {
		return fmt.Errorf("adopt %s: %w", item.ID, err)
	}
	if hex.EncodeToString(h.Sum(nil)) != item.SHA256 || size != item.Size {
		return fmt.Errorf("adopt %s: %s changed after it was recorded", item.ID, item.Path)
	}
	return w.adoptChecked(item, n, size)
}

// adoptChecked indexes an adopted item whose file, if it has one, was
// checked. size is what it adds to the bundle.
func (w *Writer) adoptChecked(item contract.EvidenceItem, n int, size int64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if slices.ContainsFunc(w.items, func(it contract.EvidenceItem) bool { return it.ID == item.ID }) {
		return fmt.Errorf("adopt %s: the ID is already indexed", item.ID)
	}
	w.items = append(w.items, item)
	w.total += size
	w.next = max(w.next, n+1)
	w.unlistDrop(item.Path)
	return nil
}

func (w *Writer) journal(item contract.EvidenceItem) error {
	line, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("commit %s: %w", item.ID, err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.appendJournal(line); err != nil {
		return fmt.Errorf("commit %s: %w", item.ID, err)
	}
	w.journaled[item.ID] = true
	return nil
}

func (w *Writer) journalDrop(d contract.DroppedEvidence) error {
	line, err := json.Marshal(dropLine{Dropped: &d})
	if err != nil {
		return fmt.Errorf("journal the drop of %s: %w", d.Path, err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.appendJournal(line); err != nil {
		return fmt.Errorf("journal the drop of %s: %w", d.Path, err)
	}
	return nil
}

// appendJournal appends one line to the journal and syncs it. The caller
// holds mu.
func (w *Writer) appendJournal(line []byte) error {
	f, err := w.root.OpenFile(JournalFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err //nolint:wrapcheck // the caller names what it journals
	}
	_, err = f.Write(append(line, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err //nolint:wrapcheck // the caller names what it journals
}

func idNumber(id string) (int, error) {
	digits, ok := strings.CutPrefix(id, "ev-")
	if !ok || len(digits) < 4 {
		return 0, fmt.Errorf("%q is not an evidence ID", id)
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%q is not an evidence ID", id)
	}
	return n, nil
}

// RestoreIndex reopens a completed workflow's published index for cleanup.
// A journal takes precedence because a crash can leave a partial index.
func (w *Writer) RestoreIndex() (bool, error) {
	if _, err := w.root.Stat(JournalFile); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("check the evidence journal: %w", err)
	}
	raw, err := w.root.ReadFile(IndexFile)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the evidence index: %w", err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return false, fmt.Errorf("prepare evidence validation: %w", err)
	}
	if err := v.Validate(contract.KindEvidenceIndex, raw); err != nil {
		return false, fmt.Errorf("validate the evidence index: %w", err)
	}
	var idx contract.EvidenceIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		return false, fmt.Errorf("decode the evidence index: %w", err)
	}
	if idx.RunKey != w.runKey {
		return false, errors.New("evidence index belongs to a different run")
	}
	for _, item := range idx.Items {
		if err := w.adopt(item); err != nil {
			return false, err
		}
	}
	w.dropped = idx.Dropped
	return true, nil
}
