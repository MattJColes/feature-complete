package tools

import (
	"context"
	"fmt"
	"strconv"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// actionTimeout is how long one browser action may wait for its element,
// in milliseconds. A default to tune: Playwright's own is 30 seconds, which
// a model that names a missing button would spend on every try.
const actionTimeout = 10_000

// NewPage drives a browser attempt's page for the browser tool. Every
// action goes through the attempt, so the target lock reports any request it
// refused while the action ran.
func NewPage(a *browser.Attempt) Page {
	a.Page().SetDefaultTimeout(actionTimeout)
	return playwrightPage{a: a}
}

type playwrightPage struct{ a *browser.Attempt }

// A plain "text:" snapshot row has no ARIA role. Never fall back from a
// named control to a text match, which could act on another element.
func locate(p playwright.Page, t Target) playwright.Locator {
	if t.Role == "ref" && validRef(t.Name) {
		return p.GetByRef(t.Name)
	}
	if t.Role == "text" {
		return p.GetByText(t.Name, playwright.PageGetByTextOptions{Exact: playwright.Bool(true)}).Filter(playwright.LocatorFilterOptions{Visible: playwright.Bool(true)})
	}
	return p.GetByRole(playwright.AriaRole(t.Role), playwright.PageGetByRoleOptions{
		Name: t.Name, Exact: playwright.Bool(true),
	})
}

func (pp playwrightPage) Upload(ctx context.Context, value string) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		file := playwright.InputFile{Name: "fixture.txt", MimeType: "text/plain", Buffer: []byte(value)}
		return p.Locator(`input[type="file"]`).SetInputFiles(file) //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Goto(ctx context.Context, url string) error {
	return pp.a.Goto(ctx, url) //nolint:wrapcheck // the tool reports it as is
}

func (pp playwrightPage) Drag(ctx context.Context, from, to Target) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		return locate(p, from).DragTo(locate(p, to)) //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Hover(ctx context.Context, t Target) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		return locate(p, t).Hover() //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Click(ctx context.Context, t Target) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		return locate(p, t).Click() //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Fill(ctx context.Context, t Target, value string) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		return locate(p, t).Fill(value) //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Select(ctx context.Context, t Target, value string) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		_, err := locate(p, t).SelectOption(playwright.SelectOptionValues{ValuesOrLabels: &[]string{value}})
		return err //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Press(ctx context.Context, key string) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		return p.Keyboard().Press(key) //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Targets(context.Context) (string, error) {
	tree, err := pp.a.Page().AriaSnapshot(playwright.PageAriaSnapshotOptions{Mode: playwright.AriaSnapshotModeAi})
	if err != nil {
		return "", fmt.Errorf("target list: %w", err)
	}
	return tree, nil
}

func (pp playwrightPage) InsertText(ctx context.Context, value string) error {
	return pp.a.Do(ctx, func(p playwright.Page) error { //nolint:wrapcheck // the tool reports it as is
		n, err := p.Locator(":focus:read-write").Count()
		if err != nil {
			return fmt.Errorf("check focused editor: %w", err)
		}
		if n != 1 {
			return fmt.Errorf("insert_text needs a focused editable control")
		}
		return p.Keyboard().InsertText(value) //nolint:wrapcheck // Do wraps it
	})
}

func (pp playwrightPage) Snapshot(context.Context) (string, error) {
	s, err := pp.a.Page().AriaSnapshot()
	if err != nil {
		return "", fmt.Errorf("aria snapshot: %w", err)
	}
	return s, nil
}

func (pp playwrightPage) Screenshot(context.Context) ([]byte, error) {
	png, err := pp.a.Page().Screenshot()
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	return png, nil
}

func (pp playwrightPage) URL() string { return pp.a.Page().URL() }

func (pp playwrightPage) Inspect(ctx context.Context, t Target, property string) (*string, error) {
	var value *string
	err := pp.a.Do(ctx, func(p playwright.Page) error {
		if property == "document_title" {
			title, err := p.Title()
			value = &title
			return err //nolint:wrapcheck // Do wraps it
		}
		l := locate(p, t)
		if t.Name == "" {
			l = p.GetByRole(playwright.AriaRole(t.Role))
		}
		var raw any
		var err error
		switch property {
		case "text":
			raw, err = l.Evaluate(`el => {
				if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
					throw new Error("Use a fresh snapshot for input and textarea contents")
				}
				if (typeof el.innerText !== "string") throw new Error("Expected an HTML element")
				return el.innerText
			}`, nil)
		case "focused":
			raw, err = l.Evaluate(`el => String(el.getRootNode().activeElement === el)`, nil)
		case "rows":
			raw, err = l.Evaluate(`el => el instanceof HTMLTextAreaElement ? el.getAttribute("rows") : null`, nil)
		case "overflows-y":
			raw, err = l.Evaluate(`el => el.clientHeight > 0 ? String(el.scrollHeight > el.clientHeight) : null`, nil)
		case "disabled", "checked":
			var state bool
			if property == "disabled" {
				state, err = l.IsDisabled()
			} else {
				state, err = l.IsChecked()
			}
			raw = strconv.FormatBool(state)
		case "font-family", "font-size", "text-align", "vertical-align", "overflow-x", "overflow-y", "width", "height":
			raw, err = l.Evaluate(`(el, key) => getComputedStyle(el).getPropertyValue(key)`, property)
		default:
			// GetAttribute conflates missing attributes with empty strings.
			raw, err = l.Evaluate(`(el, key) => el.getAttribute(key)`, property)
		}
		if err != nil || raw == nil {
			return err
		}
		s, ok := raw.(string)
		if !ok {
			return fmt.Errorf("unexpected property type %T", raw)
		}
		value = &s
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", property, err)
	}
	return value, nil
}
