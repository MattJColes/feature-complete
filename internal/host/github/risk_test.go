package github

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const testOld = "3333333333333333333333333333333333333333"

func lgtmaybeSummary(sha, risk string) string {
	body := "lgtmaybe found 1 issue\n\n<!-- lgtmaybe-summary -->\n<!-- lgtmaybe-reviewed:" + sha + " -->"
	for r := range strings.SplitSeq(risk, ",") {
		if r != "" {
			body += "\n<!-- lgtmaybe-risk:" + r + " -->"
		}
	}
	return body
}

func review(login, body, at string) string {
	return fmt.Sprintf(`{"user":{"login":%q},"body":%q,"submitted_at":%q,"state":"COMMENTED"}`, login, body, at)
}

func issueComment(login, body, at string) string {
	return fmt.Sprintf(`{"user":{"login":%q},"body":%q,"created_at":%q,"updated_at":%q}`, login, body, at, at)
}

// The pull request's reviews and comments, served as GitHub serves them,
// read through the gateway into the run request's risk level.
func TestRiskFromTheReviewsAndComments(t *testing.T) {
	const bot = "lgtmaybe[bot]"
	cases := map[string]struct {
		reviews, comments []string
		want              contract.Risk
	}{
		"no summary": {nil, []string{issueComment("dev", "LGTM", "2026-12-22T09:00:00Z")},
			contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone}},
		"a summary as a review": {[]string{review(bot, lgtmaybeSummary(testHead, "high"), "2026-12-22T09:00:00Z")}, nil,
			contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}},
		"a summary as a comment": {nil, []string{issueComment(bot, lgtmaybeSummary(testHead, "high"), "2026-12-22T09:00:00Z")},
			contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceComment}},
		"a stale summary": {[]string{review(bot, lgtmaybeSummary(testOld, "high"), "2026-12-22T09:00:00Z")}, nil,
			contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone}},
		"a newer summary": {
			[]string{review(bot, lgtmaybeSummary(testHead, "high"), "2026-12-22T09:00:00Z")},
			[]string{issueComment(bot, lgtmaybeSummary(testHead, "low"), "2026-12-22T09:30:00Z")},
			contract.Risk{Level: contract.RiskLow, Source: contract.RiskSourceComment}},
		"a forged comment": {
			[]string{review(bot, lgtmaybeSummary(testHead, "high"), "2026-12-22T09:00:00Z")},
			[]string{issueComment("mallory", lgtmaybeSummary(testHead, "low"), "2026-12-22T09:30:00Z")},
			contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}},
		"two markers": {[]string{review(bot, lgtmaybeSummary(testHead, "high,low"), "2026-12-22T09:00:00Z")}, nil,
			contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone}},
		"an unknown level": {[]string{review(bot, lgtmaybeSummary(testHead, "severe"), "2026-12-22T09:00:00Z")}, nil,
			contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/pulls/7/reviews":
					fmt.Fprint(w, "["+strings.Join(c.reviews, ",")+"]")
				case "/issues/7/comments":
					fmt.Fprint(w, "["+strings.Join(c.comments, ",")+"]")
				default:
					http.NotFound(w, r)
				}
			})
			got, err := forge.Risk(t.Context(), g, bot, testHead)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("risk = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRiskSurfacesAFailedRead(t *testing.T) {
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pulls/7/reviews" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "[]")
	})
	if _, err := forge.Risk(t.Context(), g, "lgtmaybe[bot]", testHead); err == nil {
		t.Fatal("a failed read of the reviews gave no error")
	}
}
