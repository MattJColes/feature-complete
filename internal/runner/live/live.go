// Package live holds the stages a real run uses: intent through the
// model, a Docker sandbox, a Playwright browser, the sweep, the exercise
// loop and the test audit. The run package drives them through its
// Stages and Session ports; tests drive the run package with fakes.
package live

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/budget"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/run"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
)

// Options is what the live stages need. The runner builds it once per
// process.
type Options struct {
	Headed   bool
	Draft    func(context.Context, string) ([]byte, error)
	Request  contract.Request
	Model    model.Client
	Evidence *capture.Writer
	// Helper is the fc-runner binary the sandbox mounts for its proxy and
	// health check.
	Helper string
	// RegistryMirrors and RegistryCA reach a registry mirror from the build
	// proxy, for runners that cannot reach Docker Hub directly.
	RegistryMirrors []string
	RegistryCA      string
	// RequireGVisor refuses to boot without gVisor, as an opted-in fork run
	// must.
	RequireGVisor bool
	ForceVerify   bool
	FFmpeg        capture.FFmpeg
	// Scratch is a folder outside the evidence folder for raw recordings
	// and the revert tree.
	Scratch string
	// Log receives Docker and browser output, never stdout.
	Log io.Writer
	// Sandboxes counts the sandboxes these stages boot until each is
	// closed, so fc-runner can wait for them before it exits. Nil counts
	// nothing.
	Sandboxes *Sandboxes
}

// Stages are the real stages: the sandbox, the browser and the model.
type Stages struct {
	synth *synthesis
	o     Options

	mu sync.Mutex
	// ends holds each booted sandbox's func to end its count in
	// o.Sandboxes, until closeSandbox has closed it.
	ends map[*sandbox.Sandbox]func()
}

var _ run.Stages = (*Stages)(nil)

// New returns the live stages for o.
func New(o Options) *Stages {
	if o.Log == nil {
		o.Log = io.Discard
	}
	st := &Stages{o: o}
	if o.Draft != nil && o.Request.Manifest.Synthesise() {
		st.synth = newSynthesis(o.Request, 12)
		if o.Evidence != nil {
			st.synth.redact = o.Evidence.Redact
		}
	}
	return st
}

// Intent classifies the change and states its criteria.
func (s *Stages) Intent(ctx context.Context, events intent.Emitter) (intent.Outcome, error) {
	out, err := intent.Run(ctx, intent.Stage{Model: s.o.Model, Events: events, Evidence: s.o.Evidence}, s.o.Request, intent.Options{Force: s.o.ForceVerify, CorrectionNumbers: s.o.Request.Rerun})
	if err != nil {
		return out, fmt.Errorf("live: %w", err)
	}
	return out, nil
}

// Boot builds and starts the head app, starts the browser on its run
// network and logs each test user in. A build, start, health or setup
// failure is a *sandbox.BootError, as is a test user who cannot log in;
// trouble with Docker or the browser is a *sandbox.UnavailableError.
func (s *Stages) Boot(ctx context.Context) (run.Session, error) {
	sb, err := s.boot(ctx, s.dir(s.o.Request.Workspace.HeadDir), false)
	if err != nil {
		return nil, err
	}
	sess, err := open(ctx, s, sb)
	if err != nil {
		if cerr := s.closeSandbox(context.WithoutCancel(ctx), sb); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close the sandbox: %w", cerr))
		}
		return nil, err
	}
	return sess, nil
}

// boot starts one sandbox for the tree in dir.
func (s *Stages) boot(ctx context.Context, dir string, buildOnly bool) (*sandbox.Sandbox, error) {
	id, err := sandboxID()
	if err != nil {
		return nil, &sandbox.UnavailableError{Err: err}
	}
	end, err := s.o.Sandboxes.begin()
	if err != nil {
		return nil, &sandbox.UnavailableError{Err: err}
	}
	// Its project is fc-<id>, the label on all it makes: naming it in the
	// log lets an operator find what a run left behind.
	fmt.Fprintf(s.o.Log, "fc-runner: booting sandbox fc-%s\n", id)
	sb, err := sandbox.Boot(ctx, s.sandboxOptions(dir, id, buildOnly))
	if err != nil {
		// A failed Boot has already removed what it made.
		end()
		return nil, fmt.Errorf("live: %w", err)
	}
	s.mu.Lock()
	if s.ends == nil {
		s.ends = map[*sandbox.Sandbox]func(){}
	}
	s.ends[sb] = end
	s.mu.Unlock()
	return sb, nil
}

// closeSandbox removes sb and ends its count, whether or not the removal
// succeeded: the count is of closes still running, not of clean ones.
func (s *Stages) closeSandbox(ctx context.Context, sb *sandbox.Sandbox) error {
	err := sb.Close(ctx)
	s.mu.Lock()
	end := s.ends[sb]
	delete(s.ends, sb)
	s.mu.Unlock()
	if end != nil {
		end()
	}
	if err != nil {
		return fmt.Errorf("live: %w", err)
	}
	return nil
}

// sandboxOptions are the boot options for the tree in dir.
func (s *Stages) sandboxOptions(dir, id string, buildOnly bool) sandbox.Options {
	opts := sandbox.Options{
		Workspace: dir, Manifest: s.o.Request.Manifest, ID: id, Helper: s.o.Helper,
		RegistryMirrors: s.o.RegistryMirrors, RegistryCA: s.o.RegistryCA, RequireGVisor: s.o.RequireGVisor,
		BuildOnly: buildOnly, OrphanAge: s.orphanAge(), Log: s.o.Log,
	}
	if s.synth != nil {
		opts.ServeMisses = s.serveMisses
	}
	return opts
}

// dir resolves a workspace folder the request names, which may be relative
// to workspace.dir.
func (s *Stages) dir(name string) string {
	if name == "" || filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(s.o.Request.Workspace.Dir, name)
}

// mainModel is the model for intent, exercise and the test mapping.
func (s *Stages) mainModel() string {
	if m := s.o.Request.Model; m != nil {
		return m.Model
	}
	return ""
}

// orphanAge is how long this run's sandboxes may live before a later run
// removes them as left behind: twice the run's time budget, since a run
// stops starting work at its limit. The factor of two is a default to tune.
// Zero, for a run with no time limit, leaves the sandbox default.
func (s *Stages) orphanAge() time.Duration {
	return time.Duration(2*budget.Of(s.o.Request).MaxMinutes) * time.Minute
}

// maxTurns is budget.max_turns from the request, else the manifest.
func (s *Stages) maxTurns() int {
	req := s.o.Request
	if req.Budget != nil && req.Budget.MaxTurns > 0 {
		return req.Budget.MaxTurns
	}
	if b := req.Manifest.Budget; b != nil && b.MaxTurns != nil {
		return *b.MaxTurns
	}
	return contract.DefaultMaxTurns
}

// viewports are the manifest's, else the schema's default pair.
func (s *Stages) viewports() []contract.Viewport {
	if v := s.o.Request.Manifest.Viewports; len(v) > 0 {
		return v
	}
	return []contract.Viewport{{Name: "desktop", Width: 1280, Height: 800}, {Name: "mobile", Width: 390, Height: 844}}
}

// manifestHash keys the base photo cache, so a manifest change takes new
// photos.
func (s *Stages) manifestHash() (string, error) {
	raw, err := json.Marshal(s.o.Request.Manifest)
	if err != nil {
		return "", fmt.Errorf("live: hash the manifest: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// sandboxID names one sandbox's Docker project. Each boot gets a new one,
// so a resumed run never reuses a sandbox a dead process left.
func sandboxID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("sandbox id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// maxWorkspaceRead caps how much of one run-directory file is read. A
// default to tune.
const maxWorkspaceRead = 16 << 20

// readWorkspace reads a file the request names, relative to workspace.dir,
// through os.Root so the path cannot leave it.
func readWorkspace(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("open the run directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(name)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxWorkspaceRead))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	return string(raw), nil
}

// SupportsIsolatedSessions reports whether separate boots can run independently.
// The synthesis gateway keeps one current criterion for the whole run.
func (s *Stages) SupportsIsolatedSessions() bool { return s.synth == nil }
