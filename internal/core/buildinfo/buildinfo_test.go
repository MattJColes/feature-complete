package buildinfo

import (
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
