package github

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/verdict"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

// CorrectionInputs are resolved independently by trusted code for each
// comparison. The request describes the original, unedited verification.
type CorrectionInputs struct {
	Request                    contract.Request
	Diff                       string
	FeatureMap                 []byte
	HostVersion, RunnerVersion string
}

// CorrectionInputDigest binds both the base branch tip and the merge base
// in the request. Unlike CI recovery, comparison spans workflow events and
// run IDs. The digest cannot authenticate its source or authorise dispatch.
func (g *Gateway) CorrectionInputDigest(in CorrectionInputs, baseTip string) (string, error) {
	r := in.Request
	f := r.Forge
	if r.Mode != "ci" || f == nil || f.Kind != "github" || f.Host != "github.com" || f.Repo != g.loc.Repo || f.Number != g.loc.Number ||
		f.FromFork == nil || *f.FromFork {
		return "", fmt.Errorf("corrections require same-repository GitHub CI inputs")
	}
	key, err := forge.PRRunKey(*f, r.Head.SHA)
	if err != nil || key != r.RunKey || !fullSHA.MatchString(baseTip) || !fullSHA.MatchString(r.Base.SHA) {
		return "", fmt.Errorf("invalid correction run key or revisions")
	}
	if r.ContractVersion != contract.Version || r.RulesVersion != verdict.RulesVersion || strings.TrimSpace(in.HostVersion) == "" || strings.TrimSpace(in.RunnerVersion) == "" {
		return "", fmt.Errorf("missing or incompatible correction input versions")
	}
	if r.ManifestSource != "base" || r.Rerun != nil || (r.FeatureMapPath == "") != (in.FeatureMap == nil) {
		return "", fmt.Errorf("expected original base configuration and feature map")
	}
	// Use fixed schema-valid values for the two job-specific request fields.
	r.Workspace.Dir = "/"
	r.CreatedAt = time.Time{}
	raw, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("encode correction request: %w", err)
	}
	v, err := contract.NewValidator()
	if err != nil {
		return "", fmt.Errorf("load correction request schema: %w", err)
	}
	if err := v.Validate(contract.KindRequest, raw); err != nil {
		return "", fmt.Errorf("validate correction request: %w", err)
	}
	data, err := json.Marshal(struct {
		Format, BaseTip, Host, Runner string
		Request, Diff, FeatureMap     [sha256.Size]byte
	}{
		Format: "fc-correction-inputs-v1", BaseTip: baseTip, Host: in.HostVersion, Runner: in.RunnerVersion,
		Request: sha256.Sum256(raw), Diff: sha256.Sum256([]byte(in.Diff)), FeatureMap: sha256.Sum256(in.FeatureMap),
	})
	if err != nil {
		return "", fmt.Errorf("encode correction inputs: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}
