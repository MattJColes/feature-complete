package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

func TestGreetChangesUsePinnedShellImage(t *testing.T) {
	// Validate the actual patched trees without pulling images or running
	// fixture code. The Docker cases below check commands and transcripts.
	pinned := regexp.MustCompile(`^FROM busybox:[^@ ]+@sha256:[0-9a-f]{64}$`)
	for _, name := range []string{"welcome", "worker"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			copyTree(t, sandboxtest.AppDir(t, "greet"), dir)
			gitRun(t, dir, "apply", filepath.Join(sandboxtest.AppDir(t, "greet-changes"), name, "change.diff"))
			data, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
			if err != nil {
				t.Fatal(err)
			}
			base, _, _ := strings.Cut(string(data), "\n")
			if !pinned.MatchString(base) {
				t.Errorf("want a pinned BusyBox image for the shell fixture, got %q", base)
			}
			if !strings.Contains(string(data), "\nUSER 65532:65532\n") {
				t.Error("missing numeric fixture user 65532:65532")
			}
		})
	}
}

func TestCLIWithoutWebEndpoints(t *testing.T) {
	checkGreetPair(t, "welcome", "Welcome people by name")
}

func TestWorkerReportsCompletionDuplicateAndTimeout(t *testing.T) {
	checkGreetPair(t, "worker", "Greet once and report a missing job")
}

func checkGreetPair(t *testing.T, change, message string) {
	t.Helper()
	for _, mode := range []string{"serial", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			m := &exportModel{t: t, byCriterion: map[string][]loopTurn{}}
			var criteria []string
			var expected [][]transcript
			for i, name := range []string{"Alice", "Bob"} {
				id := fmt.Sprintf("ac-%d", i+1)
				steps, want := greetScript(name, change == "worker")
				m.byCriterion[id] = steps
				expected = append(expected, want)
				criteria = append(criteria, fmt.Sprintf(`{"given":"a fresh %s sandbox for %s","when":%q,"then":%q,"expected":{"kind":"transcript","contains":%q},"surface":"cli","risk":"medium","source":"stated","quote":%q}`, change, name, message, want[0].line, want[0].line, message))
			}
			m.criteria = `{"criteria":[` + strings.Join(criteria, ",") + `]}`
			opts := exportOptions{disableSynthesis: true, parallel: mode == "parallel"}
			run := verifyFixture(t, opts, fixtureChange{app: "greet", change: change, message: message, model: m})
			res := run.result(t)
			var idx contract.EvidenceIndex
			readJSON(t, filepath.Join(run.dir, "evidence", "evidence.json"), &idx)
			checkPairIsolation(t, res, idx, opts.parallel)
			if res.Verdict != contract.VerdictVerified || res.Sweep != nil || res.Gate.ExitCode != 0 {
				t.Fatalf("unexpected CLI result: %s, sweep %+v, exit %d", res.Verdict, res.Sweep, res.Gate.ExitCode)
			}
			for i, row := range res.Criteria {
				if row.Status != contract.StatusVerified {
					t.Fatalf("unverified command: %+v", row)
				}
				checkTranscripts(t, run, idx, row, expected[i]...)
			}
		})
	}
}

func greetScript(name string, worker bool) ([]loopTurn, []transcript) {
	var steps []loopTurn
	var want []transcript
	command := func(argv, line string, exit int) {
		steps = append(steps, loopTurn{"shell", `{"service":"tool","command":[` + argv + `]}`}, loopTurn{"check", fmt.Sprintf(`{"evidence_id":"{{ev}}","contains":%q}`, line)})
		want = append(want, transcript{line, exit})
	}
	if worker {
		const deliver = `"sh","/jobs.sh","deliver"`
		command(deliver, "job 7 completed: Welcome, Alice (effects=1)", 0)
		command(deliver, "job 7 duplicate: Welcome, Alice (effects=1)", 0)
		command(`"sh","/jobs.sh","wait"`, "job 8 timed out", 124)
		// Count effects from the queue volume independently of the worker's reply.
		command(`"wc","-l","/queue/result"`, "1 /queue/result", 0)
	}
	command(fmt.Sprintf(`"sh","/greet.sh",%q`, name), "Welcome, "+name, 0)
	steps = append(steps, loopTurn{"propose", `{"status":"verified","evidence_ids":{{all}},"reasoning":"The commands returned the expected transcripts."}`})
	return steps, want
}

type transcript struct {
	line string
	exit int
}

func checkTranscripts(t *testing.T, run *exportRun, idx contract.EvidenceIndex, row contract.CriterionResult, want ...transcript) {
	t.Helper()
	var transcripts int
	for _, item := range idx.Items {
		if item.CriterionID != row.Criterion.ID || item.Stage != contract.StageExercise || item.Kind == contract.EvidenceCheck {
			continue
		}
		if item.Kind != contract.EvidenceLog || item.Subkind != "transcript" || !slices.Contains(row.EvidenceIDs, item.ID) {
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
