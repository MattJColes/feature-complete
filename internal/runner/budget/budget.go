package budget

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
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
		stop = fmt.Sprintf("the run reached its estimated model spend limit of $%s (budget.max_usd)", formatLimit(b.MaxUSD))
	case b.MaxMinutes > 0 && minutes >= b.MaxMinutes:
		stop = fmt.Sprintf("the run reached its time limit of %g minutes (budget.max_minutes)", b.MaxMinutes)
	}
	if stop != "" {
		exhausted := true
		used.Exhausted = &exhausted
	}
	return used, stop
}

// Limit is a budget with what a check needs to read it: when the run
// started, as the run recorded it, and the clock.
type Limit struct {
	Budget
	Started time.Time
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Reading is what one budget check saw: the time and the spend so far.
type Reading struct {
	At    time.Time     `json:"at"`
	Spent runtime.Usage `json:"spent"`
}

// Reached records the time and rt's spend so far as the step named step,
// then checks them against the budget. A resumed run replays the reading
// it first took, so it stops where it stopped before, whatever the clock
// says now. It returns the budget event and, once either limit is
// reached, why work must stop.
func (l Limit) Reached(ctx context.Context, rt runtime.Runtime, step string) (contract.BudgetUsed, string, error) {
	now := l.Now
	if now == nil {
		now = time.Now
	}
	raw, err := rt.Step(ctx, step, runtime.Safe, func(context.Context) ([]byte, runtime.Usage, error) {
		b, err := json.Marshal(Reading{At: now().UTC(), Spent: rt.Usage()})
		return b, runtime.Usage{}, err
	})
	if err != nil {
		return contract.BudgetUsed{}, "", fmt.Errorf("budget: %w", err)
	}
	var r Reading
	if err := json.Unmarshal(raw, &r); err != nil {
		return contract.BudgetUsed{}, "", fmt.Errorf("budget: read %s: %w", step, err)
	}
	used, stop := l.Check(r.At.Sub(l.Started).Minutes(), r.Spent)
	return used, stop, nil
}

// UnpricedWarning reports incomplete accounting to the operator.
// max_usd counts only priced spend, so it cannot hold such a model.
func UnpricedWarning(spent runtime.Usage) string {
	if spent.UnpricedCalls == 0 {
		return ""
	}
	return "a model call had no known price or no usage report after an error, " +
		"so budget.max_usd does not count it and cannot stop the run; " +
		"budget.max_minutes and budget.max_turns still apply, " +
		"and run-result.json leaves out usage.estimated_usd"
}

// ResultUsage is the usage run-result.json records for the operator. It is
// never posted. When a call had no price the spend is unknown, so
// estimated_usd is left out rather than understated.
func ResultUsage(elapsed time.Duration, spent runtime.Usage) *contract.Usage {
	minutes := elapsed.Minutes()
	u := &contract.Usage{
		Minutes:      &minutes,
		ModelCalls:   &spent.ModelCalls,
		InputTokens:  &spent.InputTokens,
		OutputTokens: &spent.OutputTokens,
	}
	if spent.UnpricedCalls == 0 {
		u.EstimatedUSD = &spent.CostUSD
	}
	return u
}

func formatLimit(usd float64) string {
	amount := strconv.FormatFloat(usd, 'f', -1, 64)
	_, fraction, _ := strings.Cut(amount, ".")
	if len(fraction) < 2 {
		return fmt.Sprintf("%.2f", usd)
	}
	return amount
}
