package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/live"
	"github.com/MattJColes/feature-complete/internal/runner/stages/crawl"
)

// mapDeps are what map init reaches outside the process. Tests replace
// them.
type mapDeps struct {
	getenv func(string) string
	// mapInit boots, crawls and drafts; nil means the live stages.
	mapInit func(ctx context.Context, o live.Options, maxPages int) (string, error)
}

func mapCommand(stdout, stderr io.Writer, deps mapDeps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Work with the Feature Map",
	}
	var requestPath, output string
	var maxPages int
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Crawl the head app and draft a Feature Map",
		Long: "map init boots the head app from run-request.json, logs in as each test user, follows " +
			"same-origin links breadth-first and writes a draft Feature Map. It opens pages only: it never " +
			"clicks, fills or submits, and refuses any write a page's own script tries. It needs no model.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mapInit(cmd.Context(), requestPath, output, maxPages, stdout, stderr, deps)
		},
	}
	initCmd.Flags().StringVar(&requestPath, "request", "", "path to run-request.json")
	initCmd.Flags().StringVar(&output, "output", "", "where to write the draft")
	initCmd.Flags().IntVar(&maxPages, "max-pages", crawl.DefaultMaxPages, "pages to open for each role, a default to tune")
	_ = initCmd.MarkFlagRequired("request")
	_ = initCmd.MarkFlagRequired("output")
	cmd.AddCommand(initCmd)
	return cmd
}

func mapInit(ctx context.Context, requestPath, output string, maxPages int, stdout, stderr io.Writer, deps mapDeps) error {
	if maxPages < 1 {
		return fmt.Errorf("--max-pages must be at least 1, not %d", maxPages)
	}
	req, err := readRequest(requestPath)
	if err != nil {
		return err
	}
	o := toolOptions(req, stderr, deps.getenv)
	run := deps.mapInit
	if run == nil {
		run = func(ctx context.Context, o live.Options, maxPages int) (string, error) {
			return live.New(o).MapInit(ctx, maxPages)
		}
	}
	draft, err := run(ctx, o, maxPages)
	if err != nil {
		return fmt.Errorf("map init: %w", err)
	}
	if dir := filepath.Dir(output); dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("map init: %w", err)
		}
	}
	if err := os.WriteFile(output, []byte(draft), 0o644); err != nil { //nolint:gosec // a file the user reviews and commits
		return fmt.Errorf("map init: write the draft: %w", err)
	}
	entries := strings.Count(draft, "\n### Sub-features\n")
	if _, err := fmt.Fprintf(stdout, "Drafted %d feature %s in %s. Edit every TODO, then run fcx map lint.\n",
		entries, plural(entries, "entry", "entries"), output); err != nil {
		return fmt.Errorf("map init: %w", err)
	}
	return nil
}

// toolOptions are the live options for a command that boots the app with
// no model: map init and doctor.
func toolOptions(req contract.Request, stderr io.Writer, getenv func(string) string) live.Options {
	if getenv == nil {
		getenv = os.Getenv
	}
	o := live.Options{
		Request: req, Log: stderr,
		RegistryCA:    getenv(envRegistryCA),
		RequireGVisor: getenv(envRequireGVisor) == "1",
		Scratch:       inRunDir(req.Workspace.Dir, filepath.Join(req.Workspace.StateDir, "scratch")),
	}
	for _, m := range strings.Split(getenv(envRegistryMirrors), ",") {
		if m = strings.TrimSpace(m); m != "" {
			o.RegistryMirrors = append(o.RegistryMirrors, m)
		}
	}
	if exe, err := os.Executable(); err == nil {
		o.Helper = exe
	}
	if ff, err := capture.FindFFmpeg(); err == nil {
		o.FFmpeg = ff
	}
	return o
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
