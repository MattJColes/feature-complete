package browser_test

import (
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

func TestHARServerErrorsListsTheAppsFiveHundreds(t *testing.T) {
	lock, err := browser.NewLock("http://app:3000", nil)
	if err != nil {
		t.Fatal(err)
	}
	har := `{"log":{"entries":[
		{"request":{"method":"GET","url":"http://app:3000/invoices"},"response":{"status":200}},
		{"request":{"method":"POST","url":"http://app:3000/api/export"},"response":{"status":500}},
		{"request":{"method":"GET","url":"http://app:3000/missing"},"response":{"status":404}},
		{"request":{"method":"GET","url":"https://cdn.example.com/x.js"},"response":{"status":503}},
		{"request":{"method":"GET","url":"http://app:3000/slow"},"response":{"status":599}},
		{"request":{"method":"GET","url":"http://app:3000/aborted"},"response":{"status":-1}}
	]}}`
	got, err := browser.HARServerErrors(writeTrace(t, map[string]string{"har.har": har, "a-body.json": "{}"}), lock)
	if err != nil {
		t.Fatal(err)
	}
	want := []browser.FailedRequest{
		{Method: "POST", URL: "http://app:3000/api/export", Status: 500},
		{Method: "GET", URL: "http://app:3000/slow", Status: 599},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("HARServerErrors = %+v, want %+v", got, want)
	}
	if _, err := browser.HARServerErrors(writeTrace(t, map[string]string{"har.har": "not json"}), lock); err == nil {
		t.Error("a HAR that does not parse is an error")
	}
	if _, err := browser.HARServerErrors(writeTrace(t, map[string]string{"other": "{}"}), lock); err == nil {
		t.Error("a zip with no .har is an error")
	}
}
