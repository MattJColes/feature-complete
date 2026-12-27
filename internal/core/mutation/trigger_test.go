package mutation_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/mutation"
)

func TestShouldRunFollowsTheModeAndTheRiskLevel(t *testing.T) {
	levels := []contract.RiskLevel{
		"", contract.RiskUnknown, contract.RiskLow, contract.RiskMedium, contract.RiskHigh, contract.RiskCritical,
	}
	modes := []string{"", contract.MutationModeOff, contract.MutationModeRisk, contract.MutationModeAlways}
	for _, mode := range modes {
		for _, level := range levels {
			want := mode == contract.MutationModeAlways ||
				(mode != contract.MutationModeOff && (level == contract.RiskHigh || level == contract.RiskCritical))
			t.Run(string(level)+"/"+mode, func(t *testing.T) {
				var cfg *contract.MutationConfig
				if mode != "" {
					cfg = &contract.MutationConfig{Mode: mode}
				}
				var risk *contract.Risk
				if level != "" {
					risk = &contract.Risk{Level: level, Source: contract.RiskSourceNone}
				}
				got, reason := mutation.ShouldRun(cfg, risk)
				if got != want {
					t.Fatalf("ShouldRun = %v (%q), want %v", got, reason, want)
				}
				if reason == "" {
					t.Fatal("every decision gives its reason")
				}
			})
		}
	}
}

func TestASkippedRiskNamesTheLevel(t *testing.T) {
	cases := []struct {
		risk *contract.Risk
		want string
	}{
		{nil, "unknown"},
		{&contract.Risk{Level: contract.RiskMedium}, "medium"},
		{&contract.Risk{Level: "severe"}, "unknown"},
	}
	for _, tc := range cases {
		run, reason := mutation.ShouldRun(nil, tc.risk)
		if run || !strings.Contains(reason, tc.want) {
			t.Errorf("ShouldRun(nil, %+v) = %v, %q; want a skip naming %q", tc.risk, run, reason, tc.want)
		}
	}
}

func TestAnUnknownModeNeverRuns(t *testing.T) {
	run, reason := mutation.ShouldRun(&contract.MutationConfig{Mode: "sometimes"}, &contract.Risk{Level: contract.RiskCritical})
	if run || !strings.Contains(reason, "sometimes") {
		t.Errorf("ShouldRun = %v, %q; want a skip naming the mode", run, reason)
	}
}

func TestLevelOfReadsOnlyKnownLevels(t *testing.T) {
	for _, tc := range []struct {
		risk *contract.Risk
		want contract.RiskLevel
	}{
		{nil, contract.RiskUnknown},
		{&contract.Risk{Level: contract.RiskHigh}, contract.RiskHigh},
		{&contract.Risk{Level: "HIGH"}, contract.RiskUnknown},
		{&contract.Risk{}, contract.RiskUnknown},
	} {
		if got := mutation.LevelOf(tc.risk); got != tc.want {
			t.Errorf("LevelOf(%+v) = %q, want %q", tc.risk, got, tc.want)
		}
	}
}

// A request can omit risk, so its level reads as unknown and the
// default mode runs no mutants.
func TestMissingRiskReadsAsUnknown(t *testing.T) {
	raw, err := os.ReadFile("../../../examples/contract/run-request.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["contract_version"] = contract.Version
	delete(doc, "risk")
	old, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindRequest, old); err != nil {
		t.Fatalf("a request without risk was refused: %v", err)
	}
	var req contract.Request
	if err := json.Unmarshal(old, &req); err != nil {
		t.Fatal(err)
	}
	if got := mutation.LevelOf(req.Risk); got != contract.RiskUnknown {
		t.Fatalf("LevelOf = %q, want unknown", got)
	}
	var cfg *contract.MutationConfig
	if req.Manifest.Tests != nil {
		cfg = req.Manifest.Tests.Mutation
	}
	if run, _ := mutation.ShouldRun(cfg, req.Risk); run {
		t.Fatal("a request without risk ran the mutation check")
	}
}
