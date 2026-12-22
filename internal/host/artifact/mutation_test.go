package artifact

import (
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func survivorMutation(r *contract.Result) *contract.Finding {
	for i := range r.Findings {
		if r.Findings[i].Rule == "mutant-survived" {
			return &r.Findings[i]
		}
	}
	return nil
}

func TestTheSampleMutationScoreIsTrusted(t *testing.T) {
	b := openedSample(t, sampleBundle(t))
	if b.Result.Tests.Mutation == nil || !b.Result.Tests.Mutation.Ran || survivorMutation(&b.Result) == nil {
		t.Fatal("the sample has no mutation check with a survivor")
	}
	if _, err := Recheck(b, sampleGate()); err != nil {
		t.Fatal(err)
	}
}

// The post job recounts the score from the mutants the runner recorded.
func TestThePostJobRefusesATamperedMutationScore(t *testing.T) {
	set := func(p **int, n int) { *p = &n }
	for name, tc := range map[string]struct {
		edit    func(*contract.Result)
		replace string
	}{
		"a hidden survivor": {edit: func(r *contract.Result) {
			set(&r.Tests.Mutation.Killed, 6)
			set(&r.Tests.Mutation.Survived, 0)
		}},
		"more mutants":  {edit: func(r *contract.Result) { set(&r.Tests.Mutation.Mutants, 12) }},
		"no timeouts":   {edit: func(r *contract.Result) { set(&r.Tests.Mutation.TimedOut, 0) }},
		"fewer not run": {edit: func(r *contract.Result) { set(&r.Tests.Mutation.NotRun, -1) }},
		"more not run":  {edit: func(r *contract.Result) { set(&r.Tests.Mutation.NotRun, 80) }},
		"a negative count of mutants not started": {replace: strings.Replace(sampleMutationRecord(t), `"tools"`, `"not_started": -1, "tools"`, 1)},
		"a skipped check": {edit: func(r *contract.Result) {
			r.Tests.Mutation = &contract.Mutation{SkippedReason: "the risk of change is low"}
		}},
		"no mutation check":          {edit: func(r *contract.Result) { r.Tests.Mutation = nil }},
		"a survivor on another line": {edit: func(r *contract.Result) { survivorMutation(r).Line = 12 }},
		"a survivor without the record": {edit: func(r *contract.Result) {
			survivorMutation(r).EvidenceIDs = []string{"ev-0031"}
		}},
		"a survivor dropped": {edit: func(r *contract.Result) {
			f := survivorMutation(r)
			f.Rule = "weak-test"
		}},
		"a survivor the record calls killed": {replace: strings.Replace(sampleMutationRecord(t), `"survived"`, `"killed"`, 1)},
		"an unknown status":                  {replace: strings.Replace(sampleMutationRecord(t), `"timed_out"`, `"spared"`, 1)},
		"an unknown field":                   {replace: `{"tools":{},"tests":[],"mutants":[],"score":"12/12"}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := sampleBundle(t)
			if tc.replace != "" {
				replaceEvidence(t, dir, "test_audit/mutation.json", []byte(tc.replace))
			}
			b := openedSample(t, dir)
			if tc.edit != nil {
				tc.edit(&b.Result)
			}
			if trusted, err := Recheck(b, sampleGate()); err == nil || trusted != nil {
				t.Fatal("trusted a tampered mutation score")
			} else if !strings.Contains(err.Error(), "mutation") {
				t.Errorf("refusal does not name the mutation check: %v", err)
			}
		})
	}
}

// Mutants over the cap, or left when the budget ran out, never start and
// are not in the record's list: the record counts them, and the result's
// not-run count must match.
func TestThePostJobCountsMutantsThatNeverStarted(t *testing.T) {
	dir := sampleBundle(t)
	replaceEvidence(t, dir, "test_audit/mutation.json",
		[]byte(strings.Replace(sampleMutationRecord(t), `"tools"`, `"not_started": 3, "tools"`, 1)))
	b := openedSample(t, dir)
	three := 3
	b.Result.Tests.Mutation.NotRun = &three
	if _, err := Recheck(b, sampleGate()); err != nil {
		t.Fatalf("refused a result that matches its record: %v", err)
	}
}

// A run from before contract 4.3, or one that skipped the check, has no
// record and no survivors, and is trusted.
func TestAResultWithoutAMutationRecordIsTrustedWhenItClaimsNone(t *testing.T) {
	dir := sampleBundle(t)
	removeEvidence(t, dir, "test_audit/mutation.json")
	b := openedSample(t, dir)
	b.Result.Findings = b.Result.Findings[:2]
	for _, m := range []*contract.Mutation{nil, {SkippedReason: "the risk of change is unknown"}} {
		b.Result.Tests.Mutation = m
		if _, err := Recheck(b, sampleGate()); err != nil {
			t.Errorf("%+v: %v", m, err)
		}
	}
}

// A mutation record over its size cap is left out and listed as dropped.
// The runner then reports the check as not run, with the reason, and the
// post job trusts that. The drop never lets a claimed score or survivor
// through: with no record to recount, either is refused.
func TestADroppedMutationRecordConfirmsNoScore(t *testing.T) {
	for name, tc := range map[string]struct {
		edit  func(*contract.Result)
		trust bool
	}{
		"the check reported as not run": {trust: true, edit: func(r *contract.Result) {
			r.Tests.Mutation = &contract.Mutation{SkippedReason: "its record of 7 mutants is over its size cap"}
			r.Findings = r.Findings[:2]
		}},
		"the score still claimed": {edit: func(r *contract.Result) { r.Findings = r.Findings[:2] }},
		"a survivor still claimed": {edit: func(r *contract.Result) {
			r.Tests.Mutation = &contract.Mutation{SkippedReason: "its record of 7 mutants is over its size cap"}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := sampleBundle(t)
			removeEvidence(t, dir, "test_audit/mutation.json")
			b := openedSample(t, dir)
			b.Index.Dropped = append(b.Index.Dropped, contract.DroppedEvidence{Path: "test_audit/mutation.json", Size: 6 << 20, Cap: 5 << 20})
			tc.edit(&b.Result)
			_, err := Recheck(b, sampleGate())
			if tc.trust && err != nil {
				t.Fatalf("refused a check reported as not run: %v", err)
			}
			if !tc.trust && (err == nil || !strings.Contains(err.Error(), "mutation")) {
				t.Fatalf("trusted a mutation claim with a dropped record: %v", err)
			}
		})
	}
}
