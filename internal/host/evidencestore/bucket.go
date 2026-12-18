package evidencestore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Batch holds a fresh unguessable prefix for one publication.
type Batch struct {
	Path    string
	base    string
	expires time.Time
}

var prefixPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$`)

// BucketPolicy returns the normalised prefix and retention in days.
func BucketPolicy(cfg contract.StoreConfig) (string, int, error) {
	prefix := strings.TrimSuffix(cfg.Prefix, "/")
	if cfg.Prefix == "" {
		prefix = "fc"
	}
	days := 30
	if cfg.TTLDays != nil {
		days = *cfg.TTLDays
	}
	if !prefixPattern.MatchString(prefix) || days < 1 || cfg.Bucket == "" {
		return "", 0, fmt.Errorf("invalid evidence bucket, prefix or retention")
	}
	return prefix + "/", days, nil
}

// NewBatch uses capability URLs, with no short-lived signatures.
func NewBatch(cfg contract.StoreConfig) (Batch, error) {
	prefix, days, err := BucketPolicy(cfg)
	if err != nil {
		return Batch{}, err
	}
	u, err := url.Parse(cfg.PublicBaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost")) {
		return Batch{}, fmt.Errorf("invalid public_base_url for evidence")
	}
	var token [32]byte
	rand.Read(token[:])
	return Batch{Path: prefix + hex.EncodeToString(token[:]), base: strings.TrimSuffix(cfg.PublicBaseURL, "/"), expires: time.Now().UTC().AddDate(0, 0, days)}, nil
}

// Upload writes identical content once and returns links indexed by evidence ID.
func (b Batch) Upload(ctx context.Context, files []File, put func(context.Context, string, File) error) (map[string]MediaURL, error) {
	links := make(map[string]MediaURL)
	seen := map[string]bool{}
	for _, file := range files {
		name, err := file.Name()
		if err != nil {
			return nil, err
		}
		key := b.Path + "/" + name
		if !seen[key] {
			if err := put(ctx, key, file); err != nil {
				return nil, err
			}
			seen[key] = true
		}
		links[file.Item.ID] = MediaURL{URL: b.base + "/" + key, ExpiresAt: b.expires, Access: Capability}
	}
	return links, nil
}
