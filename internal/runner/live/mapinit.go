package live

import (
	"context"
	"errors"
	"fmt"

	"github.com/MattJColes/feature-complete/internal/core/featuremap"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/stages/crawl"
)

// MapInit boots the head app, logs each test user in, crawls it as each
// role and returns a draft Feature Map. It needs no model. maxPages caps the
// pages opened per role; zero means crawl.DefaultMaxPages.
func (s *Stages) MapInit(ctx context.Context, maxPages int) (draft string, err error) {
	if s.o.Request.Manifest.CLIOnly() {
		return "", errors.New("map init needs a web app to crawl")
	}
	sess, err := s.Boot(ctx)
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := sess.Close(context.WithoutCancel(ctx)); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close the sandbox: %w", cerr))
		}
	}()
	ls, ok := sess.(*session)
	if !ok {
		return "", errors.New("live: map init needs a live session")
	}
	return ls.mapInit(ctx, maxPages)
}

// mapInit crawls the booted app and drafts the map. The draft is redacted
// with the test users' passwords, in case a page shows one.
func (s *session) mapInit(ctx context.Context, maxPages int) (string, error) {
	var roles []string
	loginPath := ""
	if auth := s.st.o.Request.Manifest.Auth; auth != nil {
		loginPath = auth.LoginPath
		if loginPath == "" {
			loginPath = "/login"
		}
		for _, u := range auth.Users {
			roles = append(roles, u.Role)
		}
	}
	c, err := crawl.Run(ctx, crawl.Options{
		Base: s.base, LoginPath: loginPath, Roles: roles, MaxPages: maxPages, Lock: s.lock, Log: s.st.o.Log,
		Scan: func(ctx context.Context, role, rawURL string) (browser.Scan, error) {
			return s.br.Scan(ctx, rawURL, browser.ScanOptions{State: s.states[role]})
		},
	})
	if err != nil {
		return "", fmt.Errorf("live: %w", err)
	}
	return draft(c, s.secrets), nil
}

// draft writes the map for c with each secret, a test user's password,
// redacted, in case a page showed one.
func draft(c featuremap.Crawl, secrets []string) string {
	return redact.Redact(featuremap.Draft(c), secrets)
}
