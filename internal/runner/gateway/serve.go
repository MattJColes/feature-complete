package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// ServeOptions configure the gateway process.
type ServeOptions struct {
	// Listen is the address, such as :3128.
	Listen string
	// CADir is the folder, a volume the app's services mount read-only,
	// that the CA certificate is written to.
	CADir string
	// Token guards the control path.
	Token string
	// Ready, if set, gets the listening address once the CA certificate is
	// written and the gateway accepts calls.
	Ready chan<- string
	Log   io.Writer
}

// Serve makes the CA, writes its certificate, then serves until ctx ends.
func Serve(ctx context.Context, o ServeOptions) error {
	if o.Log == nil {
		o.Log = io.Discard
	}
	srv, err := New(o.Token)
	if err != nil {
		return err
	}
	if err := srv.WriteCA(o.CADir); err != nil {
		return err
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", o.Listen)
	if err != nil {
		return fmt.Errorf("gateway: listen on %s: %w", o.Listen, err)
	}
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 30 * time.Second}
	fmt.Fprintf(o.Log, "fc-gateway: listening on %s\n", ln.Addr())
	if o.Ready != nil {
		o.Ready <- ln.Addr().String()
	}
	go func() {
		<-ctx.Done()
		_ = hs.Close()
	}()
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("gateway: serve: %w", err)
	}
	return nil
}
