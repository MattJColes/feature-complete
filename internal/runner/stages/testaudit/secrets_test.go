package testaudit_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

// seeded is a test user's password as the sandbox seeds it. It has no
// shape the pattern rules know, so only the run's known secrets catch it.
const seeded = "violet-otter-quartz-91"

// The test audit redacts the test output, the test source it sends the
// model and what the model says back with the run's known secrets before
// any of it reaches a model message, a finding or an evidence file.
func TestTheTestAuditRedactsTheRunsKnownSecrets(t *testing.T) {
	for name, edit := range map[string]func(s *stage){
		"a failing test in the output": func(s *stage) {
			s.head.runs[0] = sandbox.TestRun{Exit: 1, Output: []byte(strings.Replace(headOut,
				`{"Action":"pass","Package":"m","Test":"TestOld"}`,
				`{"Action":"output","Package":"m","Test":"TestOld_`+seeded+`","Output":"login with `+seeded+` failed\n"}
{"Action":"fail","Package":"m","Test":"TestOld_`+seeded+`"}`, 1))}
		},
		"the test source and the model's reply": func(s *stage) {
			src := "package x\nimport \"testing\"\nfunc TestOld(t *testing.T) {}\nfunc TestA(t *testing.T) {}\n\n" +
				"func TestB(t *testing.T) { login(\"" + seeded + "\") }\n\nfunc TestC(t *testing.T) {}\n\n"
			if err := os.WriteFile(filepath.Join(s.deps.HeadDir, "x_test.go"), []byte(src), 0o600); err != nil {
				panic(err)
			}
			s.model.replies[0] = strings.Replace(s.model.replies[0], "It mocks the exporter.", "It logs in with "+seeded+".", 1)
		},
		"an edited and a deleted test in the forward check": func(s *stage) {
			// A Go name cannot hold a hyphen, so the name carries the
			// secret as an identifier, known to the run as well.
			s.deps.Evidence.AddSecrets(strings.ReplaceAll(seeded, "-", "_"))
			gone := "TestGone_" + strings.ReplaceAll(seeded, "-", "_")
			s.deps.BaseDir = writeTree(t, map[string]string{
				"go.mod": "module m\n",
				"x.go":   "package x // base\n",
				"x_test.go": "package x\nimport \"testing\"\nfunc TestB(t *testing.T) { login(\"" + seeded + "\") }\n\n" +
					"func " + gone + "(t *testing.T) {}\n",
			})
			s.revert.runs = append(s.revert.runs, sandbox.TestRun{Exit: 1, Output: []byte(
				`{"Action":"fail","Package":"m","Test":"TestB"}` + "\n" +
					`{"Action":"fail","Package":"m","Test":"` + gone + `"}` + "\n")})
			s.model.replies = append([]string{`{"tests": [{"id": "x_test.go::TestB", "criteria": [], "reason": "It logs in with ` + seeded + `."}]}`}, s.model.replies...)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			dir := t.TempDir()
			w, err := capture.NewWriter(dir, "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.Close() })
			w.AddSecrets(seeded)
			s.deps.Evidence = w
			edit(s)

			out, err := testaudit.Audit(t.Context(), s.deps)
			if err != nil {
				t.Fatal(err)
			}
			for _, req := range s.model.requests {
				for _, m := range req.Messages {
					if strings.Contains(m.Text, seeded) {
						t.Errorf("the seeded password reached the model:\n%s", m.Text)
					}
				}
			}
			for _, f := range out.Findings {
				if strings.Contains(f.Title+f.Body, seeded) {
					t.Errorf("the seeded password reached finding %q: %s", f.Title, f.Body)
				}
			}
			tests := out.Tests
			if rc := tests.RevertCheck; rc != nil && strings.Contains(rc.SkippedReason+strings.Join(rc.PassWithoutChange, " "), seeded) {
				t.Errorf("the seeded password reached the revert check: %+v", rc)
			}
			if fc := tests.ForwardCheck; fc != nil && strings.Contains(fmt.Sprint(*fc), strings.ReplaceAll(seeded, "-", "_")) {
				t.Errorf("the seeded password reached the forward check: %+v", fc)
			}
			noFileHolds(t, dir, seeded)
			noFileHolds(t, dir, strings.ReplaceAll(seeded, "-", "_"))
		})
	}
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
