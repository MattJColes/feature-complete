package browser_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// Check both expectations against the same recording so a later change to
// the page cannot turn a negative control into a success.
func checkObservation(t *testing.T, page tools.Page, input, field, positive, negative string) string {
	t.Helper()
	w, err := capture.NewWriter(t.TempDir(), "fc/1/local/repo/abc/def", nil, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	env := &tools.Env{
		Criterion: contract.Criterion{ID: "ac-1", Number: 1, Surface: contract.SurfaceUI},
		Attempt:   1, Page: page, BaseURL: page.URL(), Evidence: w,
	}
	result, err := tools.Browser{}.Call(t.Context(), env, tools.Call{Key: "t01-c1", Input: json.RawMessage(input)})
	if err != nil || result.IsError || len(result.Items) != 1 {
		t.Fatalf("observe %s: %+v, %v", input, result, err)
	}
	for i, tc := range []struct{ value, outcome string }{{positive, "pass"}, {negative, "fail"}} {
		check := fmt.Sprintf(`{"evidence_id":%q,%q:%q}`, result.Items[0].ID, field, tc.value)
		got, err := tools.Check{}.Call(t.Context(), env, tools.Call{Key: fmt.Sprintf("t02-c%d", i+1), Input: json.RawMessage(check)})
		if err != nil || got.IsError || len(got.Items) != 1 || got.Items[0].Outcome != tc.outcome {
			t.Fatalf("check %s over %s: want %s, got %+v, %v", check, result.Content, tc.outcome, got, err)
		}
	}
	return result.Content
}

func testRecordedUIChecks(t *testing.T, a *browser.Attempt, page tools.Page) {
	t.Helper()
	const snapshot = `{"action":"snapshot"}`
	t.Run("language switch", func(t *testing.T) {
		if err := a.Page().SetContent(`<html lang="en"><body>
			<select aria-label="Language" onchange="document.documentElement.lang=this.value; document.querySelector('button').textContent='Copiar texto'">
				<option value="en">English</option><option value="pt">Português</option>
			</select>
			<button onclick="document.querySelector('output').textContent=document.documentElement.lang==='pt'?'Texto copiado':'Text copied'">Copy text</button>
			<output></output></body></html>`); err != nil {
			t.Fatal(err)
		}
		checkObservation(t, page, snapshot, "contains", "Copy text", "Copiar texto")
		if err := page.Select(t.Context(), tools.Target{Role: "combobox", Name: "Language"}, "pt"); err != nil {
			t.Fatal(err)
		}
		checkObservation(t, page, snapshot, "contains", "Copiar texto", "Copy text")
		if err := page.Click(t.Context(), tools.Target{Role: "button", Name: "Copiar texto"}); err != nil {
			t.Fatal(err)
		}
		checkObservation(t, page, snapshot, "contains", "Texto copiado", "Text copied")
	})
	t.Run("computed fonts", func(t *testing.T) {
		if err := a.Page().SetContent(`<style>
			html {font-size:16px}
			textarea {font-family:serif; font-size:12px}
			.editor {font-family:ui-monospace, monospace; font-size:1.25rem}
			</style>
			<textarea aria-label="SQL input" class="editor"></textarea>
			<textarea aria-label="Search"></textarea>`); err != nil {
			t.Fatal(err)
		}
		const inspect = `{"action":"inspect","role":"textbox","name":%q,"property":%q}`
		const mono = "ui-monospace, monospace"
		checkObservation(t, page, fmt.Sprintf(inspect, "SQL input", "font-family"), "equals", mono, "serif")
		checkObservation(t, page, fmt.Sprintf(inspect, "Search", "font-family"), "equals", "serif", mono)
		checkObservation(t, page, fmt.Sprintf(inspect, "SQL input", "font-size"), "equals", "20px", "12px")
	})
	t.Run("escaped quotes in changed output", func(t *testing.T) {
		if err := a.Page().SetContent(`<input aria-label="Replacement" value="beta"
			oninput="document.querySelector('li').textContent='name: &quot;alpha&quot;&quot;'+this.value+'&quot;,'">
			<ul><li>name: "alpha""beta",</li></ul>`); err != nil {
			t.Fatal(err)
		}
		const before, after = `name: "alpha""beta",`, `name: "alpha""gamma",`
		checkObservation(t, page, snapshot, "contains", before, after)
		if err := page.Fill(t.Context(), tools.Target{Role: "textbox", Name: "Replacement"}, "gamma"); err != nil {
			t.Fatal(err)
		}
		recorded := checkObservation(t, page, snapshot, "contains", after, before)
		if !strings.Contains(recorded, `\"alpha\"\"gamma\"`) {
			t.Fatalf("expected escaped quotes in the snapshot, got %s", recorded)
		}
	})
}
