package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/injection"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
)

// Target names an accessible role, visible text or a Playwright reference.
// It never accepts a selector from the caller.
type Target struct {
	Role string
	Name string
}

// Page is the attempt's browser page. Its methods refuse an origin off the
// lock with a *browser.BlockedError.
type Page interface {
	Goto(ctx context.Context, url string) error
	Inspect(ctx context.Context, t Target, property string) (*string, error)
	Drag(ctx context.Context, from, to Target) error
	Hover(ctx context.Context, t Target) error
	Click(ctx context.Context, t Target) error
	Fill(ctx context.Context, t Target, value string) error
	Select(ctx context.Context, t Target, value string) error
	Press(ctx context.Context, key string) error
	InsertText(ctx context.Context, value string) error
	Upload(ctx context.Context, value string) error
	// Snapshot is the page's ARIA snapshot as text.
	Snapshot(ctx context.Context) (string, error)
	Targets(ctx context.Context) (string, error)
	// Screenshot is a PNG of the viewport.
	Screenshot(ctx context.Context) ([]byte, error)
	URL() string
}

// Browser drives the attempt's page.
type Browser struct{}

const properties = "document_title text disabled checked focused rows placeholder overflows-y aria-label aria-pressed aria-expanded aria-selected description href title target rel accept font-family font-size text-align vertical-align overflow-x overflow-y width height"

type browserInput struct {
	Property string `json:"property"`
	ToRole   string `json:"to_role"`
	ToName   string `json:"to_name"`
	Action   string `json:"action"`
	URL      string `json:"url"`
	Role     string `json:"role"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Key      string `json:"key"`
}

// Spec describes the tool to the model.
func (Browser) Spec() model.Tool {
	return model.Tool{
		Name:        "browser",
		Description: "Drive the app in the attempt's browser. navigate takes url (a path or a URL on the app). drag moves the element named by role and name onto the element named by to_role and to_name. Use a fresh snapshot after the drop to confirm the order. hover reveals tooltips without clicking. hover, click, fill and select find an element by its ARIA role and accessible name. For a plain text: row with no named control, click, hover or inspect with role text and name set to its exact visible text. When a target is missing, unnamed or ambiguous, use targets instead of guessing roles. Use role ref and name e.g. e12 only for a reference shown there. Refresh after changes. Use snapshot for evidence. press takes one key or chord such as Enter or Control++ (not Control+Plus). For literal text, fill a named control or use insert_text with value to replace the selection in the focused editor without key events. inspect records a single live property. Use document_title alone for the tab title. Otherwise give role and optionally the exact accessible name. The element must be unique. Use check.equals on the recorded value, or check.missing for a missing attribute. snapshot records the current page URL and accessibility tree. Use its evidence ID with check.page_url for navigation. screenshot records a photo, which cannot be searched for text. For file selection use upload with only value, the literal text (1 to 4096 bytes) of fixture.txt, on a page with one file input. Other origins are refused.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["action"],
  "properties": {
    "action": {"enum": ["navigate", "inspect", "targets", "drag", "hover", "click", "fill", "select", "press", "insert_text", "upload", "snapshot", "screenshot"]},
    "url": {"type": "string"},
    "property": {"type":"string","enum":["` + strings.ReplaceAll(properties, " ", `","`) + `"]},
    "to_role": {"type": "string"},
    "to_name": {"type": "string"},
    "role": {"type": "string"},
    "name": {"type": "string"},
    "value": {"type": "string"},
    "key": {"type": "string"}
  }
}`),
	}
}

// Class is safe for navigating and reading the page, and unsafe for anything
// that acts on it, as a click can submit a form.
func (Browser) Class(input json.RawMessage) runtime.Class {
	var in browserInput
	_ = json.Unmarshal(input, &in)
	switch in.Action {
	case "navigate", "targets", "snapshot", "screenshot", "inspect":
		return runtime.Safe
	default:
		return runtime.Unsafe
	}
}

// Call runs one browser action.
func (Browser) Call(ctx context.Context, env *Env, call Call) (Result, error) {
	var in browserInput
	if r, ok := decode(call.Input, &in); !ok {
		return r, nil
	}
	if env.Page == nil {
		return failed("this attempt has no browser: its criterion is not a ui one"), nil
	}
	p := env.Page
	t := Target{Role: in.Role, Name: in.Name}
	if (t.Role == "ref" && !validRef(t.Name)) || (in.ToRole == "ref" && !validRef(in.ToName)) {
		return failed("use a reference from targets such as e12"), nil
	}
	if t.Role == "text" && (strings.TrimSpace(t.Name) == "" || (in.Action != "click" && in.Action != "hover" && in.Action != "inspect")) {
		return failed("role text needs exact visible text as name and click, hover or inspect"), nil
	}
	var err error
	switch in.Action {
	case "upload":
		// Only literal text enters the fixture. Reject paths and targeting fields.
		var fixture struct{ Action, Value string }
		decoder := json.NewDecoder(bytes.NewReader(call.Input))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&fixture); err != nil || len(fixture.Value) == 0 || len(fixture.Value) > 4096 {
			return failed("upload takes only value, 1 to 4096 bytes of literal text"), nil
		}
		err = p.Upload(ctx, fixture.Value)
	case "navigate":
		target, rerr := resolve(env.BaseURL, in.URL)
		if rerr != nil {
			return failed("the url is not valid: %v", rerr), nil
		}
		err = p.Goto(ctx, target)
	case "inspect":
		return inspect(ctx, env, call, t, in.Property)
	case "drag":
		to := Target{Role: in.ToRole, Name: in.ToName}
		if to.Role == "text" {
			return failed("drag needs a destination ARIA role"), nil
		}
		if to.Role == "" || to.Name == "" {
			return failed("drag needs to_role and to_name"), nil
		}
		err = needTarget(t, func() error { return p.Drag(ctx, t, to) })
	case "hover":
		err = needTarget(t, func() error { return p.Hover(ctx, t) })
	case "click":
		err = needTarget(t, func() error { return p.Click(ctx, t) })
	case "fill":
		err = needTarget(t, func() error { return p.Fill(ctx, t, in.Value) })
	case "select":
		err = needTarget(t, func() error { return p.Select(ctx, t, in.Value) })
	case "insert_text":
		if in.Value == "" {
			return failed("insert_text needs a value"), nil
		}
		err = p.InsertText(ctx, in.Value)
	case "press":
		if in.Key == "" {
			return failed("press needs a key"), nil
		}
		err = p.Press(ctx, in.Key)
	case "targets":
		tree, err := p.Targets(ctx)
		if err != nil {
			return failed("targets failed: %s", env.redact(err.Error())), nil
		}
		shown, cut := shownOf(contract.EvidenceItem{}, env.redact(tree))
		return Result{Content: "For targeting only.\n" + injection.Wrap(injection.Page, shown) + cut}, nil
	case "snapshot":
		return snapshot(ctx, env, call)
	case "screenshot":
		return screenshot(ctx, env, call)
	default:
		return failed("unknown action %q", in.Action), nil
	}
	if b := (*browser.BlockedError)(nil); errors.As(err, &b) {
		return Result{Content: "blocked_origin: " + env.redact(b.Error()), IsError: true, Action: true}, nil
	}
	if errors.Is(err, errNoTarget) {
		return failed("%s needs a role and a name", in.Action), nil
	}
	if err != nil {
		return Result{Content: fmt.Sprintf("%s failed: %s", in.Action, env.redact(err.Error())), IsError: true, Action: true}, nil
	}
	return Result{Content: fmt.Sprintf("%s done. The page is now %s.", in.Action, env.redact(p.URL())), Action: true}, nil
}

func validRef(name string) bool {
	return len(name) > 1 && name[0] == 'e' && strings.Trim(name[1:], "0123456789") == ""
}

var errNoTarget = errors.New("no target")

func needTarget(t Target, do func() error) error {
	if t.Role == "" || t.Name == "" {
		return errNoTarget
	}
	return do()
}

type observation struct {
	Role     string  `json:"role,omitempty"`
	Name     string  `json:"name,omitempty"`
	Property string  `json:"property"`
	Value    *string `json:"value"`
}

func inspect(ctx context.Context, env *Env, call Call, t Target, property string) (Result, error) {
	if !slices.Contains(strings.Fields(properties), property) {
		return failed("inspect needs a supported property"), nil
	}
	if property == "document_title" {
		if t != (Target{}) {
			return failed("document_title takes no target"), nil
		}
	} else if strings.TrimSpace(t.Role) == "" {
		return failed("inspect needs an element role"), nil
	}
	value, err := env.Page.Inspect(ctx, t, property)
	if err != nil {
		return failed("inspect failed: %s", env.redact(err.Error())), nil
	}
	if value != nil && env.redact(*value) != *value {
		return failed("cannot check a redacted property"), nil
	}
	data, err := json.Marshal(observation{Role: env.redact(t.Role), Name: env.redact(t.Name), Property: property, Value: value})
	if err != nil {
		return Result{}, fmt.Errorf("browser: encode inspection: %w", err)
	}
	meta := env.meta(contract.EvidenceLog, "browser_property", "application/json", "browser", "Browser property: "+property)
	item, note, err := env.record(ctx, env.rel(call, "property.json"), data, meta, "the browser property")
	if err != nil {
		return Result{}, fmt.Errorf("browser: record property: %w", err)
	}
	shown, cut := shownOf(item, env.redact(string(data)))
	return Result{Content: note + "\n" + injection.Wrap(injection.Page, shown) + cut, Items: kept(item)}, nil
}

const pageURLPrefix = "Page URL: "

func snapshot(ctx context.Context, env *Env, call Call) (Result, error) {
	text, err := env.Page.Snapshot(ctx)
	if err != nil {
		return failed("snapshot failed: %s", env.redact(err.Error())), nil
	}
	pageURL := env.redact(env.Page.URL())
	text = pageURLPrefix + pageURL + "\n" + text
	meta := env.meta(contract.EvidenceLog, "aria_snapshot", "text/plain", "browser",
		"Accessibility snapshot of "+pageURL)
	item, note, err := env.record(ctx, env.rel(call, "snapshot.txt"), []byte(text), meta, "the snapshot")
	if err != nil {
		return Result{}, fmt.Errorf("browser: record the snapshot: %w", err)
	}
	shown, cut := shownOf(item, env.redact(text))
	content := fmt.Sprintf("%s\n%s%s", note, injection.Wrap(injection.Page, shown), cut)
	return Result{Content: content, Items: kept(item)}, nil
}

func screenshot(ctx context.Context, env *Env, call Call) (Result, error) {
	png, err := env.Page.Screenshot(ctx)
	if err != nil {
		return failed("screenshot failed: %s", env.redact(err.Error())), nil
	}
	meta := env.meta(contract.EvidencePhoto, "", "image/png", "browser", "Photo of "+env.redact(env.Page.URL()))
	after := false
	meta.AfterLastAction = &after
	item, note, err := env.record(ctx, env.rel(call, "photo.png"), png, meta, "the photo")
	if err != nil {
		return Result{}, fmt.Errorf("browser: record the photo: %w", err)
	}
	// A photo left out gives the model nothing, so it reads as a failed call.
	return Result{Content: note, Items: kept(item), IsError: item.ID == ""}, nil
}
