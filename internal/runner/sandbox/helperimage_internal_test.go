package sandbox

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// TestHelperImageImportsOnceUnderConcurrentRuns runs helperImage for the
// same new binary from several goroutines at once, as parallel runs or test
// packages do. Every caller must get the tag; none may fail because another
// imported it first.
func TestHelperImageImportsOnceUnderConcurrentRuns(t *testing.T) {
	docker, err := exec.LookPath("docker")
	if err != nil || exec.CommandContext(t.Context(), docker, "info").Run() != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatal("FC_REQUIRE_DOCKER=1 but Docker is not available")
		}
		t.Skip("Docker is not available")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "helper")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, src)
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH, "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	// Trailing random bytes give a hash no earlier run imported.
	f, err := os.OpenFile(bin, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(f, rand.Reader, 32); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	const callers = 6
	tags := make([]string, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		d, err := newDockerCLI(t.Context(), docker, os.Environ(), t.TempDir(), dir, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() { tags[i], errs[i] = helperImage(t.Context(), d, bin) })
	}
	wg.Wait()
	t.Cleanup(func() {
		if tags[0] != "" {
			_ = exec.Command(docker, "image", "rm", "-f", tags[0]).Run() //nolint:noctx // cleanup runs after the test context ends
		}
	})
	for i := range callers {
		if errs[i] != nil {
			t.Errorf("caller %d: %v", i, errs[i])
		}
		if tags[i] != tags[0] {
			t.Errorf("caller %d got tag %q, want %q", i, tags[i], tags[0])
		}
	}
}

// TestHelperImageHasACAFolderTheGatewayOwns: Docker fills a new volume
// from the image's folder at its mount point, owner included, so the
// gateway, which runs as a non-root user on a read-only root, can write
// its CA certificate to the volume.
func TestHelperImageHasACAFolderTheGatewayOwns(t *testing.T) {
	raw, err := helperTar([]byte("binary"))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(raw))
	found := map[string]*tar.Header{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		found[h.Name] = h
	}
	ca := found[strings.TrimPrefix(gatewayCADirInContainer, "/")+"/"]
	if ca == nil || ca.Typeflag != tar.TypeDir || ca.Uid != 65532 || ca.Gid != 65532 {
		t.Errorf("the CA folder is %+v, want a folder owned by 65532", ca)
	}
	if bin := found["fc-runner"]; bin == nil || bin.Uid != 0 || bin.Mode&0o222 != 0 {
		t.Errorf("fc-runner is %+v, want it root-owned and read-only", bin)
	}
}

func TestConcurrentImportCanTemporarilyRemoveTheTag(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "image inspect *", code: 1, once: "initial"},
		rule{pattern: "image import *", code: 1, output: "AlreadyExists: image already exists"},
		rule{pattern: "image inspect *", code: 1, once: "replacing"},
	)
	tag, err := importHelper(t.Context(), d, []byte("layer"))
	if err != nil || !strings.HasPrefix(tag, "fc-runner-helper:") {
		t.Fatalf("tag %q: %v", tag, err)
	}
	if n := count(f.calls(), "image import "); n != 1 {
		t.Errorf("imported %d times, want one import", n)
	}
}
