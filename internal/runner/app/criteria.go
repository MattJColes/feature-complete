package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
)

func criteriaCommand(stdout, stderr io.Writer, deps runDeps) *cobra.Command {
	var requestPath string
	cmd := &cobra.Command{
		Use:   "criteria",
		Short: "Run only the intent stage of a run request",
		Long: "Criteria reads run-request.json and runs the intake and intent stage alone: it reads the diff and " +
			"the Feature Map, asks the model and streams NDJSON events on stdout, ending with stage_finished. " +
			"It boots nothing, starts no container and writes no result.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return criteria(cmd.Context(), requestPath, stdout, stderr, deps)
		},
	}
	cmd.Flags().StringVar(&requestPath, "request", "", "path to run-request.json")
	_ = cmd.MarkFlagRequired("request")
	return cmd
}

// criteria runs the intent stage of the request at path and streams its
// events. A stage that cannot run, for want of a model or because a call
// failed, ends with stage_finished failed and an error.
func criteria(ctx context.Context, path string, stdout, stderr io.Writer, deps runDeps) error {
	req, err := readRequest(path)
	if err != nil {
		return err
	}
	stream := run.NewStream(stdout, req.RunKey, time.Now)
	if err := stream.Emit(ctx, &contract.StageStarted{Stage: contract.StageIntent}); err != nil {
		return err
	}
	started := time.Now()
	finish := func(outcome, reason string) error {
		ms := time.Since(started).Milliseconds()
		return stream.Emit(ctx, &contract.StageFinished{
			Stage: contract.StageIntent, Outcome: outcome, Reason: reason, DurationMS: &ms,
		})
	}
	fail := func(err error) error {
		return errors.Join(err, finish("failed", err.Error()))
	}
	client, err := criteriaModel(ctx, &req, deps)
	if err != nil {
		return fail(err)
	}
	out, err := intent.Run(ctx, intent.Stage{Model: client, Events: stream}, req, intent.Options{})
	if err != nil {
		return fail(err)
	}
	for _, w := range out.Warnings {
		if err := stream.Emit(ctx, &contract.WarningRaised{Code: w.Code, Message: w.Message}); err != nil {
			return err
		}
	}
	if out.Stopped != "" {
		return fail(errors.New(out.Stopped))
	}
	if out.Skip {
		return finish("skipped", out.Reason)
	}
	return finish("ok", "")
}

// criteriaModel builds the model client for the request's model, after
// flags, else the manifest's, and names it on the request so the stage
// sends each call to the right model.
func criteriaModel(ctx context.Context, req *contract.Request, deps runDeps) (model.Client, error) {
	choice, ok := modelChoice(*req)
	if !ok {
		return nil, errors.New("the request and the manifest name no model")
	}
	req.Model = &choice
	getenv := deps.getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	newModel := deps.newModel
	if newModel == nil {
		newModel = model.New
	}
	client, err := newModel(ctx, choice, getenv)
	if err != nil {
		return nil, fmt.Errorf("the model client: %w", err)
	}
	return client, nil
}
