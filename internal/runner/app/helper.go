package app

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/runner/gateway"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

// exitUnhealthy is sandbox-health's exit code when the app never answered.
const exitUnhealthy = 1

// errUnhealthy carries exit code 1 out of sandbox-health.
var errUnhealthy = errors.New("unhealthy")

// helperCommands are the hidden commands the sandbox's helper container
// runs: fc-runner is copied into an empty image and started with one of
// these, so the build proxy, the health poll and the gateway need no other
// image.
func helperCommands() []*cobra.Command {
	return []*cobra.Command{proxyCommand(), healthCommand(), gatewayCommand()}
}

// gatewayCommand serves fc-gateway, which answers the app's outside calls
// inside the run network. Its control token comes from the environment, so
// it is in no command line the app could read.
func gatewayCommand() *cobra.Command {
	var listen, caDir string
	cmd := &cobra.Command{
		Use:    "sandbox-gateway",
		Short:  "Serve the gateway that answers the app's outside calls",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token := os.Getenv(gateway.TokenEnv)
			if token == "" {
				return fmt.Errorf("%s is not set: the gateway needs its control token", gateway.TokenEnv)
			}
			return gateway.Serve(cmd.Context(), gateway.ServeOptions{
				Listen: listen, CADir: caDir, Token: token, Log: cmd.OutOrStdout(),
			})
		},
	}
	cmd.Flags().StringVar(&listen, "listen", fmt.Sprintf(":%d", gateway.Port), "address to listen on")
	cmd.Flags().StringVar(&caDir, "ca-dir", "", "folder to write the CA certificate to")
	_ = cmd.MarkFlagRequired("ca-dir")
	return cmd
}

func proxyCommand() *cobra.Command {
	var (
		listen string
		allow  []string
	)
	cmd := &cobra.Command{
		Use:    "sandbox-proxy",
		Short:  "Serve the build phase's allowlisting proxy",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", listen)
			if err != nil {
				return fmt.Errorf("listen on %s: %w", listen, err)
			}
			srv := &http.Server{
				Handler:           &sandbox.Proxy{Allow: allow, Log: cmd.ErrOrStderr()},
				ReadHeaderTimeout: 30 * time.Second,
			}
			fmt.Fprintf(cmd.OutOrStdout(), "fc-proxy: listening on %s\n", ln.Addr())
			go func() {
				<-ctx.Done()
				_ = srv.Close()
			}()
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("serve the build proxy: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&listen, "listen", fmt.Sprintf(":%d", sandbox.ProxyPort), "address to listen on")
	cmd.Flags().StringArrayVar(&allow, "allow", nil, "a host the build may reach (repeat)")
	return cmd
}

func healthCommand() *cobra.Command {
	var (
		target   string
		timeout  time.Duration
		interval time.Duration
	)
	cmd := &cobra.Command{
		Use:    "sandbox-health",
		Short:  "Poll the app's health URL from inside the sandbox network",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := sandbox.WaitHealthy(cmd.Context(), target, timeout, interval); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), err)
				return errUnhealthy
			}
			fmt.Fprintf(cmd.OutOrStdout(), "healthy: %s\n", target)
			return nil
		},
	}
	cmd.Flags().StringVar(&target, "url", "", "the health URL")
	cmd.Flags().DurationVar(&timeout, "timeout", 180*time.Second, "how long to wait")
	cmd.Flags().DurationVar(&interval, "interval", time.Second, "time between polls")
	_ = cmd.MarkFlagRequired("url")
	return cmd
}
