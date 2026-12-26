package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// goreleaser is the part of .goreleaser.yaml these tests read.
type goreleaser struct {
	Builds []struct {
		ID      string   `yaml:"id"`
		Main    string   `yaml:"main"`
		Binary  string   `yaml:"binary"`
		Env     []string `yaml:"env"`
		Goos    []string `yaml:"goos"`
		Goarch  []string `yaml:"goarch"`
		Ldflags []string `yaml:"ldflags"`
	} `yaml:"builds"`
	Archives []struct {
		IDs []string `yaml:"ids"`
	} `yaml:"archives"`
	Checksum struct {
		Algorithm string `yaml:"algorithm"`
	} `yaml:"checksum"`
	Casks []struct {
		Name       string   `yaml:"name"`
		SkipUpload string   `yaml:"skip_upload"`
		Binaries   []string `yaml:"binaries"`
		Repository struct {
			Owner string `yaml:"owner"`
			Name  string `yaml:"name"`
		} `yaml:"repository"`
	} `yaml:"homebrew_casks"`
	Dockers []struct {
		Dockerfile string   `yaml:"dockerfile"`
		Images     []string `yaml:"images"`
		Tags       []string `yaml:"tags"`
		Platforms  []string `yaml:"platforms"`
		IDs        []string `yaml:"ids"`
	} `yaml:"dockers_v2"`
}

func readGoreleaser(t *testing.T) goreleaser {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRootDir(t), ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var g goreleaser
	if err := yaml.Unmarshal(raw, &g); err != nil {
		t.Fatalf(".goreleaser.yaml: %v", err)
	}
	return g
}

func repoRootDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate release test source")
	}
	return filepath.Dir(filepath.Dir(file))
}

// versionFlag is the linker flag that sets buildinfo's version.
const versionFlag = "-X " + module + "/internal/core/buildinfo.version={{.Version}}"

// TestReleaseBuildsBothBinariesForEveryPlatform holds the distribution
// spec: fcx and fc-runner for Linux, macOS and Windows on amd64 and arm64,
// with CGO off and the version linked in.
func TestReleaseBuildsBothBinariesForEveryPlatform(t *testing.T) {
	g := readGoreleaser(t)
	want := map[string]string{"fcx": "./cmd/fcx", "fc-runner": "./cmd/fc-runner"}
	if len(g.Builds) != len(want) {
		t.Fatalf("%d builds, want %d", len(g.Builds), len(want))
	}
	for _, b := range g.Builds {
		if want[b.ID] != b.Main || b.Binary != b.ID {
			t.Errorf("build %q builds %q as %q", b.ID, b.Main, b.Binary)
		}
		if !slices.Contains(b.Env, "CGO_ENABLED=0") {
			t.Errorf("build %q does not set CGO_ENABLED=0: %v", b.ID, b.Env)
		}
		goos, goarch := slices.Sorted(slices.Values(b.Goos)), slices.Sorted(slices.Values(b.Goarch))
		if !slices.Equal(goos, []string{"darwin", "linux", "windows"}) || !slices.Equal(goarch, []string{"amd64", "arm64"}) {
			t.Errorf("build %q targets %v on %v", b.ID, goos, goarch)
		}
		if !slices.ContainsFunc(b.Ldflags, func(f string) bool { return strings.Contains(f, versionFlag) }) {
			t.Errorf("build %q does not link the version: %v", b.ID, b.Ldflags)
		}
	}
	if len(g.Archives) != 1 || !slices.Equal(slices.Sorted(slices.Values(g.Archives[0].IDs)), []string{"fc-runner", "fcx"}) {
		t.Errorf("archives %+v, want one archive holding both binaries", g.Archives)
	}
	if g.Checksum.Algorithm != "sha256" {
		t.Errorf("checksum algorithm %q, want sha256", g.Checksum.Algorithm)
	}
}

// TestReleaseMakesTheImageAndTheCask checks the image is built for both
// Linux architectures with the spec's tags, and the Homebrew cask is
// generated but never pushed: the repo holds no tap credentials.
func TestReleaseMakesTheImageAndTheCask(t *testing.T) {
	g := readGoreleaser(t)
	if len(g.Dockers) != 1 {
		t.Fatalf("%d images, want 1", len(g.Dockers))
	}
	d := g.Dockers[0]
	if d.Dockerfile != "Dockerfile" || !slices.Equal(d.Images, []string{"ghcr.io/mattjcoles/feature-complete"}) {
		t.Errorf("image %v from %q", d.Images, d.Dockerfile)
	}
	if !slices.Equal(d.Tags, []string{"{{ .Version }}", "{{ .Major }}", "latest"}) {
		t.Errorf("image tags %v", d.Tags)
	}
	if !slices.Equal(slices.Sorted(slices.Values(d.Platforms)), []string{"linux/amd64", "linux/arm64"}) {
		t.Errorf("image platforms %v", d.Platforms)
	}
	if !slices.Equal(slices.Sorted(slices.Values(d.IDs)), []string{"fc-runner", "fcx"}) {
		t.Errorf("image binaries %v", d.IDs)
	}
	if len(g.Casks) != 1 {
		t.Fatalf("%d casks, want 1", len(g.Casks))
	}
	c := g.Casks[0]
	if c.SkipUpload != "true" || c.Repository.Owner != "MattJColes" || c.Repository.Name != "homebrew-tap" {
		t.Errorf("cask %+v, want MattJColes/homebrew-tap with skip_upload true", c)
	}
	if !slices.Equal(slices.Sorted(slices.Values(c.Binaries)), []string{"fc-runner", "fcx"}) {
		t.Errorf("cask binaries %v", c.Binaries)
	}
}

// TestTheReleaseLdflagsSetTheVersion builds fcx with the release's own
// linker flags, so a renamed variable or a wrong package path fails here
// rather than in a release that prints "dev".
func TestTheReleaseLdflagsSetTheVersion(t *testing.T) {
	g := readGoreleaser(t)
	var flags string
	for _, b := range g.Builds {
		if b.ID == "fcx" {
			flags = strings.Join(b.Ldflags, " ")
		}
	}
	flags = strings.NewReplacer("{{.Version}}", "9.8.7", "{{.Commit}}", "abc1234", "{{.Date}}", "2026-12-15").Replace(flags)
	if strings.Contains(flags, "{{") {
		t.Fatalf("ldflags use a template this test does not fill: %s", flags)
	}
	bin := filepath.Join(t.TempDir(), "fcx")
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags", flags, "-o", bin, "./cmd/fcx")
	build.Dir = repoRootDir(t)
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fcx: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), bin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("fcx version: %v\n%s", err, out)
	}
	if !strings.HasPrefix(string(out), "fcx 9.8.7\n") {
		t.Errorf("fcx version printed %q, want fcx 9.8.7", out)
	}
}

func TestReleaseCheckoutSurvivesFixtureChdir(t *testing.T) {
	want := repoRootDir(t)
	t.Chdir(t.TempDir())
	if got := repoRootDir(t); got != want {
		t.Fatalf("checkout moved from %q to %q", want, got)
	}
}
