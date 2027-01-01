package cli

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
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

func regEntry(w *tar.Writer, t *testing.T, name, body string) {
	t.Helper()
	h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}
	if err := w.WriteHeader(h); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, body); err != nil {
		t.Fatal(err)
	}
}

func symlinkEntry(w *tar.Writer, t *testing.T, name, target string) {
	t.Helper()
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: target}); err != nil {
		t.Fatal(err)
	}
}

// A hostile tar, as a pull request's git archive could hold, must fail
// extraction with nothing written outside the target directory.
func TestExtractRefusesAHostileTar(t *testing.T) {
	cases := map[string]struct {
		build   func(w *tar.Writer, t *testing.T)
		wantErr bool
		escaped string // relative to the parent of the target dir, must not exist
	}{
		"a plain file extracts": {
			build: func(w *tar.Writer, t *testing.T) { regEntry(w, t, "keep.txt", "x") },
		},
		"a path that leaves it": {
			build:   func(w *tar.Writer, t *testing.T) { regEntry(w, t, "../escape.txt", "x") },
			wantErr: true,
			escaped: "escape.txt",
		},
		"an absolute path": {
			build:   func(w *tar.Writer, t *testing.T) { regEntry(w, t, "/escape-abs.txt", "x") },
			wantErr: true,
		},
		"a write through a symlink that leaves it": {
			build: func(w *tar.Writer, t *testing.T) {
				symlinkEntry(w, t, "link", "..")
				regEntry(w, t, "link/escape.txt", "x")
			},
			wantErr: true,
			escaped: "escape.txt",
		},
		"a duplicate file": {
			build: func(w *tar.Writer, t *testing.T) {
				regEntry(w, t, "dup.txt", "one")
				regEntry(w, t, "dup.txt", "two")
			},
			wantErr: true,
		},
		"a duplicate symlink": {
			build: func(w *tar.Writer, t *testing.T) {
				symlinkEntry(w, t, "dup", "a")
				symlinkEntry(w, t, "dup", "b")
			},
			wantErr: true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "work")
			if err := os.MkdirAll(base, 0o750); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(base, "head")
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			c.build(tw, t)
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			err := extract(bytes.NewReader(buf.Bytes()), dir)
			if c.wantErr {
				if err == nil {
					t.Fatal("extract accepted a hostile tar")
				}
				if c.escaped != "" {
					if _, statErr := os.Stat(filepath.Join(base, c.escaped)); !os.IsNotExist(statErr) {
						t.Errorf("%s was created outside the target dir: %v", c.escaped, statErr)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("extract: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "keep.txt")); statErr != nil {
				t.Errorf("the plain file was not extracted: %v", statErr)
			}
		})
	}
}
