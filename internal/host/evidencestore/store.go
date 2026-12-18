package evidencestore

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/render"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Access says who can open a link.
type Access string

// The visibility levels for evidence links.
const (
	Public     Access = "public"
	Members    Access = "members"
	Capability Access = "capability"
)

// MediaURL is a link returned by a store for one evidence ID.
type MediaURL struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	Access    Access    `json:"access"`
}

// File holds the already checked bytes of a photo or preview.
type File struct {
	Item contract.EvidenceItem
	Data []byte
}

// Name verifies the content address without using an artifact path in the store.
func (f File) Name() (string, error) {
	ext := map[string]string{"image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}[f.Item.MediaType]
	digest := fmt.Sprintf("%x", sha256.Sum256(f.Data))
	if ext == "" || digest != f.Item.SHA256 || int64(len(f.Data)) != f.Item.Size {
		return "", fmt.Errorf("invalid media file %s", f.Item.ID)
	}
	return digest + ext, nil
}

// EvidenceStore publishes a batch so a branch can commit once per run.
type EvidenceStore interface {
	Publish(context.Context, string, []File) (map[string]MediaURL, error)
}

// Artifact leaves all evidence in the job artifact.
type Artifact struct{}

// Publish returns no inline links for a members-only artifact.
func (Artifact) Publish(context.Context, string, []File) (map[string]MediaURL, error) {
	return nil, nil
}

// MemStore provides deterministic media URLs for fixture tests.
type MemStore struct{ Base string }

// Publish maps media IDs to in-memory fixture links.
func (s MemStore) Publish(_ context.Context, run string, files []File) (map[string]MediaURL, error) {
	out := map[string]MediaURL{}
	for _, f := range files {
		name, err := f.Name()
		if err != nil {
			return nil, err
		}
		if _, err := strconv.ParseUint(run, 10, 64); err != nil {
			return nil, fmt.Errorf("invalid run ID: %w", err)
		}
		u, err := url.JoinPath(s.Base, url.PathEscape(run), url.PathEscape(name))
		if err != nil {
			return nil, fmt.Errorf("media URL: %w", err)
		}
		out[f.Item.ID] = MediaURL{URL: u, Access: Public}
	}
	return out, nil
}

// Policy resolves access before the post job opens any store credentials.
func Policy(cfg *contract.StoreConfig, private bool) (string, string, error) {
	if cfg == nil || cfg.Kind == "artifact" {
		return "artifact", "", nil
	}
	switch cfg.Kind {
	case "branch":
		if private {
			return "", "", fmt.Errorf("the evidence branch requires a public repository")
		}
	case "s3", "r2", "gcs", "azure_blob":
		if private && cfg.PrivateRepoAck != "capability_urls" {
			return "artifact", "Private repository without private_repo_ack. Evidence stays in the artifact.", nil
		}
	default:
		return "", "", fmt.Errorf("unsupported evidence store %q", cfg.Kind)
	}
	return cfg.Kind, "", nil
}

// Publish selects inline media from an already rechecked bundle. The store
// receives only content-addressed images, never raw logs or traces.
func Publish(ctx context.Context, store EvidenceStore, run, dir string, items []contract.EvidenceItem) (render.MarkdownOptions, error) {
	var opts render.MarkdownOptions
	root, err := os.OpenRoot(dir)
	if err != nil {
		return opts, fmt.Errorf("open media root: %w", err)
	}
	defer root.Close()
	var files []File
	for _, item := range items {
		if item.CriterionID == "" || (item.Kind != contract.EvidencePreview && item.Kind != contract.EvidencePhoto) || item.Size > render.InlineLimit {
			continue
		}
		if (item.Kind == contract.EvidencePhoto && item.MediaType != "image/png") || (item.Kind == contract.EvidencePreview && item.MediaType != "image/gif" && item.MediaType != "image/webp") {
			return opts, fmt.Errorf("unexpected media type for %s", item.ID)
		}
		data, err := root.ReadFile("evidence/" + item.Path)
		if err != nil {
			return opts, fmt.Errorf("read media: %w", err)
		}
		files = append(files, File{Item: item, Data: data})
	}
	links, err := store.Publish(ctx, run, files)
	if err != nil {
		return opts, err
	}
	if links != nil {
		opts.Media = map[string]string{}
		for id, link := range links {
			opts.Media[id] = link.URL
		}
	}
	return opts, nil
}
