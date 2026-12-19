package gitlab

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const (
	mrPath   = "/api/v4/projects/group%2Fsub%2Fdemo/merge_requests/7"
	head     = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base     = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	metadata = `{"iid":7,"title":"Export","description":"Details","source_project_id":12,"target_project_id":5,"source_branch":"topic","target_branch":"main","changes_count":"2","sha":"` + head + `","diff_refs":{"base_sha":"` + base + `","head_sha":"` + head + `"}}`
)

func fixture(t *testing.T, handler http.HandlerFunc) *Gateway {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	loc, err := forge.ParsePRURL(s.URL + "/group/sub/demo/-/merge_requests/7")
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(loc, s.URL, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	g.client.Transport = s.Client().Transport
	return g
}

func TestReadMergeRequest(t *testing.T) {
	for _, problem := range []string{"", "missing project", "changed head", "capped", "truncated", "foreign redirect", "wrong page", "missing patch", "empty commits", "bad commit", "missing head", "unsafe path", "too large"} {
		t.Run("context/"+problem, func(t *testing.T) {
			reads := 0
			g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("PRIVATE-TOKEN") != "fixture" || r.Method != "GET" {
					t.Error("missing authentication or unexpected write")
				}
				switch r.URL.EscapedPath() {
				case mrPath:
					reads++
					body := metadata
					switch problem {
					case "missing project":
						body = strings.Replace(body, "12", "null", 1)
					case "changed head":
						if reads > 1 {
							body = strings.ReplaceAll(body, head, base)
						}
					case "capped":
						body = strings.Replace(body, `"2"`, `"1000+"`, 1)
					case "foreign redirect":
						http.Redirect(w, r, "/unexpected", http.StatusFound)
						return
					}
					fmt.Fprint(w, body)
				case mrPath + "/commits":
					switch problem {
					case "empty commits":
						fmt.Fprint(w, "[]")
						return
					case "bad commit":
						fmt.Fprint(w, `[{"id":"bad"}]`)
						return
					case "missing head":
						fmt.Fprint(w, `[{"id":"`+base+`"}]`)
						return
					}
					fmt.Fprint(w, `[{"id":"`+head+`","message":"second"},{"id":"`+base+`","message":"first"}]`)
				case mrPath + "/diffs":
					switch problem {
					case "unsafe path":
						fmt.Fprint(w, `[{"new_path":"../file"},{"new_path":"ok"}]`)
						return
					case "too large":
						fmt.Fprint(w, `[{"new_path":"a","too_large":true},{"new_path":"z"}]`)
						return
					}
					if r.URL.Query().Get("page") == "2" {
						fmt.Fprint(w, `[{"new_path":"a","old_path":"old","renamed_file":true}]`)
						return
					}
					if problem != "truncated" {
						w.Header().Set("X-Next-Page", "2")
					}
					if problem == "wrong page" {
						w.Header().Set("X-Next-Page", "3")
					}
					fmt.Fprint(w, `[{"new_path":"z","new_file":true}]`)
				case mrPath + "/raw_diffs":
					fmt.Fprintln(w, "diff --git a/old b/a\nrename from old\nrename to a")
					if problem != "missing patch" {
						fmt.Fprintln(w, "diff --git a/z b/z\nnew file mode 100644")
					}
				default:
					t.Errorf("unexpected URL %s", r.URL)
					http.NotFound(w, r)
				}
			})
			got, err := g.PRContext(t.Context())
			if problem != "" {
				if err == nil || got != nil {
					t.Fatalf("accepted %s", problem)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Base.SHA != base || got.Head.SHA != head || !*got.Forge.FromFork || got.Forge.Repo != "group/sub/demo" || got.Title != "Export" || got.Body != "Details" || len(got.Files) != 2 || got.Files[0].PreviousPath != "old" || got.Files[1].Status != "added" || len(got.Commits) != 2 || got.Commits[0].Message != "first" || !strings.Contains(got.Diff, "rename to a") {
				t.Fatalf("unexpected context: %+v", got)
			}
		})
	}
}

func TestRejectUntrustedOrigin(t *testing.T) {
	loc, err := forge.ParsePRURL("https://gitlab.example/group/demo/-/merge_requests/7")
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"http://gitlab.example", "https://other.example", "https://gitlab.example@other.example", "https://gitlab.example/path"} {
		if _, err := New(loc, server, "fixture"); err == nil {
			t.Errorf("accepted %s", server)
		}
	}
}
