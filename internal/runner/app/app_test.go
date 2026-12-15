package app

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestVersionPrintsReleaseAndContract(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, stderr.String())
	}
	want := regexp.MustCompile(`^fc-runner \S+\ncontract ` + regexp.QuoteMeta(contract.Version) + `\n$`)
	if !want.MatchString(stdout.String()) {
		t.Errorf("stdout %q does not match %s", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected stderr %q", stderr.String())
	}
}

func TestUnknownCommandExitsThree(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"nope"}, &stdout, &stderr)
	if code != 3 {
		t.Errorf("exit code %d, want 3", code)
	}
	if !strings.Contains(stderr.String(), `unknown command "nope"`) {
		t.Errorf("stderr %q does not name the unknown command", stderr.String())
	}
}
