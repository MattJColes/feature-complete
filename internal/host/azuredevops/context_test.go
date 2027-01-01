package azuredevops

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const (
	headSHA       = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	baseSHA       = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	tipSHA        = "cccccccccccccccccccccccccccccccccccccccc"
	commitPath    = "/acme/project/_apis/git/repositories/repo/pullRequests/7"
	iterationPath = commitPath + "/iterations"
	changesPath   = iterationPath + "/2/changes"
	commitsPath   = commitPath + "/commits"
	itemsPath     = "/acme/project/_apis/git/repositories/repo/items"
)

func metadataJSON(title, description string) string {
	return fmt.Sprintf(`{"title":%q,"description":%q,"sourceRefName":"refs/heads/topic","targetRefName":"refs/heads/main","forkSource":null}`, title, description)
}

func iterationsJSON(head, base, tip string) string {
	return fmt.Sprintf(`{"value":[{"id":1,"sourceRefCommit":{"commitId":%q},"commonRefCommit":{"commitId":%q},"targetRefCommit":{"commitId":%q}},{"id":2,"sourceRefCommit":{"commitId":%q},"commonRefCommit":{"commitId":%q},"targetRefCommit":{"commitId":%q}}]}`,
		base, base, tip, head, base, tip)
}

func TestPRContextSynthesizesDiff(t *testing.T) {
	files := map[string][2]string{
		"/a.txt":      {"line1\nline2\n", "line1\nchanged\n"},
		"/add.txt":    {"", "added\n"},
		"/del.txt":    {"gone\n", ""},
		"/old.txt":    {"old\n", ""},
		"/rename.txt": {"", "new\n"},
	}
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + commitPath:
			fmt.Fprint(w, metadataJSON("Export", "Details"))
		case "GET " + iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "GET " + changesPath:
			if r.URL.Query().Get("$top") != "301" || r.URL.Query().Get("$compareTo") != "0" {
				t.Errorf("change query = %q", r.URL.Query().Encode())
			}
			fmt.Fprint(w, `{"changeEntries":[
				{"item":{"path":"/folder","isFolder":true},"changeType":"edit"},
				{"item":{"path":"/a.txt"},"changeType":"edit"},
				{"item":{"path":"/add.txt"},"changeType":1},
				{"item":{"path":"/del.txt"},"changeType":"delete"},
				{"item":{"path":"/rename.txt"},"originalPath":"/old.txt","changeType":10}
			]}`)
		case "GET " + itemsPath:
			path := r.URL.Query().Get("path")
			version := r.URL.Query().Get("versionDescriptor.version")
			if r.URL.Query().Get("versionDescriptor.versionType") != "commit" || r.Header.Get("Accept") != "application/octet-stream" {
				t.Errorf("item request headers/query = %q %q", r.Header.Get("Accept"), r.URL.Query().Encode())
			}
			text, ok := files[path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			content := text[0]
			if version == headSHA {
				content = text[1]
			}
			if content == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, content)
		case "GET " + commitsPath:
			fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"second"},{"commitId":%q,"comment":"first"}]}`, headSHA, baseSHA)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	got, err := gateway.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Export" || got.Body != "Details" || got.Head.Ref != "topic" || got.Base.Ref != "main" || got.Head.SHA != headSHA || got.Base.SHA != baseSHA || got.BaseTip != tipSHA || *got.Forge.FromFork {
		t.Fatalf("unexpected context metadata: %+v", got)
	}
	if len(got.Files) != 4 || got.Files[0].Path != "a.txt" || got.Files[1].Path != "add.txt" || got.Files[2].Path != "del.txt" || got.Files[3].Path != "rename.txt" {
		t.Fatalf("unexpected files: %+v", got.Files)
	}
	if got.Files[2].Status != "removed" || got.Files[3].Status != "renamed" || got.Files[3].PreviousPath != "old.txt" {
		t.Fatalf("unexpected file statuses: %+v", got.Files)
	}
	for _, want := range []string{
		"diff --git a/a.txt b/a.txt", "-line2", "+changed",
		"new file mode 100644", "--- /dev/null", "+++ b/add.txt", "+added",
		"deleted file mode 100644", "--- a/del.txt", "+++ /dev/null", "-gone",
		"rename from old.txt", "rename to rename.txt", "--- a/old.txt", "+++ b/rename.txt", "-old", "+new",
	} {
		if !strings.Contains(got.Diff, want) {
			t.Errorf("diff missing %q:\n%s", want, got.Diff)
		}
	}
	if len(got.Commits) != 2 || got.Commits[0].Message != "first" || got.Commits[1].SHA != headSHA {
		t.Fatalf("unexpected commits: %+v", got.Commits)
	}
}

func metadataRefsJSON(source, target, fork string) string {
	return fmt.Sprintf(`{"title":"Export","description":"Details","sourceRefName":%q,"targetRefName":%q,"forkSource":%s}`, source, target, fork)
}

func TestPRContextRejectsBadResponses(t *testing.T) {
	for _, problem := range []string{
		"missing merge base", "too many files", "next skip", "empty path", "unsafe path", "duplicate path", "bad commit", "missing head", "no head no changes", "commits truncated", "changed title", "changed description", "changed source ref", "changed target ref", "changed fork", "changed target tip", "changed head", "changed merge base", "missing side", "file auth", "file forbidden", "file error",
	} {
		t.Run(problem, func(t *testing.T) {
			metadataReads, iterationsReads := 0, 0
			gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.EscapedPath() {
				case "GET " + commitPath:
					metadataReads++
					body := metadataJSON("Export", "Details")
					switch problem {
					case "changed title":
						if metadataReads > 1 {
							body = metadataJSON("Changed", "Details")
						}
					case "changed description":
						if metadataReads > 1 {
							body = metadataJSON("Export", "Changed")
						}
					case "changed source ref":
						if metadataReads > 1 {
							body = metadataRefsJSON("refs/heads/other", "refs/heads/main", "null")
						}
					case "changed target ref":
						if metadataReads > 1 {
							body = metadataRefsJSON("refs/heads/topic", "refs/heads/other", "null")
						}
					case "changed fork":
						if metadataReads > 1 {
							body = metadataRefsJSON("refs/heads/topic", "refs/heads/main", `{"repository":{"name":"other"}}`)
						}
					}
					fmt.Fprint(w, body)
				case "GET " + iterationPath:
					iterationsReads++
					body := iterationsJSON(headSHA, baseSHA, tipSHA)
					switch problem {
					case "missing merge base":
						body = `{"value":[{"id":1,"sourceRefCommit":{"commitId":"` + headSHA + `"},"targetRefCommit":{"commitId":"` + tipSHA + `"}}]}`
					case "changed head":
						if iterationsReads > 1 {
							body = iterationsJSON(baseSHA, baseSHA, tipSHA)
						}
					case "changed merge base":
						if iterationsReads > 1 {
							body = iterationsJSON(headSHA, headSHA, tipSHA)
						}
					case "changed target tip":
						if iterationsReads > 1 {
							body = iterationsJSON(headSHA, baseSHA, "dddddddddddddddddddddddddddddddddddddddd")
						}
					}
					fmt.Fprint(w, body)
				case "GET " + changesPath:
					switch problem {
					case "too many files":
						entries := make([]string, 0, 301)
						for i := range 301 {
							entries = append(entries, fmt.Sprintf(`{"item":{"path":"/f%d"},"changeType":"edit"}`, i))
						}
						fmt.Fprint(w, `{"changeEntries":[`+strings.Join(entries, ",")+`]}`)
					case "next skip":
						fmt.Fprint(w, `{"changeEntries":[],"nextSkip":1}`)
					case "empty path":
						fmt.Fprint(w, `{"changeEntries":[{"item":{"path":""},"changeType":"edit"}]}`)
					case "unsafe path":
						fmt.Fprint(w, `{"changeEntries":[{"item":{"path":"/../f"},"changeType":"edit"}]}`)
					case "duplicate path":
						fmt.Fprint(w, `{"changeEntries":[{"item":{"path":"/f"},"changeType":"edit"},{"item":{"path":"/f"},"changeType":"edit"}]}`)
					case "no head no changes":
						fmt.Fprint(w, `{"changeEntries":[]}`)
					default:
						fmt.Fprint(w, `{"changeEntries":[{"item":{"path":"/f"},"changeType":"edit"}]}`)
					}
				case "GET " + itemsPath:
					switch problem {
					case "file auth":
						w.WriteHeader(http.StatusUnauthorized)
					case "file forbidden":
						w.WriteHeader(http.StatusForbidden)
					case "file error":
						w.WriteHeader(http.StatusInternalServerError)
					case "missing side":
						http.NotFound(w, r)
					default:
						fmt.Fprint(w, "content\n")
					}
				case "GET " + commitsPath:
					switch problem {
					case "bad commit":
						fmt.Fprint(w, `{"value":[{"commitId":"bad","comment":"x"}]}`)
					case "missing head", "no head no changes":
						fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, baseSHA)
					case "commits truncated":
						fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}],"continuationToken":"next"}`, headSHA)
					default:
						fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, headSHA)
					}
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			})
			got, err := gateway.PRContext(t.Context())
			if err == nil || got != nil {
				t.Fatalf("accepted %s: %+v %v", problem, got, err)
			}
		})
	}
}

func TestPRContextBinaryHandling(t *testing.T) {
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case commitPath:
			fmt.Fprint(w, metadataJSON("Binary", ""))
		case iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case changesPath:
			fmt.Fprint(w, `{"changeEntries":[
				{"item":{"path":"/nul"},"changeType":"edit"},
				{"item":{"path":"/invalid"},"changeType":"edit"},
				{"item":{"path":"/big"},"changeType":"edit"}
			]}`)
		case itemsPath:
			if r.URL.Query().Get("versionDescriptor.version") == baseSHA {
				fmt.Fprint(w, "old\n")
				return
			}
			switch r.URL.Query().Get("path") {
			case "/nul":
				fmt.Fprint(w, "a\x00b\n")
			case "/invalid":
				fmt.Fprint(w, string([]byte{'f', 'f', 0xff, '\n'}))
			case "/big":
				fmt.Fprint(w, strings.Repeat("x", maxFileBytes+1))
			}
		case commitsPath:
			fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, headSHA)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	got, err := gateway.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"nul", "invalid", "big"} {
		if !strings.Contains(got.Diff, "Binary files a/"+path+" and b/"+path+" differ") {
			t.Errorf("missing binary patch for %s:\n%s", path, got.Diff)
		}
	}
}

func TestPRContextForkAndBinary(t *testing.T) {
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case commitPath:
			fmt.Fprint(w, `{"title":"Fork","description":"","sourceRefName":"refs/heads/topic","targetRefName":"refs/heads/main","forkSource":{"repository":{"name":"other"}}}`)
		case iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, ""))
		case changesPath:
			fmt.Fprint(w, `{"changeEntries":[{"item":{"path":"/bin"},"changeType":"edit"}]}`)
		case itemsPath:
			if r.URL.Query().Get("versionDescriptor.version") == headSHA {
				fmt.Fprint(w, "a\x00b")
				return
			}
			fmt.Fprint(w, "old\n")
		case commitsPath:
			fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, headSHA)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	got, err := gateway.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !*got.Forge.FromFork || got.BaseTip != baseSHA || !strings.Contains(got.Diff, "Binary files a/bin and b/bin differ") {
		t.Fatalf("unexpected fork/binary context: %+v %q", got, got.Diff)
	}
}

func TestPRContextEscapesSpacedProjectInRunKey(t *testing.T) {
	const spaced = "/acme/My%20Project/_apis/git/repositories/repo"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + spaced + "/pullRequests/7":
			fmt.Fprint(w, metadataJSON("Export", "Details"))
		case "GET " + spaced + "/pullRequests/7/iterations":
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "GET " + spaced + "/pullRequests/7/iterations/2/changes":
			fmt.Fprint(w, `{"changeEntries":[]}`)
		case "GET " + spaced + "/pullRequests/7/commits":
			fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, headSHA)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	gateway, err := New(forge.PRLocator{Kind: "azure-devops", Host: "dev.azure.com", Repo: "acme/My Project/repo", Number: 7, Scheme: "https"}, Options{Token: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	// The API paths below are the escaped ones New builds from the locator.
	gateway.collectionURL = server.URL
	gateway.repoURL = server.URL + spaced
	gateway.connectionURL = server.URL + "/acme/_apis/connectionData"
	gateway.prURL = gateway.repoURL + "/pullRequests/7"
	gateway.client.Transport = server.Client().Transport
	got, err := gateway.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.Forge.Repo != "acme/My%20Project/repo" {
		t.Fatalf("run key repo = %q", got.Forge.Repo)
	}
}

func TestPRContextDiffByteBudget(t *testing.T) {
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + commitPath:
			fmt.Fprint(w, metadataJSON("Export", "Details"))
		case "GET " + iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "GET " + changesPath:
			entries := make([]string, 0, 17)
			for i := range 17 {
				entries = append(entries, fmt.Sprintf(`{"item":{"path":"/f%d"},"changeType":"edit"}`, i))
			}
			fmt.Fprint(w, `{"changeEntries":[`+strings.Join(entries, ",")+`]}`)
		case "GET " + itemsPath:
			if r.URL.Query().Get("versionDescriptor.version") == headSHA {
				fmt.Fprint(w, strings.Repeat("b", maxFileBytes))
				return
			}
			fmt.Fprint(w, strings.Repeat("a", maxFileBytes))
		case "GET " + commitsPath:
			fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, headSHA)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	if _, err := gateway.PRContext(t.Context()); err == nil {
		t.Fatal("accepted diff over budget")
	}
}

func TestDiffPreservesEOFNewlineState(t *testing.T) {
	files := map[string][2]string{
		"/onlynl": {"x\n", "x"},
		"/tail":   {"a\nb", "a\nc"},
		"/dup":    {"x\nx", "x\nx\ny\n"},
		"/hdr":    {"-- foo", "-- bar"},
		"/late":   {"l1\nl2\nl3\nl4\nl5", "l1\nl2\nl3\nl4\nL5"},
		"/multi":  {"a\nb\nc\nd\ne\nf\ng\nh", "A\nb\nc\nd\ne\nf\ng\nH"},
	}
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET " + commitPath:
			fmt.Fprint(w, metadataJSON("EOF", ""))
		case "GET " + iterationPath:
			fmt.Fprint(w, iterationsJSON(headSHA, baseSHA, tipSHA))
		case "GET " + changesPath:
			fmt.Fprint(w, `{"changeEntries":[
				{"item":{"path":"/dup"},"changeType":"edit"},
				{"item":{"path":"/hdr"},"changeType":"edit"},
				{"item":{"path":"/late"},"changeType":"edit"},
				{"item":{"path":"/multi"},"changeType":"edit"},
				{"item":{"path":"/onlynl"},"changeType":"edit"},
				{"item":{"path":"/tail"},"changeType":"edit"}
			]}`)
		case "GET " + itemsPath:
			text, ok := files[r.URL.Query().Get("path")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if r.URL.Query().Get("versionDescriptor.version") == headSHA {
				fmt.Fprint(w, text[1])
				return
			}
			fmt.Fprint(w, text[0])
		case "GET " + commitsPath:
			fmt.Fprintf(w, `{"value":[{"commitId":%q,"comment":"x"}]}`, headSHA)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	})
	got, err := gateway.PRContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := "-b\n\\ No newline at end of file\n+c\n\\ No newline at end of file\n"; !strings.Contains(got.Diff, want) {
		t.Errorf("missing EOF markers:\n%s", got.Diff)
	}
	// The marker follows the last duplicate old-side line; the new side ends
	// with a newline, so git marks only the old side.
	if want := " x\n x\n\\ No newline at end of file\n+y\n"; !strings.Contains(got.Diff, want) {
		t.Errorf("duplicate last line misplaced marker:\n%s", got.Diff)
	}
	// A deleted line whose diff form starts "--- " is content, not a file header.
	if want := "--- foo\n\\ No newline at end of file\n+-- bar\n\\ No newline at end of file\n"; !strings.Contains(got.Diff, want) {
		t.Errorf("header-like last line misplaced marker:\n%s", got.Diff)
	}
	// A hunk that starts past line 1 still marks the file's last line.
	if want := "-l5\n\\ No newline at end of file\n+L5\n\\ No newline at end of file\n"; !strings.Contains(got.Diff, want) {
		t.Errorf("late EOF change misplaced marker:\n%s", got.Diff)
	}
	// Markers survive multiple hunks in one file.
	if want := "-h\n\\ No newline at end of file\n+H\n\\ No newline at end of file\n"; !strings.Contains(got.Diff, want) {
		t.Errorf("multi-hunk EOF change misplaced marker:\n%s", got.Diff)
	}
	if !strings.Contains(got.Diff, "diff --git a/onlynl b/onlynl\n") || strings.Contains(got.Diff, "onlynl b/onlynl\n\n") {
		t.Errorf("trailing-newline-only change should be header only:\n%s", got.Diff)
	}
}
