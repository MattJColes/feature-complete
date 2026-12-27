package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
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
	parent.AddCommand(cmd, newGithubPostCmd(), newGithubCommentCmd(), newCorrectionCmd())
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
	kind := os.Getenv("GITHUB_EVENT_NAME")
	r.dispatched = kind == "workflow_dispatch"
	event, err := github.VerifyEvent(os.Getenv("GITHUB_EVENT_PATH"), kind)
	if err != nil {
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
	r.marker = gw
	if r.dispatched {
		r.key, err = forge.PRRunKey(*r.pr.Forge, event.Pull.Head.SHA)
		if err != nil {
			return err
		}
		if event.Pull.Head.SHA != r.pr.Head.SHA || checkoutAt(ctx, r.headRepo, event.Pull.Head.SHA) != nil {
			r.refusal = "dispatched head moved or is unavailable"
			fmt.Fprintln(r.stderr, "fcx:", r.refusal)
			return r.runCI(ctx, contract.Request{}, "sandbox_unavailable", output)
		}
		if r.pr.Forge.FromFork == nil || *r.pr.Forge.FromFork {
			if !hasRunsc(ctx) {
				r.refusal = "fork verification requires gVisor (runsc)"
				fmt.Fprintln(r.stderr, "fcx:", r.refusal)
				return r.runCI(ctx, contract.Request{}, "sandbox_unavailable", output)
			}
		}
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
	if err != nil || (!active && !r.dispatched) {
		return err
	}
	return r.verifyCI(ctx, loaded, reason, output)
}

func (r *run) verifyCI(ctx context.Context, loaded *config.Loaded, reason, output string) error {
	var req contract.Request
	if reason == "" {
		if loaded.ConfigChanged {
			fmt.Fprintln(r.stderr, "fcx: warning config_changed: using the merge base configuration")
		}
		// Fork pull_request runs never receive a model key. Writer dispatch is separate.
		if !r.dispatched && (r.pr.Forge.FromFork == nil || *r.pr.Forge.FromFork) {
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
				if req.Risk, err = r.readRisk(ctx, loaded.Manifest); err != nil {
					return err
				}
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
	if reason != "" {
		// A refusal has an empty evidence index. Preserve any prior save for a retry.
		r.dir, err = os.MkdirTemp(wd, ".fc-refused-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(r.dir)
	} else if err := prepareCIState(r.dir); err != nil {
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

// Retries can start at another time, on another machine.
func ciInputDigest(req contract.Request, diff string, featureMap []byte) (string, error) {
	req.Workspace.Dir = ""
	req.CreatedAt = time.Time{}
	raw, err := json.Marshal(struct {
		Request          contract.Request
		Diff, FeatureMap [sha256.Size]byte
		Host, Event, Run string
	}{
		Request: req, Diff: sha256.Sum256([]byte(diff)), FeatureMap: sha256.Sum256(featureMap),
		Host: buildinfo.Version(), Event: os.Getenv("GITHUB_EVENT_NAME"), Run: os.Getenv("GITHUB_RUN_ID"),
	})
	if err != nil {
		return "", fmt.Errorf("encode CI recovery inputs: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

// GitHub restores state and evidence without the previous request. Check the
// inputs before launching fc-runner: DBOS can resume work as soon as it opens.
// The digest detects stale inputs. It grants no authority to publish or edit.
func bindCIState(req contract.Request, diff string, featureMap []byte) error {
	want, err := ciInputDigest(req, diff, featureMap)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(req.Workspace.Dir)
	if err != nil {
		return fmt.Errorf("open CI workspace: %w", err)
	}
	defer root.Close()
	const marker = "fcx-inputs-v1.sha256"
	state := req.Workspace.StateDir
	if err := root.MkdirAll(state, 0700); err != nil {
		return fmt.Errorf("create CI state directory: %w", err)
	}
	files, err := fs.ReadDir(root.FS(), filepath.ToSlash(state))
	if err != nil {
		return fmt.Errorf("inspect cached state: %w", err)
	}
	evidence, err := fs.ReadDir(root.FS(), filepath.ToSlash(req.Workspace.EvidenceDir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect cached evidence: %w", err)
	}
	path := filepath.Join(state, marker)
	f, err := root.Open(path)
	if err == nil {
		defer f.Close()
		saved, err := io.ReadAll(io.LimitReader(f, int64(len(want)+1)))
		if err != nil {
			return fmt.Errorf("read cached input digest: %w", err)
		}
		if string(saved) != want {
			return errors.New("cached verification inputs changed or are invalid. Start a new workflow run")
		}
		if len(evidence) > 0 || len(files) > 1 {
			db, err := root.Lstat(filepath.Join(state, contract.StateDatabase))
			if err != nil {
				return fmt.Errorf("inspect cached recovery database: %w. Start a new workflow run", err)
			}
			if !db.Mode().IsRegular() || db.Size() == 0 {
				return errors.New("cached recovery database is empty or invalid. Start a new workflow run")
			}
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("open cached input digest: %w", err)
	}
	if len(files) != 0 || len(evidence) != 0 {
		return errors.New("cached verification has no input digest. Start a new workflow run")
	}
	f, err = root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("create cached input digest: %w", err)
	}
	_, err = f.WriteString(want)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("save cached input digest: %w", err)
	}
	return nil
}

func newGithubCommentCmd() *cobra.Command {
	return &cobra.Command{Use: "comment", Short: "Handle /fc verify or check the format of /fc criteria", Long: "Read a new issue_comment event on a pull request. Check write access. Only /fc verify starts a run on the default branch. The /fc criteria command checks syntax only.", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if os.Getenv("GITHUB_EVENT_NAME") != "issue_comment" {
			return fmt.Errorf("github comment requires an issue_comment event")
		}
		var event github.CommentEvent
		if err := github.ReadEvent(os.Getenv("GITHUB_EVENT_PATH"), &event); err != nil {
			return err
		}
		return event.Handle(cmd.Context(), os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_TOKEN"))
	}}
}

// Fail before starting the model. The sandbox also enforces runsc at boot.
func hasRunsc(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "docker", "info", "--format", "{{json .Runtimes}}").Output()
	var runtimes map[string]json.RawMessage
	return err == nil && json.Unmarshal(raw, &runtimes) == nil && runtimes["runsc"] != nil
}
