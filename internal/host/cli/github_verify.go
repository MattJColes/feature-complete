package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/federation"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/github"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

func newGithubCmd(quiet *bool) *cobra.Command {
	parent := &cobra.Command{Use: "github", Short: "Run GitHub Actions jobs"}
	var base, head, output string
	cmd := &cobra.Command{Use: "verify", Short: "Verify a pull request with a read-only GitHub token", Long: "Read the pull_request event and the merge base manifest. Run only for a matching label or path. Write the evidence and reports without posting.", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r := &run{repo: base, headRepo: head, stdout: cmd.OutOrStdout(), stderr: cmd.ErrOrStderr(), progress: cmd.ErrOrStderr()}
			if *quiet {
				r.progress = io.Discard
			}
			return r.githubVerify(cmd.Context(), output)
		}}
	flags := cmd.Flags()
	flags.StringVar(&base, "base-path", "base", "checkout at the merge base")
	flags.StringVar(&head, "head-path", "head", "checkout at the pull request head")
	flags.StringVar(&output, "output", "fc-out", "new folder for the run artifact")
	for _, flag := range []string{"base-path", "head-path", "output"} {
		annotate(flags, flag, "path", "")
	}
	parent.AddCommand(cmd, newGithubPostCmd())
	return parent
}

func checkoutAt(ctx context.Context, dir, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "HEAD").Output() //nolint:gosec // checkout path is the value of -C
	if err != nil {
		return fmt.Errorf("read checkout %s: %w", dir, err)
	}
	if got := strings.TrimSpace(string(raw)); got != want {
		return fmt.Errorf("checkout %s is at %s, expected %s", dir, got, want)
	}
	return nil
}

func (r *run) githubVerify(ctx context.Context, output string) error {
	if os.Getenv("GITHUB_EVENT_NAME") != "pull_request" {
		return fmt.Errorf("github verify requires a pull_request event")
	}
	var event github.PullEvent
	if err := github.ReadEvent(os.Getenv("GITHUB_EVENT_PATH"), &event); err != nil {
		return err
	}
	loc, err := event.Locator(os.Getenv("GITHUB_REPOSITORY"))
	if err != nil {
		return err
	}
	gw, err := github.New(loc, github.Options{Token: os.Getenv("GITHUB_TOKEN")})
	if err != nil {
		return err
	}
	r.pr, err = gw.PRContext(ctx)
	if err != nil {
		return err
	}
	if event.Pull.Head.SHA != r.pr.Head.SHA {
		return fmt.Errorf("pull request head moved from %s to %s", event.Pull.Head.SHA, r.pr.Head.SHA)
	}
	if _, statErr := os.Stat(r.repo); os.IsNotExist(statErr) {
		r.baseFile = gw.BaseFile
		fmt.Fprintln(r.stderr, "fcx: no base checkout, skipping the revert check and base photos")
	} else if err := checkoutAt(ctx, r.repo, r.pr.Base.SHA); err != nil {
		return err
	}
	if err := checkoutAt(ctx, r.headRepo, r.pr.Head.SHA); err != nil {
		return err
	}
	r.key, err = forge.PRRunKey(*r.pr.Forge, r.pr.Head.SHA)
	if err != nil {
		return err
	}
	loaded, err := config.LoadManifest(ctx, r.repo, r.pr.Base.SHA, config.LoadOptions{BaseFile: r.baseFile, CI: true, Head: r.pr.Head.SHA, HeadRepo: r.headRepo})
	reason := config.RunReason(err)
	if err != nil && reason == "" {
		return err
	}
	var triggers *contract.Triggers
	if loaded != nil {
		triggers = loaded.Manifest.Triggers
	}
	active, err := event.Triggered(triggers, r.pr.Files)
	if err != nil || !active {
		return err
	}
	var req contract.Request
	if reason == "" {
		if loaded.ConfigChanged {
			fmt.Fprintln(r.stderr, "fcx: warning config_changed: using the merge base configuration")
		}
		// Fork pull_request runs never receive a model key. Writer dispatch is separate.
		if r.pr.Forge.FromFork == nil || *r.pr.Forge.FromFork {
			reason = "no_model_credentials"
		} else {
			settings, err := config.Resolve(nil, loaded.Manifest, nil)
			if err != nil {
				return err
			}
			if modelChoice(settings) == nil {
				reason = "no_model_credentials"
			} else {
				req, err = buildRequest(r.key, r.pr, loaded, settings, "")
				if err != nil {
					return err
				}
				req.Mode = "ci"
				if r.baseFile != nil {
					req.Workspace.BaseDir = ""
				}
				cleanup, err := federation.Prepare(ctx, http.DefaultClient, req.Model.Provider)
				if err != nil {
					return err
				}
				defer cleanup()
			}
		}
	}
	return r.runCI(ctx, req, reason, output)
}

func (r *run) runCI(ctx context.Context, req contract.Request, reason, output string) error {
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("locate workspace: %w", err)
	}
	r.dir = filepath.Join(wd, ".fc-verify")
	if err := prepareCIState(r.dir); err != nil {
		return fmt.Errorf("prepare private run directory: %w", err)
	}
	req.Workspace.Dir = r.dir
	res, err := r.execute(ctx, req, reason)
	if err != nil {
		return err
	}
	result := r.report(res, wd)
	if _, err := artifact.OpenRun(r.dir); err != nil {
		return err
	}
	if err := os.Mkdir(output, 0700); err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	for _, name := range []string{launch.ResultFile, reportHTML, reportMD} {
		raw, err := os.ReadFile(filepath.Join(r.dir, name)) //nolint:gosec // fixed names under the private run directory
		if err != nil {
			return fmt.Errorf("read report: %w", err)
		}
		if err := writeIn(output, name, raw); err != nil {
			return err
		}
	}
	if err := os.CopyFS(filepath.Join(output, evidenceDir), os.DirFS(filepath.Join(r.dir, evidenceDir))); err != nil {
		return fmt.Errorf("copy evidence: %w", err)
	}
	return result
}

// A cache can contain links. Reject them before the runner opens SQLite
// or writes evidence, even when the workspace itself is a link.
func prepareCIState(dir string) error {
	if err := os.Mkdir(dir, 0700); err == nil || !os.IsExist(err) {
		return err
	}
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("unsafe cached file %q", path)
		}
		return nil
	})
}
