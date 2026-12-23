package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
)

// exitToolFailure is the exit code for a usage error or a broken tool. It is
// never a verdict.
const exitToolFailure = 3

// Execute runs the fc-runner command tree with args and returns the process exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := newRoot(stdout, stderr) //nolint:contextcheck // commands read ctx from ExecuteContext below
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, errUnhealthy) {
			return exitUnhealthy
		}
		fmt.Fprintf(stderr, "fc-runner: %v\n", err)
		return exitToolFailure
	}
	return 0
}

func newRoot(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "fc-runner",
		Short:         "Run a verification inside the sandbox boundary",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version and the run contract version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "fc-runner %s\ncontract %s\n",
				buildinfo.Version(), contract.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}
			return nil
		},
	})
	root.AddCommand(runCommand(stdout, stderr, runDeps{}))
	root.AddCommand(driveCommand(stdout, stderr))
	root.AddCommand(mapCommand(stdout, stderr, mapDeps{}))
	root.AddCommand(doctorCommand(stderr, doctorDeps{}))
	root.AddCommand(criteriaCommand(stdout, stderr, runDeps{}))
	root.AddCommand(driverCommand(driverDeps{}))
	root.AddCommand(helperCommands()...)
	return root
}
