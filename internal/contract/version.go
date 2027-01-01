package contract

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is the run contract version this build reads and writes, as
// MAJOR.MINOR. A new optional field bumps the minor; any other change bumps
// the major, and each side refuses a different major.
const Version = "6.0"

// RulesVersion is the version of the verdict rules this build applies. It is
// one number shared by contract, verdict and the schemas; a change to any
// rule bumps this one.
const RulesVersion = 3

// VersionError is the refusal of a document from a different major.
type VersionError struct {
	Got  string
	Want string
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("contract version %s does not match this build's %s: the majors differ", e.Got, e.Want)
}

// CheckVersion accepts a contract version with the same major as Version and
// refuses any other. A malformed version is an error too.
func CheckVersion(v string) error {
	_, err := compareVersion(v)
	return err
}

// compareVersion reports whether v is a newer minor of this build's major.
func compareVersion(v string) (newerMinor bool, err error) {
	gotMajor, gotMinor, err := parseVersion(v)
	if err != nil {
		return false, err
	}
	wantMajor, wantMinor, err := parseVersion(Version)
	if err != nil {
		return false, fmt.Errorf("this build's contract version: %w", err)
	}
	if gotMajor != wantMajor {
		return false, &VersionError{Got: v, Want: Version}
	}
	return gotMinor > wantMinor, nil
}

func parseVersion(v string) (major, minor int, err error) {
	majorText, minorText, ok := strings.Cut(v, ".")
	if !ok || !isDigits(majorText) || !isDigits(minorText) {
		return 0, 0, fmt.Errorf("contract version %q is not MAJOR.MINOR", v)
	}
	if major, err = strconv.Atoi(majorText); err != nil {
		return 0, 0, fmt.Errorf("contract version %q: %w", v, err)
	}
	if minor, err = strconv.Atoi(minorText); err != nil {
		return 0, 0, fmt.Errorf("contract version %q: %w", v, err)
	}
	return major, minor, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
