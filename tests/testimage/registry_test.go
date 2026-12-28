package testimage_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/tests/testimage"
)

func TestRegistryLeavesPullsToDockerRunAndReadsOnlyTheContainerID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	port := strings.TrimPrefix(server.URL, "http://")
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("TEST_PORT", port)
	removed := filepath.Join(dir, "removed")
	t.Setenv("REMOVED", removed)
	t.Cleanup(func() {
		if _, err := os.Stat(removed); err != nil {
			t.Errorf("registry cleanup did not run: %v", err)
		}
	})
	const docker = `#!/bin/sh
case "$*" in
	*--pull*) exit 1 ;;
	"run "*registry@sha256:*) echo 'pull progress' >&2; echo registry-id ;;
	"port registry-id 5000/tcp") echo "$TEST_PORT" ;;
	"rm -f -v registry-id") : > "$REMOVED" ;;
	*) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o700); err != nil { //nolint:gosec // executable fake Docker client in the test directory
		t.Fatal(err)
	}
	if got := testimage.StartRegistry(t); got != port {
		t.Fatalf("registry address %q, want %q", got, port)
	}
}
