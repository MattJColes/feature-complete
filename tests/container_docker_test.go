//go:build linux

package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/cli"
)

// GitHub's macOS runners have no Docker, so container mode, the default on
// a Mac, is proven here on Linux: fcx runs in process with FC_RUNNER set
// to container and FC_RUNNER_IMAGE set to the release image built from
// this tree, so fc-runner runs in that image as it does on a Mac.

// containerMode builds the image and sets fcx to run fc-runner in it.
func containerMode(t *testing.T) string {
	t.Helper()
	requireDocker(t)
	image := buildImage(t)
	pullBrowserImage(t)
	t.Setenv("FC_RUNNER", "container")
	t.Setenv("FC_RUNNER_IMAGE", image)
	return image
}

// runnerContainers lists the runner containers fcx started, left or not.
func runnerContainers(t *testing.T) string {
	t.Helper()
	out, err := dockerOut(t.Context(), "ps", "-aq", "--filter", "label=dev.feature-complete.runner")
	if err != nil {
		t.Fatalf("list the runner containers: %v\n%s", err, out)
	}
	return strings.TrimSpace(out)
}

// sandboxOf is the sandbox project a runner.log names.
var sandboxOf = regexp.MustCompile(`booting sandbox (fc-[a-z0-9]+)`)

// TestVerifyInContainerMode is the export change's whole run with fc-runner
// in the release image: the same verdict as on the host, evidence written
// to the run folder on the host, and no runner container or sandbox left.
func TestVerifyInContainerMode(t *testing.T) {
	containerMode(t)
	r := verifyExportWith(t, exportOptions{container: true})
	res := r.result(t)
	byID := map[string]contract.CriterionResult{}
	for _, c := range res.Criteria {
		byID[c.Criterion.ID] = c
	}
	if res.Verdict != contract.VerdictFailed || byID["ac-1"].Status != contract.StatusVerified || byID["ac-2"].Status != contract.StatusFailed {
		t.Errorf("verdict %s, ac-1 %s, ac-2 %s; want failed, verified and failed",
			res.Verdict, byID["ac-1"].Status, byID["ac-2"].Status)
	}
	raw, err := os.ReadFile(filepath.Join(r.dir, "evidence", "evidence.json"))
	if err != nil {
		t.Fatalf("no evidence index on the host: %v", err)
	}
	var idx contract.EvidenceIndex
	if err := json.Unmarshal(raw, &idx); err != nil || len(idx.Items) == 0 {
		t.Errorf("the evidence index is empty or invalid: %v", err)
	}
	log, err := os.ReadFile(filepath.Join(r.dir, "runner.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range sandboxOf.FindAllStringSubmatch(string(log), -1) {
		leftovers(t, m[1])
	}
	if left := runnerContainers(t); left != "" {
		t.Errorf("runner containers left: %s", left)
	}
}

// TestDoctorInContainerMode is fcx doctor on a Mac: it says it runs
// fc-runner in the image, then boots, logs in and photographs the app
// from there, and the photos land in the output folder on the host.
func TestDoctorInContainerMode(t *testing.T) {
	image := containerMode(t)
	invoicesRepo(t, ".feature-complete.yml")
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Execute(t.Context(), []string{"doctor", "--output", out}, &stdout, &stderr)
	if code != 0 {
		log, _ := os.ReadFile(filepath.Join(out, "runner.log"))
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s\nrunner.log:\n%s", code, stdout.String(), stderr.String(), log)
	}
	t.Logf("fcx doctor in container mode:\n%s", stdout.String())
	for _, want := range []string{
		"pass  fc-runner          container mode: " + image, "pass  ffmpeg             container mode: in fc-runner's image",
		"pass  login              admin, member logged in", "pass  photo admin", "pass  photo member",
		"pass  outside calls      no outside calls during boot", "fcx doctor: 14 passed, 0 failed, 0 skipped",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("fcx doctor has no %q", want)
		}
	}
	for _, photo := range []string{"admin.png", "member.png"} {
		if _, err := os.Stat(filepath.Join(out, "photos", photo)); err != nil {
			t.Errorf("no photo on the host: %v", err)
		}
	}
	if left := runnerContainers(t); left != "" {
		t.Errorf("runner containers left: %s", left)
	}
}
