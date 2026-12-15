package cli

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func TestColourOnlyOnATerminalWithNoOptOut(t *testing.T) {
	// /dev/null is a character device, so it stands in for a terminal.
	tty, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("no %s: %v", os.DevNull, err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pipeR.Close(); _ = pipeW.Close() })
	for name, c := range map[string]struct {
		noColour bool
		env      string
		w        io.Writer
		want     bool
	}{
		"a terminal":             {w: tty, want: true},
		"--no-color":             {noColour: true, w: tty},
		"NO_COLOR":               {env: "1", w: tty},
		"a pipe":                 {w: pipeW},
		"a buffer":               {w: &bytes.Buffer{}},
		"a terminal, both flags": {noColour: true, env: "1", w: tty},
	} {
		t.Run(name, func(t *testing.T) {
			if got := colour(c.noColour, c.env, c.w); got != c.want {
				t.Errorf("colour = %v, want %v", got, c.want)
			}
		})
	}
}
