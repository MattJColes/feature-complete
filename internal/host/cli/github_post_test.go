package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
)

const (
	postHead = "9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253"
	postTip  = "2222222222222222222222222222222222222222"
	postBase = "3333333333333333333333333333333333333333"
	postFlow = ".github/workflows/fc-verify.yml"
)

type postEvent struct {
	fork, absent, wrongKey, loseCheckReply bool
	file, conclusion, partial              string
}

type postFixture struct {
	t                        *testing.T
	event                    postEvent
	mu                       sync.Mutex
	checks, comments, inline []map[string]any
	manifestRead             bool
}

func setupPost(t *testing.T, e postEvent) *postFixture {
	t.Helper()
	root := t.TempDir()
	if !e.absent {
		input := filepath.Join(root, "fc-in")
		if err := os.CopyFS(input, os.DirFS("../../../examples/report")); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(input, "report.json"), filepath.Join(input, "run-result.json")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(input, "report.html"), "<script>untrusted-script</script>")
		if e.wrongKey {
			for _, name := range []string{"run-result.json", "evidence/evidence.json"} {
				path := filepath.Join(input, name)
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, path, strings.ReplaceAll(string(raw), "/ledgerly/482/", "/ledgerly/17/"))
			}
		}
	}
	t.Chdir(root)
	t.Setenv("GITHUB_REPOSITORY", "acme/ledgerly")
	t.Setenv("GITHUB_RUN_ID", "888")
	t.Setenv("GITHUB_SERVER_URL", "https://github.com")
	t.Setenv("GITHUB_EVENT_NAME", "workflow_run")
	t.Setenv("GITHUB_EVENT_PATH", filepath.Join(root, "event.json"))
	t.Setenv("GITHUB_TOKEN", "fc-fixture-token")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("CI", "true")
	if e.conclusion == "" {
		e.conclusion = "failure"
	}
	prs := fmt.Sprintf(`[{"number":482,"head":{"sha":%q},"base":{"sha":%q}}]`, postHead, postTip)
	if e.fork {
		prs = "[]"
	}
	writeFile(t, "event.json", fmt.Sprintf(`{"action":"completed","repository":{"full_name":"acme/ledgerly"},"workflow_run":{"event":"pull_request","id":777,"path":%q,"head_sha":%q,"conclusion":%q,"pull_requests":%s}}`, postFlow, postHead, e.conclusion, prs))
	f := &postFixture{t: t, event: e, checks: []map[string]any{}, comments: []map[string]any{}, inline: []map[string]any{}}
	server := httptest.NewTLSServer(f)
	previous := http.DefaultTransport
	http.DefaultTransport = fixtureTransport{server}
	t.Cleanup(func() { http.DefaultTransport = previous; server.Close() })
	return f
}

func (f *postFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer fc-fixture-token" || !strings.HasPrefix(r.URL.Path, "/repos/acme/ledgerly/") {
		f.t.Errorf("unexpected request or credentials: %s", r.URL.Path)
		w.WriteHeader(403)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/repos/acme/ledgerly")
	if r.Method != "GET" {
		f.write(w, r, path)
		return
	}
	switch path {
	case "/actions/runs/777":
		fmt.Fprintf(w, `{"event":"workflow_dispatch","path":%q,"head_branch":"main","head_sha":%q,"display_title":"fc verify 482 %s","id":777}`, postFlow, postTip, postHead)
	case "/commits/" + postHead + "/pulls":
		fmt.Fprintf(w, `[{"number":482,"head":{"sha":%q},"base":{"repo":{"full_name":"acme/ledgerly"}}}]`, postHead)
	case "/pulls/482":
		repo := "acme/ledgerly"
		if f.event.fork {
			repo = "fork/ledgerly"
		}
		fmt.Fprintf(w, `{"number":482,"title":"Export invoices as CSV","head":{"sha":%q,"ref":"export","repo":{"full_name":%q}},"base":{"sha":%q,"ref":"main","repo":{"full_name":"acme/ledgerly"}}}`, postHead, repo, postTip)
	case "/compare/" + postTip + "..." + postHead:
		if strings.Contains(r.Header.Get("Accept"), "diff") {
			fmt.Fprint(w, "diff --git a/tests/export.test.ts b/tests/export.test.ts\n--- a/tests/export.test.ts\n+++ b/tests/export.test.ts\n@@ -33,0 +34 @@\n+expect(response.ok)\n")
			return
		}
		fmt.Fprintf(w, `{"merge_base_commit":{"sha":%q}}`, postBase)
	case "/pulls/482/commits":
		fmt.Fprintf(w, `[{"sha":%q,"commit":{"message":"Export invoices"}}]`, postHead)
	case "/pulls/482/files":
		file := f.event.file
		if file == "" {
			file = "tests/export.test.ts"
		}
		fmt.Fprintf(w, `[{"filename":%q,"status":"modified","additions":1,"deletions":0}]`, file)
	case "/contents/.feature-complete.yml":
		if r.URL.Query().Get("ref") != postBase {
			f.t.Errorf("untrusted manifest ref %s", r.URL.RawQuery)
		}
		f.manifestRead = true
		fmt.Fprint(w, strings.ReplaceAll(manifestYAML, "8080", "3000")+"gate:\n  fail_on: high\n  partial: "+cmp.Or(f.event.partial, "fail")+"\n")
	case "/commits/" + postHead + "/check-runs":
		_ = json.NewEncoder(w).Encode(map[string]any{"check_runs": f.checks})
	case "/issues/482/comments":
		_ = json.NewEncoder(w).Encode(f.comments)
	case "/pulls/482/comments":
		_ = json.NewEncoder(w).Encode(f.inline)
	default:
		f.t.Errorf("unexpected GET %s", path)
		http.NotFound(w, r)
	}
}

func (f *postFixture) write(w http.ResponseWriter, r *http.Request, path string) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Error(err)
		w.WriteHeader(400)
		return
	}
	for _, s := range []string{"0.580", "estimated_usd", "$0.", "untrusted-script"} {
		if strings.Contains(string(raw), s) {
			f.t.Errorf("posted forbidden text %q", s)
		}
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		f.t.Error(err)
		w.WriteHeader(400)
		return
	}
	body["user"] = map[string]string{"login": "github-actions[bot]"}
	switch r.Method + " " + path {
	case "POST /check-runs":
		if body["head_sha"] != postHead {
			f.t.Errorf("wrong head: %v", body["head_sha"])
		}
		body["id"] = 1
		f.checks = append(f.checks, body)
		if f.event.loseCheckReply {
			// The forge committed the check before the connection dropped.
			panic(http.ErrAbortHandler)
		}
	case "PATCH /check-runs/1":
		body["id"] = 1
		body["head_sha"] = postHead
		f.checks[0] = body
	case "POST /issues/482/comments":
		body["id"] = 2
		f.comments = append(f.comments, body)
	case "PATCH /issues/comments/2":
		body["id"] = 2
		f.comments[0] = body
	case "POST /pulls/482/comments":
		if body["path"] != "tests/export.test.ts" || body["line"] != float64(34) || body["commit_id"] != postHead {
			f.t.Errorf("incorrect inline target: %v", body)
		}
		body["id"] = 3
		f.inline = append(f.inline, body)
	default:
		f.t.Errorf("unexpected write %s %s", r.Method, path)
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(body)
}

func runPost(t *testing.T, want int) {
	t.Helper()
	out := fcx(t, "github", "post", "--input", "fc-in", "--run-id", "777", "--head-sha", postHead)
	if out.code != want {
		t.Fatalf("exit %d, want %d: %s", out.code, want, out.stderr)
	}
}

func TestGitHubPostRechecksAndUpdatesOneSummaryPerHead(t *testing.T) {
	for _, fork := range []bool{false, true} {
		t.Run(fmt.Sprintf("fork=%v", fork), func(t *testing.T) {
			f := setupPost(t, postEvent{fork: fork})
			runPost(t, 0)
			runPost(t, 0)
			f.mu.Lock()
			defer f.mu.Unlock()
			if !f.manifestRead || len(f.checks) != 1 || len(f.comments) != 1 || len(f.inline) != 1 {
				t.Fatalf("manifest read=%v checks=%d summaries=%d inline=%d", f.manifestRead, len(f.checks), len(f.comments), len(f.inline))
			}
			if f.checks[0]["name"] != "feature-complete" || f.checks[0]["conclusion"] != "failure" {
				t.Errorf("check: %v", f.checks[0])
			}
			body, _ := f.comments[0]["body"].(string)
			for _, s := range []string{"<!-- fc-summary -->", "The CSV holds only March 2026 invoices", "Findings", "/actions/runs/888", "fc-report"} {
				if !strings.Contains(body, s) {
					t.Errorf("summary missing %q: %s", s, body)
				}
			}
			html, err := os.ReadFile("fc-report/report.html")
			if err != nil || strings.Contains(string(html), "untrusted-script") || !strings.Contains(string(html), "Export invoices") {
				t.Errorf("missing fresh report: %v", err)
			}
		})
	}
}

func TestGitHubPostRecoversAfterLosingTheCheckReply(t *testing.T) {
	f := setupPost(t, postEvent{loseCheckReply: true})
	runPost(t, 3)
	f.mu.Lock()
	checks, comments, inline := len(f.checks), len(f.comments), len(f.inline)
	f.mu.Unlock()
	if checks != 1 || comments != 1 || inline != 0 {
		t.Fatalf("interrupted delivery: checks=%d summaries=%d inline=%d", checks, comments, inline)
	}

	t.Setenv("GITHUB_RUN_ID", "889")
	runPost(t, 0)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.checks) != 1 || len(f.comments) != 1 || len(f.inline) != 1 {
		t.Fatalf("retried delivery: checks=%d summaries=%d inline=%d", len(f.checks), len(f.comments), len(f.inline))
	}
	const link = "https://github.com/acme/ledgerly/actions/runs/889#artifacts"
	body, _ := f.comments[0]["body"].(string)
	if f.checks[0]["head_sha"] != postHead || f.checks[0]["details_url"] != link || !strings.Contains(body, link) {
		t.Error("retry did not refresh the check and summary for the same head")
	}
}

func TestGitHubPostRefusesUntrustedRun(t *testing.T) {
	for name, e := range map[string]postEvent{"empty edited workflow": {file: postFlow, absent: true, conclusion: "success"}, "another PR": {wrongKey: true}, "workflow edit": {file: postFlow}, "action edit": {file: ".github/actions/start/action.yml"}, "failed without artifact": {absent: true}, "failed without artifact under pass": {absent: true, partial: "pass"}} {
		t.Run(name, func(t *testing.T) {
			f := setupPost(t, e)
			runPost(t, 3)
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.checks) != 1 || f.checks[0]["conclusion"] != "action_required" || len(f.comments) != 1 || len(f.inline) != 0 {
				t.Fatalf("unexpected refusal: %v %v %v", f.checks, f.comments, f.inline)
			}
			body, _ := f.comments[0]["body"].(string)
			if strings.TrimSpace(body) == "" || strings.Contains(body, "The CSV holds") || strings.Contains(body, "feature-complete: failed") {
				t.Errorf("expected only a notice: %s", body)
			}
			if e.file != "" && !strings.Contains(body, "/fc verify") {
				t.Errorf("no safe rerun instructions: %s", body)
			}
		})
	}
}

func TestGitHubPostNoArtifactAfterSkipWritesNothing(t *testing.T) {
	for _, conclusion := range []string{"skipped", "success"} {
		t.Run(conclusion, func(t *testing.T) {
			f := setupPost(t, postEvent{absent: true, conclusion: conclusion})
			runPost(t, 0)
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.checks)+len(f.comments)+len(f.inline) != 0 {
				t.Error("posted for skipped run")
			}
		})
	}
}

func TestGitHubPostRejectsMismatchedWorkflowArgumentsBeforeWriting(t *testing.T) {
	for _, c := range []struct{ name, id, head string }{{"run", "778", postHead}, {"revision", "777", postTip}} {
		t.Run(c.name, func(t *testing.T) {
			f := setupPost(t, postEvent{})
			out := fcx(t, "github", "post", "--input", "fc-in", "--run-id", c.id, "--head-sha", c.head)
			f.mu.Lock()
			defer f.mu.Unlock()
			if out.code != 3 || len(f.checks)+len(f.comments)+len(f.inline) != 0 {
				t.Errorf("exit %d, checks=%d summaries=%d inline=%d", out.code, len(f.checks), len(f.comments), len(f.inline))
			}
		})
	}
}

func TestPostRefusesStaleReportFiles(t *testing.T) {
	setupPost(t, postEvent{})
	writeFile(t, "fc-report/unrelated.txt", "private")
	runPost(t, 3)
}

func TestPostRejectsActiveEvidenceFilename(t *testing.T) {
	setupPost(t, postEvent{})
	const index = "fc-in/evidence/evidence.json"
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	const old = "ac-1/a1/t03-c1-snapshot.txt"
	if err := os.Rename("fc-in/evidence/"+old, "fc-in/evidence/active.html"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, index, strings.ReplaceAll(string(data), old, "active.html"))
	runPost(t, 3)
}

func TestDispatchedPostUsesDefaultBranchTitle(t *testing.T) {
	f := setupPost(t, postEvent{file: postFlow})
	writeFile(t, "event.json", fmt.Sprintf(`{"action":"completed","repository":{"full_name":"acme/ledgerly","default_branch":"main"},"workflow_run":{"event":"workflow_dispatch","id":777,"path":%q,"head_sha":%q,"head_branch":"main","display_title":"fc verify 482 %s","conclusion":"success"}}`, postFlow, postTip, postHead))
	out := fcx(t, "github", "post", "--input", "fc-in", "--run-id", "777", "--head-sha", postTip)
	if out.code != 0 || len(f.checks) != 1 || !f.manifestRead {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
}

func TestDispatchPostChecksCurrentRunAndApprovedHead(t *testing.T) {
	for _, tc := range []struct {
		name, run, branch, head string
		want                    int
	}{
		{"approved", "777", "main", postHead, 0},
		{"wrong run", "999", "main", postHead, 3},
		{"wrong branch", "777", "other", postHead, 3},
		{"different input", "777", "main", postTip, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupPost(t, postEvent{file: postFlow})
			t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
			t.Setenv("GITHUB_RUN_ID", tc.run)
			writeFile(t, "event.json", fmt.Sprintf(`{"ref":"refs/heads/%s","repository":{"full_name":"acme/ledgerly","default_branch":"main","private":false},"inputs":{"pr":"482","head_sha":%q}}`, tc.branch, tc.head))
			out := fcx(t, "github", "post", "--input", "fc-in", "--run-id", "777", "--head-sha", postTip)
			if out.code != tc.want {
				t.Fatalf("exit %d, want %d: %s", out.code, tc.want, out.stderr)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if (len(f.comments) == 1) != (tc.want == 0) {
				t.Fatalf("unexpected comments: %d", len(f.comments))
			}
		})
	}
}

func TestGitHubPostKeepsOffDiffFindingInSummaryOnly(t *testing.T) {
	f := setupPost(t, postEvent{})
	const path = "fc-in/run-result.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, strings.Replace(string(raw), `"line": 34`, `"line": 1`, 1))
	runPost(t, 0)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.inline) != 0 || len(f.checks) != 1 || len(f.comments) != 1 ||
		!strings.Contains(fmt.Sprint(f.comments[0]["body"]), "answers the export request") {
		t.Fatalf("inline=%v checks=%d summaries=%v", f.inline, len(f.checks), f.comments)
	}
}

func TestGitHubPostRefusesProbeFindingWithSweepEvidence(t *testing.T) {
	f := setupPost(t, postEvent{})
	const path = "fc-in/run-result.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, strings.NewReplacer(
		`"source": "sweep"`, `"source": "probe"`,
		`"category": "accessibility"`, `"category": "security"`,
		`"findings":`, `"security": {"level":"baseline"}, "findings":`,
	).Replace(string(raw)))
	runPost(t, 3)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.checks) != 1 || f.checks[0]["conclusion"] != "action_required" || len(f.inline) != 0 || len(f.comments) != 1 {
		t.Fatalf("unexpected refusal: checks=%v inline=%v comments=%v", f.checks, f.inline, f.comments)
	}
	body := fmt.Sprint(f.comments[0]["body"])
	if !strings.Contains(body, "ev-0001") || strings.Contains(body, "The CSV holds") {
		t.Fatalf("want only a validation notice naming the invalid citation, got %s", body)
	}
	if _, err := os.Stat("fc-report"); !os.IsNotExist(err) {
		t.Fatalf("expected no report artifact, stat error: %v", err)
	}
}

func TestGitHubPostGatePolicies(t *testing.T) {
	for _, policy := range []string{"fail", "pass"} {
		partial := "failure"
		if policy == "pass" {
			partial = "neutral"
		}
		for _, tc := range []struct {
			result                   contract.Verdict
			rule, reason, conclusion string
		}{
			{contract.VerdictVerified, "V5", "", "success"},
			{contract.VerdictPartiallyVerified, "V6", "", partial},
			{contract.VerdictFailed, "V4", "", "failure"},
			{contract.VerdictNotApplicable, "V2", "docs_only", "neutral"},
			{contract.VerdictNotRunnable, "V1", "boot_failed", "action_required"},
		} {
			t.Run(policy+"/"+string(tc.result), func(t *testing.T) {
				f := setupPost(t, postEvent{partial: policy})
				r := readResult(t, "fc-in")
				r.Verdict, r.VerdictRule, r.Reason = tc.result, tc.rule, tc.reason
				switch tc.result {
				case contract.VerdictNotApplicable, contract.VerdictNotRunnable:
					r.Criteria = []contract.CriterionResult{}
				case contract.VerdictVerified:
					r.Criteria = r.Criteria[4:5] // Only ac-5 has a matching outcome check.
				case contract.VerdictPartiallyVerified:
					r.Criteria = []contract.CriterionResult{r.Criteria[4], r.Criteria[3]}
				}
				gate, err := verdict.Gate(tc.result, verdict.Partial(policy))
				if err != nil {
					t.Fatal(err)
				}
				r.Gate = gate
				raw, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, "fc-in/run-result.json", string(raw))
				runPost(t, 0)
				f.mu.Lock()
				defer f.mu.Unlock()
				if len(f.checks) != 1 || f.checks[0]["conclusion"] != tc.conclusion {
					t.Errorf("want %s, got %v", tc.conclusion, f.checks)
				}
			})
		}
	}
}
