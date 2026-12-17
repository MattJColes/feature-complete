//go:build !unix

package artifact

import "io/fs"

// The privileged post job runs on Linux. Fail closed elsewhere if the
// filesystem cannot report the link count.
func linked(_ fs.FileInfo) bool { return true }
