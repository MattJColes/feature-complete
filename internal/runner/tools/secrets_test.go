package tools_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// seeded is a test user's password as the sandbox seeds it. It has no
// shape the pattern rules know, so only the run's known secrets catch it.
const seeded = "violet-otter-quartz-91"

// leakyPage is a page that shows the seeded password, in its accessibility
// tree and in the errors its actions return.
type leakyPage struct{ fakePage }

func (p *leakyPage) Snapshot(context.Context) (string, error) {
	return "- heading \"Welcome\"\n- text: your password is " + seeded, nil
}

func (p *leakyPage) Click(context.Context, tools.Target) error {
	return errors.New("element text was " + seeded)
}

// leakyShell is a container whose commands print the seeded password, or
// fail with it in the error.
type leakyShell struct{}

func (leakyShell) Run(_ context.Context, _ string, args ...string) (string, int, error) {
	if args[0] == "broken" {
		return "", -1, errors.New("exec failed near " + seeded)
	}
	return "SEED_PASSWORD=" + seeded + "\nhello " + seeded + "\n", 0, nil
}

// The tools redact what they return to the model and what they record
// with the run's known secrets, such as a test user's seeded password, as
// well as with the pattern rules.
func TestToolsRedactTheRunsKnownSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "logged in with "+seeded)
	}))
	t.Cleanup(srv.Close)

	for name, tc := range map[string]struct {
		tool  tools.Tool
		input string
	}{
		"http body":       {tools.HTTP{}, `{"url": "/"}`},
		"shell output":    {tools.Shell{}, `{"service": "app", "command": ["env"]}`},
		"shell error":     {tools.Shell{}, `{"service": "app", "command": ["broken"]}`},
		"browser page":    {tools.Browser{}, `{"action": "snapshot"}`},
		"browser failure": {tools.Browser{}, `{"action": "click", "role": "button", "name": "Save"}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			env := newEnvIn(t, srv.URL, dir)
			env.Evidence.AddSecrets(seeded)
			env.Page = &leakyPage{fakePage{url: srv.URL + "/"}}
			env.Shell = leakyShell{}
			env.Services = []string{"app"}

			r := call(t, tc.tool, env, "t01-c1", tc.input)
			if strings.Contains(r.Content, seeded) {
				t.Errorf("the seeded password reached the model:\n%s", r.Content)
			}
			if !strings.Contains(r.Content, "[REDACTED]") {
				t.Errorf("the model should see where the password was:\n%s", r.Content)
			}
			for _, it := range r.Items {
				if strings.Contains(read(t, env, it.ID), seeded) {
					t.Errorf("the seeded password reached evidence item %s", it.ID)
				}
			}
			noFileHolds(t, dir, seeded)
		})
	}
}

// The alt text of a recorded item names the call from the app's text, such
// as an HTTP request path or a shell program name, and is published with the
// index, so it is redacted like everything else.
func TestToolsRedactTheEvidenceAlt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	t.Cleanup(srv.Close)

	page := func(env *tools.Env) {
		env.Page = &fakePage{url: "http://app:3000/" + seeded}
	}
	for name, tc := range map[string]struct {
		tool  tools.Tool
		input string
		setup func(*tools.Env)
	}{
		"http path":          {tools.HTTP{}, `{"url": "/api/` + seeded + `"}`, nil},
		"shell name":         {tools.Shell{}, `{"service": "app", "command": ["` + seeded + `"]}`, nil},
		"browser screenshot": {tools.Browser{}, `{"action": "screenshot"}`, page},
		"browser snapshot":   {tools.Browser{}, `{"action": "snapshot"}`, page},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvIn(t, srv.URL, t.TempDir())
			env.Evidence.AddSecrets(seeded)
			env.Shell = leakyShell{}
			env.Services = []string{"app"}
			if tc.setup != nil {
				tc.setup(env)
			}

			r := call(t, tc.tool, env, "t01-c1", tc.input)
			if len(r.Items) != 1 {
				t.Fatalf("result = %+v", r)
			}
			if strings.Contains(r.Items[0].Alt, seeded) {
				t.Errorf("the seeded password reached the alt text: %q", r.Items[0].Alt)
			}
			if n := strings.Count(r.Items[0].Alt, "[REDACTED]"); n != 1 {
				t.Errorf("the alt should show the password redacted once, got %d: %q", n, r.Items[0].Alt)
			}
		})
	}
}

// noFileHolds fails if any file under dir contains s.
func noFileHolds(t *testing.T, dir, s string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // a test's own temp folder
		if err != nil {
			return err
		}
		if strings.Contains(string(data), s) {
			t.Errorf("%s holds the secret", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
