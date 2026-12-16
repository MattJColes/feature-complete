package agent

import (
	"context"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// Recorder is recorder for the external tests: what finish needs of a
// browser attempt, so a test can stand in for the browser.
type Recorder = recorder

// Finish is finish for the external tests.
func Finish(ctx context.Context, env *tools.Env, r Recorder, ui UI, actions int) ([]contract.EvidenceItem, bool, error) {
	return finish(ctx, env, r, ui, actions)
}
