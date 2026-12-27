package contract

import "time"

// Request is run-request.json, written by fcx and read by fc-runner
// (schemas/run-request.schema.json). It never holds a forge token or store
// credential; model credentials travel as environment.
type Request struct {
	ContractVersion string    `json:"contract_version"`
	RulesVersion    int       `json:"rules_version"`
	RunKey          string    `json:"run_key"`
	CreatedAt       time.Time `json:"created_at"`
	// Mode is local (a worktree) or ci (a pull request in CI).
	Mode      string    `json:"mode"`
	Forge     *ForgeRef `json:"forge,omitempty"`
	Base      Revision  `json:"base"`
	Head      Revision  `json:"head"`
	Change    Change    `json:"change"`
	Workspace Workspace `json:"workspace"`
	// Manifest is the manifest from the base branch, or from the head for a
	// local run with --use-head-manifest.
	Manifest Manifest `json:"manifest"`
	// ManifestSource is base in CI, and head only with --use-head-manifest.
	ManifestSource string      `json:"manifest_source"`
	ConfigChanged  *bool       `json:"config_changed,omitempty"`
	FeatureMapPath string      `json:"feature_map_path,omitempty"`
	Criteria       []Criterion `json:"criteria,omitzero"`
	Rerun          []int       `json:"rerun,omitzero"`
	Correction     *Correction `json:"correction,omitempty"`
	Leads          []Finding   `json:"leads,omitzero"`
	// Risk is lgtmaybe's risk level for the head, read by fcx. Added in
	// 4.3; absent means unknown.
	Risk    *Risk          `json:"risk,omitempty"`
	Model   *ModelChoice   `json:"model,omitempty"`
	Budget  *Budget        `json:"budget,omitempty"`
	Sandbox *SandboxConfig `json:"sandbox,omitempty"`
}

// ForgeRef locates the pull request. It is absent in local mode.
type ForgeRef struct {
	Kind     string `json:"kind"`
	Host     string `json:"host"`
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	URL      string `json:"url,omitempty"`
	FromFork *bool  `json:"from_fork,omitempty"`
}

// Revision is a commit and the ref it was reached from.
type Revision struct {
	Ref string `json:"ref,omitempty"`
	SHA string `json:"sha"`
}

// Change is the pull request as text. All of it is untrusted.
type Change struct {
	Title    string        `json:"title"`
	Body     string        `json:"body"`
	Commits  []Commit      `json:"commits,omitzero"`
	Files    []ChangedFile `json:"files"`
	DiffPath string        `json:"diff_path"`
}

// Commit is one commit in the change.
type Commit struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
}

// ChangedFile is one file the change touches.
type ChangedFile struct {
	Path         string `json:"path"`
	PreviousPath string `json:"previous_path,omitempty"`
	// Status is added, modified, removed or renamed.
	Status    string `json:"status"`
	Additions *int   `json:"additions,omitempty"`
	Deletions *int   `json:"deletions,omitempty"`
}

// StateDatabase is the recovery database under Workspace.StateDir.
const StateDatabase = "fc-runner.db"

// Workspace holds the run's directories.
type Workspace struct {
	Dir         string `json:"dir"`
	HeadDir     string `json:"head_dir"`
	BaseDir     string `json:"base_dir,omitempty"`
	EvidenceDir string `json:"evidence_dir"`
	StateDir    string `json:"state_dir"`
}

// ModelChoice is the effective model after flags.
type ModelChoice struct {
	Provider    string `json:"provider"`
	Model       string `json:"model"`
	TriageModel string `json:"triage_model,omitempty"`
	APIBase     string `json:"api_base,omitempty"`
}

// Triage is the model for cheap work, intake classification and sweep
// summaries: triage_model when set, else model. A nil choice has none.
func (m *ModelChoice) Triage() string {
	if m == nil {
		return ""
	}
	if m.TriageModel != "" {
		return m.TriageModel
	}
	return m.Model
}

// Budget caps a run. Every value is a default to tune.
type Budget struct {
	MaxMinutes int     `json:"max_minutes"`
	MaxUSD     float64 `json:"max_usd"`
	MaxTurns   int     `json:"max_turns"`
}

// SandboxConfig picks the OCI runtime: runc, or runsc (gVisor) for an
// opted-in fork.
type SandboxConfig struct {
	Runtime string `json:"runtime,omitempty"`
}

// RiskLevel is lgtmaybe's rating of how risky a change is.
type RiskLevel string

// The risk levels. Unknown is a missing, stale or unreadable marker.
const (
	RiskUnknown  RiskLevel = "unknown"
	RiskLow      RiskLevel = "low"
	RiskMedium   RiskLevel = "medium"
	RiskHigh     RiskLevel = "high"
	RiskCritical RiskLevel = "critical"
)

// Where fcx found the risk level.
const (
	RiskSourceReview  = "lgtmaybe_review"
	RiskSourceComment = "lgtmaybe_comment"
	RiskSourceNone    = "none"
)

// Risk is lgtmaybe's risk level for the head and where fcx read it.
type Risk struct {
	Level  RiskLevel `json:"level"`
	Source string    `json:"source"`
}
