package launch

import (
	"strings"
	"testing"
)

func getenv(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

// TestModeFor is where fc-runner runs: in the release image on a Mac,
// where the host cannot reach the run network, and on the host elsewhere,
// unless FC_RUNNER says otherwise.
func TestModeFor(t *testing.T) {
	for _, c := range []struct {
		name, goos, runner string
		want               Mode
		err                string
	}{
		{"a Mac by default", "darwin", "", ModeContainer, ""},
		{"Linux by default", "linux", "", ModeHost, ""},
		{"Windows by default", "windows", "", ModeHost, ""},
		{"a Mac told host", "darwin", "host", ModeHost, ""},
		{"Linux told container", "linux", "container", ModeContainer, ""},
		{"spaces around the value", "linux", " container ", ModeContainer, ""},
		{"a value it does not know", "linux", "vm", "", `FC_RUNNER is "vm"`},
		{"container mode on Windows", "windows", "container", "", "not on windows"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := ModeFor(c.goos, getenv(ModeEnv, c.runner))
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("ModeFor = %q, %v, want an error naming %q", got, err, c.err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("ModeFor = %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// TestImageFor is the image fc-runner runs from in container mode: the
// release image of fcx's own version, or FC_RUNNER_IMAGE.
func TestImageFor(t *testing.T) {
	for _, c := range []struct {
		name, version, image, want, err string
	}{
		{"a release", "0.3.0", "", "ghcr.io/mattjcoles/feature-complete:0.3.0", ""},
		{"an override", "0.3.0", "fc-dev:local", "fc-dev:local", ""},
		{"a dev build with an override", "dev", "fc-dev:local", "fc-dev:local", ""},
		{"a dev build", "dev", "", "", "set FC_RUNNER_IMAGE"},
		{"a pseudo version", "0.3.1-0.20261214233510-66d4ca4abcde+dirty", "", "", "set FC_RUNNER_IMAGE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := ImageFor(c.version, getenv(ImageEnv, c.image))
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("ImageFor = %q, %v, want an error naming %q", got, err, c.err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("ImageFor = %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// TestPlaceLeavesTheImageOutOfHostMode: host mode needs no image, so a dev
// build runs on Linux without FC_RUNNER_IMAGE.
func TestPlaceLeavesTheImageOutOfHostMode(t *testing.T) {
	p, err := Place("linux", "dev", getenv())
	if err != nil || p != (Placement{Mode: ModeHost}) {
		t.Fatalf("Place = %+v, %v", p, err)
	}
	p, err = Place("darwin", "0.3.0", getenv())
	if err != nil || p.Mode != ModeContainer || p.Image != ReleaseImage+":0.3.0" {
		t.Fatalf("Place = %+v, %v", p, err)
	}
	if _, err := Place("darwin", "dev", getenv()); err == nil {
		t.Fatal("a dev build on a Mac got an image")
	}
}

func TestPlacementWithoutBoot(t *testing.T) {
	for _, c := range []struct {
		name, override string
		want           Placement
	}{
		{"native by default", "", Placement{Mode: ModeHost}},
		{"explicit container", "container", Placement{Mode: ModeContainer, Image: "fc-dev"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := PlaceWithoutBoot("darwin", "dev", getenv(ModeEnv, c.override, ImageEnv, "fc-dev"))
			if err != nil || got != c.want {
				t.Fatalf("got %+v, %v, want %+v", got, err, c.want)
			}
		})
	}
}
