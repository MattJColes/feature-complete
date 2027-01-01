package gitea

import (
	"context"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

var _ forge.SupportsRiskMarker = (*Gateway)(nil)

// RiskNotes lists the pull request's comments, where lgtmaybe keeps its
// summary on Gitea. lgtmaybe edits that comment in place, so a comment's time
// is its last edit. A comment whose author was deleted carries no user and is
// left out: without an author it can never be lgtmaybe's.
func (g *Gateway) RiskNotes(ctx context.Context) ([]forge.Note, error) {
	rows, err := pages[struct {
		User      *struct{ Login string } `json:"user"`
		Body      string
		UpdatedAt time.Time `json:"updated_at"`
	}](ctx, g, g.issues()+"/comments")
	if err != nil {
		return nil, err
	}
	notes := make([]forge.Note, 0, len(rows))
	for _, r := range rows {
		if r.User == nil || r.User.Login == "" {
			continue
		}
		notes = append(notes, forge.Note{Author: r.User.Login, Body: r.Body, At: r.UpdatedAt})
	}
	return notes, nil
}
