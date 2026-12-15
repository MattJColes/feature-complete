// Package buildinfo reports the release version of the running binary. Both
// fc and fc-runner print it, so a mismatched pair is easy to spot.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Version returns the release version Go stamped into the binary: the tag
// for a release build, a pseudo version for a build between tags, and "dev"
// when there is none, as in tests and `go run`.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	return fromBuildInfo(info, ok)
}

func fromBuildInfo(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return "dev"
	}
	v := info.Main.Version
	if v == "" || v == "(devel)" {
		return "dev"
	}
	return strings.TrimPrefix(v, "v")
}
