package cli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/github"
	"github.com/MattJColes/feature-complete/internal/host/slash"
)

type correctionIntake struct {
	pr     *forge.PRContext
	inputs github.CorrectionInputs
	digest string
}

func correctionInputs(ctx context.Context, g *github.Gateway) (*correctionIntake, error) {
	pr, err := g.PRContext(ctx)
	if err != nil {
		return nil, err
	}
	key, err := forge.PRRunKey(*pr.Forge, pr.Head.SHA)
	if err != nil {
		return nil, err
	}
	raw, err := g.Manifest(ctx, pr.Base.SHA)
	if err != nil {
		return nil, err
	}
	m, err := config.ParseManifest(raw)
	if err != nil {
		return nil, err
	}
	fm, err := g.BaseFile(ctx, pr.Base.SHA, m.FeatureMapPath())
	if err != nil {
		return nil, err
	}
	loaded := &config.Loaded{Manifest: m, Source: config.SourceBase}
	for _, f := range pr.Files {
		for _, p := range []string{config.ManifestFile, m.FeatureMapPath()} {
			if f.Path == p || f.PreviousPath == p {
				loaded.ConfigChanged = true
			}
		}
	}
	settings, err := config.Resolve(nil, m, nil)
	if err != nil {
		return nil, err
	}
	req, err := buildRequest(key, pr, loaded, settings, "")
	if err != nil {
		return nil, err
	}
	req.Mode = "ci"
	if fm != nil {
		req.FeatureMapPath = mapFile
	}
	r := run{pr: pr, marker: g}
	if req.Risk, err = r.readRisk(ctx, m); err != nil {
		return nil, err
	}
	inputs := github.CorrectionInputs{Request: req, Diff: pr.Diff, FeatureMap: fm, HostVersion: buildinfo.Version(), RunnerVersion: buildinfo.Version()}
	digest, err := g.CorrectionInputDigest(inputs, pr.BaseTip)
	if err != nil {
		return nil, err
	}
	return &correctionIntake{pr: pr, inputs: inputs, digest: digest}, nil
}

func newCorrectionCmd() *cobra.Command {
	return &cobra.Command{Use: "correction", Hidden: true, Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		kind := os.Getenv("GITHUB_EVENT_NAME")
		if kind != "issue_comment" && kind != "workflow_dispatch" {
			return fmt.Errorf("unexpected correction event")
		}
		if args[0] == "reconcile" {
			return fmt.Errorf("internal recovery requires an accepted check")
		}
		return runCorrectionJob(cmd.Context(), args[0], cmd.OutOrStdout())
	}}
}

type correctionEvent struct {
	github.CommentEvent
	Inputs struct {
		PR   string
		Head string `json:"head_sha"`
	}
	id int64
}

func readCorrectionEvent() (*correctionEvent, error) {
	var e correctionEvent
	if err := github.ReadEvent(os.Getenv("GITHUB_EVENT_PATH"), &e); err != nil {
		return nil, err
	}
	id, err := strconv.ParseInt(os.Getenv("GITHUB_RUN_ID"), 10, 64)
	if err != nil || id <= 0 || os.Getenv("GITHUB_RUN_ATTEMPT") != "1" || e.Repository.ID <= 0 || e.Repository.Branch == "" || e.Repository.FullName != os.Getenv("GITHUB_REPOSITORY") || e.Sender.ID <= 0 || e.Sender.Login == "" {
		return nil, fmt.Errorf("invalid correction workflow context")
	}
	e.id = id
	switch os.Getenv("GITHUB_EVENT_NAME") {
	case "workflow_dispatch":
		n, err := strconv.Atoi(e.Inputs.PR)
		if err != nil || n <= 0 || strconv.Itoa(n) != e.Inputs.PR || e.Inputs.Head == "" || e.Comment.ID != 0 {
			return nil, fmt.Errorf("expected a pull request and approved head")
		}
		e.Issue.Number = n
	case "issue_comment":
		if e.Action != "created" || e.Issue.Pull == nil || e.Issue.Number <= 0 || e.Comment.ID <= 0 || e.Comment.User.Type != "User" || e.Sender.ID != e.Comment.User.ID || !strings.EqualFold(e.Sender.Login, e.Comment.User.Login) || !slash.ValidCriteria(e.Comment.Body) {
			return nil, fmt.Errorf("expected a new numbered criteria comment on a pull request")
		}
	default:
		return nil, fmt.Errorf("invalid correction event")
	}
	return &e, nil
}

func stageCorrection(dir, dest string, items []contract.EvidenceItem) error {
	src, err := os.OpenRoot(filepath.Join(dir, evidenceDir))
	if err != nil {
		return fmt.Errorf("open prior evidence: %w", err)
	}
	defer src.Close()
	path := filepath.Join(dest, evidenceDir)
	if err := os.Mkdir(path, 0700); err != nil {
		return fmt.Errorf("create isolated evidence: %w", err)
	}
	dst, err := os.OpenRoot(path)
	if err != nil {
		return fmt.Errorf("open isolated evidence: %w", err)
	}
	defer dst.Close()
	for _, it := range items {
		raw, err := src.ReadFile(it.Path)
		if err != nil {
			return fmt.Errorf("read retained evidence: %w", err)
		}
		if int64(len(raw)) != it.Size || fmt.Sprintf("%x", sha256.Sum256(raw)) != it.SHA256 {
			return fmt.Errorf("retained evidence changed")
		}
		if err := dst.MkdirAll(filepath.Dir(it.Path), 0700); err != nil {
			return fmt.Errorf("create retained path: %w", err)
		}
		if err := dst.WriteFile(it.Path, raw, 0600); err != nil {
			return fmt.Errorf("write retained evidence: %w", err)
		}
	}
	return nil
}

func runCorrectionJob(ctx context.Context, phase string, out io.Writer) error {
	e, err := readCorrectionEvent()
	if err != nil {
		return err
	}
	loc := forge.PRLocator{Kind: "github", Host: "github.com", Repo: e.Repository.FullName, Number: e.Issue.Number}
	if id := os.Getenv("FC_POST_IDENTITY"); id != "" && id != "github-token" {
		return fmt.Errorf("corrections support only the github-token post identity, not %q: the GitHub App broker does not accept correction runs yet", id)
	}
	g, err := github.New(loc, github.Options{Token: os.Getenv("GITHUB_TOKEN"), Login: "github-actions[bot]"})
	if err != nil {
		return err
	}
	if !g.HasRepoWrite(ctx, e.Sender.Login) {
		return fmt.Errorf("corrections require a verified writer")
	}
	now := time.Now().UTC()
	source, expires, err := g.CorrectionSource(ctx, e.Repository.ID, e.id, e.Comment.ID, e.Repository.Branch, os.Getenv("GITHUB_SHA"), now)
	if err != nil {
		return err
	}
	if phase == "source" {
		_, err = fmt.Fprintf(out, "artifact=%d\nrun=%d\npr=%d\n", source.ArtifactID, source.PostRun, e.Issue.Number)
		return err
	}
	if strconv.FormatInt(source.ArtifactID, 10) != os.Getenv("FC_PARENT_ID") {
		return fmt.Errorf("parent artifact changed")
	}
	intake, err := correctionInputs(ctx, g)
	if err != nil {
		return err
	}
	if e.Comment.ID == 0 && intake.pr.Head.SHA != e.Inputs.Head {
		return fmt.Errorf("approved head moved")
	}
	if err := g.CheckCorrectionTarget(ctx, intake.inputs.Request, intake.pr.BaseTip); err != nil {
		return err
	}
	return intake.handle(ctx, phase, out, g, e, source, expires)
}
