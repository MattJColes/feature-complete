package azuredevops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

const (
	summaryMarker  = "<!-- fc-summary -->"
	criteriaMarker = "<!-- fc-criteria -->"
)

// PostIssueComment opens a closed general thread on the pull request.
func (g *Gateway) PostIssueComment(ctx context.Context, body string) error {
	payload := map[string]any{
		"comments": []map[string]any{{"parentCommentId": 0, "content": body, "commentType": "text"}},
		"status":   "closed",
	}
	return g.write(ctx, http.MethodPost, g.pull("/threads"), payload)
}

func stickyBody(marker, body string) string {
	return strings.TrimSpace(strings.ReplaceAll(body, marker, "")) + "\n\n" + marker
}

// PostSummary updates the sticky summary for the verified head.
func (g *Gateway) PostSummary(ctx context.Context, s forge.Summary) error {
	if _, err := g.requireHead(ctx, s.HeadSHA); err != nil {
		return err
	}
	return g.sticky(ctx, summaryMarker, s.Body, s.HeadSHA)
}

// UpsertStickyComment updates the posting identity's marked comment.
func (g *Gateway) UpsertStickyComment(ctx context.Context, marker, body string) error {
	if marker != summaryMarker && marker != criteriaMarker {
		return fmt.Errorf("unknown sticky marker")
	}
	return g.sticky(ctx, marker, body, "")
}

// comment and thread are the Azure DevOps shapes shared by sticky comments
// and risk notes, which read the same /threads endpoint.
type comment struct {
	ID          int64
	Content     string
	IsDeleted   bool            `json:"isDeleted"`
	CommentType json.RawMessage `json:"commentType"`
	Author      struct {
		ID          string
		DisplayName string `json:"displayName"`
	}
	LastContentUpdatedDate string `json:"lastContentUpdatedDate"`
	LastUpdatedDate        string `json:"lastUpdatedDate"`
	PublishedDate          string `json:"publishedDate"`
}

type thread struct {
	ID                int64
	IsDeleted         bool `json:"isDeleted"`
	Comments          []comment
	ContinuationToken string `json:"continuationToken"`
}

func (g *Gateway) identity(ctx context.Context) (string, error) {
	var response struct {
		AuthenticatedUser struct {
			ID string `json:"id"`
		} `json:"authenticatedUser"`
	}
	if err := g.getJSON(ctx, g.connectionURL, nil, &response); err != nil {
		return "", err
	}
	if response.AuthenticatedUser.ID == "" {
		return "", fmt.Errorf("missing Azure DevOps posting identity")
	}
	return response.AuthenticatedUser.ID, nil
}

func (g *Gateway) threads(ctx context.Context) ([]thread, error) {
	var response struct {
		Value             []thread `json:"value"`
		ContinuationToken string   `json:"continuationToken"`
	}
	if err := g.getJSON(ctx, g.pull("/threads"), nil, &response); err != nil {
		return nil, err
	}
	if response.ContinuationToken != "" {
		return nil, fmt.Errorf("thread list for Azure DevOps is truncated")
	}
	return response.Value, nil
}

func (g *Gateway) sticky(ctx context.Context, marker, body, headSHA string) error {
	id, err := g.identity(ctx)
	if err != nil {
		return err
	}
	threads, err := g.threads(ctx)
	if err != nil {
		return err
	}
	if headSHA != "" {
		// The head is re-read after listing so a push during the read cannot be overwritten.
		if _, err := g.requireHead(ctx, headSHA); err != nil {
			return err
		}
	}
	body = stickyBody(marker, body)
	var candidate *thread
	for i := range threads {
		t := threads[i]
		if t.IsDeleted || len(t.Comments) == 0 || t.Comments[0].IsDeleted {
			continue
		}
		root := t.Comments[0]
		// The leading newline keeps an empty or whitespace body matchable on rerun.
		if root.Author.ID != id || !strings.HasSuffix("\n"+strings.TrimSpace(root.Content), "\n"+marker) {
			continue
		}
		if candidate == nil || root.ID > candidate.Comments[0].ID || (root.ID == candidate.Comments[0].ID && t.ID > candidate.ID) {
			candidate = &threads[i]
		}
	}
	if candidate == nil {
		return g.PostIssueComment(ctx, body)
	}
	root := candidate.Comments[0]
	path := fmt.Sprintf("%s/threads/%d/comments/%d", g.prURL, candidate.ID, root.ID)
	return g.write(ctx, http.MethodPatch, path, map[string]string{"content": body})
}

// SetCheckRun creates or updates the feature-complete commit status.
func (g *Gateway) SetCheckRun(ctx context.Context, c forge.CheckRun) error {
	state := map[string]string{
		"success":         "succeeded",
		"failure":         "failed",
		"action_required": "failed",
		"neutral":         "notApplicable",
	}[c.Conclusion]
	if state == "" {
		return fmt.Errorf("unknown gate conclusion")
	}
	details := strings.TrimSpace(c.DetailsURL)
	if details != "" {
		u, err := url.Parse(details)
		if err != nil || u.User != nil || u.Scheme != "https" || u.Host != g.loc.Host {
			return fmt.Errorf("expected an Azure DevOps details URL")
		}
	}
	iteration, err := g.requireHead(ctx, c.HeadSHA)
	if err != nil {
		return err
	}
	// A status from another author, or from an earlier iteration, must not
	// suppress the write; a failed identity lookup counts as an unknown author.
	identity, _ := g.identity(ctx)
	var response struct {
		Value []statusEntry `json:"value"`
	}
	if err := g.getJSON(ctx, g.pull("/statuses"), nil, &response); err != nil {
		return err
	}
	description := strings.TrimSpace(c.Title)
	if delivered := newestStatus(response.Value, iteration); delivered != nil &&
		delivered.delivered(state, description, details, identity) {
		return nil
	}
	iteration, err = g.requireHead(ctx, c.HeadSHA)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"state":       state,
		"description": description,
		"context":     map[string]string{"name": verdict.CheckRunName, "genre": verdict.CheckRunName},
		"iterationId": iteration,
	}
	if details != "" {
		payload["targetUrl"] = details
	}
	return g.write(ctx, http.MethodPost, g.pull("/statuses"), payload)
}

type statusEntry struct {
	State       string
	Description string
	TargetURL   string `json:"targetUrl"`
	IterationID int    `json:"iterationId"`
	CreatedBy   struct {
		ID string `json:"id"`
	} `json:"createdBy"`
	UpdatedDate  string `json:"updatedDate"`
	CreationDate string `json:"creationDate"`
	Context      struct {
		Name string
	}
}

// newestStatus is the latest entry for the run's context at the iteration.
// Entries without a parseable date fall back to list order.
func newestStatus(entries []statusEntry, iteration int) *statusEntry {
	var newest *statusEntry
	for i := range entries {
		s := &entries[i]
		if s.Context.Name != verdict.CheckRunName || s.IterationID != iteration {
			continue
		}
		if newest == nil {
			newest = s
			continue
		}
		at, ok := statusTime(*s)
		if !ok {
			continue
		}
		if prev, prevOK := statusTime(*newest); !prevOK || at.After(prev) {
			newest = s
		}
	}
	return newest
}

func statusTime(s statusEntry) (time.Time, bool) {
	for _, value := range []string{s.UpdatedDate, s.CreationDate} {
		if value == "" {
			continue
		}
		if at, err := time.Parse(time.RFC3339, value); err == nil && !at.IsZero() {
			return at, true
		}
	}
	return time.Time{}, false
}

// delivered reports whether the entry already carries the desired state and is
// ours to edit: an entry naming another author, or an unattributed entry while
// our identity lookup failed, never suppresses the write.
func (s *statusEntry) delivered(state, description, details, identity string) bool {
	if s.State != state || strings.TrimSpace(s.Description) != description || strings.TrimSpace(s.TargetURL) != details {
		return false
	}
	if s.CreatedBy.ID == "" {
		return identity != ""
	}
	return s.CreatedBy.ID == identity
}
