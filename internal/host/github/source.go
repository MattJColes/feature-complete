package github

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const correctionWorkflowPath = ".github/workflows/fc-correction.yml"

type correctionRun struct {
	ID                              int64
	Number                          int64  `json:"run_number"`
	Attempt                         int64  `json:"run_attempt"`
	Workflow                        int64  `json:"workflow_id"`
	Title                           string `json:"display_title"`
	Event, Path, Status, Conclusion string
	Branch                          string    `json:"head_branch"`
	SHA                             string    `json:"head_sha"`
	Started                         time.Time `json:"run_started_at"`
	Updated                         time.Time `json:"updated_at"`
	Repository                      struct {
		ID   int64
		Name string `json:"full_name"`
	}
	HeadRepo struct{ ID int64 } `json:"head_repository"`
}

func (r correctionRun) matches(source PostSource, repo string) bool {
	return r.ID > 0 && r.Number > 0 && r.Attempt == 1 && r.Workflow == source.WorkflowID && r.Path == correctionWorkflowPath &&
		r.Repository.ID == source.RepositoryID && strings.EqualFold(r.Repository.Name, repo) && r.HeadRepo.ID == source.RepositoryID &&
		r.Branch == source.Branch && r.SHA == source.PostSHA && !r.Started.IsZero()
}

// CorrectionSource authenticates the current job. An initial dispatch has
// no parent. For edits, choose the latest publication before checking its
// SHA and expiry so an older valid artifact can never mask a stale parent.
func (g *Gateway) CorrectionSource(ctx context.Context, repoID, currentRun, commentID int64, branch, sha string, now time.Time) (PostSource, time.Time, error) {
	if repoID <= 0 || currentRun <= 0 || commentID < 0 || branch == "" || !fullSHA.MatchString(sha) || now.IsZero() {
		return PostSource{}, time.Time{}, fmt.Errorf("invalid correction workflow coordinates")
	}
	var wf struct {
		ID   int64
		Path string
	}
	if err := g.get(ctx, "/actions/workflows/fc-correction.yml", &wf); err != nil {
		return PostSource{}, time.Time{}, err
	}
	var current correctionRun
	if err := g.get(ctx, fmt.Sprintf("/actions/runs/%d", currentRun), &current); err != nil {
		return PostSource{}, time.Time{}, err
	}
	source := PostSource{RepositoryID: repoID, WorkflowID: wf.ID, Branch: branch, PostSHA: sha}
	title := fmt.Sprintf("fc parent %d", g.loc.Number)
	event := "workflow_dispatch"
	if commentID > 0 {
		title = fmt.Sprintf("fc edit %d %d", g.loc.Number, commentID)
		event = "issue_comment"
	}
	if wf.ID <= 0 || wf.Path != correctionWorkflowPath || current.ID != currentRun || !current.matches(source, g.loc.Repo) ||
		current.Title != title || current.Event != event || current.Status != "in_progress" || current.Started.After(now) {
		return PostSource{}, time.Time{}, fmt.Errorf("untrusted correction workflow run")
	}
	if commentID == 0 {
		return PostSource{}, time.Time{}, nil
	}
	parent, err := g.latestCorrection(ctx, current, now)
	if err != nil {
		return PostSource{}, time.Time{}, err
	}
	if !parent.matches(source, g.loc.Repo) {
		return PostSource{}, time.Time{}, fmt.Errorf("latest correction parent no longer matches")
	}
	source.PostRun, source.Attempt = parent.ID, parent.Attempt
	return g.checkedArtifact(ctx, source, parent.Started, now)
}

func (g *Gateway) latestCorrection(ctx context.Context, current correctionRun, now time.Time) (correctionRun, error) {
	initial := fmt.Sprintf("fc parent %d", g.loc.Number)
	prefix := fmt.Sprintf("fc edit %d ", g.loc.Number)
	var latest correctionRun
	seen := make(map[int64]int64)
	ids := make(map[int64]bool)
	// Cover the 14-day retention plus time between run creation and upload.
	since := url.QueryEscape(">=" + now.UTC().AddDate(0, 0, -15).Format(time.RFC3339))
	total := 0
	for page := 1; page <= 10; page++ {
		var history struct {
			Total int             `json:"total_count"`
			Runs  []correctionRun `json:"workflow_runs"`
		}
		path := fmt.Sprintf("/actions/workflows/%d/runs?per_page=100&page=%d&created=%s", current.Workflow, page, since)
		if err := g.get(ctx, path, &history); err != nil {
			return correctionRun{}, err
		}
		if page == 1 {
			total = history.Total
		}
		if total > 1000 || total != history.Total || len(history.Runs) == 0 {
			break
		}
		for _, run := range history.Runs {
			if run.ID <= 0 || ids[run.ID] || run.Number <= 0 || seen[run.Number] != 0 {
				return correctionRun{}, fmt.Errorf("ambiguous correction workflow history")
			}
			seen[run.Number] = run.ID
			ids[run.ID] = true
			if run.ID == current.ID {
				if run.Number != current.Number || run.Title != current.Title {
					return correctionRun{}, fmt.Errorf("inconsistent current run")
				}
				continue
			}
			if run.Title == current.Title {
				return correctionRun{}, fmt.Errorf("duplicate correction delivery")
			}
			if run.Conclusion != "success" {
				continue
			}
			if run.Title == initial {
				if run.Event != "workflow_dispatch" {
					return correctionRun{}, fmt.Errorf("invalid parent event")
				}
			} else if strings.HasPrefix(run.Title, prefix) {
				suffix := strings.TrimPrefix(run.Title, prefix)
				id, err := strconv.ParseInt(suffix, 10, 64)
				if err != nil || id <= 0 || strconv.FormatInt(id, 10) != suffix || run.Event != "issue_comment" {
					return correctionRun{}, fmt.Errorf("invalid edit event")
				}
			} else {
				continue
			}
			if run.Number >= current.Number || run.Status != "completed" {
				return correctionRun{}, fmt.Errorf("stale correction delivery")
			}
			if run.Number > latest.Number {
				latest = run
			}
		}
		if len(seen) == total && seen[current.Number] == current.ID && latest.ID != 0 {
			return latest, nil
		}
		if len(history.Runs) < 100 {
			break
		}
	}
	return correctionRun{}, fmt.Errorf("missing parent or incomplete correction workflow history")
}

func (g *Gateway) checkedArtifact(ctx context.Context, source PostSource, started, now time.Time) (PostSource, time.Time, error) {
	var list struct {
		Total int `json:"total_count"`
		Files []struct {
			ID      int64
			Name    string
			Expired *bool
			Created time.Time `json:"created_at"`
			Expires time.Time `json:"expires_at"`
			Run     struct {
				ID         int64
				Repository int64  `json:"repository_id"`
				HeadRepo   int64  `json:"head_repository_id"`
				Branch     string `json:"head_branch"`
				SHA        string `json:"head_sha"`
			} `json:"workflow_run"`
		} `json:"artifacts"` //nolint:misspell // GitHub API field.
	}
	name := fmt.Sprintf("fc-checked-%d", g.loc.Number)
	path := fmt.Sprintf("/actions/runs/%d/artifacts?name=%s&per_page=100", source.PostRun, name) //nolint:misspell // GitHub API path.
	if err := g.get(ctx, path, &list); err != nil {
		return PostSource{}, time.Time{}, err
	}
	if list.Total != 1 || len(list.Files) != 1 {
		return PostSource{}, time.Time{}, fmt.Errorf("expected one checked parent artifact")
	}
	f := list.Files[0]
	if f.ID <= 0 || f.Name != name || f.Expired == nil || *f.Expired || !now.Before(f.Expires) || f.Created.Before(started) || f.Created.After(now) ||
		f.Run.ID != source.PostRun || f.Run.Repository != source.RepositoryID || f.Run.HeadRepo != source.RepositoryID ||
		f.Run.SHA != source.PostSHA || f.Run.Branch != source.Branch {
		return PostSource{}, time.Time{}, fmt.Errorf("expired or mismatched checked parent artifact")
	}
	source.ArtifactID = f.ID
	return source, f.Expires, nil
}
