package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/local"
)

// newDriveCmd is fcx drive. It is hidden until open question 25 settles
// where a headed browser may run: the checks it can make today are real,
// but it ends by saying why it cannot open the browser.
func newDriveCmd() *cobra.Command {
	var role, base string
	cmd := &cobra.Command{
		Use:   "drive",
		Short: "Boot the app in the sandbox and hand you an interactive browser",
		Long: "Drive is for debugging a manifest or a failed criterion. It needs a display, reads the manifest " +
			"from the base branch and checks --role against its test users. It does not yet boot the app: " +
			"the browser must stay in the closed run network (ADR 0012), and how to show it on your " +
			"display is open question 25.",
		Args:   cobra.NoArgs,
		Hidden: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return drive(cmd.Context(), base, role, runtime.GOOS, os.Getenv)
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

func drive(ctx context.Context, base, role, goos string, getenv func(string) string) error {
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
	return errors.New("fcx drive cannot hand you a browser yet: ADR 0012 keeps the browser inside the closed " +
		"run network, and showing it on your display is open question 25 in docs/decisions/open-questions.md")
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
