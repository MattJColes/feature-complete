package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

// Status is a check's outcome.
type Status string

// The outcomes. A skipped check neither passes nor fails the command.
const (
	Pass Status = "pass"
	Fail Status = "fail"
	Skip Status = "skip"
)

// The check names, in the order they run.
const (
	CheckManifest      = "manifest"
	CheckRunner        = "fc-runner"
	CheckRuntime       = "container runtime"
	CheckFFmpeg        = "ffmpeg"
	CheckBrowserImage  = "browser image"
	CheckBoot          = "boot and login"
	CheckEvidenceStore = "evidence store"
)

// dockerTimeout bounds each docker call. A default to tune.
const dockerTimeout = 20 * time.Second

// Check is one check's outcome. Fix says what to do when it failed.
type Check struct {
	Name, Detail, Fix string
	Status            Status
}

// Options are the repo and the machine. Nil functions use the real ones.
type Options struct {
	// Dir is the repo root, where the manifest is.
	Dir string
	// FindRunner finds fc-runner.
	FindRunner func() (string, error)
	// LookPath finds a binary on PATH.
	LookPath func(string) (string, error)
	// Docker runs the docker CLI and returns its combined output.
	Docker func(ctx context.Context, args ...string) ([]byte, error)
}

func (o Options) withDefaults() Options {
	if o.FindRunner == nil {
		o.FindRunner = launch.FindRunner
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.Docker == nil {
		o.Docker = docker
	}
	return o
}

// docker runs the docker CLI with fc's environment, so DOCKER_HOST and the
// current context apply as they do for the runner.
func docker(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput() //nolint:gosec // fixed docker subcommands with fc's own arguments
	if err != nil {
		return out, fmt.Errorf("docker %s: %w", args[0], err)
	}
	return out, nil
}

// Run runs every check in order. It reads the manifest and asks Docker
// about itself; it runs nothing from the repo.
func Run(ctx context.Context, o Options) []Check {
	o = o.withDefaults()
	m, manifest := checkManifest(o.Dir)
	checks := []Check{manifest, checkRunner(o)}
	runtime := checkRuntime(ctx, o)
	checks = append(checks, runtime, checkFFmpeg(o), checkBrowserImage(ctx, o, runtime.Status == Pass))
	// TODO(task-20): boot the app through fc-runner, check app.health,
	// run setup, log in as each role and take one photo per role into
	// --output, reusing fc verify's request and launch wiring.
	checks = append(checks, Check{
		Name: CheckBoot, Status: Skip,
		Detail: "not checked yet: fc doctor does not boot the app or log in. Run fc verify to see the boot.",
	})
	if m != nil && m.Evidence != nil && m.Evidence.Store != nil {
		// TODO(phase-2): check the store's lifecycle rule once stores exist.
		checks = append(checks, Check{
			Name: CheckEvidenceStore, Status: Skip,
			Detail: fmt.Sprintf("%s is configured; its lifecycle rule is not checked yet", m.Evidence.Store.Kind),
		})
	}
	return checks
}

func checkManifest(dir string) (*contract.Manifest, Check) {
	c := Check{Name: CheckManifest}
	data, err := os.ReadFile(filepath.Join(dir, config.ManifestFile)) //nolint:gosec // the manifest at the repo root fc doctor was run in
	if errors.Is(err, fs.ErrNotExist) {
		c.Status, c.Detail, c.Fix = Fail, "no "+config.ManifestFile+" here", "run fc init to draft one"
		return nil, c
	}
	if err != nil {
		c.Status, c.Detail, c.Fix = Fail, err.Error(), "check the file can be read"
		return nil, c
	}
	m, err := config.ParseManifest(data)
	if err != nil {
		var invalid *config.InvalidError
		if errors.As(err, &invalid) {
			c.Detail = strings.Join(invalid.Problems, "; ")
		} else {
			c.Detail = err.Error()
		}
		c.Status, c.Fix = Fail, "fix the fields named, then run fc doctor again"
		return nil, c
	}
	c.Status, c.Detail = Pass, config.ManifestFile+" is valid"
	return m, c
}

func checkRunner(o Options) Check {
	path, err := o.FindRunner()
	if err != nil {
		return Check{Name: CheckRunner, Status: Fail, Detail: err.Error(), Fix: "install fc-runner next to fc or on PATH"}
	}
	return Check{Name: CheckRunner, Status: Pass, Detail: path}
}

func checkRuntime(ctx context.Context, o Options) Check {
	c := Check{Name: CheckRuntime}
	if _, err := o.LookPath("docker"); err != nil {
		c.Status, c.Detail, c.Fix = Fail, "the docker CLI is not on PATH", "install Docker"
		return c
	}
	out, err := o.Docker(ctx, "version", "--format", "{{.Server.Version}}")
	if err != nil {
		c.Status, c.Detail, c.Fix = Fail, lastLine(out), "start Docker"
		if c.Detail == "" {
			c.Detail = err.Error()
		}
		return c
	}
	c.Status, c.Detail = Pass, "Docker "+lastLine(out)
	return c
}

func checkFFmpeg(o Options) Check {
	path, err := o.LookPath("ffmpeg")
	if err != nil {
		return Check{Name: CheckFFmpeg, Status: Fail, Detail: "ffmpeg is not on PATH; videos cannot be recorded", Fix: "install ffmpeg"}
	}
	return Check{Name: CheckFFmpeg, Status: Pass, Detail: path}
}

func checkBrowserImage(ctx context.Context, o Options, runtimeUp bool) Check {
	c := Check{Name: CheckBrowserImage}
	if !runtimeUp {
		c.Status, c.Detail = Skip, "needs the container runtime"
		return c
	}
	if out, err := o.Docker(ctx, "image", "inspect", "--format", "{{.Id}}", buildinfo.BrowserImage); err != nil {
		c.Status, c.Detail, c.Fix = Fail, lastLine(out), "docker pull "+buildinfo.BrowserImage
		return c
	}
	c.Status, c.Detail = Pass, buildinfo.BrowserImage
	return c
}

// Failed reports whether any check failed.
func Failed(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

// Print writes one line per check, the fix under each failure, and a
// summary line.
func Print(w io.Writer, checks []Check) {
	counts := map[Status]int{}
	for _, c := range checks {
		counts[c.Status]++
		fmt.Fprintf(w, "%-4s  %-17s  %s\n", c.Status, c.Name, c.Detail)
		if c.Status == Fail && c.Fix != "" {
			fmt.Fprintf(w, "      fix: %s\n", c.Fix)
		}
	}
	fmt.Fprintf(w, "fc doctor: %d passed, %d failed, %d skipped\n", counts[Pass], counts[Fail], counts[Skip])
}

// lastLine is the last non-empty line of a command's output, cut to 200
// bytes, which is where docker puts its error.
func lastLine(out []byte) string {
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	line := strings.TrimSpace(string(lines[len(lines)-1]))
	if len(line) > 200 {
		line = line[:200]
	}
	return line
}
