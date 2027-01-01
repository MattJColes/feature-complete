package gitea

import (
	"testing"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func TestRejectUntrustedOrigin(t *testing.T) {
	loc, err := forge.ParsePRURL("https://gitea.example/owner/repo/pulls/7")
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"http://gitea.example", "https://other.example", "https://gitea.example@other.example", "https://gitea.example/path", "https://gitea.example?q=1", "https://gitea.example#frag"} {
		if _, err := New(loc, server, "fixture"); err == nil {
			t.Errorf("accepted %s", server)
		}
	}
}

func TestAcceptsMatchingOrigin(t *testing.T) {
	loc, err := forge.ParsePRURL("https://gitea.example/owner/repo/pulls/7")
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"https://gitea.example", "https://GITEA.example", "https://gitea.example/"} {
		if _, err := New(loc, server, "fixture"); err != nil {
			t.Errorf("rejected %s: %v", server, err)
		}
	}
}

func TestRejectsBadLocators(t *testing.T) {
	gitlabLoc, err := forge.ParsePRURL("https://gitlab.example/group/demo/-/merge_requests/7")
	if err != nil {
		t.Fatal(err)
	}
	githubLoc, err := forge.ParsePRURL("https://github.com/org/repo/pull/7")
	if err != nil {
		t.Fatal(err)
	}
	quotedLoc, err := forge.ParsePRURL("https://gitea.example/o%23r/repo/pulls/7")
	if err != nil {
		t.Fatal(err)
	}
	giteaLoc, err := forge.ParsePRURL("https://gitea.example/owner/repo/pulls/7")
	if err != nil {
		t.Fatal(err)
	}
	httpLoc, err := forge.ParsePRURL("http://gitea.example/owner/repo/pulls/7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(gitlabLoc, "https://gitlab.example", "fixture"); err == nil {
		t.Error("accepted a gitlab locator")
	}
	if _, err := New(httpLoc, "https://gitea.example", "fixture"); err == nil {
		t.Error("accepted an http locator")
	}
	if _, err := New(githubLoc, "https://github.com", "fixture"); err == nil {
		t.Error("accepted a github locator")
	}
	if _, err := New(giteaLoc, "https://gitea.example", ""); err == nil {
		t.Error("accepted an empty token")
	}
	if _, err := New(quotedLoc, "https://gitea.example", "fixture"); err == nil {
		t.Error("accepted a repo with a fragment character")
	}
}

// Gitea has no upload API and no review-thread API, so the adapter must not
// claim either capability (openspec/specs/forge-posting).
func TestDeclaresOnlyWhatGiteaServes(t *testing.T) {
	var g any = &Gateway{}
	if _, ok := g.(forge.SupportsEvidenceUpload); ok {
		t.Error("gitea declares SupportsEvidenceUpload")
	}
	if _, ok := g.(forge.SupportsInlineFindings); ok {
		t.Error("gitea declares SupportsInlineFindings")
	}
}
