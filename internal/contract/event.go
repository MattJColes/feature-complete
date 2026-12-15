package contract

import (
	"encoding/json"
	"fmt"
	"time"
)

// EventType names an NDJSON event.
type EventType string

// The event types.
const (
	EventRunStarted       EventType = "run_started"
	EventRunResumed       EventType = "run_resumed"
	EventStageStarted     EventType = "stage_started"
	EventStageFinished    EventType = "stage_finished"
	EventCriteriaProposed EventType = "criteria_proposed"
	EventAttemptStarted   EventType = "attempt_started"
	EventAttemptFinished  EventType = "attempt_finished"
	EventEvidenceRecorded EventType = "evidence_recorded"
	EventFindingRecorded  EventType = "finding_recorded"
	EventBudget           EventType = "budget"
	EventWarning          EventType = "warning"
	EventRunFinished      EventType = "run_finished"
)

// Event is one line of fc-runner's stdout (schemas/run-event.schema.json).
// Events report progress only; fcx never derives the verdict from them.
type Event struct {
	ContractVersion string    `json:"contract_version"`
	RunKey          string    `json:"run_key"`
	Seq             int64     `json:"seq"`
	TS              time.Time `json:"ts"`
	Type            EventType `json:"type"`
	// Data holds a pointer to the struct for Type, such as *RunStarted.
	Data EventData `json:"data"`
}

// EventData is the payload of one event type.
type EventData interface {
	EventType() EventType
}

// UnmarshalJSON decodes the envelope, then decodes data into the type that
// the type field names. An unknown type is an error.
func (e *Event) UnmarshalJSON(b []byte) error {
	var raw struct {
		ContractVersion string          `json:"contract_version"`
		RunKey          string          `json:"run_key"`
		Seq             int64           `json:"seq"`
		TS              time.Time       `json:"ts"`
		Type            EventType       `json:"type"`
		Data            json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	data, err := newEventData(raw.Type)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw.Data, data); err != nil {
		return fmt.Errorf("decode %s data: %w", raw.Type, err)
	}
	*e = Event{
		ContractVersion: raw.ContractVersion,
		RunKey:          raw.RunKey,
		Seq:             raw.Seq,
		TS:              raw.TS,
		Type:            raw.Type,
		Data:            data,
	}
	return nil
}

func newEventData(t EventType) (EventData, error) {
	switch t {
	case EventRunStarted:
		return new(RunStarted), nil
	case EventRunResumed:
		return new(RunResumed), nil
	case EventStageStarted:
		return new(StageStarted), nil
	case EventStageFinished:
		return new(StageFinished), nil
	case EventCriteriaProposed:
		return new(CriteriaProposed), nil
	case EventAttemptStarted:
		return new(AttemptStarted), nil
	case EventAttemptFinished:
		return new(AttemptFinished), nil
	case EventEvidenceRecorded:
		return new(EvidenceRecorded), nil
	case EventFindingRecorded:
		return new(FindingRecorded), nil
	case EventBudget:
		return new(BudgetUsed), nil
	case EventWarning:
		return new(WarningRaised), nil
	case EventRunFinished:
		return new(RunFinished), nil
	default:
		return nil, fmt.Errorf("unknown event type %q", t)
	}
}

// RunStarted is the first event of a run.
type RunStarted struct {
	RunnerVersion string `json:"runner_version"`
	Model         string `json:"model,omitempty"`
}

// RunResumed says the run recovered after a crash.
type RunResumed struct {
	RecoveryAttempt int     `json:"recovery_attempt"`
	CompletedStages []Stage `json:"completed_stages,omitzero"`
}

// StageStarted marks the start of a stage.
type StageStarted struct {
	Stage Stage `json:"stage"`
}

// StageFinished marks the end of a stage.
type StageFinished struct {
	Stage Stage `json:"stage"`
	// Outcome is ok, failed or skipped.
	Outcome    string `json:"outcome"`
	Reason     string `json:"reason,omitempty"`
	DurationMS *int64 `json:"duration_ms,omitempty"`
}

// CriteriaProposed carries the criteria before any is exercised.
type CriteriaProposed struct {
	Criteria []Criterion `json:"criteria"`
}

// AttemptStarted marks the start of one criterion attempt.
type AttemptStarted struct {
	CriterionID  string `json:"criterion_id"`
	Attempt      int    `json:"attempt"`
	SandboxEpoch int    `json:"sandbox_epoch"`
}

// AttemptFinished carries the model's proposed status for one attempt.
type AttemptFinished struct {
	CriterionID    string          `json:"criterion_id"`
	Attempt        int             `json:"attempt"`
	ProposedStatus CriterionStatus `json:"proposed_status"`
	// InterruptedTools lists calls that are not replay-safe, were cut off by
	// a crash and were not repeated.
	InterruptedTools []string `json:"interrupted_tools,omitzero"`
	// FeatureEntries are the titles of the Feature Map entries the agent
	// was given. Added in 1.2.
	FeatureEntries []string `json:"feature_entries,omitzero"`
}

// EvidenceRecorded carries one new evidence item.
type EvidenceRecorded EvidenceItem

// FindingRecorded carries one new finding.
type FindingRecorded Finding

// BudgetUsed reports spend against the budget.
type BudgetUsed struct {
	MinutesUsed float64 `json:"minutes_used"`
	USDUsed     float64 `json:"usd_used"`
	Exhausted   *bool   `json:"exhausted,omitempty"`
}

// WarningRaised carries a warning as soon as it happens.
type WarningRaised Warning

// RunFinished is the last event. The verdict comes from the result file,
// never from this event.
type RunFinished struct {
	Verdict    Verdict `json:"verdict"`
	ResultPath string  `json:"result_path"`
}

// EventType reports the event type for this payload.
func (*RunStarted) EventType() EventType { return EventRunStarted }

// EventType reports the event type for this payload.
func (*RunResumed) EventType() EventType { return EventRunResumed }

// EventType reports the event type for this payload.
func (*StageStarted) EventType() EventType { return EventStageStarted }

// EventType reports the event type for this payload.
func (*StageFinished) EventType() EventType { return EventStageFinished }

// EventType reports the event type for this payload.
func (*CriteriaProposed) EventType() EventType { return EventCriteriaProposed }

// EventType reports the event type for this payload.
func (*AttemptStarted) EventType() EventType { return EventAttemptStarted }

// EventType reports the event type for this payload.
func (*AttemptFinished) EventType() EventType { return EventAttemptFinished }

// EventType reports the event type for this payload.
func (*EvidenceRecorded) EventType() EventType { return EventEvidenceRecorded }

// EventType reports the event type for this payload.
func (*FindingRecorded) EventType() EventType { return EventFindingRecorded }

// EventType reports the event type for this payload.
func (*BudgetUsed) EventType() EventType { return EventBudget }

// EventType reports the event type for this payload.
func (*WarningRaised) EventType() EventType { return EventWarning }

// EventType reports the event type for this payload.
func (*RunFinished) EventType() EventType { return EventRunFinished }
