package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// SelfContainerEnv names the container fc-runner runs in, when it runs in
// one. Whoever starts that container sets it: fcx in container mode, or the
// CI job that runs the release image.
const SelfContainerEnv = "FC_SELF_CONTAINER"

// selfContainer is the container to join to the run network: self when the
// caller set it, else FC_SELF_CONTAINER from environ. Empty means fc-runner
// runs on the host, which reaches the run network without joining it.
func selfContainer(self string, environ []string) string {
	if self != "" {
		return self
	}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok && k == SelfContainerEnv {
			return v
		}
	}
	return ""
}

// join connects fc-runner's own container to network, so the runner can
// dial the app and the browser at their addresses there. A runner on the
// host joins nothing. The container publishes no port, so joining gives the
// app nothing to connect to.
func (s *Sandbox) join(ctx context.Context, network string) error {
	if s.opts.Self == "" {
		return nil
	}
	if _, err := s.docker.output(ctx, "network", "connect", network, s.opts.Self); err != nil {
		return &UnavailableError{Err: fmt.Errorf("connect fc-runner's container %s to %s: %w", s.opts.Self, network, err)}
	}
	s.joined = append(s.joined, network)
	return nil
}

// leave disconnects fc-runner's container from every network it joined.
// Docker will not remove a network a container is still on. What could not
// be left stays listed, so a second Close tries it again.
func (s *Sandbox) leave(ctx context.Context) error {
	var errs []error
	var kept []string
	for _, n := range s.joined {
		if _, err := s.docker.output(ctx, "network", "disconnect", "--force", n, s.opts.Self); err != nil {
			errs = append(errs, err)
			kept = append(kept, n)
		}
	}
	s.joined = kept
	return errors.Join(errs...)
}
