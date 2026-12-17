package sandbox_test

import (
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

func TestABuildOnlySandboxRunsTheTestsWithoutTheApp(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	opts.BuildOnly = true
	sb, err := sandbox.Boot(t.Context(), opts)
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	t.Cleanup(func() {
		if err := sb.Close(t.Context()); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	if strings.Contains(log.String(), "healthy:") || strings.Contains(log.String(), "seed: 2 users") {
		t.Errorf("a build-only boot started the app:\n%s", log)
	}
	if ps, err := sandboxtest.Docker(t, "ps", "-q", "--filter", "label=com.docker.compose.project="+sb.Project()); err != nil || ps != "" {
		t.Errorf("containers running after a build-only boot: %q, %v", ps, err)
	}
	if ps, err := sandboxtest.Docker(t, "ps", "-a", "--format", "{{.Names}}", "--filter", "label=dev.feature-complete.sandbox="+sb.Project()); err != nil || strings.TrimSpace(ps) != sb.Project()+"-gateway" {
		t.Errorf("want only the gateway after a build-only boot, got: %q, %v", ps, err)
	}
	if out, err := sandboxtest.Docker(t, "buildx", "inspect", sb.Project()); err == nil {
		t.Errorf("the builder is left after a build-only boot:\n%s", out)
	}

	t.Run("the suite runs and its whole report comes back", func(t *testing.T) {
		run, err := sb.Test(t.Context(), nil, 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		out := string(run.Output)
		if run.Exit != 0 || run.TimedOut || !strings.Contains(out, `"Action":"pass","Package":"invoices","Test":"TestTotalSums"`) {
			t.Fatalf("run = exit %d, timed out %v, output:\n%s", run.Exit, run.TimedOut, out)
		}
		if !strings.HasPrefix(strings.TrimSpace(out), "{") && !strings.Contains(out[:200], `"Action":"start"`) {
			t.Errorf("the output's start was cut: %.300s", out)
		}
	})

	t.Run("extra arguments narrow the run", func(t *testing.T) {
		run, err := sb.Test(t.Context(), []string{"-run", "^TestNothingMatches$"}, 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if run.Exit != 0 || strings.Contains(string(run.Output), "TestTotalSums") {
			t.Fatalf("run = exit %d, output:\n%s", run.Exit, run.Output)
		}
	})

	t.Run("a run over its timeout is stopped and its container removed", func(t *testing.T) {
		run, err := sb.Test(t.Context(), []string{"-count=1", "-run", "^TestTotalSums$"}, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if !run.TimedOut || run.Exit != -1 {
			t.Fatalf("run = exit %d, timed out %v, want stopped at the timeout", run.Exit, run.TimedOut)
		}
		ps, err := sandboxtest.Docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+sb.Project())
		if err != nil || ps != "" {
			t.Errorf("containers left after the timeout: %q, %v", ps, err)
		}
	})
}
