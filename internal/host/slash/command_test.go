package slash

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func FuzzParseCommand(f *testing.F) {
	for _, s := range []string{"/fc verify", " /FC Verify\n", "/fc verify more", "/fc rerun", "text /fc verify", "> /fc verify", "/fc verify\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fields := strings.Fields(strings.ToLower(s))
		want := len(fields) == 2 && fields[0] == "/fc" && fields[1] == "verify"
		if (ParseCommand(s) == Verify) != want {
			t.Fatalf("wrong command for %q", s)
		}
	})
}

func TestCriteriaListMustBeCompleteAndNumbered(t *testing.T) {
	const first = "1. [api] Given orders | When I export | Then I get a CSV"
	const next = "2. [ui] Given a CSV | When I upload | Then the orders appear"
	for _, tc := range []struct {
		list  string
		valid bool
	}{
		{first, true},
		{first + "\r\n" + next + "\r\n", true},
		{"1. [cli] Given a file | When I run import | Then it exits 0", true},
		{"", false}, {next, false}, {first + "\n" + first, false}, {first + "\n\n" + next, false},
		{first + "\n/fc verify", false}, {first + "\nextra", false}, {first + "\x00", false},
		{"1. [job] Given a | When b | Then c", false},
		{"1. [api] Given a | When   | Then c", false},
		{"1. [api] Given a | When b | Then c | Then d", false},
	} {
		body := "/fc criteria\r\n" + tc.list
		if ParseCommand(body) != Criteria || ValidCriteria(body) != tc.valid {
			t.Errorf("criteria list %q expected validity %t", tc.list, tc.valid)
		}
	}
}

const correction = "/fc criteria\n" +
	"1. [api] Given orders | When I export | Then I get a CSV\n" +
	"2. [ui] Given a CSV | When I upload | Then the orders appear\n" +
	"3. [cli] Given orders | When I count | Then I see 3"

func previousCriteria() []contract.Criterion {
	return []contract.Criterion{
		{ID: "ac-1", Number: 1, Given: "orders", When: "I export", Then: "I get a CSV", Expected: &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/export", Contains: "order_id"}, Surface: contract.SurfaceAPI, Risk: "medium", Source: "assumed", EditedByAuthor: new(true)},
		{ID: "ac-2", Number: 2, Given: "a CSV", When: "I upload", Then: "the orders appear", Expected: &contract.Expectation{Kind: "aria_snapshot", Contains: "Orders"}, Surface: contract.SurfaceUI, Risk: "high", Source: "stated", Quote: "Upload orders", Route: "/import", Role: "admin"},
		{ID: "ac-3", Number: 3, Given: "orders", When: "I count", Then: "I see 3", Expected: &contract.Expectation{Kind: "transcript", Contains: "3"}, Surface: contract.SurfaceCLI, Risk: "low", Source: "assumed"},
	}
}

func TestCompareCriteriaSelectsOnlyTheEditedNumber(t *testing.T) {
	for _, edit := range []struct{ from, to string }{
		{"a CSV | When I upload", "a file | When I upload"},
		{"I upload", "I import"},
		{"the orders appear", "the orders load"},
		{"[ui]", "[api]"},
	} {
		prior := previousCriteria()
		body := strings.Replace(correction, edit.from, edit.to, 1)
		got, numbers, ok := CompareCriteria(body, prior)
		if !ok || !slices.Equal(numbers, []int{2}) || len(got) != 3 {
			t.Fatalf("edit %q: selected %v, criteria %+v", edit.to, numbers, got)
		}
		before := previousCriteria()
		if !reflect.DeepEqual(prior, before) || !reflect.DeepEqual(got[0], before[0]) || !reflect.DeepEqual(got[2], before[2]) {
			t.Fatalf("changed prior or unrelated criteria: %+v, %+v", prior, got)
		}
		c := got[1]
		if line := fmt.Sprintf("2. [%s] Given %s | When %s | Then %s", c.Surface, c.Given, c.When, c.Then); line != strings.Split(body, "\n")[2] {
			t.Fatalf("wrong edit %q: %s", edit.to, line)
		}
		if c.Expected != nil {
			t.Fatalf("changed criterion kept stale outcome proof: %+v", c.Expected)
		}
		if c.ID != "ac-2" || c.Number != 2 || c.Role != "admin" || c.Route != "/import" || c.Risk != "high" || c.Source != "stated" || c.Quote != "Upload orders" || c.EditedByAuthor == nil || !*c.EditedByAuthor {
			t.Fatalf("lost metadata for edit %q: %+v", edit.to, c)
		}
	}
}

func TestCompareCriteriaKeepsUnchangedAndMarksAdditions(t *testing.T) {
	prior := previousCriteria()
	got, numbers, ok := CompareCriteria(strings.ReplaceAll(correction, "\n", "\r\n"), prior)
	if !ok || len(numbers) != 0 || !reflect.DeepEqual(got, prior) {
		t.Fatalf("unchanged list selected %v, criteria %+v", numbers, got)
	}
	got, numbers, ok = CompareCriteria(correction+"\n4. [cli] Given a CSV | When I check | Then I see 0 errors", prior)
	want := contract.Criterion{ID: "ac-4", Number: 4, Surface: contract.SurfaceCLI, Given: "a CSV", When: "I check", Then: "I see 0 errors", Risk: "medium", Source: "assumed", EditedByAuthor: new(true)}
	if !ok || !slices.Equal(numbers, []int{4}) || !reflect.DeepEqual(got, append(previousCriteria(), want)) {
		t.Fatalf("addition selected %v, criteria %+v", numbers, got)
	}
}

func TestCompareCriteriaReturnsAllChangesInNumberOrder(t *testing.T) {
	body := strings.NewReplacer("I upload", "I import", "I see 3", "I see 4").Replace(correction)
	body += "\n4. [cli] Given a CSV | When I check | Then I see 0 errors"
	_, numbers, ok := CompareCriteria(body, previousCriteria())
	if !ok || !slices.Equal(numbers, []int{2, 3, 4}) {
		t.Fatalf("want changes 2, 3, 4, got %v", numbers)
	}
}

func TestCompareCriteriaRefusesAmbiguousOrIncompleteLists(t *testing.T) {
	short, _, _ := strings.Cut(correction, "\n3.")
	swap := "/fc criteria\n1. [ui] Given a CSV | When I upload | Then the orders appear\n2. [api] Given orders | When I export | Then I get a CSV\n3. [cli] Given orders | When I count | Then I see 3"
	badID, outOfOrder := previousCriteria(), previousCriteria()
	badID[1].ID = "ac-1"
	outOfOrder[1], outOfOrder[0] = outOfOrder[0], outOfOrder[1]
	for _, tc := range []struct {
		body  string
		prior []contract.Criterion
	}{
		{correction, nil}, {correction, badID}, {correction, outOfOrder}, {short, previousCriteria()},
		{swap, previousCriteria()}, {strings.Replace(correction, "/fc criteria", "/fc verify", 1), previousCriteria()},
		{strings.Replace(correction, "2. [ui]", "4. [ui]", 1), previousCriteria()},
		{correction + "\n4. [api] Given orders | When I export | Then I get a CSV", previousCriteria()},
		{correction + "\xff", previousCriteria()},
	} {
		if got, numbers, ok := CompareCriteria(tc.body, tc.prior); ok || got != nil || numbers != nil {
			t.Fatalf("accepted %q against %+v: %+v, %v", tc.body, tc.prior, got, numbers)
		}
	}
}
