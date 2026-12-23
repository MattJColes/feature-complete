package render

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// SARIF 2.1.0 (OASIS). The schema URL is the canonical errata 01 one, as
// lgtmaybe's is; consumers key on version, not the URL.
const (
	sarifSchemaURI  = "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json"
	sarifInfoURI    = "https://feature-complete.coles.codes/"
	sarifHelpURI    = "https://feature-complete.coles.codes/reference/report-format/"
	sarifFallback   = "finding"
	fingerprintKey  = "featureCompleteFingerprint/v1"
	identityKey     = "featureCompleteIdentity/v1"
	sarifSourceRoot = "%SRCROOT%"
)

// SARIFOptions carry what the log names that the result does not hold.
type SARIFOptions struct {
	// ToolVersion is the version of feature-complete that found the
	// findings, the result's runner_version, written as the driver's version.
	ToolVersion string
}

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool        sarifTool         `json:"tool"`
	Invocations []sarifInvocation `json:"invocations"`
	Results     []sarifResult     `json:"results"`
	Properties  map[string]any    `json:"properties"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string       `json:"id"`
	ShortDescription sarifMessage `json:"shortDescription"`
	HelpURI          string       `json:"helpUri"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifInvocation struct {
	ExecutionSuccessful        bool                `json:"executionSuccessful"`
	StartTimeUTC               string              `json:"startTimeUtc,omitempty"`
	EndTimeUTC                 string              `json:"endTimeUtc,omitempty"`
	ToolExecutionNotifications []sarifNotification `json:"toolExecutionNotifications,omitempty"`
}

type sarifNotification struct {
	Level   string       `json:"level"`
	Message sarifMessage `json:"message"`
}

type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	RuleIndex           int               `json:"ruleIndex"`
	Level               string            `json:"level"`
	Message             sarifMessage      `json:"message"`
	Locations           []sarifLocation   `json:"locations"`
	PartialFingerprints map[string]string `json:"partialFingerprints"`
	Properties          map[string]any    `json:"properties"`
}

type sarifLocation struct {
	PhysicalLocation *sarifPhysical `json:"physicalLocation,omitempty"`
	LogicalLocations []sarifLogical `json:"logicalLocations,omitempty"`
}

type sarifPhysical struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           *sarifRegion  `json:"region,omitempty"`
}

type sarifArtifact struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

type sarifLogical struct {
	Name               string `json:"name"`
	FullyQualifiedName string `json:"fullyQualifiedName"`
	Kind               string `json:"kind"`
}

// SARIF renders the findings as a SARIF 2.1.0 log with one run, the same
// bytes for the same input. It is a port of lgtmaybe's render_sarif:
//
//   - one rule per distinct category, sorted;
//   - a file gets a region only when its line is real in the head file: a
//     line on the old side of the diff, or one whose anchor matched nothing,
//     is a guess, so the result names the file alone;
//   - a runtime finding with no file is placed by its route, or failing that
//     its criterion, as a logical location;
//   - partialFingerprints carry lgtmaybe's two hashes under versioned keys;
//   - non-ASCII text is written as \u escapes, so a log redirected on a
//     console with a legacy code page still decodes.
//
// An unconfirmed finding is a note whatever its severity, since only a
// confirmed one can fail the gate. A not_runnable run reports
// executionSuccessful false with a notification naming the reason. Failed
// criteria are not results: they have no place in the code, and report.md
// and report.html list them.
func SARIF(r contract.Result, idx contract.EvidenceIndex, o SARIFOptions) ([]byte, error) {
	paths := make(map[string]string, len(idx.Items))
	for _, it := range idx.Items {
		paths[it.ID] = "evidence/" + it.Path
	}
	ruleIDs := []string{}
	for _, f := range r.Findings {
		if id := cmp.Or(f.Category, sarifFallback); !slices.Contains(ruleIDs, id) {
			ruleIDs = append(ruleIDs, id)
		}
	}
	slices.Sort(ruleIDs)
	rules := make([]sarifRule, len(ruleIDs))
	for i, id := range ruleIDs {
		rules[i] = sarifRule{ID: id, ShortDescription: sarifMessage{Text: "feature-complete " + id + " findings"}, HelpURI: sarifHelpURI}
	}
	inv := sarifInvocation{ExecutionSuccessful: r.Verdict != contract.VerdictNotRunnable}
	if !r.StartedAt.IsZero() {
		inv.StartTimeUTC = r.StartedAt.UTC().Format(time.RFC3339)
	}
	if !r.FinishedAt.IsZero() {
		inv.EndTimeUTC = r.FinishedAt.UTC().Format(time.RFC3339)
	}
	if !inv.ExecutionSuccessful {
		inv.ToolExecutionNotifications = []sarifNotification{{
			Level:   "error",
			Message: sarifMessage{Text: "not_runnable: " + strings.ReplaceAll(cmp.Or(r.Reason, "no reason given"), "_", " ")},
		}}
	}
	results := make([]sarifResult, len(r.Findings))
	for i, f := range reportFindings(r, idx) {
		results[i] = sarifResultFor(f, slices.Index(ruleIDs, cmp.Or(f.Category, sarifFallback)), paths)
	}
	log := sarifLog{
		Schema:  sarifSchemaURI,
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name: "feature-complete", Version: o.ToolVersion, InformationURI: sarifInfoURI, Rules: rules,
			}},
			Invocations: []sarifInvocation{inv},
			Results:     results,
			Properties: map[string]any{
				"verdict": r.Verdict, "verdictRule": r.VerdictRule, "rulesVersion": r.RulesVersion, "runKey": r.RunKey,
			},
		}},
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(log); err != nil {
		return nil, fmt.Errorf("render: sarif: %w", err)
	}
	return asciiJSON(b.Bytes()), nil
}

func sarifResultFor(f contract.Finding, ruleIndex int, paths map[string]string) sarifResult {
	side := cmp.Or(f.Side, "RIGHT")
	anchored := f.Anchored == nil || *f.Anchored
	key := findingKey(f)
	var loc sarifLocation
	switch {
	case f.Path != "":
		loc.PhysicalLocation = &sarifPhysical{ArtifactLocation: sarifArtifact{URI: sarifURI(f.Path), URIBaseID: sarifSourceRoot}}
		if anchored && side == "RIGHT" && f.Line > 0 {
			loc.PhysicalLocation.Region = &sarifRegion{StartLine: f.Line}
		}
	case key != "":
		kind := "resource"
		if f.Route == nil {
			kind = "object"
		}
		loc.LogicalLocations = []sarifLogical{{Name: key, FullyQualifiedName: key, Kind: kind}}
	}
	props := map[string]any{
		"findingId": f.ID, "severity": f.Severity, "category": f.Category, "source": f.Source, "confirmed": f.Confirmed,
	}
	if f.Confidence != nil {
		props["confidence"] = *f.Confidence
	}
	for name, v := range map[string]string{
		"suggestion": f.Suggestion, "failureScenario": f.FailureScenario, "rule": f.Rule, "criterionId": f.CriterionID,
	} {
		if v != "" {
			props[name] = v
		}
	}
	if f.Route != nil {
		props["route"] = routeName(f.Route)
	}
	if !anchored {
		props["anchored"] = false
	}
	if len(f.EvidenceIDs) > 0 {
		ev := make([]string, len(f.EvidenceIDs))
		for i, id := range f.EvidenceIDs {
			ev[i] = cmp.Or(paths[id], id)
		}
		props["evidence"] = ev
	}
	locations := []sarifLocation{}
	if loc.PhysicalLocation != nil || loc.LogicalLocations != nil {
		locations = append(locations, loc)
	}
	return sarifResult{
		RuleID:    cmp.Or(f.Category, sarifFallback),
		RuleIndex: ruleIndex,
		Level:     sarifLevel(f),
		Message:   sarifMessage{Text: f.Title + "\n\n" + f.Body},
		Locations: locations,
		PartialFingerprints: map[string]string{
			fingerprintKey: fingerprint(key, f.Title),
			identityKey:    identity(key, f.Category, side, f.Anchor, f.Line),
		},
		Properties: props,
	}
}

// findingKey is what a finding is about, for its location and its hashes:
// its file, else its route, else its criterion.
func findingKey(f contract.Finding) string {
	switch {
	case f.Path != "":
		return f.Path
	case f.Route != nil:
		return routeName(f.Route)
	case f.CriterionID != "":
		return "criterion " + f.CriterionID
	}
	return ""
}

func routeName(r *contract.FindingRoute) string {
	return strings.TrimSpace(r.Method + " " + r.Path)
}

// sarifLevel folds the five severities onto SARIF's levels, as lgtmaybe's
// SARIF_LEVELS does. An unconfirmed finding is always a note.
func sarifLevel(f contract.Finding) string {
	if !f.Confirmed {
		return "note"
	}
	switch f.Severity {
	case contract.SeverityCritical, contract.SeverityHigh:
		return "error"
	case contract.SeverityMedium:
		return "warning"
	}
	return "note"
}

// fingerprint is lgtmaybe's finding_fingerprint: the first 12 hex digits of
// SHA-256 over the path and the stripped, lower-cased title.
func fingerprint(path, title string) string {
	return shortHash(path + "\n" + pyLower(strings.TrimFunc(title, pySpace)))
}

// identity is lgtmaybe's finding_identity: the path, category, side and the
// anchor with its white space collapsed, or the line when there is no
// anchor.
func identity(path, category, side, anchor string, line int) string {
	locator := strings.Join(strings.FieldsFunc(anchor, pySpace), " ")
	if locator == "" {
		locator = "L" + strconv.Itoa(line)
	}
	return shortHash(path + "\n" + category + "\n" + side + "\n" + locator)
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

// pySpace is Python's str.isspace: Unicode white space and the \x1c to \x1f
// separators.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// pyLower is Python's str.lower: Go's lower-casing plus the full mapping of
// U+0130 and the final sigma rule.
func pyLower(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case r == '\u0130': // İ
			b.WriteString("i\u0307")
		case r == '\u03a3' && finalSigma(rs, i): // Σ
			b.WriteRune('\u03c2') // ς
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// finalSigma is Unicode's Final_Sigma condition: a cased letter before the
// sigma and none after it, skipping case-ignorable characters both ways.
func finalSigma(rs []rune, i int) bool {
	before := false
	for j := i - 1; j >= 0; j-- {
		if caseIgnorable(rs[j]) {
			continue
		}
		before = cased(rs[j])
		break
	}
	if !before {
		return false
	}
	for j := i + 1; j < len(rs); j++ {
		if caseIgnorable(rs[j]) {
			continue
		}
		return !cased(rs[j])
	}
	return true
}

func cased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

func caseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', '^', '`', 0x00AD, 0x00B7, 0x2018, 0x2019, 0x2024, 0x2027:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// sarifURI is lgtmaybe's _sarif_uri: forward slashes, no leading slash, and
// every byte outside the unreserved set and "/" percent-encoded.
func sarifURI(path string) string {
	p := strings.TrimLeft(strings.ReplaceAll(path, `\`, "/"), "/")
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c < utf8.RuneSelf && (c == '/' || c == '-' || c == '.' || c == '_' || c == '~' ||
			('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// asciiJSON rewrites every non-ASCII rune in encoded JSON as a \u escape,
// with surrogate pairs above the Basic Multilingual Plane, as Python's
// json.dumps does by default. Non-ASCII only occurs inside strings.
func asciiJSON(in []byte) []byte {
	var b bytes.Buffer
	for _, r := range string(in) {
		switch {
		case r < utf8.RuneSelf:
			b.WriteRune(r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.Bytes()
}

// FindingIDs returns the SARIF fingerprint and identity used to match inline comments.
func FindingIDs(f contract.Finding, side string) (string, string) {
	return fingerprint(f.Path, f.Title), identity(f.Path, f.Category, side, f.Anchor, f.Line)
}
