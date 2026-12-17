package sweep

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
)

// RulePreExisting marks a sweep finding the base branch shows too.
const RulePreExisting = "pre-existing"

// WarnBasePhotosMissing is the code of the warning raised when the base
// build did not boot, or could not show a page or answer a request, so a
// check against base was skipped.
const WarnBasePhotosMissing = "base_photos_missing"

// reasonMax is how much of a base failure a warning quotes. A default to
// tune.
const reasonMax = 300

// baseProblem is true when err is the base build's own failure: it did not
// boot, or a visit or request to it failed. That skips a check against base
// and warns. It is false once the run itself is cancelled or out of time,
// which stops the sweep.
func baseProblem(ctx context.Context, err error) bool {
	return ctx.Err() == nil && !errors.Is(err, context.Canceled)
}

// reason is err as a warning quotes it: redacted, then clipped.
func reason(w *capture.Writer, err error) string {
	s := w.Redact(err.Error())
	if len(s) > reasonMax {
		s = strings.ToValidUTF8(s[:reasonMax-3], "") + "..."
	}
	return s
}

// serverErrors counts 5xx findings in words.
func serverErrors(n int) string {
	return fmt.Sprintf("%d %s (5xx)", n, pick(n, "server error", "server errors"))
}

// pick is one when n is 1, else many.
func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// PreExisting checks each 5xx the sweep found against the base build. A
// route that base answers with a 5xx too, or a page whose request base also
// answers with a 5xx at the same viewport, was broken before the change. Its
// finding stays, but at low, unconfirmed and marked pre-existing, so it
// cannot fail the gate. Base boots once, and only when there is a 5xx to
// check.
//
// A base that does not boot, or cannot answer for one 5xx, never fails the
// sweep: each finding it could not check stands as found, so it can still
// fail the gate, and a base_photos_missing warning says what was skipped
// and why. A cancelled run still stops the check.
func PreExisting(ctx context.Context, boot func(ctx context.Context) (BaseSession, error), out *Outcome) (err error) {
	if len(out.fiveXXs) == 0 {
		return nil
	}
	base, err := boot(ctx)
	if err != nil {
		if !baseProblem(ctx, err) {
			return fmt.Errorf("pre-existing check: boot base: %w", err)
		}
		out.Warnings = append(out.Warnings, contract.Warning{Code: WarnBasePhotosMissing, Message: fmt.Sprintf(
			"The base build did not boot, so the pre-existing check was skipped and the %s it would have checked %s as found: %s.",
			serverErrors(len(out.fiveXXs)), pick(len(out.fiveXXs), "stands", "stand"), reason(out.evidence, err))})
		return nil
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
	failed := map[visitKey]error{}
	// status is base's answer for se: the route's own status, or the
	// status of the same request on the same page at the same viewport.
	status := func(se fiveXX) (int, error) {
		if se.request == "" {
			return baseStatus(ctx, base, se.path)
		}
		k := visitKey{se.path, se.viewport.Name}
		if err := failed[k]; err != nil {
			return 0, err
		}
		v, ok := visits[k]
		if !ok {
			var err error
			v, err = base.Browser.Visit(ctx, base.BaseURL+se.path, browser.VisitOptions{
				State: base.State, Viewport: browser.Viewport{Width: se.viewport.Width, Height: se.viewport.Height},
			})
			if err != nil {
				failed[k] = err
				return 0, err
			}
			visits[k] = v
		}
		if i := slices.IndexFunc(v.Failed, func(f browser.FailedRequest) bool {
			return f.Status >= 500 && requestKey(f) == se.request
		}); i >= 0 {
			return v.Failed[i].Status, nil
		}
		return 0, nil
	}
	var old []int
	skipped := 0
	var first string
	var firstErr error
	for _, se := range out.fiveXXs {
		code, err := status(se)
		if err != nil {
			where := "GET " + se.path
			if se.request != "" {
				where += " at " + se.viewport.Name
			}
			if !baseProblem(ctx, err) {
				return fmt.Errorf("pre-existing check: base %s: %w", where, err)
			}
			if skipped == 0 {
				first, firstErr = where, err
			}
			skipped++
			continue
		}
		if code >= 500 {
			old = append(old, se.finding)
			markPreExisting(&out.Findings[se.finding], code)
		}
	}
	if skipped > 0 {
		out.Warnings = append(out.Warnings, contract.Warning{Code: WarnBasePhotosMissing, Message: fmt.Sprintf(
			"The pre-existing check could not ask base about %d of %s, so %s as found. %s failed on base: %s.",
			skipped, serverErrors(len(out.fiveXXs)), pick(skipped, "it stands", "they stand"), first, reason(out.evidence, firstErr))})
	}
	out.fiveXXs = slices.DeleteFunc(out.fiveXXs, func(se fiveXX) bool { return slices.Contains(old, se.finding) })
	return nil
}

// baseStatus is base's answer to a GET of p.
func baseStatus(ctx context.Context, base BaseSession, p string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.BaseURL+p, nil)
	if err != nil {
		return 0, fmt.Errorf("base %s: %w", p, err)
	}
	resp, err := base.Client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("base %s: %w", p, err)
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
// at most once between them. A boot that failed is not tried again: the
// next stage gets the same failure.
type SharedBase struct {
	boot    func(ctx context.Context) (BaseSession, error)
	mu      sync.Mutex
	session *BaseSession
	err     error
}

// NewSharedBase shares the base boot gives.
func NewSharedBase(boot func(ctx context.Context) (BaseSession, error)) *SharedBase {
	return &SharedBase{boot: boot}
}

// Boot returns the base session, booting it the first time, or the error
// that first boot gave. Its Close does nothing: SharedBase.Close stops it.
func (s *SharedBase) Boot(ctx context.Context) (BaseSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return BaseSession{}, s.err
	}
	if s.session == nil {
		b, err := s.boot(ctx)
		if err != nil {
			s.err = err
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
