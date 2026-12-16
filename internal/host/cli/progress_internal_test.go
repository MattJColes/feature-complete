package cli

import (
	"bytes"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestProgressHumanisesOnlyTheReasonCode(t *testing.T) {
	for name, c := range map[string]struct{ reason, want string }{
		"a bare code": {"no_tests_command", "fcx: test_audit skipped (no tests command)\n"},
		"a code with detail": {
			"no_model_credentials: set ANTHROPIC_API_KEY",
			"fcx: test_audit skipped (no model credentials: set ANTHROPIC_API_KEY)\n",
		},
		"free text": {
			"anthropic needs an API key: set ANTHROPIC_API_KEY",
			"fcx: test_audit skipped (anthropic needs an API key: set ANTHROPIC_API_KEY)\n",
		},
		"a name alone": {"ANTHROPIC_API_KEY", "fcx: test_audit skipped (ANTHROPIC_API_KEY)\n"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			progress(&out)(contract.Event{Data: &contract.StageFinished{
				Stage: contract.StageTestAudit, Outcome: "skipped", Reason: c.reason,
			}})
			if got := out.String(); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
