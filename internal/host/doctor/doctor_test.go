package doctor

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/buildinfo"
	"github.com/MattJColes/feature-complete/internal/host/launch"
)

const validManifest = `version: 1
app:
  build: docker compose -f compose.fc.yml build
  start: docker compose -f compose.fc.yml up -d app
  health: http://app:8080/health
  base_url: http://app:8080
`

// fakes is a machine where everything is present unless a test says not.
type fakes struct {
	missing  map[string]bool // binaries not on PATH
	noRunner bool
	docker   map[string]error // by first argument
	// cache is what docker buildx du prints: the build cache's records.
	cache string
	calls []string
	// placement is where fc-runner runs; nil is host mode.
	placement    *launch.Placement
	placementErr error
	// absent are images docker image inspect does not find.
	absent map[string]bool
	booted bool
}

func (f *fakes) options(dir string) Options {
	return Options{
		Dir: dir,
		FindRunner: func() (string, error) {
			if f.noRunner {
				return "", errors.New("fc-runner not found next to fcx or on PATH")
			}
			return "/usr/local/bin/fc-runner", nil
		},
		LookPath: func(name string) (string, error) {
			if f.missing[name] {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + name, nil
		},
		Placement: func() (launch.Placement, error) {
			if f.placementErr != nil {
				return launch.Placement{}, f.placementErr
			}
			if f.placement != nil {
				return *f.placement, nil
			}
			return launch.Placement{Mode: launch.ModeHost}, nil
		},
		Docker: func(_ context.Context, args ...string) ([]byte, error) {
			f.calls = append(f.calls, strings.Join(args, " "))
			if args[0] == "image" && f.absent[args[len(args)-1]] {
				return []byte("Error: No such image\n"), errors.New("exit status 1")
			}
			if err := f.docker[args[0]]; err != nil {
				return []byte("some preamble\n" + err.Error() + "\n"), err
			}
			if args[0] == "version" {
				return []byte("27.3.1\n"), nil
			}
			if args[0] == "buildx" {
				return []byte(f.cache), nil
			}
			return []byte("sha256:abc\n"), nil
		},
	}
}

func repo(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	if manifest != "" {
		if err := os.WriteFile(filepath.Join(dir, ".feature-complete.yml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func byName(t *testing.T, checks []Check, name string) Check {
	t.Helper()
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %q check in %+v", name, checks)
	return Check{}
}

func TestEverythingPresentPasses(t *testing.T) {
	f := &fakes{}
	checks := Run(t.Context(), f.options(repo(t, validManifest)))
	if Failed(checks) {
		t.Fatalf("failed: %+v", checks)
	}
	want := []string{CheckManifest, CheckRunner, CheckRuntime, CheckFFmpeg, CheckBrowserImage, CheckBoot}
	if len(checks) != len(want) {
		t.Fatalf("%d checks, want %d: %+v", len(checks), len(want), checks)
	}
	for i, c := range checks {
		if c.Name != want[i] {
			t.Errorf("check %d is %q, want %q", i, c.Name, want[i])
		}
	}
	if c := byName(t, checks, CheckRuntime); c.Status != Pass || c.Detail != "Docker 27.3.1" {
		t.Errorf("runtime %+v", c)
	}
	if c := byName(t, checks, CheckBoot); c.Status != Skip {
		t.Errorf("boot %+v, want skip with no Boot to run", c)
	}
	if got := strings.Join(f.calls, "\n"); !strings.Contains(got, "image inspect --format {{.Id}} "+buildinfo.BrowserImage) {
		t.Errorf("docker calls:\n%s", got)
	}
}

func TestDockerNotRunningSaysStartDocker(t *testing.T) {
	f := &fakes{docker: map[string]error{"version": errors.New("Cannot connect to the Docker daemon at unix:///nope.sock. Is the docker daemon running?")}}
	checks := Run(t.Context(), f.options(repo(t, validManifest)))
	if !Failed(checks) {
		t.Fatal("did not fail")
	}
	c := byName(t, checks, CheckRuntime)
	if c.Status != Fail || c.Fix != "start Docker" || !strings.Contains(c.Detail, "Cannot connect to the Docker daemon") {
		t.Errorf("runtime %+v", c)
	}
	if c := byName(t, checks, CheckBrowserImage); c.Status != Skip {
		t.Errorf("browser image %+v, want skip when the runtime is down", c)
	}
}

func TestNoDockerCLISaysInstallDocker(t *testing.T) {
	f := &fakes{missing: map[string]bool{"docker": true}}
	checks := Run(t.Context(), f.options(repo(t, validManifest)))
	if c := byName(t, checks, CheckRuntime); c.Status != Fail || c.Fix != "install Docker" {
		t.Errorf("runtime %+v", c)
	}
	if len(f.calls) != 0 {
		t.Errorf("ran docker without a CLI: %v", f.calls)
	}
}

func TestEachMissingPieceFailsWithItsFix(t *testing.T) {
	for _, c := range []struct {
		name, check, fix string
		f                *fakes
		manifest         string
	}{
		{"no manifest", CheckManifest, "run fcx init to draft one", &fakes{}, ""},
		{"invalid manifest", CheckManifest, "fix the fields named, then run fcx doctor again", &fakes{}, "version: 1\napp: {}\n"},
		{"no runner", CheckRunner, "install fc-runner next to fcx or on PATH", &fakes{noRunner: true}, validManifest},
		{"no ffmpeg", CheckFFmpeg, "install ffmpeg", &fakes{missing: map[string]bool{"ffmpeg": true}}, validManifest},
	} {
		t.Run(c.name, func(t *testing.T) {
			checks := Run(t.Context(), c.f.options(repo(t, c.manifest)))
			got := byName(t, checks, c.check)
			if got.Status != Fail || got.Fix != c.fix {
				t.Errorf("%+v, want fail with fix %q", got, c.fix)
			}
			if !Failed(checks) {
				t.Error("Failed is false")
			}
		})
	}
}

func TestMissingFFmpegSaysRunsGoOnWithoutVideo(t *testing.T) {
	checks := Run(t.Context(), (&fakes{missing: map[string]bool{"ffmpeg": true}}).options(repo(t, validManifest)))
	c := byName(t, checks, CheckFFmpeg)
	if c.Status != Fail || c.Detail != "ffmpeg is not on PATH; runs go on without MP4 videos or previews" {
		t.Errorf("ffmpeg %+v", c)
	}
}

func TestAnInvalidManifestNamesTheProblem(t *testing.T) {
	checks := Run(t.Context(), (&fakes{}).options(repo(t, "version: 1\napp: {}\n")))
	if c := byName(t, checks, CheckManifest); !strings.Contains(c.Detail, "start") {
		t.Errorf("detail %q does not name the missing field", c.Detail)
	}
}

func TestDoctorReportsNoEvidenceStoreCheck(t *testing.T) {
	// Evidence stores are not built yet, so there is nothing to check: a
	// configured store adds no line to what doctor prints.
	m := validManifest + "evidence:\n  store:\n    kind: artifact\n"
	for _, c := range Run(t.Context(), (&fakes{}).options(repo(t, m))) {
		if strings.Contains(c.Name, "evidence") || strings.Contains(c.Detail, "lifecycle") {
			t.Errorf("doctor reported an evidence store check: %+v", c)
		}
	}
}

func TestTheBrowserImageCheck(t *testing.T) {
	noImage := map[string]error{"image": errors.New("Error response from daemon: No such image: " + buildinfo.BrowserImage)}
	record := func(desc string) string {
		return `{"Description":"local source for context","ID":"a"}` + "\n" + `{"Description":"` + desc + `","ID":"b"}` + "\n"
	}
	other := strings.Replace(buildinfo.BrowserImage, "v1.", "v0.", 1)
	pull := "the first run pulls it, which needs network access to mcr.microsoft.com"
	for _, c := range []struct {
		name   string
		f      *fakes
		status Status
		detail string
	}{
		{"in the image list", &fakes{}, Pass, buildinfo.BrowserImage},
		{"in the build cache", &fakes{docker: noImage, cache: record("pulled from " + buildinfo.BrowserImage)}, Pass, "in the build cache"},
		{"absent", &fakes{docker: noImage}, Warn, pull},
		{"another version cached", &fakes{docker: noImage, cache: record("pulled from " + other)}, Warn, pull},
		{"the cache cannot be read", &fakes{docker: map[string]error{"image": noImage["image"], "buildx": errors.New("unknown flag: --format")}}, Warn, pull},
	} {
		t.Run(c.name, func(t *testing.T) {
			checks := Run(t.Context(), c.f.options(repo(t, validManifest)))
			got := byName(t, checks, CheckBrowserImage)
			if got.Status != c.status || !strings.Contains(got.Detail, c.detail) {
				t.Errorf("%+v, want %s with %q", got, c.status, c.detail)
			}
			if c.status == Warn && got.Fix != "to pull it now: docker pull "+buildinfo.BrowserImage {
				t.Errorf("fix %q", got.Fix)
			}
			if Failed(checks) {
				t.Errorf("a missing browser image fails doctor: %+v", checks)
			}
		})
	}
}

func TestBootRunsWithoutTheBrowserImage(t *testing.T) {
	f := &fakes{docker: map[string]error{"image": errors.New("No such image")}}
	o := f.options(repo(t, validManifest))
	ran := false
	o.Boot = func(context.Context, *contract.Manifest) ([]Check, error) {
		ran = true
		return []Check{{Name: "build", Status: Pass}}, nil
	}
	Run(t.Context(), o)
	if !ran {
		t.Error("the boot pulls the browser image itself, so it must not wait for it")
	}
}

func TestPrintShowsAWarningWithItsFix(t *testing.T) {
	var b bytes.Buffer
	Print(&b, []Check{
		{Name: CheckManifest, Status: Pass, Detail: "valid"},
		{Name: CheckBrowserImage, Status: Warn, Detail: "not pulled yet", Fix: "to pull it now: docker pull x"},
	})
	want := "pass  manifest           valid\n" +
		"warn  browser image      not pulled yet\n" +
		"      fix: to pull it now: docker pull x\n" +
		"fcx doctor: 1 passed, 0 failed, 0 skipped, 1 warned\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestPrintShowsEachCheckAndASummary(t *testing.T) {
	var b bytes.Buffer
	Print(&b, []Check{
		{Name: CheckManifest, Status: Pass, Detail: "valid"},
		{Name: CheckRuntime, Status: Fail, Detail: "Cannot connect", Fix: "start Docker"},
		{Name: CheckBoot, Status: Skip, Detail: "later"},
	})
	want := "pass  manifest           valid\n" +
		"fail  container runtime  Cannot connect\n" +
		"      fix: start Docker\n" +
		"skip  boot and login     later\n" +
		"fcx doctor: 1 passed, 1 failed, 1 skipped\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestLastLineKeepsDockerErrorsShort(t *testing.T) {
	long := strings.Repeat("x", 500)
	if got := lastLine([]byte("first\n\n" + long + "\n\n")); len(got) != 200 {
		t.Errorf("len %d, want 200", len(got))
	}
	if got := lastLine([]byte("a\nb\n")); got != "b" {
		t.Errorf("got %q", got)
	}
	if got := lastLine(nil); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestTheBootChecksRunWhenEverythingIsReady(t *testing.T) {
	f := &fakes{}
	o := f.options(repo(t, validManifest))
	var got *contract.Manifest
	o.Boot = func(_ context.Context, m *contract.Manifest) ([]Check, error) {
		got = m
		return []Check{
			{Name: "build", Status: Pass, Detail: m.App.Build},
			{Name: "health", Status: Fail, Detail: "exit code 7", Fix: "check app.health"},
		}, nil
	}
	checks := Run(t.Context(), o)
	if got == nil || got.App.BaseURL != "http://app:8080" {
		t.Fatalf("Boot got manifest %+v", got)
	}
	var names []string
	for _, c := range checks {
		names = append(names, c.Name)
	}
	if want := "manifest fc-runner container runtime ffmpeg browser image build health"; strings.Join(names, " ") != want {
		t.Errorf("checks %q, want %q", strings.Join(names, " "), want)
	}
	if !Failed(checks) {
		t.Error("a failed boot step does not fail doctor")
	}
}

func TestBootWaitsForWhatItNeeds(t *testing.T) {
	for name, c := range map[string]struct {
		f        *fakes
		manifest string
		needs    string
	}{
		"no manifest": {&fakes{}, "", "a valid manifest"},
		"no runner":   {&fakes{noRunner: true}, validManifest, "fc-runner"},
		"Docker down": {&fakes{docker: map[string]error{"version": errors.New("down")}}, validManifest, "the container runtime"},
	} {
		t.Run(name, func(t *testing.T) {
			o := c.f.options(repo(t, c.manifest))
			o.Boot = func(context.Context, *contract.Manifest) ([]Check, error) {
				t.Error("Boot ran without what it needs")
				return nil, nil
			}
			boot := byName(t, Run(t.Context(), o), CheckBoot)
			if boot.Status != Skip || !strings.Contains(boot.Detail, c.needs) {
				t.Errorf("boot %+v, want skip naming %q", boot, c.needs)
			}
		})
	}
}

func TestABootThatCannotRunFails(t *testing.T) {
	o := (&fakes{}).options(repo(t, validManifest))
	o.Boot = func(context.Context, *contract.Manifest) ([]Check, error) {
		return nil, errors.New("fc-runner doctor failed (exit status 3): disk full")
	}
	c := byName(t, Run(t.Context(), o), CheckBoot)
	if c.Status != Fail || !strings.Contains(c.Detail, "disk full") || !strings.Contains(c.Fix, "runner.log") {
		t.Errorf("boot %+v", c)
	}
}

func TestPrintKeepsTheAppsTextOnOneLine(t *testing.T) {
	var b bytes.Buffer
	Print(&b, []Check{{Name: "health", Status: Fail, Detail: "bad\n\x1b[2Jpass  forged\u202e", Fix: "fix\rit"}})
	if strings.ContainsAny(b.String(), "\x1b\r\u202e") || strings.Count(b.String(), "\n") != 3 ||
		!strings.Contains(b.String(), "bad [2J") || !strings.Contains(b.String(), "fix it") {
		t.Errorf("printed %q", b.String())
	}
}

// TestASkippedBootSaysWhyAndNeverBoots covers fcx doctor --no-boot: the boot
// is skipped with the reason given, whatever else passed or failed, and the
// checks that ran decide the outcome.
func TestASkippedBootSaysWhyAndNeverBoots(t *testing.T) {
	for name, c := range map[string]struct {
		f      *fakes
		failed bool
	}{
		"everything ready": {&fakes{}, false},
		"Docker down":      {&fakes{docker: map[string]error{"version": errors.New("down")}}, true},
	} {
		t.Run(name, func(t *testing.T) {
			o := c.f.options(repo(t, validManifest))
			o.SkipBoot = "--no-boot"
			o.Boot = func(context.Context, *contract.Manifest) ([]Check, error) {
				t.Error("Boot ran when it was skipped")
				return nil, nil
			}
			checks := Run(t.Context(), o)
			boot := byName(t, checks, CheckBoot)
			if boot.Status != Skip || boot.Detail != "--no-boot" {
				t.Errorf("boot %+v, want a skip saying --no-boot", boot)
			}
			if Failed(checks) != c.failed {
				t.Errorf("failed %v, want %v: %+v", Failed(checks), c.failed, checks)
			}
		})
	}
}

// TestTheRunnerCheckNamesHostMode: fcx doctor says where fc-runner runs.
func TestTheRunnerCheckNamesHostMode(t *testing.T) {
	checks := Run(t.Context(), (&fakes{}).options(repo(t, validManifest)))
	if c := byName(t, checks, CheckRunner); c.Status != Pass || c.Detail != "host mode: /usr/local/bin/fc-runner" {
		t.Errorf("fc-runner %+v", c)
	}
}

const runnerImage = "ghcr.io/mattjcoles/feature-complete:0.3.0"

func containerMode() *launch.Placement {
	return &launch.Placement{Mode: launch.ModeContainer, Image: runnerImage}
}

// TestContainerModeChecksTheImage: in container mode fc-runner, ffmpeg
// and the driver are in the image, so the host needs neither fc-runner
// nor ffmpeg, and the check is that the image is here.
func TestContainerModeChecksTheImage(t *testing.T) {
	f := &fakes{placement: containerMode(), noRunner: true, missing: map[string]bool{"ffmpeg": true}}
	checks := Run(t.Context(), f.options(repo(t, validManifest)))
	if Failed(checks) {
		t.Fatalf("failed: %+v", checks)
	}
	if c := byName(t, checks, CheckRunner); c.Status != Pass || c.Detail != "container mode: "+runnerImage {
		t.Errorf("fc-runner %+v", c)
	}
	if c := byName(t, checks, CheckFFmpeg); c.Status != Pass || !strings.Contains(c.Detail, "in fc-runner's image") {
		t.Errorf("ffmpeg %+v", c)
	}
	if !strings.Contains(strings.Join(f.calls, "\n"), "image inspect --format {{.Id}} "+runnerImage) {
		t.Errorf("docker calls:\n%s", strings.Join(f.calls, "\n"))
	}
}

// TestContainerModeWarnsOfAnImageNotPulledAndStillBoots: the boot pulls
// the image, as the first run does, so an image not here yet is a warning.
func TestContainerModeWarnsOfAnImageNotPulledAndStillBoots(t *testing.T) {
	f := &fakes{placement: containerMode(), absent: map[string]bool{runnerImage: true}}
	o := f.options(repo(t, validManifest))
	o.Boot = func(context.Context, *contract.Manifest) ([]Check, error) {
		f.booted = true
		return []Check{{Name: "build", Status: Pass}}, nil
	}
	checks := Run(t.Context(), o)
	c := byName(t, checks, CheckRunner)
	if c.Status != Warn || !strings.Contains(c.Detail, "not pulled yet") || c.Fix != "to pull it now: docker pull "+runnerImage {
		t.Errorf("fc-runner %+v", c)
	}
	if !f.booted {
		t.Error("the boot did not run")
	}
}

// TestContainerModeNeedsTheRuntime: without Docker there is no image to
// check, and no boot.
func TestContainerModeNeedsTheRuntime(t *testing.T) {
	f := &fakes{placement: containerMode(), docker: map[string]error{"version": errors.New("Cannot connect to the Docker daemon")}}
	checks := Run(t.Context(), f.options(repo(t, validManifest)))
	if c := byName(t, checks, CheckRunner); c.Status != Skip || !strings.Contains(c.Detail, "container mode") {
		t.Errorf("fc-runner %+v", c)
	}
}

// TestAnUnknownRunnerModeFails names the setting and its fix.
func TestAnUnknownRunnerModeFails(t *testing.T) {
	f := &fakes{placementErr: errors.New(`FC_RUNNER is "vm": set it to host or container, or unset it`)}
	checks := Run(t.Context(), f.options(repo(t, validManifest)))
	c := byName(t, checks, CheckRunner)
	if c.Status != Fail || !strings.Contains(c.Detail, `FC_RUNNER is "vm"`) || c.Fix == "" {
		t.Errorf("fc-runner %+v", c)
	}
}

func TestDoctorRequiresEvidenceExpiry(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.Query().Has("lifecycle") {
			t.Errorf("unexpected S3 request %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<Error><Code>NoSuchLifecycleConfiguration</Code></Error>"))
	}))
	defer server.Close()
	manifest := validManifest + "evidence:\n  store:\n    kind: s3\n    region: us-east-1\n    bucket: sample\n    prefix: runs\n    public_base_url: https://cdn.example.org\n    endpoint: " + server.URL + "\n"
	f := &fakes{}
	c := byName(t, Run(t.Context(), f.options(repo(t, manifest))), "evidence expiry")
	if c.Status != Fail || !strings.Contains(c.Fix, "put-bucket-lifecycle-configuration") || !strings.Contains(c.Fix, "runs/") {
		t.Fatalf("missing repair: %+v", c)
	}
}
