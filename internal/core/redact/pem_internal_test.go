package redact

import (
	"strings"
	"testing"
)

func TestTextTooLongToScanIsRedactedWhole(t *testing.T) {
	key := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASC\n-----END PRIVATE KEY-----"
	text := "line one\n" + key + "\nline two"
	if got := redactPEMWithin(text, len(text)); strings.Contains(got, "MIIEvQ") || !strings.Contains(got, "line one") {
		t.Errorf("text at the limit is scanned as usual, got %q", got)
	}
	if got := redactPEMWithin(text, len(text)-1); got != Placeholder {
		t.Errorf("text over the limit must fail closed to one placeholder, got %q", got)
	}
	if got := redactPEMWithin("no key here", 3); got != "no key here" {
		t.Errorf("text with no BEGIN marker needs no scan, got %q", got)
	}
}
