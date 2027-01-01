package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/launch"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

// formats are the --format values, in the order the help lists them.
func formats() []string { return []string{"human", "json", "markdown", "agent"} }

type verifyOptions struct {
	base, pr, output, format, sarif, model, leads string
	working, post, useHead, colour                bool
}

func newVerifyCmd(configPath *string, quiet, noColour *bool) *cobra.Command {
	var o verifyOptions
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Verify a local change or GitHub pull request, end to end",
		Long: "Verify builds a run request for the change, starts fc-runner, streams progress to stderr and " +
			"writes run-result.json, report.md, report.html and evidence/ under the output folder. It exits " +
			"with the gate's code: 0 verified or not_applicable, 1 failed, 1 or 0 partially_verified as " +
			"gate.partial says, 2 not_runnable, 3 when fcx itself failed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			progressOut := cmd.ErrOrStderr()
			if *quiet {
				progressOut = io.Discard
			}
			o.colour = colour(*noColour, os.Getenv("NO_COLOR"), cmd.OutOrStdout())
			return verify(cmd.Context(), o, *configPath, cmd.OutOrStdout(), cmd.ErrOrStderr(), progressOut)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.base, "base", "", "base to compare against (default origin/HEAD, then origin/main, origin/master, main, master)")
	f.BoolVar(&o.working, "working", false, "include uncommitted edits and untracked files; the worktree digest joins the run key")
	f.StringVar(&o.pr, "pr", "", "verify a remote pull request instead of the worktree")
	f.BoolVar(&o.post, "post", false, "with --pr, post the result to the pull request")
	f.StringVar(&o.output, "output", "", "folder for the result, the reports and the evidence (default .fc/runs/<run id>/)")
	f.StringVar(&o.format, "format", "human", "what to print on stdout: "+strings.Join(formats(), ", ")+"; report.html is always written")
	f.StringVar(&o.sarif, "sarif", "", "also write findings as SARIF 2.1.0 to this path")
	f.StringVar(&o.model, "model", "", "override model.model for this run")
	f.StringVar(&o.leads, "leads", "", "lgtmaybe findings to turn into assumed criteria")
	f.BoolVar(&o.useHead, "use-head-manifest", false, "local only: read the manifest and Feature Map from your head, not the base")
	annotate(f, "base", "ref", "")
	annotate(f, "pr", "url or number", "")
	annotate(f, "output", "path", "")
	annotate(f, "sarif", "path", "")
	annotate(f, "leads", "path", "")

	return cmd
}

// check refuses flags that cannot run, before any work: exit 3.
func (o verifyOptions) check(ci bool) error {
	if err := (outputOptions{format: o.format}).check(); err != nil {
		return err
	}
	switch {
	case o.pr != "" && (o.base != "" || o.working || o.useHead):
		return errors.New("--pr cannot be combined with --base, --working or --use-head-manifest")
	case o.post && o.pr == "":
		return errors.New("--post needs --pr")
	case o.useHead && ci:
		return config.ErrHeadManifestInCI
	}
	return nil
}

// inCI is true when the CI variable says so, as every CI system sets it.
func inCI() bool {
	v := strings.ToLower(os.Getenv("CI"))
	return v != "" && v != "false" && v != "0"
}

// run is one verify: where it reads, where it writes and how it reports.
type run struct {
	refusal        string
	dispatched     bool
	baseFile       func(context.Context, string, string) ([]byte, error)
	headRepo       string
	o              verifyOptions
	repo           string
	poster         postingGateway
	postedCriteria bool
	postErr        error
	pr             *forge.PRContext
	// marker is the forge the risk level is read from, or nil for a local
	// run, which sends unknown.
	marker   any
	key, dir string
	stdout   io.Writer
	stderr   io.Writer // errors and warnings, always shown
	progress io.Writer // progress lines, dropped by --quiet
}

func verify(ctx context.Context, o verifyOptions, configPath string, stdout, stderr, progressOut io.Writer) error {
	ci := inCI()
	if err := o.check(ci); err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find the working directory: %w", err)
	}
	leads, err := readLeads(o.leads)
	if err != nil {
		return err
	}
	r := &run{o: o, stdout: stdout, stderr: stderr, progress: progressOut}
	if o.pr != "" {
		if err := r.remote(ctx); err != nil {
			return err
		}
	} else {
		gw, err := local.New(ctx, local.Options{Dir: wd, Base: o.base, Working: o.working})
		if err != nil {
			return err
		}
		r.repo = gw.Root()
		r.pr, err = gw.PRContext(ctx)
		if err != nil {
			return err
		}
		r.key, err = gw.RunKey(ctx)
		if err != nil {
			return err
		}
	}
	for line := range strings.Lines(local.Describe(r.pr, r.key)) {
		fmt.Fprintln(progressOut, terminal(strings.TrimSuffix(line, "\n")))
	}

	root := r.repo
	if o.pr != "" {
		root = wd
	}
	if o.output != "" {
		if r.dir, err = filepath.Abs(o.output); err != nil {
			return fmt.Errorf("--output: %w", err)
		}
	} else {
		if err := ignoreRuns(root); err != nil {
			return err
		}
		r.dir = filepath.Join(root, ".fc", "runs", runID(r.key))
	}
	if err := os.MkdirAll(r.dir, 0o750); err != nil {
		return fmt.Errorf("make the run folder: %w", err)
	}

	if o.pr != "" {
		dir, err := os.MkdirTemp(r.dir, ".source-")
		if err != nil {
			return fmt.Errorf("create temporary source: %w", err)
		}
		defer os.RemoveAll(dir)
		r.repo = dir
		if err := r.fetch(ctx); err != nil {
			return err
		}
	}
	req, reason, err := r.request(ctx, configPath, ci)
	req.Leads = leads
	if err != nil {
		return err
	}
	if err := r.checkLast(wd, req, reason); err != nil {
		return err
	}
	res, err := r.finished()
	if err != nil {
		return err
	}
	// The remote runner can finish after SSH drops. Only reclaim checkouts
	// retained for this run, never arbitrary files beside a cached result.
	if err := os.Remove(r.disconnectMarker()); err == nil {
		removeCheckouts(r.dir, r.stderr)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear the remote disconnect marker: %w", err)
	}
	switch {
	case res == nil:
	case res.Verdict == contract.VerdictNotRunnable:
		// What stopped it, such as a missing key or Docker being down, is
		// usually fixed without a new commit, so it is run again.
		fmt.Fprintf(progressOut, "fcx: the last run in %s was not_runnable (%s); running it again\n",
			relative(wd, r.dir), terminal(res.Reason))
		if err := r.discard(); err != nil {
			return err
		}
		res = nil
	default:
		fmt.Fprintf(progressOut, "fcx: reusing the finished run in %s; delete that folder to run again\n", relative(wd, r.dir))
	}
	if res == nil {
		if res, err = r.execute(ctx, req, reason); err != nil {
			return err
		}
	}
	if r.poster != nil {
		if err := r.publish(ctx, req); err != nil {
			return err
		}
	}
	return r.report(res, wd)
}

// finished returns the result already in the run folder for this run key,
// if there is one: a finished run is not run twice, unless it was
// not_runnable.
func (r *run) finished() (*contract.Result, error) {
	raw, err := os.ReadFile(filepath.Join(r.dir, launch.ResultFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", launch.ResultFile, err)
	}
	res, err := validResult(raw)
	if err != nil || res.RunKey != r.key {
		// Not this run's, or not valid: run again over it.
		return nil, nil //nolint:nilerr // a stale or broken result is replaced, not reported
	}
	return res, nil
}

const preserveRun = "preserve the saved run and use --output with a new folder"

// checkLast starts the run again when the run folder holds this run key's
// request for another base, model, manifest or budget. The run key names
// the head, not the base, the flags or the settings. The same head against another base is another
// diff, read with another manifest and Feature Map; with another model, or
// with the head's manifest instead of the base's, or with another budget,
// it is another run:
// neither its result nor its resume state fits. req is the request this run
// would send, or empty with the reason fcx ends it not_runnable itself. A
// missing request cannot establish which inputs produced a saved run.
func (r *run) checkLast(wd string, req contract.Request, reason string) error {
	raw, err := os.ReadFile(filepath.Join(r.dir, requestFile))
	if errors.Is(err, os.ErrNotExist) {
		return r.checkRequestless()
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", requestFile, err)
	}
	var last contract.Request
	if err := json.Unmarshal(raw, &last); err != nil {
		return fmt.Errorf("invalid %s, %s: %w", requestFile, preserveRun, err)
	}
	if last.RunKey == "" {
		return fmt.Errorf("%s has no run key, %s", requestFile, preserveRun)
	}
	// An explicit --output may point at a different key. Preserve older evidence there too.
	if err := contract.CheckVersion(last.ContractVersion); err != nil {
		return fmt.Errorf("%s: %w", preserveRun, err)
	}
	if last.RunKey != r.key {
		saved, err := artifact.OpenRun(r.dir)
		if err != nil {
			return fmt.Errorf("%s: %w", preserveRun, err)
		}
		if saved.Result.RunKey != last.RunKey {
			return fmt.Errorf("saved request and result have different run keys, %s", preserveRun)
		}
		return nil
	}
	now := contract.Request{Base: r.pr.Base, ManifestSource: config.SourceBase}
	if r.o.useHead {
		now.ManifestSource = config.SourceHead
	}
	if reason == "" {
		now.Model, now.Budget, now.Risk = req.Model, req.Budget, req.Risk
	}
	var differs []string
	if last.Change.Title != req.Change.Title || last.Change.Body != req.Change.Body {
		differs = append(differs, "a different title or description")
	}
	if !reflect.DeepEqual(last.Leads, req.Leads) {
		differs = append(differs, "different leads")
	}
	if last.Base.SHA != now.Base.SHA {
		differs = append(differs, fmt.Sprintf("base %s, not %s", terminal(short(last.Base.SHA)), short(now.Base.SHA)))
	}
	if last.ManifestSource != now.ManifestSource {
		differs = append(differs, fmt.Sprintf("the %s's manifest, not the %s's", terminal(last.ManifestSource), now.ManifestSource))
	}
	if !sameModel(last.Model, now.Model) {
		differs = append(differs, fmt.Sprintf("model %s, not %s", terminal(describeModel(last.Model)), terminal(describeModel(now.Model))))
	}
	if !sameBudget(last.Budget, now.Budget) {
		differs = append(differs, fmt.Sprintf("budget %s, not %s", describeBudget(last.Budget), describeBudget(now.Budget)))
	}
	if riskLevel(last.Risk) != riskLevel(now.Risk) {
		differs = append(differs, fmt.Sprintf("risk %s, not %s", terminal(string(riskLevel(last.Risk))), riskLevel(now.Risk)))
	}
	if len(differs) == 0 {
		return nil
	}
	fmt.Fprintf(r.progress, "fcx: the last run in %s used %s; running it again\n",
		relative(wd, r.dir), strings.Join(differs, " and "))
	return r.discard()
}

// A host refusal writes a result and an empty evidence index without ever
// launching a runner. Only that case can retry without a saved request.
func (r *run) checkRequestless() error {
	for _, name := range []string{stateDir(), launch.ResultFile, evidenceDir} {
		_, err := os.Lstat(filepath.Join(r.dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", name, err)
		}
		if name == stateDir() {
			return fmt.Errorf("cannot verify saved state without %s, %s", requestFile, preserveRun)
		}
		saved, err := artifact.OpenRun(r.dir)
		if err != nil {
			return fmt.Errorf("%s: %w", preserveRun, err)
		}
		if saved.Result.RunKey != r.key || saved.Result.Verdict != contract.VerdictNotRunnable || len(saved.Index.Items) != 0 {
			return fmt.Errorf("missing %s for the saved result, %s", requestFile, preserveRun)
		}
		return nil
	}
	return nil
}

// riskLevel is the level a request carries; one from before contract 4.3
// carries none, which is unknown.
func riskLevel(r *contract.Risk) contract.RiskLevel {
	if r == nil {
		return contract.RiskUnknown
	}
	return r.Level
}

// sameModel is true when a and b name the same model choice.
func sameModel(a, b *contract.ModelChoice) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// sameBudget is true when a and b set the same limits.
func sameBudget(a, b *contract.Budget) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// describeBudget names a budget's limits.
func describeBudget(b *contract.Budget) string {
	if b == nil {
		return "none"
	}
	return fmt.Sprintf("max_minutes %d, max_usd %s, max_turns %d",
		b.MaxMinutes, strconv.FormatFloat(b.MaxUSD, 'f', -1, 64), b.MaxTurns)
}

// describeModel names a model choice as provider/model, with the triage
// model and API base when they are set.
func describeModel(m *contract.ModelChoice) string {
	if m == nil {
		return "none"
	}
	s := m.Provider + "/" + m.Model
	if m.TriageModel != "" {
		s += " (triage " + m.TriageModel + ")"
	}
	if m.APIBase != "" {
		s += " at " + m.APIBase
	}
	return s
}

// discard removes a finished run's result, evidence and durable state from
// the run folder, so the next run starts from scratch. The state must go:
// fc-runner returns the recorded result of a workflow that finished.
func (r *run) discard() error {
	for _, name := range []string{launch.ResultFile, evidenceDir, stateDir()} {
		if err := os.RemoveAll(filepath.Join(r.dir, name)); err != nil {
			return fmt.Errorf("clear the last run: %w", err)
		}
	}
	return nil
}

func validResult(raw []byte) (*contract.Result, error) {
	v, err := contract.NewValidator()
	if err != nil {
		return nil, err
	}
	if err := v.Validate(contract.KindResult, raw); err != nil {
		return nil, fmt.Errorf("%s is invalid: %w", launch.ResultFile, err)
	}
	var res contract.Result
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("decode %s: %w", launch.ResultFile, err)
	}
	return &res, nil
}

// execute prepares the workspace for req, starts fc-runner and returns its
// result. A change that cannot run, for reason, gives a not_runnable result
// fcx writes itself.
func (r *run) execute(ctx context.Context, req contract.Request, reason string) (*contract.Result, error) {
	if reason != "" {
		return r.notRunnable(reason)
	}
	removeCheckouts(r.dir, r.stderr)
	err := prepareWorkspace(ctx, &req, workspaceSource{
		BaseFile: r.baseFile, Repo: r.repo, HeadRepo: r.headRepo, Diff: r.pr.Diff, Working: r.o.working, MapFromHead: r.o.useHead,
	})
	if err != nil {
		return nil, err
	}
	if req.Correction != nil {
		if err := stageCorrection("fc-parent/bundle", r.dir, req.Correction.Items); err != nil {
			return nil, err
		}
	}
	out, err := r.launchRunner(ctx, req, r.events(ctx), r.stderr)
	if errors.Is(err, launch.ErrInterrupted) {
		// No result is written, so the next run resumes this one.
		return nil, fmt.Errorf("%w; run fcx verify again to resume it", err)
	}
	if errors.Is(err, launch.ErrCrashed) {
		// Nor for a crash: what finished is saved, and the runner's
		// recovery limit ends a run that keeps crashing.
		return nil, fmt.Errorf("%w; its progress is saved, so run fcx verify again to resume it. Its log is in %s",
			err, filepath.Join(r.dir, runnerLog))
	}
	if err != nil {
		return nil, err
	}
	if out.Synthesised {
		fmt.Fprintf(r.stderr, "fcx: fc-runner failed without a result: %s\nfcx: its log is in %s\n", terminal(out.Detail), filepath.Join(r.dir, runnerLog))
	}
	return out.Result, nil
}

// request loads the manifest the base branch holds and the settings, and
// builds the run request. A change that cannot run gives the reason a
// not_runnable result would name, after saying why on stderr.
func (r *run) request(ctx context.Context, configPath string, ci bool) (contract.Request, string, error) {
	root := r.repo
	// The head is the head commit, as the head checkout is, or the working
	// tree with --working.
	head := r.pr.Head.SHA
	if r.o.working {
		head = ""
	}
	loaded, err := config.LoadManifest(ctx, root, r.pr.Base.SHA, config.LoadOptions{UseHead: r.o.useHead, CI: ci, Head: head})
	if err != nil {
		reason := config.RunReason(err)
		if reason == "" {
			return contract.Request{}, "", err
		}
		fmt.Fprintf(r.stderr, "fcx: %v\n", err)
		return contract.Request{}, reason, nil
	}
	m := loaded.Manifest
	switch {
	case r.o.useHead:
		fmt.Fprintln(r.stderr, "fcx: warning: using the manifest from your head (--use-head-manifest); CI always reads the base branch's")
	case loaded.ConfigChanged:
		copies := "copy"
		if len(loaded.Changed) > 1 {
			copies = "copies"
		}
		fmt.Fprintf(r.stderr, "fcx: warning config_changed: your change edits %s; this run uses the base branch's %s. "+
			"Try the edit with --use-head-manifest.\n", terminal(strings.Join(loaded.Changed, " and ")), copies)
	}

	user, err := os.ReadFile(configPath) //nolint:gosec // the user's own config file
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return contract.Request{}, "", fmt.Errorf("read %s: %w", configPath, err)
	}
	flags := map[string]string{}
	if r.o.model != "" {
		flags["model.model"] = r.o.model
	}
	settings, err := config.Resolve(user, m, flags)
	if err != nil {
		return contract.Request{}, "", err
	}
	if r.o.pr != "" {
		if err := checkEndpoint(user, settings); err != nil {
			return contract.Request{}, "", err
		}
	}
	req, err := buildRequest(r.key, r.pr, loaded, settings, r.dir)
	if errors.Is(err, errNoModel) {
		fmt.Fprintln(r.stderr, "fcx: no model named: set model.provider and model.model in "+config.ManifestFile+
			" or with fcx config set")
		return contract.Request{}, "no_model_credentials", nil
	}
	if err != nil {
		return contract.Request{}, "", err
	}
	if req.Risk, err = r.readRisk(ctx, m); err != nil {
		return contract.Request{}, "", err
	}
	return req, "", nil
}

// readRisk reads lgtmaybe's risk level for the head from the forge, from
// the author the base branch manifest names. A run with no forge sends
// unknown.
func (r *run) readRisk(ctx context.Context, m *contract.Manifest) (*contract.Risk, error) {
	var mutation *contract.MutationConfig
	if m != nil && m.Tests != nil {
		mutation = m.Tests.Mutation
	}
	risk, err := forge.Risk(ctx, r.marker, mutation.LgtmaybeAuthorOrDefault(), r.pr.Head.SHA)
	if err != nil {
		return nil, err
	}
	return &risk, nil
}

// errNoModel is buildRequest's answer when no settings layer names a model.
var errNoModel = errors.New("no model named: set model.provider and model.model")

// buildRequest builds the run request for a local change from its run key,
// the change the gateway read, the manifest LoadManifest returned and the
// resolved settings. dir is the run folder. The workspace is not written:
// prepareWorkspace does that.
func buildRequest(key string, pr *forge.PRContext, loaded *config.Loaded, settings *config.Settings, dir string) (contract.Request, error) {
	choice := modelChoice(settings)
	if choice == nil {
		return contract.Request{}, errNoModel
	}
	budget, err := budgetOf(settings)
	if err != nil {
		return contract.Request{}, err
	}
	files := pr.Files
	if files == nil {
		files = []contract.ChangedFile{}
	}
	changed := loaded.ConfigChanged
	return contract.Request{
		ContractVersion: contract.Version,
		RulesVersion:    verdict.RulesVersion,
		RunKey:          key,
		CreatedAt:       time.Now().UTC().Truncate(time.Second),
		Mode:            "local",
		Forge:           pr.Forge,
		Base:            pr.Base,
		Head:            pr.Head,
		Change: contract.Change{
			Title: pr.Title, Body: pr.Body, Commits: pr.Commits, Files: files, DiffPath: diffFile,
		},
		Workspace: contract.Workspace{
			Dir: dir, HeadDir: headDir, BaseDir: baseDir, EvidenceDir: evidenceDir, StateDir: stateDir(),
		},
		Manifest:       *loaded.Manifest,
		ManifestSource: loaded.Source,
		ConfigChanged:  &changed,
		Model:          choice,
		Budget:         budget,
	}, nil
}

// workspaceSource is where prepareWorkspace reads the change from.
type workspaceSource struct {
	BaseFile func(context.Context, string, string) ([]byte, error)
	HeadRepo string
	// Repo is the worktree's top folder.
	Repo string
	// Diff is the change as a unified diff.
	Diff string
	// Working copies the worktree as it is for the head, not the head commit.
	Working bool
	// MapFromHead reads the Feature Map from the head, as --use-head-manifest
	// reads the manifest.
	MapFromHead bool
}

// prepareWorkspace writes the base and head checkouts, the diff and the
// Feature Map into req's run folder, and sets req.FeatureMapPath when there
// is a map. The checkout folders must not exist yet.
func prepareWorkspace(ctx context.Context, req *contract.Request, src workspaceSource) error {
	dir := req.Workspace.Dir
	if req.Workspace.BaseDir != "" {
		if err := checkout(ctx, src.Repo, req.Base.SHA, filepath.Join(dir, req.Workspace.BaseDir)); err != nil {
			return err
		}
	}
	head := filepath.Join(dir, req.Workspace.HeadDir)
	headRepo := src.HeadRepo
	if headRepo == "" {
		headRepo = src.Repo
	}
	if src.Working {
		if err := copyWorktree(ctx, src.Repo, head); err != nil {
			return err
		}
	} else if err := checkout(ctx, headRepo, req.Head.SHA, head); err != nil {
		return err
	}
	return writeChange(ctx, req, src)
}

// writeChange writes the diff and the Feature Map into req's run folder,
// and sets req.FeatureMapPath when there is a map. With MapFromHead the map
// is read from the head checkout, which must exist.
func writeChange(ctx context.Context, req *contract.Request, src workspaceSource) error {
	dir := req.Workspace.Dir
	head := filepath.Join(dir, req.Workspace.HeadDir)
	if err := writeIn(dir, req.Change.DiffPath, []byte(src.Diff)); err != nil {
		return err
	}
	// The Feature Map comes from where the manifest came from.
	mapPath := req.Manifest.FeatureMapPath()
	var fm []byte
	var err error
	if src.MapFromHead {
		fm, err = os.ReadFile(filepath.Join(head, filepath.FromSlash(mapPath))) //nolint:gosec // inside the head checkout fcx wrote
		if errors.Is(err, os.ErrNotExist) {
			fm, err = nil, nil
		}
	} else if src.BaseFile != nil {
		fm, err = src.BaseFile(ctx, req.Base.SHA, mapPath)
	} else {
		fm, err = config.FileAt(ctx, src.Repo, req.Base.SHA, mapPath)
	}
	if err != nil {
		return fmt.Errorf("read the Feature Map: %w", err)
	}
	if fm != nil {
		if err := writeIn(dir, mapFile, fm); err != nil {
			return err
		}
		req.FeatureMapPath = mapFile
	}
	if req.Mode == "ci" {
		return bindCIState(*req, src.Diff, fm)
	}
	return nil
}

// launchRunner starts fc-runner on req, whose workspace is ready, with the
// allowlisted environment. fc-runner's stderr goes to runner.log in the run
// folder; onEvent gets each event. A disconnected runner may still need
// both checkouts for Docker cleanup until it stops.
func (r *run) launchRunner(ctx context.Context, req contract.Request, onEvent func(contract.Event), stderr io.Writer) (*launch.Outcome, error) {
	logs, err := os.Create(filepath.Join(req.Workspace.Dir, runnerLog))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", runnerLog, err)
	}
	opts := launch.Options{OnEvent: onEvent, Stderr: logs}
	if r.dispatched {
		opts.Environ = append(os.Environ(), "FC_FORCE_VERIFY=1")
		if req.Forge.FromFork == nil || *req.Forge.FromFork {
			opts.Environ = append(opts.Environ, "FC_REQUIRE_GVISOR=1")
		}
	}
	out, err := launch.Launch(ctx, req, opts)
	err = errors.Join(err, logs.Close())
	if errors.Is(err, launch.ErrRemoteDisconnected) {
		if markErr := os.MkdirAll(r.disconnectMarker(), 0o700); markErr != nil {
			err = errors.Join(err, fmt.Errorf("mark retained checkouts: %w", markErr))
		}
		return nil, fmt.Errorf("%w; check that the remote runner has stopped before running fcx verify again", err)
	}
	removeCheckouts(req.Workspace.Dir, stderr)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *run) disconnectMarker() string {
	return filepath.Join(r.dir, stateDir(), "disconnected-"+runID(r.key))
}

// removeCheckouts removes the head and base checkouts from a run folder,
// including any an interrupted run left.
func removeCheckouts(dir string, stderr io.Writer) {
	for _, d := range []string{headDir, baseDir} {
		if err := os.RemoveAll(filepath.Join(dir, d)); err != nil {
			fmt.Fprintf(stderr, "fcx: warning: could not remove the %s checkout: %v\n", d, err)
		}
	}
}

// notRunnable writes a not_runnable result and an empty evidence index for
// a change fcx stopped before starting fc-runner. The verdict comes from the
// rules, as every verdict does.
func (r *run) notRunnable(reason string) (*contract.Result, error) {
	outcome, err := verdict.RunRule(verdict.RunInput{Reason: reason})
	if err != nil {
		return nil, err
	}
	gate, err := verdict.Gate(outcome.Verdict, "")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	res := &contract.Result{
		ContractVersion: contract.Version, RulesVersion: verdict.RulesVersion, RunKey: r.key,
		RunnerVersion: "fcx " + buildinfo.Version(), StartedAt: now, FinishedAt: now,
		Verdict: outcome.Verdict, VerdictRule: string(outcome.Rule), Reason: outcome.Reason, Gate: gate,
		Criteria: []contract.CriterionResult{}, Findings: []contract.Finding{},
		EvidenceIndex: launch.EvidenceFile,
	}
	if r.refusal != "" {
		res.Warnings = []contract.Warning{{Code: "infra_not_verified", Message: r.refusal}}
	}
	idx := contract.EvidenceIndex{SchemaVersion: "1.0", RunKey: r.key, CreatedAt: now, Items: []contract.EvidenceItem{}}
	v, err := contract.NewValidator()
	if err != nil {
		return nil, err
	}
	for name, doc := range map[string]any{launch.ResultFile: res, launch.EvidenceFile: idx} {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", name, err)
		}
		kind := contract.KindResult
		if name == launch.EvidenceFile {
			kind = contract.KindEvidenceIndex
		}
		if err := v.Validate(kind, raw); err != nil {
			return nil, fmt.Errorf("fcx %s built an invalid %s: %w", buildinfo.Version(), name, err)
		}
		if err := writeIn(r.dir, name, append(raw, '\n')); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// report renders report.md and report.html next to the result, prints the
// chosen format and ends with the gate's exit code.
func (r *run) report(res *contract.Result, wd string) error {
	idx, err := readIndex(r.dir, r.key)
	if err != nil {
		return err
	}
	h := render.HTMLOptions{Title: r.pr.Title, HeadSHA: r.pr.Head.SHA}
	if r.pr.Forge != nil {
		h.Repo, h.Number = r.pr.Forge.Repo, r.pr.Forge.Number
	}
	o := outputOptions{format: r.o.format, sarif: r.o.sarif, colour: r.o.colour}
	if err := present(r.dir, wd, res, idx, h, o, r.stdout); err != nil {
		return err
	}
	fmt.Fprintf(r.progress, "fcx: %s\n", res.Verdict)
	return gateExit(res)
}

// writeIn writes name, a slash path that must stay inside dir.
func writeIn(dir, name string, data []byte) error {
	rel := filepath.FromSlash(name)
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("write %s: the path leaves the run folder", name)
	}
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil { //nolint:gosec // checked local above
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// modelChoice is the resolved model, or nil when no provider or model is
// named in any layer.
func modelChoice(s *config.Settings) *contract.ModelChoice {
	get := func(k string) string { v, _, _ := s.Get(k); return v }
	c := &contract.ModelChoice{
		Provider: get("model.provider"), Model: get("model.model"),
		TriageModel: get("model.triage_model"), APIBase: get("model.api_base"),
	}
	if c.Provider == "" || c.Model == "" {
		return nil
	}
	return c
}

// budgetOf is the resolved budget: the manifest's, else the schema's
// defaults, which are defaults to tune.
func budgetOf(s *config.Settings) (*contract.Budget, error) {
	get := func(k string) string { v, _, _ := s.Get(k); return v }
	minutes, err := strconv.Atoi(get("budget.max_minutes"))
	if err != nil {
		return nil, fmt.Errorf("budget.max_minutes: %w", err)
	}
	usd, err := strconv.ParseFloat(get("budget.max_usd"), 64)
	if err != nil {
		return nil, fmt.Errorf("budget.max_usd: %w", err)
	}
	turns, err := strconv.Atoi(get("budget.max_turns"))
	if err != nil {
		return nil, fmt.Errorf("budget.max_turns: %w", err)
	}
	return &contract.Budget{MaxMinutes: minutes, MaxUSD: usd, MaxTurns: turns}, nil
}
