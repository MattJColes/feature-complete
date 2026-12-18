package artifact

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestSecondPassChecksTextInsideArchives(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	member, err := writer.Create("trace.trace")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(member, "Authorization: Bearer fc-test-only-for-redaction"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := checkRedaction(buf.Bytes(), "application/zip"); err == nil {
		t.Fatal("accepted an unredacted trace")
	}
}

func TestArchiveRequiresTextInTheTrace(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	member, err := z.Create("trace.trace")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write([]byte{255}); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := checkRedaction(buf.Bytes(), "application/zip"); err == nil {
		t.Fatal("accepted binary trace")
	}
}
