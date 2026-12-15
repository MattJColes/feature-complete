package browser

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
)

// TraceActions counts the actions in a Playwright trace: the "before"
// events in its trace.trace, one per API call the runner made.
func TraceActions(path string) (int, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return 0, fmt.Errorf("read the trace: %w", err)
	}
	defer func() { _ = z.Close() }()
	for _, f := range z.File {
		if f.Name != "trace.trace" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return 0, fmt.Errorf("read the trace: %w", err)
		}
		defer func() { _ = r.Close() }()
		n := 0
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
		for sc.Scan() {
			var ev struct{ Type string }
			if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Type == "before" {
				n++
			}
		}
		if err := sc.Err(); err != nil {
			return 0, fmt.Errorf("read the trace: %w", err)
		}
		return n, nil
	}
	return 0, errors.New("read the trace: it has no trace.trace")
}
