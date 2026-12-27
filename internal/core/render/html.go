package render

import (
	"bytes"
	"cmp"
	_ "embed"
	"fmt"
	"html/template"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

//go:embed report.html.tmpl
var reportTemplate string

// HTMLOptions carry what report.html shows that the result does not hold.
// They come from fcx's own request and configuration, never from the result.
type HTMLOptions struct {
	// Repo is owner/name on the forge, empty in local mode.
	Repo string
	// Number is the pull request number, zero in local mode.
	Number int
	// Title is the pull request title.
	Title string
	// HeadSHA is the commit that ran.
	HeadSHA string
	// Notice is a banner across the top, such as the sample report's note
	// that its data is fake. Empty shows none.
	Notice string
}

// HTML renders report.html: one offline file with inline CSS and script, a
// Content-Security-Policy that allows only 'self' media, and relative links
// into evidence/. html/template escapes every string from the result, so a
// reasoning that holds <script> shows as text.
func HTML(r contract.Result, idx contract.EvidenceIndex, o HTMLOptions) ([]byte, error) {
	t, err := template.New("report.html").Funcs(template.FuncMap{"badge": badge}).Parse(reportTemplate)
	if err != nil {
		return nil, fmt.Errorf("render: html template: %w", err)
	}
	var b bytes.Buffer
	if err := t.Execute(&b, newHTMLView(r, idx, o)); err != nil {
		return nil, fmt.Errorf("render: html: %w", err)
	}
	return b.Bytes(), nil
}

type htmlView struct {
	PageTitle, Notice                string
	Verdict                          string
	Verified, Total                  int
	Repo, PRTitle, Head, Model, Rule string
	Number, RulesVersion, Exit       int
	Reason, Partial                  string
	Outside                          []string
	Warnings                         []contract.Warning
	Criteria                         []criterionView
	Findings                         []findingView
	Sweep                            []statView
	Compares                         []compareView
	Tests                            *testsView
	Security                         *securityView
	Index                            []indexRow
	Dropped                          []droppedView
	RunKey, Started, Finished        string
}

type criterionView struct {
	ID, Given, When, Then, Surface, Risk, Source string
	Number                                       int
	Edited                                       bool
	Status, Rule, ReasonCode                     string
	Quote, Proposed, Reasoning, Why              string
	Media                                        []mediaView
	Rows                                         []evidenceRow
}

type mediaView struct {
	ID, Href, Alt, Caption string
	Video                  bool
}

type evidenceRow struct {
	ID, Kind, Alt, Href, Path string
	Trace                     bool
	// Removed is true for an item whose redaction failed: its file was
	// removed, so it has no link.
	Removed bool
}

type findingView struct {
	Severity, Badge, Category, Source, Title, Body, Suggestion string
	Confirmed                                                  bool
	Where, Evidence                                            []string
}

type statView struct {
	N     int
	Label string
}

type compareView struct {
	Shots []mediaView
}

type testsView struct {
	Command, Outcome, Counts, Revert, Forward, Mutation, Untested string
	Stale                                                         []string
}

type securityView struct {
	Level, Routes, Hits, Details string
	Tools                        []string
}

type indexRow struct {
	ID, Href, Kind, Stage, Criterion, Size, SHA256, Short, Redaction string
}

type droppedView struct {
	Path, Size, Cap string
}

func newHTMLView(r contract.Result, idx contract.EvidenceIndex, o HTMLOptions) htmlView {
	v := htmlView{
		PageTitle:    "feature-complete report",
		Notice:       o.Notice,
		Verdict:      string(r.Verdict),
		Total:        len(r.Criteria),
		Repo:         o.Repo,
		Number:       o.Number,
		PRTitle:      o.Title,
		Head:         short(o.HeadSHA, 12),
		Rule:         r.VerdictRule,
		RulesVersion: r.RulesVersion,
		Exit:         r.Gate.ExitCode,
		Partial:      partialGuidance(r),
		Outside:      outsideLines(r.OutsideCalls),
		Warnings:     r.Warnings,
		RunKey:       r.RunKey,
		Started:      r.StartedAt.UTC().Format(time.RFC3339),
		Finished:     r.FinishedAt.UTC().Format(time.RFC3339),
	}
	if o.Repo != "" {
		v.PageTitle += " - " + o.Repo
		if o.Number > 0 {
			v.PageTitle += " #" + strconv.Itoa(o.Number)
		}
	}
	if r.Reason != "" {
		v.Reason = strings.ReplaceAll(r.Reason, "_", " ")
	}
	if r.Model != nil {
		v.Model = r.Model.Model
	}
	byID := make(map[string]contract.EvidenceItem, len(idx.Items))
	for _, it := range idx.Items {
		byID[it.ID] = it
	}
	for _, c := range r.Criteria {
		if c.Status == contract.StatusVerified {
			v.Verified++
		}
		v.Criteria = append(v.Criteria, newCriterionView(c, byID))
	}
	for _, f := range sortedFindings(reportFindings(r, idx)) {
		v.Findings = append(v.Findings, newFindingView(f))
	}
	v.Sweep = sweepStats(r.Sweep)
	v.Compares = compares(idx.Items)
	v.Tests = newTestsView(r)
	v.Security = newSecurityView(r)
	for _, it := range idx.Items {
		kind := string(it.Kind)
		if it.Subkind != "" {
			kind += "/" + it.Subkind
		}
		v.Index = append(v.Index, indexRow{
			ID: it.ID, Href: itemHref(it), Kind: kind, Stage: string(it.Stage),
			Criterion: cmp.Or(it.CriterionID, "-"), Size: thousands(it.Size),
			SHA256: it.SHA256, Short: short(it.SHA256, 16), Redaction: string(it.Redaction),
		})
	}
	for _, d := range idx.Dropped {
		v.Dropped = append(v.Dropped, droppedView{Path: d.Path, Size: thousands(d.Size), Cap: thousands(d.Cap)})
	}
	return v
}

func newCriterionView(c contract.CriterionResult, byID map[string]contract.EvidenceItem) criterionView {
	k := c.Criterion
	cv := criterionView{
		ID: k.ID, Number: k.Number, Given: k.Given, When: k.When, Then: k.Then,
		Surface: string(k.Surface), Risk: k.Risk, Source: k.Source,
		Edited: k.EditedByAuthor != nil && *k.EditedByAuthor,
		Status: string(c.Status), Rule: c.Rule, ReasonCode: c.ReasonCode,
		Quote: k.Quote, Proposed: string(c.ProposedStatus), Reasoning: c.Reasoning,
	}
	if c.Status == contract.StatusUnverified {
		cv.Why = whyUnverified(c)
	}
	for _, id := range c.EvidenceIDs {
		it, ok := byID[id]
		switch {
		case !ok:
			cv.Rows = append(cv.Rows, evidenceRow{ID: id, Kind: "unknown", Alt: "This id is not in the evidence index."})
		case it.Kind == contract.EvidencePreview:
			// A preview stands for its video, which is shown.
		case it.Kind == contract.EvidenceVideo:
			cv.Media = append(cv.Media, mediaView{ID: it.ID, Href: evidenceHref(it.Path), Alt: it.Alt, Video: true})
		case it.Kind == contract.EvidencePhoto:
			caption := "photo"
			if it.Viewport != nil {
				caption += " · " + it.Viewport.Name
			}
			cv.Media = append(cv.Media, mediaView{ID: it.ID, Href: evidenceHref(it.Path), Alt: it.Alt, Caption: caption})
		default:
			cv.Rows = append(cv.Rows, evidenceRow{
				ID: it.ID, Kind: string(it.Kind), Alt: it.Alt, Href: itemHref(it), Path: it.Path,
				Trace: it.Kind == contract.EvidenceTrace, Removed: it.Redaction == contract.RedactionFailed,
			})
		}
	}
	return cv
}

// whyUnverified explains, in a sentence, the rule that left a criterion
// unverified.
func whyUnverified(c contract.CriterionResult) string {
	switch c.ReasonCode {
	case "not_attempted":
		return "the run never attempted it."
	case "runtime_errors":
		return "the app logged errors during the last attempt."
	case "missing_outcome_check":
		return "no passing check proved the expected outcome. Record the effect and check the expected result in the same attempt."
	case "model_unverified":
		return "the model did not propose verified."
	case "check_disputed":
		return "the model proposed verified, but a check it wrote failed, so the evidence disagrees."
	case "no_evidence":
		if c.ProposedStatus == contract.StatusFailed {
			return "the model proposed failed, but no valid evidence backs it."
		}
		switch c.Criterion.Surface {
		case contract.SurfaceUI:
			return "a ui criterion needs a photo after the last action and a video or trace with at least one action."
		case contract.SurfaceAPI:
			return "an api criterion needs a request log with at least one completed request."
		case contract.SurfaceCLI:
			return "a cli criterion needs a terminal transcript."
		}
		return "the attempt did not record the evidence this criterion needs."
	}
	return "rule " + c.Rule + " decided it."
}

func newFindingView(f contract.Finding) findingView {
	fv := findingView{
		Severity: string(f.Severity), Badge: severityBadge(f.Severity), Category: f.Category,
		Source: f.Source, Title: f.Title, Body: f.Body, Suggestion: f.Suggestion, Confirmed: f.Confirmed, Evidence: f.EvidenceIDs,
	}
	switch {
	case f.Path != "" && f.Line > 0:
		fv.Where = append(fv.Where, fmt.Sprintf("%s:%d", f.Path, f.Line))
	case f.Path != "":
		fv.Where = append(fv.Where, f.Path)
	}
	if f.Route != nil {
		fv.Where = append(fv.Where, strings.TrimSpace(f.Route.Method+" "+f.Route.Path))
	}
	return fv
}

func sweepStats(s *contract.Sweep) []statView {
	if s == nil {
		return nil
	}
	var out []statView
	for _, c := range []struct {
		n     *int
		label string
	}{
		{s.Pages, "pages"},
		{s.ConsoleErrors, "console errors"},
		{s.FailedRequests, "failed requests"},
		{s.ServerLogErrors, "server log errors"},
		{s.AxeViolations, "axe violations"},
		{s.VisualChanges, "visual changes"},
	} {
		if c.n != nil {
			out = append(out, statView{N: *c.n, Label: c.label})
		}
	}
	return out
}

// compares groups the sweep's photos of one page at one viewport: base,
// head and, when the page changed, the diff. A photo's group is its path
// without the variant suffix.
func compares(items []contract.EvidenceItem) []compareView {
	order := []string{}
	groups := map[string]map[string]contract.EvidenceItem{}
	for _, it := range items {
		if it.Stage != contract.StageSweep || it.Kind != contract.EvidencePhoto || it.Variant == "" {
			continue
		}
		dot := strings.LastIndex(it.Path, ".")
		if dot < 0 {
			dot = len(it.Path)
		}
		key := strings.TrimSuffix(it.Path[:dot], "-"+it.Variant)
		if groups[key] == nil {
			groups[key] = map[string]contract.EvidenceItem{}
			order = append(order, key)
		}
		groups[key][it.Variant] = it
	}
	var out []compareView
	for _, key := range order {
		var cv compareView
		for _, variant := range []string{"base", "head", "diff"} {
			it, ok := groups[key][variant]
			if !ok {
				continue
			}
			caption := variant
			if it.Viewport != nil {
				caption += " · " + it.Viewport.Name
			}
			cv.Shots = append(cv.Shots, mediaView{ID: it.ID, Href: evidenceHref(it.Path), Alt: it.Alt, Caption: caption})
		}
		out = append(out, cv)
	}
	return out
}

func newTestsView(r contract.Result) *testsView {
	t := r.Tests
	if t == nil {
		return nil
	}
	tv := &testsView{Command: t.Command, Outcome: t.Outcome}
	if t.Passed != nil && t.Failed != nil {
		tv.Counts = fmt.Sprintf("%d passed, %d failed", *t.Passed, *t.Failed)
		if t.Skipped != nil {
			tv.Counts += fmt.Sprintf(", %d skipped", *t.Skipped)
		}
	}
	if rc := t.RevertCheck; rc != nil {
		switch {
		case !rc.Ran:
			tv.Revert = "The revert check did not run: " + strings.ReplaceAll(cmp.Or(rc.SkippedReason, "no reason given"), "_", " ") + "."
		case rc.NewTests != nil:
			n := *rc.NewTests
			tv.Revert = fmt.Sprintf("Revert check: %d of %d new %s fail without the change.", n-len(rc.PassWithoutChange), n, plural(n, "test", "tests"))
			tv.Stale = rc.PassWithoutChange
		}
	}
	tv.Forward = strings.Join(forwardSentences(t.ForwardCheck, func(n string) string { return n },
		func(r string) string { return strings.ReplaceAll(r, "_", " ") }), " ")
	tv.Mutation = strings.Join(mutationSentences(t.Mutation, func(r string) string { return strings.ReplaceAll(r, "_", " ") }), " ")
	if len(t.UntestedCriteria) > 0 {
		tv.Untested = criterionNames(r, t.UntestedCriteria, func(id string) string { return id })
	}
	return tv
}

func newSecurityView(r contract.Result) *securityView {
	s := r.Security
	if s == nil {
		return nil
	}
	if s.Level == "off" {
		return &securityView{Level: s.Level, Hits: "Probe disabled."}
	}
	sv := &securityView{Level: s.Level, Details: securityDetails(s, plain)}
	if s.RoutesProbed != nil {
		sv.Routes = routesProbed(*s.RoutesProbed)
	}
	for _, t := range s.Tools {
		sv.Tools = append(sv.Tools, strings.TrimSpace(t.Name+" "+t.Version))
	}
	hits := 0
	for _, f := range r.Findings {
		if f.Category == "security" && f.Confirmed {
			hits++
		}
	}
	sv.Hits = fmt.Sprintf("%d confirmed %s.", hits, plural(hits, "hit", "hits"))
	return sv
}

// itemHref links an item's file, or is empty when its redaction failed and
// the runner removed the file.
func itemHref(it contract.EvidenceItem) string {
	if it.Redaction == contract.RedactionFailed {
		return ""
	}
	return evidenceHref(it.Path)
}

// evidenceHref links a file under evidence/. Each path segment is escaped,
// so a name cannot add a scheme, a query or a fragment.
func evidenceHref(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return "evidence/" + strings.Join(segs, "/")
}

// badge is the CSS class for a verdict or criterion status. An unknown
// value gets the neutral class.
func badge(s string) string {
	switch s {
	case "verified", "failed", "unverified", "partially_verified", "not_runnable", "not_applicable":
		return s
	}
	return "not_applicable"
}

func severityBadge(s contract.Severity) string {
	switch s {
	case contract.SeverityCritical, contract.SeverityHigh:
		return "failed"
	case contract.SeverityMedium, contract.SeverityLow:
		return "unverified"
	}
	return "not_applicable"
}

// thousands writes n with commas between groups of three digits.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
