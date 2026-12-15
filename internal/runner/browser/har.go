package browser

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
)

// maxHAR caps the HAR file read from an attempt's zip; a longer one is cut
// and fails to parse. A default to tune: the bodies sit in their own files,
// so the log itself stays small.
const maxHAR = 64 << 20

// harEntry is the part of a HAR entry these readers use.
type harEntry struct {
	Request  struct{ Method, URL string }
	Response struct{ Status int }
}

// HARServerErrors lists the requests in a HAR zip that the app answered
// with a 5xx: responses from an origin the lock allows, so only the sandbox
// app. A request the lock refused never got a response to count.
func HARServerErrors(zipPath string, lock *Lock) ([]FailedRequest, error) {
	entries, err := harEntries(zipPath)
	if err != nil {
		return nil, err
	}
	var failed []FailedRequest
	for _, e := range entries {
		if e.Response.Status >= 500 && lock.Allows(e.Request.URL) {
			failed = append(failed, FailedRequest{Method: e.Request.Method, URL: e.Request.URL, Status: e.Response.Status})
		}
	}
	return failed, nil
}

// HARRequestsCompleted counts the requests in a HAR zip that the sandbox
// app answered: a response with a status, from an origin the lock allows.
// An aborted or refused request has no status and does not count.
func HARRequestsCompleted(zipPath string, lock *Lock) (int, error) {
	entries, err := harEntries(zipPath)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if e.Response.Status > 0 && lock.Allows(e.Request.URL) {
			n++
		}
	}
	return n, nil
}

// harEntries reads the entries of the .har file in a HAR zip.
func harEntries(zipPath string) ([]harEntry, error) {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("read the HAR: %w", err)
	}
	defer func() { _ = z.Close() }()
	for _, f := range z.File {
		if path.Ext(f.Name) != ".har" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("read the HAR: %w", err)
		}
		defer func() { _ = r.Close() }()
		var har struct {
			Log struct{ Entries []harEntry }
		}
		if err := json.NewDecoder(io.LimitReader(r, maxHAR)).Decode(&har); err != nil {
			return nil, fmt.Errorf("read the HAR %s: %w", f.Name, err)
		}
		return har.Log.Entries, nil
	}
	return nil, errors.New("read the HAR: the zip has no .har file")
}
