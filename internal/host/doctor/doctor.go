package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/cloud"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

// Status is a check's outcome.
type Status string

// The outcomes. A skipped check neither passes nor fails the command, and
// nor does a warning: it names something a run copes with on its own.
const (
	Pass Status = "pass"
	Fail Status = "fail"
	Skip Status = "skip"
	Warn Status = "warn"
)

// The check names, in the order they run.
const (
	CheckManifest     = "manifest"
	CheckRunner       = "fc-runner"
	CheckRuntime      = "container runtime"
	CheckFFmpeg       = "ffmpeg"
	CheckBrowserImage = "browser image"
	CheckBoot         = "boot and login"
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
	// Placement says where fc-runner runs: on the host, or in the release
	// image in container mode.
	Placement func() (launch.Placement, error)
	// FindRunner finds fc-runner in host mode.
	FindRunner func() (string, error)
	// LookPath finds a binary on PATH.
	LookPath func(string) (string, error)
	// Docker runs the docker CLI and returns its combined output.
	Docker func(ctx context.Context, args ...string) ([]byte, error)
	// Boot boots the app in the sandbox through fc-runner and returns a
	// check per boot step, login and photo. It runs only once the manifest,
	// fc-runner, the runtime and the browser image pass. Nil skips it.
	Boot func(ctx context.Context, m *contract.Manifest) ([]Check, error)
	// SkipBoot, when set, skips the boot with this as the reason, and Boot
	// is never called.
	SkipBoot string
}

func (o Options) withDefaults() Options {
	if o.Placement == nil {
		o.Placement = func() (launch.Placement, error) {
			if o.SkipBoot != "" {
				return launch.PlaceWithoutBoot(runtime.GOOS, buildinfo.Version(), os.Getenv)
			}
			return launch.Place(runtime.GOOS, buildinfo.Version(), os.Getenv)
		}
	}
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

// docker runs the docker CLI with fcx's environment, so DOCKER_HOST and the
// current context apply as they do for the runner.
func docker(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput() //nolint:gosec // fixed docker subcommands with fcx's own arguments
	if err != nil {
		return out, fmt.Errorf("docker %s: %w", args[0], err)
	}
	return out, nil
}

// Run runs every check in order. It reads the manifest and asks Docker
// about itself, then boots the app in the sandbox through Boot. Nothing
// from the repo runs outside the sandbox.
func Run(ctx context.Context, o Options) []Check {
	o = o.withDefaults()
	m, manifest := checkManifest(o.Dir)
	placement, placeErr := o.Placement()
	daemon := checkRuntime(ctx, o)
	runner := checkRunner(ctx, o, placement, placeErr, daemon.Status == Pass)
	image := checkBrowserImage(ctx, o, daemon.Status == Pass)
	checks := []Check{manifest, runner, daemon, checkFFmpeg(o, placement), image}
	if m != nil && m.Evidence != nil && m.Evidence.Store != nil {
		cfg := m.Evidence.Store
		if cfg.Kind == "s3" || cfg.Kind == "r2" || cfg.Kind == "gcs" || cfg.Kind == "azure_blob" {
			checks = append(checks, checkExpiry(ctx, *cfg))
		}
	}
	checks = append(checks, boot(ctx, o, m, map[string]bool{
		"a valid manifest":      m != nil,
		"fc-runner":             runner.Status == Pass || runner.Status == Warn,
		"the container runtime": daemon.Status == Pass,
	})...)
	return checks
}

// boot runs o.Boot once everything it needs passed, in the order needs
// lists them, or skips it naming what is missing.
func boot(ctx context.Context, o Options, m *contract.Manifest, needs map[string]bool) []Check {
	if o.SkipBoot != "" {
		return []Check{{Name: CheckBoot, Status: Skip, Detail: o.SkipBoot}}
	}
	if o.Boot == nil {
		return []Check{{Name: CheckBoot, Status: Skip, Detail: "not checked"}}
	}
	var missing []string
	for _, what := range []string{"a valid manifest", "fc-runner", "the container runtime"} {
		if !needs[what] {
			missing = append(missing, what)
		}
	}
	if len(missing) > 0 {
		return []Check{{Name: CheckBoot, Status: Skip, Detail: "needs " + strings.Join(missing, ", ")}}
	}
	checks, err := o.Boot(ctx, m)
	if err != nil {
		return []Check{{Name: CheckBoot, Status: Fail, Detail: err.Error(), Fix: "read runner.log in the output folder"}}
	}
	return checks
}

func checkManifest(dir string) (*contract.Manifest, Check) {
	c := Check{Name: CheckManifest}
	data, err := os.ReadFile(filepath.Join(dir, config.ManifestFile)) //nolint:gosec // the manifest at the repo root fcx doctor was run in
	if errors.Is(err, fs.ErrNotExist) {
		c.Status, c.Detail, c.Fix = Fail, "no "+config.ManifestFile+" here", "run fcx init to draft one"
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
		c.Status, c.Fix = Fail, "fix the fields named, then run fcx doctor again"
		return nil, c
	}
	c.Status, c.Detail = Pass, config.ManifestFile+" is valid"
	return m, c
}

// checkRunner says where fc-runner runs and checks it is there: the
// binary in host mode, the image in container mode. An image not pulled
// yet is a warning, as the browser image is: the boot pulls it.
func checkRunner(ctx context.Context, o Options, p launch.Placement, placeErr error, runtimeUp bool) Check {
	c := Check{Name: CheckRunner}
	if placeErr != nil {
		c.Status, c.Detail = Fail, placeErr.Error()
		c.Fix = "set " + launch.ModeEnv + " to host or container, and " + launch.ImageEnv + " for a build that is not a release"
		return c
	}
	if p.Mode == launch.ModeContainer {
		switch {
		case !runtimeUp:
			c.Status, c.Detail = Skip, "container mode needs the container runtime"
		case imagePresent(ctx, o, p.Image):
			c.Status, c.Detail = Pass, "container mode: "+p.Image
		default:
			c.Status = Warn
			c.Detail = "container mode: " + p.Image + " is not pulled yet; the first boot or run pulls it"
			c.Fix = "to pull it now: docker pull " + p.Image
		}
		return c
	}
	path, err := o.FindRunner()
	if err != nil {
		c.Status, c.Detail, c.Fix = Fail, err.Error(), "install fc-runner next to fcx or on PATH"
		return c
	}
	c.Status, c.Detail = Pass, "host mode: "+path
	return c
}

func imagePresent(ctx context.Context, o Options, image string) bool {
	_, err := o.Docker(ctx, "image", "inspect", "--format", "{{.Id}}", image)
	return err == nil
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

// checkFFmpeg looks for ffmpeg where fc-runner runs: the release image
// carries its own.
func checkFFmpeg(o Options, p launch.Placement) Check {
	if p.Mode == launch.ModeContainer {
		return Check{Name: CheckFFmpeg, Status: Pass, Detail: "container mode: in fc-runner's image"}
	}
	path, err := o.LookPath("ffmpeg")
	if err != nil {
		return Check{Name: CheckFFmpeg, Status: Fail, Detail: "ffmpeg is not on PATH; runs go on without MP4 videos or previews", Fix: "install ffmpeg"}
	}
	return Check{Name: CheckFFmpeg, Status: Pass, Detail: path}
}

// checkBrowserImage looks for the pinned Playwright image in the image list,
// then in the build cache, where BuildKit keeps a base image it pulled for a
// run without adding it to the list. An absent image is a warning, not a
// failure: the first run's build pulls it.
func checkBrowserImage(ctx context.Context, o Options, runtimeUp bool) Check {
	c := Check{Name: CheckBrowserImage}
	if !runtimeUp {
		c.Status, c.Detail = Skip, "needs the container runtime"
		return c
	}
	if imagePresent(ctx, o, buildinfo.BrowserImage) {
		c.Status, c.Detail = Pass, buildinfo.BrowserImage
		return c
	}
	if inBuildCache(ctx, o, buildinfo.BrowserImage) {
		c.Status, c.Detail = Pass, buildinfo.BrowserImage+" is in the build cache"
		return c
	}
	registry, _, _ := strings.Cut(buildinfo.BrowserImage, "/")
	c.Status = Warn
	c.Detail = "not pulled yet; the first run pulls it, which needs network access to " + registry
	c.Fix = "to pull it now: docker pull " + buildinfo.BrowserImage
	return c
}

// inBuildCache reports whether the default builder's cache holds image as
// pulled. A cache that cannot be read, such as with an older buildx, counts
// as not holding it: the check then warns, which is still true.
func inBuildCache(ctx context.Context, o Options, image string) bool {
	out, err := o.Docker(ctx, "buildx", "du", "--format", "json")
	if err != nil {
		return false
	}
	for line := range bytes.Lines(out) {
		var rec struct{ Description string }
		if json.Unmarshal(line, &rec) == nil && rec.Description == "pulled from "+image {
			return true
		}
	}
	return false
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

// Print writes one line per check, the fix under each failure or warning,
// and a summary line.
func Print(w io.Writer, checks []Check) {
	counts := map[Status]int{}
	for _, c := range checks {
		counts[c.Status]++
		fmt.Fprintf(w, "%-4s  %-17s  %s\n", c.Status, plain(c.Name), plain(c.Detail))
		if (c.Status == Fail || c.Status == Warn) && c.Fix != "" {
			fmt.Fprintf(w, "      fix: %s\n", plain(c.Fix))
		}
	}
	fmt.Fprintf(w, "fcx doctor: %d passed, %d failed, %d skipped", counts[Pass], counts[Fail], counts[Skip])
	if counts[Warn] > 0 {
		fmt.Fprintf(w, ", %d warned", counts[Warn])
	}
	fmt.Fprintln(w)
}

// plain keeps text that may quote the app on one line: control and bidi
// characters are dropped and line breaks become spaces, so it can neither
// move the cursor nor forge a line of doctor's own output.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, s)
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

func checkExpiry(ctx context.Context, c contract.StoreConfig) Check {
	check := Check{Name: "evidence expiry", Status: Fail}
	prefix, days, err := evidencestore.BucketPolicy(c)
	if err != nil {
		check.Detail = err.Error()
		return check
	}
	check.Fix = fmt.Sprintf("merge a %d-day expiry for %s into the existing rules, then run aws s3api put-bucket-lifecycle-configuration --bucket %s --lifecycle-configuration file://rules.json", days, prefix, c.Bucket)
	switch c.Kind {
	case "gcs":
		check.Fix = fmt.Sprintf("merge a %d-day deletion rule for %s and run gcloud storage buckets update gs://%s --lifecycle-file=rules.json", days, prefix, c.Bucket)
	case "azure_blob":
		check.Fix = fmt.Sprintf("merge a %d-day block blob deletion rule for %s/%s using az storage account management-policy update", days, c.Bucket, prefix)
	case "r2":
		check.Fix = fmt.Sprintf("set a %d-day object lifecycle rule for %s in the R2 dashboard", days, prefix)
	}
	store, cleanup, err := cloud.Open(ctx, c)
	if err == nil {
		defer cleanup()
		err = store.CheckLifecycle(ctx)
	}
	if err != nil {
		check.Detail = err.Error()
		return check
	}
	check.Status, check.Detail, check.Fix = Pass, fmt.Sprintf("%s expires after %d days", prefix, days), ""
	return check
}
