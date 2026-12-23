package run_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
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
	app := &isolatedApp{fake: &fake{w: s.w, t: s.t}, id: fmt.Sprintf("app-%d", n)}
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

func (wd *world) exercise(stages run.Stages, parallelism int) (contract.Result, error) {
	r := run.New(run.Deps{Request: wd.req, Stages: stages, Events: wd.stream, Evidence: wd.w, RunnerVersion: "0.1.0-test", Parallelism: parallelism})
	return r.Run(wd.t.Context(), runtime.NewMemory(r.Workflows()))
}

func TestSeparateAppsKeepTheSameRecordAndExchangeFilename(t *testing.T) {
	wd := newWorld(t)
	stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 2}}
	got, err := wd.exercise(stages, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(stages.apps) != 2 || len(got.Criteria) != 2 {
		t.Fatalf("got %d apps for %d criteria", len(stages.apps), len(got.Criteria))
	}
	for i, a := range stages.apps {
		id := []string{"ac-1", "ac-3"}[i]
		if !a.closed || a.record != id {
			t.Errorf("%s closed=%v record=%q, want %s", a.id, a.closed, a.record, id)
		}
		c := got.Criteria[i]
		if len(c.EvidenceIDs) != 1 {
			t.Fatalf("missing exchange: %+v", c)
		}
		item, _, err := wd.w.Read(c.EvidenceIDs[0])
		if err != nil || item.Path != "exercise/"+id+"/attempt-1/http.json" {
			t.Errorf("%s path %s: %v", id, item.Path, err)
		}
	}
}

func TestPartialBootClosesEveryApp(t *testing.T) {
	wd := newWorld(t)
	stages := &isolatedStages{fake: &fake{t: t, w: wd.w, criteria: 3}, failAt: 3}
	if _, err := wd.exercise(stages, 3); err == nil {
		t.Fatal("lost boot error")
	}
	if len(stages.apps) != 2 || !stages.apps[0].closed || !stages.apps[1].closed {
		t.Fatal("apps left open after boot failure")
	}
}

func TestSharedStagesStaySerial(t *testing.T) {
	wd := newWorld(t)
	app := &fake{t: t, w: wd.w, criteria: 2}
	if _, err := wd.exercise(app, 2); err != nil {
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
			if _, err := wd.exercise(stages, 2); err == nil || !strings.Contains(err.Error(), "duplicate criterion") || len(stages.apps) != 0 {
				t.Fatalf("booted %d apps, error %v", len(stages.apps), err)
			}
		})
	}
}
