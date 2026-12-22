package gitlab

import (
	"context"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

var _ forge.SupportsRiskMarker = (*Gateway)(nil)

// RiskNotes lists the merge request's notes, where lgtmaybe keeps its
// summary. lgtmaybe edits that note in place, so a note's time is its last
// edit. System notes, which GitLab writes itself, are left out.
func (g *Gateway) RiskNotes(ctx context.Context) ([]forge.Note, error) {
	rows, err := pages[struct {
		Author struct {
			Username string `json:"username"`
		} `json:"author"`
		Body      string    `json:"body"`
		System    bool      `json:"system"`
		UpdatedAt time.Time `json:"updated_at"`
	}](ctx, g, g.mr+"/notes")
	if err != nil {
		return nil, err
	}
	notes := make([]forge.Note, 0, len(rows))
	for _, r := range rows {
		if !r.System {
			notes = append(notes, forge.Note{Author: r.Author.Username, Body: r.Body, At: r.UpdatedAt})
		}
	}
	return notes, nil
}
