package cli

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The app's build reads the checkout as whoever its image runs as, often
// not the user fcx runs as, so a checkout is readable by everyone, as a git
// clone is, and keeps the executable bit.
func TestCheckoutsAreReadableByTheAppsBuild(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "src", "go.mod"), "module x\n")
	writeFile(t, filepath.Join(dir, "run.sh"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o755); err != nil { //nolint:gosec // the test's own script
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")

	want := map[string]os.FileMode{"src": 0o755 | os.ModeDir, "src/go.mod": 0o644, "run.sh": 0o755}
	for name, copyTo := range map[string]func(out string) error{
		"checkout": func(out string) error { return checkout(t.Context(), dir, "HEAD", out) },
		"working":  func(out string) error { return copyWorktree(t.Context(), dir, out) },
	} {
		out := filepath.Join(t.TempDir(), "head")
		if err := copyTo(out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for rel, mode := range want {
			info, err := os.Stat(filepath.Join(out, rel))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if info.Mode() != mode {
				t.Errorf("%s: %s has mode %v, want %v", name, rel, info.Mode(), mode)
			}
		}
	}
}

func TestWriteInStaysInTheRunFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	for _, name := range []string{"../out.txt", "/etc/out.txt", "a/../../out.txt"} {
		if err := writeIn(dir, name, []byte("x")); err == nil {
			t.Errorf("writeIn wrote %q outside the run folder", name)
		}
	}
	if err := writeIn(dir, "evidence/a.json", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "evidence", "a.json")); err != nil || string(b) != "x" {
		t.Errorf("read back %q, %v", b, err)
	}
}

// Two zero blocks end the tar stream. An archiver can still be writing
// padding that exceeds the capacity of the pipe.
func TestCheckoutDrainsArchivePaddingBeforeWaiting(t *testing.T) {
	dir := t.TempDir()
	git := filepath.Join(dir, "git")
	writeFile(t, git, "#!/bin/sh\nexec dd if=/dev/zero bs=65536 count=32\n")
	if err := os.Chmod(git, 0700); err != nil { //nolint:gosec // the test executable is private to this temporary directory
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := checkout(ctx, dir, "HEAD", t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
