// Package intent is the intake and intent stage. Intake classifies the change
// from its paths, asking the triage model only when the rules cannot decide.
// Intent restates a runtime change as numbered Given/When/Then criteria, from
// the pull request text, the diff, the Feature Map and lgtmaybe leads.
package intent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/schemas"
)

// Emitter sends run events to fcx. The stage emits criteria_proposed as soon as
// the criteria exist, so fcx can post them before the run ends.
type Emitter interface {
	Emit(ctx context.Context, data contract.EventData) error
}

// Stage holds the stage's ports.
type Stage struct {
	// Model answers both the triage and the criteria calls; the request's
	// model choice names which model each goes to.
	Model  model.Client
	Events Emitter
	// Evidence is the run's evidence writer. Its Redact knows the run's
	// secrets, such as the test users' passwords, once they are read. Nil
	// applies the pattern rules only.
	Evidence *capture.Writer
}

// Options change how the stage runs.
type Options struct {
	// CorrectionNumbers selects author edits for fresh outcome checks. The
	// caller supplies the full corrected list after checking its provenance.
	CorrectionNumbers []int
	// Force runs a change intake would skip, as `/fc verify` asks.
	Force bool
}

// Outcome is what the stage decided.
type Outcome struct {
	Class Class
	// Skip is true when the run ends not_applicable here, with Reason, and
	// nothing boots.
	Skip   bool
	Reason string
	// Stopped, with Skip, says why a run that cannot go ahead stopped at
	// intent, such as a model that rejected the key. The run ends
	// not_runnable with Reason.
	Stopped string `json:",omitempty"`
	// Criteria are numbered from 1, or keep the numbers the request gave.
	Criteria []contract.Criterion
	// Warnings holds infra_not_verified and criterion_dropped.
	Warnings []contract.Warning
	// Usage sums every model call the stage made.
	Usage model.Usage
	// Spend is Usage priced for the model that answered each call.
	Spend runtime.Usage
}

// Token caps for the two calls. Both are defaults to tune.
const (
	triageMaxTokens   = 1024
	criteriaMaxTokens = 8192
)

// Run classifies the change, and for a runtime change proposes criteria and
// emits criteria_proposed. A skipped change makes no model call when the path
// rules decide it, and emits nothing.
func Run(ctx context.Context, s Stage, req contract.Request, opts Options) (Outcome, error) {
	if req.Model == nil || req.Model.Model == "" {
		return Outcome{}, errors.New("intent: the request names no model")
	}
	if len(req.Change.Files) == 0 {
		return Outcome{}, errors.New("intent: the change lists no files")
	}
	if s.Model == nil || s.Events == nil {
		return Outcome{}, errors.New("intent: the stage needs a model client and an event emitter")
	}

	if len(opts.CorrectionNumbers) > 0 {
		return correct(ctx, s, req, opts.CorrectionNumbers)
	}

	intake := Classify(req.Change.Files)
	out := Outcome{Class: intake.Class}
	if intake.Decided && !opts.Force {
		return skip(out, intake.Class), nil
	}

	in, err := gather(req, intake.Infra, s.Evidence.Redact)
	if err != nil {
		return Outcome{}, err
	}

	if !intake.Decided {
		out.Class = Runtime
		if !opts.Force {
			class, usage, err := triage(ctx, s.Model, req.Model.Triage(), in)
			out.spent(req.Model.Triage(), usage)
			if err != nil {
				return out, err
			}
			out.Class = class
			if class != Runtime {
				return skip(out, class), nil
			}
		}
	}

	// A map that breaks the feature entry contract is still used; each
	// break is a warning, never a failed run.
	if in.featureMap != "" {
		for _, p := range featuremap.Lint(in.featureMap) {
			out.Warnings = append(out.Warnings, p.Warning())
		}
	}

	if len(intake.Infra) > 0 {
		out.Warnings = append(out.Warnings, contract.Warning{
			Code: "infra_not_verified",
			Message: "These infrastructure files got no criteria, because the sandbox cannot deploy them: " +
				strings.Join(intake.Infra, ", "),
		})
	}

	var dropped []contract.Warning
	if len(req.Criteria) > 0 {
		out.Criteria, dropped = keepAuthorCriteria(req.Criteria, &req.Manifest)
	} else {
		var err error
		dropped, err = out.generate(ctx, s, req.Model.Model, in, &req.Manifest)
		if err != nil {
			return out, err
		}
	}
	out.Warnings = append(out.Warnings, dropped...)
	if out.Stopped != "" {
		return out, nil
	}

	return emitCriteria(ctx, s.Events, out)
}

func emitCriteria(ctx context.Context, events Emitter, out Outcome) (Outcome, error) {
	if err := validate(out.Criteria); err != nil {
		return Outcome{}, err
	}
	if err := events.Emit(ctx, &contract.CriteriaProposed{Criteria: out.Criteria}); err != nil {
		return Outcome{}, fmt.Errorf("emit criteria_proposed: %w", err)
	}
	return out, nil
}

func skip(out Outcome, class Class) Outcome {
	out.Class = class
	out.Skip = true
	out.Reason = string(class)
	return out
}

// spent adds a request and any schema correction, priced for the model that answered.
func (o *Outcome) spent(name string, u model.Usage) {
	o.Usage = o.Usage.Add(u)
	o.Spend = o.Spend.Add(budget.Cost(name, u))
}

// maxWorkspaceRead caps how much of one workspace file the stage reads. The
// prompts keep far less, so the rest only costs memory. A default to tune.
const maxWorkspaceRead = 16 << 20

// readWorkspace reads up to maxWorkspaceRead bytes of a file the request
// names, relative to workspace.dir. It goes through os.Root, so a path cannot
// leave the workspace.
func readWorkspace(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("open the workspace: %w", err)
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(name)
	if err != nil {
		return "", fmt.Errorf("read %s from the workspace: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxWorkspaceRead))
	if err != nil {
		return "", fmt.Errorf("read %s from the workspace: %w", name, err)
	}
	return string(raw), nil
}

func replySchema(name string) (json.RawMessage, error) {
	raw, err := schemas.FS.ReadFile("model/" + name)
	if err != nil {
		return nil, fmt.Errorf("read the %s schema: %w", name, err)
	}
	return raw, nil
}

func validate(criteria []contract.Criterion) error {
	v, err := contract.NewValidator()
	if err != nil {
		return fmt.Errorf("intent: %w", err)
	}
	for _, c := range criteria {
		raw, err := json.Marshal(c)
		if err != nil {
			return fmt.Errorf("encode %s: %w", c.ID, err)
		}
		if err := v.Validate(contract.KindCriterion, raw); err != nil {
			return fmt.Errorf("intent: %s is not a valid criterion: %w", c.ID, err)
		}
	}
	return nil
}
