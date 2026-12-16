package cli

import (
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
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

// outputOptions choose what a command that renders a result prints.
type outputOptions struct {
	format, sarif string
	colour        bool
}

func (o outputOptions) check() error {
	if !slices.Contains(formats(), o.format) {
		return fmt.Errorf("--format %q is not one of %s", o.format, strings.Join(formats(), ", "))
	}
	return nil
}

func newReportCmd(noColour *bool) *cobra.Command {
	var o outputOptions
	var notice string
	cmd := &cobra.Command{
		Use:   "report <result folder>",
		Short: "Re-render the reports from a result folder",
		Long: "Report reads run-result.json, evidence/evidence.json and, when it is there, run-request.json from " +
			"a run folder. It checks each against its schema and that all three are for the same run key, then " +
			"rebuilds report.md and report.html and prints the chosen format. It exits with the gate's code, as " +
			"fcx verify does. It does not re-run the verdict rules or check the evidence files' sums.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.check(); err != nil {
				return err
			}
			o.colour = colour(*noColour, os.Getenv("NO_COLOR"), cmd.OutOrStdout())
			return rerender(args[0], notice, o, cmd.OutOrStdout())
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.format, "format", "human", "what to print on stdout: "+strings.Join(formats(), ", "))
	f.StringVar(&o.sarif, "sarif", "", "also write findings as SARIF 2.1.0 to this path")
	f.StringVar(&notice, "notice", "", "a banner across the top of report.html, such as a note that the report is a sample")
	annotate(f, "sarif", "path", "")
	return cmd
}

// rerender rebuilds the reports in the run folder dir.
func rerender(dir, notice string, o outputOptions, stdout io.Writer) error {
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find the working directory: %w", err)
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return fmt.Errorf("find the result folder: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, launch.ResultFile)) //nolint:gosec // the run folder the developer named
	if err != nil {
		return fmt.Errorf("read %s: %w", launch.ResultFile, err)
	}
	res, err := validResult(raw)
	if err != nil {
		return err
	}
	idx, err := readIndex(dir, res.RunKey)
	if err != nil {
		return err
	}
	h, err := requestHTMLOptions(dir, res.RunKey)
	if err != nil {
		return err
	}
	h.Notice = notice
	if err := present(dir, wd, res, idx, h, o, stdout); err != nil {
		return err
	}
	return gateExit(res)
}

// requestHTMLOptions names the pull request in report.html from the run
// folder's run-request.json. A folder without one, such as a result copied
// on its own, gets a report that names no pull request.
func requestHTMLOptions(dir, key string) (render.HTMLOptions, error) {
	raw, err := os.ReadFile(filepath.Join(dir, launch.RequestFile)) //nolint:gosec // the run folder the developer named
	if errors.Is(err, os.ErrNotExist) {
		return render.HTMLOptions{}, nil
	}
	if err != nil {
		return render.HTMLOptions{}, fmt.Errorf("read %s: %w", launch.RequestFile, err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return render.HTMLOptions{}, err
	}
	if err := v.Validate(contract.KindRequest, raw); err != nil {
		return render.HTMLOptions{}, fmt.Errorf("%s is invalid: %w", launch.RequestFile, err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return render.HTMLOptions{}, fmt.Errorf("decode %s: %w", launch.RequestFile, err)
	}
	if req.RunKey != key {
		return render.HTMLOptions{}, fmt.Errorf("%s is for run key %q, not %q", launch.RequestFile, req.RunKey, key)
	}
	h := render.HTMLOptions{Title: req.Change.Title, HeadSHA: req.Head.SHA}
	if req.Forge != nil {
		h.Repo, h.Number = req.Forge.Repo, req.Forge.Number
	}
	return h, nil
}

// present writes report.md and report.html into the run folder dir, writes
// --sarif and prints the chosen format on stdout.
func present(dir, wd string, res *contract.Result, idx contract.EvidenceIndex, h render.HTMLOptions, o outputOptions, stdout io.Writer) error {
	// A report fcx renders on this machine points at its own report.html. A
	// posted report keeps the default, which names the run's artifact.
	reportPath := relative(wd, filepath.Join(dir, reportHTML))
	md := render.Markdown(*res, idx, render.MarkdownOptions{ReportPath: reportPath})
	html, err := render.HTML(*res, idx, h)
	if err != nil {
		return err
	}
	if err := writeIn(dir, reportMD, []byte(md)); err != nil {
		return err
	}
	if err := writeIn(dir, reportHTML, html); err != nil {
		return err
	}
	var out []byte
	switch o.format {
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
			Colour: o.colour, ReportPath: reportPath,
		}))
	}
	if o.sarif != "" {
		sarif, err := render.SARIF(*res, idx, render.SARIFOptions{ToolVersion: res.RunnerVersion})
		if err != nil {
			return err
		}
		if err := os.WriteFile(o.sarif, sarif, 0o644); err != nil { //nolint:gosec // a path the developer chose; SARIF is meant to be shared
			return fmt.Errorf("write --sarif: %w", err)
		}
	}
	if _, err := stdout.Write(out); err != nil {
		return fmt.Errorf("write the result: %w", err)
	}
	return nil
}

// gateExit ends a command that printed a result with the gate's exit code.
func gateExit(res *contract.Result) error {
	// The result passed its schema, so the code is 0, 1 or 2.
	if res.Gate.ExitCode == 0 {
		return nil
	}
	// The result is printed, so the exit carries no message.
	return &exitError{code: res.Gate.ExitCode}
}

// readIndex reads and checks the evidence index in the run folder dir.
func readIndex(dir, key string) (contract.EvidenceIndex, error) {
	var idx contract.EvidenceIndex
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(launch.EvidenceFile))) //nolint:gosec // inside a run folder fcx made or the developer named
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
	if idx.RunKey != key {
		return idx, fmt.Errorf("%s is for run key %q, not %q", launch.EvidenceFile, idx.RunKey, key)
	}
	return idx, nil
}
