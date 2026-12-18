package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/cloud"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/github"
)

func newGithubPostCmd() *cobra.Command {
	var input, head string
	var id int64
	cmd := &cobra.Command{Use: "post", Short: "Validate and post a completed GitHub verification", Long: "Read the workflow_run event and use the base manifest to check the evidence. Render a fresh report and update the pull request without checking out code.", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		return githubPost(cmd.Context(), input, id, head)
	}}
	f := cmd.Flags()
	f.StringVar(&input, "input", "fc-in", "downloaded verification artifact")
	f.Int64Var(&id, "run-id", 0, "verify workflow run ID from the event")
	f.StringVar(&head, "head-sha", "", "head commit from the event")
	annotate(f, "input", "path", "")
	annotate(f, "run-id", "number", "")
	annotate(f, "head-sha", "sha", "")
	return cmd
}

func githubPost(ctx context.Context, input string, id int64, head string) error {
	if os.Getenv("GITHUB_EVENT_NAME") != "workflow_run" {
		return fmt.Errorf("github post requires a workflow_run event")
	}
	var event github.WorkflowEvent
	if err := github.ReadEvent(os.Getenv("GITHUB_EVENT_PATH"), &event); err != nil {
		return err
	}
	repo := os.Getenv("GITHUB_REPOSITORY")
	if err := event.Validate(repo, id, head); err != nil {
		return err
	}
	head = event.Run.Head
	identity, err := github.PostIdentity(ctx, repo)
	if err != nil {
		return err
	}
	gw, err := event.Target(ctx, identity)
	if err != nil {
		return err
	}
	pr, err := gw.PRContext(ctx)
	if err != nil {
		return err
	}
	if pr.Head.SHA != head {
		return fmt.Errorf("pull request has moved since the verify run")
	}
	if event.Run.Event == "pull_request" && github.WorkflowEdited(event.Run.Path, pr.Files) {
		return refuse(ctx, gw, head, "The verify workflow or a local action changed. This result is untrusted. A writer can run `/fc verify` from the base branch.")
	}
	_, err = os.Lstat(input)
	if errors.Is(err, os.ErrNotExist) && (event.Run.Conclusion == "skipped" || event.Run.Conclusion == "success") {
		return nil
	}
	postID, err := strconv.ParseInt(os.Getenv("GITHUB_RUN_ID"), 10, 64)
	if err != nil || postID <= 0 {
		return fmt.Errorf("invalid post workflow run ID")
	}
	link := fmt.Sprintf("https://github.com/%s/actions/runs/%d#artifacts", repo, postID)
	checked, err := validatePost(ctx, gw, pr, input)
	if err != nil {
		return refuse(ctx, gw, head, artifact.ValidationNotice(err))
	}
	report := checked.report
	if err := writeReportArtifact(input, pr, report); err != nil {
		return err
	}
	private := event.Repository.Private == nil || *event.Repository.Private
	opts, err := checked.delivery(ctx, repo, strconv.FormatInt(id, 10), input, private)
	if err != nil {
		return refuse(ctx, gw, head, artifact.ValidationNotice(err))
	}
	opts.ReportURL = link
	if err := publishReport(ctx, gw, head, report, checked.conclusion, opts); err != nil {
		return err
	}
	if lines := report.Inline(); len(lines) > 0 {
		return gw.PostInlineFindings(ctx, head, lines)
	}
	return nil
}

type checkedPost struct {
	report     *artifact.Trusted
	conclusion string
	cfg        *contract.StoreConfig
	items      []contract.EvidenceItem
}

func (p *checkedPost) delivery(ctx context.Context, repo, run, input string, private bool) (render.MarkdownOptions, error) {
	kind, warning, err := evidencestore.Policy(p.cfg, private)
	opts := render.MarkdownOptions{StoreWarning: warning}
	if err != nil || kind == "artifact" {
		return opts, err
	}
	var store evidencestore.EvidenceStore
	switch kind {
	case "s3", "r2", "gcs", "azure_blob":
		var cleanup func()
		store, cleanup, err = cloud.Open(ctx, *p.cfg)
		if err != nil {
			return opts, err
		}
		defer cleanup()
	case "branch":
		days := 30
		if p.cfg.TTLDays != nil {
			days = *p.cfg.TTLDays
		}
		store = evidencestore.Branch{Remote: "https://github.com/" + repo + ".git", Repo: repo, Token: os.Getenv("GITHUB_TOKEN"), Private: private, TTLDays: days}
	default:
		return opts, fmt.Errorf("unsupported store %s", kind)
	}
	return evidencestore.Publish(ctx, store, run, input, p.items)
}

func validatePost(ctx context.Context, gw *github.Gateway, pr *forge.PRContext, input string) (*checkedPost, error) {
	key, err := forge.PRRunKey(*pr.Forge, pr.Head.SHA)
	if err != nil {
		return nil, err
	}
	data, err := gw.Manifest(ctx, pr.Base.SHA)
	if err != nil {
		return nil, err
	}
	m, err := config.ParseManifest(data)
	if err != nil {
		return nil, err
	}
	b, err := artifact.Open(input)
	if err != nil {
		return nil, err
	}
	for _, item := range b.Index.Items {
		if !safeExtension(item.Path, item.MediaType) {
			return nil, fmt.Errorf("evidence filename does not match its media type")
		}
	}
	trusted, err := checkedReport(b, key, m)
	if err != nil {
		return nil, err
	}
	post := &checkedPost{report: trusted, conclusion: b.Result.Gate.CheckConclusion, items: b.Index.Items}
	if m.Evidence != nil {
		post.cfg = m.Evidence.Store
	}
	return post, nil
}

func refuse(ctx context.Context, gw postingGateway, head, notice string) error {
	summaryErr := gw.PostSummary(ctx, forge.Summary{HeadSHA: head, Body: notice})
	checkErr := gw.SetCheckRun(ctx, forge.CheckRun{HeadSHA: head, Conclusion: "action_required", Title: "Verification needs attention", Summary: notice})
	return errors.Join(errors.New(notice), summaryErr, checkErr)
}

// The upload step receives freshly rendered documents and validated evidence
// only. Never copy a report or an executable from the verify workspace.
func writeReportArtifact(input string, pr *forge.PRContext, report *artifact.Trusted) error {
	raw, err := report.HTML(render.HTMLOptions{Title: pr.Title, HeadSHA: pr.Head.SHA, Repo: pr.Forge.Repo, Number: pr.Forge.Number})
	if err != nil {
		return err
	}
	const out = "fc-report"
	if err := os.Mkdir(out, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("create report folder: %w", err)
	}
	info, err := os.Lstat(out)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("expected a private report directory")
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return fmt.Errorf("inspect report folder: %w", err)
	}
	for _, entry := range entries {
		switch entry.Name() {
		case reportMD, reportHTML:
			if !entry.Type().IsRegular() {
				return fmt.Errorf("invalid report file")
			}
		case evidenceDir:
			if !entry.IsDir() {
				return fmt.Errorf("invalid evidence folder")
			}
		default:
			return fmt.Errorf("unexpected files in report folder")
		}
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		return fmt.Errorf("open report folder: %w", err)
	}
	defer root.Close()
	if err := root.WriteFile(reportHTML, raw, 0600); err != nil {
		return fmt.Errorf("write checked HTML: %w", err)
	}
	if err := root.WriteFile(reportMD, []byte(report.Markdown(render.MarkdownOptions{})), 0600); err != nil {
		return fmt.Errorf("write checked Markdown: %w", err)
	}
	if err := root.RemoveAll(evidenceDir); err != nil {
		return fmt.Errorf("clear old report evidence: %w", err)
	}
	if err := os.CopyFS(filepath.Join(out, evidenceDir), os.DirFS(filepath.Join(input, evidenceDir))); err != nil {
		return fmt.Errorf("copy checked evidence: %w", err)
	}
	return nil
}

// Reviewers open files by extension after unpacking the checked report.
func safeExtension(name, media string) bool {
	switch filepath.Ext(name) {
	case ".log", ".txt":
		return media == "text/plain"
	case ".gif":
		return media == "image/gif"
	case ".png":
		return media == "image/png"
	case ".webp":
		return media == "image/webp"
	case ".mp4":
		return media == "video/mp4"
	case ".json", ".har":
		return media == "application/json"
	case ".jsonl", ".ndjson":
		return media == "application/x-ndjson"
	case ".csv":
		return media == "text/csv"
	case ".xml":
		return media == "application/xml"
	case ".zip":
		return media == "application/zip"
	}
	return false
}
