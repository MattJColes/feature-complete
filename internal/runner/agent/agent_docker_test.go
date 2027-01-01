package agent_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/runner/agent"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
	"github.com/MattJColes/feature-complete/internal/runner/capture"
	"github.com/MattJColes/feature-complete/internal/runner/model"
	"github.com/MattJColes/feature-complete/internal/runner/runtime"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

// TestCriteriaAgainstTheInvoicesApp boots the invoices app and runs one ui
// and one api criterion through the agent with a scripted model: the
// browser in its container on the run network, the HTTP tool dialling the
// app by its service name.
func TestCriteriaAgainstTheInvoicesApp(t *testing.T) {
	sandboxtest.RequireDocker(t)
	ff, err := capture.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg: %v", err)
	}
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	m := opts.Manifest
	sb, err := sandbox.Boot(t.Context(), opts)
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	t.Cleanup(func() { _ = sb.Close(context.WithoutCancel(t.Context())) })

	lock, err := browser.NewLock(m.App.BaseURL, m.App.ExtraOrigins)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := browser.InstallDriver(log)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := sb.StartBrowser(t.Context(), sandbox.BrowserOptions{DriverDir: driver, Hosts: lock.Hosts()})
	if err != nil {
		t.Fatalf("StartBrowser: %v\n%s", err, log)
	}
	b, err := browser.Connect(t.Context(), endpoint, driver, lock, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })

	base := strings.TrimSuffix(m.App.BaseURL, "/")
	admin := m.Auth.Users[0]
	pw, err := sb.Password(t.Context(), admin)
	if err != nil {
		t.Fatal(err)
	}
	state, err := b.Login(t.Context(), browser.LoginOptions{Role: admin.Role, Mode: "ui", URL: base + "/login", Email: admin.Email, Password: pw})
	if err != nil {
		t.Fatal(err)
	}

	evidence := t.TempDir()
	w, err := capture.NewWriter(evidence, "fc/1/local/0123456789ab/0123456789abcdef0123456789abcdef01234567/0123456789ab", []string{pw}, capture.DefaultCaps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	rt := runtime.NewMemory(runtime.Workflows{})
	all := tools.Set(tools.HTTP{}, tools.Check{}, tools.Browser{})

	t.Run("a ui criterion ends with a proposal and sufficient evidence", func(t *testing.T) {
		m := &scripted{turns: [][]model.ToolCall{
			{use("browser", `{"action": "navigate", "url": "/"}`)},
			{use("browser", `{"action": "fill", "role": "textbox", "name": "Nickname", "value": "x"}`)},
			{use("browser", `{"action": "fill", "role": "textbox", "name": "Customer", "value": "Acme"}`)},
			{use("browser", `{"action": "fill", "role": "spinbutton", "name": "Amount (cents)", "value": "500"}`)},
			{use("browser", `{"action": "click", "role": "button", "name": "Create invoice"}`)},
			{use("browser", `{"action": "snapshot"}`)},
			{use("check", `{"evidence_id":"{{first}}","page_url":"/"}`)},
			{use("propose", `{"status": "verified", "evidence_ids": ["{{first}}"], "reasoning": "the list shows the new invoice"}`)},
		}}
		cfg := agent.Config{Runtime: rt, Model: m, ModelName: "main-model", Tools: all, MaxTurns: 8}
		env := &tools.Env{
			Criterion: contract.Criterion{ID: "ac-1", Number: 1, Surface: contract.SurfaceUI, Source: "stated", Role: "admin",
				Given: "an admin on the invoices page", When: "they create an invoice for Acme of 500 cents",
				Then: "the list shows #1 Acme: 500 cents"},
			Attempt: 1, BaseURL: base, Lock: lock, Evidence: w,
		}
		// The scratch folder is named as live names it, per criterion and
		// attempt, and does not exist yet: the attempt makes it.
		res, err := agent.UIAttempt(t.Context(), cfg, env, "", "box-1", agent.UI{
			Browser: b, State: state, FFmpeg: ff, Scratch: filepath.Join(t.TempDir(), "scratch", "ac-1", "a1"),
		})
		if err != nil {
			t.Fatalf("UIAttempt: %v\n%s", err, log)
		}
		out := res.Outcome
		if res.Stale || out.Proposal.Status != contract.StatusVerified || out.Actions != 5 {
			t.Fatalf("result = %+v, outcome = %+v", res, out)
		}
		missing := m.sent[2].Messages[len(m.sent[2].Messages)-1].ToolResults[0]
		if !missing.IsError || !strings.HasPrefix(missing.Content, "fill failed") {
			t.Errorf("an element is found by its role and name, so Nickname is missing: %+v", missing)
		}
		snap := m.sent[6].Messages[len(m.sent[6].Messages)-1].ToolResults[0].Content
		if !strings.Contains(snap, "#1 Acme: 500 cents") {
			t.Errorf("the snapshot after the click must show the new invoice:\n%s", snap)
		}
		kinds := map[contract.EvidenceKind]contract.EvidenceItem{}
		for _, it := range out.Items {
			kinds[it.Kind] = it
		}
		if kinds[contract.EvidenceCheck].Outcome != "pass" {
			t.Errorf("expected a recorded redirect back to the list: %s", describe(out.Items))
		}
		photo, video, trace := kinds[contract.EvidencePhoto], kinds[contract.EvidenceVideo], kinds[contract.EvidenceTrace]
		if photo.AfterLastAction == nil || !*photo.AfterLastAction {
			t.Errorf("no photo after the last action: %+v", photo)
		}
		if video.MediaType != "video/mp4" || video.Actions == nil || *video.Actions != 5 {
			t.Errorf("video = %+v", video)
		}
		if trace.Actions == nil || *trace.Actions < 5 {
			t.Errorf("trace = %+v", trace)
		}
		if _, ok := kinds[contract.EvidencePreview]; !ok {
			t.Error("no preview")
		}
		if har := kinds[contract.EvidenceNetwork]; har.Subkind != "har" || har.Redaction != contract.RedactionApplied ||
			har.RequestsCompleted == nil || *har.RequestsCompleted < 2 {
			t.Errorf("HAR = %+v, want the page load and the form post counted", har)
		}
		// Every item the attempt recorded must meet the contract, or fcx
		// rejects the run's evidence_recorded events.
		v, err := contract.NewValidator()
		if err != nil {
			t.Fatal(err)
		}
		idx, err := json.Marshal(w.Index())
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Validate(contract.KindEvidenceIndex, idx); err != nil {
			t.Errorf("the evidence index breaks the contract: %v", err)
		}
		if !verdict.Sufficient(contract.SurfaceUI, out.Items) {
			t.Errorf("the attempt's evidence is not sufficient for a ui criterion: %+v", out.Items)
		}
		for _, it := range out.Items {
			if _, data, err := w.Read(it.ID); err != nil || strings.Contains(string(data), pw) {
				t.Errorf("%s %s: the admin's password is in the evidence, or it cannot be read: %v", it.ID, it.Path, err)
			}
		}
		// Loop tool calls are recorded steps, so their items are committed as
		// they land. The finish items (photo, video, preview, trace, HAR) ride
		// with the attempt's outcome and are committed by the step that
		// records the attempt, so a crash before then lets a rerun reclaim
		// their files instead of failing on a path already indexed.
		resumed, err := capture.NewWriter(evidence, "fc/1/local/0123456789ab/0123456789abcdef0123456789abcdef01234567/0123456789ab", nil, capture.DefaultCaps())
		if err != nil {
			t.Fatal(err)
		}
		committed := map[string]bool{}
		for _, it := range resumed.Index().Items {
			committed[it.ID] = true
		}
		for _, it := range out.Items {
			finishItem := it.Kind == contract.EvidencePhoto || it.Kind == contract.EvidenceVideo ||
				it.Kind == contract.EvidencePreview || it.Kind == contract.EvidenceTrace ||
				(it.Kind == contract.EvidenceNetwork && it.Subkind == "har")
			if finishItem == committed[it.ID] {
				t.Errorf("%s (%s/%s): finish=%v but committed=%v; finish items wait for the attempt's step", it.ID, it.Kind, it.Subkind, finishItem, committed[it.ID])
			}
		}
		_ = resumed.Close()
		t.Logf("ui evidence: %s", describe(out.Items))
	})

	t.Run("without ffmpeg a ui criterion keeps its photo, trace and HAR", func(t *testing.T) {
		m := &scripted{turns: [][]model.ToolCall{
			{use("browser", `{"action": "navigate", "url": "/"}`)},
			{use("propose", `{"status": "verified", "evidence_ids": ["{{first}}"], "reasoning": "the page loads"}`)},
		}}
		cfg := agent.Config{Runtime: rt, Model: m, ModelName: "main-model", Tools: all, MaxTurns: 3}
		env := &tools.Env{
			Criterion: contract.Criterion{ID: "ac-3", Number: 3, Surface: contract.SurfaceUI, Source: "stated", Role: "admin",
				Given: "an admin", When: "they open the invoices page", Then: "it loads"},
			Attempt: 1, BaseURL: base, Lock: lock, Evidence: w,
		}
		res, err := agent.UIAttempt(t.Context(), cfg, env, "", "box-1", agent.UI{
			Browser: b, State: state, Scratch: filepath.Join(t.TempDir(), "scratch", "ac-3", "a1"),
		})
		if err != nil {
			t.Fatalf("UIAttempt without ffmpeg: %v\n%s", err, log)
		}
		out := res.Outcome
		if !out.NoVideo {
			t.Error("the outcome must say the attempt has no video")
		}
		kinds := map[contract.EvidenceKind]bool{}
		for _, it := range out.Items {
			kinds[it.Kind] = true
		}
		if kinds[contract.EvidenceVideo] || kinds[contract.EvidencePreview] || !kinds[contract.EvidencePhoto] ||
			!kinds[contract.EvidenceTrace] || !kinds[contract.EvidenceNetwork] {
			t.Errorf("evidence: %s", describe(out.Items))
		}
		if !verdict.Sufficient(contract.SurfaceUI, out.Items) {
			t.Errorf("the photo and trace are sufficient for a ui criterion: %s", describe(out.Items))
		}
	})

	t.Run("an api criterion ends with an exchange", func(t *testing.T) {
		m := &scripted{turns: [][]model.ToolCall{
			{use("http", `{"url": "/api/invoices"}`)},
			{use("check", `{"evidence_id": "{{first}}", "status": 200, "contains": "Acme"}`)},
			{use("propose", `{"status": "verified", "evidence_ids": ["{{first}}"], "reasoning": "the API lists it"}`)},
		}}
		cfg := agent.Config{Runtime: rt, Model: m, ModelName: "main-model", Tools: all, MaxTurns: 4}
		env := &tools.Env{
			Criterion: contract.Criterion{ID: "ac-2", Number: 2, Surface: contract.SurfaceAPI, Source: "assumed",
				Given: "an invoice for Acme", When: "a client calls GET /api/invoices", Then: "it lists Acme"},
			Attempt: 1, BaseURL: base, Lock: lock, Evidence: w,
			Client: &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: sb.DialContext}},
		}
		res, err := agent.Attempt(t.Context(), cfg, env, "", "box-1")
		if err != nil {
			t.Fatal(err)
		}
		out := res.Outcome
		if out.Proposal.Status != contract.StatusVerified || len(out.Items) != 2 ||
			out.Items[0].Subkind != "exchange" || out.Items[1].Outcome != "pass" {
			t.Fatalf("outcome = %+v", out)
		}
		if !verdict.Sufficient(contract.SurfaceAPI, out.Items) {
			t.Error("the exchange is not sufficient for an api criterion")
		}
		t.Logf("api evidence: %s", describe(out.Items))
	})
}

func describe(items []contract.EvidenceItem) string {
	var parts []string
	for _, it := range items {
		s := it.ID + " " + string(it.Kind)
		if it.Subkind != "" {
			s += "/" + it.Subkind
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}
