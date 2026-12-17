package sandbox

import (
	"context"
	"errors"

	"github.com/MattJColes/feature-complete/internal/runner/auth"
)

// Token returns a role's session from the sandbox setup or the gateway.
func (s *Sandbox) Token(role string) string { return s.tokens[role] }

func (s *Sandbox) loadSessions(ctx context.Context, cmd Command) error {
	raw, err := s.docker.output(ctx, s.inContainer(cmd)...)
	if err != nil {
		return &BootError{Step: "login", ExitCode: -1, Err: errors.New("session command failed, output withheld")}
	}
	var roles []string
	for _, u := range s.opts.Manifest.Auth.Users {
		roles = append(roles, u.Role)
	}
	s.tokens, err = auth.ParseSessions([]byte(raw), roles)
	if err != nil {
		return &BootError{Step: "login", ExitCode: -1, Err: err}
	}
	return nil
}
