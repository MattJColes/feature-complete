package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exampleMap(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../examples/feature-map.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestMapLintPassesTheExample(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"map", "lint", "../../../examples/feature-map.md"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if stdout.String() != "../../../examples/feature-map.md: no problems.\n" {
		t.Errorf("stdout %q", stdout.String())
	}
}

func TestMapLintWarnsAndExitsOne(t *testing.T) {
	md := strings.Replace(exampleMap(t), "### Gotchas\n\n- The table loads", "### Notes\n\n- The table loads", 1)
	path := filepath.Join(t.TempDir(), "feature-map.md")
	if err := os.WriteFile(path, []byte(md), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"map", "lint", path}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", code, stderr.String())
	}
	want := "warning feature_map_invalid: Feature Map entry \"Invoices List\": \"Notes\" is not one of the four sections; missing \"Gotchas\"\n" +
		path + ": 1 problem.\n"
	if stdout.String() != want {
		t.Errorf("stdout\n%q\nwant\n%q", stdout.String(), want)
	}
}

func TestMapLintReadsTheDefaultPath(t *testing.T) {
	example := exampleMap(t)
	dir := t.TempDir()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	if code := Execute(t.Context(), []string{"map", "lint"}, &stdout, &stderr); code != 3 ||
		!strings.Contains(stderr.String(), "no Feature Map at .feature-complete/feature-map.md") {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if err := os.MkdirAll(filepath.Join(dir, ".feature-complete"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".feature-complete", "feature-map.md"), []byte(example), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := Execute(t.Context(), []string{"map", "lint"}, &stdout, &stderr); code != 0 {
		t.Errorf("exit %d, stdout %q", code, stdout.String())
	}
}
