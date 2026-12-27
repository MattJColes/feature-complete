package render

import (
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestTheSampleAgentTextMatchesItsGolden(t *testing.T) {
	r, idx := sample(t)
	golden(t, "report.agent.txt", Agent(r, idx))
}

func TestTheSampleHumanTextMatchesItsGolden(t *testing.T) {
	r, idx := sample(t)
	golden(t, "report.human.txt", Human(r, idx, HumanOptions{ReportPath: ".fc/runs/sample/report.html"}))
}

func TestAgentHasOneLinePerCriterionAndFinding(t *testing.T) {
	r, idx := probed(t)
	r.Findings[0].Title = "two\nlines\r\nhere"
	r.Criteria[0].Criterion.Then = "split\nacross\u2028lines"
	out := Agent(r, idx)
	var crit, find []string
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "criterion "):
			crit = append(crit, line)
		case strings.HasPrefix(line, "finding "):
			find = append(find, line)
		}
	}
	if len(crit) != len(r.Criteria) || len(find) != len(r.Findings) {
		t.Fatalf("%d criterion lines and %d finding lines, want %d and %d:\n%s", len(crit), len(find), len(r.Criteria), len(r.Findings), out)
	}
	for _, want := range []struct{ line, has string }{
		{crit[0], "criterion 1: unverified (C5 missing outcome check), stated."},
		{crit[0], "then split across lines."},
		{crit[0], "Evidence: evidence/ac-1/a1/t03-c1-snapshot.txt, evidence/ac-1/a1/t04-c1-check.json, evidence/ac-1/a1/final-photo.png, evidence/ac-1/a1/video.mp4, evidence/ac-1/a1/trace.zip, evidence/ac-1/a1/network.har.zip"},
		{crit[1], "criterion 2: failed (C2 check failed), stated."},
		{crit[3], "criterion 4: unverified (C8 model unverified), stated."},
		{crit[4], "criterion 5: verified (C7 ok), assumed."},
		{find[0], "finding f-1: high security, confirmed, at src/app/api/invoices/export/route.ts:14 (GET /api/invoices/export). two lines here."},
		{find[0], "Suggested fix: Ignore account_id for non-admins and use the session's account."},
		{find[0], "Evidence: evidence/probe/idor-export.json"},
		{find[1], "finding f-2: medium accessibility, confirmed, at GET /invoices."},
		{find[2], "finding f-3: low tests, unconfirmed, at tests/export.test.ts:34."},
	} {
		if !strings.Contains(want.line, want.has) {
			t.Errorf("line lacks %q:\n%s", want.has, want.line)
		}
	}
	if strings.Contains(out, "preview.gif") {
		t.Error("a preview is listed; its video stands for it")
	}
}

// hostileResult puts terminal control sequences and bidi overrides in every
// string a terminal would print.
func hostileResult(t *testing.T) (contract.Result, contract.EvidenceIndex) {
	t.Helper()
	r, idx := sample(t)
	const esc = "\x1b[2J\x1b]8;;http://evil\x07click\x1b]8;;\x07\u202e\u2066\x9b31m\u009b32m\x00"
	r.Criteria[0].Criterion.Then = "then" + esc
	r.Criteria[0].Reasoning = esc
	r.Findings[0].Title = esc + "title"
	r.Findings[0].Body = esc
	r.Findings[0].Path = "src/" + esc
	r.Warnings = []contract.Warning{{Code: "config" + esc, Message: esc}}
	r.Tests.Command = "npm" + esc
	r.Tests.RevertCheck.PassWithoutChange = []string{esc}
	r.Tests.ForwardCheck = &contract.ForwardCheck{Ran: true, EditedToPass: []string{esc}, DeletedFailing: []string{esc}}
	r.Model.Model = esc
	idx.Items[0].Path = "ac-1/" + esc
	return r, idx
}

func TestTerminalOutputCarriesNoControlSequencesFromTheResult(t *testing.T) {
	r, idx := hostileResult(t)
	for name, out := range map[string]string{
		"agent":        Agent(r, idx),
		"human":        Human(r, idx, HumanOptions{}),
		"human colour": stripOwnColour(Human(r, idx, HumanOptions{Colour: true})),
	} {
		for i, c := range out {
			if (c < 0x20 && c != '\n') || (c >= 0x7f && c < 0xa0) || (c >= 0x202a && c <= 0x202e) || (c >= 0x2066 && c <= 0x2069) {
				t.Errorf("%s: control or bidi rune %U at byte %d", name, c, i)
				break
			}
		}
		if !strings.Contains(out, "click") {
			t.Errorf("%s: the visible text was dropped with the controls", name)
		}
	}
}

// stripOwnColour removes the SGR codes Human writes itself, so what is left
// can be checked for any that came from the result.
func stripOwnColour(s string) string {
	for _, code := range []string{ansiReset, ansiBold, ansiDim, ansiRed, ansiGreen, ansiYellow} {
		s = strings.ReplaceAll(s, code, "")
	}
	return s
}

func TestHumanUsesColourOnlyWhenAsked(t *testing.T) {
	r, idx := probed(t)
	plain := Human(r, idx, HumanOptions{})
	if strings.Contains(plain, "\x1b") {
		t.Error("colour without Colour")
	}
	coloured := Human(r, idx, HumanOptions{Colour: true})
	for _, want := range []string{
		ansiBold + ansiRed + "failed" + ansiReset,
		ansiGreen + "verified  " + ansiReset,
		ansiYellow + "unverified" + ansiReset,
		ansiRed + "HIGH  " + ansiReset,
	} {
		if !strings.Contains(coloured, want) {
			t.Errorf("no %q in the coloured output", want)
		}
	}
	if stripOwnColour(coloured) != plain {
		t.Error("colour changes the text, not just its colour")
	}
}

func TestHumanNotRunnableNamesTheReason(t *testing.T) {
	r := contract.Result{RulesVersion: 1, Verdict: contract.VerdictNotRunnable, VerdictRule: "V1", Reason: "boot_failed", Gate: contract.Gate{ExitCode: 2}}
	out := Human(r, contract.EvidenceIndex{}, HumanOptions{})
	for _, want := range []string{"feature-complete: not_runnable (0 of 0 criteria verified)", "Reason: boot failed.", "Tests     not run.", "Runtime   no sweep.", "Rules v1, rule V1. Exit 2."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Criteria\n") || strings.Contains(out, "Findings\n") || strings.Contains(out, "Report:") || strings.Contains(out, "Security") {
		t.Errorf("empty sections shown:\n%s", out)
	}
	agent := Agent(r, contract.EvidenceIndex{})
	if !strings.Contains(agent, "Reason: boot failed.") || !strings.Contains(agent, "not_runnable, 0 of 0 criteria verified") {
		t.Errorf("agent output:\n%s", agent)
	}
}

func TestPlainKeepsTextAndDropsControls(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"plain":                  "plain",
		"  a \n\t b  ":           "a b",
		"a\x1b[31mb":             "a [31mb",
		"a\u202eb\u2066c":        "a b c",
		"a\u2028b":               "a b",
		"naïve 🙂":                "naïve 🙂",
		"x\x00y\x7fz\u0085w":     "x y z w",
		"tab\u00a0nbsp\u3000ide": "tab nbsp ide",
		"raw\x9bcsi":             "raw\ufffdcsi",
		"a\u200eb\u200fc\u061cd": "a b c d",
	} {
		if got := plain(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanListsFindingsWorstFirst(t *testing.T) {
	r, idx := probed(t)
	slices.Reverse(r.Findings)
	out := Human(r, idx, HumanOptions{})
	high, low := strings.Index(out, "  HIGH "), strings.Index(out, "  LOW ")
	if high < 0 || low < 0 || high > low {
		t.Errorf("HIGH at %d, LOW at %d; want the worst first:\n%s", high, low, out)
	}
}

func TestOutsideCallsShowAnswersAndChangedFiles(t *testing.T) {
	r, idx := sample(t)
	const fake = "fc/fakes/pay.test.yml"
	r.OutsideCalls = &contract.OutsideCalls{
		Calls: []contract.OutsideCall{
			{Host: "pay.test", AnsweredBy: contract.AnsweredByFake, FakeFile: fake},
			{Host: "other.test", AnsweredBy: contract.AnsweredByRefused},
			{Host: "tls.test", AnsweredBy: contract.AnsweredByHandshakeFailed},
		},
		FakeFiles: []contract.FakeFileUse{{Path: fake, Changed: true}},
		Omitted:   8,
	}
	for format, out := range map[string]string{
		"human": Human(r, idx, HumanOptions{}), "agent": Agent(r, idx),
		"markdown": Markdown(r, idx, MarkdownOptions{}), "html": renderHTML(t, r, idx, sampleHTMLOptions()),
	} {
		for _, want := range []string{"Outside calls", "pay.test", fake, "changed", "other.test", "refused", "tls.test", "handshake failed", "8 more"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s lacks %q", format, want)
			}
		}
	}
}

func TestPartialPassStillExplainsWhatIsUnknown(t *testing.T) {
	r := contract.Result{
		Verdict: contract.VerdictPartiallyVerified,
		Gate:    contract.Gate{ExitCode: 0, CheckConclusion: "neutral", CommitStatus: "success"},
		Criteria: []contract.CriterionResult{{
			Criterion: contract.Criterion{Number: 1, Then: "the invoice downloads"},
			Status:    contract.StatusUnverified, ReasonCode: "no_evidence",
		}},
	}
	out := Human(r, contract.EvidenceIndex{}, HumanOptions{})
	for _, want := range []string{
		"Partial results exit 0 (gate.partial: pass). No criterion failed.",
		"unverified", "The invoice downloads", "no evidence",
		"fcx verify --output .fc/retry",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestReportsIdentifyOnlyAuthorEditedCriteria(t *testing.T) {
	r, idx := sample(t)
	r.Criteria[0].Criterion.EditedByAuthor = new(false)
	r.Criteria[4].Criterion.EditedByAuthor = new(true)
	for name, report := range map[string]string{
		"markdown": Markdown(r, idx, MarkdownOptions{}),
		"agent":    Agent(r, idx),
		"human":    Human(r, idx, HumanOptions{}),
	} {
		if strings.Count(report, "edited by author") != 1 || !strings.Contains(report, "assumed, edited by author") {
			t.Errorf("%s: expected only the assumed criterion to show the author edit", name)
		}
	}
}

func TestAuthorEditWithoutASourceHasNoLeadingComma(t *testing.T) {
	r, idx := sample(t)
	r.Criteria[0].Criterion.Source = ""
	r.Criteria[0].Criterion.EditedByAuthor = new(true)
	if !strings.Contains(Markdown(r, idx, MarkdownOptions{}), "unverified (edited by author) - missing outcome check") {
		t.Fatal("expected the author edit alone in the result cell")
	}
}
