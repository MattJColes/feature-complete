package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MattJColes/feature-complete/schemas"
)

func newValidator(t *testing.T) *Validator {
	t.Helper()
	v, err := NewValidator()
	if err != nil {
		t.Fatalf("NewValidator: %v", err)
	}
	return v
}

func readExample(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "examples", filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	return raw
}

// exampleEvents returns every line of the example event stream, plus the two
// event types the stream does not show, so each type is round-tripped.
func exampleEvents(t *testing.T) [][]byte {
	t.Helper()
	var lines [][]byte
	for line := range bytes.Lines(readExample(t, "contract/run-events.ndjson")) {
		if line = bytes.TrimSpace(line); len(line) > 0 {
			lines = append(lines, line)
		}
	}
	extra := []map[string]any{
		{"type": "run_resumed", "data": map[string]any{
			"recovery_attempt": 1, "completed_stages": []string{"intent", "boot"},
		}},
		{"type": "warning", "data": map[string]any{
			"code": "infra_not_verified", "message": "infra/lib/api-stack.ts was not verified",
		}},
	}
	var first map[string]any
	if err := json.Unmarshal(lines[0], &first); err != nil {
		t.Fatalf("parse first event: %v", err)
	}
	for i, e := range extra {
		e["contract_version"] = first["contract_version"]
		e["run_key"] = first["run_key"]
		e["ts"] = first["ts"]
		e["seq"] = 1000 + i
		lines = append(lines, mustJSON(t, e))
	}
	return lines
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

// semantic decodes JSON into plain values, so two documents compare equal
// when they hold the same data, whatever their spacing or key order.
func semantic(t *testing.T, raw []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return normaliseNumbers(v)
}

// normaliseNumbers makes 2 and 2.0 equal, since Go writes a whole float
// without the fraction.
func normaliseNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return x.String()
		}
		return f
	case map[string]any:
		for k, e := range x {
			x[k] = normaliseNumbers(e)
		}
	case []any:
		for i, e := range x {
			x[i] = normaliseNumbers(e)
		}
	}
	return v
}

func TestExamplesRoundTripWithNoDiff(t *testing.T) {
	v := newValidator(t)
	type example struct {
		name string
		kind Kind
		raw  []byte
		into func() any
	}
	summary := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		d["security"] = map[string]any{
			"level":    "baseline",
			"excluded": []string{"/archive/*"},
			"skipped": []map[string]string{
				{"check": "headers", "route": "/home", "reason": "No response"},
				{"check": "cookies", "reason": "No data"},
			},
		}
	})
	examples := []example{
		{"report with security summary", KindResult, summary, func() any { return new(Result) }},
		{"run-request.json", KindRequest, readExample(t, "contract/run-request.json"), func() any { return new(Request) }},
		{"report.json", KindResult, readExample(t, "report/report.json"), func() any { return new(Result) }},
		{"evidence.json", KindEvidenceIndex, readExample(t, "report/evidence/evidence.json"), func() any { return new(EvidenceIndex) }},
	}
	for i, line := range exampleEvents(t) {
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatalf("event %d: %v", i, err)
		}
		examples = append(examples, example{
			"event " + head.Type, KindEvent, line, func() any { return new(Event) },
		})
	}

	seenTypes := map[EventType]bool{}
	for _, ex := range examples {
		t.Run(ex.name, func(t *testing.T) {
			if err := v.Validate(ex.kind, ex.raw); err != nil {
				t.Fatalf("example does not validate: %v", err)
			}
			typed := ex.into()
			if err := json.Unmarshal(ex.raw, typed); err != nil {
				t.Fatalf("decode into Go type: %v", err)
			}
			out, err := json.Marshal(typed)
			if err != nil {
				t.Fatalf("encode Go type: %v", err)
			}
			if diff := cmp.Diff(semantic(t, ex.raw), semantic(t, out)); diff != "" {
				t.Errorf("round trip changed the document (-example +Go):\n%s", diff)
			}
			if err := v.Validate(ex.kind, out); err != nil {
				t.Errorf("re-encoded document does not validate: %v", err)
			}
			if e, ok := typed.(*Event); ok {
				seenTypes[e.Type] = true
				if e.Data == nil || e.Data.EventType() != e.Type {
					t.Errorf("event data %T does not match type %q", e.Data, e.Type)
				}
			}
		})
	}
	for _, et := range schemaEnum(t, "run-event.schema.json", "properties", "type") {
		if !seenTypes[EventType(et)] {
			t.Errorf("event type %q has no round-trip example", et)
		}
	}
}

// schemaEnum reads an enum from an embedded schema by its path of keys.
func schemaEnum(t *testing.T, file string, path ...string) []string {
	t.Helper()
	raw, err := schemas.FS.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	var node any
	if err := json.Unmarshal(raw, &node); err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	for _, key := range path {
		node = node.(map[string]any)[key]
	}
	var out []string
	for _, e := range node.(map[string]any)["enum"].([]any) {
		out = append(out, e.(string))
	}
	return out
}

func TestEveryEventTypeHasAGoType(t *testing.T) {
	for _, et := range schemaEnum(t, "run-event.schema.json", "properties", "type") {
		data, err := newEventData(EventType(et))
		if err != nil {
			t.Errorf("%s: %v", et, err)
			continue
		}
		if data.EventType() != EventType(et) {
			t.Errorf("%s decodes into %T, which reports %q", et, data, data.EventType())
		}
	}
	if _, err := newEventData("made_up"); err == nil {
		t.Error("an unknown event type decoded without error")
	}
}

// withField returns raw with a top-level field set, or removed when value
// is nil.
func withField(t *testing.T, raw []byte, set func(doc map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	set(doc)
	return mustJSON(t, doc)
}

func TestValidateRefusesADifferentMajor(t *testing.T) {
	v := newValidator(t)
	for _, c := range []struct {
		kind Kind
		raw  []byte
	}{
		{KindResult, readExample(t, "report/report.json")},
		{KindRequest, readExample(t, "contract/run-request.json")},
		{KindEvent, exampleEvents(t)[0]},
	} {
		t.Run(string(c.kind), func(t *testing.T) {
			raw := withField(t, c.raw, func(d map[string]any) { d["contract_version"] = "2.0" })
			err := v.Validate(c.kind, raw)
			var verr *VersionError
			if !errors.As(err, &verr) {
				t.Fatalf("got %v, want a *VersionError", err)
			}
			if !strings.Contains(err.Error(), "2.0") || !strings.Contains(err.Error(), Version) {
				t.Errorf("error %q does not name both versions", err)
			}
		})
	}
}

// A newer minor may add an optional field inside a criterion's expected, so
// the lenient compile must lift maxProperties and propertyNames there too.
func TestLenientAcceptsNewFieldsInsideExpected(t *testing.T) {
	v := newValidator(t)
	result := readExample(t, "report/report.json")
	withExtra := func(version string) func(map[string]any) {
		return func(d map[string]any) {
			d["contract_version"] = version
			criteria := d["criteria"].([]any)
			exchange := criteria[3].(map[string]any)["criterion"].(map[string]any)["expected"].(map[string]any)
			exchange["added_in_a_later_minor"] = true
			criteria[2].(map[string]any)["criterion"].(map[string]any)["expected"] = map[string]any{
				"kind": "transcript", "contains": "timeout", "exit_code": 124, "added_in_a_later_minor": true,
			}
		}
	}
	if err := v.Validate(KindResult, withField(t, result, withExtra("6.1"))); err != nil {
		t.Errorf("a 6.1 result with new optional fields inside expected was refused: %v", err)
	}
	if err := v.Validate(KindResult, withField(t, result, withExtra(Version))); err == nil {
		t.Errorf("a %s result with unknown fields inside expected was accepted", Version)
	}
}

func TestValidateIgnoresUnknownFieldsOnlyFromANewerMinor(t *testing.T) {
	v := newValidator(t)
	addFields := func(version string) func(map[string]any) {
		return func(d map[string]any) {
			d["contract_version"] = version
			d["added_in_a_later_minor"] = true
			d["gate"].(map[string]any)["also_new"] = "x"
		}
	}
	result := readExample(t, "report/report.json")

	if err := v.Validate(KindResult, withField(t, result, addFields("6.1"))); err != nil {
		t.Errorf("a 6.1 result with new optional fields was refused: %v", err)
	}
	if err := v.Validate(KindResult, withField(t, result, addFields(Version))); err == nil {
		t.Errorf("a %s result with unknown fields was accepted", Version)
	}

	// A newer minor still gets every rule the known schema has.
	broken := withField(t, result, func(d map[string]any) {
		d["contract_version"] = "6.1"
		d["verdict"] = "probably_fine"
	})
	if err := v.Validate(KindResult, broken); err == nil {
		t.Error("a 6.1 result with an unknown verdict was accepted")
	}
}

// A verified proposal that a failed check disputes ends unverified with
// reason check_disputed (rules v2). Adding that reason to the enum is why
// contract 2.0 is a major: a 1.x reader would refuse it.
func TestResultCarriesTheDisputedCheckReason(t *testing.T) {
	v := newValidator(t)
	disputed := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		c := d["criteria"].([]any)[0].(map[string]any)
		c["proposed_status"], c["status"], c["rule"], c["reason_code"] = "verified", "unverified", "C2", "check_disputed"
	})
	if err := v.Validate(KindResult, disputed); err != nil {
		t.Errorf("a result with reason check_disputed was refused: %v", err)
	}
}

// The gateway's warnings and the outside calls a result lists (ADR 0014).
// New warning codes are why contract 3.0 is a major: a 2.x reader would
// refuse them. dependency_synthesised is added with dependency_refused, so
// synthesis needs no second major.
func TestResultCarriesOutsideCalls(t *testing.T) {
	v := newValidator(t)
	withCalls := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		d["warnings"] = []any{
			map[string]any{"code": "dependency_refused", "message": "The app's calls to api.payments.test were refused."},
			map[string]any{"code": "dependency_synthesised", "message": "A model wrote the answers from api.x.test."},
		}
		d["outside_calls"] = map[string]any{
			"calls": []any{
				map[string]any{"stage": "boot", "host": "auth.test", "method": "GET", "path": "/jwks", "status": 200,
					"answered_by": "provider", "evidence_id": "ev-0003"},
				map[string]any{"criterion_id": "ac-1", "attempt": 1, "stage": "exercise", "host": "api.payments.test",
					"method": "POST", "path": "/v1/charges", "status": 200, "answered_by": "fake",
					"fake_file": "fc/fakes/api.payments.test.yml", "evidence_id": "ev-0001"},
				map[string]any{"stage": "boot", "host": "api.other.test", "method": "GET", "path": "/", "status": 502,
					"answered_by": "refused", "reason": "no-fake", "evidence_id": "ev-0002"},
				map[string]any{"stage": "boot", "host": "pinned.test", "answered_by": "handshake_failed",
					"reason": "tls: unknown certificate authority", "evidence_id": "ev-0002"},
			},
			"fake_files": []any{map[string]any{"path": "fc/fakes/api.payments.test.yml", "changed": true}},
		}
	})
	if err := v.Validate(KindResult, withCalls); err != nil {
		t.Errorf("a result with outside calls was refused: %v", err)
	}
	bad := withField(t, withCalls, func(d map[string]any) {
		d["outside_calls"].(map[string]any)["calls"].([]any)[0].(map[string]any)["answered_by"] = "real"
	})
	if err := v.Validate(KindResult, bad); err == nil {
		t.Error("an unknown answer source was accepted")
	}
	if !strings.HasPrefix(Version, "6.") {
		t.Errorf("Version is %s; correction receipts change the contract's major", Version)
	}
}

func TestValidateRefusesPathsOutsideEvidence(t *testing.T) {
	v := newValidator(t)
	index := readExample(t, "report/evidence/evidence.json")
	for _, path := range []string{
		"../../.git/config",
		"ac-1/../../escape.txt",
		"..",
		"/etc/passwd",
		".hidden/file",
	} {
		t.Run(path, func(t *testing.T) {
			raw := withField(t, index, func(d map[string]any) {
				d["items"].([]any)[0].(map[string]any)["path"] = path
			})
			if err := v.Validate(KindEvidenceIndex, raw); err == nil {
				t.Errorf("evidence path %q was accepted", path)
			}
		})
	}
}

func TestValidateRefusesBadInput(t *testing.T) {
	v := newValidator(t)
	result := readExample(t, "report/report.json")
	cases := []struct {
		name string
		kind Kind
		raw  []byte
	}{
		{"unknown kind", Kind("manifesto"), result},
		{"not JSON", KindResult, []byte("{not json")},
		{"trailing data", KindResult, append(append([]byte{}, result...), []byte(" {}")...)},
		{"wrong kind", KindRequest, result},
		{"missing version", KindResult, withField(t, result, func(d map[string]any) { delete(d, "contract_version") })},
		{"malformed version", KindResult, withField(t, result, func(d map[string]any) { d["contract_version"] = "one" })},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := v.Validate(c.kind, c.raw); err == nil {
				t.Error("accepted")
			}
		})
	}
}

func TestCheckVersion(t *testing.T) {
	cases := []struct {
		version   string
		wantErr   bool
		wantMajor bool // the error is a *VersionError
	}{
		{"6.0", false, false},
		{"6.4", false, false},
		{"6.10", false, false},
		{"1.2", true, true},
		{"2.0", true, true},
		{"3.0", true, true},
		{"4.5", true, true},
		{"5.0", true, true},
		{"7.0", true, true},
		{"2", true, false},
		{"2.", true, false},
		{".1", true, false},
		{"2.x", true, false},
		{"v2.0", true, false},
		{"2.0.0", true, false},
		{"", true, false},
	}
	for _, c := range cases {
		t.Run(c.version, func(t *testing.T) {
			err := CheckVersion(c.version)
			if (err != nil) != c.wantErr {
				t.Fatalf("CheckVersion(%q) = %v, want error %v", c.version, err, c.wantErr)
			}
			var verr *VersionError
			if errors.As(err, &verr) != c.wantMajor {
				t.Errorf("CheckVersion(%q) = %v, want *VersionError %v", c.version, err, c.wantMajor)
			}
		})
	}
}

func TestProblemsNameEachLeafAndSkipGenericLines(t *testing.T) {
	v := newValidator(t)
	raw := []byte(`{"version":1,"app":{"start":"up","helth":"http://app/","base_url":"http://app"},"budget":{"max_minutes":"lots"}}`)
	err := v.Validate(KindManifest, raw)
	if err == nil {
		t.Fatal("accepted an invalid manifest")
	}
	got := Problems(err)
	want := []string{
		"at /app: missing property 'health'",
		"at /app: additional properties 'helth' not allowed",
		"at /budget/max_minutes: got string, want integer",
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("problems %q lack %q", got, w)
		}
	}
	for _, p := range got {
		if strings.HasSuffix(p, ": validation failed") {
			t.Errorf("generic line %q", p)
		}
	}
	if got := Problems(errors.New("boom")); !slices.Equal(got, []string{"boom"}) {
		t.Errorf("plain error gave %q", got)
	}
}

func TestProblemsNameALeafBehindAReference(t *testing.T) {
	v := newValidator(t)
	raw := []byte(`{"version":1,"app":{"start":"docker compose up","health":"http://app/","base_url":"http://app"},` +
		`"model":{"provider":"nope","model":"m"}}`)
	err := v.Validate(KindManifest, raw)
	if err == nil {
		t.Fatal("accepted a provider the schema does not list")
	}
	got := Problems(err)
	want := "at /model/provider: value must be one of 'anthropic', 'openai', 'openrouter', 'zai', " +
		"'bedrock', 'vertex', 'azure', 'ollama', 'openai-compatible'"
	if !slices.Equal(got, []string{want}) {
		t.Errorf("problems %q, want [%q]", got, want)
	}
}

func TestTriageWorkGoesToTheTriageModel(t *testing.T) {
	cases := map[string]struct {
		m    *ModelChoice
		want string
	}{
		"a triage model is set": {&ModelChoice{Model: "big", TriageModel: "small"}, "small"},
		"no triage model":       {&ModelChoice{Model: "big"}, "big"},
		"no model at all":       {nil, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.m.Triage(); got != tc.want {
				t.Errorf("Triage() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAttemptWindowsRoundTripAndRemainOptional(t *testing.T) {
	v := newValidator(t)
	sample := readExample(t, "report/report.json")
	for _, version := range []string{"6.0", "6.1"} {
		raw := withField(t, sample, func(d map[string]any) {
			d["contract_version"] = version
			for _, entry := range d["criteria"].([]any) {
				c := entry.(map[string]any)
				delete(c, "attempt_windows")
				if version == "6.1" {
					c["attempt_windows"] = []any{map[string]any{"number": 1, "started_at": "2026-12-14T09:05:30Z", "finished_at": "2026-12-14T09:06:15Z"}}
				}
			}
		})
		if err := v.Validate(KindResult, raw); err != nil {
			t.Fatal(err)
		}
		var r Result
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		w := r.Criteria[0].AttemptWindows
		if version == "6.1" && (len(w) != 1 || w[0].Number != 1 || !w[0].StartedAt.Before(w[0].FinishedAt)) {
			t.Fatalf("windows: %+v", w)
		}
		out, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Validate(KindResult, out); err != nil {
			t.Fatal(err)
		}
		if version == "6.0" && bytes.Contains(out, []byte("attempt_windows")) {
			t.Fatal("invented windows for an old result")
		}
	}
}

func TestForwardCheckRoundTripsAndRemainsOptional(t *testing.T) {
	v := newValidator(t)
	sample := readExample(t, "report/report.json")
	raw := withField(t, sample, func(d map[string]any) {
		d["contract_version"] = Version
		d["tests"].(map[string]any)["forward_check"] = map[string]any{
			"ran": true, "changed_tests": 2, "deleted_tests": 1,
			"edited_to_pass":       []any{"total_test.go::TestTotalSums"},
			"changed_as_described": []any{"total_test.go::TestTotalRounds"},
			"deleted_failing":      []any{"old_test.go::TestOld"},
		}
	})
	if err := v.Validate(KindResult, raw); err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	fc := r.Tests.ForwardCheck
	if fc == nil || !fc.Ran || *fc.ChangedTests != 2 || *fc.DeletedTests != 1 || len(fc.EditedToPass) != 1 || len(fc.ChangedAsDescribed) != 1 || len(fc.DeletedFailing) != 1 {
		t.Fatalf("forward check: %+v", fc)
	}
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(KindResult, out); err != nil {
		t.Fatal(err)
	}
	bad := withField(t, sample, func(d map[string]any) {
		d["tests"].(map[string]any)["forward_check"] = map[string]any{"ran": true, "changed_tests": -1}
	})
	if err := v.Validate(KindResult, bad); err == nil {
		t.Fatal("a negative count was accepted")
	}
	skipped := withField(t, sample, func(d map[string]any) {
		d["tests"].(map[string]any)["forward_check"] = map[string]any{"ran": false, "skipped_reason": "no base checkout"}
	})
	if err := v.Validate(KindResult, skipped); err != nil {
		t.Fatal(err)
	}
}

// Contract 4.3 adds the request's risk level and the result's mutation
// summary. Both are optional, so a document without them still loads.
func TestRiskAndMutationRoundTripAndRemainOptional(t *testing.T) {
	v := newValidator(t)
	request := withField(t, readExample(t, "contract/run-request.json"), func(d map[string]any) {
		d["risk"] = map[string]any{"level": "high", "source": "lgtmaybe_review"}
	})
	if err := v.Validate(KindRequest, request); err != nil {
		t.Fatalf("a request with a risk level was refused: %v", err)
	}
	var req Request
	if err := json.Unmarshal(request, &req); err != nil {
		t.Fatal(err)
	}
	if req.Risk == nil || req.Risk.Level != RiskHigh || req.Risk.Source != RiskSourceReview {
		t.Fatalf("risk: %+v", req.Risk)
	}
	for _, level := range []string{"unknown", "low", "medium", "high", "critical"} {
		for _, source := range []string{"lgtmaybe_review", "lgtmaybe_comment", "none"} {
			raw := withField(t, request, func(d map[string]any) { d["risk"] = map[string]any{"level": level, "source": source} })
			if err := v.Validate(KindRequest, raw); err != nil {
				t.Errorf("risk %s from %s was refused: %v", level, source, err)
			}
		}
	}
	for _, bad := range []map[string]any{
		{"level": "severe", "source": "none"},
		{"level": "high", "source": "a label"},
		{"level": "high"},
	} {
		raw := withField(t, request, func(d map[string]any) { d["risk"] = bad })
		if err := v.Validate(KindRequest, raw); err == nil {
			t.Errorf("risk %v was accepted", bad)
		}
	}

	result := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		d["tests"].(map[string]any)["mutation"] = map[string]any{
			"ran": true, "mutants": 40, "killed": 37, "survived": 2, "timed_out": 1, "not_run": 80,
			"partial": true, "stop_reason": "timeout", "skipped_languages": []any{"ruby"},
		}
	})
	if err := v.Validate(KindResult, result); err != nil {
		t.Fatalf("a result with a mutation summary was refused: %v", err)
	}
	var r Result
	if err := json.Unmarshal(result, &r); err != nil {
		t.Fatal(err)
	}
	m := r.Tests.Mutation
	if m == nil || !m.Ran || *m.Survived != 2 || !m.Partial || m.StopReason != "timeout" {
		t.Fatalf("mutation: %+v", m)
	}
	skipped := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		d["tests"].(map[string]any)["mutation"] = map[string]any{
			"ran": false, "skipped_reason": "the risk of change is medium, and the check runs only on high or critical",
		}
	})
	if err := v.Validate(KindResult, skipped); err != nil {
		t.Fatalf("a skipped mutation check was refused: %v", err)
	}
	var s Result
	if err := json.Unmarshal(skipped, &s); err != nil {
		t.Fatal(err)
	}
	if m := s.Tests.Mutation; m == nil || m.Ran || !strings.Contains(m.SkippedReason, "medium") {
		t.Fatalf("skipped mutation: %+v", m)
	}
	renamed := withField(t, skipped, func(d map[string]any) {
		mu := d["tests"].(map[string]any)["mutation"].(map[string]any)
		mu["skip_reason"] = mu["skipped_reason"]
		delete(mu, "skipped_reason")
	})
	if err := v.Validate(KindResult, renamed); err == nil {
		t.Error("an unknown mutation field was accepted")
	}
	negative := withField(t, result, func(d map[string]any) {
		d["tests"].(map[string]any)["mutation"].(map[string]any)["killed"] = -1
	})
	if err := v.Validate(KindResult, negative); err == nil {
		t.Error("a negative count was accepted")
	}

	old := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		d["contract_version"] = Version
		delete(d["tests"].(map[string]any), "mutation")
	})
	if err := v.Validate(KindResult, old); err != nil {
		t.Fatalf("a result without mutation was refused: %v", err)
	}
	var oldResult Result
	if err := json.Unmarshal(old, &oldResult); err != nil {
		t.Fatal(err)
	}
	if oldResult.Tests == nil {
		t.Fatal("a result without mutation lost its tests object")
	}
	if oldResult.Tests.Mutation != nil {
		t.Fatal("invented a mutation summary for an old result")
	}
}

func TestSecurityReporting43(t *testing.T) {
	raw := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
		d["contract_version"] = Version
		d["security"] = map[string]any{"level": "baseline"}
	})
	if err := newValidator(t).Validate(KindResult, raw); err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(&Security{Level: "baseline"}, r.Security); diff != "" {
		t.Errorf("security summary (-want +got):\n%s", diff)
	}
}

func TestSkippedCheckRequiresNameAndReason(t *testing.T) {
	v := newValidator(t)
	for _, entry := range []map[string]string{{"check": "headers"}, {"reason": "no response"}, {"check": "headers", "reason": ""}} {
		raw := withField(t, readExample(t, "report/report.json"), func(d map[string]any) {
			d["security"] = map[string]any{"level": "baseline", "skipped": []any{entry}}
		})
		if err := v.Validate(KindResult, raw); err == nil {
			t.Errorf("accepted incomplete skipped check %v", entry)
		}
	}
}

func TestRequestBoundsParallelism(t *testing.T) {
	v := newValidator(t)
	request := readExample(t, "contract/run-request.json")
	for _, tc := range []struct {
		value any
		valid bool
	}{{1, true}, {4, true}, {0, false}, {5, false}, {1.5, false}, {"2", false}} {
		raw := withField(t, request, func(doc map[string]any) { doc["manifest"].(map[string]any)["parallelism"] = tc.value })
		if err := v.Validate(KindRequest, raw); (err == nil) != tc.valid {
			t.Errorf("parallelism %#v: %v", tc.value, err)
		}
	}
}

func TestExpectedObservation(t *testing.T) {
	v := newValidator(t)
	for _, tc := range []struct {
		expected string
		valid    bool
	}{
		{`{"kind":"exchange","contains":"paid"}`, false},
		{`{"kind":"exchange","method":"GET","path":"//other","contains":"paid"}`, false},
		{`{"kind":"exchange","method":"GET","path":"/invoice","contains":"paid"}`, true},
		{`{"kind":"browser_property","equals":"true"}`, false},
		{`{"kind":"exchange","path":"/invoice","method":"GET","status":200}`, true},
		{`{"kind":"unsupported"}`, true},
		{`{"kind":"exchange"}`, false},
		{`{"kind":"exchange","contains":""}`, false},
		{`{"kind":"exchange","status":800}`, false},
		{`{"kind":"exchange","evidence_id":"ev-0001","contains":"paid"}`, false},
		{`{"kind":"transcript","status":200}`, false},
		{`{"kind":"transcript","contains":"timeout","exit_code":124}`, true},
		{`{"kind":"transcript","contains":"timeout","exit_code":256}`, false},
		{`{"kind":"transcript","contains":"timeout","absent":"pass"}`, false},
		{`{"kind":"unsupported","contains":"paid"}`, false},
	} {
		data := []byte(`{"id":"ac-1","number":1,"given":"an invoice","when":"read","then":"paid","risk":"high","surface":"api","source":"assumed","expected":` + tc.expected + `}`)
		if err := v.Validate(KindCriterion, data); (err == nil) != tc.valid {
			t.Errorf("expected %s: %v", tc.expected, err)
		}
	}
}
