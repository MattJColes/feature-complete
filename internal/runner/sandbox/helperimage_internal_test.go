package sandbox

import (
	"crypto/rand"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
