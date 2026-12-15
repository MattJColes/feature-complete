package contract

import "time"

// EvidenceKind is what an evidence item records.
type EvidenceKind string

// The evidence kinds.
const (
	EvidenceVideo      EvidenceKind = "video"
	EvidencePreview    EvidenceKind = "preview"
	EvidencePhoto      EvidenceKind = "photo"
	EvidenceTrace      EvidenceKind = "trace"
	EvidenceNetwork    EvidenceKind = "network"
	EvidenceLog        EvidenceKind = "log"
	EvidenceTestResult EvidenceKind = "test_result"
	EvidenceMetric     EvidenceKind = "metric"
	EvidenceCheck      EvidenceKind = "check"
)

// Stage is a stage of the run pipeline.
type Stage string

// The stages, in run order. Evidence is never recorded in StageVerdict.
const (
	StageIntent    Stage = "intent"
	StageBoot      Stage = "boot"
	StageExercise  Stage = "exercise"
	StageSweep     Stage = "sweep"
	StageTestAudit Stage = "test_audit"
	StageProbe     Stage = "probe"
	StageVerdict   Stage = "verdict"
)

// Redaction is the redaction state of an evidence file. An item whose
// redaction failed cannot verify a criterion.
type Redaction string

// The redaction states.
const (
	RedactionApplied   Redaction = "applied"
	RedactionNotNeeded Redaction = "not_needed"
	RedactionFailed    Redaction = "failed"
)

// EvidenceIndex is evidence/evidence.json (schemas/evidence.schema.json).
type EvidenceIndex struct {
	SchemaVersion string            `json:"schema_version"`
	RunKey        string            `json:"run_key"`
	CreatedAt     time.Time         `json:"created_at"`
	Items         []EvidenceItem    `json:"items"`
	Dropped       []DroppedEvidence `json:"dropped,omitzero"`
}

// DroppedEvidence is a file left out because it passed a size cap.
type DroppedEvidence struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Cap  int64  `json:"cap"`
}

// Viewport is the browser size a photo or video was taken at.
type Viewport struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// EvidenceItem is one file under evidence/. Path is relative to evidence/
// and the schema refuses any path that could leave it.
type EvidenceItem struct {
	ID          string       `json:"id"`
	Kind        EvidenceKind `json:"kind"`
	Subkind     string       `json:"subkind,omitempty"`
	Path        string       `json:"path"`
	MediaType   string       `json:"media_type"`
	SHA256      string       `json:"sha256"`
	Size        int64        `json:"size"`
	CriterionID string       `json:"criterion_id,omitempty"`
	Attempt     int          `json:"attempt,omitempty"`
	Stage       Stage        `json:"stage"`
	CapturedAt  time.Time    `json:"captured_at"`
	// Source is tool (captured by code) or model (written by the model).
	Source    string    `json:"source"`
	Tool      string    `json:"tool,omitempty"`
	Redaction Redaction `json:"redaction"`
	Alt       string    `json:"alt"`
	Viewport  *Viewport `json:"viewport,omitempty"`
	// Variant is base, head or diff for a visual comparison.
	Variant           string `json:"variant,omitempty"`
	Actions           *int   `json:"actions,omitempty"`
	AfterLastAction   *bool  `json:"after_last_action,omitempty"`
	RequestsCompleted *int   `json:"requests_completed,omitempty"`
	// Outcome is pass or fail, and only a check has one.
	Outcome    string `json:"outcome,omitempty"`
	PreviewOf  string `json:"preview_of,omitempty"`
	DurationMS *int64 `json:"duration_ms,omitempty"`
}
