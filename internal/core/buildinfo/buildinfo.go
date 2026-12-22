// Package buildinfo reports the release version of the running binary. Both
// fcx and fc-runner print it, so a mismatched pair is easy to spot.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// BrowserImage is the Playwright image fc-runner builds its browser server
// on. Its browsers must match the driver playwright-go runs, so the version
// moves with playwright-go, and the digest pins it. fcx doctor checks it is
// present.
const BrowserImage = "mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f"

// MutationToolsImage is the image fc-runner installs gremlins, mutmut and
// Stryker from, pinned by digest. The mutation-tools workflow publishes it
// from Dockerfile.mutation-tools; a pull request then pins the digest here.
// This one is the image built from 64dbaeb (#205).
const MutationToolsImage = "ghcr.io/mattjcoles/feature-complete-mutation-tools@sha256:da9b1e3e588fc0b06aa19f76b60ebdf290cd02ec652c89fc8fa9c4f3a58a74a9"

// version is the release version GoReleaser links in with
// -X github.com/MattJColes/feature-complete/internal/core/buildinfo.version.
// It is empty in every other build, and nothing writes it at run time.
var version string

// Version returns the release version: the one GoReleaser linked in, else
// the one Go stamped from git (the tag at a release, a pseudo version
// between tags), else "dev", as in tests and `go run`.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	return resolve(version, info, ok)
}

// resolve prefers the linked version to the build info.
func resolve(linked string, info *debug.BuildInfo, ok bool) string {
	if linked != "" {
		return strings.TrimPrefix(linked, "v")
	}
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
