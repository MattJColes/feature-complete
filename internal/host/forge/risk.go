package forge

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Note is a review or comment on a pull request, as SupportsRiskMarker
// lists them. Its body is untrusted.
type Note struct {
	Author string
	Body   string
	// At is when the note was last written.
	At time.Time
	// Review is true for a pull request review, false for a comment or a
	// merge request note.
	Review bool
}

// SupportsRiskMarker lists the reviews and comments on the pull request,
// where lgtmaybe posts the summary that carries its risk level.
type SupportsRiskMarker interface {
	RiskNotes(ctx context.Context) ([]Note, error)
}

// lgtmaybe's summary markers, as its core/comment.py and engine/risk.py
// write them. The stamp names the full SHA of the head it reviewed: 40 hex
// characters, or 64 in a repository in SHA-256 object format.
var (
	reviewedStamp = regexp.MustCompile(`<!-- lgtmaybe-reviewed:([0-9a-f]{7,64}) -->`)
	riskMarker    = regexp.MustCompile(`<!-- lgtmaybe-risk:([a-z]+) -->`)
)

// unknownRisk is the level for a forge, summary or marker fcx cannot read.
var unknownRisk = contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone} //nolint:gochecknoglobals // an immutable value

// Risk reads lgtmaybe's risk level for head from the gateway, or unknown
// with no request when the gateway cannot list reviews and comments.
func Risk(ctx context.Context, gw any, author, head string) (contract.Risk, error) {
	r, ok := gw.(SupportsRiskMarker)
	if !ok {
		return unknownRisk, nil
	}
	notes, err := r.RiskNotes(ctx)
	if err != nil {
		return contract.Risk{}, fmt.Errorf("read lgtmaybe's risk marker: %w", err)
	}
	return ReadRisk(notes, author, head), nil
}

// ReadRisk takes the risk level from the newest note by author that carries
// one lgtmaybe-reviewed stamp for head, and only if that note carries
// exactly one lgtmaybe-risk marker with a known level. Every other case is
// unknown. Another user's note is never read, whatever it carries.
func ReadRisk(notes []Note, author, head string) contract.Risk {
	head = strings.ToLower(head)
	var newest *Note
	for i, n := range notes {
		if n.Author != author || !stampedFor(n.Body, head) {
			continue
		}
		if newest == nil || !n.At.Before(newest.At) {
			newest = &notes[i]
		}
	}
	if newest == nil {
		return unknownRisk
	}
	markers := riskMarker.FindAllStringSubmatch(newest.Body, -1)
	if len(markers) != 1 {
		return unknownRisk
	}
	level := contract.RiskLevel(markers[0][1])
	switch level {
	case contract.RiskLow, contract.RiskMedium, contract.RiskHigh, contract.RiskCritical:
	default:
		return unknownRisk
	}
	source := contract.RiskSourceComment
	if newest.Review {
		source = contract.RiskSourceReview
	}
	return contract.Risk{Level: level, Source: source}
}

// stampedFor is true when body carries exactly one lgtmaybe-reviewed stamp
// and it is the whole of head. lgtmaybe strips every other stamp from what it
// posts. A short stamp is never read: another commit can share its prefix.
func stampedFor(body, head string) bool {
	stamps := reviewedStamp.FindAllStringSubmatch(body, -1)
	return len(stamps) == 1 && stamps[0][1] == head
}
