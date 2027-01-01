package azuredevops

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// RiskNotes lists the pull request's live text comments. The author is the
// immutable author id, never the mutable display name, so two users sharing a
// display name cannot impersonate the posting identity.
func (g *Gateway) RiskNotes(ctx context.Context) ([]forge.Note, error) {
	threads, err := g.threads(ctx)
	if err != nil {
		return nil, err
	}
	var notes []forge.Note
	for _, thread := range threads {
		if thread.IsDeleted {
			continue
		}
		for _, comment := range thread.Comments {
			if comment.IsDeleted || !isTextComment(comment.CommentType) || comment.Author.ID == "" {
				continue
			}
			notes = append(notes, forge.Note{Author: comment.Author.ID, Body: comment.Content, At: riskTime(comment), Review: false})
		}
	}
	return notes, nil
}

func isTextComment(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return number == 1
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return false
	}
	return strings.EqualFold(text, "text")
}

func riskTime(comment comment) time.Time {
	for _, value := range []string{comment.LastContentUpdatedDate, comment.LastUpdatedDate, comment.PublishedDate} {
		if value == "" {
			continue
		}
		if at, err := time.Parse(time.RFC3339, value); err == nil && !at.IsZero() {
			return at
		}
	}
	return time.Time{}
}
