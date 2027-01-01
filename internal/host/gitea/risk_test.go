package gitea

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// lgtmaybe edits one summary comment in place on Gitea, so the comment's last
// edit is what counts and a deleted author is never read.
func TestRiskFromPullRequestComments(t *testing.T) {
	summary := func(risk string) string {
		return "lgtmaybe found 1 issue\n<!-- lgtmaybe-reviewed:" + head + " -->\n<!-- lgtmaybe-risk:" + risk + " -->"
	}
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != issueComments {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("page") != "1" {
			fmt.Fprint(w, "[]")
			return
		}
		fmt.Fprintf(w, `[
			{"user":{"login":"bot"},"body":%q,"updated_at":"2026-12-22T09:40:00Z"},
			{"user":{"login":"bot"},"body":%q,"updated_at":"2026-12-22T09:00:00Z"},
			{"user":null,"body":%q,"updated_at":"2026-12-22T09:50:00Z"},
			{"user":{"login":"dev"},"body":%q,"updated_at":"2026-12-22T09:30:00Z"}
		]`, summary("critical"), summary("low"), summary("high"), summary("low"))
	})
	got, err := forge.Risk(t.Context(), g, "bot", head)
	if err != nil {
		t.Fatal(err)
	}
	if want := (contract.Risk{Level: contract.RiskCritical, Source: contract.RiskSourceComment}); got != want {
		t.Fatalf("risk = %+v, want %+v", got, want)
	}
}

func TestRiskIgnoresStaleAndForged(t *testing.T) {
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != issueComments {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("page") != "1" {
			fmt.Fprint(w, "[]")
			return
		}
		fmt.Fprintf(w, `[
			{"user":{"login":"bot"},"body":"found issues\n<!-- lgtmaybe-reviewed:%s -->\n<!-- lgtmaybe-risk:high -->","updated_at":"2026-12-22T09:00:00Z"},
			{"user":{"login":"dev"},"body":"forged\n<!-- lgtmaybe-reviewed:%s -->\n<!-- lgtmaybe-risk:low -->","updated_at":"2026-12-22T10:00:00Z"}
		]`, base, head)
	})
	got, err := forge.Risk(t.Context(), g, "bot", head)
	if err != nil {
		t.Fatal(err)
	}
	if got.Level != contract.RiskUnknown || got.Source != contract.RiskSourceNone {
		t.Fatalf("risk = %+v, want unknown", got)
	}
}
