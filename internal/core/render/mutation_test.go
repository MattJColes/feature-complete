package render

import (
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func counts(n ...int) []*int {
	out := make([]*int, len(n))
	for i := range n {
		out[i] = &n[i]
	}
	return out
}

func mutation(mutants, killed, survived, timedOut, notRun int) *contract.Mutation {
	c := counts(mutants, killed, survived, timedOut, notRun)
	return &contract.Mutation{Ran: true, Mutants: c[0], Killed: c[1], Survived: c[2], TimedOut: c[3], NotRun: c[4]}
}

func TestTheTestsLineShowsTheMutationScore(t *testing.T) {
	partial := mutation(3, 2, 1, 0, 5)
	partial.Partial, partial.StopReason = true, "budget_exhausted"
	skipped := mutation(4, 4, 0, 0, 0)
	skipped.SkippedLanguages = []string{"python"}
	for name, tc := range map[string]struct {
		m    *contract.Mutation
		want []string
	}{
		"a full kill":                {mutation(12, 12, 0, 0, 0), []string{"Mutation check on the changed lines: mutants 12/12 killed."}},
		"a surviving mutant":         {mutation(12, 11, 1, 0, 0), []string{"mutants 11/12 killed, 1 survived."}},
		"a timeout counts as killed": {mutation(6, 6, 0, 2, 0), []string{"mutants 6/6 killed (2 by timing out)."}},
		"a partial run":              {partial, []string{"mutants 2/3 killed, 1 survived.", "The check stopped early (budget exhausted), and 5 mutants did not run."}},
		"over the cap":               {mutation(40, 40, 0, 0, 80), []string{"80 mutants did not run."}},
		"a skipped language":         {skipped, []string{"Not checked: python."}},
		"a skipped check": {&contract.Mutation{SkippedReason: "the risk of change is medium, and the check runs only on high or critical"},
			[]string{"The mutation check did not run: the risk of change is medium, and the check runs only on high or critical."}},
	} {
		t.Run(name, func(t *testing.T) {
			r, idx := sample(t)
			r.Tests.Mutation = tc.m
			page, err := HTML(r, idx, HTMLOptions{})
			if err != nil {
				t.Fatal(err)
			}
			md := Markdown(r, idx, MarkdownOptions{})
			line, _, _ := strings.Cut(strings.SplitN(md, "**Tests:** ", 2)[1], "\n")
			for renderer, out := range map[string]string{
				"markdown": line,
				"human":    Human(r, idx, HumanOptions{}),
				"html":     string(page),
			} {
				for _, want := range tc.want {
					if !strings.Contains(out, want) {
						t.Errorf("%s does not say %q:\n%s", renderer, want, out)
					}
				}
			}
			if tc.m.Partial && strings.Contains(line, "did not run.") && !strings.Contains(line, "stopped early") {
				t.Errorf("a partial run does not say it stopped: %s", line)
			}
		})
	}
}

func TestAResultWithoutAMutationCheckSaysNothingOfIt(t *testing.T) {
	r, idx := sample(t)
	r.Tests.Mutation = nil
	md := Markdown(r, idx, MarkdownOptions{})
	if line, _, _ := strings.Cut(strings.SplitN(md, "**Tests:** ", 2)[1], "\n"); strings.Contains(strings.ToLower(line), "mutant") {
		t.Errorf("a result from before contract 4.3 mentions the mutation check: %s", line)
	}
}
