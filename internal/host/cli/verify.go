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
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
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
		Short: "Verify a local change, end to end",
		Long: "Verify builds a run request for the change, starts fc-runner, streams progress to stderr and " +
			"writes run-result.json, report.md, report.html and evidence/ under the output folder. It exits " +
			"with the gate's code: 0 verified or not_applicable, 1 failed, 1 or 0 partially_verified as " +
			"gate.partial says, 2 not_runnable, 3 when fc itself failed.",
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
	f.StringVar(&o.pr, "pr", "", "verify a remote pull request instead of the worktree (phase 2)")
	f.BoolVar(&o.post, "post", false, "with --pr, post the result to the pull request (phase 2)")
	f.StringVar(&o.output, "output", "", "folder for the result, the reports and the evidence (default .fc/runs/<run id>/)")
	f.StringVar(&o.format, "format", "human", "what to print on stdout: "+strings.Join(formats(), ", ")+"; report.html is always written")
	f.StringVar(&o.sarif, "sarif", "", "also write findings as SARIF 2.1.0 to this path")
	f.StringVar(&o.model, "model", "", "override model.model for this run")
	f.StringVar(&o.leads, "leads", "", "lgtmaybe findings to turn into assumed criteria (phase 2)")
	f.BoolVar(&o.useHead, "use-head-manifest", false, "local only: read the manifest and Feature Map from your head, not the base")
	return cmd
}

// check refuses flags that cannot run, before any work: exit 3.
func (o verifyOptions) check(ci bool) error {
	switch {
	case !slices.Contains(formats(), o.format):
		return fmt.Errorf("--format %q is not one of %s", o.format, strings.Join(formats(), ", "))
	case o.pr != "":
		return errors.New("--pr needs a forge adapter, which arrives in phase 2; check out the branch and run fc verify instead")
	case o.post:
		return errors.New("--post needs --pr")
	case o.leads != "":
		return errors.New("--leads arrives in phase 2, with lgtmaybe's findings as leads")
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
	o        verifyOptions
	gw       *local.Gateway
	pr       *forge.PRContext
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

	r := &run{o: o, gw: gw, pr: pr, key: key, stdout: stdout, stderr: stderr, progress: progressOut}
	if o.output != "" {
		if r.dir, err = filepath.Abs(o.output); err != nil {
			return fmt.Errorf("--output: %w", err)
		}
	} else {
		if err := ignoreRuns(gw.Root()); err != nil {
			return err
		}
		r.dir = filepath.Join(gw.Root(), ".fc", "runs", runID(key))
	}
	if err := os.MkdirAll(r.dir, 0o750); err != nil {
		return fmt.Errorf("make the run folder: %w", err)
	}

	res, reused, err := r.finished()
	if err != nil {
		return err
	}
	if reused {
		fmt.Fprintf(progressOut, "fc: reusing the finished run in %s; delete that folder to run again\n", relative(wd, r.dir))
	} else if res, err = r.execute(ctx, configPath, ci); err != nil {
		return err
	}
	return r.report(res, wd)
}

// finished returns the result already in the run folder for this run key,
// if there is one: a finished run is not run twice.
func (r *run) finished() (*contract.Result, bool, error) {
	raw, err := os.ReadFile(filepath.Join(r.dir, launch.ResultFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", launch.ResultFile, err)
	}
	res, err := validResult(raw)
	if err != nil || res.RunKey != r.key {
		// Not this run's, or not valid: run again over it.
		return nil, false, nil //nolint:nilerr // a stale or broken result is replaced, not reported
	}
	return res, true, nil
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

// execute loads the manifest and settings, prepares the workspace, starts
// fc-runner and returns its result. A change that cannot run gives a
// not_runnable result fc writes itself.
func (r *run) execute(ctx context.Context, configPath string, ci bool) (*contract.Result, error) {
	root := r.gw.Root()
	loaded, err := config.LoadManifest(ctx, root, r.pr.Base.SHA, config.LoadOptions{UseHead: r.o.useHead, CI: ci})
	if err != nil {
		reason := config.RunReason(err)
		if reason == "" {
			return nil, err
		}
		fmt.Fprintf(r.stderr, "fc: %v\n", err)
		return r.notRunnable(reason)
	}
	m := loaded.Manifest
	switch {
	case r.o.useHead:
		fmt.Fprintln(r.stderr, "fc: warning: using the manifest from your head (--use-head-manifest); CI always reads the base branch's")
	case loaded.ConfigChanged:
		fmt.Fprintln(r.stderr, "fc: warning config_changed: your change edits "+config.ManifestFile+
			"; this run uses the base branch's copy. Try the edit with --use-head-manifest.")
	}

	user, err := os.ReadFile(configPath) //nolint:gosec // the user's own config file
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", configPath, err)
	}
	flags := map[string]string{}
	if r.o.model != "" {
		flags["model.model"] = r.o.model
	}
	settings, err := config.Resolve(user, m, flags)
	if err != nil {
		return nil, err
	}
	req, err := buildRequest(r.key, r.pr, loaded, settings, r.dir)
	if errors.Is(err, errNoModel) {
		fmt.Fprintln(r.stderr, "fc: no model named: set model.provider and model.model in "+config.ManifestFile+
			" or with fc config set")
		return r.notRunnable("no_model_credentials")
	}
	if err != nil {
		return nil, err
	}
	removeCheckouts(r.dir, r.stderr)
	err = prepareWorkspace(ctx, &req, workspaceSource{
		Repo: r.gw.Root(), Diff: r.pr.Diff, Working: r.o.working, MapFromHead: r.o.useHead,
	})
	if err != nil {
		return nil, err
	}
	out, err := launchRunner(ctx, req, progress(r.progress), r.stderr)
	if err != nil {
		return nil, err
	}
	if out.Synthesised {
		fmt.Fprintf(r.stderr, "fc: fc-runner failed without a result: %s\nfc: its log is in %s\n", terminal(out.Detail), filepath.Join(r.dir, runnerLog))
	}
	return out.Result, nil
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
	if err := checkout(ctx, src.Repo, req.Base.SHA, filepath.Join(dir, req.Workspace.BaseDir)); err != nil {
		return err
	}
	head := filepath.Join(dir, req.Workspace.HeadDir)
	if src.Working {
		if err := copyWorktree(ctx, src.Repo, head); err != nil {
			return err
		}
	} else if err := checkout(ctx, src.Repo, req.Head.SHA, head); err != nil {
		return err
	}
	if err := writeIn(dir, req.Change.DiffPath, []byte(src.Diff)); err != nil {
		return err
	}
	// The Feature Map comes from where the manifest came from.
	mapPath := req.Manifest.FeatureMapPath()
	var fm []byte
	var err error
	if src.MapFromHead {
		fm, err = os.ReadFile(filepath.Join(head, filepath.FromSlash(mapPath))) //nolint:gosec // inside the head checkout fc wrote
		if errors.Is(err, os.ErrNotExist) {
			fm, err = nil, nil
		}
	} else {
		fm, err = showAt(ctx, src.Repo, req.Base.SHA, mapPath)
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
	return nil
}

// launchRunner starts fc-runner on req, whose workspace is ready, with the
// allowlisted environment. fc-runner's stderr goes to runner.log in the run
// folder; onEvent gets each event. The checkouts are removed afterwards,
// whatever happened: the evidence holds what a reviewer needs.
func launchRunner(ctx context.Context, req contract.Request, onEvent func(contract.Event), stderr io.Writer) (*launch.Outcome, error) {
	logs, err := os.Create(filepath.Join(req.Workspace.Dir, runnerLog))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", runnerLog, err)
	}
	out, err := launch.Launch(ctx, req, launch.Options{OnEvent: onEvent, Stderr: logs})
	err = errors.Join(err, logs.Close())
	removeCheckouts(req.Workspace.Dir, stderr)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// removeCheckouts removes the head and base checkouts from a run folder,
// including any an interrupted run left.
func removeCheckouts(dir string, stderr io.Writer) {
	for _, d := range []string{headDir, baseDir} {
		if err := os.RemoveAll(filepath.Join(dir, d)); err != nil {
			fmt.Fprintf(stderr, "fc: warning: could not remove the %s checkout: %v\n", d, err)
		}
	}
}

// notRunnable writes a not_runnable result and an empty evidence index for
// a change fc stopped before starting fc-runner. The verdict comes from the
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
		RunnerVersion: "fc " + buildinfo.Version(), StartedAt: now, FinishedAt: now,
		Verdict: outcome.Verdict, VerdictRule: string(outcome.Rule), Reason: outcome.Reason, Gate: gate,
		Criteria: []contract.CriterionResult{}, Findings: []contract.Finding{},
		EvidenceIndex: launch.EvidenceFile,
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
			return nil, fmt.Errorf("fc %s built an invalid %s: %w", buildinfo.Version(), name, err)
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
	idx, err := r.index()
	if err != nil {
		return err
	}
	md := render.Markdown(*res, idx, render.MarkdownOptions{})
	html, err := render.HTML(*res, idx, render.HTMLOptions{Title: r.pr.Title, HeadSHA: r.pr.Head.SHA})
	if err != nil {
		return err
	}
	if err := writeIn(r.dir, reportMD, []byte(md)); err != nil {
		return err
	}
	if err := writeIn(r.dir, reportHTML, html); err != nil {
		return err
	}
	var out []byte
	switch r.o.format {
	case "json":
		if out, err = render.JSON(*res); err != nil {
			return err
		}
	case "markdown":
		out = []byte(md)
	case "agent":
		out = []byte(render.Agent(*res, idx))
	default:
		out = []byte(render.Human(*res, idx, render.HumanOptions{
			Colour: r.o.colour, ReportPath: relative(wd, filepath.Join(r.dir, reportHTML)),
		}))
	}
	if r.o.sarif != "" {
		sarif, err := render.SARIF(*res, idx, render.SARIFOptions{ToolVersion: buildinfo.Version()})
		if err != nil {
			return err
		}
		if err := os.WriteFile(r.o.sarif, sarif, 0o644); err != nil { //nolint:gosec // a path the developer chose; SARIF is meant to be shared
			return fmt.Errorf("write --sarif: %w", err)
		}
	}
	if _, err := r.stdout.Write(out); err != nil {
		return fmt.Errorf("write the result: %w", err)
	}
	fmt.Fprintf(r.progress, "fc: %s\n", res.Verdict)
	// The result passed its schema, so the code is 0, 1 or 2.
	if res.Gate.ExitCode == 0 {
		return nil
	}
	// The result is printed, so the exit carries no message.
	return &exitError{code: res.Gate.ExitCode}
}

// index reads and checks the evidence index the run wrote.
func (r *run) index() (contract.EvidenceIndex, error) {
	var idx contract.EvidenceIndex
	raw, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(launch.EvidenceFile)))
	if err != nil {
		return idx, fmt.Errorf("read %s: %w", launch.EvidenceFile, err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return idx, err
	}
	if err := v.Validate(contract.KindEvidenceIndex, raw); err != nil {
		return idx, fmt.Errorf("%s is invalid: %w", launch.EvidenceFile, err)
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		return idx, fmt.Errorf("decode %s: %w", launch.EvidenceFile, err)
	}
	if idx.RunKey != r.key {
		return idx, fmt.Errorf("%s is for run key %q, not %q", launch.EvidenceFile, idx.RunKey, r.key)
	}
	return idx, nil
}

// writeIn writes name, a slash path that must stay inside dir.
func writeIn(dir, name string, data []byte) error {
	rel := filepath.FromSlash(name)
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("write %s: the path leaves the run folder", name)
	}
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil { //nolint:gosec // checked local above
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
