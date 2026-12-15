package browser

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// TraceActions counts the actions in a Playwright trace: the "before"
// events in its trace.trace, one per API call the runner made.
func TraceActions(path string) (int, error) {
	n := 0
	err := traceEvents(path, func(line []byte) {
		var ev struct{ Type string }
		if json.Unmarshal(line, &ev) == nil && ev.Type == "before" {
			n++
		}
	})
	return n, err
}

// TracePageErrors lists the uncaught errors a Playwright trace recorded:
// its BrowserContext pageError events, as "Name: message", or the thrown
// value when the page threw something that is not an Error.
func TracePageErrors(path string) ([]string, error) {
	var errs []string
	err := traceEvents(path, func(line []byte) {
		var ev struct {
			Type, Class, Method string
			Params              struct {
				Error struct {
					Error *struct{ Name, Message string }
					Value string
				}
			}
		}
		if json.Unmarshal(line, &ev) != nil || ev.Type != "event" || ev.Class != "BrowserContext" || ev.Method != "pageError" {
			return
		}
		if e := ev.Params.Error.Error; e != nil {
			errs = append(errs, e.Name+": "+e.Message)
			return
		}
		errs = append(errs, ev.Params.Error.Value)
	})
	return errs, err
}

// traceEvents calls fn with each line of the trace's trace.trace.
func traceEvents(path string, fn func([]byte)) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("read the trace: %w", err)
	}
	defer func() { _ = z.Close() }()
	for _, f := range z.File {
		if f.Name != "trace.trace" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return fmt.Errorf("read the trace: %w", err)
		}
		defer func() { _ = r.Close() }()
		return eachLine(r, fn)
	}
	return errors.New("read the trace: it has no trace.trace")
}

func eachLine(r io.Reader, fn func([]byte)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		fn(sc.Bytes())
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read the trace: %w", err)
	}
	return nil
}
