package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/live"
)

// doctorDeps are what doctor reaches outside the process. Tests replace
// them.
type doctorDeps struct {
	getenv func(string) string
	// doctor boots, logs in and photographs; nil means the live stages.
	doctor func(ctx context.Context, o live.Options, out string) (contract.DoctorReport, error)
}

func doctorCommand(stderr io.Writer, deps doctorDeps) *cobra.Command {
	var requestPath, output string
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Boot the head app for fcx doctor and report each step",
		Long: "doctor boots the head app from run-request.json as a run does, logs in as each test user and takes one " +
			"photo of app.base_url per role. It writes " + contract.DoctorFile + " and photos/ into --output. A step " +
			"that fails is reported there, not as an error. It needs no model.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return doctor(cmd.Context(), requestPath, output, stderr, deps)
		},
	}
	cmd.Flags().StringVar(&requestPath, "request", "", "path to run-request.json")
	cmd.Flags().StringVar(&output, "output", "", "folder for "+contract.DoctorFile+" and the photos")
	_ = cmd.MarkFlagRequired("request")
	_ = cmd.MarkFlagRequired("output")
	return cmd
}

func doctor(ctx context.Context, requestPath, output string, stderr io.Writer, deps doctorDeps) error {
	req, err := readRequest(requestPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(output, 0o750); err != nil {
		return fmt.Errorf("doctor: %w", err)
	}
	run := deps.doctor
	if run == nil {
		run = func(ctx context.Context, o live.Options, out string) (contract.DoctorReport, error) {
			return live.New(o).Doctor(ctx, out)
		}
	}
	rep, err := run(ctx, toolOptions(req, stderr, deps.getenv), output)
	if err != nil {
		return fmt.Errorf("doctor: %w", err)
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fmt.Errorf("doctor: encode the report: %w", err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return fmt.Errorf("doctor: %w", err)
	}
	if err := v.Validate(contract.KindDoctorReport, raw); err != nil {
		return fmt.Errorf("doctor: refusing to write an invalid report: %w", err)
	}
	if err := os.WriteFile(filepath.Join(output, contract.DoctorFile), append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("doctor: %w", err)
	}
	return nil
}
