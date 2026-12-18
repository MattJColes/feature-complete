package github

import (
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestWorkflowEditsIncludeDeletedAndRenamedPaths(t *testing.T) {
	for _, file := range []contract.ChangedFile{{PreviousPath: ".github/actions/run/action.yml", Path: "new/action.yml"}, {Path: ".github/workflows/fc-verify.yml", Status: "removed"}} {
		if !WorkflowEdited(".github/workflows/fc-verify.yml", []contract.ChangedFile{file}) {
			t.Errorf("missed %s", file.Path)
		}
	}
}
