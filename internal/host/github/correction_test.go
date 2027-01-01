package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const edit = "/fc criteria\n1. [api] Given a cart | When I pay | Then paid"

func correctionOrigin() correctionSource {
	return correctionSource{PostSource: PostSource{RepositoryID: 5, WorkflowID: 11, PostRun: 12, Attempt: 1, ArtifactID: 13,
		Branch: "main", PostSHA: testBase, BaseTip: testBase, Head: testHead}, CommentID: 14, WriterID: 15,
		Writer: "amy", Body: edit}
}

func correctionGateway(t *testing.T, replace func(string) string) *Gateway {
	t.Helper()
	return testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write: %s", r.Method)
		}
		var raw string
		switch r.URL.Path {
		case "/actions/runs/12":
			// The parent run always belongs to the correction workflow: its ID
			// is looked up there, so a post-job run can never match it.
			raw = fmt.Sprintf(`{"id":12,"workflow_id":11,"event":"issue_comment","path":".github/workflows/fc-correction.yml","run_attempt":1,"status":"completed","conclusion":"success","head_branch":"main","head_sha":%q,"updated_at":"2026-01-01T00:02:00Z","run_started_at":"2026-01-01T00:00:00Z","repository":{"id":5,"full_name":"acme/app"},"head_repository":{"id":5}}`, testBase)
		case "/actions/artifacts/13": //nolint:misspell // GitHub API path.
			raw = fmt.Sprintf(`{"id":13,"expired":false,"created_at":"2026-01-01T00:01:00Z","expires_at":"2026-01-10T00:00:00Z","workflow_run":{"id":12,"repository_id":5,"head_repository_id":5,"head_branch":"main","head_sha":%q}}`, testBase)
		case "/issues/comments/14":
			raw = fmt.Sprintf(`{"id":14,"body":%q,"issue_url":"https://api.github.com/repos/acme/app/issues/7","user":{"id":15,"login":"amy","type":"User"},"created_at":"2026-01-01T00:03:00Z","updated_at":"2026-01-01T00:03:00Z"}`, edit)
		case "/collaborators/amy/permission":
			raw = `{"permission":"write"}`
		case "/pulls/7":
			raw = fmt.Sprintf(`{"number":7,"state":"open","head":{"sha":%q,"repo":{"full_name":"acme/app"}},"base":{"sha":%q,"repo":{"full_name":"acme/app"}}}`, testHead, testBase)
		default:
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, replace(raw))
	})
}

func TestCorrectionOriginIsCheckedAgainstGitHub(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ name, from, to string }{
		{"unchanged", "", ""},
		{"wrong workflow", "fc-correction.yml", "fc-verify.yml"},
		{"post job path", `"event":"issue_comment","path":".github/workflows/fc-correction.yml"`, `"event":"workflow_run","path":".github/workflows/fc-post.yml"`},
		{"failed post", "success", "failure"},
		{"wrong attempt", `"run_attempt":1`, `"run_attempt":2`},
		{"comment predates latest publication", "2026-01-01T00:02:00Z", "2026-01-01T00:04:00Z"},
		{"prior attempt artifact", "2026-01-01T00:01:00Z", "2025-12-31T23:59:59Z"},
		{"other job", `"workflow_run":{"id":12`, `"workflow_run":{"id":10`},
		{"foreign repository", `"head_repository_id":5`, `"head_repository_id":7`},
		{"expired", "2026-01-10", "2026-01-02"},
		{"missing expiry flag", `"expired":false,`, ""},
		{"wrong issue", "issues/7", "issues/8"},
		{"edited then restored", `"updated_at":"2026`, `"updated_at":"2027`},
		{"modified text", "Then paid", "Then free"},
		{"other writer", `"id":15`, `"id":20`},
		{"lost permission", "write", "read"},
		{"closed", "open", "closed"},
		{"changed title", `"state":"open"`, `"state":"open","title":"changed"`},
		{"changed description", `"state":"open"`, `"state":"open","body":"changed"`},
		{"renamed head", `"head":{"sha"`, `"head":{"ref":"renamed","sha"`},
		{"retargeted base", `"base":{"sha"`, `"base":{"ref":"release","sha"`},
		{"moved head", testHead, testBase},
		{"moved base", `"base":{"sha":"` + testBase, `"base":{"sha":"` + testHead},
		{"fork", `"head":{"sha":"` + testHead + `","repo":{"full_name":"acme/app"`, `"head":{"sha":"` + testHead + `","repo":{"full_name":"else/app"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := correctionGateway(t, func(raw string) string { return strings.ReplaceAll(raw, tc.from, tc.to) })
			err := g.checkCorrectionOrigin(t.Context(), correctionOrigin(), contract.Request{Head: contract.Revision{SHA: testHead}}, now)
			if (err == nil) != (tc.name == "unchanged") {
				t.Fatalf("origin check: %v", err)
			}
		})
	}
}

func TestCorrectionPublication(t *testing.T) {
	for _, tc := range []struct {
		name, body, login, owner string
		duplicate, ok            bool
	}{
		{"matching report", "exact", "tester", "", false, true},
		{"newer failed publication", "changed", "tester", "", false, false},
		{"wrong account", "exact", "else", "", false, false},
		{"ambiguous report", "exact", "tester", "", true, false},
		{"app identity", "exact", "feature-complete[bot]", "feature-complete[bot]", false, true},
		{"app identity mismatch", "exact", "github-actions[bot]", "feature-complete[bot]", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/issues/7/comments" {
					t.Errorf("unexpected request %v", r.URL.Path)
				}
				item := fmt.Sprintf(`{"id":42,"body":%q,"user":{"login":%q}}`, tc.body+"\n\n"+testMarker, tc.login)
				if tc.duplicate {
					item += "," + item
				}
				fmt.Fprint(w, "["+item+"]")
			})
			if tc.owner != "" {
				g.opts.Login = tc.owner
			}
			if err := g.CheckPublishedSummary(t.Context(), SummaryDigest("exact")); (err == nil) != tc.ok {
				t.Fatalf("summary check: %v", err)
			}
		})
	}
}

func TestCorrectionReconcilesInterruptedPublication(t *testing.T) {
	check := forge.CheckRun{HeadSHA: testHead, Title: "feature-complete", Summary: "corrected", Conclusion: "failure", DetailsURL: "https://github.com/acme/app/actions/runs/15#artifacts"}
	for _, tc := range []struct {
		name, prior, summary, from, to, login, slug string
		writes                                      int
		ok                                          bool
	}{
		{"interrupt after check", "original", "original", "", "", "", "", 1, true},
		{"interrupt after comment", "original", "corrected", "", "", "", "", 0, true},
		{"different visible report", "original", "newer", "", "", "", "", 0, false},
		{"no prior receipt", "", "original", "", "", "", "", 0, false},
		{"different check", "original", "original", "corrected", "old", "", "", 0, false},
		{"another head", "original", "original", testHead, testBase, "", "", 0, false},
		{"another run", "original", "original", "runs/15", "runs/16", "", "", 0, false},
		{"other app", "original", "original", "github-actions", "other-app", "", "", 0, false},
		{"wrong verdict", "original", "original", "failure", "success", "", "", 0, false},
		{"app identity", "original", "original", "", "", "feature-complete[bot]", "feature-complete", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes atomic.Int32
			summary := tc.summary
			login, slug := tc.login, tc.slug
			if login == "" {
				login = "github-actions[bot]"
			}
			if slug == "" {
				slug = "github-actions"
			}
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /commits/" + testHead + "/check-runs":
					run := fmt.Sprintf(`{"check_runs":[{"id":17,"name":"feature-complete","head_sha":%q,"status":"completed","app":{"slug":%q},"conclusion":"failure","details_url":%q,"output":{"title":"feature-complete","summary":"corrected"}}]}`, testHead, slug, check.DetailsURL)
					fmt.Fprint(w, strings.Replace(run, tc.from, tc.to, 1))
				case "GET /issues/7/comments":
					fmt.Fprintf(w, `[{"id":42,"body":%q,"user":{"login":%q}}]`, summary+"\n\n"+testMarker, login)
				case "PATCH /issues/comments/42":
					writes.Add(1)
					var got posted
					if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got.Body != "corrected\n\n"+testMarker {
						t.Error("wrong recovery payload")
					}
					summary = "corrected"
					w.WriteHeader(http.StatusBadGateway) // the write succeeded but the reply was lost
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(400)
				}
			})
			g.opts.Login = login
			prior := ""
			if tc.prior != "" {
				prior = SummaryDigest(tc.prior)
			}
			for range 2 {
				if err := g.ReconcileCorrection(t.Context(), check, prior); (err == nil) != tc.ok {
					t.Fatalf("reconcile: %v", err)
				}
			}
			if int(writes.Load()) != tc.writes {
				t.Fatalf("got %d writes", writes.Load())
			}
		})
	}
}
