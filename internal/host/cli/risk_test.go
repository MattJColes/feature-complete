package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

const riskHead = "1111111111111111111111111111111111111111"

type fakeNotes []forge.Note

func (f fakeNotes) RiskNotes(context.Context) ([]forge.Note, error) { return f, nil }

type failingNotes struct{ err error }

func (f failingNotes) RiskNotes(context.Context) ([]forge.Note, error) { return nil, f.err }

func lgtmaybeNote(author, risk string) forge.Note {
	return forge.Note{Author: author, At: time.Now(),
		Body: "summary\n<!-- lgtmaybe-reviewed:" + riskHead + " -->\n<!-- lgtmaybe-risk:" + risk + " -->"}
}

func TestTheRequestCarriesTheRiskTheForgeHolds(t *testing.T) {
	pr := &forge.PRContext{Head: contract.Revision{SHA: riskHead}}
	m := &contract.Manifest{Tests: &contract.TestsConfig{Command: "make test"}}
	r := &run{pr: pr, marker: fakeNotes{lgtmaybeNote("lgtmaybe[bot]", "high")}}
	got, err := r.readRisk(t.Context(), m)
	if err != nil || got == nil || got.Level != contract.RiskHigh || got.Source != contract.RiskSourceComment {
		t.Fatalf("risk = %+v, %v, want high from a comment", got, err)
	}

	// The base branch manifest names another author: only that one counts.
	m.Tests.Mutation = &contract.MutationConfig{LgtmaybeAuthor: "github-actions[bot]"}
	if got, err := r.readRisk(t.Context(), m); err != nil || got.Level != contract.RiskUnknown {
		t.Errorf("the default author was read: %+v, %v", got, err)
	}
	r.marker = fakeNotes{lgtmaybeNote("github-actions[bot]", "critical")}
	if got, err := r.readRisk(t.Context(), m); err != nil || got.Level != contract.RiskCritical {
		t.Errorf("the named author was not read: %+v, %v", got, err)
	}

	// No forge, as for a local run: unknown, from nowhere.
	r.marker = nil
	if got, err := r.readRisk(t.Context(), m); err != nil || got.Level != contract.RiskUnknown || got.Source != contract.RiskSourceNone {
		t.Errorf("a run with no forge read %+v, %v", got, err)
	}
}

// A forge that fails to answer stops the run: sending unknown instead would
// skip the mutation check without saying why.
func TestAFailedRiskReadStopsTheRequest(t *testing.T) {
	cause := errors.New("reviews: 502 Bad Gateway")
	r := &run{pr: &forge.PRContext{Head: contract.Revision{SHA: riskHead}}, marker: failingNotes{cause}}
	got, err := r.readRisk(t.Context(), &contract.Manifest{})
	if !errors.Is(err, cause) || got != nil {
		t.Fatalf("readRisk = %+v, %v, want the forge's error", got, err)
	}
}

// lgtmaybe rates the head after a run: the run with the old level is not
// reused.
func TestARunWithAnotherRiskLevelIsNotReused(t *testing.T) {
	t.Run("a request that names its risk", func(t *testing.T) {
		checkRiskReuse(t, &contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone})
	})
	// A request from before contract 4.3 has no risk, which reads as unknown.
	t.Run("a request from before the risk field", func(t *testing.T) {
		checkRiskReuse(t, nil)
	})
}

// checkRiskReuse writes a finished run whose request carries lastRisk, then
// checks a request with unknown risk reuses it and one with high does not.
func checkRiskReuse(t *testing.T, lastRisk *contract.Risk) {
	t.Helper()
	dir := t.TempDir()
	model := &contract.ModelChoice{Provider: "anthropic", Model: "claude-sonnet-5-5"}
	last := contract.Request{ContractVersion: contract.Version, RunKey: "fc/1/k", Base: contract.Revision{SHA: "base"}, ManifestSource: "base", Model: model,
		Risk: lastRisk}
	raw, err := json.Marshal(last)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{requestFile: raw, launch.ResultFile: []byte("{}")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var progress bytes.Buffer
	r := &run{dir: dir, key: "fc/1/k", pr: &forge.PRContext{Base: contract.Revision{SHA: "base"}}, progress: &progress}

	same := contract.Request{Model: model, Risk: &contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone}}
	if err := r.checkLast(dir, same, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, launch.ResultFile)); err != nil || progress.Len() != 0 {
		t.Fatalf("the same risk level discarded the run: %v\n%s", err, progress.String())
	}

	rated := contract.Request{Model: model, Risk: &contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}}
	if err := r.checkLast(dir, rated, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, launch.ResultFile)); !os.IsNotExist(err) || !strings.Contains(progress.String(), "risk unknown, not high") {
		t.Fatalf("a new risk level reused the run: %v\n%s", err, progress.String())
	}
}

func TestALocalRunSendsAnUnknownRisk(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	if out := fcx(t, "verify"); out.code != 0 {
		t.Fatalf("exit %d\n%s", out.code, out.stderr)
	}
	req := readRequest(t, runDir(t, root))
	if req.Risk == nil || req.Risk.Level != contract.RiskUnknown || req.Risk.Source != contract.RiskSourceNone {
		t.Fatalf("risk = %+v, want unknown from nowhere", req.Risk)
	}
}
