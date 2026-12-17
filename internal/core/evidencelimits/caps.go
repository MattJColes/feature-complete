// Package evidencelimits defines the limits shared by capture and publication.
package evidencelimits

import "github.com/MattJColes/feature-complete/internal/contract"

const mb = 1 << 20

// Caps are the size caps in bytes, per kind and for the whole bundle. The
// defaults are defaults to tune, not measured limits.
type Caps struct {
	Video, Preview, Photo, Trace, Network, Log, Other, Bundle int64
}

// DefaultCaps returns the caps the evidence-delivery spec names.
func DefaultCaps() Caps {
	return Caps{Video: 50 * mb, Preview: 5 * mb, Photo: 5 * mb, Trace: 50 * mb, Network: 25 * mb, Log: 5 * mb, Other: 5 * mb, Bundle: 500 * mb}
}

// For returns the file limit for a kind of evidence.
func (c Caps) For(kind contract.EvidenceKind) int64 {
	switch kind {
	case contract.EvidenceVideo:
		return c.Video
	case contract.EvidencePreview:
		return c.Preview
	case contract.EvidencePhoto:
		return c.Photo
	case contract.EvidenceTrace:
		return c.Trace
	case contract.EvidenceNetwork:
		return c.Network
	case contract.EvidenceLog:
		return c.Log
	default:
		return c.Other
	}
}
