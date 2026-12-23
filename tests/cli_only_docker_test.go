package tests

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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
	if result.Sweep != nil || result.Gate.ExitCode != 0 {
		t.Fatalf("unexpected sweep or exit: %+v, %d", result.Sweep, result.Gate.ExitCode)
	}
	var idx contract.EvidenceIndex
	readJSON(t, filepath.Join(run.dir, "evidence", "evidence.json"), &idx)
	var transcripts int
	for _, item := range idx.Items {
		if item.Stage != contract.StageExercise || item.Kind == contract.EvidenceCheck {
			continue
		}
		if item.Kind != contract.EvidenceLog || item.Subkind != "transcript" || !slices.Contains(result.Criteria[0].EvidenceIDs, item.ID) {
			t.Fatalf("expected a cited CLI transcript, got %+v", item)
		}
		raw, err := os.ReadFile(filepath.Join(run.dir, "evidence", item.Path))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.TrimSpace(string(raw))
		if !strings.Contains(text, "Welcome, Alice") || !strings.HasSuffix(text, "[exit 0]") {
			t.Errorf("unexpected transcript: %q", raw)
		}
		transcripts++
	}
	if transcripts != 1 {
		t.Fatalf("got %d transcripts for one command", transcripts)
	}
}
