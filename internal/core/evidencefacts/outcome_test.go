package evidencefacts_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

type proof struct {
	c      contract.Criterion
	window contract.AttemptWindow
	items  []contract.EvidenceItem
	data   map[string]string
}

func (p proof) verify(want evidencefacts.Expectation) (bool, error) {
	return want.Verify(p.c, p.window, "http://app", p.items, func(it contract.EvidenceItem) ([]byte, error) {
		return []byte(p.data[it.ID]), nil
	})
}

func (p proof) set(index int, raw string) {
	it := &p.items[index]
	it.Size = int64(len(raw))
	it.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	p.data[it.ID] = raw
}

func recordedProof(t *testing.T, s contract.Surface, want evidencefacts.Expectation, raw string) proof {
	t.Helper()
	now := time.Unix(100, 0)
	p := proof{c: contract.Criterion{ID: "ac-1", Surface: s}, window: contract.AttemptWindow{Number: 2, StartedAt: now, FinishedAt: now.Add(time.Second)}, data: map[string]string{}}
	target := contract.EvidenceItem{ID: "ev-0001", Path: "target", Stage: contract.StageExercise, Attempt: 2, CriterionID: "ac-1", Source: "tool", CapturedAt: now, Redaction: contract.RedactionApplied}
	check := target
	check.ID, check.Kind, check.Tool, check.MediaType, check.Path = "ev-0002", contract.EvidenceCheck, "check", "application/json", "check.json"
	check.CapturedAt = p.window.FinishedAt
	target.Kind, target.Subkind, target.Tool, target.MediaType = contract.EvidenceLog, string(want.Kind), "browser", "text/plain"
	switch want.Kind {
	case "browser_property":
		target.MediaType = "application/json"
	case "transcript":
		target.Tool = "shell"
	case "exchange":
		p.c.Expected = &contract.Expectation{Kind: "exchange", Method: "GET", Path: "/invoice"}
		target.Kind, target.Tool, target.MediaType, target.RequestsCompleted = contract.EvidenceNetwork, "http", "application/json", new(1)
	}
	in := want.Assertion
	in.EvidenceID = target.ID
	result, err := in.Evaluate(target, []byte(raw), s, "http://app")
	if err != nil {
		t.Fatal(err)
	}
	check.Outcome = result.Outcome
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	p.items = []contract.EvidenceItem{target, check}
	p.set(0, raw)
	p.set(1, string(b))
	return p
}

const paid = `{"request":{"method":"GET","url":"http://app/invoice"},"response":{"status":200,"body":"settled"}}`

func TestProofRequiresTheExpectedResult(t *testing.T) {
	for _, tc := range []struct {
		name         string
		surface      contract.Surface
		want         evidencefacts.Expectation
		right, wrong string
	}{
		{"HTTP", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Contains: "settled"}}, paid, strings.Replace(paid, "settled", "pending", 1)},
		{"selected option", contract.SurfaceUI, evidencefacts.Expectation{Kind: "browser_property", Assertion: evidencefacts.Assertion{Equals: new("true")}}, `{"role":"option","name":"Blue","property":"selected","value":"true"}`, `{"role":"option","name":"Blue","property":"selected","value":"false"}`},
		{"browser", contract.SurfaceUI, evidencefacts.Expectation{Kind: "aria_snapshot", Assertion: evidencefacts.Assertion{PageURL: "/saved"}}, "Page URL: http://app/saved\n- text: saved", "Page URL: http://app/edit\n- text: saved"},
		{"CLI", contract.SurfaceCLI, evidencefacts.Expectation{Kind: "transcript", Assertion: evidencefacts.Assertion{Contains: "3 rows"}}, "$ export\n3 rows\n[exit 0]\n", "$ export\n0 rows\n[exit 0]\n"},
		{"worker", contract.SurfaceCLI, evidencefacts.Expectation{Kind: "transcript", Assertion: evidencefacts.Assertion{Contains: "job 7 completed"}}, "$ jobs\njob 7 completed\n[exit 0]\n", "$ jobs\njob 7 queued\n[exit 0]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, raw := range []string{tc.right, tc.wrong} {
				p := recordedProof(t, tc.surface, tc.want, raw)
				if ok, err := p.verify(tc.want); err != nil || ok != (raw == tc.right) {
					t.Fatalf("proof for %q: %v, %v", raw, ok, err)
				}
			}
			p := recordedProof(t, tc.surface, tc.want, tc.right)
			p.set(0, tc.wrong)
			if ok, err := p.verify(tc.want); ok || err == nil {
				t.Fatalf("false pass survived replay: %v, %v", ok, err)
			}
		})
	}
}

func TestProofIsBoundToTheValidAttempt(t *testing.T) {
	for name, edit := range map[string]func(*proof, *evidencefacts.Expectation){
		"different assertion": func(_ *proof, e *evidencefacts.Expectation) { e.Assertion.Contains = "sett" },
		"extra condition":     func(_ *proof, e *evidencefacts.Expectation) { e.Assertion.Status = new(200) },
		"prefilled ID":        func(_ *proof, e *evidencefacts.Expectation) { e.Assertion.EvidenceID = "ev-0001" },
		"wrong kind":          func(_ *proof, e *evidencefacts.Expectation) { e.Kind = "transcript" },
		"wrong surface":       func(p *proof, _ *evidencefacts.Expectation) { p.c.Surface = contract.SurfaceCLI },
		"stale target":        func(p *proof, _ *evidencefacts.Expectation) { p.items[0].Attempt = 1 },
		"another criterion":   func(p *proof, _ *evidencefacts.Expectation) { p.items[1].CriterionID = "ac-2" },
		"too early": func(p *proof, _ *evidencefacts.Expectation) {
			p.items[0].CapturedAt = p.window.StartedAt.Add(-time.Nanosecond)
		},
		"too late": func(p *proof, _ *evidencefacts.Expectation) {
			p.items[1].CapturedAt = p.window.FinishedAt.Add(time.Nanosecond)
		},
		"target after check": func(p *proof, _ *evidencefacts.Expectation) {
			p.items[0].CapturedAt, p.items[1].CapturedAt = p.items[1].CapturedAt, p.items[0].CapturedAt
		},
		"redaction failed": func(p *proof, _ *evidencefacts.Expectation) { p.items[0].Redaction = contract.RedactionFailed },
		"model source":     func(p *proof, _ *evidencefacts.Expectation) { p.items[1].Source = "model" },
		"wrong tool":       func(p *proof, _ *evidencefacts.Expectation) { p.items[0].Tool = "shell" },
		"wrong stage":      func(p *proof, _ *evidencefacts.Expectation) { p.items[1].Stage = contract.StageSweep },
		"not captured":     func(p *proof, _ *evidencefacts.Expectation) { p.items = p.items[1:] },
		"not checked":      func(p *proof, _ *evidencefacts.Expectation) { p.items = p.items[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			want := evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Contains: "settled"}}
			p := recordedProof(t, contract.SurfaceAPI, want, paid)
			edit(&p, &want)
			if ok, err := p.verify(want); ok || err != nil {
				t.Fatalf("expected missing proof, got %v, %v", ok, err)
			}
		})
	}
}

func TestProofRejectsInconsistentRecords(t *testing.T) {
	for name, edit := range map[string]func(*proof){
		"duplicate ID":      func(p *proof) { p.items = append(p.items, p.items[0]) },
		"wrong hash":        func(p *proof) { p.items[1].SHA256 = "bad" },
		"wrong size":        func(p *proof) { p.items[0].Size++ },
		"different IDs":     func(p *proof) { p.set(1, strings.Replace(p.data["ev-0002"], "ev-0001", "ev-0003", 1)) },
		"unknown field":     func(p *proof) { p.set(1, `{"extra":0,`+p.data["ev-0002"][1:]) },
		"duplicate outcome": func(p *proof) { p.set(1, `{"outcome":"fail",`+p.data["ev-0002"][1:]) },
		"duplicate operand": func(p *proof) {
			p.set(1, strings.Replace(p.data["ev-0002"], `"contains":`, `"contains":"bogus","contains":`, 1))
		},
		"duplicate body":       func(p *proof) { p.set(0, strings.Replace(paid, `"body":`, `"body":"pending","body":`, 1)) },
		"unknown target field": func(p *proof) { p.set(0, `{"extra":0,`+paid[1:]) },
		"wrong outcome":        func(p *proof) { p.items[1].Outcome = "fail" },
	} {
		t.Run(name, func(t *testing.T) {
			want := evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Contains: "settled"}}
			p := recordedProof(t, contract.SurfaceAPI, want, paid)
			edit(&p)
			if ok, err := p.verify(want); ok || err == nil {
				t.Fatalf("wanted refusal, got %v, %v", ok, err)
			}
		})
	}
}

func TestProofRequiresObservedOutput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		surface contract.Surface
		want    evidencefacts.Expectation
		raw     string
	}{
		{"command echo", contract.SurfaceCLI, evidencefacts.Expectation{Kind: "transcript", Assertion: evidencefacts.Assertion{Contains: "completed"}}, "$ jobs --filter completed\nqueued\n[exit 0]\n"},
		{"exit alone", contract.SurfaceCLI, evidencefacts.Expectation{Kind: "transcript", Assertion: evidencefacts.Assertion{Contains: "[exit 0]"}}, "$ jobs\nqueued\n[exit 0]\n"},
		{"wrong method", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}, strings.Replace(paid, "GET", "POST", 1)},
		{"wrong path", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}, strings.Replace(paid, "/invoice", "/health", 1)},
		{"wrong query", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}, strings.Replace(paid, "/invoice", "/invoice?id=2", 1)},
		{"wrong origin", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}, strings.Replace(paid, "http://app/", "http://other/", 1)},
		{"not found", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}, strings.Replace(paid, "200", "404", 1)},
		{"truncated response", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}, strings.Replace(paid, `"body":`, `"body_truncated":true,"body":`, 1)},
		{"redacted operand", contract.SurfaceAPI, evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Contains: "[REDACTED]"}}, strings.Replace(paid, "settled", "[REDACTED]", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := recordedProof(t, tc.surface, tc.want, tc.raw)
			if tc.want.Kind == evidencefacts.TranscriptKind {
				if p.items[1].Outcome != "fail" {
					t.Fatal("transcript metadata passed the live check")
				}
				p.items[1].Outcome = "pass"
				p.set(1, strings.Replace(p.data["ev-0002"], `"outcome":"fail"`, `"outcome":"pass"`, 1))
				if ok, err := p.verify(tc.want); ok || err == nil {
					t.Fatalf("expected inconsistent transcript check, got %v, %v", ok, err)
				}
				return
			}
			if p.items[1].Outcome != "pass" {
				t.Fatal("fixture needs a passing check")
			}
			if ok, err := p.verify(tc.want); ok || err != nil {
				t.Fatalf("expected insufficient proof, got %v, %v", ok, err)
			}
		})
	}
}

func TestProofDistinguishesAnAbsentPropertyFromAMissingValueField(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "browser_property", Assertion: evidencefacts.Assertion{Missing: new(true)}}
	p := recordedProof(t, contract.SurfaceUI, want, `{"role":"button","property":"aria-label","value":null}`)
	if ok, err := p.verify(want); !ok || err != nil {
		t.Fatalf("missing attribute: %v, %v", ok, err)
	}
	p.set(0, `{"role":"button","property":"aria-label"}`)
	if ok, err := p.verify(want); ok || err == nil {
		t.Fatalf("omitted value: %v, %v", ok, err)
	}
}

func TestProofOfBodyAbsenceIgnoresRedactedRequestHeaders(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Absent: "rejected"}}
	raw := strings.Replace(paid, `"method":`, `"headers":{"cookie":"[REDACTED]"},"method":`, 1)
	p := recordedProof(t, contract.SurfaceAPI, want, raw)
	if ok, err := p.verify(want); !ok || err != nil {
		t.Fatalf("complete body: %v, %v", ok, err)
	}
}

func TestProofChecksEveryMatchingRecord(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Contains: "settled"}}
	p := recordedProof(t, contract.SurfaceAPI, want, paid)
	later := p.items[1]
	later.ID = "ev-0003"
	later.Path = "another.json"
	p.items = append(p.items, later)
	p.set(2, strings.Replace(p.data["ev-0002"], "settled", "pending", 1))
	if ok, err := p.verify(want); ok || err == nil {
		t.Fatalf("later contradiction: %v, %v", ok, err)
	}
}

func TestSameValueOnADifferentControlIsNotProof(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "browser_property", Assertion: evidencefacts.Assertion{Equals: new("true")}}
	p := recordedProof(t, contract.SurfaceUI, want, `{"role":"option","name":"Red","property":"selected","value":"true"}`)
	if err := json.Unmarshal([]byte(`{"kind":"browser_property","role":"option","name":"Blue","property":"selected","equals":"true"}`), &p.c.Expected); err != nil {
		t.Fatal(err)
	}
	if got, err := p.verify(want); err != nil || got {
		t.Fatalf("wrong option: %t, %v", got, err)
	}
	p.set(0, `{"role":"option","name":"Blue","property":"selected","value":"true"}`)
	if got, err := p.verify(want); err != nil || !got {
		t.Fatalf("right option: %t, %v", got, err)
	}
}

func TestTranscriptRequiresExpectedExitAndOutput(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "transcript", Assertion: evidencefacts.Assertion{Contains: "timed out"}}
	p := recordedProof(t, contract.SurfaceCLI, want, "$ wait\ntimed out\n[exit 124]\n")
	if ok, err := p.verify(want); ok || err != nil {
		t.Fatalf("unexpected exit verified: %v, %v", ok, err)
	}
	if err := json.Unmarshal([]byte(`{"kind":"transcript","contains":"timed out","exit_code":124}`), &p.c.Expected); err != nil {
		t.Fatal(err)
	}
	if ok, err := p.verify(want); !ok || err != nil {
		t.Fatalf("expected timeout: %v, %v", ok, err)
	}
}

func TestTranscriptAbsenceRequiresUnredactedOutputOnly(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "transcript", Assertion: evidencefacts.Assertion{Absent: "obsolete"}}
	for _, tc := range []struct {
		name, raw string
		proven    bool
	}{
		{"argument", "$ export --key [REDACTED]\nclean\n[exit 0]\n", true},
		{"output", "$ export\n[REDACTED]\n[exit 0]\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := recordedProof(t, contract.SurfaceCLI, want, tc.raw)
			if ok, err := p.verify(want); err != nil || ok != tc.proven {
				t.Fatalf("absence proven = %t, %v, want %t", ok, err, tc.proven)
			}
		})
	}
}

func TestRedactionCannotSupplyAnObservedSubstring(t *testing.T) {
	for _, tc := range []struct {
		name    string
		surface contract.Surface
		kind    evidencefacts.ObservationKind
		raw     string
		proven  bool
	}{
		{"marker", contract.SurfaceCLI, "transcript", "$ export\n[REDACTED]\n[exit 0]\n", false},
		{"page", contract.SurfaceUI, "aria_snapshot", `- text: "[REDACTED]"`, false},
		{"separate match", contract.SurfaceCLI, "transcript", "$ export\n[REDACTED] RED\n[exit 0]\n", true},
		{"response", contract.SurfaceAPI, "exchange", strings.Replace(paid, "settled", "[REDACTED]", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := evidencefacts.Expectation{Kind: tc.kind, Assertion: evidencefacts.Assertion{Contains: "RED"}}
			p := recordedProof(t, tc.surface, want, tc.raw)
			if p.items[1].Outcome != "pass" {
				t.Fatal("a marker match must be inconclusive, not a failed check")
			}
			if ok, err := p.verify(want); err != nil || ok != tc.proven {
				t.Fatalf("proven = %t, %v, want %t", ok, err, tc.proven)
			}
		})
	}
}

func TestRedactedHeaderCannotSupplyAnObservedSubstring(t *testing.T) {
	want := evidencefacts.Expectation{Kind: "exchange", Assertion: evidencefacts.Assertion{Header: &evidencefacts.Header{Name: "x-value", Contains: "RED"}}}
	raw := strings.Replace(paid, `"status":`, `"headers":{"x-value":"[REDACTED]"},"status":`, 1)
	p := recordedProof(t, contract.SurfaceAPI, want, raw)
	if ok, err := p.verify(want); err != nil || ok || p.items[1].Outcome != "pass" {
		t.Fatalf("expected insufficient header proof, got %t, %v", ok, err)
	}
}
