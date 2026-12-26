package render

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// sampleHTMLOptions are what fcx would pass for the sample pull request.
func sampleHTMLOptions() HTMLOptions {
	return HTMLOptions{
		Repo:    "acme/ledgerly",
		Number:  482,
		Title:   "Export invoices as CSV",
		HeadSHA: "9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253",
		Notice:  "Sample report. The data and evidence are fake, recorded from a stand-in app to show the report format.",
	}
}

func renderHTML(t *testing.T, r contract.Result, idx contract.EvidenceIndex, o HTMLOptions) string {
	t.Helper()
	out, err := HTML(r, idx, o)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestTheSampleHTMLMatchesItsGolden(t *testing.T) {
	r, idx := sample(t)
	golden(t, "report.html", renderHTML(t, r, idx, sampleHTMLOptions()))
}

func TestTheHTMLHoldsTheReportSections(t *testing.T) {
	r, idx := sample(t)
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	order := []string{
		`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'">`,
		`<title>feature-complete report - acme/ledgerly #482</title>`,
		`<div class="notice">Sample report.`,
		`<span class="badge failed">failed</span>`,
		`1 of 5 criteria verified`,
		`acme/ledgerly #482, "Export invoices as CSV" · head <code>9f3c2a71d4e8</code> · model <code>claude-sonnet-5-5</code> · rules v3, rule V4 · exit 1`,
		`<h2>Criteria</h2>`,
		`From the pull request: "Members can export their invoices as CSV."`,
		`<video controls preload="metadata" src="evidence/ac-1/a1/video.mp4"`,
		`<a href="evidence/ac-1/a1/trace.zip">ac-1/a1/trace.zip</a>`,
		`<span class="badge failed">failed</span><div class="rule">C2 · check_failed</div>`,
		`<b>Why unverified:</b> the model did not propose verified.`,
		`<h2>Findings</h2>`,
		`<div class="card finding medium"><div><span class="badge unverified">medium</span>`,
		`Accessibility: button-name on GET /invoices`,
		`GET /invoices · evidence <a href="#ev-0001">ev-0001</a>`,
		`<div class="card finding low"><div><span class="badge unverified">low</span>`,
		`<h2>Baseline Sweep</h2>`,
		`<div class="n">1</div><div class="l">axe violations</div>`,
		`<h2>Base and Head</h2>`,
		`<figcaption>base · mobile</figcaption>`,
		`<figcaption>diff · mobile</figcaption>`,
		`<h2>Tests</h2>`,
		`<code>docker compose -f compose.fc.yml exec -T app npm test --</code>: passed, 9 passed, 0 failed, 0 skipped. Revert check: 3 of 3 new tests fail without the change. Mutation check on the changed lines: mutants 5/6 killed (1 by timing out), 1 survived. No new test covers criterion 3, criterion 4, criterion 5.`,
		`<h2>Evidence Index</h2>`,
		`<tr id="ev-0001"><td><a href="evidence/sweep/invoices/axe.json">ev-0001</a></td><td>metric/axe</td><td>sweep</td><td>-</td><td>641</td>`,
		`<tr id="ev-0008"><td><a href="evidence/ac-1/a1/video.mp4">ev-0008</a></td><td>video</td><td>exercise</td><td>ac-1</td><td>40,853</td>`,
		`<td>network/har</td>`,
		`Run key <code>` + r.RunKey + `</code>. Started 2026-12-14T09:00:04Z, finished 2026-12-14T09:12:44Z.`,
		`This page loads nothing from the network.`,
		`<script>`,
	}
	at := 0
	for _, s := range order {
		i := strings.Index(html[at:], s)
		if i < 0 {
			t.Fatalf("missing, or out of order, after byte %d: %s", at, s)
		}
		at += i + len(s)
	}
	// A preview stands for its video and is not shown in a criterion card.
	if strings.Contains(html, `src="evidence/ac-1/a1/preview.gif"`) {
		t.Error("the preview is shown as media")
	}
	// fc-runner does not probe yet, so the sample has no security section.
	if strings.Contains(html, "<h2>Security</h2>") {
		t.Error("a security section when no probe ran")
	}
}

func TestTheHTMLShowsTheProbe(t *testing.T) {
	r, idx := probed(t)
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	order := []string{
		`<div class="card finding high"><div><span class="badge failed">high</span>`,
		`src/app/api/invoices/export/route.ts:14 · GET /api/invoices/export · evidence <a href="#ev-0099">ev-0099</a>`,
		`<h2>Security</h2>`,
		`Probe level baseline. 2 routes probed. Tools: baseline 0.1.0. 1 confirmed hit.`,
	}
	at := 0
	for _, s := range order {
		i := strings.Index(html[at:], s)
		if i < 0 {
			t.Fatalf("missing, or out of order, after byte %d: %s", at, s)
		}
		at += i + len(s)
	}
}

// TestHTMLLoadsNothingFromTheNetwork checks every src and href is relative:
// into evidence/ or a fragment on the page.
func TestHTMLLoadsNothingFromTheNetwork(t *testing.T) {
	r, idx := sample(t)
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	refs := regexp.MustCompile(`\s(?:src|href|action|poster|data)="([^"]*)"`).FindAllStringSubmatch(html, -1)
	if len(refs) < 30 {
		t.Fatalf("only %d references; the pattern is not matching", len(refs))
	}
	for _, m := range refs {
		if !strings.HasPrefix(m[1], "evidence/") && !strings.HasPrefix(m[1], "#ev-") {
			t.Errorf("reference %q is neither under evidence/ nor on the page", m[1])
		}
	}
	// Text may name a URL, such as the page in a photo's alt text or the
	// rule an axe finding links; it loads nothing. A URL in any attribute,
	// in the CSS or in the script could.
	if m := regexp.MustCompile(`\s[a-z-]+="(?:https?:)?//[^"]*"`).FindString(html); m != "" {
		t.Errorf("an attribute holds a URL: %s", m)
	}
	for _, block := range regexp.MustCompile(`(?s)<(?:style|script)>.*?</(?:style|script)>`).FindAllString(html, -1) {
		for _, bad := range []string{"http://", "https://", "@import", "url("} {
			if strings.Contains(block, bad) {
				t.Errorf("an inline style or script holds %q", bad)
			}
		}
	}
	if !strings.Contains(html, "<style>") || !strings.Contains(html, "<script>") {
		t.Error("CSS and script are not inline")
	}
}

func TestHTMLEscapesEveryStringFromTheResult(t *testing.T) {
	r, idx := sample(t)
	hostile := `<script>window.pwned=1</script><img src=x onerror=alert(1)>`
	r.Criteria[0].Reasoning = hostile
	r.Criteria[0].Criterion.Quote = hostile
	r.Criteria[0].Criterion.Then = hostile
	r.Criteria[0].Criterion.ID = `x" onmouseover="alert(1)`
	r.Findings[0].Title = hostile
	r.Findings[0].Body = hostile
	r.Warnings = []contract.Warning{{Code: "config_changed", Message: hostile}}
	r.RunKey = hostile
	one := 1
	r.Tests.ForwardCheck = &contract.ForwardCheck{Ran: true, ChangedTests: &one, EditedToPass: []string{"a_test.go::" + hostile}}
	idx.Items[0].Alt = `" onerror="alert(1)`
	idx.Items[2].Alt = hostile
	o := sampleHTMLOptions()
	o.Title = hostile
	html := renderHTML(t, r, idx, o)

	if n := strings.Count(html, "<script>"); n != 1 {
		t.Errorf("%d <script> tags, want only the page's own", n)
	}
	// Escaped text can still hold the words onerror=alert; only a raw tag or
	// a broken-out attribute is a hole.
	for _, bad := range []string{"<img src=x", `onerror="alert`, `onmouseover="alert`} {
		if strings.Contains(html, bad) {
			t.Errorf("unescaped %q", bad)
		}
	}
	if !strings.Contains(html, "&lt;script&gt;window.pwned=1&lt;/script&gt;") {
		t.Error("the hostile reasoning is not shown as text")
	}
	if !strings.Contains(html, "Edited to pass, with no criterion asking for the change: a_test.go::&lt;script&gt;") {
		t.Error("the hostile forward check test name is not shown as text")
	}
}

func TestHTMLEscapesTheForwardCheckSkippedReason(t *testing.T) {
	r, idx := sample(t)
	r.Tests.ForwardCheck = &contract.ForwardCheck{SkippedReason: `<img src=x onerror=alert(1)>`}
	html := renderHTML(t, r, idx, sampleHTMLOptions())

	if strings.Contains(html, "<img src=x") {
		t.Error("the forward check's skipped reason is not escaped")
	}
	if !strings.Contains(html, "The forward check did not run: &lt;img src=x") {
		t.Error("the forward check's skipped reason is not shown as text")
	}
}

func TestEvidenceLinksCannotLeaveTheEvidenceFolder(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{"ac-1/a1/video.mp4", "evidence/ac-1/a1/video.mp4"},
		{"javascript:alert(1)", "evidence/javascript:alert%281%29"},
		{"a b#c?.png", "evidence/a%20b%23c%3F.png"},
		{"x/../../etc", "evidence/x/../../etc"},
	} {
		if got := evidenceHref(c.path); got != c.want {
			t.Errorf("evidenceHref(%q) = %q, want %q", c.path, got, c.want)
		}
	}
	r, idx := sample(t)
	idx.Items[0].Path = "javascript:alert(1)"
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	if strings.Contains(html, `="javascript:`) {
		t.Error("an evidence path became a javascript: link")
	}
}

func TestBaseHeadAndDiffShowSideBySide(t *testing.T) {
	r, idx := sample(t)
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	want := `<div class="compare n3" style="margin-bottom:14px"><figure><img loading="lazy" src="evidence/sweep/invoices/mobile-base.png"`
	if !strings.Contains(html, want) {
		t.Fatal("the mobile page is not a row of three")
	}
	i := strings.Index(html, want)
	row := html[i : i+strings.Index(html[i:], "</div>")]
	for _, s := range []string{"base · mobile", "head · mobile", "diff · mobile"} {
		if !strings.Contains(row, s) {
			t.Errorf("the row has no %q", s)
		}
	}
	if strings.Index(row, "base · mobile") > strings.Index(row, "diff · mobile") {
		t.Error("diff shows before base")
	}
}

func TestNotRunnableHTMLNamesTheReason(t *testing.T) {
	r := contract.Result{
		RulesVersion: 1, RunKey: "fc/1/local/x", Verdict: contract.VerdictNotRunnable,
		VerdictRule: "V1", Reason: "boot_failed", Gate: contract.Gate{ExitCode: 2},
	}
	html := renderHTML(t, r, contract.EvidenceIndex{}, HTMLOptions{})
	for _, s := range []string{
		`<span class="badge not_runnable">not_runnable</span>`,
		`0 of 0 criteria verified`,
		`<b>Reason:</b> boot failed.`,
		`<title>feature-complete report</title>`,
		`No sweep ran.`,
		`Not run.`,
	} {
		if !strings.Contains(html, s) {
			t.Errorf("missing %q", s)
		}
	}
	for _, s := range []string{"<h2>Criteria</h2>", "<h2>Findings</h2>", "<h2>Security</h2>", "Not probed", "head <code>", "class=\"notice\""} {
		if strings.Contains(html, s) {
			t.Errorf("an empty result shows %q", s)
		}
	}
}

func TestWhyUnverifiedNamesTheRule(t *testing.T) {
	ui := contract.Criterion{Surface: contract.SurfaceUI}
	for _, c := range []struct {
		in   contract.CriterionResult
		want string
	}{
		{contract.CriterionResult{ReasonCode: "not_attempted"}, "never attempted"},
		{contract.CriterionResult{ReasonCode: "runtime_errors"}, "logged errors"},
		{contract.CriterionResult{ReasonCode: "missing_outcome_check"}, "check the expected result"},
		{contract.CriterionResult{ReasonCode: "model_unverified"}, "did not propose verified"},
		{contract.CriterionResult{ReasonCode: "check_disputed"}, "proposed verified, but a check it wrote failed"},
		{contract.CriterionResult{ReasonCode: "no_evidence", ProposedStatus: contract.StatusFailed, Criterion: ui}, "proposed failed"},
		{contract.CriterionResult{ReasonCode: "no_evidence", ProposedStatus: contract.StatusVerified, Criterion: ui}, "a ui criterion needs a photo"},
		{contract.CriterionResult{ReasonCode: "no_evidence", Criterion: contract.Criterion{Surface: contract.SurfaceAPI}}, "completed request"},
		{contract.CriterionResult{ReasonCode: "no_evidence", Criterion: contract.Criterion{Surface: contract.SurfaceCLI}}, "transcript"},
		{contract.CriterionResult{ReasonCode: "no_evidence"}, "the evidence this criterion needs"},
		{contract.CriterionResult{ReasonCode: "new_code", Rule: "C9"}, "rule C9 decided it"},
	} {
		if got := whyUnverified(c.in); !strings.Contains(got, c.want) {
			t.Errorf("whyUnverified(%s) = %q, want it to hold %q", c.in.ReasonCode, got, c.want)
		}
	}
}

func TestThousands(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 49204: "49,204", 1234567: "1,234,567", -1000: "-1,000"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestEveryEvidenceLinkInTheSampleOpensAFile checks the sample's report.html
// links only files that are in its evidence folder.
func TestEveryEvidenceLinkInTheSampleOpensAFile(t *testing.T) {
	r, idx := sample(t)
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	refs := regexp.MustCompile(`\s(?:src|href)="(evidence/[^"]*)"`).FindAllStringSubmatch(html, -1)
	if len(refs) < 30 {
		t.Fatalf("only %d evidence links", len(refs))
	}
	for _, m := range refs {
		p, err := url.PathUnescape(m[1])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join("..", "..", "..", "examples", "report", filepath.FromSlash(p))); err != nil {
			t.Errorf("%s: %v", m[1], err)
		}
	}
}

func TestAnUnknownStatusGetsTheNeutralBadge(t *testing.T) {
	for in, want := range map[string]string{"verified": "verified", "failed": "failed", "x onclick": "not_applicable", "": "not_applicable"} {
		if got := badge(in); got != want {
			t.Errorf("badge(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSecurityCountsOnlyConfirmedHits(t *testing.T) {
	r, _ := probed(t)
	unconfirmed := r.Findings[0]
	unconfirmed.Confirmed = false
	r.Findings = append(r.Findings, unconfirmed)
	if got := newSecurityView(r).Hits; got != "1 confirmed hit." {
		t.Errorf("Hits = %q, want one confirmed hit", got)
	}
}

func TestTestsNameAnUnknownCriterionByItsID(t *testing.T) {
	r, _ := sample(t)
	r.Tests.UntestedCriteria = []string{"ac-5", "ac-99"}
	if got := newTestsView(r).Untested; got != "criterion 5, ac-99" {
		t.Errorf("Untested = %q", got)
	}
}

func TestAnEvidenceIDMissingFromTheIndexIsShown(t *testing.T) {
	r, idx := sample(t)
	r.Criteria[2].EvidenceIDs = append(r.Criteria[2].EvidenceIDs, "ev-9999")
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	if !strings.Contains(html, "<tr><td>ev-9999</td><td>unknown</td><td>This id is not in the evidence index.</td><td>not in the evidence index</td></tr>") {
		t.Error("the missing id is not listed")
	}
}

func TestHTMLFindingsShowWorstFirst(t *testing.T) {
	r, idx := probed(t)
	slices.Reverse(r.Findings)
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	hi := strings.Index(html, `<div class="card finding high">`)
	lo := strings.Index(html, `<div class="card finding low">`)
	if hi < 0 || lo < 0 || hi > lo {
		t.Errorf("high at %d, low at %d; want high first", hi, lo)
	}
}

// A file whose redaction failed was removed from the evidence folder, so
// the report names the item but links nothing.
func TestAnItemWhoseRedactionFailedIsNotLinked(t *testing.T) {
	r, idx := sample(t)
	cited := map[string]bool{}
	for _, c := range r.Criteria {
		for _, id := range c.EvidenceIDs {
			cited[id] = true
		}
	}
	i := slices.IndexFunc(idx.Items, func(it contract.EvidenceItem) bool {
		return cited[it.ID] && it.Kind != contract.EvidencePhoto && it.Kind != contract.EvidenceVideo && it.Kind != contract.EvidencePreview
	})
	if i < 0 {
		t.Fatal("the sample cites no text item")
	}
	idx.Items[i].Redaction = contract.RedactionFailed
	it := idx.Items[i]
	html := renderHTML(t, r, idx, sampleHTMLOptions())
	if href := `"` + evidenceHref(it.Path) + `"`; strings.Contains(html, href) {
		t.Errorf("the removed file %s is still linked", it.Path)
	}
	if !strings.Contains(html, "<tr id=\""+it.ID+"\"><td>"+it.ID+"</td>") {
		t.Error("the index row should name the item without a link")
	}
	if !strings.Contains(html, it.Path+" (removed: its redaction failed)") {
		t.Error("the criterion's evidence row should say the file was removed")
	}
}

func TestSuggestedFixIsOnlyTextBesideEvidence(t *testing.T) {
	r, idx := sample(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("target.go", []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	f := contract.Finding{ID: "f-1", Title: "Revert still passes", Path: "target.go", Line: 1, Confirmed: true, Severity: contract.SeverityMedium, Category: "tests", Source: "test_audit", EvidenceIDs: []string{idx.Items[0].ID}}
	for _, suggestion := range []string{"", "Replace target.go with <script>bad()</script>"} {
		f.Suggestion = suggestion
		r.Findings = []contract.Finding{f}
		html := renderHTML(t, r, idx, sampleHTMLOptions())
		if strings.Contains(html, "<script>bad()") {
			t.Fatal("suggestion escaped the report")
		}
		sarif, err := SARIF(r, idx, SARIFOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for name, tc := range map[string]struct{ text, want string }{
			"html":     {html, "<strong>Suggested fix</strong> Replace target.go with &lt;script&gt;bad()&lt;/script&gt;"},
			"human":    {Human(r, idx, HumanOptions{}), "Suggested fix: Replace target.go with <script>bad()</script>"},
			"agent":    {Agent(r, idx), "Suggested fix: Replace target.go with <script>bad()</script>"},
			"markdown": {Markdown(r, idx, MarkdownOptions{}), "**Suggested fix** Replace target.go with \\<script\\>bad()\\</script\\>"},
			"sarif":    {string(sarif), "Replace target.go with <script>bad()</script>"},
		} {
			if strings.Contains(tc.text, tc.want) != (suggestion != "") {
				t.Errorf("%s: expected %q presence=%v", name, tc.want, suggestion != "")
			}
		}
		if suggestion != "" {
			_, card, found := strings.Cut(html, "Revert still passes</p>")
			card, _, _ = strings.Cut(card, "</div></div>")
			if !found || !strings.Contains(card, "<strong>Suggested fix</strong>") || !strings.Contains(card, "href=\"#"+f.EvidenceIDs[0]+"\"") {
				t.Errorf("advice and citation missing from finding card: %.320s", card)
			}
		}
	}
	if raw, err := os.ReadFile("target.go"); err != nil || string(raw) != "original" {
		t.Errorf("checkout changed: %s %v", raw, err)
	}
}

func TestSuggestionRequiresConfirmedIndexedEvidence(t *testing.T) {
	r, idx := sample(t)
	r.Findings = []contract.Finding{{ID: "f-1", Title: "Title", Suggestion: "Advisory hint", Confirmed: true, EvidenceIDs: []string{"missing"}}}
	original := idx.Items[0].Redaction
	for _, state := range []string{"redaction failed", "missing", "unconfirmed"} {
		idx.Items[0].Redaction = original
		r.Findings[0].EvidenceIDs = []string{"missing"}
		if state != "missing" {
			r.Findings[0].EvidenceIDs = []string{idx.Items[0].ID}
		}
		r.Findings[0].Confirmed = state != "unconfirmed"
		if state == "redaction failed" {
			idx.Items[0].Redaction = contract.RedactionFailed
		}
		sarif, err := SARIF(r, idx, SARIFOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, out := range []string{string(sarif), renderHTML(t, r, idx, sampleHTMLOptions()), Human(r, idx, HumanOptions{}), Agent(r, idx), Markdown(r, idx, MarkdownOptions{})} {
			if strings.Contains(out, "Advisory hint") {
				t.Errorf("showed suggestion for %s", state)
			}
		}
	}
}
