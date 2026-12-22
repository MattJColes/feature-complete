// Package sandboxtest boots the invoices test app for tests that need a
// real sandbox. It is imported only by tests.
package sandboxtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// RequireDocker skips without a Docker daemon, unless FC_REQUIRE_DOCKER=1
// says this run must have one (CI on Linux sets it).
func RequireDocker(t *testing.T) {
	t.Helper()
	if err := exec.CommandContext(t.Context(), "docker", "info").Run(); err != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatalf("FC_REQUIRE_DOCKER=1 but Docker is not reachable: %v", err)
		}
		t.Skipf("Docker is not reachable: %v", err)
	}
}

// root is the module root, found from this file's path.
func root(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot find the sandboxtest source file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

// HelperBinary builds a static Linux fc-runner for the helper image.
func HelperBinary(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "fc-runner")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, "./cmd/fc-runner") //nolint:gosec // a test building this module
	cmd.Dir = root(t)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fc-runner: %v\n%s", err, b)
	}
	return out
}

// InvoicesDir is the invoices test app's folder.
func InvoicesDir(t *testing.T) string {
	t.Helper()
	return AppDir(t, "invoices")
}

// AppDir is the folder of the named test app under testdata/apps.
func AppDir(t *testing.T, app string) string {
	t.Helper()
	return filepath.Join(root(t), "testdata", "apps", app)
}

// LoadManifest reads one of the invoices app's manifests the way the host
// does: YAML to JSON to the contract type.
func LoadManifest(t *testing.T, name string) contract.Manifest {
	t.Helper()
	return LoadAppManifest(t, "invoices", name)
}

// LoadAppManifest reads the named manifest of a test app.
func LoadAppManifest(t *testing.T, app, name string) contract.Manifest {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(AppDir(t, app), name)) //nolint:gosec // a test fixture
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	j, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var m contract.Manifest
	if err := json.Unmarshal(j, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// LockedBuffer collects output from several goroutines.
type LockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *LockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p) //nolint:wrapcheck // a bytes.Buffer never fails
}

func (b *LockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Options are boot options for the invoices app with the named manifest.
// FC_TEST_REGISTRY_MIRROR and FC_TEST_REGISTRY_CA adapt it to hosts where
// Docker Hub limits pulls or the network re-signs TLS.
func Options(t *testing.T, manifest string, log *LockedBuffer) sandbox.Options {
	t.Helper()
	id := make([]byte, 4)
	_, _ = rand.Read(id)
	opts := sandbox.Options{
		Workspace: InvoicesDir(t),
		Manifest:  LoadManifest(t, manifest),
		ID:        hex.EncodeToString(id),
		Helper:    HelperBinary(t),
		Log:       log,
	}
	// The mirror stays out of egress.build, as it is in a real run: the
	// build proxy adds it by itself.
	if mirror := os.Getenv("FC_TEST_REGISTRY_MIRROR"); mirror != "" {
		opts.RegistryMirrors = []string{mirror}
	}
	opts.RegistryCA = os.Getenv("FC_TEST_REGISTRY_CA")
	return opts
}

// Docker runs the docker CLI and returns its trimmed combined output.
func Docker(t *testing.T, args ...string) (string, error) {
	t.Helper()
	// Without cancel, so cleanups can call it too.
	b, err := exec.CommandContext(context.WithoutCancel(t.Context()), "docker", args...).CombinedOutput() //nolint:gosec // a test driving docker
	return strings.TrimSpace(string(b)), err                                                              //nolint:wrapcheck // the caller reports it
}

// registryImage is the registry the mutation tools test pushes to.
const registryImage = "registry@sha256:5899cc96578f6bebce9d7cf8a910ced5f15b42ca5914544d2552ba8e89cfb92a"

// MutationToolsRef pushes the tools image built from
// Dockerfile.mutation-tools (FC_MUTATION_TOOLS_IMAGE) to a registry of the
// test's own and returns it as repository@digest, as a build pins it. It
// skips without the image, unless FC_REQUIRE_MUTATION_TOOLS=1.
func MutationToolsRef(t *testing.T) string {
	t.Helper()
	image := os.Getenv("FC_MUTATION_TOOLS_IMAGE")
	if image == "" {
		if os.Getenv("FC_REQUIRE_MUTATION_TOOLS") == "1" {
			t.Fatal("FC_REQUIRE_MUTATION_TOOLS=1 but FC_MUTATION_TOOLS_IMAGE is not set")
		}
		t.Skip("FC_MUTATION_TOOLS_IMAGE is not set; build Dockerfile.mutation-tools to run this")
	}
	// Pull first: Docker returns combined output, and a pull's progress in
	// it is no part of the container ID.
	if out, err := Docker(t, "pull", "--quiet", registryImage); err != nil {
		t.Fatalf("pull the registry: %v\n%s", err, out)
	}
	registry, err := Docker(t, "run", "-d", "--rm", "-p", "127.0.0.1::5000", registryImage)
	if err != nil {
		t.Fatalf("start a registry: %v", err)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", registry).Run() }) //nolint:gosec,noctx // cleanup after the test's context ends
	port, err := Docker(t, "port", registry, "5000/tcp")
	if err != nil {
		t.Fatal(err)
	}
	hostPort := strings.TrimSpace(strings.Split(port, "\n")[0])
	waitForRegistry(t, hostPort)
	repo := hostPort + "/fc-mutation-tools"
	for _, args := range [][]string{{"tag", image, repo + ":test"}, {"push", "--quiet", repo + ":test"}} {
		if out, err := Docker(t, args...); err != nil {
			t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	digests, err := Docker(t, "image", "inspect", "--format", "{{range .RepoDigests}}{{println .}}{{end}}", repo+":test")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range strings.Fields(digests) {
		if strings.HasPrefix(d, repo+"@") {
			return d
		}
	}
	t.Fatalf("no digest for %s after the push", repo)
	return ""
}

// waitForRegistry waits until the registry at hostPort answers, since
// docker push fails while it is still starting.
func waitForRegistry(t *testing.T, hostPort string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+hostPort+"/v2/", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the registry at %s never answered: %v", hostPort, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
