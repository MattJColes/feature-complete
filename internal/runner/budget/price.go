package budget

import (
	"regexp"
	"strings"

	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Price is a model's list price in US dollars per million tokens.
type Price struct {
	Input, Output float64
}

// Cache tokens are priced from the input price: a read at a tenth of it, a
// write at a quarter more. Providers differ, so this is an estimate.
const (
	cacheReadShare  = 0.1
	cacheWriteShare = 1.25
)

// prices are list prices from Anthropic's first-party API, as published in
// November 2026. They are defaults to tune: Bedrock and Vertex price Claude
// separately, and a contract may differ. The figure only drives the budget;
// it is never posted.
func prices() map[string]Price {
	return map[string]Price{
		"claude-fable-5-2":  {8, 40},
		"claude-fable-5-1":  {10, 50},
		"claude-fable-5":    {10, 50},
		"claude-mythos-5-2": {8, 40},
		"claude-mythos-5-1": {10, 50},
		"claude-mythos-5":   {10, 50},
		"claude-opus-5-5":   {4, 20},
		"claude-opus-5":     {5, 25},
		"claude-opus-4-8":   {5, 25},
		"claude-opus-4-7":   {5, 25},
		"claude-opus-4-6":   {5, 25},
		"claude-sonnet-5-5": {2, 10},
		"claude-sonnet-5":   {2, 10},
		"claude-sonnet-4-6": {3, 15},
		"claude-haiku-5-5":  {0.10, 0.50},
		"claude-haiku-4-5":  {1, 5},
	}
}

// datedSuffix is the snapshot date a platform may add to a model's name.
var datedSuffix = regexp.MustCompile(`[-@][0-9]{8}$`)

// bedrockVersion is the API version that ends a Bedrock model ID, such as
// -v1:0, or -v1 with no revision.
var bedrockVersion = regexp.MustCompile(`-v[0-9]+(:[0-9]+)?$`)

// PriceOf returns the price of the named model and whether the table knows
// it. A model it does not know has no price, not an invented one. Platform names are matched to the model they serve: a Bedrock prefix
// such as us.anthropic. is dropped with anything before it, a Bedrock API
// version such as -v1:0 is ignored, and so is a date after - or @. A
// Claude model named the OpenRouter way, such as anthropic/claude-sonnet-5.5,
// loses its vendor prefix and has the dots in its version read as dashes.
func PriceOf(name string) (Price, bool) {
	if i := strings.LastIndex(name, "anthropic."); i >= 0 {
		name = name[i+len("anthropic."):]
	}
	if _, rest, ok := strings.Cut(name, "/"); ok && strings.HasPrefix(rest, "claude-") {
		name = rest
	}
	if strings.HasPrefix(name, "claude-") {
		name = strings.ReplaceAll(name, ".", "-")
	}
	name = bedrockVersion.ReplaceAllString(name, "")
	if p, ok := prices()[datedSuffix.ReplaceAllString(name, "")]; ok {
		return p, true
	}
	return Price{}, false
}

// Cost turns one step's token use into recorded spend. It is what the
// provider reported, when it reported it; otherwise it is priced from the
// table for the model that answered. A model the table does not know is
// not given a made-up price: its tokens and calls are counted, its calls
// are marked unpriced, and it adds nothing to the spend.
func Cost(name string, u model.Usage) runtime.Usage {
	out := runtime.Usage{
		InputTokens:   u.InputTokens + u.CacheReadTokens + u.CacheWriteTokens,
		OutputTokens:  u.OutputTokens,
		CostUSD:       u.CostUSD,
		ModelCalls:    u.Calls,
		UnpricedCalls: u.Missing,
	}
	if u.CostReported {
		return out
	}
	p, known := PriceOf(name)
	if !known {
		out.CostUSD, out.UnpricedCalls = 0, u.Calls
		return out
	}
	out.CostUSD = (float64(u.InputTokens)*p.Input +
		float64(u.OutputTokens)*p.Output +
		float64(u.CacheReadTokens)*p.Input*cacheReadShare +
		float64(u.CacheWriteTokens)*p.Input*cacheWriteShare) / 1e6
	return out
}
