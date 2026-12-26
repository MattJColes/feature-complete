package verdict

import (
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// at is sec seconds after 09:00 on the sample run's day.
func at(sec int) time.Time {
	return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second)
}

func intp(n int) *int    { return &n }
func boolp(b bool) *bool { return &b }

// window is attempt 1 of a criterion, from second 10 to second 60.
func window() []Attempt { return []Attempt{{Number: 1, Start: at(10), End: at(60)}} }

// item is a valid, tool-captured evidence item for ac-1, attempt 1, captured
// at second 30, whose file on disk matches the index.
func item(id string, kind contract.EvidenceKind) contract.EvidenceItem {
	return contract.EvidenceItem{
		ID:          id,
		Kind:        kind,
		Path:        "ac-1/a1/" + id,
		SHA256:      "sha-" + id,
		Size:        100,
		CriterionID: "ac-1",
		Attempt:     1,
		Stage:       contract.StageExercise,
		CapturedAt:  at(30),
		Source:      "tool",
		Redaction:   contract.RedactionApplied,
	}
}

func photo(id string) contract.EvidenceItem {
	i := item(id, contract.EvidencePhoto)
	i.AfterLastAction = boolp(true)
	return i
}

func video(id string) contract.EvidenceItem {
	i := item(id, contract.EvidenceVideo)
	i.Actions = intp(2)
	return i
}

func network(id string) contract.EvidenceItem {
	i := item(id, contract.EvidenceNetwork)
	i.Subkind = "exchange"
	i.RequestsCompleted = intp(1)
	return i
}

func check(id, outcome string) contract.EvidenceItem {
	i := item(id, contract.EvidenceCheck)
	i.Outcome = outcome
	return i
}

// index lists items and records each file on disk as matching it.
func index(items ...contract.EvidenceItem) Index {
	idx := Index{Items: items, Files: map[string]File{}}
	for _, i := range items {
		idx.Files[i.Path] = File{SHA256: i.SHA256, Size: i.Size}
	}
	return idx
}

func criterion(s contract.Surface) contract.Criterion {
	return contract.Criterion{ID: "ac-1", Number: 1, Surface: s}
}

func TestValidEvidence(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(*contract.EvidenceItem, *Index)
		valid bool
	}{
		{"a tool item inside the window counts", func(*contract.EvidenceItem, *Index) {}, true},
		{"at the window's start counts", func(i *contract.EvidenceItem, _ *Index) { i.CapturedAt = at(10) }, true},
		{"at the window's end counts", func(i *contract.EvidenceItem, _ *Index) { i.CapturedAt = at(60) }, true},
		{"redaction not needed counts", func(i *contract.EvidenceItem, _ *Index) { i.Redaction = contract.RedactionNotNeeded }, true},
		{"another criterion's item does not count", func(i *contract.EvidenceItem, _ *Index) { i.CriterionID = "ac-2" }, false},
		{"a run-level item does not count", func(i *contract.EvidenceItem, _ *Index) { i.CriterionID = "" }, false},
		{"a model-sourced item never counts", func(i *contract.EvidenceItem, _ *Index) { i.Source = "model" }, false},
		{"a failed redaction does not count", func(i *contract.EvidenceItem, _ *Index) { i.Redaction = contract.RedactionFailed }, false},
		{"an unknown redaction state does not count", func(i *contract.EvidenceItem, _ *Index) { i.Redaction = "" }, false},
		{"a photo before the attempt window does not count", func(i *contract.EvidenceItem, _ *Index) { i.CapturedAt = at(9) }, false},
		{"an item after the attempt window does not count", func(i *contract.EvidenceItem, _ *Index) { i.CapturedAt = at(61) }, false},
		{"an item from an attempt that never ran does not count", func(i *contract.EvidenceItem, _ *Index) { i.Attempt = 2 }, false},
		{"an item with no attempt does not count", func(i *contract.EvidenceItem, _ *Index) { i.Attempt = 0 }, false},
		{"a file whose hash differs does not count", func(i *contract.EvidenceItem, x *Index) {
			x.Files[i.Path] = File{SHA256: "tampered", Size: i.Size}
		}, false},
		{"a file whose size differs does not count", func(i *contract.EvidenceItem, x *Index) {
			x.Files[i.Path] = File{SHA256: i.SHA256, Size: i.Size + 1}
		}, false},
		{"a missing file does not count", func(i *contract.EvidenceItem, x *Index) { delete(x.Files, i.Path) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := photo("ev-1")
			idx := index(p)
			c.edit(&p, &idx)
			idx.Items = []contract.EvidenceItem{p}
			got := ValidEvidence(criterion(contract.SurfaceUI), window(), idx)
			if (len(got) == 1) != c.valid {
				t.Errorf("ValidEvidence = %d items, want valid=%v", len(got), c.valid)
			}
		})
	}
}

func TestSufficient(t *testing.T) {
	transcript := item("ev-t", contract.EvidenceLog)
	transcript.Subkind = "transcript"
	consoleLog := item("ev-c", contract.EvidenceLog)
	consoleLog.Subkind = "console"
	trace := item("ev-tr", contract.EvidenceTrace)
	trace.Actions = intp(1)
	still := video("ev-still")
	still.Actions = intp(0)
	early := photo("ev-early")
	early.AfterLastAction = boolp(false)
	idle := network("ev-idle")
	idle.RequestsCompleted = intp(0)

	cases := []struct {
		name    string
		surface contract.Surface
		items   []contract.EvidenceItem
		want    bool
	}{
		{"ui: photo and video", contract.SurfaceUI, []contract.EvidenceItem{photo("p"), video("v")}, true},
		{"ui: photo and trace", contract.SurfaceUI, []contract.EvidenceItem{photo("p"), trace}, true},
		{"ui: photo alone", contract.SurfaceUI, []contract.EvidenceItem{photo("p")}, false},
		{"ui: video alone", contract.SurfaceUI, []contract.EvidenceItem{video("v")}, false},
		{"ui: a photo before the last action", contract.SurfaceUI, []contract.EvidenceItem{early, video("v")}, false},
		{"ui: a video with no actions", contract.SurfaceUI, []contract.EvidenceItem{photo("p"), still}, false},
		{"api: a completed request", contract.SurfaceAPI, []contract.EvidenceItem{network("n")}, true},
		{"api: no completed request", contract.SurfaceAPI, []contract.EvidenceItem{idle}, false},
		{"api: a photo is not a request", contract.SurfaceAPI, []contract.EvidenceItem{photo("p"), video("v")}, false},
		{"cli: a transcript", contract.SurfaceCLI, []contract.EvidenceItem{transcript}, true},
		{"cli: a console log is not a transcript", contract.SurfaceCLI, []contract.EvidenceItem{consoleLog}, false},
		{"an unknown surface is never sufficient", contract.Surface("desktop"), []contract.EvidenceItem{photo("p"), video("v")}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Sufficient(c.surface, c.items); got != c.want {
				t.Errorf("Sufficient = %v, want %v", got, c.want)
			}
		})
	}
}

func TestCriterionRules(t *testing.T) {
	enough := []contract.EvidenceItem{photo("p"), video("v")}
	errored := []Attempt{{Number: 1, Start: at(10), End: at(60), RuntimeErrors: true}}
	modelPhoto := photo("m")
	modelPhoto.Source = "model"

	cases := []struct {
		name     string
		proposed contract.CriterionStatus
		attempts []Attempt
		items    []contract.EvidenceItem
		want     CriterionOutcome
	}{
		{"C1: never attempted", contract.StatusVerified, nil, enough,
			CriterionOutcome{contract.StatusUnverified, C1, "not_attempted"}},
		{"C2: a verified claim never survives a failed check", contract.StatusVerified, window(), append(enough, check("c", "fail")),
			CriterionOutcome{contract.StatusUnverified, C2, "check_disputed"}},
		{"C2: disputed even when the claim has too little evidence", contract.StatusVerified, window(), []contract.EvidenceItem{check("c", "fail")},
			CriterionOutcome{contract.StatusUnverified, C2, "check_disputed"}},
		{"C2: disputed even with a later passing check", contract.StatusVerified, window(), append(enough, check("c", "fail"), check("d", "pass")),
			CriterionOutcome{contract.StatusUnverified, C2, "check_disputed"}},
		{"C2: a failed check and a failed proposal agree", contract.StatusFailed, window(), []contract.EvidenceItem{check("c", "fail")},
			CriterionOutcome{contract.StatusFailed, C2, "check_failed"}},
		{"C2: the model need not cite the failed check", contract.StatusUnverified, window(), []contract.EvidenceItem{check("c", "fail")},
			CriterionOutcome{contract.StatusFailed, C2, "check_failed"}},
		{"C2: no proposal and a failed check", "", window(), []contract.EvidenceItem{check("c", "fail")},
			CriterionOutcome{contract.StatusFailed, C2, "check_failed"}},
		{"C3: proposed failed with evidence", contract.StatusFailed, window(), []contract.EvidenceItem{photo("p")},
			CriterionOutcome{contract.StatusFailed, C3, "model_failed"}},
		{"C4: proposed failed without evidence", contract.StatusFailed, window(), nil,
			CriterionOutcome{contract.StatusUnverified, C4, "no_evidence"}},
		{"C4: model-made evidence is no evidence", contract.StatusFailed, window(), []contract.EvidenceItem{modelPhoto},
			CriterionOutcome{contract.StatusUnverified, C4, "no_evidence"}},
		{"C5: a UI claim with only a photo", contract.StatusVerified, window(), []contract.EvidenceItem{photo("p")},
			CriterionOutcome{contract.StatusUnverified, C5, "no_evidence"}},
		{"C6: runtime errors in the attempt", contract.StatusVerified, errored, enough,
			CriterionOutcome{contract.StatusUnverified, C6, "runtime_errors"}},
		{"C6: only the last attempt's errors count", contract.StatusVerified,
			[]Attempt{{Number: 1, Start: at(0), End: at(9), RuntimeErrors: true}, {Number: 1 + 1, Start: at(10), End: at(60)}},
			[]contract.EvidenceItem{attempt2(photo("p")), attempt2(video("v"))},
			CriterionOutcome{contract.StatusVerified, C7, "ok"}},
		{"C7: verified with sufficient evidence", contract.StatusVerified, window(), enough,
			CriterionOutcome{contract.StatusVerified, C7, "ok"}},
		{"C7: a passing check does not block", contract.StatusVerified, window(), append(enough, check("c", "pass")),
			CriterionOutcome{contract.StatusVerified, C7, "ok"}},
		{"C8: proposed unverified", contract.StatusUnverified, window(), enough,
			CriterionOutcome{contract.StatusUnverified, C8, "model_unverified"}},
		{"C8: attempted with no proposal", "", window(), enough,
			CriterionOutcome{contract.StatusUnverified, C8, "model_unverified"}},
		{"C8: an unknown proposal", contract.CriterionStatus("probably"), window(), enough,
			CriterionOutcome{contract.StatusUnverified, C8, "model_unverified"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := CriterionInput{Criterion: criterion(contract.SurfaceUI), Proposed: c.proposed, Attempts: c.attempts, OutcomeProven: true}
			if got := CriterionRule(in, index(c.items...)); got != c.want {
				t.Errorf("CriterionRule = %+v, want %+v", got, c.want)
			}
		})
	}
}

func attempt2(i contract.EvidenceItem) contract.EvidenceItem {
	i.Attempt = 2
	return i
}

// TestNoRuleTurnsUnverifiedIntoVerified tries every proposal against every
// mix of evidence and errors: only a verified proposal can end verified.
func TestNoRuleTurnsUnverifiedIntoVerified(t *testing.T) {
	pool := []contract.EvidenceItem{photo("p"), video("v"), network("n"), check("c", "pass"), check("f", "fail")}
	proposals := []contract.CriterionStatus{"", contract.StatusUnverified, contract.StatusFailed, contract.StatusVerified, "other"}
	surfaces := []contract.Surface{contract.SurfaceUI, contract.SurfaceAPI, contract.SurfaceCLI}
	for mask := range 1 << len(pool) {
		var items []contract.EvidenceItem
		for b, it := range pool {
			if mask&(1<<b) != 0 {
				items = append(items, it)
			}
		}
		for _, errs := range []bool{false, true} {
			attempts := []Attempt{{Number: 1, Start: at(10), End: at(60), RuntimeErrors: errs}}
			for _, s := range surfaces {
				for _, p := range proposals {
					in := CriterionInput{Criterion: criterion(s), Proposed: p, Attempts: attempts}
					got := CriterionRule(in, index(items...))
					if got.Status == contract.StatusVerified && p != contract.StatusVerified {
						t.Fatalf("proposal %q on %s with %d items ended verified by %s", p, s, len(items), got.Rule)
					}
					if got.Status == contract.StatusVerified && (errs || mask&(1<<4) != 0) {
						t.Fatalf("verified despite errors=%v or a failed check (mask %b)", errs, mask)
					}
				}
			}
		}
	}
}

func TestRunRules(t *testing.T) {
	ok := Summary{Status: contract.StatusVerified, Attempted: true}
	bad := Summary{Status: contract.StatusFailed, Attempted: true}
	gap := Summary{Status: contract.StatusUnverified, Attempted: true}
	skipped := Summary{Status: contract.StatusUnverified, Attempted: false}
	high := contract.Finding{ID: "f-1", Severity: contract.SeverityHigh, Confirmed: true}
	medium := contract.Finding{ID: "f-2", Severity: contract.SeverityMedium, Confirmed: true}
	unconfirmed := contract.Finding{ID: "f-3", Severity: contract.SeverityCritical, Confirmed: false}

	cases := []struct {
		name string
		in   RunInput
		want RunOutcome
	}{
		{"V1: no manifest", RunInput{Reason: "no_manifest", Criteria: []Summary{ok}},
			RunOutcome{contract.VerdictNotRunnable, V1, "no_manifest"}},
		{"V1: manifest invalid", RunInput{Reason: "manifest_invalid"}, RunOutcome{contract.VerdictNotRunnable, V1, "manifest_invalid"}},
		{"V1: boot failed", RunInput{Reason: "boot_failed"}, RunOutcome{contract.VerdictNotRunnable, V1, "boot_failed"}},
		{"V1: no model credentials", RunInput{Reason: "no_model_credentials"}, RunOutcome{contract.VerdictNotRunnable, V1, "no_model_credentials"}},
		{"V1: no sandbox", RunInput{Reason: "sandbox_unavailable"}, RunOutcome{contract.VerdictNotRunnable, V1, "sandbox_unavailable"}},
		{"V2: docs only", RunInput{Reason: "docs_only"}, RunOutcome{contract.VerdictNotApplicable, V2, "docs_only"}},
		{"V2: config only", RunInput{Reason: "config_only"}, RunOutcome{contract.VerdictNotApplicable, V2, "config_only"}},
		{"V2: infrastructure only", RunInput{Reason: "infra_only"}, RunOutcome{contract.VerdictNotApplicable, V2, "infra_only"}},
		{"V2: library internal", RunInput{Reason: "library_internal"}, RunOutcome{contract.VerdictNotApplicable, V2, "library_internal"}},
		{"V3: nothing attempted", RunInput{Criteria: []Summary{skipped, skipped}},
			RunOutcome{contract.VerdictNotRunnable, V3, "no_criteria_attempted"}},
		{"V3: no criteria at all", RunInput{}, RunOutcome{contract.VerdictNotRunnable, V3, "no_criteria_attempted"}},
		{"V3: a re-run of a V3 result", RunInput{Reason: "no_criteria_attempted", Criteria: []Summary{skipped}},
			RunOutcome{contract.VerdictNotRunnable, V3, "no_criteria_attempted"}},
		{"V4: a failed criterion", RunInput{Criteria: []Summary{ok, bad}}, RunOutcome{contract.VerdictFailed, V4, ""}},
		{"V4: all verified but a confirmed high finding", RunInput{Criteria: []Summary{ok, ok}, Findings: []contract.Finding{high}},
			RunOutcome{contract.VerdictFailed, V4, ""}},
		{"V4: a finding above fail_on", RunInput{Criteria: []Summary{ok}, Findings: []contract.Finding{high}, FailOn: contract.SeverityMedium},
			RunOutcome{contract.VerdictFailed, V4, ""}},
		{"V5: every criterion verified", RunInput{Criteria: []Summary{ok, ok}}, RunOutcome{contract.VerdictVerified, V5, ""}},
		{"V5: a finding below fail_on", RunInput{Criteria: []Summary{ok}, Findings: []contract.Finding{medium}},
			RunOutcome{contract.VerdictVerified, V5, ""}},
		{"V5: an unconfirmed critical finding", RunInput{Criteria: []Summary{ok}, Findings: []contract.Finding{unconfirmed}},
			RunOutcome{contract.VerdictVerified, V5, ""}},
		{"V6: some verified, some not", RunInput{Criteria: []Summary{ok, gap}}, RunOutcome{contract.VerdictPartiallyVerified, V6, ""}},
		{"V6: one skipped among verified", RunInput{Criteria: []Summary{ok, skipped}}, RunOutcome{contract.VerdictPartiallyVerified, V6, ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := RunRule(c.in)
			if err != nil {
				t.Fatalf("RunRule: %v", err)
			}
			if got != c.want {
				t.Errorf("RunRule = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRunRuleRefusesWhatItDoesNotKnow(t *testing.T) {
	ok := []Summary{{Status: contract.StatusVerified, Attempted: true}}
	cases := map[string]RunInput{
		"an unknown reason":             {Reason: "flaky", Criteria: ok},
		"an unknown fail_on":            {Criteria: ok, FailOn: "severe"},
		"an unknown finding severity":   {Criteria: ok, Findings: []contract.Finding{{ID: "f", Severity: "urgent", Confirmed: true}}},
		"a stale no_criteria_attempted": {Reason: "no_criteria_attempted", Criteria: ok},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := RunRule(in); err == nil {
				t.Errorf("RunRule = %+v, want an error", got)
			}
		})
	}
}

func TestGate(t *testing.T) {
	cases := []struct {
		verdict contract.Verdict
		partial Partial
		want    contract.Gate
	}{
		{contract.VerdictVerified, PartialFail, contract.Gate{ExitCode: 0, CheckConclusion: "success", CommitStatus: "success"}},
		{contract.VerdictNotApplicable, PartialFail, contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"}},
		{contract.VerdictPartiallyVerified, PartialFail, contract.Gate{ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"}},
		{contract.VerdictPartiallyVerified, "", contract.Gate{ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"}},
		{contract.VerdictPartiallyVerified, PartialPass, contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"}},
		{contract.VerdictFailed, PartialPass, contract.Gate{ExitCode: 1, CheckConclusion: "failure", CommitStatus: "failure"}},
		{contract.VerdictNotRunnable, PartialPass, contract.Gate{ExitCode: 2, CheckConclusion: "action_required", CommitStatus: "error"}},
	}
	for _, c := range cases {
		t.Run(string(c.verdict)+"/"+string(c.partial), func(t *testing.T) {
			got, err := Gate(c.verdict, c.partial)
			if err != nil {
				t.Fatalf("Gate: %v", err)
			}
			if got != c.want {
				t.Errorf("Gate = %+v, want %+v", got, c.want)
			}
		})
	}
	if _, err := Gate("maybe", PartialFail); err == nil {
		t.Error("Gate accepted an unknown verdict")
	}
	if _, err := Gate(contract.VerdictVerified, "sometimes"); err == nil {
		t.Error("Gate accepted an unknown gate.partial")
	}
}

func TestInteractionAloneCannotVerifyAnOutcome(t *testing.T) {
	log := item("l", contract.EvidenceLog)
	log.Subkind = "transcript"
	for _, tc := range []struct {
		surface contract.Surface
		items   []contract.EvidenceItem
	}{
		{contract.SurfaceUI, []contract.EvidenceItem{photo("p"), video("v")}},
		{contract.SurfaceAPI, []contract.EvidenceItem{network("n")}},
		{contract.SurfaceCLI, []contract.EvidenceItem{log}},
	} {
		in := CriterionInput{Criterion: criterion(tc.surface), Proposed: contract.StatusVerified, Attempts: window()}
		if got := CriterionRule(in, index(append(tc.items, check("other", "pass"))...)); got.Rule != C5 || got.ReasonCode != "missing_outcome_check" || got.Status != contract.StatusUnverified {
			t.Errorf("%s: %+v", tc.surface, got)
		}
	}
}
