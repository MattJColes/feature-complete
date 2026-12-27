package github

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func sampleCorrectionInputs(t *testing.T) CorrectionInputs {
	t.Helper()
	raw, err := os.ReadFile("../../../examples/contract/run-request.json")
	if err != nil {
		t.Fatal(err)
	}
	in := CorrectionInputs{Diff: "diff", FeatureMap: []byte("map"), HostVersion: "0.1.0", RunnerVersion: "0.1.0"}
	if err := json.Unmarshal(raw, &in.Request); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestCorrectionInputDigest(t *testing.T) {
	g := &Gateway{loc: forge.PRLocator{Kind: "github", Host: "github.com", Repo: "acme/ledgerly", Number: 482}}
	digest := func(in CorrectionInputs, tip string) string {
		t.Helper()
		d, err := g.CorrectionInputDigest(in, tip)
		if err != nil || len(d) != 64 {
			t.Fatalf("digest %q, error %v", d, err)
		}
		return d
	}
	in := sampleCorrectionInputs(t)
	want := digest(in, testBase)
	in.Request.CreatedAt = in.Request.CreatedAt.Add(time.Hour)
	in.Request.Workspace.Dir = "/another/runner"
	t.Setenv("GITHUB_EVENT_NAME", "issue_comment")
	t.Setenv("GITHUB_RUN_ID", "12345")
	if digest(in, testBase) != want {
		t.Fatal("job metadata affected correction inputs")
	}
	if digest(in, testHead) == want {
		t.Fatal("base tip change ignored")
	}
	for name, edit := range map[string]func(*CorrectionInputs){
		"merge base":  func(i *CorrectionInputs) { i.Request.Base.SHA = testBase },
		"description": func(i *CorrectionInputs) { i.Request.Change.Body += "." },
		"manifest":    func(i *CorrectionInputs) { i.Request.Manifest.Model.Model = "new" },
		"model":       func(i *CorrectionInputs) { i.Request.Model.Model = "new" },
		"diff":        func(i *CorrectionInputs) { i.Diff += "\n" },
		"map":         func(i *CorrectionInputs) { i.FeatureMap = []byte("map\n") },
		"host":        func(i *CorrectionInputs) { i.HostVersion = "0.2.0" },
		"runner":      func(i *CorrectionInputs) { i.RunnerVersion = "0.2.0" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := sampleCorrectionInputs(t)
			edit(&changed)
			if digest(changed, testBase) == want {
				t.Fatal("change ignored")
			}
		})
	}
}

func TestCorrectionInputDigestRejectsUnboundRequests(t *testing.T) {
	g := &Gateway{loc: forge.PRLocator{Kind: "github", Host: "github.com", Repo: "acme/ledgerly", Number: 482}}
	if d, err := g.CorrectionInputDigest(sampleCorrectionInputs(t), "main"); err == nil || d != "" {
		t.Fatal("accepted a moving base tip")
	}
	for name, edit := range map[string]func(*CorrectionInputs){
		"other repository": func(i *CorrectionInputs) {
			i.Request.Forge.Repo = "other/repo"
			i.Request.RunKey = strings.Replace(i.Request.RunKey, "acme/ledgerly", "other/repo", 1)
		},
		"other pull": func(i *CorrectionInputs) {
			i.Request.Forge.Number++
			i.Request.RunKey = strings.Replace(i.Request.RunKey, "/482/", "/483/", 1)
		},
		"fork":            func(i *CorrectionInputs) { *i.Request.Forge.FromFork = true },
		"unknown fork":    func(i *CorrectionInputs) { i.Request.Forge.FromFork = nil },
		"missing forge":   func(i *CorrectionInputs) { i.Request.Forge = nil },
		"local":           func(i *CorrectionInputs) { i.Request.Mode = "local" },
		"head manifest":   func(i *CorrectionInputs) { i.Request.ManifestSource = "head" },
		"stale key":       func(i *CorrectionInputs) { i.Request.Head.SHA = testHead },
		"restart key":     func(i *CorrectionInputs) { i.Request.RunKey += "/r/1" },
		"base":            func(i *CorrectionInputs) { i.Request.Base.SHA = "main" },
		"contract":        func(i *CorrectionInputs) { i.Request.ContractVersion = "5.1" },
		"rules":           func(i *CorrectionInputs) { i.Request.RulesVersion++ },
		"missing host":    func(i *CorrectionInputs) { i.HostVersion = "" },
		"missing runner":  func(i *CorrectionInputs) { i.RunnerVersion = " " },
		"missing map":     func(i *CorrectionInputs) { i.FeatureMap = nil },
		"rerun":           func(i *CorrectionInputs) { i.Request.Rerun = []int{1} },
		"invalid request": func(i *CorrectionInputs) { i.Request.Change.Files = nil },
	} {
		t.Run(name, func(t *testing.T) {
			in := sampleCorrectionInputs(t)
			edit(&in)
			if d, err := g.CorrectionInputDigest(in, testBase); err == nil || d != "" {
				t.Fatal("unexpected digest for invalid input")
			}
		})
	}
}
