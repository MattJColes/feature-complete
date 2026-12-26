package gitlab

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

func (g *Gateway) write(ctx context.Context, method, path string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode GitLab request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.origin+"/api/v4"+path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("prepare GitLab write: %w", err)
	}
	req.Header.Set("PRIVATE-TOKEN", g.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("GitLab %s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitLab %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	return nil
}

type author struct{ ID int64 }

func (g *Gateway) viewer(ctx context.Context) (int64, error) {
	data, _, err := g.get(ctx, "/user")
	if err != nil {
		return 0, err
	}
	var me author
	if err := json.Unmarshal(data, &me); err != nil {
		return 0, fmt.Errorf("decode GitLab user: %w", err)
	}
	if me.ID <= 0 {
		return 0, fmt.Errorf("missing GitLab posting identity")
	}
	return me.ID, nil
}

func (g *Gateway) requireHead(ctx context.Context, sha string) error {
	m, err := g.metadata(ctx)
	if err != nil {
		return err
	}
	if m.SHA != sha || (len(sha) != 40 && len(sha) != 64) || strings.Trim(sha, "0123456789abcdef") != "" {
		return fmt.Errorf("expected the current GitLab merge request head")
	}
	return nil
}

// PostIssueComment adds a standalone merge request note.
func (g *Gateway) PostIssueComment(ctx context.Context, body string) error {
	return g.write(ctx, http.MethodPost, g.mr+"/notes", map[string]string{"body": body})
}

const summaryMarker = "<!-- fc-summary -->"

// PostSummary updates the authenticated user's note for the verified head.
func (g *Gateway) PostSummary(ctx context.Context, s forge.Summary) error {
	if err := g.requireHead(ctx, s.HeadSHA); err != nil {
		return err
	}
	return g.sticky(ctx, summaryMarker, s.Body, s.HeadSHA)
}

// UpsertStickyComment edits only the posting user's marked notes.
func (g *Gateway) UpsertStickyComment(ctx context.Context, marker, body string) error {
	if marker != summaryMarker && marker != "<!-- fc-criteria -->" {
		return fmt.Errorf("unknown sticky marker")
	}
	return g.sticky(ctx, marker, body, "")
}

func (g *Gateway) sticky(ctx context.Context, marker, body, sha string) error {
	id, err := g.viewer(ctx)
	if err != nil {
		return err
	}
	notes, err := pages[struct {
		ID     int64
		Body   string
		Author author
	}](ctx, g, g.mr+"/notes")
	if err != nil {
		return err
	}
	if sha != "" {
		if err := g.requireHead(ctx, sha); err != nil {
			return err
		}
	}
	body = strings.TrimSpace(strings.ReplaceAll(body, marker, "")) + "\n\n" + marker
	for _, n := range notes {
		if n.ID > 0 && n.Author.ID == id && strings.HasSuffix("\n"+strings.TrimSpace(n.Body), "\n"+marker) {
			if n.Body == body {
				return nil
			}
			return g.write(ctx, http.MethodPut, g.mr+"/notes/"+strconv.FormatInt(n.ID, 10), map[string]string{"body": body})
		}
	}
	return g.PostIssueComment(ctx, body)
}

// SetCheckRun maps gate conclusions to GitLab commit states, skipping a
// matching status already delivered by the same account.
func (g *Gateway) SetCheckRun(ctx context.Context, c forge.CheckRun) error {
	state := map[string]string{"success": "success", "failure": "failed", "action_required": "failed", "neutral": "skipped"}[c.Conclusion]
	if state == "" {
		return fmt.Errorf("unknown gate conclusion")
	}
	if c.DetailsURL != "" {
		u, err := url.Parse(c.DetailsURL)
		if err != nil || u.User != nil || u.Scheme != "https" || u.Host != g.loc.Host {
			return fmt.Errorf("expected a GitLab details URL")
		}
	}
	if err := g.requireHead(ctx, c.HeadSHA); err != nil {
		return err
	}
	id, err := g.viewer(ctx)
	if err != nil {
		return err
	}
	rows, err := pages[struct {
		SHA, Name, Status, Description string
		URL                            string `json:"target_url"`
		Author                         author
	}](ctx, g, g.project+"/repository/commits/"+c.HeadSHA+"/statuses")
	if err != nil {
		return err
	}
	for _, s := range rows {
		if s.Author.ID == id && s.SHA == c.HeadSHA && s.Name == verdict.CheckRunName {
			if s.Status == state && s.Description == c.Title && s.URL == c.DetailsURL {
				return nil
			}
			break
		}
	}
	payload := map[string]string{"name": verdict.CheckRunName, "state": state, "description": c.Title}
	if c.DetailsURL != "" {
		payload["target_url"] = c.DetailsURL
	}
	if err := g.requireHead(ctx, c.HeadSHA); err != nil {
		return err
	}
	return g.write(ctx, http.MethodPost, g.project+"/statuses/"+c.HeadSHA, payload)
}
