package budget

import (
	"fmt"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Budget is the run's time and money limit. Zero means no limit.
type Budget struct {
	MaxMinutes float64
	MaxUSD     float64
}

// Of is the request's budget, which fcx fills in after flags, else the
// manifest's, else the defaults.
func Of(req contract.Request) Budget {
	if req.Budget != nil {
		return Budget{MaxMinutes: float64(req.Budget.MaxMinutes), MaxUSD: req.Budget.MaxUSD}
	}
	b := Budget{MaxMinutes: contract.DefaultMaxMinutes, MaxUSD: contract.DefaultMaxUSD}
	if c := req.Manifest.Budget; c != nil {
		if c.MaxMinutes != nil {
			b.MaxMinutes = float64(*c.MaxMinutes)
		}
		if c.MaxUSD != nil {
			b.MaxUSD = *c.MaxUSD
		}
	}
	return b
}

// Check compares what the run has used with the budget. It returns the
// budget event and, once either limit is reached, why the run must stop
// starting new work.
func (b Budget) Check(minutes float64, spent runtime.Usage) (contract.BudgetUsed, string) {
	used := contract.BudgetUsed{MinutesUsed: minutes, USDUsed: spent.CostUSD}
	var stop string
	switch {
	case b.MaxUSD > 0 && spent.CostUSD >= b.MaxUSD:
		stop = fmt.Sprintf("the run reached its estimated model spend limit of $%.2f (budget.max_usd)", b.MaxUSD)
	case b.MaxMinutes > 0 && minutes >= b.MaxMinutes:
		stop = fmt.Sprintf("the run reached its time limit of %g minutes (budget.max_minutes)", b.MaxMinutes)
	}
	if stop != "" {
		exhausted := true
		used.Exhausted = &exhausted
	}
	return used, stop
}

// ResultUsage is the usage run-result.json records for the operator. It is
// never posted.
func ResultUsage(elapsed time.Duration, spent runtime.Usage) *contract.Usage {
	minutes := elapsed.Minutes()
	return &contract.Usage{
		Minutes:      &minutes,
		ModelCalls:   &spent.ModelCalls,
		InputTokens:  &spent.InputTokens,
		OutputTokens: &spent.OutputTokens,
		EstimatedUSD: &spent.CostUSD,
	}
}
