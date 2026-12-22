package sandbox

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The images the acceptance test runs the tools in, pinned like every
// image a test pulls.
const (
	testRegistryImage = "registry@sha256:5899cc96578f6bebce9d7cf8a910ced5f15b42ca5914544d2552ba8e89cfb92a"
	testPythonImage   = "python:3.12-slim@sha256:d348349087e79cfc52b4a3eda389c62ff9cee8f71f01cafb9e0f4e3e7eb70c14"
	testNodeImage     = "node:24@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f"
)

// TestMutationToolsImageInstallsEachToolOffline is the acceptance test for
// the tools image. It pushes the image built from Dockerfile.mutation-tools
// (FC_MUTATION_TOOLS_IMAGE) to a registry of its own, prepares it by
// digest, installs each tool in a container with no network, and refuses
// the same repository under another digest. The mutation-tools workflow
// builds the image and sets FC_REQUIRE_MUTATION_TOOLS=1.
func TestMutationToolsImageInstallsEachToolOffline(t *testing.T) {
	image := os.Getenv("FC_MUTATION_TOOLS_IMAGE")
	if image == "" {
		if os.Getenv("FC_REQUIRE_MUTATION_TOOLS") == "1" {
			t.Fatal("FC_REQUIRE_MUTATION_TOOLS=1 but FC_MUTATION_TOOLS_IMAGE is not set")
		}
		t.Skip("FC_MUTATION_TOOLS_IMAGE is not set; build Dockerfile.mutation-tools to run this")
	}
	docker, err := exec.LookPath("docker")
	if err != nil || exec.CommandContext(t.Context(), docker, "info").Run() != nil {
		t.Fatal("FC_MUTATION_TOOLS_IMAGE is set but Docker is not available")
	}
	d, err := newDockerCLI(t.Context(), docker, os.Environ(), t.TempDir(), t.TempDir(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	// sh returns docker's standard output only: a pull's progress goes to
	// standard error and is no part of a container ID.
	sh := func(args ...string) string {
		t.Helper()
		var stderr bytes.Buffer
		cmd := exec.CommandContext(t.Context(), docker, args...) //nolint:gosec // test arguments
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("docker %s: %v\n%s%s", strings.Join(args, " "), err, out, stderr.Bytes())
		}
		return strings.TrimSpace(string(out))
	}

	registry := sh("run", "-d", "--rm", "-p", "127.0.0.1::5000", testRegistryImage)
	t.Cleanup(func() { _ = exec.Command(docker, "rm", "-f", registry).Run() }) //nolint:noctx // cleanup after the test's context ends
	hostPort := sh("port", registry, "5000/tcp")
	hostPort = strings.TrimSpace(strings.Split(hostPort, "\n")[0])
	waitForRegistry(t, hostPort)
	repo := hostPort + "/fc-mutation-tools"
	tag := repo + ":test"
	sh("tag", image, tag)
	sh("push", "--quiet", tag)
	var ref string
	for _, rd := range strings.Fields(strings.Trim(sh("image", "inspect", "--format", "{{range .RepoDigests}}{{println .}}{{end}}", tag), "[]")) {
		if strings.HasPrefix(rd, repo+"@") {
			ref = rd
		}
	}
	if ref == "" {
		t.Fatalf("no digest for %s after the push", tag)
	}
	// Drop the registry's name for it, so prepare has to pull it by digest.
	sh("image", "rm", tag)

	tools, err := prepareTools(t.Context(), d, ref)
	if err != nil {
		t.Fatalf("prepare %s: %v", ref, err)
	}
	t.Cleanup(func() { _ = exec.Command(docker, "volume", "rm", "-f", tools.Volume).Run() }) //nolint:noctx // cleanup

	offline := func(img string, script string) string {
		t.Helper()
		return sh("run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:exec",
			"--mount", tools.Mount(), "--entrypoint", "sh", img, "-c", script)
	}

	t.Run("gremlins runs from the volume", func(t *testing.T) {
		if out := offline(ref, GremlinsPath+" --version"); !strings.Contains(out, "gremlins version") {
			t.Errorf("gremlins --version = %q", out)
		}
	})

	t.Run("mutmut installs with no network", func(t *testing.T) {
		args, err := PythonInstall("3.12")
		if err != nil {
			t.Fatal(err)
		}
		out := offline(testPythonImage, "python -m venv /tmp/v && /tmp/v/bin/python "+strings.Join(args, " ")+
			" && /tmp/v/bin/mutmut --help")
		if !strings.Contains(out, "Usage: mutmut") {
			t.Errorf("mutmut --help = %q", out)
		}
	})

	t.Run("Stryker installs with no network", func(t *testing.T) {
		install, err := StrykerInstallScript("/tmp/fc-npm")
		if err != nil {
			t.Fatal(err)
		}
		out := offline(testNodeImage, `mkdir /tmp/app && cd /tmp/app && echo '{"name":"app","private":true}' > package.json && `+
			`mkdir -p node_modules/@stryker-mutator/core node_modules/.bin && touch node_modules/keep node_modules/.bin/stryker && `+
			install+` && node /fc-tools/node/check-lock.js /fc-tools/node/package-lock.json "$tools/node_modules/.package-lock.json" &&
			test -f node_modules/keep &&
			for runner in jest vitest; do
			  plugin=node_modules/@stryker-mutator/$runner-runner
			  test -f "$plugin/package.json" || exit 1
			  mkdir -p "node_modules/$runner" && touch "node_modules/$runner/index.js" || exit 1
			  node -e 'require.resolve(process.argv[1], {paths: [require("fs").realpathSync(process.argv[2])]})' "$runner" "$plugin" || exit 1
			done && HOME=/tmp ./node_modules/.bin/stryker --version`)
		if !strings.HasSuffix(out, StrykerVersion) {
			t.Errorf("stryker --version = %q", out)
		}
	})

	t.Run("the same repository under another digest is refused", func(t *testing.T) {
		wrong := repo + "@sha256:" + strings.Repeat("0", 64)
		_, err := prepareTools(t.Context(), d, wrong)
		var unavailable *ToolsUnavailableError
		if !errors.As(err, &unavailable) {
			t.Fatalf("prepare %s = %v, want a refusal", wrong, err)
		}
		if out, _ := exec.CommandContext(t.Context(), docker, "volume", "ls", "-q", "--filter", "name=fc-mutation-tools-000000000000").Output(); len(strings.TrimSpace(string(out))) != 0 {
			t.Errorf("a volume was made for the refused image: %s", out)
		}
	})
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
