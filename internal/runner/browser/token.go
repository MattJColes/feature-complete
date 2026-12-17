package browser

import (
	"errors"
	"net/url"
	"strings"

	"github.com/mxschmitt/playwright-go"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// TokenState creates a role's initial state without loading a sign-in page.
func (b *Browser) TokenState(base string, dest contract.TokenIn, token string) (*playwright.StorageState, error) {
	u, err := url.Parse(base)
	if err != nil || !b.lock.Allows(base) || token == "" {
		return nil, errors.New("invalid token destination or empty session")
	}
	state := &playwright.StorageState{}
	switch {
	case dest.Cookie != "":
		state.Cookies = []playwright.Cookie{{Name: dest.Cookie, Value: token, Domain: u.Hostname(), Path: "/", Expires: -1, HttpOnly: true, Secure: u.Scheme == "https"}}
	case dest.LocalStorage != "":
		state.Origins = []playwright.Origin{{Origin: strings.TrimSuffix(base, "/"), LocalStorage: []playwright.NameValue{{Name: dest.LocalStorage, Value: token}}}}
	case dest.Header != "":
		if b.headers == nil {
			b.headers = make(map[*playwright.StorageState]map[string]string)
		}
		if strings.EqualFold(dest.Header, "Authorization") {
			token = "Bearer " + token
		}
		b.headers[state] = map[string]string{dest.Header: token}
	default:
		return nil, errors.New("missing auth.token_in")
	}
	return state, nil
}

func (b *Browser) applyState(opts *playwright.BrowserNewContextOptions, state *playwright.StorageState) {
	opts.StorageState = state.ToOptionalStorageState()
	opts.ExtraHttpHeaders = b.headers[state]
}
