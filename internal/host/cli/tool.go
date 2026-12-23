package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/doctor"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/launch"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

// toolRun is the folder a tool's run request and head checkout go in,
// inside its output folder.
const toolRun = "run"

// toolRequest is the run request for a tool: a fc-runner command that boots
// the head app but calls no model, so it names no model or budget. dir is
// the run folder.
func toolRequest(key string, pr *forge.PRContext, m *contract.Manifest, source, dir string) contract.Request {
	return contract.Request{
		ContractVersion: contract.Version,
		RulesVersion:    verdict.RulesVersion,
		RunKey:          key,
		CreatedAt:       time.Now().UTC().Truncate(time.Second),
		Mode:            "local",
		Base:            pr.Base,
		Head:            pr.Head,
		Change:          contract.Change{Title: pr.Title, Body: pr.Body, Files: []contract.ChangedFile{}, DiffPath: diffFile},
		Workspace: contract.Workspace{
			Dir: dir, HeadDir: headDir, EvidenceDir: evidenceDir, StateDir: stateDir(),
		},
		Manifest:       *m,
		ManifestSource: source,
	}
}

// runTool writes the head into req's run folder with writeHead, runs
// fc-runner with args and removes the head afterwards. fc-runner's stderr
// goes to logPath. mounts are folders outside the run folder the runner
// writes in, which container mode mounts.
func runTool(ctx context.Context, req contract.Request, args, mounts []string, logPath string, stdin io.Reader, stdout, stderr io.Writer,
	writeHead func(head string) error,
) error {
	dir := req.Workspace.Dir
	removeCheckouts(dir, stderr)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("make the run folder: %w", err)
	}
	defer removeCheckouts(dir, stderr)
	if err := writeHead(filepath.Join(dir, req.Workspace.HeadDir)); err != nil {
		return err
	}
	if err := writeIn(dir, req.Change.DiffPath, nil); err != nil {
		return err
	}
	logs, err := os.Create(logPath) //nolint:gosec // a log file in the output folder fcx chose
	if err != nil {
		return fmt.Errorf("open %s: %w", logPath, err)
	}
	err = launch.Tool(ctx, req, launch.ToolOptions{Args: args, Mounts: mounts, Stdin: stdin, Stdout: stdout, Stderr: logs})
	return errors.Join(err, logs.Close())
}

// doctorBoot boots the app in dir, the repo as it is on disk, through
// fc-runner doctor, and returns its checks. output is fcx doctor's output
// folder, absolute, where the photos, doctor.json and runner.log go.
func doctorBoot(dir, output string, stderr io.Writer) func(context.Context, *contract.Manifest) ([]doctor.Check, error) {
	return func(ctx context.Context, m *contract.Manifest) ([]doctor.Check, error) {
		gw, err := local.New(ctx, local.Options{Dir: dir, Working: true})
		if err != nil {
			return nil, err
		}
		pr, err := gw.PRContext(ctx)
		if err != nil {
			return nil, err
		}
		key, err := gw.RunKey(ctx)
		if err != nil {
			return nil, err
		}
		report := filepath.Join(output, contract.DoctorFile)
		if err := os.Remove(report); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("remove the last %s: %w", contract.DoctorFile, err)
		}
		// The repo as it is on disk is the head: fcx doctor checks the setup
		// being written, committed or not.
		req := toolRequest(key, pr, m, config.SourceHead, filepath.Join(output, toolRun))
		err = runTool(ctx, req, []string{"doctor", "--output", output}, []string{output}, filepath.Join(output, runnerLog), nil, io.Discard, stderr,
			func(head string) error { return copyWorktree(ctx, dir, head) })
		if err != nil {
			return nil, err
		}
		return readDoctorReport(report)
	}
}

// readDoctorReport reads and checks fc-runner doctor's report. The runner
// is on the far side of the trust boundary, so its report is checked
// against the schema like any other.
func readDoctorReport(path string) ([]doctor.Check, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the report in the output folder fcx chose
	if err != nil {
		return nil, fmt.Errorf("fc-runner doctor wrote no report: %w", err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return nil, err
	}
	if err := v.Validate(contract.KindDoctorReport, raw); err != nil {
		return nil, fmt.Errorf("fc-runner doctor's report is invalid: %w", err)
	}
	var rep contract.DoctorReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("decode %s: %w", contract.DoctorFile, err)
	}
	checks := make([]doctor.Check, 0, len(rep.Checks))
	for _, c := range rep.Checks {
		checks = append(checks, doctor.Check{Name: c.Name, Status: doctor.Status(c.Status), Detail: c.Detail, Fix: c.Fix})
	}
	return checks, nil
}
