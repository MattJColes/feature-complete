package browser

import (
	"errors"
	"testing"
)

func TestLockAllows(t *testing.T) {
	lock, err := NewLock("http://app:8080", []string{"https://API.test", "http://cdn.test:9000/"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		url  string
		want bool
	}{
		{"http://app:8080/", true},
		{"http://app:8080/invoices?x=1#top", true},
		{"http://APP:8080/", true},
		{"http://app.:8080/", true},
		{"ws://app:8080/live", true},
		{"https://api.test/v1", true},
		{"https://api.test:443/v1", true},
		{"wss://api.test/socket", true},
		{"http://cdn.test:9000/a.js", true},

		{"https://example.com/", false},
		{"http://app/", false},
		{"http://app:8081/", false},
		{"https://app:8080/", false},
		{"wss://app:8080/live", false},
		{"http://api.test/", false},
		{"http://app:8080@evil.test/", false},
		{"http://evil.test/?http://app:8080/", false},
		{"http://app.evil.test:8080/", false},
		{"http://127.0.0.1:8080/", false},
		{"ftp://app:8080/", false},
		{"file:///etc/passwd", false},
		{"data:text/html,hi", false},
		{"javascript:alert(1)", false},
		{"//app:8080/", false},
		{"/relative", false},
		{"", false},
		{"http://%61pp:8080/", false},
	}
	for _, tt := range tests {
		if got := lock.Allows(tt.url); got != tt.want {
			t.Errorf("Allows(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestLockCheckNamesTheBlockedOrigin(t *testing.T) {
	lock, err := NewLock("http://app:8080", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Check("http://app:8080/x"); err != nil {
		t.Fatalf("Check of the app: %v", err)
	}
	err = lock.Check("https://example.com/login")
	var blocked *BlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("Check error %v, want a *BlockedError", err)
	}
	if blocked.Reason() != "blocked_origin" || blocked.URL != "https://example.com/login" {
		t.Fatalf("got reason %q url %q", blocked.Reason(), blocked.URL)
	}
}

func TestNewLockRefuses(t *testing.T) {
	for _, base := range []string{"", "app:8080", "ftp://app", "http://", "http://app:8080/path", "http://user:pw@app"} {
		if _, err := NewLock(base, nil); err == nil {
			t.Errorf("NewLock(%q) succeeded", base)
		}
	}
	if _, err := NewLock("http://app:8080", []string{"ws://x"}); err == nil {
		t.Error("NewLock took a ws:// extra origin")
	}
}

func TestLockHosts(t *testing.T) {
	lock, err := NewLock("http://app:8080", []string{"https://api.test", "http://APP:9000"})
	if err != nil {
		t.Fatal(err)
	}
	got := lock.Hosts()
	want := []string{"api.test", "app"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Hosts() = %v, want %v", got, want)
	}
}
