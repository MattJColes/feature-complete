package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

func newDriveCmd() *cobra.Command {
	var role, base string
	cmd := &cobra.Command{
		Use:   "drive",
		Short: "Boot the app in the sandbox and hand you an interactive browser",
		Long:  "Boot the current commit with the base manifest. Connect one VNC viewer to the printed loopback address. The browser stays in the sandbox. Close the viewer to stop the app. Use only on a single-user host.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return drive(cmd.Context(), base, role, runtime.GOOS, os.Getenv, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&role, "role", "", "log in as this manifest role first")
	cmd.Flags().StringVar(&base, "base", "", "base whose manifest to read (default origin/HEAD, then origin/main, origin/master, main, master)")
	return cmd
}

// displayProblem says why a headed browser has nowhere to show on this
// host, or "" when it has. macOS and Windows always have a desktop; other
// systems need X or Wayland. CI has no one to hand the browser to.
func displayProblem(goos string, getenv func(string) string) string {
	if ci := strings.ToLower(getenv("CI")); ci != "" && ci != "false" && ci != "0" {
		return "fcx drive hands a browser to a person, and CI has no one at the screen"
	}
	if goos == "darwin" || goos == "windows" {
		return ""
	}
	if strings.TrimSpace(getenv("DISPLAY")) == "" && strings.TrimSpace(getenv("WAYLAND_DISPLAY")) == "" {
		return "fcx drive needs a display: set DISPLAY or WAYLAND_DISPLAY, or run it from a desktop session"
	}
	return ""
}

func drive(ctx context.Context, base, role, goos string, getenv func(string) string, out io.Writer) (err error) {
	if p := displayProblem(goos, getenv); p != "" {
		return errors.New(p)
	}
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find the working directory: %w", err)
	}
	gw, err := local.New(ctx, local.Options{Dir: wd, Base: base})
	if err != nil {
		return err
	}
	pr, err := gw.PRContext(ctx)
	if err != nil {
		return err
	}
	loaded, err := config.LoadManifest(ctx, gw.Root(), pr.Base.SHA, config.LoadOptions{Head: pr.Head.SHA})
	if err != nil {
		if reason := config.RunReason(err); reason != "" {
			return &exitError{code: exitNotRunnable, err: fmt.Errorf("the app cannot boot (%s): %w", reason, err)}
		}
		return err
	}
	if err := checkRole(loaded.Manifest, role); err != nil {
		return err
	}
	if loaded.Manifest.CLIOnly() {
		return errors.New("drive needs a web app")
	}
	key, err := gw.RunKey(ctx)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "fc-drive-*")
	if err != nil {
		return fmt.Errorf("drive: %w", err)
	}
	defer func() {
		if cleanup := os.RemoveAll(dir); cleanup != nil {
			err = errors.Join(err, fmt.Errorf("remove drive workspace: %w", cleanup))
		}
	}()
	req := toolRequest(key, pr, loaded.Manifest, loaded.Source, dir)
	reader, writer, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("drive: %w", err)
	}
	defer reader.Close()
	defer writer.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	relay := &viewer{ctx: ctx, out: out, input: writer, wait: 2 * time.Minute}
	defer relay.close()
	err = runTool(ctx, req, []string{"drive", "--role", role}, nil, filepath.Join(dir, runnerLog), reader, relay, out, func(head string) error { return checkout(ctx, gw.Root(), pr.Head.SHA, head) })
	if err == nil && relay.conn == nil {
		return errors.New("drive: browser closed before the viewer connected")
	}
	return err
}

// The command stdout copier owns conn until cmd.Wait joins it.
type viewer struct {
	ctx   context.Context
	out   io.Writer
	input *os.File
	conn  net.Conn
	wait  time.Duration
}

func (v *viewer) close() {
	if v.conn != nil {
		_ = v.conn.Close()
	}
}

func (v *viewer) Write(p []byte) (int, error) {
	if v.conn == nil {
		if err := v.accept(); err != nil {
			_ = v.input.Close()
			return 0, err
		}
	}
	return v.conn.Write(p)
}

func (v *viewer) accept() error {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return fmt.Errorf("VNC listen: %w", err)
	}
	defer l.Close()
	if err := l.SetDeadline(time.Now().Add(v.wait)); err != nil {
		return fmt.Errorf("VNC deadline: %w", err)
	}
	if _, err := fmt.Fprintf(v.out, "VNC %s\n", l.Addr()); err != nil {
		return fmt.Errorf("VNC address: %w", err)
	}
	stop := context.AfterFunc(v.ctx, func() { _ = l.Close() })
	defer stop()
	conn, err := l.AcceptTCP()
	if err != nil {
		if cause := v.ctx.Err(); cause != nil {
			return fmt.Errorf("VNC accept: %w", cause)
		}
		return fmt.Errorf("VNC accept: %w", err)
	}
	v.conn = conn
	context.AfterFunc(v.ctx, func() { _ = conn.Close() })
	go func() {
		defer v.input.Close()
		_, _ = io.Copy(v.input, conn)
	}()
	return nil
}

// checkRole returns nil when role is empty or names one of the manifest's
// test users.
func checkRole(m *contract.Manifest, role string) error {
	if role == "" {
		return nil
	}
	if m.Auth == nil { // the schema makes auth.users non-empty
		return fmt.Errorf("--role %q: the manifest names no test users", role)
	}
	roles := make([]string, 0, len(m.Auth.Users))
	for _, u := range m.Auth.Users {
		roles = append(roles, u.Role)
	}
	if slices.Contains(roles, role) {
		return nil
	}
	return fmt.Errorf("--role: no test user has role %q; the manifest's roles are %s", role, strings.Join(roles, ", "))
}
