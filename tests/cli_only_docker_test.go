package tests

import (
	"fmt"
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
	checkTranscripts(t, run, transcript{"Welcome, Alice", 0})
}

type transcript struct {
	line string
	exit int
}

func checkTranscripts(t *testing.T, run *exportRun, want ...transcript) {
	t.Helper()
	result := run.result(t)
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
		if transcripts >= len(want) {
			t.Fatalf("extra transcript: %q", raw)
		}
		expected := want[transcripts]
		if !slices.Contains(strings.Split(text, "\n"), expected.line) || !strings.HasSuffix(text, fmt.Sprintf("\n[exit %d]", expected.exit)) {
			t.Errorf("unexpected transcript: %q", raw)
		}
		transcripts++
	}
	if transcripts != len(want) {
		t.Fatalf("got %d transcripts, want %d", transcripts, len(want))
	}
}

func TestWorkerReportsCompletionDuplicateAndTimeout(t *testing.T) {
	options := exportOptions{container: os.Getenv("FC_RUNNER") == "container" || (runtime.GOOS == "darwin" && os.Getenv("FC_RUNNER") == "")}
	deliver := loopTurn{"shell", `{"service":"tool","command":["sh","/jobs.sh","deliver"]}`}
	run := verifyFixture(t, options, fixtureChange{
		app: "greet", change: "worker", message: "Greet once and report a missing job",
		model: &exportModel{t: t, criteria: `{"criteria":[{"given":"a greeting worker","when":"job 7 arrives twice and job 8 is missing","then":"job 7 completes once and job 8 times out","surface":"cli","risk":"medium","source":"stated","quote":"Greet once and report a missing job"}]}`,
			turns: []loopTurn{
				deliver,
				{"check", `{"evidence_id":"{{ev}}","contains":"job 7 completed: Welcome, Alice (effects=1)"}`},
				deliver,
				{"check", `{"evidence_id":"{{ev}}","contains":"job 7 duplicate: Welcome, Alice (effects=1)"}`},
				{"shell", `{"service":"tool","command":["sh","/jobs.sh","wait"]}`},
				{"check", `{"evidence_id":"{{ev}}","contains":"job 8 timed out"}`},
				{"propose", `{"status":"verified","evidence_ids":{{all}},"reasoning":"One completion, one duplicate and the expected timeout."}`},
			}},
	})
	if got := run.result(t); got.Verdict != contract.VerdictVerified {
		t.Fatalf("worker: %+v", got.Criteria)
	}
	checkTranscripts(t, run, transcript{"job 7 completed: Welcome, Alice (effects=1)", 0}, transcript{"job 7 duplicate: Welcome, Alice (effects=1)", 0}, transcript{"job 8 timed out", 124})
}
