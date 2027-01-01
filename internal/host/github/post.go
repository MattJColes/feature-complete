package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/comment"
	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

type posted struct {
	ID   int64
	Body string
	User struct{ Login string }
}

func (g *Gateway) viewer(ctx context.Context) (string, error) {
	if g.opts.Login != "" {
		return g.opts.Login, nil
	}
	data, _, status, err := g.requestWithRetries(ctx, http.MethodGet, "/user", jsonType, nil, 0)
	if err != nil {
		// Inside GitHub Actions GITHUB_TOKEN is the job's installation token,
		// and /user answers 403 for it; the account it posts as is the
		// Actions app. Outside Actions a 403 (a token missing read:user) is
		// an error, not proof of that identity.
		if status == http.StatusForbidden && os.Getenv("GITHUB_ACTIONS") == "true" {
			return "github-actions[bot]", nil
		}
		return "", err
	}
	var user struct{ Login string }
	if err := json.Unmarshal(data, &user); err != nil {
		return "", fmt.Errorf("decode /user: %w", err)
	}
	if user.Login == "" {
		return "", fmt.Errorf("posting login required")
	}
	return user.Login, nil
}

// PostIssueComment posts one standalone comment.
func (g *Gateway) PostIssueComment(ctx context.Context, body string) error {
	return g.write(ctx, http.MethodPost, g.comments(), map[string]string{"body": body})
}

func (g *Gateway) marker(name string) string {
	return "<!-- " + g.opts.MarkerPrefix + "-" + name + " -->"
}

// PostSummary keeps one summary across heads.
func (g *Gateway) PostSummary(ctx context.Context, s forge.Summary) error {
	return g.UpsertStickyComment(ctx, g.marker("summary"), s.Body)
}

func stickyBody(marker, body string) string {
	return strings.TrimSpace(strings.ReplaceAll(body, marker, "")) + "\n\n" + marker
}

// UpsertStickyComment only edits a marker owned by the posting account.
func (g *Gateway) UpsertStickyComment(ctx context.Context, marker, body string) error {
	if marker != g.marker("summary") && marker != g.marker("criteria") {
		return fmt.Errorf("unknown sticky marker")
	}
	login, err := g.viewer(ctx)
	if err != nil {
		return err
	}
	rows, err := pages[posted](ctx, g, g.comments())
	if err != nil {
		return err
	}
	body = stickyBody(marker, body)
	for _, row := range rows {
		if row.ID > 0 && row.User.Login == login && strings.HasSuffix("\n"+strings.TrimSpace(row.Body), "\n"+marker) {
			return g.write(ctx, http.MethodPatch, fmt.Sprintf("/issues/comments/%d", row.ID), map[string]string{"body": body})
		}
	}
	return g.PostIssueComment(ctx, body)
}

// SetCheckRun updates only a check with the configured name on this head.
func (g *Gateway) SetCheckRun(ctx context.Context, c forge.CheckRun) error {
	if !fullSHA.MatchString(c.HeadSHA) {
		return fmt.Errorf("invalid check head")
	}
	runs, err := pages[struct {
		ID   int64
		Name string
		SHA  string `json:"head_sha"`
	}](ctx, g, "/commits/"+c.HeadSHA+"/check-runs")
	if err != nil {
		return err
	}
	payload := map[string]any{"name": g.opts.CheckName, "status": "completed", "conclusion": c.Conclusion, "output": map[string]string{"title": c.Title, "summary": c.Summary}}
	if c.DetailsURL != "" {
		payload["details_url"] = c.DetailsURL
	}
	for _, run := range runs {
		if run.ID > 0 && run.Name == g.opts.CheckName && run.SHA == c.HeadSHA {
			return g.write(ctx, http.MethodPatch, fmt.Sprintf("/check-runs/%d", run.ID), payload)
		}
	}
	payload["head_sha"] = c.HeadSHA
	return g.write(ctx, http.MethodPost, "/check-runs", payload)
}

var fullSHA = regexp.MustCompile(`^[a-f0-9]{40,64}$`)

// PostInlineFindings uses both lgtmaybe keys so a reworded title or moved
// line need not open another conversation.
func (g *Gateway) PostInlineFindings(ctx context.Context, sha string, findings []contract.Finding) error {
	if !fullSHA.MatchString(sha) {
		return fmt.Errorf("invalid inline head")
	}
	login, err := g.viewer(ctx)
	if err != nil {
		return err
	}
	target := g.pull() + "/comments"
	rows, err := pages[posted](ctx, g, target)
	if err != nil {
		return err
	}
	stamp := regexp.MustCompile(`<!-- ` + g.opts.MarkerPrefix + `-finding:([a-f0-9]{12}) -->(?:\s*<!-- ` + g.opts.MarkerPrefix + `-identity:([a-f0-9]{12}) -->)?\s*$`)
	var unmatched [][2]string
	for _, row := range rows {
		if ids := stamp.FindStringSubmatch(row.Body); row.User.Login == login && ids != nil {
			unmatched = append(unmatched, [2]string{ids[1], ids[2]})
		}
	}
	for _, f := range findings {
		if f.Path == "" || f.Line < 1 || (f.Anchored != nil && !*f.Anchored) {
			continue
		}
		side := strings.ToUpper(f.Side)
		if side == "" {
			side = "RIGHT"
		}
		fingerprint, identity := render.FindingIDs(f, side)
		// A repeated title or code fragment can identify several findings.
		// Each existing comment accounts for just one occurrence.
		i := slices.IndexFunc(unmatched, func(pair [2]string) bool { return pair[1] == identity })
		if i < 0 {
			i = slices.IndexFunc(unmatched, func(pair [2]string) bool { return pair[0] == fingerprint })
		}
		if i >= 0 {
			unmatched = slices.Delete(unmatched, i, i+1)
			continue
		}
		title := comment.Prose(f.Title)
		if f.Rule == "revert-check-pass" || f.Rule == "weak-test" {
			title += " (" + f.Rule + ")"
		}
		body := fmt.Sprintf("**%s**\n\n%s\n\n<!-- %s-finding:%s -->\n<!-- %s-identity:%s -->", title, comment.Prose(f.Body), g.opts.MarkerPrefix, fingerprint, g.opts.MarkerPrefix, identity)
		if err := g.write(ctx, http.MethodPost, target, map[string]any{"commit_id": sha, "path": f.Path, "line": f.Line, "side": side, "body": body}); err != nil {
			return err
		}
	}
	return nil
}
