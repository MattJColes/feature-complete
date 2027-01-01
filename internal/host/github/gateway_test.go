package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const (
	testHead   = "1111111111111111111111111111111111111111"
	testBase   = "2222222222222222222222222222222222222222"
	testRepo   = "/repos/acme/app"
	testMarker = "<!-- fc-summary -->"
)

func testGateway(t *testing.T, handle http.HandlerFunc) *Gateway {
	t.Helper()
	g, err := New(forge.PRLocator{Kind: "github", Host: "github.com", Repo: "acme/app", Number: 7}, Options{Token: "fc-test-only", Login: "tester", CheckName: "feature-complete", MarkerPrefix: "fc"})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if (r.URL.Path != "/user" && !strings.HasPrefix(r.URL.Path, testRepo+"/")) || !strings.HasSuffix(r.Header.Get("Authorization"), " fc-test-only") {
			t.Errorf("unexpected request to %s or missing authorization", r.URL.Path)
			w.WriteHeader(401)
			return
		}
		r.URL.Path = strings.TrimPrefix(r.URL.Path, testRepo)
		w.Header().Set("Content-Type", "application/json")
		handle(w, r)
	}))
	t.Cleanup(s.Close)
	g.baseURL = s.URL
	g.client = s.Client()
	g.client.Timeout = 3 * time.Second
	return g
}

func TestPRContextFollowsNextLinkAndReadsUnifiedDiff(t *testing.T) {
	const diff = "diff --git a/a.go b/a.go\ndiff --git a/z.go b/z.go\n"
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pulls/7":
			fmt.Fprintf(w, `{"number":7,"title":"A change","body":"Details","base":{"ref":"main","sha":"%s"},"head":{"ref":"fix","sha":"%s"}}`, testBase, testHead)
		case "/pulls/7/commits":
			fmt.Fprintf(w, `[{"sha":"%s","commit":{"message":"Fix this"}}]`, testHead)
		case "/pulls/7/files":
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `[{"filename":"a.go","previous_filename":"old.go","status":"renamed","additions":1,"deletions":0}]`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s/pulls/7/files?per_page=100&page=2>; rel="next", <http://%s%s/pulls/7/files?page=3>; rel="last"`, r.Host, testRepo, r.Host, testRepo))
			fmt.Fprint(w, `[{"filename":"z.go","status":"modified","additions":2,"deletions":1}]`)
		case "/compare/" + testBase + "..." + testHead:
			if strings.Contains(r.Header.Get("Accept"), "diff") {
				fmt.Fprint(w, diff)
				return
			}
			fmt.Fprintf(w, `{"merge_base_commit":{"sha":"%s"}}`, testBase)
		default:
			http.NotFound(w, r)
		}
	})
	got, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "A change" || got.Body != "Details" || got.Base.SHA != testBase || got.Head.SHA != testHead || got.Diff != diff || got.Forge == nil || got.Forge.Number != 7 {
		t.Errorf("wrong context: %+v", got)
	}
	if len(got.Commits) != 1 || got.Commits[0].Message != "Fix this" || got.Commits[0].SHA != testHead {
		t.Errorf("commits: %+v", got.Commits)
	}
	if len(got.Files) != 2 || got.Files[0].Path != "a.go" || got.Files[0].PreviousPath != "old.go" || got.Files[1].Path != "z.go" {
		t.Errorf("files: %+v", got.Files)
	}
}

type recordedComment struct {
	ID   int               `json:"id"`
	Body string            `json:"body"`
	User map[string]string `json:"user"`
}

func commentFor(id int, body, login string) recordedComment {
	return recordedComment{id, body, map[string]string{"login": login}}
}

func TestStickySummaryOnlyEditsOurOwnMarker(t *testing.T) {
	comments := []recordedComment{commentFor(1, testMarker+"\n<!-- lgtmaybe-summary -->", "tester"), commentFor(2, testMarker, "someone")}
	var mu sync.Mutex
	var writes []string
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		route := r.Method + " " + r.URL.Path
		if route == "GET /issues/7/comments" {
			_ = json.NewEncoder(w).Encode(comments)
			return
		}
		var payload recordedComment
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		writes = append(writes, route)
		switch route {
		case "POST /issues/7/comments":
			comments = append(comments, commentFor(3, payload.Body, "tester"))
		case "PATCH /issues/comments/3":
			comments[2].Body = payload.Body
		default:
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"id":3}`)
	})
	if err := g.UpsertStickyComment(t.Context(), testMarker, "first"); err != nil {
		t.Fatal(err)
	}
	if err := g.UpsertStickyComment(t.Context(), testMarker, "second"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(writes, ",") != "POST /issues/7/comments,PATCH /issues/comments/3" || !strings.Contains(comments[2].Body, "second") || strings.Count(comments[2].Body, testMarker) != 1 {
		t.Fatalf("writes %v; comments %+v", writes, comments)
	}
}

func TestSetCheckRunUpdatesOnlyMatchingNameAndHead(t *testing.T) {
	var mu sync.Mutex
	var writes []string
	check := forge.CheckRun{HeadSHA: testHead, Title: "Review", Summary: "Run details", Conclusion: "failure", DetailsURL: "https://example.test/run"}
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		route := r.Method + " " + r.URL.Path
		if route == "GET /commits/"+testHead+"/check-runs" {
			fmt.Fprintf(w, `{"check_runs":[{"id":1,"name":"other","head_sha":"%s"},{"id":2,"name":"feature-complete","head_sha":"%s"}`, testHead, testBase)
			if len(writes) > 0 {
				fmt.Fprintf(w, `,{"id":3,"name":"feature-complete","head_sha":"%s"}`, testHead)
			}
			fmt.Fprint(w, "]}")
			return
		}
		var fields map[string]any
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if fields["details_url"] != check.DetailsURL || fields["conclusion"] != "failure" || fields["status"] != "completed" {
			t.Errorf("unexpected check: %v", fields)
		}
		if r.Method == "POST" && (fields["name"] != "feature-complete" || fields["head_sha"] != testHead) {
			t.Errorf("wrong check target: %v", fields)
		}
		writes = append(writes, route)
		fmt.Fprint(w, `{"id":3}`)
	})
	for range 2 {
		if err := g.SetCheckRun(t.Context(), check); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(writes, ",") != "POST /check-runs,PATCH /check-runs/3" {
		t.Fatalf("writes: %v", writes)
	}
}

func TestHasRepoWriteFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want bool
	}{
		{"admin", 200, `{"permission":"admin"}`, true}, {"writer", 200, `{"permission":"write"}`, true}, {"reader", 200, `{"permission":"read"}`, false}, {"unknown", 404, `{"permission":"admin"}`, false}, {"malformed", 200, "{", false}, {"forbidden", 403, `{"message":"denied"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/collaborators/actor/permission" {
					t.Errorf("unexpected permission lookup %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			})
			if got := g.HasRepoWrite(t.Context(), "actor"); got != tc.want {
				t.Fatalf("write = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInlineFindingsDoNotRepeat(t *testing.T) {
	var mu sync.Mutex
	comments := []recordedComment{}
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /pulls/7/comments":
			_ = json.NewEncoder(w).Encode(comments)
		case "POST /pulls/7/comments":
			var payload struct {
				Body, Path string
				Line       int
				Commit     string `json:"commit_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if payload.Commit != testHead || payload.Path != "main.go" || payload.Line < 1 || !strings.Contains(payload.Body, "<!-- fc-finding") {
				t.Errorf("inline payload %+v", payload)
			}
			comments = append(comments, commentFor(len(comments)+1, payload.Body, "tester"))
			fmt.Fprint(w, `{"id":1}`)
		default:
			http.NotFound(w, r)
		}
	})
	findings := []contract.Finding{{ID: "f-1", Title: "First", Path: "main.go", Line: 4, Body: "One", Side: "RIGHT", Severity: contract.SeverityHigh}, {ID: "f-2", Title: "First", Path: "main.go", Line: 8, Body: "Two", Side: "RIGHT", Severity: contract.SeverityMedium}}
	for range 2 {
		if err := g.PostInlineFindings(t.Context(), testHead, findings); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		count := len(comments)
		mu.Unlock()
		if count != 2 {
			t.Fatalf("posted %d findings, want 2", count)
		}
		findings[0].Title = "Reworded"
		findings[1].Line = 9
	}
	mu.Lock()
	defer mu.Unlock()
	if len(comments) != 2 || !strings.Contains(comments[0].Body, "First") || !strings.Contains(comments[1].Body, "Two") {
		t.Errorf("inline comments: %+v", comments)
	}
}

func TestIssueCommentRetriesOnlyExplicitRateLimits(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		retryAfter string
		attempts   int
	}{
		{"secondary limit", 403, "0", 2},
		{"too many requests", 429, "0", 2},
		{"no retry instruction", 403, "", 1},
		{"ambiguous delivery", 500, "0", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			attempts := 0
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				attempts++
				if r.Method != "POST" || r.URL.Path != "/issues/7/comments" {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				var payload recordedComment
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Body != "Run declined" {
					t.Errorf("comment: %q, %v", payload.Body, err)
				}
				if attempts == 1 {
					if tc.retryAfter != "" {
						w.Header().Set("Retry-After", tc.retryAfter)
					}
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"message":"Refused"}`)
					return
				}
				w.WriteHeader(201)
				fmt.Fprint(w, `{"id":17}`)
			})
			err := g.PostIssueComment(t.Context(), "Run declined")
			mu.Lock()
			defer mu.Unlock()
			if attempts != tc.attempts || (err == nil) != (tc.attempts == 2) {
				t.Fatalf("posted %d times, err %v; want %d attempts", attempts, err, tc.attempts)
			}
		})
	}
}

func TestPostSummaryUsesTheStickyMarker(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/issues/7/comments" {
			fmt.Fprint(w, "[]")
			return
		}
		if r.Method != "POST" || r.URL.Path != "/issues/7/comments" {
			http.NotFound(w, r)
			return
		}
		var payload recordedComment
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		mu.Lock()
		bodies = append(bodies, payload.Body)
		mu.Unlock()
		fmt.Fprint(w, `{"id":7}`)
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: testHead, Body: "Review completed"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 1 || !strings.Contains(bodies[0], "Review completed") || strings.Count(bodies[0], testMarker) != 1 {
		t.Fatalf("summaries %q", bodies)
	}
}

func TestPostingUserFromToken(t *testing.T) {
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
			fmt.Fprint(w, `{"login":"developer"}`)
		case "GET /issues/7/comments":
			_ = json.NewEncoder(w).Encode([]recordedComment{commentFor(4, testMarker, "developer")})
		case "PATCH /issues/comments/4":
			w.WriteHeader(200)
		default:
			http.NotFound(w, r)
		}
	})
	g.opts.Login = ""
	if err := g.PostSummary(t.Context(), forge.Summary{Body: "summary"}); err != nil {
		t.Fatal(err)
	}
}

func TestRecordedPullRequest(t *testing.T) {
	fixtures := map[string]string{}
	for _, file := range []string{"pr_detail.json", "pr_commits.json", "pr_diff.patch"} {
		data, err := os.ReadFile("../../../testdata/lgtmaybe/github/" + file)
		if err != nil {
			t.Fatal(err)
		}
		fixtures[file] = strings.NewReplacer("abc1234base", testBase, "def5678head", testHead).Replace(string(data))
	}
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pulls/7":
			fmt.Fprint(w, fixtures["pr_detail.json"])
		case "/compare/" + testBase + "..." + testHead:
			if strings.Contains(r.Header.Get("Accept"), "diff") {
				fmt.Fprint(w, fixtures["pr_diff.patch"])
				return
			}
			fmt.Fprintf(w, `{"merge_base_commit":{"sha":"%s"}}`, testBase)
		case "/pulls/7/commits":
			fmt.Fprint(w, fixtures["pr_commits.json"])
		case "/pulls/7/files":
			fmt.Fprint(w, `[{"filename":"src/app.py"},{"filename":"src/utils.py"},{"filename":"package-lock.json"},{"filename":"app.min.js"}]`)
		default:
			http.NotFound(w, r)
		}
	})
	pr, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pr.Title != "Add rate limiting" || len(pr.Files) != 4 || len(pr.Commits) != 2 || pr.Diff != fixtures["pr_diff.patch"] {
		t.Fatalf("unexpected pull request %+v", pr)
	}
}

func TestContextRejectsPushDuringRead(t *testing.T) {
	head := testHead
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pulls/7":
			fmt.Fprintf(w, `{"head":{"sha":"%s"},"base":{"sha":"%s"}}`, head, testBase)
		case "/compare/" + testBase + "..." + testHead:
			if strings.Contains(r.Header.Get("Accept"), "diff") {
				head = testBase
				fmt.Fprint(w, "new diff")
				return
			}
			fmt.Fprintf(w, `{"merge_base_commit":{"sha":"%s"}}`, testBase)
		default:
			fmt.Fprint(w, "[]")
		}
	})
	if _, err := g.PRContext(t.Context()); err == nil {
		t.Fatal("accepted a diff for another head")
	}
}

func TestPRContextRejectsAnEditDuringReadAndAcceptsTheStableRevision(t *testing.T) {
	const mergeBase = "3333333333333333333333333333333333333333"
	for _, tc := range []struct {
		name, title, body, base string
	}{
		{"title", "Export filtered invoices", "Export all rows.", testBase},
		{"body", "Export invoices", "Export selected rows.", testBase},
		{"base tip", "Export invoices", "Export all rows.", "4444444444444444444444444444444444444444"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			title, body, base := "Export invoices", "Export all rows.", testBase
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/pulls/7":
					fmt.Fprintf(w, `{"title":%q,"body":%q,"head":{"sha":%q},"base":{"sha":%q}}`, title, body, testHead, base)
				case "/compare/" + base + "..." + testHead:
					if strings.Contains(r.Header.Get("Accept"), "diff") {
						title, body, base = tc.title, tc.body, tc.base
						return
					}
					fmt.Fprintf(w, `{"merge_base_commit":{"sha":%q}}`, mergeBase)
				case "/pulls/7/commits", "/pulls/7/files":
					fmt.Fprint(w, "[]")
				default:
					http.NotFound(w, r)
				}
			})
			if got, err := g.PRContext(t.Context()); got != nil || err == nil || !strings.Contains(err.Error(), "pull request changed") {
				t.Fatalf("accepted mixed inputs or refused for the wrong reason: %+v, %v", got, err)
			}
			got, err := g.PRContext(t.Context())
			if err != nil || got.Title != tc.title || got.Body != tc.body || got.Head.SHA != testHead || got.Base.SHA != mergeBase {
				t.Fatalf("expected the stable inputs with the same head and merge base: %+v, %v", got, err)
			}
		})
	}
}

func TestContextRejectsTruncatedPages(t *testing.T) {
	for _, field := range []string{"changed_files", "commits"} {
		t.Run(field, func(t *testing.T) {
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/pulls/7":
					fmt.Fprintf(w, `{"head":{"sha":"%s"},"base":{"sha":"%s"},"%s":2}`, testHead, testBase, field)
				case "/compare/" + testBase + "..." + testHead:
					fmt.Fprintf(w, `{"merge_base_commit":{"sha":"%s"}}`, testBase)
				default:
					fmt.Fprint(w, "[]")
				}
			})
			if _, err := g.PRContext(t.Context()); err == nil {
				t.Fatal("accepted truncated pages")
			}
		})
	}
}

func TestTestAuditRuleOnTheTestLine(t *testing.T) {
	for _, rule := range []string{"revert-check-pass", "weak-test"} {
		t.Run(rule, func(t *testing.T) {
			posted := false
			g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					fmt.Fprint(w, "[]")
					return
				}
				var p struct {
					Body, Path string
					Line       int
				}
				if json.NewDecoder(r.Body).Decode(&p) != nil || p.Path != "csv_test.go" || p.Line != 6 || !strings.Contains(p.Body, rule) {
					t.Errorf("inline: %+v", p)
				}
				posted = true
				fmt.Fprint(w, `{"id":1}`)
			})
			err := g.PostInlineFindings(t.Context(), testHead, []contract.Finding{{Path: "csv_test.go", Line: 6, Rule: rule, Title: "CSV export", Body: "Check the result."}})
			if err != nil || !posted {
				t.Fatalf("missing finding: %v", err)
			}
		})
	}
}

func TestDispatchRequiresAFullCommitOnTheDefaultBranch(t *testing.T) {
	for _, test := range []struct {
		size   int
		branch string
		valid  bool
	}{{40, "main", true}, {41, "main", false}, {64, "main", true}, {64, "other", false}} {
		var event WorkflowEvent
		event.Repository.FullName = "acme/app"
		event.Repository.Branch = "main"
		event.Action = "completed"
		event.Run.ID = 42
		event.Run.Event = "workflow_dispatch"
		event.Run.Path = ".github/workflows/fc-verify.yml"
		event.Run.Branch = test.branch
		event.Run.Head = testHead
		sha := strings.Repeat("b", test.size)
		event.Run.Title = "fc verify 7 " + sha
		err := event.Validate("acme/app", 42, testHead)
		if (err == nil) != test.valid || err == nil && event.Run.Head != sha {
			t.Fatalf("%+v: %v", test, err)
		}
	}
}

func TestContextRejectsIncompleteComparison(t *testing.T) {
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pulls/7":
			fmt.Fprintf(w, `{"head":{"sha":"%s"},"base":{"sha":"%s"},"changed_files":1}`, testHead, testBase)
		case "/compare/" + testBase + "..." + testHead:
			if !strings.Contains(r.Header.Get("Accept"), "diff") {
				fmt.Fprintf(w, `{"merge_base_commit":{"sha":"%s"}}`, testBase)
			}
		case "/pulls/7/files":
			fmt.Fprint(w, `[{"filename":"a.go"}]`)
		default:
			fmt.Fprint(w, "[]")
		}
	})
	if _, err := g.PRContext(t.Context()); err == nil {
		t.Fatal("accepted an empty diff for a changed file")
	}
}

func TestPagesStopAtACumulativeBudget(t *testing.T) {
	// Each page stays under the per-response cap, but the accumulated bytes
	// must still stop the walk.
	const size = 23 << 20
	body := `[{"id":1,"body":"` + strings.Repeat("x", size) + `"}]`
	if len(body) > 32<<20 {
		t.Fatal("fixture page exceeds the per-response cap")
	}
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/issues/7/comments" {
			t.Errorf("unexpected request %v", r.URL.Path)
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 3 {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s/issues/7/comments?per_page=100&page=%d>; rel="next"`, r.Host, testRepo, page+1))
		}
		fmt.Fprint(w, body)
	})
	if _, err := pages[posted](t.Context(), g, "/issues/7/comments"); err == nil || !strings.Contains(err.Error(), "exceed") {
		t.Fatalf("cumulative budget: %v", err)
	}
}

func TestClaimCorrectionConcurrentDeliveries(t *testing.T) {
	var calls atomic.Int32
	g := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		var reaction struct{ Content string }
		if r.Method != http.MethodPost || r.URL.Path != "/issues/comments/14/reactions" ||
			json.NewDecoder(r.Body).Decode(&reaction) != nil || reaction.Content != "eyes" {
			t.Errorf("unexpected reaction: %s %s %+v", r.Method, r.URL.Path, reaction)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusCreated)
		} else {
			w.WriteHeader(http.StatusOK)
		}
	})
	var winners atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			won, err := g.ClaimCorrection(t.Context(), 14)
			if err != nil {
				t.Error(err)
			}
			if won {
				winners.Add(1)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 2 || winners.Load() != 1 {
		t.Fatalf("received %d claims and %d winners", calls.Load(), winners.Load())
	}
}

func TestClaimCorrectionFailsClosedWithoutRetry(t *testing.T) {
	for _, status := range []int{201, 202, 204, 403, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			g := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "0")
				if status == 201 {
					w.Header().Set("Content-Length", "4") // truncated response
				}
				w.WriteHeader(status)
			})
			if won, err := g.ClaimCorrection(t.Context(), 0); won || err == nil || calls.Load() != 0 {
				t.Fatalf("invalid ID: won=%v err=%v calls=%d", won, err, calls.Load())
			}
			if won, err := g.ClaimCorrection(t.Context(), 14); won || err == nil || calls.Load() != 1 {
				t.Fatalf("won=%v err=%v calls=%d", won, err, calls.Load())
			}
		})
	}
}
