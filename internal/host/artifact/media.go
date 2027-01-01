package artifact

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

// DetectContentType recognises the binary signatures. Text formats need
// their own checks because the HTTP sniffer labels JSON as plain text.
func matches(raw []byte, media string) bool {
	detected, _, _ := strings.Cut(http.DetectContentType(raw), ";")
	switch media {
	case "video/mp4", "image/gif", "image/webp", "image/png", "application/zip":
		return detected == media
	case "application/json":
		return utf8.Valid(raw) && json.Valid(raw)
	case "application/x-ndjson":
		if len(bytes.TrimSpace(raw)) == 0 || !utf8.Valid(raw) {
			return false
		}
		for line := range bytes.Lines(raw) {
			if !json.Valid(line) {
				return false
			}
		}
		return true
	case "application/xml":
		return detected != "text/html" && validXML(raw)
	case "text/plain", "text/csv":
		// A test transcript can begin with a JUnit XML declaration. An XML
		// declaration does not make an HTML root plain text.
		if media == "text/plain" && detected == "text/xml" {
			root, ok := firstXMLElement(raw)
			if !ok || strings.EqualFold(root, "html") {
				return false
			}
			detected = "text/plain"
		}
		if detected != "text/plain" || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return false
		}
		if media == "text/plain" {
			return true
		}
		r := csv.NewReader(bytes.NewReader(raw))
		r.ReuseRecord = true
		for {
			if _, err := r.Read(); err != nil {
				return errors.Is(err, io.EOF)
			}
		}
	default:
		return false
	}
}

// firstXMLElement returns the local name of the document's root element,
// skipping the XML declaration, comments and other prolog content.
func firstXMLElement(raw []byte) (string, bool) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := d.Token()
		if err != nil {
			return "", false
		}
		if start, ok := tok.(xml.StartElement); ok {
			return start.Name.Local, true
		}
	}
}

func validXML(raw []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(raw))
	seen := false
	depth := 0
	for {
		tok, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF) && seen && depth == 0
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if seen || strings.EqualFold(v.Name.Local, "html") {
					return false
				}
				seen = true
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) != 0 {
				return false
			}
		}
	}
}
