package tools

import (
	"context"
	"fmt"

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

// locate finds an element by its ARIA role and exact accessible name, the
// way the snapshot names it.
func locate(p playwright.Page, t Target) playwright.Locator {
	return p.GetByRole(playwright.AriaRole(t.Role), playwright.PageGetByRoleOptions{
		Name: t.Name, Exact: playwright.Bool(true),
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
