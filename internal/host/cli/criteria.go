package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/comment"
	"github.com/MattJColes/feature-complete/internal/host/launch"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

// criteriaFormats are fcx criteria's --format values.
func criteriaFormats() []string { return []string{"human", "json", "markdown"} }

func newCriteriaCmd(configPath *string, quiet *bool) *cobra.Command {
	var o verifyOptions
	cmd := &cobra.Command{
		Use:   "criteria",
		Short: "Print the acceptance criteria for a change without running it",
		Long: "Criteria runs only the intent stage: fc-runner reads the change's description, its diff and the " +
			"Feature Map and asks the model for the criteria. It boots nothing and starts no container, so it " +
			"is a cheap look at what feature-complete thinks a change does before a full run. It writes its " +
			"request and fc-runner's log under .fc/criteria/<run id>/. It exits 0 with the criteria, 2 when " +
			"the change cannot run or fc-runner is missing or will not start, and 3 when fcx or fc-runner failed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			progressOut := cmd.ErrOrStderr()
			if *quiet {
				progressOut = io.Discard
			}
			return criteria(cmd.Context(), o, *configPath, cmd.OutOrStdout(), cmd.ErrOrStderr(), progressOut)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.base, "base", "", "base to compare against (default origin/HEAD, then origin/main, origin/master, main, master)")
	f.BoolVar(&o.working, "working", false, "include uncommitted edits and untracked files; the worktree digest joins the run key")
	f.StringVar(&o.pr, "pr", "", "read a remote pull request instead of the worktree (phase 2)")
	f.StringVar(&o.format, "format", "human", "what to print on stdout: "+strings.Join(criteriaFormats(), ", "))
	f.StringVar(&o.model, "model", "", "override model.model, to compare models on the same change")
	annotate(f, "base", "ref", "")
	annotate(f, "pr", "url or number", "")
	hide(f, "pr")
	return cmd
}

func criteria(ctx context.Context, o verifyOptions, configPath string, stdout, stderr, progressOut io.Writer) error {
	switch {
	case !slices.Contains(criteriaFormats(), o.format):
		return fmt.Errorf("--format %q is not one of %s", o.format, strings.Join(criteriaFormats(), ", "))
	case o.pr != "":
		return errors.New("--pr needs a forge adapter, which arrives in phase 2; check out the branch and run fcx criteria instead")
	}
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find the working directory: %w", err)
	}
	gw, err := local.New(ctx, local.Options{Dir: wd, Base: o.base, Working: o.working})
	if err != nil {
		return err
	}
	pr, err := gw.PRContext(ctx)
	if err != nil {
		return err
	}
	key, err := gw.RunKey(ctx)
	if err != nil {
		return err
	}
	for line := range strings.Lines(local.Describe(pr, key)) {
		fmt.Fprintln(progressOut, terminal(strings.TrimSuffix(line, "\n")))
	}
	if err := ignoreRuns(gw.Root()); err != nil {
		return err
	}
	r := &run{o: o, repo: gw.Root(), pr: pr, key: key, stdout: stdout, stderr: stderr, progress: progressOut,
		dir: filepath.Join(gw.Root(), ".fc", "criteria", runID(key))}
	// Each look starts clean: the folder holds one request and its log.
	if err := os.RemoveAll(r.dir); err != nil {
		return fmt.Errorf("clear %s: %w", r.dir, err)
	}
	if err := os.MkdirAll(r.dir, 0o750); err != nil {
		return fmt.Errorf("make %s: %w", r.dir, err)
	}
	req, reason, err := r.request(ctx, configPath, inCI())
	if err != nil {
		return err
	}
	if reason != "" {
		return &exitError{code: exitNotRunnable, err: fmt.Errorf("the change cannot run (%s), so it has no criteria", reason)}
	}
	// The intent stage reads only the diff and the Feature Map: no checkout.
	if err := writeChange(ctx, &req, workspaceSource{Repo: gw.Root(), Diff: pr.Diff}); err != nil {
		return err
	}
	logs, err := os.Create(filepath.Join(r.dir, runnerLog))
	if err != nil {
		return fmt.Errorf("open %s: %w", runnerLog, err)
	}
	out, err := launch.Criteria(ctx, req, launch.Options{OnEvent: progress(progressOut), Stderr: logs})
	err = errors.Join(err, logs.Close())
	if errors.Is(err, launch.ErrRunnerUnavailable) {
		// fcx verify ends this not_runnable, so criteria exits as it does.
		return &exitError{code: exitNotRunnable, err: fmt.Errorf("the change cannot run (sandbox_unavailable), so it has no criteria: %w", err)}
	}
	if err != nil {
		return fmt.Errorf("%w\nfc-runner's log is in %s", err, filepath.Join(r.dir, runnerLog))
	}
	return printCriteria(stdout, o.format, out)
}

// criteriaJSON is fcx criteria's --format json.
type criteriaJSON struct {
	Criteria []contract.Criterion `json:"criteria"`
	Warnings []contract.Warning   `json:"warnings"`
	Skipped  bool                 `json:"skipped"`
	Reason   string               `json:"reason,omitempty"`
}

func printCriteria(w io.Writer, format string, out *launch.CriteriaOutcome) error {
	var b strings.Builder
	skipped := "No criteria: intake classed the change as " + strings.ReplaceAll(out.Reason, "_", " ") +
		", so fcx verify would end not_applicable."
	switch format {
	case "json":
		doc := criteriaJSON{Criteria: out.Criteria, Warnings: out.Warnings, Skipped: out.Skipped, Reason: out.Reason}
		if doc.Criteria == nil {
			doc.Criteria = []contract.Criterion{}
		}
		if doc.Warnings == nil {
			doc.Warnings = []contract.Warning{}
		}
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return fmt.Errorf("encode the criteria: %w", err)
		}
		b.Write(append(raw, '\n'))
	case "markdown":
		if out.Skipped {
			b.WriteString(comment.Prose(skipped) + "\n")
			break
		}
		b.WriteString("| # | Given | When | Then | Surface | Risk | Source | Expected check |\n|---|---|---|---|---|---|---|---|\n")
		for _, c := range out.Criteria {
			expected, err := json.Marshal(c.Expected)
			if err != nil {
				return fmt.Errorf("encode expected check: %w", err)
			}
			fmt.Fprintf(&b, "| %d | %s | %s | %s | %s | %s | %s | %s |\n", c.Number, comment.Prose(c.Given),
				comment.Prose(c.When), comment.Prose(c.Then), c.Surface, comment.Prose(c.Risk), comment.Prose(c.Source), comment.Prose(string(expected)))
		}
		for _, warn := range out.Warnings {
			fmt.Fprintf(&b, "\n**Warning (%s):** %s\n", comment.Prose(warn.Code), comment.Prose(warn.Message))
		}
	default:
		if out.Skipped {
			b.WriteString(terminal(skipped) + "\n")
			break
		}
		for _, c := range out.Criteria {
			fmt.Fprintf(&b, "%d. Given %s, when %s, then %s.\n", c.Number, terminal(c.Given), terminal(c.When),
				strings.TrimSuffix(terminal(c.Then), "."))
			tags := []string{string(c.Surface), "risk " + c.Risk, c.Source}
			if c.Route != "" {
				tags = append(tags, c.Route)
			}
			if c.Role != "" {
				tags = append(tags, "as "+c.Role)
			}
			fmt.Fprintf(&b, "   [%s]\n", terminal(strings.Join(tags, ", ")))
			expected, err := json.Marshal(c.Expected)
			if err != nil {
				return fmt.Errorf("encode expected check: %w", err)
			}
			fmt.Fprintf(&b, "   Expected check: %s\n", terminal(string(expected)))
		}
		for _, warn := range out.Warnings {
			fmt.Fprintf(&b, "Warning %s: %s\n", terminal(warn.Code), terminal(warn.Message))
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write the criteria: %w", err)
	}
	return nil
}
