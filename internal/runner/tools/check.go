package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Check asserts a condition over an evidence item this attempt recorded and
// records the outcome as a check item. A failed check fails the criterion,
// whatever the model proposes.
type Check struct{}

type checkScope string

const (
	pageScope checkScope = "page"
	codeScope checkScope = "code"
)

type checkInput struct {
	Equals     *string      `json:"equals,omitempty"`
	Missing    *bool        `json:"missing,omitempty"`
	Scope      checkScope   `json:"scope,omitempty"`
	Empty      *bool        `json:"empty,omitempty"`
	EvidenceID string       `json:"evidence_id"`
	PageURL    string       `json:"page_url,omitempty"`
	Status     *int         `json:"status,omitempty"`
	Header     *checkHeader `json:"header,omitempty"`
	Contains   string       `json:"contains,omitempty"`
	Absent     string       `json:"absent,omitempty"`
}

// checkHeader asserts a response header: present, or holding a value.
type checkHeader struct {
	Name     string `json:"name"`
	Contains string `json:"contains,omitempty"`
}

// Spec describes the tool to the model.
func (Check) Spec() model.Tool {
	return model.Tool{
		Name:        "check",
		Description: "Assert conditions over evidence this attempt recorded. For inspected browser properties, equals compares the exact string value (including true or false as strings), missing checks attribute absence. contains and absent search the property value only. page_url compares the exact browser URL recorded in a snapshot, including query and fragment. Give a path starting with / or a full URL. status and header apply to an HTTP exchange only: header matches a response header by name in any case, and its contains is a substring of the value (omit it to assert the header is present). contains and absent look at an exchange's response body, or the text of a transcript or page snapshot, never at headers, the page URL or photos. On a snapshot with a textbox and code output, set scope to code for the single output or page for page-wide text. Use scope code and empty true for an empty result, never a page-wide absence search. The outcome is recorded; a failing check fails the criterion.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["evidence_id"],
  "properties": {
    "evidence_id": {"type": "string", "pattern": "^ev-[0-9]{4,}$"},
    "equals":{"type":"string"},
    "missing":{"type":"boolean"},
    "scope": {"type":"string","enum":["page","code"]},
    "empty": {"type":"boolean"},
    "page_url": {"type":"string","minLength":1},
    "status": {"type": "integer", "minimum": 100, "maximum": 599},
    "header": {
      "type": "object",
      "additionalProperties": false,
      "required": ["name"],
      "properties": {
        "name": {"type": "string", "minLength": 1},
        "contains": {"type": "string", "minLength": 1}
      }
    },
    "contains": {"type": "string", "minLength": 1},
    "absent": {"type": "string", "minLength": 1}
  }
}`),
	}
}

// Class is safe: it reads recorded data and writes a new item.
func (Check) Class(json.RawMessage) runtime.Class { return runtime.Safe }

type checkRecord struct {
	Of       string     `json:"of"`
	Asserted checkInput `json:"asserted"`
	Outcome  string     `json:"outcome"`
	Detail   []string   `json:"detail"`
}

// Call evaluates the conditions.
func (Check) Call(ctx context.Context, env *Env, call Call) (Result, error) {
	var in checkInput
	if r, ok := decode(call.Input, &in); !ok {
		return r, nil
	}
	if in.PageURL == "" && in.Status == nil && in.Header == nil && in.Contains == "" && in.Absent == "" && in.Empty == nil && in.Equals == nil && in.Missing == nil {
		return failed("give at least one of page_url, status, header, contains, absent, empty, equals or missing"), nil
	}
	if in.Header != nil && strings.TrimSpace(in.Header.Name) == "" {
		return failed("header needs a name"), nil
	}
	item, data, err := env.Evidence.Read(in.EvidenceID)
	if err != nil {
		return failed("%s: %v", in.EvidenceID, err), nil
	}
	if item.CriterionID != env.Criterion.ID || item.Attempt != env.Attempt || item.Source != "tool" {
		return failed("%s was not recorded by a tool in this attempt", in.EvidenceID), nil
	}

	property := item.Kind == contract.EvidenceLog && item.Subkind == "browser_property" && item.Tool == "browser"
	if (in.Equals != nil || in.Missing != nil) && !property {
		return failed("equals and missing require inspect evidence"), nil
	}
	snapshot := item.Kind == contract.EvidenceLog && item.Subkind == "aria_snapshot"
	if (in.Scope != "" || in.Empty != nil) && !snapshot {
		return failed("scope and empty require a browser snapshot"), nil
	}
	if in.PageURL != "" && !snapshot {
		return failed("page_url needs a browser snapshot, not %s", item.Kind), nil
	}
	text := string(data)
	missing := false
	var pageURL string
	status := 0
	var headers map[string]string
	if item.Kind == contract.EvidenceNetwork && item.Subkind == "exchange" {
		var ex exchange
		if err := json.Unmarshal(data, &ex); err != nil {
			return Result{}, fmt.Errorf("check: read exchange %s: %w", item.ID, err)
		}
		text, status, headers = ex.Response.Body, ex.Response.Status, ex.Response.Headers
		if env.Criterion.Surface == contract.SurfaceUI && (in.Contains != "" || in.Absent != "") {
			// Bundled source cannot establish what the user saw or did.
			media, _, err := mime.ParseMediaType(headers["content-type"])
			if err == nil && (media == "application/javascript" || media == "text/javascript") {
				return failed("use a browser snapshot to check UI behaviour, not JavaScript source"), nil
			}
		}
	} else if in.Status != nil || in.Header != nil {
		return failed("%s is a %s item; only an HTTP exchange has a status or headers", item.ID, item.Kind), nil
	} else if property {
		var obs observation
		if err := json.Unmarshal(data, &obs); err != nil {
			return Result{}, fmt.Errorf("check: read inspection %s: %w", item.ID, err)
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
		if body, ok := strings.CutPrefix(text, pageURLPrefix); ok {
			pageURL, text, _ = strings.Cut(body, "\n")
		}
		if in.Contains != "" || in.Absent != "" || in.Scope != "" || in.Empty != nil {
			text, err = in.snapshotText(text)
			if err != nil {
				return failed("%s", err), nil
			}
		}
	} else if item.Kind != contract.EvidenceLog || item.Subkind != "transcript" {
		return failed("cannot search %s for text; use a browser snapshot, HTTP exchange or shell transcript", item.Kind), nil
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
		if strings.Contains(pageURL, redact.Placeholder) || strings.Contains(env.redact(in.PageURL), redact.Placeholder) {
			return failed("cannot compare a redacted page URL"), nil
		}
		if pageURL == "" {
			return failed("record a new browser snapshot to check page_url"), nil
		}
		want, valid := expectedPageURL(env.BaseURL, in.PageURL)
		if !valid {
			return failed("page_url needs a path starting with / or a full HTTP URL"), nil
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
		ok, line := checkHeaderOf(headers, *in.Header)
		pass = pass && ok
		detail = append(detail, line)
	}
	if in.Empty != nil {
		ok := (text == "") == *in.Empty
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("empty %t: %s", *in.Empty, word(ok)))
	}
	if in.Contains != "" {
		ok := containsText(text, in.Contains, snapshot && in.Scope != codeScope)
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("contains %q: %s", in.Contains, word(ok)))
	}
	if in.Absent != "" {
		ok := !missing && !containsText(text, in.Absent, snapshot && in.Scope != codeScope)
		pass = pass && ok
		detail = append(detail, fmt.Sprintf("does not contain %q: %s", in.Absent, word(ok)))
	}
	outcome := "fail"
	if pass {
		outcome = "pass"
	}

	raw, err := json.MarshalIndent(checkRecord{Of: item.ID, Asserted: in, Outcome: outcome, Detail: detail}, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("check: encode: %w", err)
	}
	meta := env.meta(contract.EvidenceCheck, "", "application/json", "check",
		fmt.Sprintf("Check over %s: %s", item.ID, outcome))
	meta.Outcome = outcome
	rec, note, err := env.record(ctx, env.rel(call, "check.json"), raw, meta, "the check's record")
	if err != nil {
		return Result{}, fmt.Errorf("check: record: %w", err)
	}
	if rec.ID == "" {
		// The rules never see a check that was not recorded, so it does
		// not count. A failed one still keeps the attempt from verifying.
		content := fmt.Sprintf("%s The check does not count. It saw: %s.\n%s", note, outcome, strings.Join(detail, "\n"))
		return Result{Content: content, IsError: true, UncountedFail: outcome == "fail"}, nil
	}
	content := fmt.Sprintf("Recorded as %s: %s.\n%s", rec.ID, outcome, strings.Join(detail, "\n"))
	return Result{Content: content, Items: []contract.EvidenceItem{rec}}, nil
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
func checkHeaderOf(headers map[string]string, h checkHeader) (bool, string) {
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
	ok := found && strings.Contains(value, h.Contains)
	return ok, fmt.Sprintf("header %q contains %q: %s", h.Name, h.Contains, word(ok))
}

func word(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}

// Playwright quotes role names and values containing punctuation. Match the
// displayed value too, without unescaping arbitrary page text or URLs.
func containsText(text, want string, snapshot bool) bool {
	if strings.Contains(text, want) {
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
					if value != nil && strings.Contains(role+": "+*value, want) {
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
		if json.Unmarshal([]byte(value), &displayed) == nil && strings.Contains(displayed, want) {
			return true
		}
	}
	return false
}

// A converter can echo its input next to an empty output. Never use that
// input or the placeholder to prove anything about the output.
func (in checkInput) snapshotText(tree string) (string, error) {
	if in.Empty != nil && in.Scope != codeScope {
		return "", fmt.Errorf("empty requires scope code")
	}
	switch in.Scope {
	case pageScope:
		return tree, nil
	case "":
		if strings.Contains(tree, "- textbox") && strings.Contains(tree, "- code") {
			return "", fmt.Errorf("choose scope code for the output or page for page-wide text")
		}
		return tree, nil
	case codeScope:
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
