package launch

import (
	"fmt"
	"regexp"
	"strings"
)

// Mode is where fc-runner runs.
type Mode string

// The modes. In host mode fcx starts fc-runner as a process beside it. In
// container mode it starts fc-runner in the release image, which joins
// each run network it makes: a Mac cannot reach a container on an
// --internal network, since Docker Desktop, OrbStack and Colima run the
// daemon in a VM.
const (
	ModeHost      Mode = "host"
	ModeContainer Mode = "container"
	ModeRemote    Mode = "remote"
)

// The environment variables that choose the mode and the image.
const (
	ModeEnv  = "FC_RUNNER"
	ImageEnv = "FC_RUNNER_IMAGE"
)

// ReleaseImage is the release image, without its tag. fcx runs the tag of
// its own version.
const ReleaseImage = "ghcr.io/mattjcoles/feature-complete"

// ModeFor is the mode for an operating system and environment: FC_RUNNER
// when it is set, else container on a Mac and host elsewhere. Container
// mode mounts the run folder at its own path, which a Windows path cannot
// be in a Linux container, so it runs only on Linux and macOS.
func ModeFor(goos string, getenv func(string) string) (Mode, error) {
	switch v := strings.TrimSpace(getenv(ModeEnv)); v {
	case "":
		if goos == "darwin" {
			return ModeContainer, nil
		}
		return ModeHost, nil
	case string(ModeHost):
		return ModeHost, nil
	case string(ModeContainer), string(ModeRemote):
		if goos != "linux" && goos != "darwin" {
			return "", fmt.Errorf("%s=%s runs on Linux and macOS, not on %s: unset it", ModeEnv, v, goos)
		}
		return Mode(v), nil
	default:
		return "", fmt.Errorf("%s is %q: set it to host, container or remote, or unset it", ModeEnv, v)
	}
}

// release is a version the release workflow publishes an image for.
var release = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// ImageFor is the image fc-runner runs from in container mode:
// FC_RUNNER_IMAGE when it is set, else the release image of fcx's own
// version, so fcx and fc-runner always agree on the contract. A build that
// is not a release has no image of its own.
func ImageFor(version string, getenv func(string) string) (string, error) {
	if image := strings.TrimSpace(getenv(ImageEnv)); image != "" {
		return image, nil
	}
	if !release.MatchString(version) {
		return "", fmt.Errorf("fcx %s is not a release, so there is no fc-runner image of its version: "+
			"set %s to an image built from this tree, or %s=host on Linux", version, ImageEnv, ModeEnv)
	}
	return ReleaseImage + ":" + version, nil
}

// Container reports whether fc-runner uses the release image.
func (m Mode) Container() bool { return m == ModeContainer || m == ModeRemote }

// Placement is where fc-runner runs and, in container mode, the image.
type Placement struct {
	Mode  Mode
	Image string
}

// Place works out the placement for an operating system, fcx's version
// and its environment.
func Place(goos, version string, getenv func(string) string) (Placement, error) {
	mode, err := ModeFor(goos, getenv)
	if err != nil {
		return Placement{}, err
	}
	if mode == ModeHost {
		return Placement{Mode: mode}, nil
	}
	image, err := ImageFor(version, getenv)
	if err != nil {
		return Placement{}, err
	}
	return Placement{Mode: mode, Image: image}, nil
}

// lookup turns an environment list into a getenv function.
func lookup(environ []string) func(string) string {
	return func(name string) string {
		for _, kv := range environ {
			if k, v, ok := strings.Cut(kv, "="); ok && k == name {
				return v
			}
		}
		return ""
	}
}

// PlaceWithoutBoot selects the native runner for commands that need no
// sandbox network. An explicit mode still goes through normal validation.
func PlaceWithoutBoot(goos, version string, getenv func(string) string) (Placement, error) {
	if strings.TrimSpace(getenv(ModeEnv)) == "" {
		return Placement{Mode: ModeHost}, nil
	}
	return Place(goos, version, getenv)
}
