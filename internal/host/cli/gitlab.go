package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/gitlab"
)

func newGitLabCmd(quiet *bool) *cobra.Command {
	parent := &cobra.Command{Use: "gitlab-ci", Short: "Run GitLab merge request jobs"}
	var input, output, repo string
	verify := &cobra.Command{Use: "verify", Short: "Verify a merge request with a read-only token", Long: "Read the manifest and Feature Map from the merge base. Run the head in the sandbox and write a job artifact without posting.", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		g, pr, err := gitLabContext(cmd.Context())
		if err != nil {
			return err
		}
		if err := checkoutAt(cmd.Context(), repo, pr.Head.SHA); err != nil {
			return err
		}
		key, err := forge.PRRunKey(*pr.Forge, pr.Head.SHA)
		if err != nil {
			return err
		}
		r := &run{pr: pr, marker: g, key: key, repo: repo, headRepo: repo, stdout: cmd.OutOrStdout(), stderr: cmd.ErrOrStderr(), progress: cmd.ErrOrStderr()}
		if *quiet {
			r.progress = io.Discard
		}
		loaded, err := config.LoadManifest(cmd.Context(), repo, pr.Base.SHA, config.LoadOptions{CI: true, Head: pr.Head.SHA})
		reason := config.RunReason(err)
		if err != nil && reason == "" {
			return err
		}
		return r.verifyCI(cmd.Context(), loaded, reason, output)
	}}
	verify.Flags().StringVar(&repo, "repo", ".", "Head checkout with merge base history")
	verify.Flags().StringVar(&output, "output", "fc-out", "New folder for the run artifact")
	post := &cobra.Command{Use: "post", Short: "Validate and post a GitLab merge request report", Long: "Validate the artifact against the current head and merge base manifest. Render a clean report and publish the note and commit status without a checkout.", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error { return gitLabPost(cmd.Context(), input) }}
	post.Flags().StringVar(&input, "input", "fc-out", "Verify job artifact")
	annotate(verify.Flags(), "repo", "path", "")
	annotate(verify.Flags(), "output", "path", "")
	annotate(post.Flags(), "input", "path", "")
	parent.AddCommand(verify, post)
	return parent
}

func gitLabContext(ctx context.Context) (*gitlab.Gateway, *forge.PRContext, error) {
	server := strings.TrimSuffix(os.Getenv("CI_SERVER_URL"), "/")
	project := os.Getenv("CI_PROJECT_PATH")
	iid := os.Getenv("CI_MERGE_REQUEST_IID")
	loc, err := forge.ParsePRURL(server + "/" + project + "/-/merge_requests/" + iid)
	if err != nil || loc.Repo != project || strconv.Itoa(loc.Number) != iid {
		return nil, nil, fmt.Errorf("invalid GitLab project or merge request")
	}
	g, err := gitlab.New(loc, os.Getenv("FC_GITLAB_SERVER"), os.Getenv("FC_GITLAB_TOKEN"))
	if err != nil {
		return nil, nil, err
	}
	pr, err := g.PRContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	if pr.Head.SHA != os.Getenv("CI_COMMIT_SHA") || pr.Forge.FromFork == nil || *pr.Forge.FromFork {
		return nil, nil, fmt.Errorf("expected a current same-project merge request head")
	}
	return g, pr, nil
}

func gitLabPost(ctx context.Context, input string) error {
	g, pr, err := gitLabContext(ctx)
	if err != nil {
		return err
	}
	id := os.Getenv("CI_JOB_ID")
	if n, err := strconv.ParseUint(id, 10, 64); err != nil || n == 0 {
		return fmt.Errorf("invalid GitLab post job ID")
	}
	checked, err := validatePost(ctx, g, pr, input)
	if err != nil {
		return fmt.Errorf("refuse GitLab artifact: %w", err)
	}
	if err := writeReportArtifact(input, pr, checked.report); err != nil {
		return err
	}
	var opts render.MarkdownOptions
	if checked.cfg == nil {
		opts, err = evidencestore.Publish(ctx, g, id, input, checked.items)
		if err != nil {
			return fmt.Errorf("publish GitLab evidence: %w", err)
		}
	} else if checked.cfg.Kind != "artifact" {
		return fmt.Errorf("unsupported GitLab evidence store %q", checked.cfg.Kind)
	}
	opts.ReportURL = "https://" + pr.Forge.Host + "/" + pr.Forge.Repo + "/-/jobs/" + id + "/artifacts/browse/fc-report/" //nolint:misspell // GitLab job URL
	return publishReport(ctx, g, pr.Head.SHA, checked.report, checked.conclusion, opts)
}
