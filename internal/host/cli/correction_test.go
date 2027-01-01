package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/github"
)

func TestCorrectionIntakeRechecksSameHeadInputs(t *testing.T) {
	checkout := prepareGitHubVerify(t, verifyEvent{})
	g, err := github.New(forge.PRLocator{Kind: "github", Host: "github.com", Repo: "acme/app", Number: 1}, github.Options{Token: "fc-fixture-token"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := correctionInputs(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	if first.pr.BaseTip != checkout.tip || first.pr.Base.SHA != checkout.base || first.pr.Head.SHA != checkout.head || len(first.digest) != 64 {
		t.Fatal("missing revisions or digest")
	}
	same, err := correctionInputs(t.Context(), g)
	if err != nil || same.digest != first.digest {
		t.Fatalf("unstable intake: %v", err)
	}
	checkout.editText("edited", "a new body")
	updated, err := correctionInputs(t.Context(), g)
	if err != nil || updated.digest == first.digest {
		t.Fatalf("missed same-head text change: %v", err)
	}
}

func TestCorrectionCommandRefusesOtherEvents(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	result := fcx(t, "github", "correction", "prepare")
	if result.code == 0 || !strings.Contains(result.stderr, "correction event") {
		t.Fatalf("%+v", result)
	}
}

func TestCorrectionStagesCitedBytesOnly(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(src, "evidence", "ac-1", "check.json"), "{}")
	writeFile(t, filepath.Join(src, "evidence", "ac-2", "old.txt"), "stale")
	items := []contract.EvidenceItem{{Path: "ac-1/check.json", Size: 2, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("{}")))}}
	if err := stageCorrection(src, dst, items); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "evidence", "ac-2")); !os.IsNotExist(err) {
		t.Fatal("copied stale evidence")
	}
	if err := stageCorrection(src, dst, items); err == nil {
		t.Fatal("reused child evidence")
	}
	items[0].SHA256 = strings.Repeat("0", 64)
	if err := stageCorrection(src, t.TempDir(), items); err == nil {
		t.Fatal("accepted altered evidence")
	}
}

func TestReceiptWorkflowRequiresCreatedWriterEvent(t *testing.T) {
	for _, action := range []string{"edited", "deleted", "created"} {
		t.Run(action, func(t *testing.T) {
			t.Setenv("GITHUB_EVENT_NAME", "issue_comment")
			t.Setenv("GITHUB_REPOSITORY", "acme/app")
			t.Setenv("GITHUB_RUN_ID", "123")
			t.Setenv("GITHUB_RUN_ATTEMPT", "1")
			path := filepath.Join(t.TempDir(), "event.json")
			t.Setenv("GITHUB_EVENT_PATH", path)
			writeFile(t, path, fmt.Sprintf(`{"action":%q,"repository":{"id":42,"full_name":"acme/app","default_branch":"main"},"sender":{"login":"amy","id":15},"issue":{"number":7,"pull_request":{"url":"x"}},"comment":{"id":1,"body":"/fc criteria\n1. [api] Given a | When b | Then c","user":{"id":15,"login":"amy","type":"User"}}}`, action))
			_, err := readCorrectionEvent()
			if (err == nil) != (action == "created") {
				t.Fatalf("event: %v", err)
			}
		})
	}
}

func checkedJob(t *testing.T) *correctionJob {
	t.Helper()
	root, err := filepath.Abs("../../../examples")
	if err != nil {
		t.Fatal(err)
	}
	var req contract.Request
	raw, err := os.ReadFile(filepath.Join(root, "contract/run-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.CopyFS("fc-in", os.DirFS(filepath.Join(root, "report"))); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("fc-in/report.json", "fc-in/run-result.json"); err != nil {
		t.Fatal(err)
	}
	in := correctionIntake{pr: &forge.PRContext{Forge: req.Forge, Head: req.Head}, inputs: github.CorrectionInputs{Request: req, RunnerVersion: "0.1.0"}, digest: strings.Repeat("a", 64)}
	job := correctionJob{correctionIntake: &in, event: &correctionEvent{id: 12}, request: req}
	job.event.Repository.FullName = req.Forge.Repo
	if _, err := job.check(true); err != nil {
		t.Fatal(err)
	}
	return &job
}

func TestPostJobBindsResultBeforeIssuingAnotherReceipt(t *testing.T) {
	in := checkedJob(t)
	record, err := loadRecord("fc-checked/receipt.json", 12, in.digest)
	if err != nil || record.SourceID != 12 {
		t.Fatalf("record: %v", err)
	}
	if _, err := loadRecord("fc-checked/receipt.json", 13, in.digest); err == nil {
		t.Fatal("other run")
	}
	if _, err := loadRecord("fc-checked/receipt.json", 12, strings.Repeat("b", 64)); err == nil {
		t.Fatal("changed input")
	}
	if _, err := os.Stat("fc-checked/bundle/report.html"); !os.IsNotExist(err) {
		t.Fatal("copied runner report")
	}
}

func TestWorkflowDispatchBindsParentBeforeRunnerStarts(t *testing.T) {
	checkout := prepareGitHubVerify(t, verifyEvent{featureMap: "# Approved map"})
	t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
	t.Setenv("GITHUB_RUN_ID", "22")
	t.Setenv("GITHUB_RUN_ATTEMPT", "1")
	t.Setenv("GITHUB_SHA", checkout.tip)
	writeFile(t, "approval.json", fmt.Sprintf(`{"inputs":{"pr":"1","head_sha":%q},"repository":{"id":5,"full_name":"acme/app","default_branch":"main"},"sender":{"login":"amy","id":12}}`, checkout.head))
	t.Setenv("GITHUB_EVENT_PATH", "approval.json")
	phase := func(name string) string {
		t.Helper()
		got := fcx(t, "github", "correction", name)
		if got.code != 0 {
			t.Fatalf("%s: %v", name, got)
		}
		return got.stdout
	}
	if phase("source") != "artifact=0\nrun=0\npr=1\n" {
		t.Fatal("initial dispatch selected a parent")
	}
	t.Setenv("FC_PARENT_ID", "0")
	approved := phase("prepare")
	_, rest, ok := strings.Cut(approved, "binding=")
	binding, _, _ := strings.Cut(rest, "\n")
	if !ok || len(binding) != 64 || !strings.Contains(approved, "base="+checkout.base) {
		t.Fatalf("invalid intake: %q", approved)
	}
	t.Setenv("FC_BINDING", binding)
	checkout.editText("changed", "new text")
	got := fcx(t, "github", "correction", "verify")
	if got.code == 0 || !strings.Contains(got.stderr, "changed since intake") {
		t.Fatalf("accepted stale dispatch: %v", got)
	}
	if _, err := os.Stat(".fc-verify"); !os.IsNotExist(err) {
		t.Fatal("created workspace before approval")
	}
	checkout.editText("fake: verified", "the invoice is ready")
	phase("verify")
	if raw, err := os.ReadFile(filepath.Join(".fc-verify", mapFile)); err != nil || string(raw) != "# Approved map" {
		t.Fatalf("wrong approved map %q: %v", raw, err)
	}
	if _, err := os.Stat("fc-out/run-result.json"); err != nil {
		t.Fatal(err)
	}
}

func TestCorrectionJobUsesTheConfiguredPostIdentity(t *testing.T) {
	checkout := prepareGitHubVerify(t, verifyEvent{})
	t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
	t.Setenv("GITHUB_RUN_ID", "22")
	t.Setenv("GITHUB_RUN_ATTEMPT", "1")
	t.Setenv("GITHUB_SHA", checkout.tip)
	writeFile(t, "approval.json", fmt.Sprintf(`{"inputs":{"pr":"1","head_sha":%q},"repository":{"id":5,"full_name":"acme/app","default_branch":"main"},"sender":{"login":"amy","id":12}}`, checkout.head))
	t.Setenv("GITHUB_EVENT_PATH", "approval.json")
	// The app identity needs the Actions OIDC broker; without it the job must
	// fail instead of silently posting as the default token.
	t.Setenv("FC_POST_IDENTITY", "github-app")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "")
	if got := fcx(t, "github", "correction", "source"); got.code == 0 || !strings.Contains(got.stderr, "OIDC") {
		t.Fatalf("identity not applied: %+v", got)
	}
}

func TestCorrectionReconcilePhaseOnlyReadsAnAlreadyPublishedReport(t *testing.T) {
	j := checkedJob(t)
	req := j.request
	t.Setenv("FC_BINDING", j.digest)
	report, err := j.check(false)
	if err != nil {
		t.Fatal(err)
	}
	link, body := j.summary(report.report)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, "/repos/"+req.Forge.Repo) {
		case "GET /pulls/482":
			fmt.Fprintf(w, `{"number":482,"state":"open","title":%q,"body":%q,"base":{"ref":%q,"repo":{"full_name":%q}},"head":{"ref":%q,"sha":%q,"repo":{"full_name":%q}}}`, req.Change.Title, req.Change.Body, req.Base.Ref, req.Forge.Repo, req.Head.Ref, req.Head.SHA, req.Forge.Repo)
		case "GET /commits/" + req.Head.SHA + "/check-runs":
			fmt.Fprintf(w, `{"check_runs":[{"id":17,"name":"feature-complete","head_sha":%q,"status":"completed","app":{"slug":"github-actions"},"conclusion":%q,"details_url":%q,"output":{"title":"feature-complete","summary":%q}}]}`, req.Head.SHA, report.conclusion, link, body)
		case "GET /issues/482/comments":
			fmt.Fprintf(w, `[{"id":3,"body":%q,"user":{"login":"github-actions[bot]"}}]`, body+"\n\n<!-- fc-summary -->")
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(403)
		}
	}))
	previous := http.DefaultTransport
	http.DefaultTransport = fixtureTransport{server}
	t.Cleanup(func() { http.DefaultTransport = previous; server.Close() })
	g, err := github.New(forge.PRLocator{Kind: "github", Host: "github.com", Repo: req.Forge.Repo, Number: req.Forge.Number}, github.Options{Token: "fc-fixture-token", Login: "github-actions[bot]"})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.handle(t.Context(), "reconcile", io.Discard, g, j.event, github.PostSource{}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_EVENT_NAME", "issue_comment")
	if got := fcx(t, "github", "correction", "reconcile"); got.code == 0 || !strings.Contains(got.stderr, "internal recovery") {
		t.Fatalf("recovery exposed through the CLI: %v", got)
	}
}
