package auth

import "testing"

func TestParseSessionsRejectsMissingAndMalformedTokens(t *testing.T) {
	for _, raw := range []string{`{}`, `{"admin":""}`, `{"admin":1}`, `{"admin":"bad\ntoken"}`, `{"other":"abc"}`, "junk"} {
		if _, err := ParseSessions([]byte(raw), []string{"admin"}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if sessions, err := ParseSessions([]byte(`{"admin":"abc"}`), []string{"admin"}); err != nil || sessions["admin"] != "abc" {
		t.Fatalf("valid session: %v", err)
	}
}
