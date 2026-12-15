package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// UI is what a ui attempt needs beyond the loop.
type UI struct {
	Browser *browser.Browser
	// State is the role's storage state from Login; nil means logged out.
	State    *playwright.StorageState
	Viewport browser.Viewport
	FFmpeg   capture.FFmpeg
	// Scratch is a folder outside the evidence folder, where the raw
	// recordings land before they are transcoded and imported. The attempt
	// makes it when it does not exist.
	Scratch string
}

// UIAttempt runs a ui criterion's attempt in a fresh browser context,
// logged in as its role, with video, HAR and tracing on. When the loop ends
// it takes the photo after the last action, stops recording, and records
// the video, its preview, the trace and the HAR.
//
// The browser context lives only as long as this process, so the epoch the
// attempt records names the process as well as the sandbox. After a crash
// the attempt is stale even on the same sandbox: its recordings are lost,
// and the next attempt starts clean.
func UIAttempt(ctx context.Context, cfg Config, env *tools.Env, featureMap, sandboxEpoch string, ui UI) (AttemptResult, error) {
	epoch := sandboxEpoch + "/" + cfg.Runtime.Epoch()
	return attempt(ctx, cfg, env, epoch, func(ctx context.Context) (Outcome, error) {
		if err := os.MkdirAll(ui.Scratch, 0o750); err != nil {
			return Outcome{}, fmt.Errorf("agent: recordings folder: %w", err)
		}
		raw, err := os.MkdirTemp(ui.Scratch, "attempt-")
		if err != nil {
			return Outcome{}, fmt.Errorf("agent: recordings folder: %w", err)
		}
		defer func() { _ = os.RemoveAll(raw) }()
		a, err := ui.Browser.NewAttempt(ctx, browser.AttemptOptions{Dir: raw, State: ui.State, Viewport: ui.Viewport})
		if err != nil {
			return Outcome{}, fmt.Errorf("agent: %w", err)
		}
		closed := false
		defer func() {
			if !closed {
				_, _ = a.Close(context.WithoutCancel(ctx))
			}
		}()

		page := *env
		page.Page = tools.NewPage(a)
		out, err := Loop(ctx, cfg, &page, featureMap)
		if err != nil {
			return Outcome{}, err
		}
		closed = true
		items, err := finish(ctx, env, a, ui, out.Actions)
		if err != nil {
			return Outcome{}, err
		}
		if err := env.Evidence.Commit(items); err != nil {
			return Outcome{}, fmt.Errorf("agent: %w", err)
		}
		out.Items = append(out.Items, items...)
		return out, nil
	})
}

// finish takes the photo after the last action, closes the context and
// records what it saved.
func finish(ctx context.Context, env *tools.Env, a *browser.Attempt, ui UI, actions int) ([]contract.EvidenceItem, error) {
	vp := ui.Viewport
	if vp.Width == 0 || vp.Height == 0 {
		vp = browser.Viewport{Width: 1280, Height: 800}
	}
	viewport := &contract.Viewport{Name: fmt.Sprintf("%dx%d", vp.Width, vp.Height), Width: vp.Width, Height: vp.Height}
	meta := func(kind contract.EvidenceKind, subkind, mediaType, alt string) capture.Meta {
		return capture.Meta{
			Kind: kind, Subkind: subkind, MediaType: mediaType, CriterionID: env.Criterion.ID,
			Attempt: env.Attempt, Stage: contract.StageExercise, Source: capture.SourceTool, Tool: "browser",
			Alt: alt, Viewport: viewport,
		}
	}
	dir := env.Dir()
	w := env.Evidence
	var items []contract.EvidenceItem

	png, err := a.Page().Screenshot()
	if err != nil {
		_, _ = a.Close(ctx)
		return nil, fmt.Errorf("agent: the photo after the last action: %w", err)
	}
	pm := meta(contract.EvidencePhoto, "", "image/png", "Photo after the last action of "+env.Criterion.ID+", at "+a.Page().URL())
	after := true
	pm.AfterLastAction = &after
	photo, err := w.Write(ctx, path.Join(dir, "final-photo.png"), png, pm)
	if err != nil {
		_, _ = a.Close(ctx)
		return nil, fmt.Errorf("agent: %w", err)
	}
	items = append(items, photo)

	rec, err := a.Close(ctx)
	if err != nil {
		return items, fmt.Errorf("agent: stop recording: %w", err)
	}

	vm := meta(contract.EvidenceVideo, "", "video/mp4", fmt.Sprintf("Recording of attempt %d of %s", env.Attempt, env.Criterion.ID))
	vm.Actions = &actions
	video, err := capture.AddRecording(ctx, w, ui.FFmpeg, rec.Video, dir, vm)
	switch {
	case errors.Is(err, capture.ErrDropped):
		// Over its cap: listed as dropped, and the trace still counts.
	case err != nil:
		return items, fmt.Errorf("agent: %w", err)
	default:
		items = append(items, video.Video)
		if video.Preview != nil {
			items = append(items, *video.Preview)
		}
	}

	n, err := browser.TraceActions(rec.Trace)
	if err != nil {
		return items, fmt.Errorf("agent: %w", err)
	}
	tm := meta(contract.EvidenceTrace, "", "application/zip", fmt.Sprintf("Playwright trace of attempt %d of %s", env.Attempt, env.Criterion.ID))
	tm.Actions = &n
	trace, err := w.Import(ctx, path.Join(dir, browser.TraceFile), rec.Trace, tm)
	if err != nil && !errors.Is(err, capture.ErrDropped) {
		return items, fmt.Errorf("agent: %w", err)
	}
	if err == nil {
		items = append(items, trace)
	}

	hm := meta(contract.EvidenceNetwork, "har", "application/zip", fmt.Sprintf("Requests of attempt %d of %s", env.Attempt, env.Criterion.ID))
	har, err := w.Import(ctx, path.Join(dir, browser.HARFile), rec.HAR, hm)
	if err != nil && !errors.Is(err, capture.ErrDropped) {
		return items, fmt.Errorf("agent: %w", err)
	}
	if err == nil {
		items = append(items, har)
	}
	return items, nil
}
