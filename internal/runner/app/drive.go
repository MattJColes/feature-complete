package app

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/runner/live"
)

func driveCommand(stdout, stderr io.Writer) *cobra.Command {
	var path, role string
	cmd := &cobra.Command{Use: "drive", Short: "Relay one sandbox browser over standard input and output", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		req, err := readRequest(path)
		if err != nil {
			return err
		}
		if req.Mode != "local" {
			return fmt.Errorf("drive needs a local request")
		}
		return live.New(toolOptions(req, stderr, os.Getenv)).Drive(cmd.Context(), role, cmd.InOrStdin(), stdout)
	}}
	cmd.Flags().StringVar(&path, "request", "", "path to run-request.json")
	cmd.Flags().StringVar(&role, "role", "", "test user role")
	_ = cmd.MarkFlagRequired("request")
	return cmd
}
