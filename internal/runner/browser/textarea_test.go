package browser_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

func inspectTextarea(t *testing.T, page tools.Page, target tools.Target, property string) string {
	t.Helper()
	got, err := page.Inspect(t.Context(), target, property)
	if err != nil || got == nil {
		t.Fatalf("inspect %s: %v, %v", property, got, err)
	}
	return *got
}

func testAutofocus(t *testing.T, a *browser.Attempt, page tools.Page) {
	t.Helper()
	if err := a.Page().SetContent(`<textarea aria-label="Expression" autofocus focused="true" style="field-sizing:content;width:80px"></textarea><input aria-label="Other">`); err != nil {
		t.Fatal(err)
	}
	if err := a.Page().Locator("textarea:focus").WaitFor(); err != nil {
		t.Fatal(err)
	}
	target := tools.Target{Role: "textbox", Name: "Expression"}
	if got := inspectTextarea(t, page, target, "focused"); got != "true" {
		t.Fatalf("autofocus = %q", got)
	}
	if err := page.Press(t.Context(), "7"); err != nil {
		t.Fatal(err)
	}
	if tree, err := page.Snapshot(t.Context()); err != nil || !strings.Contains(tree, "7") {
		t.Fatalf("typed without clicking: %s, %v", tree, err)
	}
	height := func() float64 {
		t.Helper()
		px, err := strconv.ParseFloat(strings.TrimSuffix(inspectTextarea(t, page, target, "height"), "px"), 64)
		if err != nil {
			t.Fatal(err)
		}
		return px
	}
	for _, name := range []string{"Expression", "Other"} {
		got, err := page.Inspect(t.Context(), tools.Target{Role: "textbox", Name: name}, "text")
		if got != nil || err == nil || !strings.Contains(err.Error(), "snapshot") {
			t.Fatalf("text on %s: %v, %v", name, got, err)
		}
	}
	short := height()
	if err := page.Fill(t.Context(), target, strings.Repeat("3+4", 32)); err != nil {
		t.Fatal(err)
	}
	if long := height(); long <= short {
		t.Fatalf("height did not grow: %g to %g", short, long)
	}
	if err := page.Press(t.Context(), "Tab"); err != nil {
		t.Fatal(err)
	}
	if got := inspectTextarea(t, page, target, "focused"); got != "false" {
		t.Fatalf("focused after Tab = %q", got)
	}
	other := tools.Target{Role: "textbox", Name: "Other"}
	if got, err := page.Inspect(t.Context(), other, "focused"); err != nil || got == nil || *got != "true" {
		t.Fatalf("other textbox after Tab: %v, %v", got, err)
	}
	if _, err := page.Inspect(t.Context(), tools.Target{Role: "textbox"}, "focused"); err == nil {
		t.Fatal("ambiguous focus target accepted")
	}
}

func testTextareaDimensions(t *testing.T, a *browser.Attempt, page tools.Page) {
	t.Helper()
	if err := a.Page().SetContent(`<textarea rows="20" placeholder="Query" aria-label="SQL" overflows-y="true" style="overflow-y:auto"></textarea>`); err != nil {
		t.Fatal(err)
	}
	target := tools.Target{Role: "textbox", Name: "SQL"}
	check := func(property, want string) {
		t.Helper()
		if got := inspectTextarea(t, page, target, property); got != want {
			t.Fatalf("%s = %q, want %q", property, got, want)
		}
	}
	check("rows", "20")
	check("placeholder", "Query")
	check("overflows-y", "false")
	if err := page.Fill(t.Context(), target, strings.Repeat("line\n", 25)); err != nil {
		t.Fatal(err)
	}
	check("overflows-y", "true")
	if err := a.Page().SetContent(`<input aria-label="Other" rows="20" style="height:0;padding:0;border:none">`); err != nil {
		t.Fatal(err)
	}
	other := tools.Target{Role: "textbox", Name: "Other"}
	if got, err := page.Inspect(t.Context(), other, "overflows-y"); err != nil || got != nil {
		t.Fatalf("overflow without layout height: %v, %v", got, err)
	}
	if got, err := page.Inspect(t.Context(), other, "rows"); err != nil || got != nil {
		t.Fatalf("rows on input: %v, %v", got, err)
	}
}
