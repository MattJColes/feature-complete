package buildinfo

import (
	"regexp"
	"runtime/debug"
	"testing"
)

func TestFromBuildInfo(t *testing.T) {
	cases := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"no build info", nil, false, "dev"},
		{"a local build", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "dev"},
		{"an empty version", &debug.BuildInfo{Main: debug.Module{Version: ""}}, true, "dev"},
		{"a release tag", &debug.BuildInfo{Main: debug.Module{Version: "v1.4.2"}}, true, "1.4.2"},
		{
			"a pseudo version from a dirty tree",
			&debug.BuildInfo{Main: debug.Module{Version: "v1.4.3-0.20261214233510-66d4ca4abcde+dirty"}},
			true,
			"1.4.3-0.20261214233510-66d4ca4abcde+dirty",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := fromBuildInfo(c.info, c.ok); got != c.want {
				t.Errorf("fromBuildInfo() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestVersionIsNeverEmpty(t *testing.T) {
	if Version() == "" {
		t.Fatal("Version() returned an empty string")
	}
}

func TestTheLinkerVersionWins(t *testing.T) {
	tag := &debug.BuildInfo{Main: debug.Module{Version: "v1.4.2"}}
	cases := []struct {
		name, linked string
		info         *debug.BuildInfo
		ok           bool
		want         string
	}{
		{"a release build", "1.5.0", tag, true, "1.5.0"},
		{"a release build with a v", "v1.5.0", tag, true, "1.5.0"},
		{"a snapshot build", "1.5.0-SNAPSHOT-abc1234", nil, false, "1.5.0-SNAPSHOT-abc1234"},
		{"no linker version", "", tag, true, "1.4.2"},
		{"nothing at all", "", nil, false, "dev"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := resolve(c.linked, c.info, c.ok); got != c.want {
				t.Errorf("resolve(%q) = %q, want %q", c.linked, got, c.want)
			}
		})
	}
}

// TestMutationToolsImageIsPinnedByDigest holds the pin to a digest: a tag
// could move under a released fc-runner, and an empty pin would ship a
// fc-runner whose mutation check always skips.
func TestMutationToolsImageIsPinnedByDigest(t *testing.T) {
	pinned := regexp.MustCompile(`^ghcr\.io/mattjcoles/feature-complete-mutation-tools@sha256:[0-9a-f]{64}$`)
	if !pinned.MatchString(MutationToolsImage) {
		t.Errorf("MutationToolsImage = %q, want ghcr.io/mattjcoles/feature-complete-mutation-tools@sha256:<digest>", MutationToolsImage)
	}
}
