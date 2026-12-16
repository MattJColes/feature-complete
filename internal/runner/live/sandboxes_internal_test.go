package live

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// TestWaitWaitsForEverySandboxToClose checks Wait returns only once each
// sandbox that began to boot has ended, and that a boot asked for once Wait
// began is refused, so a stopping run starts nothing new to remove.
func TestWaitWaitsForEverySandboxToClose(t *testing.T) {
	var sbs Sandboxes
	endA, err := sbs.begin()
	if err != nil {
		t.Fatal(err)
	}
	endB, err := sbs.begin()
	if err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- sbs.Wait(t.Context()) }()

	endA()
	endA() // ending twice counts once
	select {
	case err := <-waited:
		t.Fatalf("Wait returned %v with a sandbox still open", err)
	case <-time.After(100 * time.Millisecond):
	}
	if _, err := sbs.begin(); err == nil {
		t.Error("a boot began after Wait started")
	}
	endB()
	select {
	case err := <-waited:
		if err != nil {
			t.Errorf("Wait: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return once every sandbox had closed")
	}
}

// TestWaitGivesUpAtItsBound checks a sandbox that never finishes closing
// cannot hold Wait past its context, and that the error says how many are
// left.
func TestWaitGivesUpAtItsBound(t *testing.T) {
	var sbs Sandboxes
	if _, err := sbs.begin(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	err := sbs.Wait(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait: %v, want the deadline", err)
	}
	if want := "1 sandbox"; !strings.Contains(err.Error(), want) {
		t.Errorf("Wait: %q does not say %q", err, want)
	}
}

// TestANilTrackerCountsNothing checks the stages work without a tracker, as
// doctor and map init run them.
func TestANilTrackerCountsNothing(t *testing.T) {
	var sbs *Sandboxes
	end, err := sbs.begin()
	if err != nil {
		t.Fatal(err)
	}
	end()
	if err := sbs.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}
