// Command fc-runner is the sandbox side of feature-complete. It holds model
// credentials only, drives the app in the sandbox and writes the result. The
// wiring lives in internal/runner/app.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/MattJColes/feature-complete/internal/runner/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := app.Execute(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
