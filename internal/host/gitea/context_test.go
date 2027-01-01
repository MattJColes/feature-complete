package gitea

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const (
	prPath        = "/api/v1/repos/owner/repo/pulls/7"
	issueComments = "/api/v1/repos/owner/repo/issues/7/comments"
	compareP      = "/api/v1/repos/owner/repo/compare/"
	head          = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base          = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	mergeBase     = "cccccccccccccccccccccccccccccccccccccccc"
	metadata      = `{"title":"Export","body":"Details","changed_files":2,"merge_base":"` + mergeBase + `","base":{"sha":"` + base + `","ref":"main","repo":{"full_name":"owner/repo"}},"head":{"sha":"` + head + `","ref":"topic","repo":{"full_name":"owner/repo"}}}`
	diffText      = "diff --git a/z b/z\nnew file mode 100644\n--- /dev/null\n+++ b/z\n@@ -0,0 +1 @@\n+z\n" +
		"diff --git a/old b/a\nrename from old\nrename to a\n--- a/old\n+++ b/a\n@@ -1 +1 @@\n-x\n+y\n"
)

func fixture(t *testing.T, handler http.HandlerFunc) *Gateway {
	t.Helper()
	s := httptest.NewTLSServer(handler)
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
	return g
}

func contextHandler(t *testing.T, problem string, reads *int) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token fixture" || r.Method != "GET" {
			t.Error("missing authentication or unexpected write")
		}
		switch r.URL.EscapedPath() {
		case prPath:
			*reads++
			body := metadata
			switch problem {
			case "missing sha":
				body = strings.Replace(body, `"head":{"sha":"`+head+`"`, `"head":{"sha":""`, 1)
			case "missing merge base":
				body = strings.Replace(body, `"merge_base":"`+mergeBase+`"`, `"merge_base":""`, 1)
			case "missing ref":
				body = strings.Replace(body, `"ref":"topic"`, `"ref":""`, 1)
			case "changed head":
				if *reads > 1 {
					body = strings.ReplaceAll(body, head, base)
				}
			case "changed title":
				if *reads > 1 {
					body = strings.Replace(body, `"Export"`, `"Renamed"`, 1)
				}
			case "changed body":
				if *reads > 1 {
					body = strings.Replace(body, `"Details"`, `"Edited"`, 1)
				}
			case "changed merge base":
				if *reads > 1 {
					body = strings.Replace(body, `"merge_base":"`+mergeBase+`"`, `"merge_base":"`+head+`"`, 1)
				}
			case "changed file count":
				if *reads > 1 {
					body = strings.Replace(body, `"changed_files":2`, `"changed_files":3`, 1)
				}
			case "file count appears":
				if *reads == 1 {
					body = strings.Replace(body, `"changed_files":2,`, "", 1)
				}
			}
			fmt.Fprint(w, body)
		case prPath + "/commits":
			if r.URL.Query().Get("files") != "false" || r.URL.Query().Get("verification") != "false" {
				t.Error("commits query is missing files/verification")
			}
			if r.URL.Query().Get("page") != "1" && problem != "pagination cap" {
				fmt.Fprint(w, "[]")
				return
			}
			switch problem {
			case "empty commits":
				fmt.Fprint(w, "[]")
				return
			case "bad commit":
				fmt.Fprint(w, `[{"sha":"bad","commit":{"message":"x"}}]`)
				return
			case "commits omit head":
				fmt.Fprint(w, `[{"sha":"`+base+`","commit":{"message":"x"}}]`)
				return
			case "pagination cap":
				items := make([]string, 50)
				for i := range items {
					items[i] = `{"sha":"` + head + `","commit":{"message":"x"}}`
				}
				fmt.Fprint(w, "["+strings.Join(items, ",")+"]")
				return
			case "null page":
				fmt.Fprint(w, "null")
				return
			}
			// Gitea answers newest first; PRContext.Commits must be oldest first.
			fmt.Fprint(w, `[{"sha":"`+head+`","commit":{"message":"second"}},{"sha":"`+base+`","commit":{"message":"first"}}]`)
		case compareP + base + "..." + head:
			if r.URL.Query().Get("output") != "diff" || r.URL.Query().Get("files") != "false" || r.URL.Query().Get("verification") != "false" {
				t.Error("compare query is not the diff request")
			}
			d := diffText
			switch problem {
			case "JSON compare":
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"commits":[]}`)
				return
			case "patch mismatch":
				d += "diff --git a/y b/y\n--- a/y\n+++ b/y\n@@ -1 +1 @@\n-p\n+q\n"
			case "unsafe path":
				d = "diff --git a/../escape b/../escape\n--- a/../escape\n+++ b/../escape\n@@ -1 +1 @@\n-p\n+q\n"
			case "duplicate path":
				d += "diff --git a/z2 b/z\n--- a/z2\n+++ b/z\n@@ -1 +1 @@\n-p\n+q\n"
			case "no file header":
				d = "not a diff at all\n"
			}
			fmt.Fprint(w, d)
		default:
			t.Errorf("unexpected URL %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestReadPullRequest(t *testing.T) {
	reads := 0
	g := fixture(t, contextHandler(t, "", &reads))
	got, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if reads != 2 {
		t.Errorf("metadata read %d times, want 2", reads)
	}
	if got.Base.SHA != mergeBase || got.Base.Ref != "main" || got.BaseTip != base ||
		got.Head.SHA != head || got.Head.Ref != "topic" ||
		got.Title != "Export" || got.Body != "Details" ||
		*got.Forge.FromFork || got.Forge.Repo != "owner/repo" || got.Forge.URL != g.origin+"/owner/repo/pulls/7" {
		t.Fatalf("unexpected context: %+v", got)
	}
	if len(got.Files) != 2 || got.Files[0].Path != "a" || got.Files[0].Status != "renamed" || got.Files[0].PreviousPath != "old" ||
		got.Files[1].Path != "z" || got.Files[1].Status != "added" {
		t.Fatalf("unexpected files: %+v", got.Files)
	}
	if len(got.Commits) != 2 || got.Commits[0].SHA != base || got.Commits[0].Message != "first" || got.Commits[1].SHA != head {
		t.Fatalf("unexpected commits: %+v", got.Commits)
	}
	if !strings.Contains(got.Diff, "rename to a") {
		t.Fatalf("unexpected diff: %q", got.Diff)
	}
}

func TestReadPullRequestFromFork(t *testing.T) {
	reads := 0
	forked := strings.Replace(metadata, `"ref":"topic","repo":{"full_name":"owner/repo"}`, `"ref":"topic","repo":{"full_name":"other/repo"}`, 1)
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() == prPath {
			fmt.Fprint(w, forked)
			return
		}
		contextHandler(t, "", &reads)(w, r)
	})
	got, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !*got.Forge.FromFork {
		t.Error("a head from another repository is not a fork")
	}
}

func TestReadPullRequestNullHeadRepo(t *testing.T) {
	reads := 0
	nullRepo := strings.Replace(metadata, `"ref":"topic","repo":{"full_name":"owner/repo"}`, `"ref":"topic","repo":null`, 1)
	g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() == prPath {
			fmt.Fprint(w, nullRepo)
			return
		}
		contextHandler(t, "", &reads)(w, r)
	})
	got, err := g.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// A head repository that cannot be read fails closed as a fork.
	if got.Forge.FromFork == nil || !*got.Forge.FromFork {
		t.Error("a null head repository is not treated as a fork")
	}
}

func TestMalformedMergeBaseRejectedBeforeCompare(t *testing.T) {
	for _, bad := range []string{`"merge_base":"cccc"`, `"merge_base":"` + mergeBase + `?x"`} {
		t.Run(bad, func(t *testing.T) {
			reads, compares := 0, 0
			badMetadata := strings.Replace(metadata, `"merge_base":"`+mergeBase+`"`, bad, 1)
			g := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.EscapedPath(), compareP) {
					compares++
				}
				if r.URL.EscapedPath() == prPath {
					reads++
					fmt.Fprint(w, badMetadata)
					return
				}
				contextHandler(t, "", &reads)(w, r)
			})
			got, err := g.PRContext(t.Context())
			if err == nil || got != nil {
				t.Fatalf("accepted %s", bad)
			}
			if compares != 0 {
				t.Errorf("compare requested %d times for a malformed merge base", compares)
			}
		})
	}
}

func TestPatchPaths(t *testing.T) {
	for _, tc := range []struct {
		name, diff string
		want       contract.ChangedFile
		wantErr    bool
	}{
		{
			name: "space in path",
			diff: "diff --git a/x b/y b/x b/y\nold mode 100644\nnew mode 100755\n",
			want: contract.ChangedFile{Path: "x b/y", Status: "modified"},
		},
		{
			name:    "ambiguous split",
			diff:    "diff --git a/x b/y b/z\nBinary files a/x b/y b/z and b/x b/y b/z differ\n",
			wantErr: true,
		},
		{
			name: "rename disambiguated",
			diff: "diff --git a/x b/y b/z\nsimilarity index 90%\nrename from x b/y\nrename to z\n--- a/x b/y\n+++ b/z\n@@ -1 +1 @@\n-x\n+y\n",
			want: contract.ChangedFile{Path: "z", PreviousPath: "x b/y", Status: "renamed"},
		},
		{
			name: "quoted path",
			diff: "diff --git \"a/caf\\303\\251.py\" \"b/caf\\303\\251.py\"\n--- \"a/caf\\303\\251.py\"\n+++ \"b/caf\\303\\251.py\"\n@@ -1 +1 @@\n-x\n+y\n",
			want: contract.ChangedFile{Path: "café.py", Status: "modified"},
		},
		{
			name:    "malformed quote",
			diff:    "diff --git \"a/caf\\q.py\" \"b/caf\\q.py\"\nnew file mode 100644\n",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := patchFiles(tc.diff)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("accepted %q", tc.diff)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 || files[0] != tc.want {
				t.Fatalf("files = %+v, want %+v", files, tc.want)
			}
		})
	}
}

func TestReadPullRequestRejects(t *testing.T) {
	for _, problem := range []string{"missing sha", "missing merge base", "missing ref", "changed head", "changed title", "changed body", "changed merge base", "changed file count", "file count appears", "patch mismatch", "unsafe path", "duplicate path", "no file header", "bad commit", "commits omit head", "empty commits", "JSON compare", "pagination cap", "null page"} {
		t.Run("context/"+problem, func(t *testing.T) {
			reads := 0
			g := fixture(t, contextHandler(t, problem, &reads))
			got, err := g.PRContext(t.Context())
			if err == nil || got != nil {
				t.Fatalf("accepted %s", problem)
			}
		})
	}
}
