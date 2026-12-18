package forge

import "testing"

// Shared cases from lgtmaybe 700e63c tests/core/test_forge.py.
func TestParsePRURL(t *testing.T) {
	for _, tc := range []struct{ raw, kind, repo string }{
		{"github.com/org/repo/pull/42/files?x=y", "github", "org/repo"},
		{"https://gitlab.example.com/grp/sub/proj/-/merge_requests/42", "gitlab", "grp/sub/proj"},
		{"http://forge.example:3000/org/repo/pulls/42", "gitea", "org/repo"},
		{"https://dev.azure.com/acme/My%20Project/_git/api/pullrequest/42", "azure-devops", "acme/My Project/api"},
		{"https://acme.visualstudio.com/_git/api/pullrequest/42", "azure-devops", "acme/api/api"},
	} {
		got, err := ParsePRURL(tc.raw)
		if err != nil || got.Kind != tc.kind || got.Repo != tc.repo || got.Number != 42 {
			t.Errorf("%s: %+v %v", tc.raw, got, err)
		}
	}
	for _, s := range []string{"github.com/org/repo/pull/0", "other.test/org/repo/pull/42", "ftp://github.com/o/r/pull/1", "dev.azure.com/acme/%2E%2E/_git/api/pullrequest/1", "github.com/o%2Fr/repo/pull/2", "https://name@github.com/o/r/pull/1"} {
		if _, err := ParsePRURL(s); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
