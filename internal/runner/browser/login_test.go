package browser

import (
	"errors"
	"strings"
	"testing"
)

func TestLoginErrorHidesThePassword(t *testing.T) {
	lock, err := NewLock("http://app:8080", nil)
	if err != nil {
		t.Fatal(err)
	}
	b := &Browser{lock: lock}
	_, err = b.Login(t.Context(), LoginOptions{ //nolint:gosec // a fake password the test looks for
		Role: "admin", Mode: "ui", URL: "https://evil.test/login?pw=fc-secret-91c2", Email: "admin@fc.test", Password: "fc-secret-91c2",
	})
	var le *LoginError
	if !errors.As(err, &le) || le.Role != "admin" {
		t.Fatalf("error %v, want a *LoginError for admin", err)
	}
	if strings.Contains(err.Error(), "fc-secret-91c2") || !strings.Contains(err.Error(), "[REDACTED]") {
		t.Fatalf("error %q should name the URL with the password redacted", err)
	}
	if !strings.Contains(err.Error(), "blocked_origin") {
		t.Fatalf("error %q should say the login URL is off the lock", err)
	}
}
