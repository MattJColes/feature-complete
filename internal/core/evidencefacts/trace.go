package evidencefacts

import (
	"bytes"
	"encoding/json"
	"io"
)

// TraceActions counts the actions in a Playwright trace: the "before"
// events in its trace.trace, one per API call the runner made.
func TraceActions(r io.Reader, limit int64) (int, error) {
	n := 0
	err := traceEvents(r, limit, func(line []byte) {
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
func TracePageErrors(r io.Reader, limit int64) ([]string, error) {
	var errs []string
	err := traceEvents(r, limit, func(line []byte) {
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

func traceEvents(r io.Reader, limit int64, fn func([]byte)) error {
	data, err := member(r, limit, "trace.trace")
	if err != nil {
		return err
	}
	for line := range bytes.Lines(data) {
		fn(line)
	}
	return nil
}
