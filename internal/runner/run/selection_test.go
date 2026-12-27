package run_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

func (wd *world) evidenceRoot() *os.Root {
	wd.t.Helper()
	root, err := os.OpenRoot(filepath.Join(wd.req.Workspace.Dir, "evidence"))
	if err != nil {
		wd.t.Fatal(err)
	}
	wd.t.Cleanup(func() { _ = root.Close() })
	return root
}

// Start with an independent run so the child gets only the first criterion's
// cited files, not a previous writer, journal or recorded steps.
func selectionFixture(t *testing.T) (*world, *run.Selection) {
	t.Helper()
	parent := newWorld(t)
	res, err := parent.run(&fake{criteria: 2, sweepEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	child := newWorld(t)
	src, dst := parent.evidenceRoot(), child.evidenceRoot()
	sel := &run.Selection{Numbers: []int{2}, Retained: res.Criteria[:1]}
	for _, it := range parent.w.Index().Items {
		if !slices.Contains(sel.Retained[0].EvidenceIDs, it.ID) {
			continue
		}
		raw, err := src.ReadFile(it.Path)
		if err != nil {
			t.Fatal(err)
		}
		path := it.Path
		if err := dst.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := dst.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		sel.Items = append(sel.Items, it)
	}
	if len(sel.Items) != 2 {
		t.Fatalf("expected exchange and check, got %v", sel.Items)
	}
	return child, sel
}

func (wd *world) selected(f *fake, sel *run.Selection) (contract.Result, error) {
	f.t, f.w, f.criteria = wd.t, wd.w, 2
	r := run.New(run.Deps{Request: wd.req, Stages: f, Events: wd.stream, Evidence: wd.w, RunnerVersion: "0.1.0-test", Selection: sel})
	return r.Run(wd.t.Context(), runtime.NewMemory(r.Workflows()))
}

func TestSelectionExercisesOnlyChosenCriterionAndRechecksBoth(t *testing.T) {
	child, sel := selectionFixture(t)
	prior := sel.Retained[0]
	sel.Retained[0].Status = contract.StatusUnverified
	f := &fake{sweepEvidence: true}
	res, err := child.selected(f, sel)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.attempts, []string{"ac-2/1@box-1"}) || !slices.Equal(f.given, []int{2, 2}) {
		t.Fatalf("attempts %v, sweep and audit %v", f.attempts, f.given)
	}
	if len(res.Criteria) != 2 || !reflect.DeepEqual(res.Criteria[0], prior) || res.Criteria[1].Status != contract.StatusVerified || res.Verdict != contract.VerdictVerified {
		t.Fatalf("unexpected result: %+v", res)
	}
	if *res.Usage.ModelCalls != 5 {
		t.Fatalf("model calls %d, want 5 for child alone", *res.Usage.ModelCalls)
	}
}

func TestSelectionReplaysOutcomeAgainstRetainedExchange(t *testing.T) {
	child, sel := selectionFixture(t)
	it := &sel.Items[0]
	path := it.Path
	dst := child.evidenceRoot()
	raw, err := dst.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte(`"status":200`), []byte(`"status":201`), 1)
	if err := dst.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	it.SHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
	_, err = child.selected(&fake{}, sel)
	if err == nil || !strings.Contains(err.Error(), "disagrees with its target") {
		t.Fatalf("wanted a rejected stale check, got %v", err)
	}
}

func TestSelectionRejectsInconsistentInputsBeforeBoot(t *testing.T) {
	for name, mutate := range map[string]func(*run.Selection){
		"empty":           func(s *run.Selection) { s.Numbers = nil },
		"duplicate":       func(s *run.Selection) { s.Numbers = []int{2, 2} },
		"unknown":         func(s *run.Selection) { s.Numbers = []int{3} },
		"overlap":         func(s *run.Selection) { s.Numbers = []int{1, 2} },
		"missing":         func(s *run.Selection) { s.Retained = nil },
		"identity":        func(s *run.Selection) { s.Retained[0].Criterion.Then = "another outcome" },
		"expected":        func(s *run.Selection) { s.Retained[0].Criterion.Expected.Status = new(201) },
		"window":          func(s *run.Selection) { s.Retained[0].AttemptWindows = nil },
		"number":          func(s *run.Selection) { s.Retained[0].Attempts++ },
		"time":            func(s *run.Selection) { s.Items[0].CapturedAt = s.Retained[0].AttemptWindows[0].StartedAt.Add(-1) },
		"wrong criterion": func(s *run.Selection) { s.Items[0].CriterionID = "ac-2" },
		"missing file":    func(s *run.Selection) { s.Items[0].Path += ".missing" },
		"missing item":    func(s *run.Selection) { s.Items = s.Items[1:] },
		"missing proof":   func(s *run.Selection) { s.Retained[0].EvidenceIDs = nil; s.Items = nil },
		"model item":      func(s *run.Selection) { s.Items[0].Source = "model" },
		"unusable item":   func(s *run.Selection) { s.Items[0].Redaction = contract.RedactionFailed },
		"duplicate item":  func(s *run.Selection) { s.Items = append(s.Items, s.Items[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			child, sel := selectionFixture(t)
			mutate(sel)
			f := &fake{}
			if _, err := child.selected(f, sel); err == nil || f.booted {
				t.Fatalf("error %v, booted %t", err, f.booted)
			}
		})
	}
}
