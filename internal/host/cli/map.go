package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

// mapDraft is where fc-runner map init writes its draft, in the run folder.
const mapDraft = "feature-map.draft.md"

// newMapCmd builds the map group. map init boots the app through
// fc-runner map init; map lint runs here.
func newMapCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Work with the Feature Map",
	}
	cmd.AddCommand(newMapInitCmd(), newMapRefreshCmd())
	cmd.AddCommand(&cobra.Command{
		Use:   "lint [path]",
		Short: "Check a Feature Map against the feature entry contract",
		Long: "lint prints one feature_map_invalid warning per break of the feature entry contract, as a run " +
			"would, and exits 1 when there is any. path defaults to " + contract.DefaultFeatureMap + ".",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := contract.DefaultFeatureMap
			if len(args) == 1 {
				path = args[0]
			}
			raw, err := os.ReadFile(path)
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("no Feature Map at %s; draft one with fcx map init", path)
			}
			if err != nil {
				return fmt.Errorf("read the Feature Map: %w", err)
			}
			problems := featuremap.Lint(string(raw))
			out := cmd.OutOrStdout()
			for _, p := range problems {
				w := p.Warning()
				if _, err := fmt.Fprintf(out, "warning %s: %s\n", w.Code, w.Message); err != nil {
					return fmt.Errorf("write: %w", err)
				}
			}
			if len(problems) == 0 {
				_, err = fmt.Fprintf(out, "%s: no problems.\n", path)
			} else {
				noun := "problems"
				if len(problems) == 1 {
					noun = "problem"
				}
				_, err = fmt.Fprintf(out, "%s: %d %s.\n", path, len(problems), noun)
			}
			if err != nil {
				return fmt.Errorf("write: %w", err)
			}
			if len(problems) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
	return cmd
}

// DefaultMapPages is fc-runner's crawl.DefaultMaxPages, the pages map init
// opens for each role: a default to tune. tests/ checks the two agree.
const DefaultMapPages = 50

// ErrMapExists is map init's refusal to replace a Feature Map without
// --force.
var ErrMapExists = errors.New("a Feature Map is already there; pass --force to replace it")

type mapInitOptions struct {
	output                  string
	maxPages                int
	force, useHead, refresh bool
}

func newMapRefreshCmd() *cobra.Command {
	o := mapInitOptions{refresh: true}
	cmd := &cobra.Command{
		Use: "refresh", Short: "Print a patch for routes missing from the Feature Map",
		Long: "refresh crawls the default branch in the sandbox, using the same read-only crawl as map init. It prints a patch for new routes and leaves the working tree map alone. With no new routes it prints nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mapInit(cmd.Context(), o, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().IntVar(&o.maxPages, "max-pages", DefaultMapPages, "Most pages to open for each role. A default to tune.")
	return cmd
}

func newMapInitCmd() *cobra.Command {
	var o mapInitOptions
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Draft a Feature Map by crawling the running app",
		Long: "init boots the head commit's app in the sandbox, logs in as each test user, follows same-origin " +
			"links breadth-first and writes a draft Feature Map for you to edit. The crawl only opens pages: it " +
			"never submits a form, and the browser refuses any request but GET or HEAD. It needs no model. The " +
			"manifest comes from the base branch, as a run's does.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mapInit(cmd.Context(), o, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.output, "output", "", "Where to write the draft. The default is the manifest's feature_map, else "+contract.DefaultFeatureMap+".")
	f.IntVar(&o.maxPages, "max-pages", DefaultMapPages, "Most pages to open for each role. A default to tune.")
	f.BoolVar(&o.force, "force", false, "Replace an existing Feature Map.")
	f.BoolVar(&o.useHead, "use-head-manifest", false, "Local only. Read the manifest from your head, not the base.")
	return cmd
}

func mapInit(ctx context.Context, o mapInitOptions, stdout, stderr io.Writer) error {
	if o.maxPages < 1 {
		return fmt.Errorf("--max-pages must be at least 1, not %d", o.maxPages)
	}
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find the working directory: %w", err)
	}
	gw, err := local.New(ctx, local.Options{Dir: wd})
	if err != nil {
		return err
	}
	pr, err := gw.PRContext(ctx)
	if err != nil {
		return err
	}
	if o.refresh && (pr.Base.Ref == "HEAD" || pr.Head.Ref != strings.TrimPrefix(pr.Base.Ref, "origin/") || pr.Head.SHA != pr.Base.SHA) {
		return fmt.Errorf("map refresh needs the default branch at its base revision")
	}
	key, err := gw.RunKey(ctx)
	if err != nil {
		return err
	}
	root := gw.Root()
	loaded, err := config.LoadManifest(ctx, root, pr.Base.SHA, config.LoadOptions{UseHead: o.useHead, CI: inCI(), Head: pr.Head.SHA})
	if errors.Is(err, config.ErrNoManifest) {
		return fmt.Errorf("%w: merge it to the base branch first, or try yours with --use-head-manifest", err)
	}
	if err != nil {
		return err
	}
	var current []byte
	if o.refresh {
		current, err = config.FileAt(ctx, root, pr.Base.SHA, loaded.Manifest.FeatureMapPath())
		if err != nil {
			return fmt.Errorf("read current Feature Map: %w", err)
		}
		if current == nil {
			return fmt.Errorf("no Feature Map to refresh; draft one with fcx map init")
		}
	}
	target := o.output
	if target == "" {
		target = filepath.Join(root, filepath.FromSlash(loaded.Manifest.FeatureMapPath()))
	}
	if _, err := os.Lstat(target); err == nil && !o.force && !o.refresh {
		return fmt.Errorf("%s: %w", relative(wd, target), ErrMapExists)
	}
	if err := ignoreRuns(root); err != nil {
		return err
	}
	dir := filepath.Join(root, ".fc", "map", runID(key))
	draftPath := filepath.Join(dir, mapDraft)
	if err := os.Remove(draftPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove the last draft: %w", err)
	}
	logPath := filepath.Join(dir, runnerLog)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("make the run folder: %w", err)
	}
	fmt.Fprintf(stderr, "fcx: booting %s and crawling it as each role; fc-runner's log is in %s\n",
		short(pr.Head.SHA), relative(wd, logPath))
	req := toolRequest(key, pr, loaded.Manifest, loaded.Source, dir)
	args := []string{"map", "init", "--output", draftPath, "--max-pages", strconv.Itoa(o.maxPages)}
	err = runTool(ctx, req, args, nil, logPath, nil, io.Discard, stderr,
		func(head string) error { return checkout(ctx, root, pr.Head.SHA, head) })
	if err != nil {
		return err
	}
	draft, err := os.ReadFile(draftPath) //nolint:gosec // inside the run folder fcx made
	if err != nil {
		return fmt.Errorf("fc-runner map init wrote no draft: %w", err)
	}
	if o.refresh {
		return mapPatch(ctx, stdout, loaded.Manifest.FeatureMapPath(), string(current), string(draft))
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("write the draft: %w", err)
	}
	// The map is committed and read by everyone, so it is not private.
	if err := os.WriteFile(target, draft, 0o644); err != nil { //nolint:gosec // a committed, world-readable file
		return fmt.Errorf("write the draft: %w", err)
	}
	entries := strings.Count(string(draft), "\n### Sub-features\n")
	_, err = fmt.Fprintf(stdout, "Drafted %d feature %s in %s. Edit every TODO, then run fcx map lint.\n",
		entries, plural(entries, "entry", "entries"), relative(wd, target))
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

// short is a commit's first 12 digits.
func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// Use git's own patch format so paths, line endings and missing final
// newlines round-trip through git apply.
func mapPatch(ctx context.Context, out io.Writer, path, current, draft string) error {
	proposed, err := featuremap.Refresh(current, draft)
	if err != nil {
		return err
	}
	if proposed == current {
		return nil
	}
	if !filepath.IsLocal(path) {
		return fmt.Errorf("invalid Feature Map path")
	}
	dir, err := os.MkdirTemp("", "fc-map-*")
	if err != nil {
		return fmt.Errorf("create patch directory: %w", err)
	}
	defer os.RemoveAll(dir)
	for side, text := range map[string]string{"a": current, "b": proposed} {
		file := filepath.Join(dir, side, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return fmt.Errorf("create map directory: %w", err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			return fmt.Errorf("write map for comparison: %w", err)
		}
	}
	cmd := exec.CommandContext(ctx, "git", "diff", "--no-index", "--no-prefix", "--no-ext-diff", "--no-textconv", "--no-color", "--", "a", "b")
	cmd.Dir = dir
	patch, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return fmt.Errorf("cannot generate Feature Map patch: %w", err)
	}
	if len(patch) == 0 {
		return fmt.Errorf("empty Feature Map patch")
	}
	if _, err := out.Write(patch); err != nil {
		return fmt.Errorf("write Feature Map patch: %w", err)
	}
	return nil
}
