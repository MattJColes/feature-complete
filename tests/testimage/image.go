// Package testimage builds the matching Linux runner for Docker tests.
package testimage

import (
	"context"
	"crypto/rand"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Build builds both binaries for this machine's Linux architecture into
// GoReleaser's context layout and builds the image from the Dockerfile.
func Build(t *testing.T, root string) string {
	t.Helper()
	ctxDir := t.TempDir()
	platform := filepath.Join(ctxDir, "linux", runtime.GOARCH)
	for _, cmd := range []string{"fcx", "fc-runner"} {
		//nolint:gosec // Both binary names are fixed and the output is under t.TempDir.
		build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", filepath.Join(platform, cmd), "./cmd/"+cmd)
		build.Dir = root
		build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", cmd, err, out)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "Dockerfile")) //nolint:gosec // root is the trusted test checkout
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), raw, 0o600); err != nil { //nolint:gosec // a temp folder this test made
		t.Fatal(err)
	}
	image := "fc-imagetest:" + rand.Text()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	//nolint:gosec // The platform, temporary context and random tag come from this test.
	out, err := exec.CommandContext(ctx, "docker", "build", "--platform", "linux/"+runtime.GOARCH,
		"--label", "dev.feature-complete.test=image", "-t", image, ctxDir).CombinedOutput()
	if err != nil {
		t.Fatalf("build the image: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
		defer cancel()
		//nolint:gosec // Remove only the tag generated above.
		if out, err := exec.CommandContext(ctx, "docker", "image", "rm", "-f", image).CombinedOutput(); err != nil {
			t.Errorf("remove test image: %v\n%s", err, out)
		}
	})
	return image
}

// MutationRef reads the digest the loopback registry actually received.
// Docker can push only the native manifest but retain the source index
// digest in RepoDigests. That index does not exist in the test registry.
func MutationRef(t *testing.T, hostPort string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "http://"+hostPort+"/v2/fc-mutation-tools/manifests/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json, application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.docker.distribution.manifest.list.v2+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	digest := resp.Header.Get("Docker-Content-Digest")
	if resp.StatusCode != http.StatusOK || digest == "" {
		t.Fatalf("missing mutation tools digest after push: %s", resp.Status)
	}
	return hostPort + "/fc-mutation-tools@" + digest
}
