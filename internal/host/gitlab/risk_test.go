package gitlab

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// lgtmaybe edits one summary note in place on GitLab, so the note's last
// edit is what counts, and a system note is never read.
func TestRiskFromTheMergeRequestNotes(t *testing.T) {
	summary := func(risk string) string {
		return "lgtmaybe found 1 issue\n<!-- lgtmaybe-summary -->\n<!-- lgtmaybe-reviewed:" + head + " -->\n<!-- lgtmaybe-risk:" + risk + " -->"
	}
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != mrPath+"/notes" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `[
			{"author":{"username":"project_7_bot"},"body":%q,"system":false,"created_at":"2026-12-22T09:00:00Z","updated_at":"2026-12-22T09:40:00Z"},
			{"author":{"username":"project_7_bot"},"body":%q,"system":true,"created_at":"2026-12-22T09:50:00Z","updated_at":"2026-12-22T09:50:00Z"},
			{"author":{"username":"dev"},"body":%q,"system":false,"created_at":"2026-12-22T09:30:00Z","updated_at":"2026-12-22T09:30:00Z"}
		]`, summary("critical"), summary("low"), summary("low"))
	})
	got, err := forge.Risk(t.Context(), g, "project_7_bot", head)
	if err != nil {
		t.Fatal(err)
	}
	if want := (contract.Risk{Level: contract.RiskCritical, Source: contract.RiskSourceComment}); got != want {
		t.Fatalf("risk = %+v, want %+v", got, want)
	}
}
