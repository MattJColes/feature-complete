package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/live"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/runtime/dbos"
)

// maxRequest caps run-request.json. A default to tune.
const maxRequest = 32 << 20

// closeWait bounds how long a stopped run waits for its sandboxes to be
// removed before fc-runner exits. With the durable runtime's own short
// shutdown before it, this keeps the runner inside the two minutes fcx
// gives it after a SIGTERM. Ninety seconds is a default to tune.
const closeWait = 90 * time.Second

// Operator settings the runner reads from its environment. fcx passes them
// through its allowlist; none is a secret.
const (
	envRegistryMirrors = "FC_REGISTRY_MIRRORS" // comma-separated hosts
	envRegistryCA      = "FC_REGISTRY_CA"      // a CA bundle path
	envRequireGVisor   = "FC_REQUIRE_GVISOR"   // "1" to refuse runc
)

// runDeps are what the run command reaches outside the process. Tests
// replace them.
type runDeps struct {
	getenv func(string) string
	// stages builds the stages; nil means the live ones.
	stages func(live.Options) run.Stages
	// newModel builds the model client.
	newModel func(ctx context.Context, choice contract.ModelChoice, env func(string) string) (model.Client, error)
}

func runCommand(stdout, stderr io.Writer, deps runDeps) *cobra.Command {
	var requestPath string
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run one verification from a run request",
		Long: "Run reads run-request.json, runs every stage, streams NDJSON events on stdout and writes " +
			"run-result.json and evidence/evidence.json. It exits 0 whenever it wrote a result, " +
			"whatever the verdict; any other exit means the runner itself failed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runRequest(cmd.Context(), requestPath, stdout, stderr, deps)
		},
	}
	cmd.Flags().StringVar(&requestPath, "request", "", "path to run-request.json")
	_ = cmd.MarkFlagRequired("request")
	return cmd
}

// runRequest runs one request to its result. However it ends, it returns
// only once every sandbox the run booted has been removed, or closeWait
// has passed.
func runRequest(ctx context.Context, path string, stdout, stderr io.Writer, deps runDeps) (err error) {
	req, err := readRequest(path)
	if err != nil {
		return err
	}
	// The stream owns stdout. Anything else in the process that prints
	// there goes to stderr instead, so the stream stays parseable.
	if f, ok := stdout.(*os.File); ok && f == os.Stdout {
		os.Stdout = os.Stderr
		defer func() { os.Stdout = f }()
	}
	stream := run.NewStream(stdout, req.RunKey, time.Now)

	evidenceDir := inRunDir(req.Workspace.Dir, req.Workspace.EvidenceDir)
	w, err := capture.NewWriter(evidenceDir, req.RunKey, nil, capture.DefaultCaps())
	if err != nil {
		return fmt.Errorf("open the evidence folder: %w", err)
	}
	defer func() { _ = w.Close() }()

	opts, reason := liveOptions(ctx, req, w, stderr, deps)
	sandboxes := &live.Sandboxes{}
	opts.Sandboxes = sandboxes
	stages := deps.stages
	if stages == nil {
		stages = func(o live.Options) run.Stages { return live.New(o) }
	}
	var rt *dbos.Runtime
	ready := make(chan struct{})
	opts.Draft = func(ctx context.Context, prompt string) ([]byte, error) {
		select {
		case <-ready:
			return rt.Synthesise(ctx, req.RunKey, prompt)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var st run.Stages
	if reason == "" {
		st = stages(opts)
	}
	var selection *run.Selection
	if receipt := req.Correction; receipt != nil {
		selection = &run.Selection{Numbers: req.Rerun, Retained: receipt.Retained, Items: receipt.Items}
	}
	runner := run.New(run.Deps{
		Selection: selection,
		Request:   req, Stages: st, Events: stream, Evidence: w,
		RunnerVersion: buildinfo.Version(), Reason: reason, Log: stderr,
	})
	rt, err = dbos.New(ctx, dbos.Options{
		Synthesis: opts.SynthesisStep,
		StateDir:  inRunDir(req.Workspace.Dir, req.Workspace.StateDir),
		Version:   buildinfo.Version() + "+contract." + strings.SplitN(contract.Version, ".", 2)[0],
		Logs:      stderr,
	}, runner.Workflows())
	if err != nil {
		return fmt.Errorf("start the durable runtime: %w", err)
	}
	close(ready)
	defer func() {
		// Closing the runtime cancels a run still going, as a SIGTERM
		// leaves it, and its workflow then removes its sandbox. That
		// removal can outlast the runtime's shutdown, so it is waited for
		// here: the process must not exit part way through it.
		_ = rt.Close(context.WithoutCancel(ctx))
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeWait)
		defer cancel()
		if werr := sandboxes.Wait(wctx); werr != nil {
			err = errors.Join(err, fmt.Errorf("remove the sandbox: %w", werr))
		}
	}()
	if _, err := runner.Run(ctx, rt); err != nil {
		if errors.Is(err, runtime.ErrRecoveryLimit) {
			// The result has no field for why, so the reason goes on
			// stderr, where fcx shows it beside the not_runnable result.
			return fmt.Errorf("the run crashed too often to finish: it passed its recovery limit of %d recoveries, "+
				"a default to tune: %w", runtime.MaxRecoveryAttempts, err)
		}
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

// liveOptions builds the live stages' options. A reason the run cannot go
// ahead, such as missing model credentials, comes back as a result reason
// rather than an error: the run still ends with a result.
func liveOptions(ctx context.Context, req contract.Request, w *capture.Writer, stderr io.Writer, deps runDeps) (live.Options, string) {
	getenv := deps.getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	o := live.Options{
		Request: req, Evidence: w, Log: stderr,
		RegistryCA:    getenv(envRegistryCA),
		RequireGVisor: getenv(envRequireGVisor) == "1",
		ForceVerify:   getenv("FC_FORCE_VERIFY") == "1",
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
	} else {
		fmt.Fprintf(stderr, "fc-runner: %v; ui attempts will record no MP4 video or preview\n", err)
	}

	choice, ok := modelChoice(req)
	if !ok {
		fmt.Fprintln(stderr, "fc-runner: the request and the manifest name no model")
		return o, "no_model_credentials"
	}
	// The stages name the model on the request, as criteria.go does, so a
	// manifest-only model reaches intent.
	o.Request.Model = &choice
	newModel := deps.newModel
	if newModel == nil {
		newModel = model.New
	}
	client, err := newModel(ctx, choice, getenv)
	if err != nil {
		fmt.Fprintf(stderr, "fc-runner: %v\n", err)
		return o, "no_model_credentials"
	}
	o.Model = client
	return o, ""
}

// modelChoice is the request's model after flags, else the manifest's.
func modelChoice(req contract.Request) (contract.ModelChoice, bool) {
	if req.Model != nil && req.Model.Provider != "" && req.Model.Model != "" {
		return *req.Model, true
	}
	if m := req.Manifest.Model; m != nil && m.Provider != "" && m.Model != "" {
		return contract.ModelChoice{Provider: m.Provider, Model: m.Model, TriageModel: m.TriageModel, APIBase: m.APIBase}, true
	}
	return contract.ModelChoice{}, false
}

// readRequest reads and checks run-request.json: its schema, its contract
// major and that its folders stay inside the run directory.
func readRequest(path string) (contract.Request, error) {
	f, err := os.Open(path) //nolint:gosec // the path fcx gave on the command line
	if err != nil {
		return contract.Request{}, fmt.Errorf("read the run request: %w", err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxRequest+1))
	if err != nil {
		return contract.Request{}, fmt.Errorf("read the run request: %w", err)
	}
	if len(raw) > maxRequest {
		return contract.Request{}, fmt.Errorf("the run request is over %d bytes", maxRequest)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return contract.Request{}, fmt.Errorf("load the contract schemas: %w", err)
	}
	// Validate refuses a request from another contract major first.
	if err := v.Validate(contract.KindRequest, raw); err != nil {
		var selection struct {
			Rerun json.RawMessage `json:"rerun"`
		}
		if json.Unmarshal(raw, &selection) == nil && selection.Rerun != nil {
			return contract.Request{}, fmt.Errorf("selective rerun requires verified prior evidence: %w", err)
		}
		return contract.Request{}, fmt.Errorf("the run request is not valid: %w", err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return contract.Request{}, fmt.Errorf("decode the run request: %w", err)
	}
	if err := req.ValidateCorrection(time.Now()); err != nil {
		return contract.Request{}, fmt.Errorf("invalid correction: %w", err)
	}
	if req.Correction != nil {
		req.Workspace.StateDir = filepath.Join(req.Workspace.StateDir, req.Correction.Key)
	}
	for name, p := range map[string]string{
		"head_dir": req.Workspace.HeadDir, "base_dir": req.Workspace.BaseDir,
		"evidence_dir": req.Workspace.EvidenceDir, "state_dir": req.Workspace.StateDir,
		"change.diff_path": req.Change.DiffPath, "feature_map_path": req.FeatureMapPath,
	} {
		if p != "" && !filepath.IsLocal(p) {
			return contract.Request{}, fmt.Errorf("%s %q leaves the run directory", name, p)
		}
	}
	return req, nil
}

// inRunDir joins a run-directory-relative path to the run directory.
func inRunDir(dir, rel string) string {
	return filepath.Join(dir, rel)
}
