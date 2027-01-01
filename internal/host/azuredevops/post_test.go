package azuredevops

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func TestStickyCreatesThenEditsOwnHighest(t *testing.T) {
	var creates, edits int
	var saved, patched string
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "GET /acme/_apis/connectionData":
			fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
		case "GET " + commitPath + "/threads":
			if saved == "" {
				fmt.Fprint(w, `{"value":[]}`)
				return
			}
			fmt.Fprintf(w, `{"value":[
				{"id":99,"comments":[{"id":99,"content":"not mine\n\n%s","author":{"id":"other"}}]},
				{"id":3,"comments":[{"id":3,"content":"old\n\n%s","author":{"id":"me"}}]},
				{"id":7,"comments":[{"id":7,"content":%q,"author":{"id":"me"}}]}
			]}`, summaryMarker, summaryMarker, saved)
		case "POST " + commitPath + "/threads":
			creates++
			var payload struct {
				Comments []struct{ Content string }
				Status   string
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			if payload.Status != "closed" || len(payload.Comments) != 1 {
				t.Errorf("unexpected create payload: %+v", payload)
			}
			saved = payload.Comments[0].Content
		case "PATCH " + commitPath + "/threads/7/comments/7":
			edits++
			patched = r.URL.EscapedPath()
			var payload struct{ Content string }
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			saved = payload.Content
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	for _, body := range []string{"initial", "final\n\n" + summaryMarker} {
		if err := gateway.PostSummary(t.Context(), forge.Summary{HeadSHA: headSHA, Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	if creates != 1 || edits != 1 || saved != "final\n\n"+summaryMarker || patched != commitPath+"/threads/7/comments/7" {
		t.Fatalf("creates %d edits %d saved %q patched %q", creates, edits, saved, patched)
	}
}

func TestStickyRejectsUnknownMarkerAndMissingIdentity(t *testing.T) {
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unknown marker made a request: %s", r.URL)
		http.NotFound(w, r)
	})
	if err := gateway.UpsertStickyComment(t.Context(), "<!-- fc-other -->", "body"); err == nil {
		t.Fatal("accepted unknown marker")
	}
	anonymous := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() == "/acme/_apis/connectionData" {
			fmt.Fprint(w, `{"authenticatedUser":{"id":""}}`)
			return
		}
		t.Errorf("missing identity made a later request: %s", r.URL)
		http.NotFound(w, r)
	})
	if err := anonymous.UpsertStickyComment(t.Context(), criteriaMarker, "body"); err == nil {
		t.Fatal("accepted missing identity")
	}
}

func TestStaleHeadNeverWrites(t *testing.T) {
	var writes int
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.EscapedPath() == iterationPath {
			fmt.Fprint(w, iterationsJSON(baseSHA, baseSHA, tipSHA))
			return
		}
		if r.Method != http.MethodGet {
			writes++
		}
		fmt.Fprint(w, `{"value":[]}`)
	})
	if err := gateway.PostSummary(t.Context(), forge.Summary{HeadSHA: headSHA, Body: "body"}); err == nil {
		t.Fatal("posted stale summary")
	}
	if writes != 0 {
		t.Fatalf("writes = %d", writes)
	}
}

func TestHeadChangedDuringListingRejectsWrite(t *testing.T) {
	iterations, writes := 0, 0
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + iterationPath:
			iterations++
			if iterations == 1 {
				fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
			} else {
				fmt.Fprint(w, iterationsJSON(baseSHA, baseSHA, tipSHA))
			}
		case "GET /acme/_apis/connectionData":
			fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
		case "GET " + commitPath + "/threads":
			fmt.Fprint(w, `{"value":[]}`)
		default:
			if r.Method != http.MethodGet {
				writes++
			}
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	if err := gateway.PostSummary(t.Context(), forge.Summary{HeadSHA: headSHA, Body: "body"}); err == nil || writes != 0 {
		t.Fatalf("accepted changed head: writes %d err %v", writes, err)
	}
}

func TestIssueCommentCreatesClosedThread(t *testing.T) {
	var body string
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.EscapedPath() != commitPath+"/threads" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		var payload struct {
			Comments []struct{ Content string }
			Status   string
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		body = payload.Comments[0].Content
		if payload.Status != "closed" {
			t.Errorf("status = %q", payload.Status)
		}
	})
	if err := gateway.PostIssueComment(t.Context(), "notice"); err != nil {
		t.Fatal(err)
	}
	if body != "notice" {
		t.Fatalf("body = %q", body)
	}
}

func TestSetCheckRunMappingsAndIdempotence(t *testing.T) {
	for conclusion, state := range map[string]string{
		"success": "succeeded", "failure": "failed", "action_required": "failed", "neutral": "notApplicable",
	} {
		t.Run(conclusion, func(t *testing.T) {
			var posts int
			var payload map[string]any
			gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.EscapedPath() {
				case "GET " + iterationPath:
					fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
				case "GET /acme/_apis/connectionData":
					fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
				case "GET " + commitPath + "/statuses":
					if posts == 0 {
						fmt.Fprint(w, `{"value":[]}`)
						return
					}
					fmt.Fprintf(w, `{"value":[{"state":%q,"description":%q,"targetUrl":%q,"iterationId":2,"createdBy":{"id":"me"},"context":{"name":"feature-complete"}}]}`,
						payload["state"], strings.TrimSpace(payload["description"].(string)), payload["targetUrl"])
				case "POST " + commitPath + "/statuses":
					posts++
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Error(err)
					}
					context := payload["context"].(map[string]any)
					if payload["state"] != state || context["name"] != "feature-complete" || context["genre"] != "feature-complete" || payload["targetUrl"] != "https://dev.azure.com/acme/project/_git/repo/pullrequest/7" {
						t.Errorf("unexpected payload: %+v", payload)
					}
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			})
			for range 2 {
				if err := gateway.SetCheckRun(t.Context(), forge.CheckRun{
					HeadSHA: headSHA, Conclusion: conclusion, Title: "  Review  ",
					DetailsURL: " https://dev.azure.com/acme/project/_git/repo/pullrequest/7 ",
				}); err != nil {
					t.Fatal(err)
				}
			}
			if posts != 1 || payload["description"] != "Review" || payload["iterationId"] != float64(2) {
				t.Fatalf("posts %d payload %+v", posts, payload)
			}
		})
	}
}

func TestSetCheckRunRejectsBadInput(t *testing.T) {
	for _, tc := range []struct {
		name       string
		check      forge.CheckRun
		head       string
		expectRead bool
	}{
		{"unknown conclusion", forge.CheckRun{HeadSHA: headSHA, Conclusion: "weird"}, headSHA, false},
		{"bad URL", forge.CheckRun{HeadSHA: headSHA, Conclusion: "success", DetailsURL: "http://dev.azure.com/x"}, headSHA, false},
		{"stale head", forge.CheckRun{HeadSHA: headSHA, Conclusion: "success"}, baseSHA, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads, writes := 0, 0
			gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.EscapedPath() == iterationPath {
					reads++
					fmt.Fprint(w, iterationsJSON(tc.head, baseSHA, tipSHA))
					return
				}
				if r.Method != http.MethodGet {
					writes++
				}
				t.Errorf("unexpected request %s %s", r.Method, r.URL)
				http.NotFound(w, r)
			})
			err := gateway.SetCheckRun(t.Context(), tc.check)
			if err == nil || writes != 0 || (reads > 0) != tc.expectRead {
				t.Fatalf("reads %d writes %d err %v", reads, writes, err)
			}
		})
	}
}

func TestSetCheckRunHeadChangedDuringLookup(t *testing.T) {
	iterations, writes := 0, 0
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case iterationPath:
			iterations++
			if iterations == 1 {
				fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
			} else {
				fmt.Fprint(w, iterationsJSON(baseSHA, baseSHA, tipSHA))
			}
		case "/acme/_apis/connectionData":
			fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
		case commitPath + "/statuses":
			fmt.Fprint(w, `{"value":[]}`)
		default:
			if r.Method != http.MethodGet {
				writes++
			}
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	err := gateway.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: headSHA, Conclusion: "success"})
	if err == nil || writes != 0 {
		t.Fatalf("accepted changed head: writes %d err %v", writes, err)
	}
}

func TestStatusWriteIsNotRetried(t *testing.T) {
	var posts int
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "/acme/_apis/connectionData":
			fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
		case commitPath + "/statuses":
			if r.Method == http.MethodPost {
				posts++
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			fmt.Fprint(w, `{"value":[]}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	if err := gateway.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: headSHA, Conclusion: "success"}); err == nil || posts != 1 {
		t.Fatalf("posts %d err %v", posts, err)
	}
}

func TestSetCheckRunOtherStatusDoesNotSuppress(t *testing.T) {
	const url = "https://dev.azure.com/acme/project/_git/repo/pullrequest/7"
	for _, tc := range []struct{ name, entry string }{
		{"old iteration", `{"state":"succeeded","description":"Review","targetUrl":` + fmt.Sprintf("%q", url) + `,"iterationId":1,"createdBy":{"id":"me"},"context":{"name":"feature-complete"}}`},
		{"other author", `{"state":"succeeded","description":"Review","targetUrl":` + fmt.Sprintf("%q", url) + `,"iterationId":2,"createdBy":{"id":"other"},"context":{"name":"feature-complete"}}`},
		{"other author while lookup failed", `{"state":"succeeded","description":"Review","targetUrl":` + fmt.Sprintf("%q", url) + `,"iterationId":2,"createdBy":{"id":"other"},"context":{"name":"feature-complete"}}`},
		{"no author while lookup failed", `{"state":"succeeded","description":"Review","targetUrl":` + fmt.Sprintf("%q", url) + `,"iterationId":2,"context":{"name":"feature-complete"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts int
			var payload map[string]any
			gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.EscapedPath() {
				case "GET " + iterationPath:
					fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
				case "GET /acme/_apis/connectionData":
					if tc.name == "other author while lookup failed" || tc.name == "no author while lookup failed" {
						fmt.Fprint(w, `{"authenticatedUser":{"id":""}}`)
						return
					}
					fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
				case "GET " + commitPath + "/statuses":
					fmt.Fprint(w, `{"value":[`+tc.entry+`]}`)
				case "POST " + commitPath + "/statuses":
					posts++
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Error(err)
					}
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			})
			if err := gateway.SetCheckRun(t.Context(), forge.CheckRun{
				HeadSHA: headSHA, Conclusion: "success", Title: "Review", DetailsURL: url,
			}); err != nil {
				t.Fatal(err)
			}
			if posts != 1 || payload["iterationId"] != float64(2) {
				t.Fatalf("posts %d payload %+v", posts, payload)
			}
		})
	}
}

func TestSetCheckRunComparesStatusDates(t *testing.T) {
	const url = "https://dev.azure.com/acme/project/_git/repo/pullrequest/7"
	entry := func(state, updated, created string) string {
		return fmt.Sprintf(`{"state":%q,"description":"Review","targetUrl":%q,"iterationId":2,"createdBy":{"id":"me"},"updatedDate":%q,"creationDate":%q,"context":{"name":"feature-complete"}}`, state, url, updated, created)
	}
	for _, tc := range []struct {
		name  string
		list  string
		posts int
	}{
		{"newest date wins", `[` + entry("failed", "2026-01-02T00:00:00Z", "") + `,` + entry("succeeded", "2026-01-01T00:00:00Z", "") + `]`, 1},
		{"order independent", `[` + entry("succeeded", "2026-01-01T00:00:00Z", "") + `,` + entry("failed", "2026-01-02T00:00:00Z", "") + `]`, 1},
		{"creationDate fallback", `[` + entry("failed", "", "2026-01-02T00:00:00Z") + `,` + entry("succeeded", "", "2026-01-01T00:00:00Z") + `]`, 1},
		{"undated keeps first", `[` + entry("succeeded", "", "") + `,` + entry("failed", "", "") + `]`, 0},
		{"parseable beats unparseable first", `[` + entry("succeeded", "not-a-time", "") + `,` + entry("failed", "2026-01-02T00:00:00Z", "") + `]`, 1},
		{"unparseable candidate keeps first", `[` + entry("succeeded", "", "") + `,` + entry("failed", "not-a-time", "") + `]`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts int
			gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.EscapedPath() {
				case "GET " + iterationPath:
					fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
				case "GET /acme/_apis/connectionData":
					fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
				case "GET " + commitPath + "/statuses":
					fmt.Fprint(w, `{"value":`+tc.list+`}`)
				case "POST " + commitPath + "/statuses":
					posts++
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			})
			if err := gateway.SetCheckRun(t.Context(), forge.CheckRun{
				HeadSHA: headSHA, Conclusion: "success", Title: "Review", DetailsURL: url,
			}); err != nil {
				t.Fatal(err)
			}
			if posts != tc.posts {
				t.Fatalf("posts %d want %d", posts, tc.posts)
			}
		})
	}
}

func TestStickyEmptyBodyIsIdempotent(t *testing.T) {
	var creates, edits int
	var saved string
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "GET /acme/_apis/connectionData":
			fmt.Fprint(w, `{"authenticatedUser":{"id":"me"}}`)
		case "GET " + commitPath + "/threads":
			if saved == "" {
				fmt.Fprint(w, `{"value":[]}`)
				return
			}
			fmt.Fprintf(w, `{"value":[{"id":7,"comments":[{"id":7,"content":%q,"author":{"id":"me"}}]}]}`, saved)
		case "POST " + commitPath + "/threads":
			creates++
			var payload struct {
				Comments []struct{ Content string }
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			saved = payload.Comments[0].Content
		case "PATCH " + commitPath + "/threads/7/comments/7":
			edits++
			var payload struct{ Content string }
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			saved = payload.Content
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	for range 2 {
		if err := gateway.PostSummary(t.Context(), forge.Summary{HeadSHA: headSHA, Body: "  "}); err != nil {
			t.Fatal(err)
		}
	}
	if creates != 1 || edits != 1 {
		t.Fatalf("creates %d edits %d", creates, edits)
	}
}
