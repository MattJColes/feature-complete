package sweep_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/stages/sweep"
)

// seeded is a test user's password as the sandbox seeds it. It has no
// shape the pattern rules know, so only the run's known secrets catch it.
const seeded = "violet-otter-quartz-91"

// The sweep redacts what the app's server logged, and what the model wrote
// about a visual change, with the run's known secrets before either reaches
// a finding, a model message or an evidence file.
func TestTheSweepRedactsTheRunsKnownSecrets(t *testing.T) {
	for name, tc := range map[string]struct {
		paths []string
		// noPages leaves the browser's pages clean, so a log line is its
		// own finding rather than joining a 5xx.
		noPages bool
	}{
		"a log line joined to a 5xx": {paths: []string{"/api/summary"}},
		"a log line of its own":      {paths: []string{"/reports"}, noPages: true},
	} {
		t.Run(name, func(t *testing.T) {
			deps, fb, logs := newSweep(t)
			dir := t.TempDir()
			w, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			w.AddSecrets(seeded)
			deps.Evidence = w
			if tc.noPages {
				fb.pages = nil
			}
			deps.Logs = func(ctx context.Context, since time.Time) (string, error) {
				logs.add("2026-12-15T05:00:03Z error: login failed for admin with password " + seeded)
				return logs.Logs(ctx, since)
			}
			out, err := sweep.Run(t.Context(), deps, tc.paths)
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Findings) == 0 {
				t.Fatal("the server log raised no finding")
			}
			for _, f := range out.Findings {
				if strings.Contains(f.Title+f.Body, seeded) {
					t.Errorf("the seeded password reached finding %q:\n%s", f.Title, f.Body)
				}
			}
			noFileHolds(t, dir, seeded)
		})
	}

	t.Run("a visual judgement", func(t *testing.T) {
		ch, w := changeOf(t)
		w.AddSecrets(seeded)
		criteria := judgeCriteria()
		criteria[0].Then = "the banner shows " + seeded
		m := &judgeModel{replies: []string{`{"explained": false, "criteria": [], "reasoning": "The banner now reads ` + seeded + `."}`}}
		findings, _, err := sweep.Judge(t.Context(), sweep.JudgeDeps{Model: m, ModelName: "main", Criteria: criteria, Evidence: w}, []sweep.Change{ch})
		if err != nil {
			t.Fatal(err)
		}
		if len(m.requests) != 1 || strings.Contains(m.requests[0].Messages[0].Text, seeded) {
			t.Errorf("the seeded password reached the model:\n%v", m.requests)
		}
		if len(findings) != 1 || strings.Contains(findings[0].Body, seeded) {
			t.Errorf("the seeded password reached the finding: %+v", findings)
		}
	})
}

// noFileHolds fails if any file under dir contains s.
func noFileHolds(t *testing.T, dir, s string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // a test's own temp folder
		if err != nil {
			return err
		}
		if strings.Contains(string(data), s) {
			t.Errorf("%s holds the secret", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
