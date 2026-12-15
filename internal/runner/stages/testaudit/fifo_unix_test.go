//go:build unix

package testaudit_test

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

func TestATestFileThatIsAFIFOIsRefusedWithoutBlocking(t *testing.T) {
	head := writeTree(t, map[string]string{})
	if err := syscall.Mkfifo(filepath.Join(head, "test_pipe.py"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := testaudit.FindNewTests(head, []testaudit.TestFile{{Path: "test_pipe.py", Added: true}})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("FindNewTests read a FIFO as a test file")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("FindNewTests blocked opening a FIFO")
	}
}
