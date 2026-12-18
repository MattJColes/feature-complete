package evidencefacts_test

import (
	"archive/zip"
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

const pageError = `{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"error":{"name":"Error","message":"boom"}}}}`
const har = `{"log":{"entries":[
 {"request":{"method":"POST","url":"http://app/save"},"response":{"status":500}},
 {"request":{"method":"GET","url":"http://app/search"},"response":{"status":404}},
 {"request":{"method":"GET","url":"http://app.test/offsite"},"response":{"status":502}},
 {"request":{"method":"GET","url":"http://app/view"},"response":{"status":503}}
]}}`

func archive(t *testing.T, body string, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTracePageErrors(t *testing.T) {
	events := strings.Join([]string{`{"type":"console","messageType":"error"}`, pageError, `{"type":"event","class":"BrowserContext","method":"pageError","params":{"error":{"value":"thrown string"}}}`}, "\n")
	raw := archive(t, events, "trace.trace", "trace.network")
	got, err := evidencefacts.TracePageErrors(bytes.NewReader(raw), 4096)
	if err != nil || !slices.Equal(got, []string{"Error: boom", "thrown string"}) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestHARServerErrors(t *testing.T) {
	raw := archive(t, har, "app.har", "body.json")
	got, err := evidencefacts.HARServerErrors(bytes.NewReader(raw), 4096, func(url string) bool { return strings.HasPrefix(url, "http://app/") })
	want := []evidencefacts.FailedRequest{{Method: "POST", URL: "http://app/save", Status: 500}, {Method: "GET", URL: "http://app/view", Status: 503}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestExchangeStatus(t *testing.T) {
	const body = `{"response":{"status":502}}`
	got, err := evidencefacts.ExchangeStatus(strings.NewReader(body), int64(len(body)))
	if err != nil || got != 502 {
		t.Fatalf("got %d, %v", got, err)
	}
	if _, err := evidencefacts.ExchangeStatus(strings.NewReader(body+" "), int64(len(body))); err == nil {
		t.Error("accepted oversized exchange with valid JSON prefix")
	}
}

func TestRejectAmbiguousOrOversizedArchives(t *testing.T) {
	for _, tc := range []struct {
		name, body, member, other string
		read                      func(io.Reader, int64) error
	}{
		{"trace", pageError, "trace.trace", "trace.trace", func(r io.Reader, n int64) error { _, err := evidencefacts.TracePageErrors(r, n); return err }},
		{"HAR", `{"log":{"entries":[]}}`, "a.har", "b.har", func(r io.Reader, n int64) error {
			_, err := evidencefacts.HARServerErrors(r, n, func(string) bool { return true })
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := archive(t, tc.body, tc.member)
			if err := tc.read(bytes.NewReader(raw), int64(len(raw)-1)); err == nil {
				t.Error("accepted zip above byte limit")
			}
			padded := archive(t, tc.body+strings.Repeat(" ", 8192), tc.member)
			if len(padded) > 4096 {
				t.Fatal("fixture exceeds limit before decompression")
			}
			if err := tc.read(bytes.NewReader(padded), 4096); err == nil {
				t.Error("accepted inflated entry above byte limit")
			}
			duplicate := archive(t, tc.body, tc.member, tc.other)
			if err := tc.read(bytes.NewReader(duplicate), 4096); err == nil {
				t.Error("accepted multiple matching entries")
			}
		})
	}
}
