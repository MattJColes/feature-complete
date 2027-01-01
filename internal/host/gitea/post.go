package gitea

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

var (
	_ forge.Gateway               = (*Gateway)(nil)
	_ forge.SupportsStickyComment = (*Gateway)(nil)
	_ forge.SupportsCheckRun      = (*Gateway)(nil)
)

const (
	summaryMarker  = "<!-- fc-summary -->"
	criteriaMarker = "<!-- fc-criteria -->"
)

func (g *Gateway) issues() string { return g.api + "/issues/" + strconv.Itoa(g.loc.Number) }

// write posts without retries: an ambiguous failure may already have landed.
func (g *Gateway) write(ctx context.Context, method, path string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode Gitea request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.origin+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("prepare Gitea write: %w", err)
	}
	req.Header.Set("Authorization", "token "+g.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("gitea %s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("gitea %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	return nil
}

// viewer is the login this token posts as. An unknown identity fails closed:
// every sticky write errors rather than risk editing another user's comment.
func (g *Gateway) viewer(ctx context.Context) (string, error) {
	raw, _, err := g.get(ctx, "/user")
	if err != nil {
		return "", err
	}
	var me struct {
		Login string
	}
	if err := json.Unmarshal(raw, &me); err != nil {
		return "", fmt.Errorf("decode Gitea user: %w", err)
	}
	if me.Login == "" {
		return "", fmt.Errorf("missing Gitea posting identity")
	}
	return me.Login, nil
}

func (g *Gateway) requireHead(ctx context.Context, sha string) error {
	m, err := g.metadata(ctx)
	if err != nil {
		return err
	}
	if m.Head.SHA != sha || (len(sha) != 40 && len(sha) != 64) || strings.Trim(sha, "0123456789abcdef") != "" {
		return fmt.Errorf("expected the current Gitea pull request head")
	}
	return nil
}

// PostIssueComment adds a standalone pull request comment.
func (g *Gateway) PostIssueComment(ctx context.Context, body string) error {
	return g.write(ctx, http.MethodPost, g.issues()+"/comments", map[string]string{"body": body})
}

func stickyBody(marker, body string) string {
	return strings.TrimSpace(strings.ReplaceAll(body, marker, "")) + "\n\n" + marker
}

// PostSummary updates the authenticated user's comment for the verified head.
func (g *Gateway) PostSummary(ctx context.Context, s forge.Summary) error {
	if err := g.requireHead(ctx, s.HeadSHA); err != nil {
		return err
	}
	return g.sticky(ctx, summaryMarker, s.Body, s.HeadSHA)
}

// UpsertStickyComment edits only the posting user's marked comments.
func (g *Gateway) UpsertStickyComment(ctx context.Context, marker, body string) error {
	if marker != summaryMarker && marker != criteriaMarker {
		return fmt.Errorf("unknown sticky marker")
	}
	return g.sticky(ctx, marker, body, "")
}

func (g *Gateway) sticky(ctx context.Context, marker, body, sha string) error {
	login, err := g.viewer(ctx)
	if err != nil {
		return err
	}
	comments, err := pages[struct {
		ID   int64
		Body string
		User struct{ Login string }
	}](ctx, g, g.issues()+"/comments")
	if err != nil {
		return err
	}
	if sha != "" {
		if err := g.requireHead(ctx, sha); err != nil {
			return err
		}
	}
	body = stickyBody(marker, body)
	// Several owned comments can carry the marker; edit the newest (highest ID).
	best := -1
	for i, c := range comments {
		if c.ID > 0 && c.User.Login == login && strings.HasSuffix("\n"+strings.TrimSpace(c.Body), "\n"+marker) {
			if best < 0 || c.ID > comments[best].ID {
				best = i
			}
		}
	}
	if best >= 0 {
		if comments[best].Body == body {
			return nil
		}
		return g.write(ctx, http.MethodPatch, g.api+"/issues/comments/"+strconv.FormatInt(comments[best].ID, 10), map[string]string{"body": body})
	}
	return g.PostIssueComment(ctx, body)
}

// SetCheckRun maps gate conclusions onto Gitea commit states, skipping a
// matching status already delivered for this head.
func (g *Gateway) SetCheckRun(ctx context.Context, c forge.CheckRun) error {
	// Gitea combines warning as a failure; the gate contract says a neutral
	// conclusion must not fail, so it maps to success.
	state := map[string]string{"success": "success", "failure": "failure", "action_required": "failure", "neutral": "success"}[c.Conclusion]
	if state == "" {
		return fmt.Errorf("unknown gate conclusion")
	}
	details := strings.TrimSpace(c.DetailsURL)
	if details != "" {
		u, err := url.Parse(details)
		if err != nil || u.User != nil || u.Scheme != "https" || u.Host != g.loc.Host {
			return fmt.Errorf("expected a Gitea details URL")
		}
	}
	if err := g.requireHead(ctx, c.HeadSHA); err != nil {
		return err
	}
	rows, err := pages[struct {
		State, Status string
		Context       string
		Description   string
		TargetURL     string `json:"target_url"`
	}](ctx, g, g.api+"/commits/"+c.HeadSHA+"/statuses")
	if err != nil {
		return err
	}
	description := c.Title
	if r := []rune(description); len(r) > 255 {
		description = string(r[:255])
	}
	// Gitea stores trimmed descriptions and URLs; compare and send them so.
	description = strings.TrimSpace(description)
	for _, s := range rows {
		if s.Context != verdict.CheckRunName {
			continue
		}
		got := s.State
		if got == "" {
			got = s.Status
		}
		if got == state && s.Description == description && s.TargetURL == details {
			return nil
		}
		break
	}
	payload := map[string]any{"state": state, "context": verdict.CheckRunName, "description": description}
	if details != "" {
		payload["target_url"] = details
	}
	if err := g.requireHead(ctx, c.HeadSHA); err != nil {
		return err
	}
	return g.write(ctx, http.MethodPost, g.api+"/statuses/"+c.HeadSHA, payload)
}
