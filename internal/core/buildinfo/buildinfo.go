// Package buildinfo reports the release version of the running binary. Both
// fc and fc-runner print it, so a mismatched pair is easy to spot.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// BrowserImage is the Playwright image fc-runner builds its browser server
// on. Its browsers must match the driver playwright-go runs, so the version
// moves with playwright-go, and the digest pins it. fc doctor checks it is
// present.
const BrowserImage = "mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f"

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
