package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitLabPipeline(t *testing.T) {
	root := repo(t, manifestYAML, "fake: verified", "")
	base, head := gitIn(t, root, "rev-parse", "main"), gitIn(t, root, "rev-parse", "HEAD")
	dir := t.TempDir()
	gitIn(t, dir, "clone", "-q", root, "head")
	gitIn(t, dir, "clone", "-q", "--branch", "main", root, "base")
	t.Chdir(dir)
	t.Setenv("CI", "true")
	t.Setenv("CI_PROJECT_PATH", "group/demo")
	t.Setenv("CI_MERGE_REQUEST_IID", "4")
	t.Setenv("CI_COMMIT_SHA", head)
	t.Setenv("CI_JOB_ID", "81")
	t.Setenv("FC_GITLAB_TOKEN", "read-fixture")
	writes := 0
	const mr = "/merge_requests/4"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v4/projects/group/demo")
		if r.Method != "GET" {
			if r.Header.Get("PRIVATE-TOKEN") != "post-fixture" {
				t.Error("write without post token")
			}
			switch path {
			case mr + "/notes", "/statuses/" + head:
				writes++
			default:
				t.Errorf("unexpected write: %s", path)
			}
			w.WriteHeader(http.StatusCreated)
			return
		}
		switch path {
		case mr:
			fmt.Fprintf(w, `{"iid":4,"source_project_id":1,"target_project_id":1,"sha":%q,"title":"fake: verified","source_branch":"feat","target_branch":"main","diff_refs":{"base_sha":%q,"head_sha":%q},"changes_count":"1"}`, head, base, head)
		case mr + "/commits":
			fmt.Fprintf(w, `[{"id":%q,"message":"change"}]`, head)
		case mr + "/diffs":
			fmt.Fprint(w, `[{"new_path":"app.txt","old_path":"app.txt"}]`)
		case mr + "/raw_diffs":
			fmt.Fprintln(w, "diff --git a/app.txt b/app.txt\n--- a/app.txt\n+++ b/app.txt\n@@ -1 +1 @@\n-base\n+head")
		case "/repository/files/.feature-complete.yml/raw":
			if r.URL.Query().Get("ref") != base {
				t.Error("wrong base")
			}
			fmt.Fprint(w, manifestYAML)
		case "/api/v4/user":
			fmt.Fprint(w, `{"id":1}`)
		case mr + "/notes", "/repository/commits/" + head + "/statuses":
			fmt.Fprint(w, "[]")
		default:
			t.Errorf("unexpected path %s", path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("CI_SERVER_URL", server.URL)
	t.Setenv("FC_GITLAB_SERVER", server.URL)
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	if out := fcx(t, "gitlab-ci", "verify", "--repo", "head"); out.code != 0 || writes != 0 {
		t.Fatalf("verify: %+v", out)
	}
	for _, p := range []string{"head", "base"} {
		if err := os.RemoveAll(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FC_GITLAB_TOKEN", "post-fixture")
	t.Setenv("CI_COMMIT_SHA", base)
	if out := fcx(t, "gitlab-ci", "post"); out.code == 0 || writes != 0 {
		t.Fatalf("accepted stale run: %+v", out)
	}
	t.Setenv("CI_COMMIT_SHA", head)
	if err := os.CopyFS("foreign", os.DirFS("fc-out")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"run-result.json", "evidence/evidence.json"} {
		path := filepath.Join("foreign", name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, strings.ReplaceAll(string(data), "/group/demo/", "/group/other/"))
	}
	if out := fcx(t, "gitlab-ci", "post", "--input", "foreign"); out.code == 0 || writes != 0 || !strings.Contains(out.stderr, "does not match") {
		t.Fatalf("wrong project: %+v", out)
	}
	if out := fcx(t, "gitlab-ci", "post"); out.code != 0 || writes != 2 {
		t.Fatalf("post wrote %d: %+v", writes, out)
	}
	if _, err := os.Stat("fc-report/report.html"); err != nil {
		t.Fatal(err)
	}
}
