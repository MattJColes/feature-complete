//go:build unix

package browser

import (
	"path/filepath"
	"testing"
	"time"
)

// TestTheDriverLockShutsOutASecondHolder holds the install lock and checks
// that a second holder waits for it. Test binaries of several packages
// install the driver at once, and one ran node while another was still
// unpacking it.
func TestTheDriverLockShutsOutASecondHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock", "driver.lock")
	unlock, err := lockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan error, 1)
	go func() {
		second, err := lockFile(path)
		if err == nil {
			err = second()
		}
		entered <- err
	}()
	select {
	case err := <-entered:
		t.Fatalf("a second holder got the lock while it was held (err %v)", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-entered:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second holder never got the lock")
	}
}
