package artifact

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/core/redact"
)

func checkRedaction(raw []byte, media string) error {
	switch media {
	case "video/mp4", "image/gif", "image/png", "image/webp":
		return nil
	case "application/zip":
		return checkArchive(raw)
	default:
		return checkText(raw)
	}
}

func checkText(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("redaction requires UTF-8 text")
	}
	text := string(data)
	if redact.Redact(text, nil) != text {
		return errors.New("second redaction changed the evidence")
	}
	return nil
}

func checkArchive(raw []byte) error {
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	// Bound the sum of all entries, including binary attachments.
	remaining := int64(128 << 20)
	for _, entry := range archive.File {
		f, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open archive member: %w", err)
		}
		data, err := io.ReadAll(io.LimitReader(f, remaining+1))
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("read archive member: %w", err)
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return errors.New("archive exceeds redaction limit")
		}
		if utf8.Valid(data) || entry.Name == "trace.trace" || strings.HasSuffix(entry.Name, ".har") {
			if err := checkText(data); err != nil {
				return err
			}
		}
	}
	return nil
}
