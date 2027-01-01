package artifact

import "testing"

func TestMatches(t *testing.T) {
	const (
		png  = "\x89PNG\r\n\x1a\n" + "fake png payload"
		gif  = "GIF89a" + "fake gif payload"
		mp4  = "\x00\x00\x00\x08ftypisom" + "fake mp4 payload"
		webp = "RIFF\x00\x00\x00\x00WEBP" + "fake webp payload"
		zip  = "PK\x03\x04" + "fake zip payload"
	)
	for _, tc := range []struct {
		name  string
		raw   []byte
		media string
		want  bool
	}{
		{"ndjson good lines", []byte("{\"a\":1}\n{\"b\":2}\n"), "application/x-ndjson", true},
		{"ndjson bad line", []byte("{\"a\":1}\nnot json\n"), "application/x-ndjson", false},
		{"ndjson empty", []byte("  \n"), "application/x-ndjson", false},
		{"xml good", []byte("<results><case/></results>"), "application/xml", true},
		{"xml html root", []byte("<html><body>x</body></html>"), "application/xml", false},
		{"csv good", []byte("a,b\n1,2\n"), "text/csv", true},
		{"csv bad quoting", []byte("a,\"b\n"), "text/csv", false},
		{"plain NUL byte", []byte("fine\x00text"), "text/plain", false},
		{"png mismatch", []byte(gif), "image/png", false},
		{"mp4 mismatch", []byte(png), "video/mp4", false},
		{"gif mismatch", []byte(png), "image/gif", false},
		{"webp mismatch", []byte(zip), "image/webp", false},
		{"zip mismatch", []byte(png), "application/zip", false},
		{"png match", []byte(png), "image/png", true},
		{"unknown media type", []byte("plain text"), "application/octet-stream", false},
		{"HTML as text/plain", []byte("<html><body>x</body></html>"), "text/plain", false},
		{"XML-declared HTML as text/plain", []byte("<?xml version=\"1.0\"?>\n<html><script>alert(1)</script></html>"), "text/plain", false},
		{"XML-declared uppercase HTML as text/plain", []byte("<?xml version=\"1.0\"?>\n<HTML><body>x</body></HTML>"), "text/plain", false},
		{"XML-declared malformed text as text/plain", []byte("<?xml version=\"1.0\"?>\n&\n<html><script>alert(1)</script></html>"), "text/plain", false},
		{"XML declaration with no root as text/plain", []byte("<?xml version=\"1.0\"?>\n"), "text/plain", false},
		{"JUnit transcript as text/plain", []byte("<?xml version=\"1.0\"?>\n<testsuite/>\nTests finished"), "text/plain", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matches(tc.raw, tc.media); got != tc.want {
				t.Fatalf("matches(%q, %q) = %t, want %t", tc.raw, tc.media, got, tc.want)
			}
		})
	}
}
