package artifact

import (
	"errors"
	"fmt"
	"slices"

	"sigs.k8s.io/json"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// mutationRecord is the mutation test result item fc-runner writes: every
// mutant that ran, with its status.
type mutationRecord struct {
	// NotStarted counts the planned mutants that never started: over the cap,
	// or left when the budget ran out. They are not in Mutants.
	NotStarted  int               `json:"not_started"`
	Tools       map[string]string `json:"tools"`
	Tests       []string          `json:"tests"`
	SkipReasons map[string]string `json:"skip_reasons"`
	Mutants     []struct {
		ID       string `json:"id"`
		Tool     string `json:"tool"`
		Path     string `json:"path"`
		Line     int    `json:"line"`
		Column   int    `json:"column"`
		Operator string `json:"operator"`
		Status   string `json:"status"`
		Original string `json:"original"`
		Mutated  string `json:"mutated"`
	} `json:"mutants"`
}

func isMutationRecord(it contract.EvidenceItem) bool {
	return it.Kind == contract.EvidenceTestResult && it.Subkind == "mutation"
}

func readMutationRecord(data []byte) (*mutationRecord, error) {
	var rec mutationRecord
	// Naming any option replaces the defaults, so name both.
	problems, err := json.UnmarshalStrict(data, &rec, json.DisallowDuplicateFields, json.DisallowUnknownFields)
	if err != nil || len(problems) > 0 {
		return nil, errors.Join(errors.New("read the mutation record"), err, errors.Join(problems...))
	}
	return &rec, nil
}

type location struct {
	path string
	line int
}

// checkMutation recounts the score in tests.mutation from the mutants the
// runner recorded, and holds each mutant-survived finding to a survivor in
// that record. A result with no record may claim no mutation run and no
// survivor.
func checkMutation(r contract.Result, rec *mutationRecord, itemID string) error {
	var claimed *contract.Mutation
	if r.Tests != nil {
		claimed = r.Tests.Mutation
	}
	var survivors []contract.Finding
	for _, f := range r.Findings {
		if f.Rule == "mutant-survived" {
			survivors = append(survivors, f)
		}
	}
	if rec == nil {
		if claimed != nil && claimed.Ran || len(survivors) > 0 {
			return fmt.Errorf("the mutation check claims a result with no mutation record")
		}
		return nil
	}
	if claimed == nil || !claimed.Ran {
		return fmt.Errorf("a mutation record without a mutation check that ran")
	}
	var killed, survived, timedOut, notRun int
	left := map[location]int{}
	for _, m := range rec.Mutants {
		switch m.Status {
		case "killed":
			killed++
		case "timed_out":
			killed++
			timedOut++
		case "survived":
			survived++
			left[location{m.Path, m.Line}]++
		case "not_run":
			notRun++
		case "not_viable":
		default:
			return fmt.Errorf("the mutation record has an unknown status %q", m.Status)
		}
	}
	n := func(p *int) int {
		if p == nil {
			return -1
		}
		return *p
	}
	if rec.NotStarted < 0 {
		return fmt.Errorf("the mutation record counts %d mutants not started", rec.NotStarted)
	}
	notRun += rec.NotStarted
	if n(claimed.Mutants) != killed+survived || n(claimed.Killed) != killed || n(claimed.Survived) != survived ||
		n(claimed.TimedOut) != timedOut || n(claimed.NotRun) != notRun {
		return fmt.Errorf("the mutation score differs from the mutation record")
	}
	if len(survivors) != survived {
		return fmt.Errorf("the mutation record has %d survivors and the result %d mutant-survived findings", survived, len(survivors))
	}
	for _, f := range survivors {
		at := location{f.Path, f.Line}
		if !slices.Equal(f.EvidenceIDs, []string{itemID}) || left[at] == 0 {
			return fmt.Errorf("a mutant-survived finding at %s:%d has no survivor in the mutation record", f.Path, f.Line)
		}
		left[at]--
	}
	return nil
}
