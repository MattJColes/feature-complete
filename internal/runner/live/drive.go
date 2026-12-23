package live

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Drive keeps the browser inside the closed network for one local viewer.
func (s *Stages) Drive(ctx context.Context, role string, in io.Reader, out io.Writer) (err error) {
	if s.o.Request.Manifest.CLIOnly() {
		return errors.New("drive needs a web app")
	}
	s.o.Headed = true
	sess, err := s.Boot(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sess.Close(context.WithoutCancel(ctx))) }()
	app := sess.(*session)
	state := app.states[role]
	if role != "" && state == nil {
		return fmt.Errorf("drive: no login for role %q", role)
	}
	if err := app.br.Drive(ctx, app.base, state); err != nil {
		return err
	}
	return app.sb.RelayViewer(ctx, in, out)
}
