package browser

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

func TestTheVendoredAxeIsTheReleasedOne(t *testing.T) {
	sum := sha256.Sum256([]byte(axeSource))
	if got := hex.EncodeToString(sum[:]); got != "29348999450cdf2849a8e70b7912fc2da85a849da39c0d0d5394f51d4a9ed95c" {
		t.Errorf("axe.min.js hash %s does not match axe-core %s as released", got, AxeVersion)
	}
	if !strings.Contains(axeSource[:200], "axe v"+AxeVersion) {
		t.Errorf("axe.min.js does not announce version %s: %q", AxeVersion, axeSource[:200])
	}
}

func TestViolationsReadsAxeOutput(t *testing.T) {
	raw := []any{map[string]any{
		"id": "button-name", "impact": "critical", "help": "Buttons must have discernible text",
		"help_url": "https://dequeuniversity.com/rules/axe/4.14/button-name", "nodes": []any{"form > button"},
	}}
	got, err := violations(raw)
	if err != nil || len(got) != 1 || got[0].ID != "button-name" || got[0].Nodes[0] != "form > button" {
		t.Errorf("violations = %+v, %v", got, err)
	}
	if _, err := violations([]any{map[string]any{"impact": "minor"}}); err == nil {
		t.Error("a violation with no rule ID is an error")
	}
	if _, err := violations("not a list"); err == nil {
		t.Error("an answer that is not a list is an error")
	}
}

func TestAnUncaughtErrorKeepsItsName(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: %w", playwright.ErrPlaywright, &playwright.Error{Name: "TypeError", Message: "x is null"}), "uncaught TypeError: x is null"},
		{fmt.Errorf("%w: %w", playwright.ErrPlaywright, &playwright.Error{Message: "thrown string"}), "uncaught: thrown string"},
		{errors.New("plain"), "uncaught: plain"},
	} {
		if got := uncaught(c.err); got != c.want {
			t.Errorf("uncaught(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}
