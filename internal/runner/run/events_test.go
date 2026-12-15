package run_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/run"
)

const runKey = "fc/1/local/0123456789ab/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253/abcdef012345"

func TestTheStreamWritesOneValidEventPerLineInOrder(t *testing.T) {
	var out bytes.Buffer
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.FixedZone("AEDT", 11*3600))
	s := run.NewStream(&out, runKey, func() time.Time { return at })
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := s.Emit(t.Context(), &contract.StageStarted{Stage: contract.StageExercise}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := s.Emit(t.Context(), &contract.RunFinished{Verdict: contract.VerdictVerified, ResultPath: "run-result.json"}); err != nil {
		t.Fatal(err)
	}

	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(&out)
	var seq int64
	for ; sc.Scan(); seq++ {
		if err := v.Validate(contract.KindEvent, sc.Bytes()); err != nil {
			t.Fatalf("line %d: %v\n%s", seq, err, sc.Bytes())
		}
		var e contract.Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e.Seq != seq || e.RunKey != runKey || e.ContractVersion != contract.Version || !e.TS.Equal(at) || e.TS.Location() != time.UTC {
			t.Errorf("line %d: %+v", seq, e)
		}
	}
	if seq != 21 {
		t.Errorf("%d lines, want 21", seq)
	}
	if s.Seq() != 21 {
		t.Errorf("Seq = %d, want the next one, 21", s.Seq())
	}
}

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errors.New("pipe closed") }

func TestAStreamThatCannotWriteSaysSo(t *testing.T) {
	s := run.NewStream(failing{}, runKey, time.Now)
	if err := s.Emit(t.Context(), &contract.StageStarted{Stage: contract.StageBoot}); err == nil {
		t.Fatal("a failed write is an error")
	}
	// The failed event used its number, so fcx sees a gap, not a reuse.
	if s.Seq() != 1 {
		t.Errorf("Seq = %d after a failed write, want 1", s.Seq())
	}
}
