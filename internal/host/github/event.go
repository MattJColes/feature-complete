package github

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// ReadEvent limits the workflow payload before decoding the fields used by a job.
func ReadEvent(path string, out any) error {
	f, err := os.Open(path) //nolint:gosec // GitHub runner event path
	if err != nil {
		return fmt.Errorf("read GitHub event: %w", err)
	}
	defer f.Close()
	const limit = 25 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return fmt.Errorf("read GitHub event: %w", err)
	}
	if len(data) > limit {
		return fmt.Errorf("GitHub event exceeds 25 MiB")
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode GitHub event: %w", err)
	}
	return nil
}

// PullEvent is the part of pull_request used by the read-only job.
type PullEvent struct {
	Number     int
	Repository struct {
		FullName string `json:"full_name"`
	}
	Pull struct {
		Number     int
		Head, Base revision
		Labels     []struct{ Name string }
	} `json:"pull_request"`
}

// Locator binds the event to the repository supplied by the workflow runner.
func (e *PullEvent) Locator(repo string) (forge.PRLocator, error) {
	if repo == "" || !strings.EqualFold(repo, e.Repository.FullName) || !strings.EqualFold(repo, e.Pull.Base.Repo.FullName) || e.Number < 1 || e.Number != e.Pull.Number || !fullSHA.MatchString(e.Pull.Head.SHA) {
		return forge.PRLocator{}, fmt.Errorf("invalid pull_request event for this repository")
	}
	return forge.PRLocator{Kind: "github", Host: "github.com", Repo: repo, Number: e.Number}, nil
}

// Triggered uses only the merge base's trigger policy.
func (e *PullEvent) Triggered(t *contract.Triggers, files []contract.ChangedFile) (bool, error) {
	labels := []string{"verify"}
	if t != nil && t.Labels != nil {
		labels = t.Labels
	}
	for _, want := range labels {
		for _, got := range e.Pull.Labels {
			if strings.EqualFold(want, got.Name) {
				return true, nil
			}
		}
	}
	if t == nil {
		return false, nil
	}
	for _, pattern := range t.Paths {
		if !doublestar.ValidatePattern(pattern) {
			return false, fmt.Errorf("invalid triggers.paths pattern %q", pattern)
		}
		for _, file := range files {
			if doublestar.MatchUnvalidated(pattern, file.Path) || (file.PreviousPath != "" && doublestar.MatchUnvalidated(pattern, file.PreviousPath)) {
				return true, nil
			}
		}
	}
	return false, nil
}

// VerifyEvent reads a pull request or a default-branch writer dispatch.
func VerifyEvent(path, kind string) (PullEvent, error) {
	var event PullEvent
	if kind == "pull_request" {
		err := ReadEvent(path, &event)
		return event, err
	}
	if kind != "workflow_dispatch" {
		return event, fmt.Errorf("expected a pull_request or workflow_dispatch event")
	}
	var d struct {
		Ref        string
		Repository struct {
			FullName string `json:"full_name"`
			Branch   string `json:"default_branch"`
		}
		Inputs struct {
			PR   string
			Head string `json:"head_sha"`
		}
	}
	if err := ReadEvent(path, &d); err != nil {
		return event, err
	}
	n, err := strconv.Atoi(d.Inputs.PR)
	if err != nil || n <= 0 || strconv.Itoa(n) != d.Inputs.PR || d.Repository.Branch == "" || d.Ref != "refs/heads/"+d.Repository.Branch || !fullSHA.MatchString(d.Inputs.Head) {
		return event, fmt.Errorf("invalid default branch dispatch")
	}
	event.Number = n
	event.Pull.Number = n
	event.Pull.Head.SHA = d.Inputs.Head
	event.Repository.FullName = d.Repository.FullName
	event.Pull.Base.Repo.FullName = d.Repository.FullName
	return event, nil
}
