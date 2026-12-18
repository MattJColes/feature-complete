package evidencefacts

import (
	"encoding/json"
	"fmt"
	"io"
)

// FailedRequest is a request to the app that answered 4xx or 5xx.
type FailedRequest struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	Status int    `json:"status"`
}

// harEntry is the part of a HAR entry these readers use.
type harEntry struct {
	Request  struct{ Method, URL string }
	Response struct{ Status int }
}

// HARServerErrors lists the requests in a HAR zip that the app answered
// with a 5xx: responses from an origin the lock allows, so only the sandbox
// app. A request the lock refused never got a response to count.
func HARServerErrors(r io.Reader, limit int64, allows func(string) bool) ([]FailedRequest, error) {
	entries, err := harEntries(r, limit)
	if err != nil {
		return nil, err
	}
	var failed []FailedRequest
	for _, e := range entries {
		if e.Response.Status >= 500 && allows(e.Request.URL) {
			failed = append(failed, FailedRequest{Method: e.Request.Method, URL: e.Request.URL, Status: e.Response.Status})
		}
	}
	return failed, nil
}

// HARRequestsCompleted counts the requests in a HAR zip that the sandbox
// app answered: a response with a status, from an origin the lock allows.
// An aborted or refused request has no status and does not count.
func HARRequestsCompleted(r io.Reader, limit int64, allows func(string) bool) (int, error) {
	entries, err := harEntries(r, limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if e.Response.Status > 0 && allows(e.Request.URL) {
			n++
		}
	}
	return n, nil
}

func harEntries(r io.Reader, limit int64) ([]harEntry, error) {
	data, err := member(r, limit, ".har")
	if err != nil {
		return nil, err
	}
	var har struct{ Log struct{ Entries []harEntry } }
	if err := json.Unmarshal(data, &har); err != nil {
		return nil, fmt.Errorf("read HAR: %w", err)
	}
	return har.Log.Entries, nil
}
