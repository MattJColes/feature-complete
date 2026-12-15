package forge_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/forge/forgetest"
)

func TestPRRunKeyMatchesTheExampleRequest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", "contract", "run-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var req contract.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	got, err := forge.PRRunKey(*req.Forge, req.Head.SHA)
	if err != nil {
		t.Fatal(err)
	}
	if got != req.RunKey {
		t.Errorf("PRRunKey = %q, want %q", got, req.RunKey)
	}
}

func TestPRRunKeyRefusesBadParts(t *testing.T) {
	ok := contract.ForgeRef{Kind: "github", Host: "github.com", Repo: "acme/shop", Number: 482}
	sha := "9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253"
	cases := map[string]struct {
		ref contract.ForgeRef
		sha string
	}{
		"unknown forge": {contract.ForgeRef{Kind: "bitbucket", Host: "bitbucket.org", Repo: "a/b", Number: 1}, sha},
		"no number":     {contract.ForgeRef{Kind: "github", Host: "github.com", Repo: "a/b"}, sha},
		"upper host":    {contract.ForgeRef{Kind: "github", Host: "GitHub.com", Repo: "a/b", Number: 1}, sha},
		"space in repo": {contract.ForgeRef{Kind: "github", Host: "github.com", Repo: "a /b", Number: 1}, sha},
		"short sha":     {ok, "9f3c2a7"},
		"not hex":       {ok, "zz3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if k, err := forge.PRRunKey(c.ref, c.sha); err == nil {
				t.Errorf("accepted, gave %q", k)
			}
		})
	}
}

func TestFakeDeclaresEveryCapability(t *testing.T) {
	var g forge.Gateway = &forgetest.Fake{}
	if _, ok := g.(forge.SupportsStickyComment); !ok {
		t.Error("fake lacks SupportsStickyComment")
	}
	if _, ok := g.(forge.SupportsEvidenceUpload); !ok {
		t.Error("fake lacks SupportsEvidenceUpload")
	}
	if _, ok := g.(forge.SupportsInlineFindings); !ok {
		t.Error("fake lacks SupportsInlineFindings")
	}
	if _, ok := g.(forge.SupportsCheckRun); !ok {
		t.Error("fake lacks SupportsCheckRun")
	}
}

func TestFakeRecordsWhatWasPosted(t *testing.T) {
	f := &forgetest.Fake{PR: &forge.PRContext{Title: "t"}}
	ctx := t.Context()
	pr, err := f.PRContext(ctx)
	if err != nil || pr.Title != "t" {
		t.Fatalf("PRContext = %+v, %v", pr, err)
	}
	if err := f.PostSummary(ctx, forge.Summary{HeadSHA: "h", Body: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := f.UpsertStickyComment(ctx, "fc-summary", "one"); err != nil {
		t.Fatal(err)
	}
	if err := f.UpsertStickyComment(ctx, "fc-summary", "two"); err != nil {
		t.Fatal(err)
	}
	if len(f.Summaries) != 1 || f.Sticky["fc-summary"] != "two" {
		t.Errorf("summaries %+v, sticky %+v", f.Summaries, f.Sticky)
	}
}
