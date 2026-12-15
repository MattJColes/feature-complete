package app

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func runDriver(t *testing.T, deps driverDeps) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	root := newRoot(&out, &errb)
	for _, c := range root.Commands() {
		if c.Name() == "driver" {
			root.RemoveCommand(c)
		}
	}
	root.AddCommand(driverCommand(deps))
	root.SetArgs([]string{"driver"})
	code := 0
	if err := root.ExecuteContext(t.Context()); err != nil {
		errb.WriteString(err.Error())
		code = exitToolFailure
	}
	return code, out.String(), errb.String()
}

func TestDriverPrintsWhereTheDriverIs(t *testing.T) {
	var logged io.Writer
	code, out, _ := runDriver(t, driverDeps{install: func(log io.Writer) (string, error) {
		logged = log
		return "/opt/playwright-driver", nil
	}})
	if code != 0 || out != "playwright driver: /opt/playwright-driver\n" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	if logged == nil {
		t.Error("the install got no log to write to")
	}
}

func TestDriverFailsWhenTheDriverCannotBeInstalled(t *testing.T) {
	code, out, stderr := runDriver(t, driverDeps{install: func(io.Writer) (string, error) {
		return "", errors.New("install the Playwright driver: could not download")
	}})
	if code != exitToolFailure || out != "" || !strings.Contains(stderr, "could not download") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestDriverIsAHiddenCommand(t *testing.T) {
	cmd := driverCommand(driverDeps{})
	if !cmd.Hidden || cmd.Name() != "driver" {
		t.Errorf("driver command: hidden %v, name %q", cmd.Hidden, cmd.Name())
	}
	var out, errb bytes.Buffer
	root := newRoot(&out, &errb)
	found := false
	for _, c := range root.Commands() {
		found = found || c.Name() == "driver"
	}
	if !found {
		t.Error("fc-runner has no driver command")
	}
}
