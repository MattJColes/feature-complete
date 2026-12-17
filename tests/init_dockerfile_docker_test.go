//go:build linux

package tests

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/scaffold"
)

// TestTheDraftedGoDockerfileBuildsAndRunsHardened is task 45's build check.
// It drafts a Dockerfile for the Go fixture, builds it, runs it with the
// sandbox's hardening (a read-only root, no capabilities, tmpfs at /tmp) and
// waits for the health route. Only Go is built here, to spare the disk; the
// other stacks are checked as text in the scaffold package.
func TestTheDraftedGoDockerfileBuildsAndRunsHardened(t *testing.T) {
	requireDocker(t)
	dir := t.TempDir()
	fixture := filepath.Join(repoRootDir(t), "testdata", "init", "go-nodocker")
	entries, err := os.ReadDir(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(fixture, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), data, 0o600); err != nil { //nolint:gosec // a temp dir
			t.Fatal(err)
		}
	}
	if path, err := scaffold.WriteDockerfile(dir); err != nil || path == "" {
		t.Fatalf("WriteDockerfile = %q, %v", path, err)
	}

	id := randomID(t)
	image, name := "fc-initdockerfile-"+id, "fc-initdockerfile-"+id
	t.Cleanup(func() { cleanupDocker(t, "rmi", "-f", image) })
	mustDocker(t, "build", "-q", "-t", image, dir)
	t.Cleanup(func() { cleanupDocker(t, "rm", "-f", name) })
	mustDocker(t, "run", "-d", "--name", name, "--read-only", "--cap-drop", "ALL",
		"--security-opt", "no-new-privileges", "--tmpfs", "/tmp", image)
	user, err := dockerOut(t.Context(), "inspect", "-f", "{{.Config.User}}", image)
	if err != nil || strings.TrimSpace(user) != "app" {
		t.Fatalf("image user %q, %v; want the non-root app user", user, err)
	}
	ip, err := dockerOut(t.Context(), "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", name)
	if err != nil {
		t.Fatalf("inspect: %v\n%s", err, ip)
	}
	url := "http://" + strings.TrimSpace(ip) + ":8080/health"
	var last error
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && string(body) == "ok" {
				return
			}
			last = nil
			continue
		}
		last = err
	}
	logs, _ := dockerOut(t.Context(), "logs", name)
	t.Fatalf("the app never answered %s: %v\n%s", url, last, logs)
}
