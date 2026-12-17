package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/doctor"
	"github.com/MattJColes/feature-complete/internal/host/scaffold"
)

// exitNotRunnable is the exit code when the setup cannot run a change: the
// gate's code for not_runnable.
const exitNotRunnable = 2

func newInitCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Draft a .feature-complete.yml for this repo",
		Long: "Reads the repo's compose file, Dockerfile and package manifests and writes a draft " +
			"manifest, with a TODO comment on each line it guessed. When the repo has no Dockerfile, it " +
			"drafts one for a Node, Python, Go or Rails app, marked TODO for review, and never " +
			"overwrites one. It never runs the app, and keeps an existing manifest unless --force is given.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("find the repo: %w", err)
			}
			if _, err := scaffold.Write(dir, force); err != nil {
				return fmt.Errorf("init: %w", err)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s. Check each line marked TODO, then run fcx doctor.\n", config.ManifestFile); err != nil {
				return fmt.Errorf("init: %w", err)
			}
			dockerfile, err := scaffold.WriteDockerfile(dir)
			if err != nil {
				return fmt.Errorf("init: %w", err)
			}
			if dockerfile != "" {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s, because the repo had none. Review it before you rely on it.\n", filepath.Base(dockerfile)); err != nil {
					return fmt.Errorf("init: %w", err)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing manifest.")
	return cmd
}

func newDoctorCmd() *cobra.Command {
	var output string
	var noBoot bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check this repo and machine are ready to verify a change",
		Long: "Checks the manifest, fc-runner, the container runtime, ffmpeg and the browser image, then " +
			"boots the app in the sandbox: build, start, health, each setup command, login as each test " +
			"user and one photo per role. It prints pass, warn or fail for each with a fix, and exits 2 when " +
			"a check fails. A browser image not pulled yet is a warning, since the first run pulls it. Nothing from the repo runs outside the sandbox. " +
			"The fc-runner check shows the host binary or release image. On a Mac, booting uses the image by default. " +
			"--no-boot checks the host binary by default. Set FC_RUNNER to override the mode. " +
			"--no-boot checks only the tools, for a machine that cannot boot the app (it needs no git repo).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("find the repo: %w", err)
			}
			out, err := filepath.Abs(output)
			if err != nil {
				return fmt.Errorf("doctor: --output: %w", err)
			}
			if !cmd.Flags().Changed("output") {
				if err := ignoreRuns(dir); err != nil {
					return fmt.Errorf("doctor: %w", err)
				}
			}
			if err := os.MkdirAll(out, 0o750); err != nil {
				return fmt.Errorf("doctor: %w", err)
			}
			opts := doctor.Options{Dir: dir, Boot: doctorBoot(dir, out, cmd.ErrOrStderr())}
			if noBoot {
				opts.SkipBoot = "--no-boot"
			}
			checks := doctor.Run(cmd.Context(), opts)
			log, err := os.Create(filepath.Join(out, "doctor.log")) //nolint:gosec // the folder the user passed with --output
			if err != nil {
				return fmt.Errorf("doctor: %w", err)
			}
			doctor.Print(io.MultiWriter(cmd.OutOrStdout(), log), checks)
			if err := log.Close(); err != nil {
				return fmt.Errorf("doctor: %w", err)
			}
			if doctor.Failed(checks) {
				n := 0
				for _, c := range checks {
					if c.Status == doctor.Fail {
						n++
					}
				}
				return &exitError{code: exitNotRunnable, err: fmt.Errorf("doctor: %d %s failed", n, plural(n, "check", "checks"))}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", filepath.Join(".fc", "doctor"), "Folder for doctor.log, runner.log and the photos.")
	cmd.Flags().BoolVar(&noBoot, "no-boot", false, "Check the tools only; skip booting the app, logging in and the photos.")
	return cmd
}
