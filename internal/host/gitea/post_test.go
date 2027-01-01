package gitea

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func TestSummaryIsStickyAndOwned(t *testing.T) {
	var creates, edits int
	var saved string
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token fixture" {
			t.Error("missing authentication")
		}
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + prPath:
			fmt.Fprint(w, metadata)
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"id":5,"login":"bot"}`)
		case "GET " + issueComments:
			if r.URL.Query().Get("page") != "1" {
				fmt.Fprint(w, "[]")
				return
			}
			fmt.Fprint(w, `[{"id":1,"user":{"login":"dev"},"body":"<!-- fc-summary -->"}`)
			if saved != "" {
				fmt.Fprintf(w, `,{"id":2,"user":{"login":"bot"},"body":%q}`, saved)
			}
			fmt.Fprint(w, "]")
		case "POST " + issueComments, "PATCH /api/v1/repos/owner/repo/issues/comments/2":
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

func TestStickyMarkerRules(t *testing.T) {
	var posts int
	var saved string
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"id":5,"login":"bot"}`)
		case "GET " + issueComments:
			fmt.Fprint(w, "[]")
		case "POST " + issueComments:
			posts++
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
	if err := g.UpsertStickyComment(t.Context(), criteriaMarker, "body <!-- fc-criteria --> more <!-- fc-criteria -->"); err != nil {
		t.Fatal(err)
	}
	if posts != 1 || saved != "body  more\n\n"+criteriaMarker {
		t.Fatalf("posts %d saved %q", posts, saved)
	}
	if err := g.UpsertStickyComment(t.Context(), "<!-- fc-other -->", "x"); err == nil {
		t.Error("accepted an unknown marker")
	}
	if posts != 1 {
		t.Errorf("unknown marker wrote %d times", posts)
	}
}

func TestStickyEditsHighestOwnedComment(t *testing.T) {
	var patched int64
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + prPath:
			fmt.Fprint(w, metadata)
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"id":5,"login":"bot"}`)
		case "GET " + issueComments:
			if r.URL.Query().Get("page") != "1" {
				fmt.Fprint(w, "[]")
				return
			}
			fmt.Fprint(w, `[{"id":1,"user":{"login":"bot"},"body":"one\n\n<!-- fc-summary -->"},{"id":3,"user":{"login":"dev"},"body":"three\n\n<!-- fc-summary -->"},{"id":5,"user":{"login":"bot"},"body":"five\n\n<!-- fc-summary -->"}]`)
		case "PATCH /api/v1/repos/owner/repo/issues/comments/5":
			patched = 5
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: head, Body: "new"}); err != nil {
		t.Fatal(err)
	}
	if patched != 5 {
		t.Fatalf("patched comment %d, want 5", patched)
	}
}

func TestStickyReadsEveryPage(t *testing.T) {
	var patched bool
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + prPath:
			fmt.Fprint(w, metadata)
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"id":5,"login":"bot"}`)
		case "GET " + issueComments:
			// Page 1 is short: a capped Gitea page proves nothing.
			switch r.URL.Query().Get("page") {
			case "1":
				fmt.Fprint(w, `[{"id":1,"user":{"login":"dev"},"body":"one"},{"id":2,"user":{"login":"dev"},"body":"two"}]`)
			case "2":
				fmt.Fprint(w, `[{"id":7,"user":{"login":"bot"},"body":"seven\n\n<!-- fc-summary -->"}]`)
			default:
				fmt.Fprint(w, "[]")
			}
		case "PATCH /api/v1/repos/owner/repo/issues/comments/7":
			patched = true
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: head, Body: "new"}); err != nil {
		t.Fatal(err)
	}
	if !patched {
		t.Error("a comment on a later page was not edited")
	}
}

func TestStaleHeadNeverWrites(t *testing.T) {
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.EscapedPath() != prPath {
			t.Error("unexpected request", r.URL)
		}
		fmt.Fprint(w, metadata)
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: base}); err == nil {
		t.Error("posted a stale summary")
	}
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: base, Conclusion: "success"}); err == nil {
		t.Error("posted a stale status")
	}
}

func TestHeadChangedDuringStickyListing(t *testing.T) {
	reads, writes := 0, 0
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + prPath:
			reads++
			if reads == 1 {
				fmt.Fprint(w, metadata)
				return
			}
			fmt.Fprint(w, strings.ReplaceAll(metadata, head, base))
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"id":5,"login":"bot"}`)
		case "GET " + issueComments:
			fmt.Fprint(w, "[]")
		default:
			writes++
			t.Errorf("unexpected write: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: head, Body: "x"}); err == nil || writes != 0 {
		t.Fatalf("expected a changed-head rejection, got %d writes and %v", writes, err)
	}
}

func TestPostingIdentityIsRequired(t *testing.T) {
	var posts int
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + prPath:
			fmt.Fprint(w, metadata)
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"id":5}`)
		case "GET " + issueComments:
			fmt.Fprint(w, `[{"id":1,"user":{"login":"bot"},"body":"<!-- fc-summary -->"}]`)
		case "POST " + issueComments, "PATCH /api/v1/repos/owner/repo/issues/comments/1":
			posts++
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.PostSummary(t.Context(), forge.Summary{HeadSHA: head, Body: "x"}); err == nil {
		t.Error("posted without a posting identity")
	}
	if posts != 0 {
		t.Errorf("wrote %d times without an identity", posts)
	}
}

func TestAmbiguousWriteIsNotRetried(t *testing.T) {
	var writes int
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.EscapedPath() != issueComments {
			t.Error("unexpected request", r.URL)
		}
		writes++
		w.WriteHeader(http.StatusBadGateway)
	})
	if err := g.PostIssueComment(t.Context(), "note"); err == nil || writes != 1 {
		t.Fatalf("got %d writes and error %v", writes, err)
	}
}

func TestCommitStatus(t *testing.T) {
	for conclusion, state := range map[string]string{"success": "success", "failure": "failure", "action_required": "failure", "neutral": "success"} {
		t.Run(conclusion, func(t *testing.T) {
			posts := 0
			g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "token fixture" {
					t.Error("missing authentication")
				}
				path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/repos/owner/repo")
				switch path {
				case "/pulls/7":
					fmt.Fprint(w, metadata)
				case "/commits/" + head + "/statuses":
					if r.URL.Query().Get("page") != "1" {
						fmt.Fprint(w, "[]")
						return
					}
					if posts == 0 {
						fmt.Fprint(w, "[]")
						return
					}
					fmt.Fprintf(w, `[{"state":%q,"context":"feature-complete","description":"Review"}]`, state)
				case "/statuses/" + head:
					var p struct {
						State, Context, Description string
						TargetURL                   *string `json:"target_url"`
					}
					if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
						t.Error(err)
					}
					if r.Method != "POST" || p.State != state || p.Context != verdict.CheckRunName || p.Description != "Review" || p.TargetURL != nil {
						t.Errorf("bad status %+v", p)
					}
					posts++
					w.WriteHeader(http.StatusCreated)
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

func TestCommitStatusAcceptsStatusField(t *testing.T) {
	posts := 0
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/repos/owner/repo")
		switch path {
		case "/pulls/7":
			fmt.Fprint(w, metadata)
		case "/commits/" + head + "/statuses":
			if r.URL.Query().Get("page") != "1" {
				fmt.Fprint(w, "[]")
				return
			}
			if posts == 0 {
				fmt.Fprint(w, "[]")
				return
			}
			fmt.Fprint(w, `[{"status":"success","context":"feature-complete","description":"Review"}]`)
		case "/statuses/" + head:
			posts++
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected URL %s", r.URL)
			http.NotFound(w, r)
		}
	})
	for range 2 {
		if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success", Title: "Review"}); err != nil {
			t.Fatal(err)
		}
	}
	if posts != 1 {
		t.Fatalf("posted %d times", posts)
	}
}

func TestCommitStatusTruncatesDescription(t *testing.T) {
	posts := 0
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/repos/owner/repo")
		switch path {
		case "/pulls/7":
			fmt.Fprint(w, metadata)
		case "/commits/" + head + "/statuses":
			if r.URL.Query().Get("page") != "1" {
				fmt.Fprint(w, "[]")
				return
			}
			if posts == 0 {
				fmt.Fprint(w, "[]")
				return
			}
			fmt.Fprintf(w, `[{"state":"success","context":"feature-complete","description":%q}]`, strings.Repeat("x", 255))
		case "/statuses/" + head:
			var p struct{ Description string }
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				t.Error(err)
			}
			if p.Description != strings.Repeat("x", 255) {
				t.Errorf("description length %d", len(p.Description))
			}
			posts++
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected URL %s", r.URL)
			http.NotFound(w, r)
		}
	})
	for range 2 {
		if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success", Title: strings.Repeat("x", 300)}); err != nil {
			t.Fatal(err)
		}
	}
	if posts != 1 {
		t.Fatalf("posted %d times", posts)
	}
}

func TestCommitStatusRejects(t *testing.T) {
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	})
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "weird"}); err == nil {
		t.Error("accepted an unknown conclusion")
	}
}

func TestCommitStatusDetailsURL(t *testing.T) {
	var posted struct {
		State, Context, Description string
		TargetURL                   string `json:"target_url"`
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case prPath:
			fmt.Fprint(w, metadata)
		case "/api/v1/repos/owner/repo/commits/" + head + "/statuses":
			fmt.Fprint(w, "[]")
		case "/api/v1/repos/owner/repo/statuses/" + head:
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected URL %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	loc, err := forge.ParsePRURL(s.URL + "/owner/repo/pulls/7")
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(loc, s.URL, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	g.client.Transport = s.Client().Transport
	host := strings.TrimPrefix(s.URL, "https://")
	for _, u := range []string{"http://" + host + "/x", "https://other.example/x", "https://user@" + host + "/x"} {
		if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success", DetailsURL: u}); err == nil {
			t.Errorf("accepted details URL %s", u)
		}
	}
	// Whitespace around the title and URL is trimmed before sending.
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success", Title: " Review ", DetailsURL: " https://" + host + "/x "}); err != nil {
		t.Fatalf("rejected a matching details URL: %v", err)
	}
	if posted.TargetURL != "https://"+host+"/x" || posted.State != "success" || posted.Context != verdict.CheckRunName || posted.Description != "Review" {
		t.Errorf("bad status payload %+v", posted)
	}
}

func TestAmbiguousStatusWriteIsNotRetried(t *testing.T) {
	var posts int
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case prPath:
			fmt.Fprint(w, metadata)
		case "/api/v1/repos/owner/repo/commits/" + head + "/statuses":
			fmt.Fprint(w, "[]")
		case "/api/v1/repos/owner/repo/statuses/" + head:
			posts++
			w.WriteHeader(http.StatusBadGateway)
		default:
			t.Errorf("unexpected URL %s", r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success"}); err == nil || posts != 1 {
		t.Fatalf("got %d posts and error %v", posts, err)
	}
}

func TestCommitStatusRefusesHeadChangedDuringLookup(t *testing.T) {
	reads := 0
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case prPath:
			reads++
			if reads == 1 {
				fmt.Fprint(w, metadata)
				return
			}
			fmt.Fprint(w, strings.ReplaceAll(metadata, head, base))
		case "/api/v1/repos/owner/repo/commits/" + head + "/statuses":
			fmt.Fprint(w, "[]")
		default:
			t.Error("unexpected write or lookup", r.URL)
			http.NotFound(w, r)
		}
	})
	if err := g.SetCheckRun(t.Context(), forge.CheckRun{HeadSHA: head, Conclusion: "success"}); err == nil || reads != 2 {
		t.Fatalf("expected a changed-head rejection, got %d reads and %v", reads, err)
	}
}
