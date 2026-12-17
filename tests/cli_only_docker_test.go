package tests

import (
	"os"
	"runtime"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestCLIWithoutWebEndpoints(t *testing.T) {
	options := exportOptions{container: os.Getenv("FC_RUNNER") == "container" ||
		(runtime.GOOS == "darwin" && os.Getenv("FC_RUNNER") == "")}
	run := verifyFixture(t, options, fixtureChange{
		app: "greet", change: "welcome", message: "Welcome people by name",
		model: &exportModel{t: t, criteria: `{"criteria":[{"given":"a name","when":"the user runs greet.sh Alice","then":"the greeting includes Alice","surface":"cli","risk":"medium","source":"stated","quote":"Welcome people by name"}]}`,
			turns: []loopTurn{
				{"shell", `{"service":"tool","command":["sh","/greet.sh","Alice"]}`},
				{"check", `{"evidence_id":"{{ev}}","contains":"Welcome, Alice"}`},
				{"propose", `{"status":"verified","evidence_ids":{{all}},"reasoning":"The greeting names Alice."}`},
			}},
	})
	result := run.result(t)
	if len(result.Criteria) != 1 || result.Criteria[0].Status != contract.StatusVerified {
		t.Fatalf("want a verified command, got %+v", result.Criteria)
	}
}
