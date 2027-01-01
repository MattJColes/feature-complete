package contract

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Manifest is .feature-complete.yml (schemas/manifest.schema.json), as the
// repo wrote it. Optional sections are nil and optional values zero when the
// file leaves them out, so it encodes back the way it was written; the
// accessors return the documented defaults.
type Manifest struct {
	Parallelism  int             `json:"parallelism,omitempty"`
	Dependencies *Dependencies   `json:"dependencies,omitempty"`
	Version      int             `json:"version"`
	App          App             `json:"app"`
	Setup        []string        `json:"setup,omitzero"`
	Auth         *Auth           `json:"auth,omitempty"`
	Surfaces     *Surfaces       `json:"surfaces,omitempty"`
	Tests        *TestsConfig    `json:"tests,omitempty"`
	Security     *SecurityConfig `json:"security,omitempty"`
	Budget       *BudgetConfig   `json:"budget,omitempty"`
	Model        *ModelConfig    `json:"model,omitempty"`
	Triggers     *Triggers       `json:"triggers,omitempty"`
	Egress       *Egress         `json:"egress,omitempty"`
	Gate         *GateConfig     `json:"gate,omitempty"`
	Evidence     *EvidenceConfig `json:"evidence,omitempty"`
	FeatureMap   string          `json:"feature_map,omitempty"`
	Viewports    []Viewport      `json:"viewports,omitzero"`
}

// App is how to build, start and reach the app.
type App struct {
	Build        string   `json:"build,omitempty"`
	Start        string   `json:"start"`
	Stop         string   `json:"stop,omitempty"`
	Health       string   `json:"health,omitempty"`
	BaseURL      string   `json:"base_url,omitempty"`
	ExtraOrigins []string `json:"extra_origins,omitzero"`
	BootTimeout  Duration `json:"boot_timeout,omitempty"`
}

// Auth is how test users log in. Passwords come from the environment
// variables the users name, never from the manifest.
type Auth struct {
	Provider  *Provider  `json:"provider,omitempty"`
	Command   string     `json:"command,omitempty"`
	TokenIn   *TokenIn   `json:"token_in,omitempty"`
	Login     string     `json:"login"`
	LoginPath string     `json:"login_path,omitempty"`
	Users     []TestUser `json:"users"`
}

// TestUser is one seeded user.
type TestUser struct {
	Role        string         `json:"role"`
	Email       string         `json:"email"`
	PasswordEnv string         `json:"password_env,omitempty"`
	Claims      map[string]any `json:"claims,omitempty"`
}

// Surfaces says how criteria may exercise the app.
type Surfaces struct {
	UI  *bool       `json:"ui,omitempty"`
	API *APISurface `json:"api,omitempty"`
	CLI *CLISurface `json:"cli,omitempty"`
}

// APISurface is true, false or an object naming an OpenAPI document.
type APISurface struct {
	Enabled bool
	OpenAPI string
	object  bool
}

// MarshalJSON writes the form the manifest used.
func (s APISurface) MarshalJSON() ([]byte, error) {
	if !s.object {
		return json.Marshal(s.Enabled)
	}
	return json.Marshal(struct {
		OpenAPI string `json:"openapi,omitempty"`
	}{s.OpenAPI})
}

// UnmarshalJSON reads true, false or {"openapi": path}.
func (s *APISurface) UnmarshalJSON(data []byte) error {
	var on bool
	if err := json.Unmarshal(data, &on); err == nil {
		*s = APISurface{Enabled: on}
		return nil
	}
	var obj struct {
		OpenAPI string `json:"openapi"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("surfaces.api: %w", err)
	}
	*s = APISurface{Enabled: true, OpenAPI: obj.OpenAPI, object: true}
	return nil
}

// CLISurface is true, false or an object naming the container the app's
// command line runs in.
type CLISurface struct {
	Enabled   bool
	Container string
	object    bool
}

// MarshalJSON writes the form the manifest used.
func (s CLISurface) MarshalJSON() ([]byte, error) {
	if !s.object {
		return json.Marshal(s.Enabled)
	}
	return json.Marshal(struct {
		Container string `json:"container"`
	}{s.Container})
}

// UnmarshalJSON reads true, false or {"container": name}.
func (s *CLISurface) UnmarshalJSON(data []byte) error {
	var on bool
	if err := json.Unmarshal(data, &on); err == nil {
		*s = CLISurface{Enabled: on}
		return nil
	}
	var obj struct {
		Container string `json:"container"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("surfaces.cli: %w", err)
	}
	*s = CLISurface{Enabled: true, Container: obj.Container, object: true}
	return nil
}

// TestsConfig is how to run the repo's tests.
type TestsConfig struct {
	Command     string          `json:"command"`
	RevertCheck *bool           `json:"revert_check,omitempty"`
	Timeout     Duration        `json:"timeout,omitempty"`
	Mutation    *MutationConfig `json:"mutation,omitempty"`
}

// The mutation check's modes. Risk, the default, runs it only when
// lgtmaybe rated the head high or critical.
const (
	MutationModeOff    = "off"
	MutationModeRisk   = "risk"
	MutationModeAlways = "always"
)

// MutationConfig is tests.mutation: when the mutation check runs and how
// much it may spend. Its limits are defaults to tune, not measured.
type MutationConfig struct {
	Mode           string   `json:"mode,omitempty"`
	MaxMutants     *int     `json:"max_mutants,omitempty"`
	Timeout        Duration `json:"timeout,omitempty"`
	LgtmaybeAuthor string   `json:"lgtmaybe_author,omitempty"`
}

// ModeOrDefault returns the mode, or risk when it is unset. A nil config
// is the default.
func (c *MutationConfig) ModeOrDefault() string {
	if c == nil || c.Mode == "" {
		return MutationModeRisk
	}
	return c.Mode
}

// MaxMutantsOrDefault returns max_mutants or its default.
func (c *MutationConfig) MaxMutantsOrDefault() int {
	if c == nil || c.MaxMutants == nil || *c.MaxMutants < 1 {
		return DefaultMaxMutants
	}
	return *c.MaxMutants
}

// TimeoutOrDefault returns the timeout or its default.
func (c *MutationConfig) TimeoutOrDefault() time.Duration {
	if c != nil {
		if v := c.Timeout.Value(); v > 0 {
			return v
		}
	}
	return DefaultMutationTimeout
}

// LgtmaybeAuthorOrDefault returns the login whose summary carries the risk
// level, or lgtmaybe[bot].
func (c *MutationConfig) LgtmaybeAuthorOrDefault() string {
	if c == nil || c.LgtmaybeAuthor == "" {
		return DefaultLgtmaybeAuthor
	}
	return c.LgtmaybeAuthor
}

// SecurityConfig is the security probe's level and the paths it skips.
type SecurityConfig struct {
	Level        string   `json:"level,omitempty"`
	ExcludePaths []string `json:"exclude_paths,omitzero"`
}

// BudgetConfig caps a run. The defaults are starting points to tune, not
// measured values.
type BudgetConfig struct {
	MaxMinutes *int     `json:"max_minutes,omitempty"`
	MaxUSD     *float64 `json:"max_usd,omitempty"`
	MaxTurns   *int     `json:"max_turns,omitempty"`
}

// ModelConfig is which model drives the run. Credentials never go here.
type ModelConfig struct {
	Provider    string `json:"provider"`
	Model       string `json:"model"`
	TriageModel string `json:"triage_model,omitempty"`
	APIBase     string `json:"api_base,omitempty"`
}

// Triggers are the labels and paths that start a run in CI.
type Triggers struct {
	Labels []string `json:"labels,omitzero"`
	Paths  []string `json:"paths,omitzero"`
}

// Egress lists the hosts the build phase may reach.
type Egress struct {
	Build []string `json:"build,omitzero"`
}

// GateConfig is how the verdict and findings map to a pass or a fail.
type GateConfig struct {
	FailOn  Severity `json:"fail_on,omitempty"`
	Partial string   `json:"partial,omitempty"`
}

// EvidenceConfig is where evidence is stored.
type EvidenceConfig struct {
	Store *StoreConfig `json:"store,omitempty"`
}

// StoreConfig names an evidence store. Its credentials come from the host's
// environment, never from here.
type StoreConfig struct {
	Kind           string `json:"kind"`
	Bucket         string `json:"bucket,omitempty"`
	Prefix         string `json:"prefix,omitempty"`
	Region         string `json:"region,omitempty"`
	Endpoint       string `json:"endpoint,omitempty"`
	PublicBaseURL  string `json:"public_base_url,omitempty"`
	TTLDays        *int   `json:"ttl_days,omitempty"`
	PrivateRepoAck string `json:"private_repo_ack,omitempty"`
}

// Duration is a manifest duration: whole seconds or minutes, such as 90s or
// 5m.
type Duration string

// Value returns the duration, or zero for an empty, malformed or overflowing
// one (the schema refuses the malformed ones before this is read).
func (d Duration) Value() time.Duration {
	s := string(d)
	if len(s) < 2 {
		return 0
	}
	n, err := strconv.ParseInt(s[:len(s)-1], 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	var unit time.Duration
	switch {
	case strings.HasSuffix(s, "s"):
		unit = time.Second
	case strings.HasSuffix(s, "m"):
		unit = time.Minute
	default:
		return 0
	}
	if n > math.MaxInt64/int64(unit) {
		return 0
	}
	return time.Duration(n) * unit
}

// The manifest defaults, from the schema. Budgets and timeouts are starting
// points to tune.
const (
	DefaultBootTimeout  = 180 * time.Second
	DefaultTestsTimeout = 600 * time.Second
	DefaultMaxMinutes   = 25
	DefaultMaxUSD       = 5.0
	DefaultMaxTurns     = 40
	DefaultFeatureMap   = ".feature-complete/feature-map.md"
	// DefaultMaxMutants and DefaultMutationTimeout cap the mutation check.
	// Neither is measured.
	DefaultMaxMutants      = 40
	DefaultMutationTimeout = 300 * time.Second
	DefaultLgtmaybeAuthor  = "lgtmaybe[bot]"
)

// BootTimeout returns app.boot_timeout or its default.
func (m *Manifest) BootTimeout() time.Duration {
	if v := m.App.BootTimeout.Value(); v > 0 {
		return v
	}
	return DefaultBootTimeout
}

// FailOn returns gate.fail_on or its default, high.
func (m *Manifest) FailOn() Severity {
	if m.Gate != nil && m.Gate.FailOn != "" {
		return m.Gate.FailOn
	}
	return SeverityHigh
}

// Partial returns gate.partial or its default, fail.
func (m *Manifest) Partial() string {
	if m.Gate != nil && m.Gate.Partial != "" {
		return m.Gate.Partial
	}
	return "fail"
}

// FeatureMapPath returns feature_map or its default.
func (m *Manifest) FeatureMapPath() string {
	if m.FeatureMap != "" {
		return m.FeatureMap
	}
	return DefaultFeatureMap
}

// ViewportList returns viewports or its default, desktop and mobile, as
// the schema says.
func (m *Manifest) ViewportList() []Viewport {
	if len(m.Viewports) > 0 {
		return m.Viewports
	}
	return []Viewport{{Name: "desktop", Width: 1280, Height: 800}, {Name: "mobile", Width: 390, Height: 844}}
}

// SurfaceOn reports whether criteria may target s. ui and api default to on
// and cli to off, as the schema says.
func (m *Manifest) SurfaceOn(s Surface) bool {
	var sf Surfaces
	if m.Surfaces != nil {
		sf = *m.Surfaces
	}
	if sf.CLI != nil && sf.CLI.Enabled && (m.App.BaseURL == "" || m.App.Health == "") {
		return s == SurfaceCLI
	}
	switch s {
	case SurfaceUI:
		return sf.UI == nil || *sf.UI
	case SurfaceAPI:
		return sf.API == nil || sf.API.Enabled
	case SurfaceCLI:
		return sf.CLI != nil && sf.CLI.Enabled
	default:
		return false
	}
}

// CLIOnly reports whether every enabled criterion runs through the shell.
func (m *Manifest) CLIOnly() bool {
	return m.SurfaceOn(SurfaceCLI) && !m.SurfaceOn(SurfaceUI) && !m.SurfaceOn(SurfaceAPI)
}

// Dependencies controls how the gateway handles a missing fake.
type Dependencies struct {
	Synthesise *bool `json:"synthesise,omitempty"`
}

// Synthesise is on unless the manifest explicitly switches it off.
func (m *Manifest) Synthesise() bool {
	return m.Dependencies == nil || m.Dependencies.Synthesise == nil || *m.Dependencies.Synthesise
}

// Provider is an identity provider simulated inside the gateway.
type Provider struct {
	Issuer   string   `json:"issuer"`
	ClientID string   `json:"client_id"`
	Hosts    []string `json:"hosts,omitempty"`
}

// TokenIn selects exactly one place for an application's session.
type TokenIn struct {
	Cookie       string `json:"cookie,omitempty"`
	Header       string `json:"header,omitempty"`
	LocalStorage string `json:"local_storage,omitempty"`
}

// CriterionLimit defaults to one app for manifests that omit parallelism.
func (m *Manifest) CriterionLimit() int { return max(1, m.Parallelism) }
