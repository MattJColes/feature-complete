package budget_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPricesFollowTheModelWhateverThePlatformCallsIt(t *testing.T) {
	for _, name := range []string{
		"claude-opus-5-5", "anthropic.claude-opus-5-5", "us.anthropic.claude-opus-5-5",
		"global.anthropic.claude-opus-5-5", "claude-opus-5-5@20260401", "claude-opus-5-5-20260401",
	} {
		p, known := budget.PriceOf(name)
		if !known || p.Input != 4 || p.Output != 20 {
			t.Errorf("PriceOf(%q) = %+v, %v; want 4/20, known", name, p, known)
		}
	}
	// Bedrock model IDs end in an API version, with or without a revision,
	// and may carry a region or global prefix and a date as well.
	for _, name := range []string{
		"anthropic.claude-opus-5-5-v1:0", "us.anthropic.claude-opus-5-5-v1:0",
		"global.anthropic.claude-opus-5-5-v1:0", "eu.anthropic.claude-opus-5-5-20260401-v1:0",
		"anthropic.claude-opus-5-5-v1", "apac.anthropic.claude-opus-5-5-v2:1",
		"arn:aws:bedrock:us-east-1:123456789012:inference-profile/us.anthropic.claude-opus-5-5-v1:0",
	} {
		p, known := budget.PriceOf(name)
		if !known || p.Input != 4 || p.Output != 20 {
			t.Errorf("PriceOf(%q) = %+v, %v; want 4/20, known", name, p, known)
		}
	}
	if p, known := budget.PriceOf("us.anthropic.claude-sonnet-4-6-v1:0"); !known || p.Input != 3 || p.Output != 15 {
		t.Errorf("a Bedrock Sonnet 4.6 = %+v, %v", p, known)
	}
	if p, _ := budget.PriceOf("claude-sonnet-4-6"); p.Input != 3 || p.Output != 15 {
		t.Errorf("claude-sonnet-4-6 = %+v", p)
	}
	if p, _ := budget.PriceOf("claude-fable-5-2"); p.Input != 8 || p.Output != 40 {
		t.Errorf("claude-fable-5-2 = %+v", p)
	}
	if p, _ := budget.PriceOf("claude-fable-5"); p.Input != 10 || p.Output != 50 {
		t.Errorf("claude-fable-5 = %+v", p)
	}
	if p, _ := budget.PriceOf("claude-haiku-5-5"); p.Input != 0.10 || p.Output != 0.50 {
		t.Errorf("claude-haiku-5-5 = %+v", p)
	}
	// A name that only starts like a known one is not that model.
	for _, name := range []string{
		"claude-opus-5-55", "claude-opus-5-5-2026abcd", "claude-opus-5-5-202604011", "claude-opus-5-20260401-5", "gpt-5", "deepseek/deepseek-chat", "",
		"anthropic.claude-opus-5-55-v1:0", "anthropic.claude-opus-5-5-v1:0-extra", "anthropic.claude-opus-5-5v1:0", "anthropic.claude-opus-5-v1:0-5",
	} {
		p, known := budget.PriceOf(name)
		if known || p != (budget.Price{}) {
			t.Errorf("PriceOf(%q) = %+v, %v; want no price, unknown", name, p, known)
		}
	}
}

// OpenRouter names a Claude model with a vendor prefix and dots in its
// version. It is still that model, at that price.
func TestPricesMatchOpenRouterNamesForClaude(t *testing.T) {
	for _, tc := range []struct {
		name          string
		input, output float64
		known         bool
	}{
		{"anthropic/claude-sonnet-5.5", 2, 10, true},
		{"anthropic/claude-opus-5.5", 4, 20, true},
		{"anthropic/claude-haiku-4.5", 1, 5, true},
		{"anthropic/claude-sonnet-5", 2, 10, true},
		{"anthropic/claude-sonnet-4.6", 3, 15, true},
		{"claude-sonnet-5.5", 2, 10, true},
		{"anthropic/claude-sonnet-5.55", 0, 0, false},
		{"anthropic/claude-3.5-sonnet", 0, 0, false},
		{"deepseek/deepseek-v4.1-flash", 0, 0, false},
		{"deepseek/deepseek-chat", 0, 0, false},
		{"anthropic/", 0, 0, false},
		{"anthropic/gpt-5", 0, 0, false},
	} {
		p, known := budget.PriceOf(tc.name)
		if known != tc.known || p.Input != tc.input || p.Output != tc.output {
			t.Errorf("PriceOf(%q) = %+v, %v; want %v/%v, %v", tc.name, p, known, tc.input, tc.output, tc.known)
		}
	}
}

// When the provider reports what a call cost, the budget counts that, not
// the price table: an unknown model is not charged the highest list price.
func TestCostUsesTheProvidersReportedCost(t *testing.T) {
	u := budget.Cost("deepseek/deepseek-v4.1-flash", model.Usage{
		Calls:       42,
		InputTokens: 491_196, OutputTokens: 44_062, CostUSD: 0.0397, CostReported: true,
	})
	if !near(u.CostUSD, 0.0397) || u.InputTokens != 491_196 || u.OutputTokens != 44_062 || u.ModelCalls != 42 {
		t.Errorf("Cost = %+v, want the reported $0.0397", u)
	}
	// A reported cost of nothing is still a report.
	if u := budget.Cost("deepseek/deepseek-v4.1-flash", model.Usage{Calls: 1, InputTokens: 10, CostReported: true}); u.CostUSD != 0 {
		t.Errorf("a reported zero cost became %v", u.CostUSD)
	}
	if u := budget.Cost("deepseek/deepseek-v4.1-flash", model.Usage{Calls: 1, InputTokens: 10, CostReported: true}); u.UnpricedCalls != 0 {
		t.Errorf("a reported cost left %d calls unpriced", u.UnpricedCalls)
	}
	// Without a report the table still applies.
	if u := budget.Cost("anthropic/claude-sonnet-5.5", model.Usage{Calls: 1, InputTokens: 1_000_000, CostUSD: 0.01}); !near(u.CostUSD, 2) || u.UnpricedCalls != 0 {
		t.Errorf("an unreported cost = %+v, want the table's 2", u)
	}
}

// A model with no price and no reported cost is not given an invented
// one. Its tokens and calls are counted, its spend is not, and the calls
// are marked unpriced so the run can say max_usd cannot be enforced.
func TestCostLeavesAnUnknownModelUnpriced(t *testing.T) {
	u := budget.Cost("gpt-5", model.Usage{Calls: 3, InputTokens: 1_000_000, OutputTokens: 200_000, CacheReadTokens: 5})
	want := runtime.Usage{InputTokens: 1_000_005, OutputTokens: 200_000, ModelCalls: 3, UnpricedCalls: 3}
	if u != want {
		t.Errorf("Cost = %+v, want %+v", u, want)
	}
	if u := budget.Cost("claude-opus-5-5", model.Usage{Calls: 1, InputTokens: 1}); u.UnpricedCalls != 0 {
		t.Errorf("a known model left %d calls unpriced", u.UnpricedCalls)
	}
}

func TestUnpricedWarningSaysMaxUSDCannotBeEnforced(t *testing.T) {
	if msg := budget.UnpricedWarning(runtime.Usage{CostUSD: 1, ModelCalls: 4}); msg != "" {
		t.Errorf("a fully priced run warned %q", msg)
	}
	msg := budget.UnpricedWarning(runtime.Usage{ModelCalls: 4, UnpricedCalls: 1})
	for _, want := range []string{"no known price", "budget.max_usd", "budget.max_minutes", "budget.max_turns", "estimated_usd"} {
		if !strings.Contains(msg, want) {
			t.Errorf("warning %q does not mention %q", msg, want)
		}
	}
}

func TestCostEstimatesSpendFromTokens(t *testing.T) {
	u := budget.Cost("claude-opus-5-5", model.Usage{
		Calls:       3,
		InputTokens: 1_000_000, OutputTokens: 500_000, CacheReadTokens: 2_000_000, CacheWriteTokens: 1_000_000,
	})
	// 4 + 10 + 2*0.4 + 5
	if !near(u.CostUSD, 19.8) || u.InputTokens != 4_000_000 || u.OutputTokens != 500_000 || u.ModelCalls != 3 {
		t.Errorf("Cost = %+v", u)
	}
	if u := budget.Cost("claude-opus-5-5", model.Usage{}); u != (runtime.Usage{}) {
		t.Errorf("no usage costs %+v", u)
	}
}

func TestOfPrefersTheRequestThenTheManifest(t *testing.T) {
	req := contract.Request{Budget: &contract.Budget{MaxMinutes: 10, MaxUSD: 1.5, MaxTurns: 5}}
	if b := budget.Of(req); b.MaxMinutes != 10 || b.MaxUSD != 1.5 {
		t.Errorf("from the request: %+v", b)
	}
	mins, usd := 7, 0.25
	req = contract.Request{Manifest: contract.Manifest{Budget: &contract.BudgetConfig{MaxMinutes: &mins, MaxUSD: &usd}}}
	if b := budget.Of(req); b.MaxMinutes != 7 || b.MaxUSD != 0.25 {
		t.Errorf("from the manifest: %+v", b)
	}
	if b := budget.Of(contract.Request{}); b.MaxMinutes != contract.DefaultMaxMinutes || b.MaxUSD != contract.DefaultMaxUSD {
		t.Errorf("defaults: %+v", b)
	}
}

func TestCheckStopsAtEitherLimit(t *testing.T) {
	b := budget.Budget{MaxMinutes: 25, MaxUSD: 5}
	used, stop := b.Check(24.5, runtime.Usage{CostUSD: 4.99})
	if stop != "" || used.Exhausted != nil || used.MinutesUsed != 24.5 || used.USDUsed != 4.99 {
		t.Errorf("under both: %+v, %q", used, stop)
	}
	used, stop = b.Check(3, runtime.Usage{CostUSD: 5})
	if stop == "" || used.Exhausted == nil || !*used.Exhausted {
		t.Errorf("at max_usd: %+v, %q", used, stop)
	}
	if want := "the run reached its estimated model spend limit of $5.00 (budget.max_usd)"; stop != want {
		t.Errorf("money message %q, want %q", stop, want)
	}
	_, stop = b.Check(25, runtime.Usage{})
	if want := "the run reached its time limit of 25 minutes (budget.max_minutes)"; stop != want {
		t.Errorf("time message %q, want %q", stop, want)
	}
	if _, stop := (budget.Budget{}).Check(1e6, runtime.Usage{CostUSD: 1e6}); stop != "" {
		t.Errorf("a zero budget has no limit, got %q", stop)
	}
}

// Spend on priced calls still counts against max_usd when other calls had
// no price: what is known to be spent is a floor.
func TestCheckCountsPricedSpendWhenSomeCallsAreUnpriced(t *testing.T) {
	b := budget.Budget{MaxMinutes: 25, MaxUSD: 5}
	used, stop := b.Check(1, runtime.Usage{CostUSD: 0.5, ModelCalls: 9, UnpricedCalls: 8})
	if stop != "" || used.USDUsed != 0.5 {
		t.Errorf("under: %+v, %q", used, stop)
	}
	if _, stop := b.Check(1, runtime.Usage{CostUSD: 5, ModelCalls: 9, UnpricedCalls: 8}); stop == "" {
		t.Error("priced spend at max_usd did not stop the run")
	}
	if _, stop := b.Check(25, runtime.Usage{ModelCalls: 9, UnpricedCalls: 9}); stop == "" {
		t.Error("an unpriced run was not stopped by max_minutes")
	}
}

// A run with unpriced calls has no honest dollar figure, so the result
// leaves estimated_usd out rather than under-report it. Tokens and calls
// are still recorded.
func TestResultUsageLeavesOutTheCostWhenACallWasUnpriced(t *testing.T) {
	u := budget.ResultUsage(time.Minute, runtime.Usage{InputTokens: 10, OutputTokens: 4, CostUSD: 0.25, ModelCalls: 2, UnpricedCalls: 1})
	if u.EstimatedUSD != nil {
		t.Errorf("estimated_usd = %v, want it left out", *u.EstimatedUSD)
	}
	if *u.ModelCalls != 2 || *u.InputTokens != 10 || *u.OutputTokens != 4 {
		t.Errorf("ResultUsage = %+v", u)
	}
}

func TestResultUsageRecordsSpendForTheOperator(t *testing.T) {
	u := budget.ResultUsage(90*time.Second, runtime.Usage{InputTokens: 10, OutputTokens: 4, CostUSD: 0.25, ModelCalls: 2})
	if u.Minutes == nil || *u.Minutes != 1.5 || *u.ModelCalls != 2 || *u.InputTokens != 10 || *u.OutputTokens != 4 || *u.EstimatedUSD != 0.25 {
		t.Errorf("ResultUsage = %+v", u)
	}
}

func TestSpendLimitWarningPreservesFractionalCents(t *testing.T) {
	for limit, want := range map[float64]string{0.001: "$0.001", 1.235: "$1.235", 0.1: "$0.10"} {
		_, stop := (budget.Budget{MaxUSD: limit}).Check(0, runtime.Usage{CostUSD: limit})
		if !strings.Contains(stop, want+" (budget.max_usd)") {
			t.Errorf("limit %v: got %q, want %s", limit, stop, want)
		}
	}
}
