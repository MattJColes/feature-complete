package browser

import (
	"context"
	"errors"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// TestDoHonoursACancelledContext: the Playwright API takes no context, so a
// cancelled caller stops the browser action at the door rather than running
// it anyway.
func TestDoHonoursACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := &Attempt{blocked: &blockLog{}}
	err := a.Do(ctx, func(playwright.Page) error {
		t.Error("the action ran on a cancelled context")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want context.Canceled", err)
	}
}
