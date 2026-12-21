// Package mutation decides whether the mutation check runs and judges its
// results. It is pure: the runner does the I/O.
package mutation

import (
	"fmt"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// LevelOf returns the request's risk level, or unknown when it is missing
// or not one of lgtmaybe's levels.
func LevelOf(r *contract.Risk) contract.RiskLevel {
	if r == nil {
		return contract.RiskUnknown
	}
	switch r.Level {
	case contract.RiskLow, contract.RiskMedium, contract.RiskHigh, contract.RiskCritical:
		return r.Level
	}
	return contract.RiskUnknown
}

// ShouldRun decides whether the mutation check runs: always when the repo
// asks, never when it turns the check off, and otherwise only on a high or
// critical risk level. The reason says why either way, so a skipped check
// can name it.
func ShouldRun(cfg *contract.MutationConfig, risk *contract.Risk) (bool, string) {
	level := LevelOf(risk)
	switch mode := cfg.ModeOrDefault(); mode {
	case contract.MutationModeAlways:
		return true, "tests.mutation.mode is always"
	case contract.MutationModeOff:
		return false, "tests.mutation.mode is off"
	case contract.MutationModeRisk:
		if level == contract.RiskHigh || level == contract.RiskCritical {
			return true, fmt.Sprintf("lgtmaybe rated the change %s", level)
		}
		return false, fmt.Sprintf("the risk of change is %s, and the check runs only on high or critical", level)
	default:
		return false, fmt.Sprintf("tests.mutation.mode %q is not off, risk or always", mode)
	}
}
