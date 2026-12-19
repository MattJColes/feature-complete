package cli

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

// Execute runs the fcx command tree with args and returns the process exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := newRoot(stdout, stderr) //nolint:contextcheck // commands read cmd.Context(), which ExecuteContext sets from ctx
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		var exit *exitError
		if errors.As(err, &exit) {
			// A command that already reported its outcome ends with a code
			// and no message.
			if exit.err != nil {
				fmt.Fprintf(stderr, "fcx: %v\n", err)
			}
			return exit.code
		}
		fmt.Fprintf(stderr, "fcx: %v\n", err)
		return exitToolFailure
	}
	return 0
}

// exitError ends a command with a chosen exit code, such as a verdict's.
// Any other error exits 3.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

func newRoot(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "fcx",
		Short:         "Prove a pull request works by running it",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	configPath := root.PersistentFlags().String("config", defaultConfigPath(),
		"user config file; settings resolve as defaults, then this file, then the manifest, then flags")
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version and the run contract version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "fcx %s\ncontract %s\n",
				buildinfo.Version(), contract.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}
			return nil
		},
	})
	annotate(root.PersistentFlags(), "config", "path", "~/.config/feature-complete/config.yml")
	quiet := root.PersistentFlags().Bool("quiet", false, "print only the result and errors, no progress")
	noColour := root.PersistentFlags().Bool("no-color", false, "turn off colour in human output; also off when stdout is not a terminal or NO_COLOR is set")
	root.AddCommand(newConfigCmd(configPath))
	root.AddCommand(newInitCmd(), newDoctorCmd())
	root.AddCommand(newMapCmd())
	root.AddCommand(newGithubCmd(quiet))
	root.AddCommand(newGitLabCmd(quiet))
	root.AddCommand(newVerifyCmd(configPath, quiet, noColour))
	root.AddCommand(newReportCmd(noColour))
	root.AddCommand(newCriteriaCmd(configPath, quiet))
	root.AddCommand(newDriveCmd())
	return root
}
