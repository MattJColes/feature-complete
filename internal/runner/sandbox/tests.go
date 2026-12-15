package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// maxTestOutput caps how much of a test run's output is kept. A default to
// tune, not a measured limit.
const maxTestOutput = 16 << 20

// removeTimeout bounds removing a test container after its run timed out.
const removeTimeout = 30 * time.Second

// TestRun is one run of tests.command.
type TestRun struct {
	// Output is the run's output, stdout and stderr together.
	Output []byte
	// Exit is the command's exit code, or -1 when it did not finish.
	Exit     int
	TimedOut bool
	// Truncated is true when the output ran past the cap and its end was
	// dropped.
	Truncated bool
}

// Test runs tests.command in the sandbox with extra arguments appended, and
// returns all of its output up to a cap. The command runs on the frozen
// model, so a run container is hardened like the app's and sits on the
// internal network. A run past timeout is stopped, and its container
// removed; an exec run cannot be stopped inside the app's container.
func (s *Sandbox) Test(ctx context.Context, extra []string, timeout time.Duration) (TestRun, error) {
	if s.plan.tests == nil {
		return TestRun{}, errors.New("run the tests: the manifest has no tests.command")
	}
	c := *s.plan.tests
	c.Args = append(slices.Clone(c.Args), extra...)
	s.testRuns++
	name := fmt.Sprintf("%s-tests-%d", s.project, s.testRuns)
	args := s.inContainer(c)
	if c.Sub == "run" {
		args = s.inContainer(Command{Sub: c.Sub, Flags: append([]string{"--name", name}, c.Flags...), Service: c.Service, Args: c.Args})
	}
	fmt.Fprintf(s.opts.Log, "fc-sandbox: %s: docker %s\n", StepTests, firstWords(args))
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, truncated, exit, err := s.docker.capture(runCtx, maxTestOutput, args...)
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		if c.Sub == "run" {
			rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
			defer cancel()
			if _, err := s.docker.output(rmCtx, "rm", "-f", name); err != nil {
				return TestRun{}, fmt.Errorf("remove the test container after its timeout: %w", err)
			}
		}
		return TestRun{Output: out, Exit: -1, TimedOut: true, Truncated: truncated}, nil
	}
	if err != nil {
		return TestRun{}, fmt.Errorf("run the tests: %w", err)
	}
	return TestRun{Output: out, Exit: exit, Truncated: truncated}, nil
}

// capped keeps the first max bytes written to it and drops the rest.
type capped struct {
	max       int
	buf       bytes.Buffer
	truncated bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); room < len(p) {
		c.truncated = true
		c.buf.Write(p[:max(room, 0)])
		return len(p), nil
	}
	c.buf.Write(p)
	return len(p), nil
}
