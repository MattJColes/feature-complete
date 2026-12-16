package sweep

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// RulePreExisting marks a sweep finding the base branch shows too.
const RulePreExisting = "pre-existing"

// PreExisting checks each 5xx the sweep found against the base build. A
// route that base answers with a 5xx too, or a page whose request base also
// answers with a 5xx at the same viewport, was broken before the change. Its
// finding stays, but at low, unconfirmed and marked pre-existing, so it
// cannot fail the gate. Base boots once, and only when there is a 5xx to
// check. A base that cannot be checked leaves every finding as it was and
// returns the error.
func PreExisting(ctx context.Context, boot func(ctx context.Context) (BaseSession, error), out *Outcome) (err error) {
	if len(out.fiveXXs) == 0 {
		return nil
	}
	base, err := boot(ctx)
	if err != nil {
		return fmt.Errorf("pre-existing check: boot base: %w", err)
	}
	defer func() {
		if cerr := base.Close(context.WithoutCancel(ctx)); cerr != nil && err == nil {
			err = fmt.Errorf("pre-existing check: close base: %w", cerr)
		}
	}()
	type visitKey struct {
		path     string
		viewport string
	}
	visits := map[visitKey]browser.Visit{}
	var old []int
	for _, se := range out.fiveXXs {
		var status int
		if se.request == "" {
			if status, err = baseStatus(ctx, base, se.path); err != nil {
				return err
			}
		} else {
			k := visitKey{se.path, se.viewport.Name}
			v, ok := visits[k]
			if !ok {
				v, err = base.Browser.Visit(ctx, base.BaseURL+se.path, browser.VisitOptions{
					State: base.State, Viewport: browser.Viewport{Width: se.viewport.Width, Height: se.viewport.Height},
				})
				if err != nil {
					return fmt.Errorf("pre-existing check: base %s at %s: %w", se.path, se.viewport.Name, err)
				}
				visits[k] = v
			}
			if i := slices.IndexFunc(v.Failed, func(f browser.FailedRequest) bool {
				return f.Status >= 500 && requestKey(f) == se.request
			}); i >= 0 {
				status = v.Failed[i].Status
			}
		}
		if status >= 500 {
			old = append(old, se.finding)
			markPreExisting(&out.Findings[se.finding], status)
		}
	}
	out.fiveXXs = slices.DeleteFunc(out.fiveXXs, func(se fiveXX) bool { return slices.Contains(old, se.finding) })
	return nil
}

// baseStatus is base's answer to a GET of p.
func baseStatus(ctx context.Context, base BaseSession, p string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.BaseURL+p, nil)
	if err != nil {
		return 0, fmt.Errorf("pre-existing check: base %s: %w", p, err)
	}
	resp, err := base.Client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("pre-existing check: base %s: %w", p, err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, bodyCap))
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// markPreExisting turns a 5xx finding into a note that base has it too.
func markPreExisting(f *contract.Finding, status int) {
	f.Severity = contract.SeverityLow
	f.Confirmed = false
	f.Rule = RulePreExisting
	f.Title = "Pre-existing: " + f.Title
	f.Body += fmt.Sprintf("\n\nThe base branch answers %d here too, so this change did not introduce it.", status)
}

// SharedBase boots the base build the first time a stage asks for it, and
// keeps it for the next, so the 5xx check and the visual comparison boot it
// at most once between them.
type SharedBase struct {
	boot    func(ctx context.Context) (BaseSession, error)
	mu      sync.Mutex
	session *BaseSession
}

// NewSharedBase shares the base boot gives.
func NewSharedBase(boot func(ctx context.Context) (BaseSession, error)) *SharedBase {
	return &SharedBase{boot: boot}
}

// Boot returns the base session, booting it the first time. Its Close does
// nothing: SharedBase.Close stops it.
func (s *SharedBase) Boot(ctx context.Context) (BaseSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		b, err := s.boot(ctx)
		if err != nil {
			return BaseSession{}, err
		}
		s.session = &b
	}
	b := *s.session
	b.Close = func(context.Context) error { return nil }
	return b, nil
}

// Close stops the base build, if it was booted.
func (s *SharedBase) Close(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return nil
	}
	err := s.session.Close(ctx)
	s.session = nil
	return err
}
