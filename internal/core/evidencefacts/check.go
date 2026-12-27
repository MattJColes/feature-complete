package evidencefacts

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// Scope selects the text searched in a browser snapshot.
type Scope string

// Snapshot scopes supported by the check tool.
const (
	PageScope Scope = "page"
	CodeScope Scope = "code"
)

// Assertion holds the conditions supplied to the check tool.
type Assertion struct {
	Equals     *string `json:"equals,omitempty"`
	Missing    *bool   `json:"missing,omitempty"`
	Scope      Scope   `json:"scope,omitempty"`
	Empty      *bool   `json:"empty,omitempty"`
	EvidenceID string  `json:"evidence_id"`
	PageURL    string  `json:"page_url,omitempty"`
	Status     *int    `json:"status,omitempty"`
	Header     *Header `json:"header,omitempty"`
	Contains   string  `json:"contains,omitempty"`
	Absent     string  `json:"absent,omitempty"`
}

// Header asserts a response header: present, or holding a value.
type Header struct {
	Name     string `json:"name"`
	Contains string `json:"contains,omitempty"`
}

// CheckRecord is a recorded assertion and its result.
type CheckRecord struct {
	Of       string    `json:"of"`
	Asserted Assertion `json:"asserted"`
	Outcome  string    `json:"outcome"`
	Detail   []string  `json:"detail"`
}

// InvalidAssertion is a tool refusal. Unreadable evidence is a separate error.
type InvalidAssertion string

func (e InvalidAssertion) Error() string { return string(e) }

// Validate rejects missing conditions before a tool reads the evidence.
func (in Assertion) Validate() error {
	if in.PageURL == "" && in.Status == nil && in.Header == nil && in.Contains == "" && in.Absent == "" && in.Empty == nil && in.Equals == nil && in.Missing == nil {
		return InvalidAssertion("give at least one of page_url, status, header, contains, absent, empty, equals or missing")
	}
	if in.Header != nil && strings.TrimSpace(in.Header.Name) == "" {
		return InvalidAssertion("header needs a name")
	}
	return nil
}

// Evaluate checks a recorded observation without performing any tool calls.
// The caller supplies an authorised target for the criterion and attempt.
func (in Assertion) Evaluate(item contract.EvidenceItem, data []byte, surface contract.Surface, baseURL string) (CheckRecord, error) {
	return in.evaluate(item, data, surface, baseURL, strings.Contains)
}

func (in Assertion) evaluate(item contract.EvidenceItem, data []byte, surface contract.Surface, baseURL string, contains func(string, string) bool) (CheckRecord, error) {
	if err := in.Validate(); err != nil {
		return CheckRecord{}, err
	}
	if item.ID != in.EvidenceID || item.ID == "" {
		return CheckRecord{}, InvalidAssertion("assertion does not name this evidence")
	}
	property := item.Kind == contract.EvidenceLog && item.Subkind == "browser_property" && item.Tool == "browser"
	if (in.Equals != nil || in.Missing != nil) && !property {
		return CheckRecord{}, InvalidAssertion("equals and missing require inspect evidence")
	}
	snapshot := item.Kind == contract.EvidenceLog && item.Subkind == "aria_snapshot"
	if (in.Scope != "" || in.Empty != nil) && !snapshot {
		return CheckRecord{}, InvalidAssertion("scope and empty require a browser snapshot")
	}
	if in.PageURL != "" && !snapshot {
		return CheckRecord{}, InvalidAssertion(fmt.Sprintf("page_url needs a browser snapshot, not %s", item.Kind))
	}
	text := string(data)
	missing := false
	var pageURL string
	status := 0
	var headers map[string]string
	if item.Kind == contract.EvidenceNetwork && item.Subkind == "exchange" {
		var ex Exchange
		if err := json.Unmarshal(data, &ex); err != nil {
			return CheckRecord{}, fmt.Errorf("check: read exchange %s: %w", item.ID, err)
		}
		text, status, headers = ex.Response.Body, ex.Response.Status, ex.Response.Headers
		if surface == contract.SurfaceUI && (in.Contains != "" || in.Absent != "") {
			// Bundled source cannot establish what the user saw or did.
			media, _, err := mime.ParseMediaType(headers["content-type"])
			if err == nil && (media == "application/javascript" || media == "text/javascript") {
				return CheckRecord{}, InvalidAssertion("use a browser snapshot to check UI behaviour, not JavaScript source")
			}
		}
	} else if in.Status != nil || in.Header != nil {
		return CheckRecord{}, InvalidAssertion(fmt.Sprintf("%s is a %s item; only an HTTP exchange has a status or headers", item.ID, item.Kind))
	} else if property {
		var obs Observation
		if err := json.Unmarshal(data, &obs); err != nil {
			return CheckRecord{}, fmt.Errorf("check: read inspection %s: %w", item.ID, err)
		}
		missing = obs.Value == nil
		if !missing {
			text = *obs.Value
		} else {
			text = ""
		}
	} else if snapshot {
		// Separate browser metadata from the page's own text. A link in the
		// accessibility tree cannot prove where the browser navigated.
		if body, ok := strings.CutPrefix(text, PageURLPrefix); ok {
			pageURL, text, _ = strings.Cut(body, "\n")
		}
		if in.Contains != "" || in.Absent != "" || in.Scope != "" || in.Empty != nil {
			var err error
			text, err = in.snapshotText(text)
			if err != nil {
				return CheckRecord{}, InvalidAssertion(err.Error())
			}
		}
	} else if item.Kind != contract.EvidenceLog || item.Subkind != "transcript" {
		return CheckRecord{}, InvalidAssertion(fmt.Sprintf("cannot search %s for text; use a browser snapshot, HTTP exchange or shell transcript", item.Kind))
	} else {
		body, _, err := transcriptOutput(data)
		if err != nil {
			return CheckRecord{}, fmt.Errorf("check: read transcript %s: %w", item.ID, err)
		}
		text = string(body)
	}

	var detail []string
	pass := true
	if in.Missing != nil {
		pass = missing == *in.Missing
		detail = append(detail, fmt.Sprintf("missing %t: %s", *in.Missing, word(pass)))
	}
	if in.Equals != nil {
		ok := !missing && text == *in.Equals
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("equals %q: %s", *in.Equals, word(ok)))
	}
	if in.PageURL != "" {
		if strings.Contains(pageURL, redact.Placeholder) || strings.Contains(in.PageURL, redact.Placeholder) {
			return CheckRecord{}, InvalidAssertion("cannot compare a redacted page URL")
		}
		if pageURL == "" {
			return CheckRecord{}, InvalidAssertion("record a new browser snapshot to check page_url")
		}
		want, valid := expectedPageURL(baseURL, in.PageURL)
		if !valid {
			return CheckRecord{}, InvalidAssertion("page_url needs a path starting with / or a full HTTP URL")
		}
		pass = pageURL == want
		detail = append(detail, fmt.Sprintf("page_url %q: %s", in.PageURL, word(pass)))
	}
	if in.Status != nil {
		ok := status == *in.Status
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("status %d, want %d: %s", status, *in.Status, word(ok)))
	}
	if in.Header != nil {
		ok, line := checkHeaderOf(headers, *in.Header, contains)
		pass = pass && ok
		detail = append(detail, line)
	}
	if in.Empty != nil {
		ok := (text == "") == *in.Empty
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("empty %t: %s", *in.Empty, word(ok)))
	}
	if in.Contains != "" {
		ok := containsText(text, in.Contains, snapshot && in.Scope != CodeScope, contains)
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("contains %q: %s", in.Contains, word(ok)))
	}
	if in.Absent != "" {
		ok := !missing && !containsText(text, in.Absent, snapshot && in.Scope != CodeScope, contains)
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("does not contain %q: %s", in.Absent, word(ok)))
	}
	outcome := "fail"
	if pass {
		outcome = "pass"
	}

	return CheckRecord{Of: item.ID, Asserted: in, Outcome: outcome, Detail: detail}, nil
}

// Compare what the browser recorded, without rewriting the path or query.
func expectedPageURL(base, target string) (string, bool) {
	u, err := url.Parse(target)
	if err != nil {
		return "", false
	}
	if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//") {
		return strings.TrimSuffix(base, "/") + target, true
	}
	return target, (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

// checkHeaderOf matches the named header in any case and, when asked, a
// substring of its value. It returns the result and its detail line.
func checkHeaderOf(headers map[string]string, h Header, contains func(string, string) bool) (bool, string) {
	value, found := "", false
	for name, v := range headers {
		if strings.EqualFold(name, h.Name) {
			value, found = v, true
			break
		}
	}
	if h.Contains == "" {
		return found, fmt.Sprintf("header %q is present: %s", h.Name, word(found))
	}
	ok := found && contains(value, h.Contains)
	return ok, fmt.Sprintf("header %q contains %q: %s", h.Name, h.Contains, word(ok))
}

func word(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}

// A match must come from one visible span, never from the redaction marker.
func containsVisible(text, want string) bool {
	for span := range strings.SplitSeq(text, redact.Placeholder) {
		if strings.Contains(span, want) {
			return true
		}
	}
	return false
}

// Playwright quotes role names and values containing punctuation. Match the
// displayed value too, without unescaping arbitrary page text or URLs.
func containsText(text, want string, snapshot bool, contains func(string, string) bool) bool {
	if contains(text, want) {
		return true
	}
	if !snapshot {
		return false
	}
	for line := range strings.Lines(text) {
		row, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok || strings.HasPrefix(row, "/") {
			continue
		}
		if strings.HasPrefix(row, `'textbox "`) {
			var fields map[string]*string
			if yaml.Unmarshal([]byte(row), &fields) == nil {
				for role, value := range fields {
					if value != nil && contains(role+": "+*value, want) {
						return true
					}
				}
			}
			continue
		}
		role, value, ok := strings.Cut(row, ": ")
		if !ok || (role != "code" && role != "text" && role != "listitem") || !strings.HasPrefix(value, `"`) {
			continue
		}
		var displayed string
		if json.Unmarshal([]byte(value), &displayed) == nil && contains(displayed, want) {
			return true
		}
	}
	return false
}

// A converter can echo its input next to an empty output. Never use that
// input or the placeholder to prove anything about the output.
func (in Assertion) snapshotText(tree string) (string, error) {
	if in.Empty != nil && in.Scope != CodeScope {
		return "", fmt.Errorf("empty requires scope code")
	}
	switch in.Scope {
	case PageScope:
		return tree, nil
	case "":
		if strings.Contains(tree, "- textbox") && strings.Contains(tree, "- code") {
			return "", fmt.Errorf("choose scope code for the output or page for page-wide text")
		}
		return tree, nil
	case CodeScope:
		return codeOutput(tree)
	default:
		return "", fmt.Errorf("scope must be page or code")
	}
}

func codeOutput(tree string) (string, error) {
	var output string
	found := false
	for line := range strings.Lines(tree) {
		line = strings.TrimSpace(line)
		if line != "- code" && !strings.HasPrefix(line, "- code:") {
			continue
		}
		if found || line == "- code:" {
			return "", fmt.Errorf("scope code needs a single plain code output")
		}
		found = true
		if line == "- code" {
			continue
		}
		value, ok := strings.CutPrefix(line, "- code: ")
		if !ok {
			return "", fmt.Errorf("invalid code output")
		}
		output = value
		if strings.HasPrefix(value, `"`) && json.Unmarshal([]byte(value), &output) != nil {
			return "", fmt.Errorf("invalid quoted code output")
		}
	}
	if !found {
		return "", fmt.Errorf("no code output in this snapshot")
	}
	return output, nil
}
