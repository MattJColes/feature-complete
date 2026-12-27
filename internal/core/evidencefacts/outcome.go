package evidencefacts

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	strict "sigs.k8s.io/json"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencelimits"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// ObservationKind names the evidence subkind fixed before the attempt.
type ObservationKind string

// Supported observations for an outcome check.
const (
	ExchangeKind   ObservationKind = "exchange"
	SnapshotKind   ObservationKind = "aria_snapshot"
	PropertyKind   ObservationKind = "browser_property"
	TranscriptKind ObservationKind = "transcript"
)

// Expectation describes an outcome before there is a target evidence ID.
type Expectation struct {
	Kind      ObservationKind
	Assertion Assertion
}

// VerifyOutcome checks the criterion's predeclared observation against
// measured evidence. Both verdict stages read from a confined evidence root.
func VerifyOutcome(root *os.Root, c contract.Criterion, window contract.AttemptWindow, baseURL string, valid []contract.EvidenceItem) (bool, error) {
	e := c.Expected
	if e == nil || e.Kind == "unsupported" {
		return false, nil
	}
	want := Expectation{
		Kind:      ObservationKind(e.Kind),
		Assertion: Assertion{Contains: e.Contains, Absent: e.Absent, Status: e.Status, Equals: e.Equals, PageURL: e.PageURL},
	}
	return want.Verify(c, window, baseURL, valid, func(it contract.EvidenceItem) ([]byte, error) {
		f, err := root.Open(filepath.FromSlash(it.Path))
		if err != nil {
			return nil, fmt.Errorf("open observation: %w", err)
		}
		defer f.Close()
		return bounded(f, it.Size)
	})
}

// Verify replays saved checks inside the deciding attempt. Missing proof is
// inconclusive. A malformed record or a contradiction is an artifact error.
// The caller supplies a bounded reader rooted in the evidence directory.
func (want Expectation) Verify(c contract.Criterion, window contract.AttemptWindow, baseURL string, items []contract.EvidenceItem, read func(contract.EvidenceItem) ([]byte, error)) (bool, error) {
	if c.ID == "" || window.Number < 1 || want.Assertion.EvidenceID != "" {
		return false, nil
	}
	byID := make(map[string]contract.EvidenceItem, len(items))
	for _, it := range items {
		if _, seen := byID[it.ID]; seen || it.ID == "" {
			return false, fmt.Errorf("missing or duplicate evidence ID")
		}
		byID[it.ID] = it
	}
	valid := func(it contract.EvidenceItem) bool {
		return it.Stage == contract.StageExercise && it.Source == "tool" && it.CriterionID == c.ID && it.Attempt == window.Number &&
			!it.CapturedAt.Before(window.StartedAt) && !it.CapturedAt.After(window.FinishedAt) &&
			(it.Redaction == contract.RedactionApplied || it.Redaction == contract.RedactionNotNeeded)
	}
	proven := false
	for _, it := range items {
		if !valid(it) || it.Kind != contract.EvidenceCheck || it.Tool != "check" || it.MediaType != "application/json" {
			continue
		}
		raw, err := proofBytes(it, read)
		if err != nil {
			return false, err
		}
		var record CheckRecord
		if err := strictRecord(raw, &record); err != nil {
			return false, fmt.Errorf("read check %s: %w", it.ID, err)
		}
		// C2 handles failed checks even if their target was dropped.
		if record.Outcome == "fail" && it.Outcome == "fail" {
			continue
		}
		if record.Of == "" || record.Of != record.Asserted.EvidenceID || record.Outcome != it.Outcome || it.Outcome != "pass" {
			return false, fmt.Errorf("inconsistent check %s", it.ID)
		}
		target := byID[record.Of]
		if !valid(target) || target.CapturedAt.After(it.CapturedAt) || !matchesObservation(target, c.Surface) {
			continue
		}
		data, err := proofBytes(target, read)
		if err != nil {
			return false, err
		}
		observed, err := observedOutput(target, data, record.Asserted, c.Expected, baseURL)
		if err != nil {
			return false, fmt.Errorf("read target %s: %w", target.ID, err)
		}
		replay, err := record.Asserted.Evaluate(target, data, c.Surface, baseURL)
		if err != nil {
			return false, fmt.Errorf("replay check %s: %w", it.ID, err)
		}
		if replay.Outcome != record.Outcome {
			return false, fmt.Errorf("check %s disagrees with its target", it.ID)
		}
		expected := want.Assertion
		expected.EvidenceID = target.ID
		if observed && target.Subkind == string(want.Kind) && !expected.redacted() && reflect.DeepEqual(expected, record.Asserted) {
			// A match in a marker is inconclusive, not a failed live check.
			visible, err := expected.evaluate(target, data, c.Surface, baseURL, containsVisible)
			if err != nil {
				return false, fmt.Errorf("replay visible output %s: %w", it.ID, err)
			}
			proven = proven || visible.Outcome == "pass"
		}
	}
	return proven, nil
}

func matchesObservation(it contract.EvidenceItem, surface contract.Surface) bool {
	switch ObservationKind(it.Subkind) {
	case ExchangeKind:
		return surface == contract.SurfaceAPI && it.Kind == contract.EvidenceNetwork && it.Tool == "http" && it.MediaType == "application/json" && it.RequestsCompleted != nil && *it.RequestsCompleted == 1
	case PropertyKind:
		return surface == contract.SurfaceUI && it.Kind == contract.EvidenceLog && it.Tool == "browser" && it.MediaType == "application/json"
	case SnapshotKind:
		return surface == contract.SurfaceUI && it.Kind == contract.EvidenceLog && it.Tool == "browser" && it.MediaType == "text/plain"
	case TranscriptKind:
		return surface == contract.SurfaceCLI && it.Kind == contract.EvidenceLog && it.Tool == "shell" && it.MediaType == "text/plain"
	}
	return false
}

func proofBytes(it contract.EvidenceItem, read func(contract.EvidenceItem) ([]byte, error)) ([]byte, error) {
	if it.Size <= 0 || it.Size > evidencelimits.DefaultCaps().For(it.Kind) {
		return nil, fmt.Errorf("invalid evidence size for %s", it.ID)
	}
	b, err := read(it)
	if err != nil {
		return nil, fmt.Errorf("read evidence %s: %w", it.ID, err)
	}
	if int64(len(b)) != it.Size || fmt.Sprintf("%x", sha256.Sum256(b)) != it.SHA256 || !utf8.Valid(b) {
		return nil, fmt.Errorf("invalid evidence bytes for %s", it.ID)
	}
	return b, nil
}

func strictRecord(raw []byte, dst any) error {
	problems, err := strict.UnmarshalStrict(raw, dst)
	if err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("duplicate or unknown JSON field")
	}
	return nil
}

func (a Assertion) redacted() bool {
	for _, value := range []string{a.Absent, a.Contains, a.PageURL} {
		if strings.Contains(value, redact.Placeholder) {
			return true
		}
	}
	return a.Equals != nil && strings.Contains(*a.Equals, redact.Placeholder) ||
		a.Header != nil && strings.Contains(a.Header.Contains, redact.Placeholder)
}

// A check can agree with the recorded bytes without proving the result.
func observedOutput(it contract.EvidenceItem, data []byte, a Assertion, expected *contract.Expectation, baseURL string) (bool, error) {
	switch ObservationKind(it.Subkind) {
	case ExchangeKind:
		var ex struct {
			Request  ExchangeRequest `json:"request"`
			Response struct {
				ExchangeResponse
				Body *string `json:"body"`
			} `json:"response"`
		}
		if err := strictRecord(data, &ex); err != nil {
			return false, err
		}
		if ex.Request.URL == "" || ex.Request.Method == "" || ex.Response.Status < 100 || ex.Response.Status > 599 || ex.Response.Body == nil {
			return false, fmt.Errorf("incomplete exchange")
		}
		if expected == nil || expected.Method != ex.Request.Method || baseURL == "" ||
			!strings.HasPrefix(expected.Path, "/") || strings.Contains(expected.Path, redact.Placeholder) ||
			strings.TrimRight(baseURL, "/")+expected.Path != ex.Request.URL {
			return false, nil
		}
		if a.Status == nil && (ex.Response.Status < 200 || ex.Response.Status >= 300) {
			return false, nil
		}
		for key := range ex.Response.Headers {
			if key != strings.ToLower(key) {
				return false, fmt.Errorf("non-canonical response header")
			}
		}
		return a.Absent == "" || (!ex.Response.BodyTruncated && !strings.Contains(*ex.Response.Body, redact.Placeholder)), nil
	case PropertyKind:
		var obs struct {
			Observation
			Value json.RawMessage `json:"value"`
		}
		if err := strictRecord(data, &obs); err != nil {
			return false, err
		}
		if expected != nil && (expected.Property != obs.Property || expected.Role != obs.Role || expected.Name != obs.Name) {
			return false, nil
		}
		if obs.Property == "" || obs.Value == nil {
			return false, fmt.Errorf("incomplete browser property")
		}
	case TranscriptKind:
		body, exit, err := transcriptOutput(data)
		if err != nil {
			return false, err
		}
		wantExit := 0
		if expected != nil {
			wantExit = expected.ExitCode
		}
		data = body
		if exit != wantExit {
			return false, nil
		}
	}
	return a.Absent == "" || !bytes.Contains(data, []byte(redact.Placeholder)), nil
}

// The shell tool escapes newlines in the command. Only the last exit
// marker is metadata, since the program can print its own markers.
func transcriptOutput(data []byte) ([]byte, int, error) {
	command, body, found := bytes.Cut(data, []byte("\n"))
	end := bytes.LastIndex(body, []byte("\n[exit "))
	if !found || !bytes.HasPrefix(command, []byte("$ ")) || end < 0 || !bytes.HasSuffix(body, []byte("]\n")) {
		return nil, 0, fmt.Errorf("incomplete shell transcript")
	}
	exit, err := strconv.Atoi(string(body[end+len("\n[exit ") : len(body)-2]))
	if err != nil || exit < 0 || exit > 255 {
		return nil, 0, fmt.Errorf("invalid shell exit")
	}
	return body[:end], exit, nil
}

// SupportsObservation checks that a fresh outcome belongs to the edited surface.
func SupportsObservation(surface contract.Surface, e *contract.Expectation) bool {
	if e == nil {
		return false
	}
	switch ObservationKind(e.Kind) {
	case ExchangeKind:
		return surface == contract.SurfaceAPI
	case PropertyKind, SnapshotKind:
		return surface == contract.SurfaceUI
	case TranscriptKind:
		return surface == contract.SurfaceCLI
	default:
		return false
	}
}
