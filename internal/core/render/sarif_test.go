package render

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// sarifCase is one lgtmaybe parity case: the inputs and what lgtmaybe's
// finding_fingerprint, finding_identity and _sarif_uri return for them.
type sarifCase struct {
	Path        string  `json:"path"`
	Title       string  `json:"title"`
	Category    string  `json:"category"`
	Side        string  `json:"side"`
	Anchor      *string `json:"anchor"`
	Line        int     `json:"line"`
	Fingerprint string  `json:"fingerprint"`
	Identity    string  `json:"identity"`
	URI         string  `json:"uri"`
}

func TestFingerprintsAndURIsMatchLgtmaybe(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "..", "testdata", "lgtmaybe", "sarif", "cases.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Source string      `json:"source"`
		Cases  []sarifCase `json:"cases"`
	}
	if err := json.NewDecoder(gz).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) < 1000 || !strings.Contains(doc.Source, "9ee51c0") {
		t.Fatalf("%d cases from %q; regenerate with scripts/gen_sarif_fixtures.py", len(doc.Cases), doc.Source)
	}
	for i, c := range doc.Cases {
		if got := fingerprint(c.Path, c.Title); got != c.Fingerprint {
			t.Errorf("case %d: fingerprint(%q, %q) = %s, lgtmaybe gives %s", i, c.Path, c.Title, got, c.Fingerprint)
		}
		anchor := ""
		if c.Anchor != nil {
			anchor = *c.Anchor
		}
		if got := identity(c.Path, c.Category, c.Side, anchor, c.Line); got != c.Identity {
			t.Errorf("case %d: identity(%q, %q, %q, %q, %d) = %s, lgtmaybe gives %s", i, c.Path, c.Category, c.Side, anchor, c.Line, got, c.Identity)
		}
		if got := sarifURI(c.Path); got != c.URI {
			t.Errorf("case %d: sarifURI(%q) = %q, lgtmaybe gives %q", i, c.Path, got, c.URI)
		}
	}
}

func renderSARIF(t *testing.T, r contract.Result, idx contract.EvidenceIndex) []byte {
	t.Helper()
	out, err := SARIF(r, idx, SARIFOptions{ToolVersion: "0.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// sarifSchema is the vendored OASIS SARIF 2.1.0 schema.
func sarifSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "sarif", "sarif-schema-2.1.0.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	const id = "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json"
	if err := c.AddResource(id, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func validSARIF(t *testing.T, s *jsonschema.Schema, out []byte) map[string]any {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(doc); err != nil {
		t.Fatalf("not valid SARIF 2.1.0: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTheSampleSARIFMatchesItsGolden(t *testing.T) {
	r, idx := sample(t)
	golden(t, "report.sarif", string(renderSARIF(t, r, idx)))
}

// edgeResult has every kind of finding placement and a not_runnable verdict.
// Its first three findings are the probe hit, the sweep's route-only axe
// finding and the test audit's unconfirmed weak test.
func edgeResult(t *testing.T) (contract.Result, contract.EvidenceIndex) {
	t.Helper()
	r, idx := probed(t)
	no := false
	r.Verdict, r.Reason = contract.VerdictNotRunnable, "boot_failed"
	r.Findings = append(r.Findings,
		contract.Finding{ID: "f-5", Path: "src/old.ts", Line: 9, Side: "LEFT", Severity: contract.SeverityInfo, Title: "Removed guard", Body: "b", Category: "runtime", Source: "exercise", Confirmed: true},
		contract.Finding{ID: "f-6", Path: "src/a b#?.ts", Line: 3, Anchored: &no, Severity: contract.SeverityCritical, Title: "Naïve « quote » 🙂", Body: "b", Category: "security", Source: "probe", Confirmed: false},
		contract.Finding{ID: "f-7", CriterionID: "ac-2", Severity: contract.SeverityMedium, Title: "No location", Body: "b", Category: "runtime", Source: "exercise", Confirmed: true, EvidenceIDs: []string{"ev-missing"}},
	)
	return r, idx
}

func TestSARIFValidatesAgainstTheSchema(t *testing.T) {
	s := sarifSchema(t)
	r, idx := sample(t)
	validSARIF(t, s, renderSARIF(t, r, idx))
	r, idx = edgeResult(t)
	validSARIF(t, s, renderSARIF(t, r, idx))
	r.Findings = nil
	validSARIF(t, s, renderSARIF(t, r, idx))
}

// results returns the log's results keyed by the finding id property.
func results(t *testing.T, log map[string]any) (map[string]map[string]any, map[string]any) {
	t.Helper()
	run := log["runs"].([]any)[0].(map[string]any)
	out := map[string]map[string]any{}
	for _, x := range run["results"].([]any) {
		res := x.(map[string]any)
		out[res["properties"].(map[string]any)["findingId"].(string)] = res
	}
	return out, run
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSARIFPlacesEachFinding(t *testing.T) {
	r, idx := edgeResult(t)
	log := validSARIF(t, sarifSchema(t), renderSARIF(t, r, idx))
	res, run := results(t, log)

	driver := run["tool"].(map[string]any)["driver"].(map[string]any)
	if driver["name"] != "feature-complete" || driver["version"] != "0.1.0" {
		t.Errorf("driver %v", driver)
	}
	var ruleIDs []string
	for _, x := range driver["rules"].([]any) {
		ruleIDs = append(ruleIDs, x.(map[string]any)["id"].(string))
	}
	if got := strings.Join(ruleIDs, ","); got != "accessibility,runtime,security,tests" {
		t.Errorf("rules %s, want the sorted distinct categories", got)
	}

	for _, c := range []struct {
		id, want string
	}{
		// A file and a real head line: a region.
		{"f-1", `"locations":[{"physicalLocation":{"artifactLocation":{"uri":"src/app/api/invoices/export/route.ts","uriBaseId":"%SRCROOT%"},"region":{"startLine":14}}`},
		{"f-1", `"level":"error"`},
		{"f-1", `"ruleId":"security","ruleIndex":2`},
		{"f-1", `"route":"GET /api/invoices/export"`},
		{"f-1", `"evidence":["evidence/probe/idor-export.json"]`},
		{"f-1", `"featureCompleteFingerprint/v1":"` + fingerprint("src/app/api/invoices/export/route.ts", "Export returns another account's invoices") + `"`},
		// A route only: a logical location, no file.
		{"f-2", `"locations":[{"logicalLocations":[{"fullyQualifiedName":"GET /invoices","kind":"resource","name":"GET /invoices"}]}]`},
		{"f-2", `"level":"warning"`},
		{"f-2", `"featureCompleteIdentity/v1":"` + identity("GET /invoices", "accessibility", "RIGHT", "", 0) + `"`},
		// A file and a line from the model, unconfirmed: a region, as a note.
		{"f-3", `"region":{"startLine":34}`},
		{"f-3", `"level":"note"`},
		// The old side of the diff names the file but no line.
		{"f-5", `"locations":[{"physicalLocation":{"artifactLocation":{"uri":"src/old.ts","uriBaseId":"%SRCROOT%"}}}]`},
		// An unanchored line is a guess: no region. Unconfirmed is a note.
		{"f-6", `"locations":[{"physicalLocation":{"artifactLocation":{"uri":"src/a%20b%23%3F.ts","uriBaseId":"%SRCROOT%"}}}]`},
		{"f-6", `"level":"note"`},
		{"f-6", `"confirmed":false`},
		{"f-6", `"anchored":false`},
		// No file and no route: the criterion.
		{"f-7", `"locations":[{"logicalLocations":[{"fullyQualifiedName":"criterion ac-2","kind":"object","name":"criterion ac-2"}]}]`},
		{"f-7", `"criterionId":"ac-2"`},
		{"f-7", `"level":"warning"`},
		{"f-7", `"evidence":["ev-missing"]`},
	} {
		got := jsonOf(t, res[c.id])
		if !strings.Contains(got, c.want) {
			t.Errorf("%s lacks %s\n%s", c.id, c.want, got)
		}
	}
	if strings.Contains(jsonOf(t, res["f-2"]), "physicalLocation") {
		t.Error("a route-only finding has a physical location")
	}

	inv := jsonOf(t, run["invocations"])
	if !strings.Contains(inv, `"executionSuccessful":false`) || !strings.Contains(inv, "not_runnable: boot failed") {
		t.Errorf("a not_runnable run does not say so: %s", inv)
	}
	props := jsonOf(t, run["properties"])
	for _, s := range []string{`"verdict":"not_runnable"`, `"verdictRule":"V4"`, `"runKey":"` + r.RunKey + `"`} {
		if !strings.Contains(props, s) {
			t.Errorf("run properties lack %s: %s", s, props)
		}
	}
}

func TestSARIFLevelsCoverEverySeverity(t *testing.T) {
	for sev, want := range map[contract.Severity]string{
		contract.SeverityCritical: "error", contract.SeverityHigh: "error", contract.SeverityMedium: "warning",
		contract.SeverityLow: "note", contract.SeverityInfo: "note", "": "note",
	} {
		if got := sarifLevel(contract.Finding{Severity: sev, Confirmed: true}); got != want {
			t.Errorf("sarifLevel(%q) = %s, want %s", sev, got, want)
		}
		if got := sarifLevel(contract.Finding{Severity: sev}); got != "note" {
			t.Errorf("unconfirmed %q = %s, want note", sev, got)
		}
	}
}

func TestSARIFIsASCIIAndStable(t *testing.T) {
	r, idx := edgeResult(t)
	a, b := renderSARIF(t, r, idx), renderSARIF(t, r, idx)
	if !bytes.Equal(a, b) {
		t.Error("two renders differ")
	}
	for i, c := range a {
		if c > 0x7e || (c < 0x20 && c != '\n') {
			t.Fatalf("byte %d is %#x; the log must be printable ASCII", i, c)
		}
	}
	if !bytes.Contains(a, []byte(`Na\u00efve \u00ab quote \u00bb \ud83d\ude42`)) {
		t.Error("non-ASCII text is not escaped as \\u sequences")
	}
	var back map[string]any
	if err := json.Unmarshal(a, &back); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(jsonOf(t, back), "Naïve « quote » 🙂") {
		t.Error("the escaped text does not decode back")
	}
}
