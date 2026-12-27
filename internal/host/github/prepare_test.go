package github

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/artifact"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func TestPrepareCorrectionBindsOriginalEvidenceAndInputs(t *testing.T) {
	in := sampleCorrectionInputs(t)
	req := &in.Request
	old := req.RunKey
	req.Forge.Repo, req.Forge.Number, req.Forge.URL = "acme/app", 7, "https://github.com/acme/app/pull/7"
	req.Head.SHA = testHead
	key, err := forge.PRRunKey(*req.Forge, testHead)
	if err != nil {
		t.Fatal(err)
	}
	req.RunKey = key
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../../examples/report")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "report.json"), filepath.Join(dir, "run-result.json")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, file := range []string{"run-result.json", "evidence/evidence.json"} {
		raw, err := root.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := root.WriteFile(file, []byte(strings.ReplaceAll(string(raw), old, key)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := artifact.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	body := "/fc criteria"
	for _, r := range b.Result.Criteria {
		c := r.Criterion
		body += fmt.Sprintf("\n%d. [%s] Given %s | When %s | Then %s", c.Number, c.Surface, c.Given, c.When, c.Then)
	}
	o := correctionOrigin()
	o.Body = strings.Replace(body, "only March", "only paid March", 1)
	title, description := req.Change.Title, req.Change.Body
	g := correctionGateway(t, func(raw string) string {
		raw = strings.Replace(raw, `"state":"open"`, fmt.Sprintf(`"state":"open","title":%q,"body":%q`, title, description), 1)
		raw = strings.Replace(raw, `"head":{"sha"`, fmt.Sprintf(`"head":{"ref":%q,"sha"`, req.Head.Ref), 1)
		raw = strings.Replace(raw, `"base":{"sha"`, fmt.Sprintf(`"base":{"ref":%q,"sha"`, req.Base.Ref), 1)
		return strings.Replace(raw, fmt.Sprintf("%q", edit), fmt.Sprintf("%q", o.Body), 1)
	})
	digest, err := g.CorrectionInputDigest(in, o.BaseTip)
	if err != nil {
		t.Fatal(err)
	}
	parent := CorrectionParent{Dir: dir, BundleDigest: b.Digest(), InputDigest: digest, Gate: artifact.Gate{BaseURL: "http://app:3000", FailOn: contract.SeverityHigh, Partial: verdict.PartialFail, Allows: func(string) bool { return true }}}
	parent.Origin = o.PostSource
	var event CommentEvent
	if err := json.Unmarshal([]byte(`{"action":"created","repository":{"id":5,"full_name":"acme/app","default_branch":"main"},"issue":{"number":7,"pull_request":{"url":"https://github.com/acme/app/pull/7"}},"sender":{"login":"amy","id":15},"comment":{"id":14,"user":{"type":"User","id":15,"login":"amy"}}}`), &event); err != nil {
		t.Fatal(err)
	}
	prepare := func() (*CorrectionPlan, error) {
		event.Comment.Body = o.Body
		return g.PrepareCorrection(t.Context(), event, in, parent, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	}
	plan, err := prepare()
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Key) != 64 || !slices.Equal(plan.Numbers, []int{2}) || len(plan.Criteria) != 5 || len(plan.Retained) != 4 || len(plan.Items) != 17 || plan.Criteria[1].Expected != nil || plan.Criteria[1].EditedByAuthor == nil || !*plan.Criteria[1].EditedByAuthor {
		t.Fatalf("invalid correction: %+v", plan)
	}
	child, err := plan.Request(in.Request, time.Now().Add(time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if child.Correction.Key != plan.Key || child.Correction.CommentID != 14 || child.Correction.ArtifactID != 13 || child.Correction.CommentDigest == event.Comment.Body || !slices.Equal(child.Rerun, []int{2}) || child.Criteria[1].Expected.Kind != "unsupported" || plan.Criteria[1].Expected != nil || in.Request.Correction != nil {
		t.Fatal("incorrect correction request or mutated source")
	}
	if _, err := plan.Request(in.Request, time.Now().Add(-time.Hour), time.Now()); err == nil {
		t.Fatal("accepted expired evidence")
	}

	for _, it := range plan.Items {
		if it.CriterionID == "ac-2" || it.Stage != contract.StageExercise {
			t.Fatal("retained unrelated proof")
		}
	}
	event.Action = "edited"
	if p, err := prepare(); err == nil || p != nil {
		t.Fatal("accepted edited event")
	}
	event.Action = "created"
	event.Sender.ID++
	if p, err := prepare(); err == nil || p != nil {
		t.Fatal("accepted another sender")
	}
	event.Sender.ID--
	again, err := prepare()
	if err != nil || again.Key != plan.Key {
		t.Fatalf("unstable retry: %v", err)
	}
	o.Body += " "
	different, err := prepare()
	if err != nil || different.Key == plan.Key {
		t.Fatalf("lost exact comment identity: %v", err)
	}
	o.Body = body + "\n6. [cli] Given a file | When I export | Then a CSV downloads"
	if p, err := prepare(); err == nil || p != nil {
		t.Fatal("accepted a disabled surface")
	}
	o.Body = strings.Replace(o.Body, "6. [cli]", "6. [api]", 1)
	if p, err := prepare(); err != nil || !slices.Equal(p.Numbers, []int{6}) {
		t.Fatalf("enabled addition: %v", err)
	}
	o.Body = body
	if p, err := prepare(); err == nil || p != nil {
		t.Fatal("accepted no-op")
	}
	o.Body = strings.Replace(body, "only March", "only paid March", 1)
	for _, field := range []*string{&title, &description} {
		old := *field
		*field += "changed"
		if p, err := prepare(); err == nil || p != nil {
			t.Error("accepted changed live metadata")
		}
		*field = old
	}
	in.Diff += "changed"
	if p, err := prepare(); err == nil || p != nil {
		t.Fatal("accepted changed inputs")
	}
	in.Diff = strings.TrimSuffix(in.Diff, "changed")
	parent.BundleDigest = digest
	if p, err := prepare(); err == nil || p != nil {
		t.Fatal("accepted another bundle")
	}
}
