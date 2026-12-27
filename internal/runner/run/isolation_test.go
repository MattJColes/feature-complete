package run_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/runtime/dbos"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
)

type isolatedStages struct {
	*fake
	apps      []*isolatedApp
	failAt    int
	duplicate string
}

func (s *isolatedStages) Intent(ctx context.Context, events intent.Emitter) (intent.Outcome, error) {
	out, err := s.fake.Intent(ctx, events)
	// Filtering an unsupported surface can leave a gap in author-supplied criteria.
	for i := 1; i < len(out.Criteria); i++ {
		out.Criteria[i].Number++
		out.Criteria[i].ID = fmt.Sprintf("ac-%d", i+2)
	}
	switch s.duplicate {
	case "id":
		out.Criteria[1].ID = out.Criteria[0].ID
	case "number":
		out.Criteria[1].Number = out.Criteria[0].Number
	}
	return out, err
}

func (*isolatedStages) SupportsIsolatedSessions() bool { return true }

func (s *isolatedStages) Boot(context.Context) (run.Session, error) {
	n := len(s.apps) + 1
	if n == s.failAt {
		return nil, fmt.Errorf("boot %d failed", n)
	}
	app := &isolatedApp{fake: &fake{w: s.w, t: s.t, costPerAttempt: s.costPerAttempt, blockTests: s.blockTests}, id: fmt.Sprintf("app-%d", n)}
	s.apps = append(s.apps, app)
	return app, nil
}

type isolatedApp struct {
	*fake
	id     string
	record string
}

func (a *isolatedApp) Epoch() string { return a.id }

func (a *isolatedApp) Attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, n int, epoch string, limit budget.Limit) (agent.AttemptResult, error) {
	if epoch != a.id {
		return agent.AttemptResult{}, fmt.Errorf("wrong sandbox %s for %s", epoch, a.id)
	}
	a.record = c.ID
	return a.fake.Attempt(ctx, rt, c, n, epoch, limit)
}

func (wd *world) exercise(stages run.Stages) (contract.Result, error) {
	r := run.New(run.Deps{Request: wd.req, Stages: stages, Events: wd.stream, Evidence: wd.w, RunnerVersion: "0.1.0-test"})
	return r.Run(wd.t.Context(), runtime.NewMemory(r.Workflows()))
}

func TestSeparateAppsKeepTheSameRecordAndExchangeFilename(t *testing.T) {
	wd := newWorld(t)
	stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 2}}
	wd.req.Manifest.Parallelism = 2
	got, err := wd.exercise(stages)
	if err != nil {
		t.Fatal(err)
	}
	if len(stages.apps) != 2 || len(got.Criteria) != 2 {
		t.Fatalf("got %d apps for %d criteria", len(stages.apps), len(got.Criteria))
	}
	checkIsolatedExchanges(t, wd, stages, got)
}

func checkIsolatedExchanges(t *testing.T, wd *world, stages *isolatedStages, got contract.Result) {
	t.Helper()
	for i, a := range stages.apps {
		id := []string{"ac-1", "ac-3"}[i]
		if !a.closed || a.record != id {
			t.Errorf("%s closed=%v record=%q, want %s", a.id, a.closed, a.record, id)
		}
		c := got.Criteria[i]
		if len(c.EvidenceIDs) != 2 {
			t.Fatalf("missing exchange or its check: %+v", c)
		}
		for n, file := range []string{"exercise/" + id + "/attempt-1/http.json", id + "/a1/t02-c1-check.json"} {
			item, _, err := wd.w.Read(c.EvidenceIDs[n])
			if err != nil || item.Path != file {
				t.Errorf("%s path %s: %v", id, item.Path, err)
			}
		}
	}
}

func TestPartialBootClosesEveryApp(t *testing.T) {
	wd := newWorld(t)
	stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 3}, failAt: 3}
	wd.req.Manifest.Parallelism = 3
	if _, err := wd.exercise(stages); err == nil {
		t.Fatal("lost boot error")
	}
	if len(stages.apps) != 2 || !stages.apps[0].closed || !stages.apps[1].closed {
		t.Fatal("apps left open after boot failure")
	}
}

func TestSharedStagesStaySerial(t *testing.T) {
	wd := newWorld(t)
	app := &fake{t: t, w: wd.w, criteria: 2}
	wd.req.Manifest.Parallelism = 2
	if _, err := wd.exercise(app); err != nil {
		t.Fatal(err)
	}
	if len(app.attempts) != 2 || app.attempts[0] != "ac-1/1@box-1" || app.attempts[1] != "ac-2/1@box-1" {
		t.Fatal(app.attempts)
	}
}

func TestDuplicateCriterionCannotShareAnAttempt(t *testing.T) {
	for _, field := range []string{"id", "number"} {
		t.Run(field, func(t *testing.T) {
			wd := newWorld(t)
			stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 2}, duplicate: field}
			wd.req.Manifest.Parallelism = 2
			if _, err := wd.exercise(stages); err == nil || !strings.Contains(err.Error(), "duplicate criterion") || len(stages.apps) != 0 {
				t.Fatalf("booted %d apps, error %v", len(stages.apps), err)
			}
		})
	}
}

type blockingStages struct {
	*isolatedStages
	release chan struct{}
	cancel  context.CancelFunc
}

func (s *blockingStages) Boot(ctx context.Context) (run.Session, error) {
	app, err := s.isolatedStages.Boot(ctx)
	if err != nil {
		return nil, err
	}
	return &blockingApp{Session: app, release: s.release, cancel: s.cancel}, nil
}

type blockingApp struct {
	run.Session
	release chan struct{}
	cancel  context.CancelFunc
}

func (a *blockingApp) Attempt(ctx context.Context, rt runtime.Runtime, c contract.Criterion, n int, epoch string, limit budget.Limit) (agent.AttemptResult, error) {
	switch c.ID {
	case "ac-1":
		select {
		case <-a.release:
		case <-ctx.Done():
			return agent.AttemptResult{}, ctx.Err()
		case <-time.After(3 * time.Second):
			return agent.AttemptResult{}, fmt.Errorf("second app did not start")
		}
	case "ac-3":
		if a.cancel != nil {
			a.cancel()
			return agent.AttemptResult{}, ctx.Err()
		}
		defer close(a.release)
	default:
		return agent.AttemptResult{}, fmt.Errorf("started %s after the budget ran out", c.ID)
	}
	return a.Session.Attempt(ctx, rt, c, n, epoch, limit)
}

func TestParallelCriteriaShareBudgetAndReportInOrder(t *testing.T) {
	wd := newWorld(t)
	stages := &blockingStages{isolatedStages: &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 3, costPerAttempt: 0.55}}, release: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	wd.req.Manifest.Parallelism = 2
	r := run.New(run.Deps{Request: wd.req, Stages: stages, Events: wd.stream, Evidence: wd.w, RunnerVersion: "0.1.0-test"})
	rt, err := dbos.New(ctx, dbos.Options{StateDir: t.TempDir(), Version: "0.1.0-test+contract.1"}, r.Workflows())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rt.Close(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	got, err := r.Run(ctx, rt)
	if err != nil {
		t.Fatal(err)
	}
	if len(stages.apps) != 2 || len(got.Criteria) != 3 {
		t.Fatalf("got %d apps for %d criteria", len(stages.apps), len(got.Criteria))
	}
	checkIsolatedExchanges(t, wd, stages.isolatedStages, got)
	// Intent and sweep cost $0.06 together, plus two $0.55 attempts.
	if got.Usage == nil || got.Usage.EstimatedUSD == nil || math.Abs(*got.Usage.EstimatedUSD-1.16) > 1e-9 || got.Usage.ModelCalls == nil || *got.Usage.ModelCalls != 5 {
		t.Fatalf("unexpected spend: %+v", got.Usage)
	}
	if !slices.ContainsFunc(got.Warnings, func(w contract.Warning) bool {
		return w.Code == "budget_exhausted" && strings.Contains(w.Message, "max_usd") && strings.Contains(w.Message, "ac-4")
	}) {
		t.Errorf("missing spend warning: %+v", got.Warnings)
	}
	for i, id := range []string{"ac-1", "ac-3", "ac-4"} {
		c := got.Criteria[i]
		if c.Criterion.ID != id || i < 2 && c.Status != contract.StatusVerified || i == 2 && c.ReasonCode != "not_attempted" {
			t.Errorf("criterion %d: %+v", i, c)
		}
	}
}

func TestCancellationDrainsBothApps(t *testing.T) {
	wd := newWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stages := &blockingStages{isolatedStages: &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 3}}, release: make(chan struct{}), cancel: cancel}
	wd.req.Manifest.Parallelism = 2
	r := run.New(run.Deps{Request: wd.req, Stages: stages, Events: wd.stream, Evidence: wd.w, RunnerVersion: "0.1.0-test"})
	if _, err := r.Run(ctx, runtime.NewMemory(r.Workflows())); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if len(stages.apps) != 2 || !stages.apps[0].closed || !stages.apps[1].closed {
		t.Fatal("cancelled run left apps open")
	}
}

type failSecondLaunch struct {
	runtime.Runtime
	drained bool
}

func (r *failSecondLaunch) ChildRun(ctx context.Context, suffix string, input []byte) (runtime.ChildResult, error) {
	if suffix == "c/3/a/1" {
		return nil, errors.New("second launch failed")
	}
	wait, err := r.Runtime.ChildRun(ctx, suffix, input)
	if err != nil {
		return nil, err
	}
	return func() ([]byte, error) {
		out, err := wait()
		r.drained = true
		return out, err
	}, nil
}

func TestPartialBatchDrainsStartedChild(t *testing.T) {
	wd := newWorld(t)
	stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 2}}
	wd.req.Manifest.Parallelism = 2
	r := run.New(run.Deps{Request: wd.req, Stages: stages, Events: wd.stream, Evidence: wd.w, RunnerVersion: "0.1.0-test"})
	rt := &failSecondLaunch{Runtime: runtime.NewMemory(r.Workflows())}
	_, err := r.Run(t.Context(), rt)
	if err == nil || !strings.Contains(err.Error(), "second launch failed") || !rt.drained {
		t.Fatalf("drained=%v err=%v", rt.drained, err)
	}
	events := kinds(wd.eventList())
	want := []string{"evidence_recorded", "attempt_finished", "stage_finished:exercise:failed"}
	if len(events) < len(want) || !slices.Equal(events[len(events)-len(want):], want) {
		t.Errorf("expected the completed attempt before the failed stage, got %v", events)
	}
}

func TestManifestDefaultsToOneApp(t *testing.T) {
	wd := newWorld(t)
	stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 2}}
	if _, err := wd.exercise(stages); err != nil {
		t.Fatal(err)
	}
	if len(stages.apps) != 1 || len(stages.apps[0].attempts) != 2 {
		t.Fatalf("expected one app for two criteria, got %+v", stages.apps)
	}
}
