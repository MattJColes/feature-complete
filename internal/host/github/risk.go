package github

import (
	"context"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

var _ forge.SupportsRiskMarker = (*Gateway)(nil)

type author struct {
	Login string `json:"login"`
}

// RiskNotes lists the pull request's reviews and issue comments, where
// lgtmaybe posts its summary: as a review, or as a comment when it cannot
// review. A review's time is when it was submitted; a comment's is when it
// was last edited.
func (g *Gateway) RiskNotes(ctx context.Context) ([]forge.Note, error) {
	reviews, err := pages[struct {
		User        author    `json:"user"`
		Body        string    `json:"body"`
		SubmittedAt time.Time `json:"submitted_at"`
	}](ctx, g, g.pull()+"/reviews")
	if err != nil {
		return nil, err
	}
	comments, err := pages[struct {
		User      author    `json:"user"`
		Body      string    `json:"body"`
		UpdatedAt time.Time `json:"updated_at"`
	}](ctx, g, g.comments())
	if err != nil {
		return nil, err
	}
	notes := make([]forge.Note, 0, len(reviews)+len(comments))
	for _, r := range reviews {
		notes = append(notes, forge.Note{Author: r.User.Login, Body: r.Body, At: r.SubmittedAt, Review: true})
	}
	for _, c := range comments {
		notes = append(notes, forge.Note{Author: c.User.Login, Body: c.Body, At: c.UpdatedAt})
	}
	return notes, nil
}
