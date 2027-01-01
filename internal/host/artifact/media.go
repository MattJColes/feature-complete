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
		// declaration does not make an HTML or SVG root plain text; a BOM,
		// comment or upper-case declaration must not hide it either.
		trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		plain, _, _ := strings.Cut(http.DetectContentType(trimmed), ";")
		if media == "text/plain" && (plain == "text/xml" || xmlProlog(trimmed)) {
			root, ok := firstXMLElement(trimmed)
			if !ok || strings.EqualFold(root, "html") || strings.EqualFold(root, "svg") {
				return false
			}
			plain = "text/plain"
		}
		if plain != "text/plain" || !utf8.Valid(trimmed) || bytes.IndexByte(trimmed, 0) >= 0 {
			return false
		}
		if media == "text/plain" {
			return true
		}
		r := csv.NewReader(bytes.NewReader(trimmed))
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

// xmlProlog reports whether raw, after a UTF-8 BOM, leading space and XML
// comments, begins with an XML declaration, ignoring case.
func xmlProlog(raw []byte) bool {
	s := bytes.TrimLeft(raw, " \t\r\n")
	for {
		rest, ok := bytes.CutPrefix(s, []byte("<!--"))
		if !ok {
			break
		}
		i := bytes.Index(rest, []byte("-->"))
		if i < 0 {
			return false
		}
		s = bytes.TrimLeft(rest[i+3:], " \t\r\n")
	}
	return len(s) >= 5 && strings.EqualFold(string(s[:5]), "<?xml")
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
