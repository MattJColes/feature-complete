package contract

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func correctionRequest(t *testing.T) Request {
	t.Helper()
	var r Request
	var result Result
	var index EvidenceIndex
	for name, dst := range map[string]any{"contract/run-request.json": &r, "report/report.json": &result, "report/evidence/evidence.json": &index} {
		if err := json.Unmarshal(readExample(t, name), dst); err != nil {
			t.Fatal(err)
		}
	}
	edited := true
	r.Criteria = []Criterion{result.Criteria[0].Criterion, result.Criteria[1].Criterion}
	r.Criteria[1].EditedByAuthor = &edited
	r.Rerun = []int{2}
	r.Correction = &Correction{Key: strings.Repeat("a", 64), ParentDigest: strings.Repeat("b", 64), InputDigest: strings.Repeat("c", 64), CommentDigest: strings.Repeat("d", 64),
		CommentID: 1, WriterID: 2, RepositoryID: 3, ArtifactID: 4, ExpiresAt: result.FinishedAt.Add(time.Hour), Retained: result.Criteria[:1]}
	for _, it := range index.Items {
		if slices.Contains(result.Criteria[0].EvidenceIDs, it.ID) {
			r.Correction.Items = append(r.Correction.Items, it)
		}
	}
	return r
}

func TestCorrectionWire(t *testing.T) {
	v := newValidator(t)
	raw, err := json.Marshal(correctionRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(KindRequest, raw); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(map[string]any){
		"old major":        func(d map[string]any) { d["contract_version"] = "5.0" },
		"newer receipt":    func(d map[string]any) { d["contract_version"] = "6.1" },
		"rerun only":       func(d map[string]any) { delete(d, "correction") },
		"receipt only":     func(d map[string]any) { delete(d, "rerun") },
		"empty":            func(d map[string]any) { d["rerun"] = []int{} },
		"missing criteria": func(d map[string]any) { delete(d, "criteria") },
		"fork":             func(d map[string]any) { d["forge"].(map[string]any)["from_fork"] = true },
		"comment":          func(d map[string]any) { d["correction"].(map[string]any)["body"] = "untrusted" },
		"bad digest":       func(d map[string]any) { d["correction"].(map[string]any)["key"] = "bad" },
		"negative ID":      func(d map[string]any) { d["correction"].(map[string]any)["writer_id"] = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			if err := v.Validate(KindRequest, withField(t, raw, edit)); err == nil {
				t.Fatal("invalid receipt passed")
			}
		})
	}
}

func TestValidateCorrection(t *testing.T) {
	r := correctionRequest(t)
	now := r.Correction.ExpiresAt.Add(-time.Minute)
	if err := r.ValidateCorrection(now); err != nil {
		t.Fatal(err)
	}
	if err := r.ValidateCorrection(r.Correction.ExpiresAt); err == nil {
		t.Fatal("expired receipt accepted")
	}
	r.Rerun = nil
	r.Correction = nil
	if err := r.ValidateCorrection(now); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Request){
		"old contract":        func(r *Request) { r.ContractVersion = "5.0" },
		"missing receipt":     func(r *Request) { r.Correction = nil },
		"missing numbers":     func(r *Request) { r.Rerun = nil },
		"stale key":           func(r *Request) { r.Head.SHA = strings.Repeat("e", 40) },
		"missing fork status": func(r *Request) { r.Forge.FromFork = nil },
		"bad digest":          func(r *Request) { r.Correction.InputDigest = strings.Repeat("Z", 64) },
		"wrong number":        func(r *Request) { r.Rerun = []int{1} },
		"duplicate number":    func(r *Request) { r.Rerun = []int{2, 2} },
		"old check":           func(r *Request) { r.Criteria[1].Expected = &Expectation{Kind: "transcript", Contains: "pass"} },
		"unmarked edit":       func(r *Request) { r.Criteria[1].EditedByAuthor = nil },
		"changed retained":    func(r *Request) { r.Criteria[0].Then += "!" },
		"missing retained":    func(r *Request) { r.Correction.Retained = nil },
		"missing window":      func(r *Request) { r.Correction.Retained[0].AttemptWindows = nil },
		"missing proof":       func(r *Request) { r.Correction.Items = r.Correction.Items[1:] },
		"duplicate item":      func(r *Request) { r.Correction.Items[1] = r.Correction.Items[0] },
		"duplicate path":      func(r *Request) { r.Correction.Items[1].Path = r.Correction.Items[0].Path },
		"foreign proof":       func(r *Request) { r.Correction.Items[0].CriterionID = "ac-2" },
		"different attempt":   func(r *Request) { r.Correction.Items[0].Attempt++ },
		"late proof":          func(r *Request) { r.Correction.Items[0].CapturedAt = now },
		"failed redaction":    func(r *Request) { r.Correction.Items[0].Redaction = RedactionFailed },
		"uncited item":        func(r *Request) { r.Correction.Retained[0].EvidenceIDs = r.Correction.Retained[0].EvidenceIDs[1:] },
	} {
		t.Run(name, func(t *testing.T) {
			req := correctionRequest(t)
			edit(&req)
			if err := req.ValidateCorrection(now); err == nil {
				t.Fatal("invalid correction accepted")
			}
		})
	}
}
