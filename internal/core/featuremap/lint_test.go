package featuremap_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
)

// cut removes the lines from the one that starts with from up to, not
// including, the next line that starts with to.
func cut(t *testing.T, md, from, to string) string {
	t.Helper()
	i := strings.Index(md, "\n"+from)
	if i < 0 {
		t.Fatalf("no %q in the map", from)
	}
	j := strings.Index(md[i+1:], "\n"+to)
	if j < 0 {
		return md[:i+1]
	}
	return md[:i+1] + md[i+1+j+1:]
}

func TestTheExampleMapLintsClean(t *testing.T) {
	if got := featuremap.Lint(example(t)); len(got) != 0 {
		t.Errorf("the example map has problems: %v", got)
	}
}

func TestRemovingGotchasGivesOneWarningNamingTheFeature(t *testing.T) {
	md := cut(t, example(t), "### Gotchas\n\n- The table loads", "## Export Invoices as CSV")
	got := featuremap.Lint(md)
	if len(got) != 1 {
		t.Fatalf("%d problems, want 1: %v", len(got), got)
	}
	p := got[0]
	if p.Feature != "Invoices List" || !strings.Contains(p.Message, `missing "Gotchas"`) {
		t.Errorf("problem %+v, want Invoices List missing Gotchas", p)
	}
	w := p.Warning()
	if w.Code != "feature_map_invalid" || !strings.HasPrefix(w.Message, `Feature Map entry "Invoices List": `) {
		t.Errorf("warning %+v", w)
	}
}

func TestLintFindsEachBreakOfTheContract(t *testing.T) {
	ex := example(t)
	for name, tc := range map[string]struct {
		md      string
		feature string
		want    string
	}{
		"no H1": {
			strings.Replace(ex, "# Ledgerly Feature Map\n", "Ledgerly Feature Map\n", 1), "", "start with an H1",
		},
		"a missing opening section": {
			cut(t, ex, "## Driving Conventions", "## Proof and Skip Reporting"), "", `missing the "Driving Conventions" section`,
		},
		"an unknown section": {
			strings.Replace(strings.Replace(ex, "### Sub-features\n\n- `export-csv`", "### Gotchas-tmp\n\n- `export-csv`", 1),
				"### Gotchas\n\n- The download", "### Sub-features\n\n- The download", 1),
			"Export Invoices as CSV", `"Gotchas-tmp" is not one of the four sections`,
		},
		"swapped sections": {
			strings.NewReplacer(
				"### Sub-features\n\n- `invite-send`", "### How to Get to It (User POV)\n\n- `invite-send`",
				"### How to Get to It (User POV)\n\n- Choose `Settings`", "### Sub-features\n\n- Choose `Settings`",
			).Replace(ex),
			"Team Invites", "out of order",
		},
		"a fifth section": {
			strings.Replace(ex, "### Gotchas\n\n- Sending", "### Notes\n\nmore\n\n### Gotchas\n\n- Sending", 1),
			"Team Invites", `"Notes" is not one of the four sections`,
		},
		"no Preconditions": {
			strings.Replace(ex, "Preconditions:\n\n- Logged in as `member`.\n- On `/invoices`.", "- Logged in as `member`.", 1),
			"Export Invoices as CSV", "start with Preconditions:",
		},
		"no paragraph": {
			strings.Replace(ex, "Admins invite a new member by email. The invite appears as pending until\naccepted.\n", "", 1),
			"Team Invites", "one paragraph",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := featuremap.Lint(tc.md)
			if len(got) != 1 {
				t.Fatalf("%d problems, want 1: %v", len(got), got)
			}
			if got[0].Feature != tc.feature || !strings.Contains(got[0].Message, tc.want) {
				t.Errorf("problem %+v, want feature %q and %q", got[0], tc.feature, tc.want)
			}
		})
	}
}

func TestLintIgnoresHeadingsInCodeAndSectionsWithNoH3(t *testing.T) {
	md := example(t) + "\n## Glossary\n\nA general section with no H3 is not a feature.\n\n```md\n### Not a heading\n```\n"
	if got := featuremap.Lint(md); len(got) != 0 {
		t.Errorf("problems: %v", got)
	}
}

func TestAnEmptyMapIsOneProblem(t *testing.T) {
	got := featuremap.Lint("  \n")
	if len(got) != 1 || !strings.Contains(got[0].Message, "empty") {
		t.Errorf("problems %v, want one saying the map is empty", got)
	}
}

// TestTheDemoAppsMapsLintClean holds the demo apps' Feature Maps, which the
// demo workflow's runs read from the base branch, to the entry contract,
// with no TODO left, and checks that a route each app really has finds its
// entry.
func TestTheDemoAppsMapsLintClean(t *testing.T) {
	for app, tc := range map[string]struct {
		route string
		entry string
	}{
		"invoices": {"POST /invoices", "Invoices"},
		"notes":    {"/notes/7", "Edit a Note"},
		"shop":     {"POST /api/checkout", "Checkout and Orders"},
	} {
		t.Run(app, func(t *testing.T) {
			raw, err := os.ReadFile("../../../testdata/apps/" + app + "/.feature-complete/feature-map.md")
			if err != nil {
				t.Fatal(err)
			}
			md := string(raw)
			if got := featuremap.Lint(md); len(got) != 0 {
				t.Errorf("the %s map has problems: %v", app, got)
			}
			if strings.Contains(md, "TODO") {
				t.Errorf("the %s map still has a TODO", app)
			}
			sel := featuremap.ForCriterion(md, contract.Criterion{Route: tc.route})
			if !slices.Contains(sel.Entries, tc.entry) {
				t.Errorf("route %s picked %v, want %q", tc.route, sel.Entries, tc.entry)
			}
		})
	}
}
