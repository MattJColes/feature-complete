package featuremap_test

import (
	"os"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
)

func example(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../examples/feature-map.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestForCriterionPicksTheMatchingEntry(t *testing.T) {
	m := example(t)
	for name, tc := range map[string]struct {
		c    contract.Criterion
		want []string
	}{
		"a mapped route": {
			contract.Criterion{Route: "/invoices", When: "they open the list"},
			[]string{"Invoices List"},
		},
		"a route with a query and a trailing slash": {
			contract.Criterion{Route: "/invoices/?from=2026-03-01"},
			[]string{"Invoices List"},
		},
		"an api route": {
			contract.Criterion{Route: "GET /api/invoices", When: "a client lists invoices"},
			[]string{"Invoices List"},
		},
		"a sub-feature ID in the criterion": {
			contract.Criterion{When: "they revoke the invite (invite-revoke)"},
			[]string{"Team Invites"},
		},
		"nothing matches": {
			contract.Criterion{Route: "/settings", When: "they change their name"},
			nil,
		},
	} {
		got := featuremap.ForCriterion(m, tc.c)
		if strings.Join(got.Entries, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%s: entries %v, want %v", name, got.Entries, tc.want)
		}
		for _, section := range []string{"# ", "## Baseline Preconditions", "## Driving Conventions", "## Proof and Skip Reporting"} {
			if !strings.Contains(got.Text, section) {
				t.Errorf("%s: the general section %q is missing", name, section)
			}
		}
		for _, entry := range []string{"Invoices List", "Export Invoices as CSV", "Team Invites"} {
			in := strings.Contains(got.Text, "## "+entry+"\n")
			want := false
			for _, w := range tc.want {
				want = want || w == entry
			}
			if in != want {
				t.Errorf("%s: entry %s in text = %v, want %v", name, entry, in, want)
			}
		}
	}
	got := featuremap.ForCriterion(m, contract.Criterion{Route: "/invoices"})
	if !strings.Contains(got.Text, "### Gotchas") || !strings.Contains(got.Text, "wait for the `Invoices` table") {
		t.Error("the matching entry carries its gotchas")
	}
	none := featuremap.ForCriterion(m, contract.Criterion{Route: "/settings"})
	if !strings.Contains(none.Text, "Export Invoices as CSV") || !strings.Contains(none.Text, "Team Invites") {
		t.Errorf("with no match the agent still learns which features the map has:\n%s", none.Text)
	}
}

func TestRoutesWithParametersMatchAnySegment(t *testing.T) {
	m := "# App\n\n## Invoice Detail\n\nOne invoice.\n\n### Sub-features\n\n- `invoice-detail` shows one invoice.\n\n" +
		"### How to Get to It (User POV)\n\n- Go to `/invoices/:id` or `/invoices/{id}/lines`.\n\n" +
		"### Driving It with feature-complete\n\nPreconditions:\n\n- Logged in.\n\n### Gotchas\n\n- None.\n"
	for route, want := range map[string]bool{
		"/invoices/7": true, "/invoices/7/lines": true, "/invoices": false, "/invoices/7/notes": false, "": false,
		"/invoices//lines": false,
	} {
		got := featuremap.ForCriterion(m, contract.Criterion{Route: route})
		if (len(got.Entries) == 1) != want {
			t.Errorf("route %q: entries %v, want match %v", route, got.Entries, want)
		}
	}
}

func TestAnEmptyMapGivesNothing(t *testing.T) {
	for _, m := range []string{"", " \n\n"} {
		if got := featuremap.ForCriterion(m, contract.Criterion{Route: "/invoices"}); got.Text != "" || got.Entries != nil {
			t.Errorf("map %q: got %+v", m, got)
		}
	}
}

func TestHeadingsInCodeAndGeneralSubsections(t *testing.T) {
	m := "# App\n\n## Driving Conventions\n\n### Browser\n\nUse roles.\n\n" +
		"## Reports\n\nReports.\n\n### Sub-features\n\n- `report-run` runs one.\n\n" +
		"### How to Get to It (User POV)\n\n- Go to `/reports`.\n\n" +
		"### Driving It with feature-complete\n\nPreconditions:\n\n```text\n## Not a heading\n### Sub-features\n- `fake-id` x\n```\n\n" +
		"### Gotchas\n\n- The report takes a minute.\n"
	got := featuremap.ForCriterion(m, contract.Criterion{Route: "/reports"})
	if strings.Join(got.Entries, "|") != "Reports" || !strings.Contains(got.Text, "The report takes a minute") {
		t.Errorf("a heading inside a code block must not split the entry: %+v", got)
	}
	if !strings.Contains(got.Text, "Use roles") {
		t.Error("a general section with its own H3s is always given")
	}
	if n := featuremap.ForCriterion(m, contract.Criterion{When: "they open fake-id"}); n.Entries != nil {
		t.Errorf("an ID inside a code block is not a sub-feature: %v", n.Entries)
	}
	if n := featuremap.ForCriterion(m, contract.Criterion{When: "they open report-runner"}); n.Entries != nil {
		t.Errorf("an ID matches only as a whole word: %v", n.Entries)
	}
}

// A section's own H2 heading is not part of its body: ForCriterion and
// Refresh write the heading themselves, so the selection must not repeat
// it.
func TestASectionDoesNotRepeatItsOwnHeading(t *testing.T) {
	m := "# App\n\nIntro.\n\n## Invoices List\n\nThey list invoices.\n\n" +
		"### Sub-features\n\n- `invoice-list` lists.\n\n" +
		"### How to Get to It (User POV)\n\n- Go to `/invoices`.\n\n" +
		"### Driving It with feature-complete\n\nPreconditions:\n\n- Logged in.\n\n" +
		"### Gotchas\n\n- None.\n"
	got := featuremap.ForCriterion(m, contract.Criterion{Route: "/invoices"})
	if len(got.Entries) != 1 || got.Entries[0] != "Invoices List" {
		t.Fatalf("entries %v", got.Entries)
	}
	if n := strings.Count(got.Text, "## Invoices List"); n != 1 {
		t.Errorf("the heading appears %d times:\n%s", n, got.Text)
	}
	if !strings.Contains(got.Text, "Intro.\n\n## Invoices List\n\nThey list invoices.") {
		t.Errorf("the heading and the body are not joined as the map writes them:\n%s", got.Text)
	}
}

// A fenced code block under Sub-features or How to Get to It holds example
// text, not IDs or routes.
func TestFencedBlocksUnderFeatureHeadingsAddNothing(t *testing.T) {
	m := "# App\n\n## Reports\n\nReports.\n\n" +
		"### Sub-features\n\n```text\n- `fake-id` x\n```\n\n- `report-run` runs one.\n\n" +
		"### How to Get to It (User POV)\n\n```text\n- Go to `/fake`.\n```\n\n- Go to `/reports`.\n\n" +
		"### Driving It with feature-complete\n\nPreconditions:\n\n- Logged in.\n\n" +
		"### Gotchas\n\n- None.\n"
	if n := featuremap.ForCriterion(m, contract.Criterion{When: "they open fake-id"}).Entries; n != nil {
		t.Errorf("a fenced ID under Sub-features is a sub-feature: %v", n)
	}
	if n := featuremap.ForCriterion(m, contract.Criterion{Route: "/fake"}).Entries; n != nil {
		t.Errorf("a fenced route under How to Get to It is a route: %v", n)
	}
	got := featuremap.ForCriterion(m, contract.Criterion{Route: "/reports"})
	if len(got.Entries) != 1 || got.Entries[0] != "Reports" {
		t.Errorf("the real sub-feature and route still match: %+v", got)
	}
}
