package gitlab

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func TestSummaryIsStickyAndOwned(t *testing.T) {
	var creates, edits int
	var saved string
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + mrPath:
			fmt.Fprint(w, metadata)
		case "GET /api/v4/user":
			fmt.Fprint(w, `{"id":5}`)
		case "GET " + mrPath + "/notes":
			fmt.Fprint(w, `[{"id":1,"author":{"id":99},"body":"<!-- fc-summary -->"}`)
			if saved != "" {
				fmt.Fprintf(w, `,{"id":2,"author":{"id":5},"body":%q}`, saved)
			}
			fmt.Fprint(w, "]")
		case "POST " + mrPath + "/notes", "PUT " + mrPath + "/notes/2":
			if r.Method == "POST" {
				creates++
			} else {
				edits++
			}
			var p struct{ Body string }
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				t.Error(err)
			}
			saved = p.Body
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	for _, body := range []string{"initial", "final\n<!-- fc-summary -->"} {
		if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: head, Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	if creates != 1 || edits != 1 || saved != "final\n\n<!-- fc-summary -->" {
		t.Fatalf("creates %d edits %d note %q", creates, edits, saved)
	}
}

func TestStaleHeadNeverWrites(t *testing.T) {
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.EscapedPath() != mrPath {
			t.Error("unexpected request", r.URL)
		}
		fmt.Fprint(w, metadata)
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: base}); err == nil {
		t.Error("posted stale summary")
	}
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: base, Conclusion: "success"}); err == nil {
		t.Error("posted stale status")
	}
}

func TestCommitStatusRetry(t *testing.T) {
	for conclusion, state := range map[string]string{"success": "success", "neutral": "skipped", "failure": "failed", "action_required": "failed"} {
		t.Run(conclusion, func(t *testing.T) {
			posts := 0
			g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fsub%2Fdemo")
				switch path {
				case "/merge_requests/7":
					fmt.Fprint(w, metadata)
				case "/repository/commits/" + head + "/statuses":
					if posts == 0 {
						fmt.Fprint(w, "[]")
						return
					}
					fmt.Fprintf(w, `[{"sha":%q,"name":"feature-complete","status":%q,"description":"Review","author":{"id":5}}]`, head, state)
				case "/statuses/" + head:
					var p struct{ State, Name, Description string }
					if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
						t.Error(err)
					}
					if r.Method != "POST" || p.State != state || p.Name != "feature-complete" || p.Description != "Review" {
						t.Errorf("bad status %+v", p)
					}
					posts++
				case "/api/v4/user":
					fmt.Fprint(w, `{"id":5}`)
				default:
					t.Errorf("unexpected URL %s", r.URL)
					http.NotFound(w, r)
				}
			})
			for range 2 {
				if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: conclusion, Title: "Review"}); err != nil {
					t.Fatal(err)
				}
			}
			if posts != 1 {
				t.Fatalf("posted %d times", posts)
			}
		})
	}
}

func TestAmbiguousWriteIsNotRetried(t *testing.T) {
	var writes int
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.EscapedPath() != mrPath+"/notes" {
			t.Error("unexpected request", r.URL)
		}
		writes++
		w.WriteHeader(http.StatusBadGateway)
	})
	if err := g.PostIssueComment(t.Context(), "note"); err == nil || writes != 1 {
		t.Fatalf("got %d writes and error %v", writes, err)
	}
}

func TestCommitStatusRefusesHeadChangedDuringLookup(t *testing.T) {
	reads := 0
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case mrPath:
			reads++
			if reads == 1 {
				fmt.Fprint(w, metadata)
				return
			}
			fmt.Fprint(w, strings.ReplaceAll(metadata, head, base))
		case "/api/v4/user":
			fmt.Fprint(w, `{"id":5}`)
		case "/api/v4/projects/group%2Fsub%2Fdemo/repository/commits/" + head + "/statuses":
			fmt.Fprint(w, "[]")
		default:
			t.Error("unexpected write or lookup", r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success"}); err == nil || reads != 2 {
		t.Fatalf("expected changed head rejection, got %d reads, %v", reads, err)
	}
}
