// Package forgetest holds a fake forge that declares every capability and
// records what the host posts, for tests of host code.
package forgetest

import (
	"context"
	"errors"
	"sync"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// Fake is an in-memory forge. Set PR before reading it; everything posted is
// kept in the exported fields. It is safe for concurrent use.
type Fake struct {
	PR *forge.PRContext

	mu        sync.Mutex
	Summaries []forge.Summary
	Comments  []string
	Sticky    map[string]string
	Uploads   map[string][]byte
	Findings  []contract.Finding
	Checks    []forge.CheckRun
}

var (
	_ forge.Gateway                = (*Fake)(nil)
	_ forge.SupportsStickyComment  = (*Fake)(nil)
	_ forge.SupportsEvidenceUpload = (*Fake)(nil)
	_ forge.SupportsInlineFindings = (*Fake)(nil)
	_ forge.SupportsCheckRun       = (*Fake)(nil)
)

// PRContext returns a copy of f.PR.
func (f *Fake) PRContext(context.Context) (*forge.PRContext, error) {
	if f.PR == nil {
		return nil, errors.New("forgetest: no PR set")
	}
	pr := *f.PR
	return &pr, nil
}

// PostSummary records s.
func (f *Fake) PostSummary(_ context.Context, s forge.Summary) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Summaries = append(f.Summaries, s)
	return nil
}

// PostIssueComment records body.
func (f *Fake) PostIssueComment(_ context.Context, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Comments = append(f.Comments, body)
	return nil
}

// UpsertStickyComment keeps the latest body for marker.
func (f *Fake) UpsertStickyComment(_ context.Context, marker, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Sticky == nil {
		f.Sticky = map[string]string{}
	}
	f.Sticky[marker] = body
	return nil
}

// UploadEvidence keeps data and returns a fake URL.
func (f *Fake) UploadEvidence(_ context.Context, name, _ string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Uploads == nil {
		f.Uploads = map[string][]byte{}
	}
	f.Uploads[name] = append([]byte(nil), data...)
	return "https://forge.test/uploads/" + name, nil
}

// PostInlineFindings records findings not already posted, by ID.
func (f *Fake) PostInlineFindings(_ context.Context, _ string, findings []contract.Finding) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[string]bool{}
	for _, x := range f.Findings {
		seen[x.ID] = true
	}
	for _, x := range findings {
		if !seen[x.ID] {
			f.Findings = append(f.Findings, x)
			seen[x.ID] = true
		}
	}
	return nil
}

// SetCheckRun records c, replacing an earlier check for the same head.
func (f *Fake) SetCheckRun(_ context.Context, c forge.CheckRun) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, x := range f.Checks {
		if x.HeadSHA == c.HeadSHA {
			f.Checks[i] = c
			return nil
		}
	}
	f.Checks = append(f.Checks, c)
	return nil
}
