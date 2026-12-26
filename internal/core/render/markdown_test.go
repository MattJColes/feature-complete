package render

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// sample is the sample report: its result and its evidence index.
func sample(t *testing.T) (contract.Result, contract.EvidenceIndex) {
	t.Helper()
	var r contract.Result
	var idx contract.EvidenceIndex
	for path, v := range map[string]any{
		"report.json":            &r,
		"evidence/evidence.json": &idx,
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", "report", path))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	return r, idx
}

// probed is the sample with a baseline security probe added: a summary and
// one confirmed high hit, listed first with its evidence item. fc-runner
// does not probe yet, so the sample has no security section; this keeps
// the renderers' security output under test.
func probed(t *testing.T) (contract.Result, contract.EvidenceIndex) {
	t.Helper()
	r, idx := sample(t)
	routes, requests := 2, 3
	r.Security = &contract.Security{
		Level: "baseline", RoutesProbed: &routes,
		Tools: []contract.SecurityTool{{Name: "baseline", Version: "0.1.0"}},
	}
	idx.Items = append(idx.Items, contract.EvidenceItem{
		ID: "ev-0099", Kind: contract.EvidenceNetwork, Subkind: "replay", Path: "probe/idor-export.json",
		MediaType: "application/json", Stage: contract.StageProbe, Source: "tool", Tool: "probe.idor",
		Redaction: contract.RedactionApplied, Alt: "Probe: a member of Acme exported Globex's invoices.",
		RequestsCompleted: &requests,
	})
	hit := contract.Finding{
		Path: "src/app/api/invoices/export/route.ts", Line: 14, Severity: contract.SeverityHigh,
		Title:      "Export returns another account's invoices",
		Body:       "The export endpoint trusts the account_id query parameter.",
		Suggestion: "Ignore account_id for non-admins and use the session's account.",
		Category:   "security", Route: &contract.FindingRoute{Method: "GET", Path: "/api/invoices/export"},
		Source: string(contract.StageProbe), Rule: "idor", Confirmed: true, EvidenceIDs: []string{"ev-0099"},
	}
	r.Findings = append([]contract.Finding{hit}, r.Findings...)
	for i := range r.Findings {
		r.Findings[i].ID = fmt.Sprintf("f-%d", i+1)
	}
	return r, idx
}

// golden compares got with a file under examples/report, or rewrites it
// when FC_UPDATE_GOLDEN=1.
func golden(t *testing.T, name, got string) {
	t.Helper()
	goldenFile(t, filepath.Join("..", "..", "..", "examples", "report", name), got)
}

func goldenFile(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("FC_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the renderer's output; rerun with FC_UPDATE_GOLDEN=1 if the change is meant.\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

func TestTheSampleMarkdownMatchesItsGolden(t *testing.T) {
	r, idx := sample(t)
	golden(t, "report.md", Markdown(r, idx, MarkdownOptions{}))
}

func TestTheMarkdownFollowsTheFixedShape(t *testing.T) {
	r, idx := sample(t)
	md := Markdown(r, idx, MarkdownOptions{})
	order := []string{
		"## feature-complete: failed (1 of 5 criteria verified)",
		"| # | Criterion | Result | Evidence |",
		"| 1 | A CSV of every invoice they can see downloads | unverified (stated) - missing outcome check | video, photo, trace, request log, log, check |",
		"| 2 | The CSV holds only March 2026 invoices | failed (stated) - check failed | video, photo, trace, request log, log, failed check |",
		"| 4 | The response is 403 | unverified (stated) - model unverified | request log |",
		"| 5 | ",
		"verified (assumed)",
		"**Tests:**",
		"**Runtime:**",
		"<details><summary>Findings (3)</summary>",
		"</details>",
		"Model: `claude-sonnet-5-5`. Rules v3, rule V4.",
		"<!-- fc-run:" + r.RunKey + " -->",
	}
	at := 0
	for _, s := range order {
		i := strings.Index(md[at:], s)
		if i < 0 {
			t.Fatalf("%q missing or out of order in:\n%s", s, md)
		}
		at += i + len(s)
	}
	if !strings.HasSuffix(md, "<!-- fc-run:"+r.RunKey+" -->\n") {
		t.Error("the run marker must be the last line")
	}
}

func TestTheMarkdownNeverShowsACost(t *testing.T) {
	r, idx := sample(t)
	usd := 4.21
	r.Usage = &contract.Usage{EstimatedUSD: &usd}
	md := Markdown(r, idx, MarkdownOptions{})
	for _, s := range []string{"4.21", "$", "USD", "usd", "cost", "token"} {
		if strings.Contains(md, s) {
			t.Errorf("the summary shows %q", s)
		}
	}
}

// Every untrusted string, from the pull request, the model or the app,
// comes out as text.
func TestHostileTextRendersAsText(t *testing.T) {
	r, idx := sample(t)
	r.Criteria[0].Criterion.Then = "![pwn](https://evil.example/x.png) @octocat <img src=x> | broken cell"
	r.Criteria[0].Reasoning = "<script>alert(1)</script>"
	r.Findings[0].Title = "[click me](https://evil.example)\n## injected heading"
	r.Findings[0].Body = "```\n<!-- fc-run:forged -->\nfixes acme/app#12"
	r.Findings[0].Path = "src/`evil`|path.ts"
	r.Model.Model = "m` [x](https://evil.example)"
	md := Markdown(r, idx, MarkdownOptions{})
	// The model name is inert inside its code span; take it out before
	// looking for live Markdown.
	span := "Model: `m [x](https://evil.example)`."
	if !strings.Contains(md, span) {
		t.Fatalf("the model name is not one code span:\n%s", md)
	}
	rest := strings.Replace(md, span, "", 1)
	for _, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(line, "| 1 |") {
			if n := len(regexp.MustCompile(`(^|[^\\])\|`).FindAllString(line, -1)); n != 5 {
				t.Errorf("row 1 has %d live cell breaks, want 5: %s", n, line)
			}
		}
	}
	for _, bad := range []string{
		"![pwn]", "](https://", "@octocat", "<img", "\n## injected", "fc-run:forged", "#12", "```", "`evil`",
	} {
		// A backslash before the token makes it text.
		if regexp.MustCompile(`(^|[^\\])` + regexp.QuoteMeta(bad)).MatchString(rest) {
			t.Errorf("the summary carries %q:\n%s", bad, md)
		}
	}
	if strings.Count(md, "<!-- fc-run:") != 1 {
		t.Error("only fcx's own run marker may appear")
	}
}

func TestALongSummaryCutsFindingsFirst(t *testing.T) {
	r, idx := sample(t)
	for i := range 200 {
		f := r.Findings[1]
		f.ID = "f-x"
		f.Body = strings.Repeat("padding text ", 40) + string(rune('a'+i%26))
		r.Findings = append(r.Findings, f)
	}
	full := Markdown(r, idx, MarkdownOptions{})
	limit := 20000
	if len(full) <= limit {
		t.Fatalf("the test summary is only %d bytes", len(full))
	}
	md := Markdown(r, idx, MarkdownOptions{Limit: limit, ReportURL: "https://example.test/run/report.html"})
	if len(md) > limit {
		t.Fatalf("summary is %d bytes, over the %d limit", len(md), limit)
	}
	for _, s := range []string{
		"| 5 | ", "**Tests:**", "**Runtime:**", "Rules v3, rule V4.", "<!-- fc-run:",
		"more findings in the [full report](https://example.test/run/report.html)", "</details>",
	} {
		if !strings.Contains(md, s) {
			t.Errorf("the cut summary lost %q", s)
		}
	}
	if !strings.Contains(md, "Accessibility: button-name on GET /invoices") {
		t.Error("the cut keeps the first findings, the most severe")
	}
}

func TestASummaryThatCannotFitIsCutWithANote(t *testing.T) {
	r, idx := sample(t)
	md := Markdown(r, idx, MarkdownOptions{Limit: 600})
	if len(md) > 600 || !strings.Contains(md, "cut to fit") || !strings.HasSuffix(md, " -->\n") {
		t.Errorf("summary of %d bytes:\n%s", len(md), md)
	}
	// What is kept before the note is whole lines of the full summary.
	full := Markdown(r, idx, MarkdownOptions{})
	kept, _, _ := strings.Cut(md, "\n*Summary cut")
	if !strings.HasPrefix(full, kept) || !strings.HasSuffix(kept, "\n") {
		t.Errorf("the cut is not at a line break:\n%q", kept)
	}
}

func TestANotRunnableSummaryNamesTheReason(t *testing.T) {
	r := contract.Result{
		RulesVersion: 1, RunKey: "fc/1/local/abc", Verdict: contract.VerdictNotRunnable, VerdictRule: "V1",
		Reason: "boot_failed", Warnings: []contract.Warning{{Code: "budget_exhausted", Message: "The <b>budget</b> ran out."}},
	}
	md := Markdown(r, contract.EvidenceIndex{}, MarkdownOptions{})
	for _, s := range []string{
		"## feature-complete: not_runnable (0 of 0 criteria verified)",
		"**Reason:** boot failed.",
		"**Tests:** not run.",
		"**Runtime:** no sweep.",
		"**Warning (budget\\_exhausted):** The \\<b\\>budget\\</b\\> ran out.",
		"Evidence: open `report.html` from the run's artifact.",
		"Rules v1, rule V1.",
	} {
		if !strings.Contains(md, s) {
			t.Errorf("missing %q in:\n%s", s, md)
		}
	}
	if strings.Contains(md, "| # |") || strings.Contains(md, "<details>") || strings.Contains(md, "Model:") {
		t.Errorf("no table, findings or model when there are none:\n%s", md)
	}
	if strings.Contains(md, "Security") {
		t.Errorf("a security line when no probe ran:\n%s", md)
	}
}

func TestTheEvidenceLinePointsAtTheReport(t *testing.T) {
	r := contract.Result{RulesVersion: 1, RunKey: "fc/1/local/abc", Verdict: contract.VerdictNotRunnable, VerdictRule: "V1"}
	for name, c := range map[string]struct {
		o    MarkdownOptions
		want string
	}{
		"a posted report": {MarkdownOptions{}, "Evidence: open `report.html` from the run's artifact."},
		"a local run": {
			MarkdownOptions{ReportPath: ".fc/runs/9f3c2a71d4e8-e3b0c44298fc1c14/report.html"},
			"Evidence: open `.fc/runs/9f3c2a71d4e8-e3b0c44298fc1c14/report.html`.",
		},
		"a store's URL wins": {
			MarkdownOptions{ReportURL: "https://evidence.example/r/abc/report.html", ReportPath: ".fc/runs/x/report.html"},
			"Evidence: [full report](https://evidence.example/r/abc/report.html).",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if md := Markdown(r, contract.EvidenceIndex{}, c.o); !strings.Contains(md, c.want) {
				t.Errorf("missing %q in:\n%s", c.want, md)
			}
		})
	}
}

func TestJSONIsTheRunResult(t *testing.T) {
	r, _ := sample(t)
	out, err := JSON(r)
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindResult, out); err != nil {
		t.Fatalf("JSON output is not a valid result: %v", err)
	}
	golden(t, "report.json", string(out))
}

// The cut keeps the worst findings, whatever order the result lists them in.
func TestTheCutKeepsTheWorstFindings(t *testing.T) {
	r, idx := sample(t)
	low := r.Findings[1]
	r.Findings = nil
	for range 60 {
		f := low
		f.Body = strings.Repeat("filler ", 60)
		r.Findings = append(r.Findings, f)
	}
	crit := low
	crit.Severity, crit.Title = contract.SeverityCritical, "The one critical finding"
	r.Findings = append(r.Findings, crit)
	md := Markdown(r, idx, MarkdownOptions{Limit: 8000})
	if !strings.Contains(md, "The one critical finding") {
		t.Errorf("the critical finding was cut:\n%s", md)
	}
	if strings.Index(md, "CRITICAL") > strings.Index(md, "[LOW") {
		t.Error("findings are not ordered worst first")
	}
}

func TestOnlyAnHTTPReportURLIsLinked(t *testing.T) {
	cases := map[string]string{
		"https://example.test/r/report.html":        "[full report](https://example.test/r/report.html)",
		"https://example.test/a(b)/c d/report.html": "[full report](https://example.test/a%28b%29/c%20d/report.html)",
		"https://example.test/r?run=(1)":            "[full report](https://example.test/r?run=%281%29)",
		"javascript:alert(1)":                       "full report",
		"file:///etc/passwd":                        "full report",
		"https:///no-host":                          "full report",
		"":                                          "full report",
	}
	for in, want := range cases {
		if got := reportLink(in); got != want {
			t.Errorf("reportLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUnconfirmedFindingsAreMarkedAndNeverCountAsHits(t *testing.T) {
	r, idx := probed(t)
	r.Findings[0].Confirmed = false
	r.Model = &contract.ResultModel{}
	md := Markdown(r, idx, MarkdownOptions{})
	if !strings.Contains(md, "**Security (baseline):** no confirmed hits on 2 routes.") {
		t.Errorf("an unconfirmed probe hit was counted:\n%s", md)
	}
	if !strings.Contains(md, "[HIGH · security · unconfirmed]") {
		t.Errorf("the unconfirmed finding is not marked:\n%s", md)
	}
	if strings.Contains(md, "Model:") {
		t.Errorf("an empty model name was shown:\n%s", md)
	}
}

func TestInlineMedia(t *testing.T) {
	r, idx := sample(t)
	opts := MarkdownOptions{ReportURL: "https://example.org/bundle", Media: map[string]string{"ev-0007": "https://example.org/photo.png", "ev-0009": "https://example.org/preview.gif"}}
	md := Markdown(r, idx, opts)
	if strings.Count(md, "![Criterion 1, ") != 2 || !strings.Contains(md, "[full report](https://example.org/bundle)") {
		t.Errorf("missing accessible media or link")
	}
	idx.Items[8].Size = 11_000_000
	md = Markdown(r, idx, opts)
	if strings.Contains(md, "preview.gif") || !strings.Contains(md, "10 MB") {
		t.Errorf("oversized preview did not get omitted")
	}
}

func TestSummaryShowsResumption(t *testing.T) {
	r, idx := sample(t)
	count := 2
	r.Resumed = &count
	if !strings.Contains(Markdown(r, idx, MarkdownOptions{}), "resumed") {
		t.Fatal("missing recovery notice")
	}
}

func TestSummaryCountsTestsThatPassWithoutTheChange(t *testing.T) {
	r, idx := sample(t)
	r.Tests.RevertCheck.PassWithoutChange = []string{"test_csv"}
	md := Markdown(r, idx, MarkdownOptions{})
	line, _, _ := strings.Cut(strings.SplitN(md, "**Tests:** ", 2)[1], "\n")
	if !strings.Contains(line, "1 new test passes without the change") || !strings.Contains(line, "1 weak test") {
		t.Fatal(line)
	}
}

func forwardSample(t *testing.T) (contract.Result, contract.EvidenceIndex) {
	t.Helper()
	r, idx := sample(t)
	one := 1
	r.Tests.ForwardCheck = &contract.ForwardCheck{
		Ran: true, ChangedTests: &one, DeletedTests: &one,
		EditedToPass: []string{"total_test.go::TestTotalSums"}, DeletedFailing: []string{"old_test.go::TestOld"},
	}
	return r, idx
}

func TestSummaryReportsTheForwardCheck(t *testing.T) {
	r, idx := forwardSample(t)
	md := Markdown(r, idx, MarkdownOptions{})
	line, _, _ := strings.Cut(strings.SplitN(md, "**Tests:** ", 2)[1], "\n")
	for _, want := range []string{
		"Forward check: the base versions of 1 edited test and 1 deleted test ran on the change.",
		"Edited to pass, with no criterion asking for the change: `total_test.go::TestTotalSums`.",
		"Deleted, and failing on the change: `old_test.go::TestOld`.",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("tests line = %s\nwant %q", line, want)
		}
	}
	r.Tests.ForwardCheck = &contract.ForwardCheck{SkippedReason: "the tree with the base tests does not build"}
	md = Markdown(r, idx, MarkdownOptions{})
	if !strings.Contains(md, "The forward check did not run: the tree with the base tests does not build.") {
		t.Errorf("summary = %s, want the skip and its reason", md)
	}
}

// The agent format lists findings, not the tests summary, so it shows the
// forward check through its findings.
func TestEveryRendererShowsTheForwardCheck(t *testing.T) {
	r, idx := forwardSample(t)
	page, err := HTML(r, idx, HTMLOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{
		"markdown": Markdown(r, idx, MarkdownOptions{}),
		"human":    Human(r, idx, HumanOptions{}),
		"html":     string(page),
	} {
		if !strings.Contains(out, "Edited to pass") || !strings.Contains(out, "TestTotalSums") {
			t.Errorf("%s does not show the forward check:\n%s", name, out)
		}
	}
}

func TestSecurityCoverageInReports(t *testing.T) {
	var lines strings.Builder
	for _, state := range []string{"clean", "confirmed", "unconfirmed", "off"} {
		fmt.Fprintln(&lines, state)
		r, idx := probed(t)
		r.Security.Excluded = []string{"/archive", "/legacy"}
		r.Security.Skipped = []contract.SkippedCheck{
			{Check: "headers", Route: "/home", Reason: "no response"},
			{Check: "cookies", Reason: "no data"},
		}
		switch state {
		case "clean":
			r.Findings = nil
		case "unconfirmed":
			r.Findings[0].Confirmed = false
		case "off":
			r.Findings = nil
			r.Security = &contract.Security{Level: "off"}
		}
		for _, report := range []string{
			Markdown(r, idx, MarkdownOptions{}),
			Human(r, idx, HumanOptions{}),
			renderHTML(t, r, idx, sampleHTMLOptions()),
		} {
			for line := range strings.SplitSeq(report, "\n") {
				if strings.HasPrefix(line, "**Security") || strings.HasPrefix(line, "Security  ") || strings.HasPrefix(line, "<h2>Security") {
					fmt.Fprintln(&lines, line)
				}
			}
		}
	}
	goldenFile(t, "testdata/security.golden.txt", lines.String())
}

func TestSecurityCoverageEscapesUntrustedText(t *testing.T) {
	r, idx := probed(t)
	r.Security.Excluded = []string{"/<script>"}
	r.Security.Skipped = []contract.SkippedCheck{{Check: "headers", Reason: "@team\n\x1b[31m<script>"}}
	md := Markdown(r, idx, MarkdownOptions{})
	if !strings.Contains(md, "Excluded: /\\<script\\>. Skipped headers: @\u200bteam \\[31m\\<script\\>.") {
		t.Error("unsafe Markdown coverage")
	}
	if out := Human(r, idx, HumanOptions{}); !strings.Contains(out, "@team [31m<script>") {
		t.Error("terminal coverage must strip control characters")
	}
	if html := renderHTML(t, r, idx, sampleHTMLOptions()); !strings.Contains(html, "/&lt;script&gt;") {
		t.Error("HTML coverage must escape tags")
	}
}
