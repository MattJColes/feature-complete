package gitlab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"strings"

	"github.com/MattJColes/feature-complete/internal/core/render"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

var (
	_         forge.SupportsEvidenceUpload = (*Gateway)(nil)
	_         evidencestore.EvidenceStore  = (*Gateway)(nil)
	uploadDir                              = regexp.MustCompile(`^/uploads/[a-f0-9]{32}/$`)
)

// Publish turns validated photos and previews into project upload links.
func (g *Gateway) Publish(ctx context.Context, _ string, files []evidencestore.File) (map[string]evidencestore.MediaURL, error) {
	links := make(map[string]evidencestore.MediaURL, len(files))
	uploaded := make(map[string]string)
	for _, file := range files {
		name, err := file.Name()
		if err != nil {
			return nil, err
		}
		link := uploaded[name]
		if link == "" {
			link, err = g.UploadEvidence(ctx, name, file.Item.MediaType, file.Data)
			if err != nil {
				return nil, err
			}
			uploaded[name] = link
		}
		links[file.Item.ID] = evidencestore.MediaURL{URL: link, Access: evidencestore.Capability}
	}
	return links, nil
}

// UploadEvidence sends one content-addressed image. A failed POST may have
// stored the image already, so the client never retries it.
func (g *Gateway) UploadEvidence(ctx context.Context, name, contentType string, data []byte) (string, error) {
	ext := map[string]string{"image/gif": ".gif", "image/png": ".png", "image/webp": ".webp"}[contentType]
	if ext == "" || len(data) > render.InlineLimit || name != fmt.Sprintf("%x%s", sha256.Sum256(data), ext) || http.DetectContentType(data) != contentType {
		return "", fmt.Errorf("invalid GitLab evidence image")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	header.Set("Content-Type", contentType)
	part, err := form.CreatePart(header)
	if err != nil {
		return "", fmt.Errorf("prepare upload: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return "", fmt.Errorf("write upload: %w", err)
	}
	if err := form.Close(); err != nil {
		return "", fmt.Errorf("finish upload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.origin+"/api/v4"+g.project+"/uploads", &body)
	if err != nil {
		return "", fmt.Errorf("prepare GitLab upload: %w", err)
	}
	req.Header.Set("PRIVATE-TOKEN", g.token)
	req.Header.Set("Content-Type", form.FormDataContentType())
	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("upload GitLab evidence: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("GitLab upload: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil {
		return "", fmt.Errorf("read GitLab upload: %w", err)
	}
	var result struct{ URL string }
	if len(raw) > 65536 || json.Unmarshal(raw, &result) != nil {
		return "", fmt.Errorf("invalid GitLab upload response")
	}
	dir, ok := strings.CutSuffix(result.URL, name)
	if !ok || !uploadDir.MatchString(dir) {
		return "", fmt.Errorf("unexpected GitLab upload URL")
	}
	return g.origin + "/" + g.loc.Repo + result.URL, nil
}
