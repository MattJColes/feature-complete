package github

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCorrectionSource(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	run := func(id int, event, title, status, conclusion string) string {
		return fmt.Sprintf(`{"id":%d,"run_number":%d,"run_attempt":1,"workflow_id":101,"event":%q,"display_title":%q,"status":%q,"conclusion":%q,"path":".github/workflows/fc-correction.yml","head_branch":"main","head_sha":%q,"repository":{"id":5,"full_name":"acme/app"},"head_repository":{"id":5},"run_started_at":"2026-01-01T00:00:00Z"}`, id, id, event, title, status, conclusion, testBase)
	}
	edit := run(4, "issue_comment", "fc edit 7 14", "in_progress", "")
	dispatch := run(4, "workflow_dispatch", "fc parent 7", "in_progress", "")
	first := run(1, "workflow_dispatch", "fc parent 7", "completed", "success")
	previous := run(2, "issue_comment", "fc edit 7 13", "completed", "success")
	other := run(3, "workflow_dispatch", "fc parent 70", "completed", "success")
	artifact := fmt.Sprintf(`{"total_count":1,"artifacts":[{"name":"fc-checked-7","id":23,"expired":false,"created_at":"2026-01-01T00:01:00Z","expires_at":"2026-01-10T00:00:00Z","workflow_run":{"id":2,"repository_id":5,"head_repository_id":5,"head_branch":"main","head_sha":%q}}]}`, testBase) //nolint:misspell // GitHub API field.
	for _, tc := range []struct{ name, which, from, to string }{
		{"latest matching success", "", "", ""},
		{"initial dispatch", "current", edit, dispatch},
		{"first edit", "previous", previous, run(2, "workflow_dispatch", "fc parent 7", "completed", "success")},
		{"duplicate run ID", "other", `"id":3,`, `"id":2,`},
		{"wrong current title", "current", "fc edit 7 14", "fc edit 7 15"},
		{"rerun", "current", `"run_attempt":1`, `"run_attempt":2`},
		{"wrong owner", "current", "acme/app", "else/app"},
		{"wrong workflow", "current", "fc-correction.yml", "other.yml"},
		{"stale parent", "previous", testBase, testHead},
		{"different workflow id", "previous", `"workflow_id":101`, `"workflow_id":102`},
		{"wrong branch", "previous", "main", "other"},
		{"duplicate delivery", "other", other, run(3, "issue_comment", "fc edit 7 14", "completed", "cancelled")},
		{"later publication", "other", other, run(5, "workflow_dispatch", "fc parent 7", "completed", "success")},
		{"truncated history", "history", `"total_count":4`, `"total_count":5`},
		{"expired", "artifact", "2026-01-10", "2026-01-02"},
		{"ambiguous", "artifact", `"total_count":1`, `"total_count":2`},
		{"wrong artifact", "artifact", "fc-checked-7", "fc-checked-9"},
		{"wrong run", "artifact", `"id":2,`, `"id":1,`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change := func(k, data string) string {
				if tc.which == k {
					return strings.Replace(data, tc.from, tc.to, 1)
				}
				return data
			}
			initial := tc.name == "initial dispatch"
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Error("unexpected write")
				}
				switch r.URL.Path {
				case "/actions/workflows/fc-correction.yml":
					fmt.Fprint(w, `{"id":101,"path":".github/workflows/fc-correction.yml"}`)
				case "/actions/runs/4":
					fmt.Fprint(w, change("current", edit))
				case "/actions/workflows/101/runs":
					if r.URL.Query().Get("created") != ">=2025-12-18T00:00:00Z" {
						t.Error("history does not cover retention")
					}

					if initial {
						t.Error("dispatch read history")
					}
					data := fmt.Sprintf(`{"total_count":4,"workflow_runs":[%s,%s,%s,%s]}`, edit, first, change("other", other), change("previous", previous))
					fmt.Fprint(w, change("history", data))
				case "/actions/runs/1/artifacts": //nolint:misspell // GitHub API path.
					t.Error("fell back to an older parent")
				case "/actions/runs/2/artifacts": //nolint:misspell // GitHub API path.
					if r.URL.Query().Get("name") != "fc-checked-7" {
						t.Error("missing artifact filter")
					}
					fmt.Fprint(w, change("artifact", artifact))
				default:
					http.NotFound(w, r)
				}
			})
			id := int64(14)

			if initial {
				id = 0
			}
			got, expires, err := g.CorrectionSource(t.Context(), 5, 4, id, "main", testBase, now)

			if initial {
				if err != nil || got != (PostSource{}) || !expires.IsZero() {
					t.Fatalf("dispatch: %+v %v %v", got, expires, err)
				}
			} else if tc.name == "latest matching success" || tc.name == "first edit" {
				want := PostSource{RepositoryID: 5, WorkflowID: 101, PostRun: 2, Attempt: 1, ArtifactID: 23, Branch: "main", PostSHA: testBase}
				if err != nil || got != want || !expires.Equal(now.AddDate(0, 0, 8)) {
					t.Fatalf("source: %+v %v %v", got, expires, err)
				}
			} else if err == nil || got != (PostSource{}) || !expires.IsZero() {
				t.Fatalf("accepted: %+v %v %v", got, expires, err)
			}
		})
	}
}
