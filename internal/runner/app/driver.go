package app

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// driverDeps are what the driver command reaches outside the process. Tests
// replace them.
type driverDeps struct {
	// install makes sure the driver is on disk; nil means
	// browser.InstallDriver.
	install func(log io.Writer) (string, error)
}

// driverCommand installs or checks playwright-go's driver and prints where
// it is. The release image runs it at build time, so the driver is checked
// and patched before it ships, and a run then needs no download. Offline,
// with PLAYWRIGHT_DRIVER_PATH set, it fails instead of downloading when the
// driver there is missing or the wrong version.
func driverCommand(deps driverDeps) *cobra.Command {
	if deps.install == nil {
		deps.install = browser.InstallDriver
	}
	return &cobra.Command{
		Use:    "driver",
		Short:  "Install or check the Playwright driver and print its directory",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := deps.install(cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "playwright driver: %s\n", dir); err != nil {
				return fmt.Errorf("write the driver directory: %w", err)
			}
			return nil
		},
	}
}
