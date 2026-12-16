// Command fcx is the host side of feature-complete. It holds forge tokens and
// store credentials, builds the run request and posts the result. The
// wiring lives in internal/host/cli.
package main

import (
	"context"
	"os"

	"github.com/MattJColes/feature-complete/internal/host/cli"
)

func main() {
	ctx, stop := cli.SignalContext(context.Background())
	code := cli.Execute(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
