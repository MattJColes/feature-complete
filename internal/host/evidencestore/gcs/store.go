// Package gcs publishes evidence to Google Cloud Storage.
package gcs

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/api/storage/v1"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
)

// Store holds the bucket configuration and its SDK client.
type Store struct {
	cfg    contract.StoreConfig
	client *storage.Service
}

// New uses the default credential chain outside local emulators.
func New(ctx context.Context, c contract.StoreConfig) (*Store, error) {
	if _, _, err := evidencestore.BucketPolicy(c); err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if endpoint := os.Getenv("STORAGE_EMULATOR_HOST"); endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "http" || u.User != nil || u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" {
			return nil, fmt.Errorf("invalid local GCS emulator")
		}
		svc, err := storage.NewService(ctx, option.WithHTTPClient(client), option.WithEndpoint(strings.TrimSuffix(endpoint, "/")+"/storage/v1/"))
		return &Store{c, svc}, err
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	auth, err := google.DefaultClient(ctx, storage.DevstorageReadWriteScope)
	if err != nil {
		return nil, fmt.Errorf("load Google credentials: %w", err)
	}
	auth.Timeout = client.Timeout
	auth.CheckRedirect = client.CheckRedirect
	svc, err := storage.NewService(ctx, option.WithHTTPClient(auth))
	return &Store{c, svc}, err
}

// Publish uploads a batch under a fresh capability path.
func (s *Store) Publish(ctx context.Context, _ string, files []evidencestore.File) (map[string]evidencestore.MediaURL, error) {
	batch, err := evidencestore.NewBatch(s.cfg)
	if err != nil {
		return nil, err
	}
	return batch.Upload(ctx, files, func(ctx context.Context, key string, file evidencestore.File) error {
		_, err := s.client.Objects.Insert(s.cfg.Bucket, &storage.Object{Name: key}).Media(bytes.NewReader(file.Data), googleapi.ContentType(file.Item.MediaType), googleapi.ChunkSize(0)).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("GCS upload failed for %s: %w", file.Item.ID, err)
		}
		return nil
	})
}

// CheckLifecycle checks that the deletion rule covers every uploaded file.
func (s *Store) CheckLifecycle(ctx context.Context) error {
	prefix, days, err := evidencestore.BucketPolicy(s.cfg)
	if err != nil {
		return err
	}
	b, err := s.client.Buckets.Get(s.cfg.Bucket).Fields("lifecycle").Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("read GCS lifecycle: %w", err)
	}
	if b.Lifecycle != nil {
		for _, r := range b.Lifecycle.Rule {
			if r != nil && r.Action != nil && r.Action.Type == "Delete" && covers(r.Condition, prefix, days) {
				return nil
			}
		}
	}
	return fmt.Errorf("no matching GCS lifecycle rule")
}

func covers(c *storage.BucketLifecycleRuleCondition, prefix string, days int) bool {
	if c == nil || c.Age == nil || *c.Age != int64(days) || c.IsLive != nil && !*c.IsLive {
		return false
	}
	if c.CreatedBefore != "" || c.CustomTimeBefore != "" || c.DaysSinceCustomTime != 0 || c.DaysSinceNoncurrentTime != 0 || c.NoncurrentTimeBefore != "" || c.NumNewerVersions != 0 {
		return false
	}
	if c.MatchesPattern != "" || len(c.MatchesStorageClass)+len(c.MatchesSuffix) != 0 {
		return false
	}
	for _, p := range c.MatchesPrefix {
		if strings.HasPrefix(prefix, p) {
			return true
		}
	}
	return len(c.MatchesPrefix) == 0
}
