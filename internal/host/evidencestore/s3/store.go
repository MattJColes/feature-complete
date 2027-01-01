// Package s3 publishes capability links to Amazon S3 and Cloudflare R2.
package s3

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	sdk "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/federation"
)

// Store never returns a presigned request or the upload endpoint.
type Store struct {
	cfg    contract.StoreConfig
	client *sdk.Client
}

type identity []byte

func (i identity) GetIdentityToken() ([]byte, error) { return i, nil }

// New uses the AWS credential chain, or credentials scoped to the R2 endpoint.
func New(ctx context.Context, c contract.StoreConfig) (*Store, error) {
	if _, _, err := evidencestore.BucketPolicy(c); err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if c.Kind == "r2" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".r2.cloudflarestorage.com") {
			return nil, fmt.Errorf("R2 needs an HTTPS account endpoint")
		}
		c.Region = "auto"
	} else if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.User != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") || u.Scheme != "http" {
			return nil, fmt.Errorf("custom S3 endpoints are limited to local emulators")
		}
	}
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(c.Region), config.WithHTTPClient(client), config.WithRetryMaxAttempts(3))
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	switch {
	case c.Kind == "r2":
		id, secret := os.Getenv("R2_ACCESS_KEY_ID"), os.Getenv("R2_SECRET_ACCESS_KEY")
		if id == "" || secret == "" {
			return nil, fmt.Errorf("R2 requires R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY")
		}
		cfg.Credentials = credentials.NewStaticCredentialsProvider(id, secret, "")
	case os.Getenv("AWS_ROLE_ARN") != "" && os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE") == "" && os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL") != "":
		token, err := federation.Token(ctx, client, "sts.amazonaws.com")
		if err != nil {
			return nil, err
		}
		cfg.Credentials = aws.NewCredentialsCache(stscreds.NewWebIdentityRoleProvider(sts.NewFromConfig(cfg), os.Getenv("AWS_ROLE_ARN"), identity(token)))
	}
	s := sdk.NewFromConfig(cfg, func(o *sdk.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
			o.UsePathStyle = true
		}
	})
	return &Store{cfg: c, client: s}, nil
}

// Publish uses the same random path shape on both providers.
func (s *Store) Publish(ctx context.Context, _ string, files []evidencestore.File) (map[string]evidencestore.MediaURL, error) {
	batch, err := evidencestore.NewBatch(s.cfg)
	if err != nil {
		return nil, err
	}
	return batch.Upload(ctx, files, func(ctx context.Context, key string, file evidencestore.File) error {
		_, err := s.client.PutObject(ctx, &sdk.PutObjectInput{Bucket: aws.String(s.cfg.Bucket), Key: aws.String(key), Body: bytes.NewReader(file.Data), ContentType: aws.String(file.Item.MediaType)})
		if err != nil {
			return fmt.Errorf("S3 upload failed for %s: %w", file.Item.ID, err)
		}
		return nil
	})
}

// CheckLifecycle requires an enabled rule covering all objects under the
// prefix. Tag and size filters leave some files outside the rule.
func (s *Store) CheckLifecycle(ctx context.Context) error {
	prefix, days, err := evidencestore.BucketPolicy(s.cfg)
	if err != nil {
		return err
	}
	out, err := s.client.GetBucketLifecycleConfiguration(ctx, &sdk.GetBucketLifecycleConfigurationInput{Bucket: aws.String(s.cfg.Bucket)})
	if err != nil {
		return fmt.Errorf("read bucket lifecycle: %w", err)
	}
	for _, rule := range out.Rules {
		if rule.Status != types.ExpirationStatusEnabled || rule.Expiration == nil || int(aws.ToInt32(rule.Expiration.Days)) != days {
			continue
		}
		applies := aws.ToString(rule.Prefix) //nolint:staticcheck // older buckets still return the legacy prefix field
		if filter := rule.Filter; filter != nil {
			if filter.Tag != nil || filter.And != nil || filter.ObjectSizeLessThan != nil || filter.ObjectSizeGreaterThan != nil {
				continue
			}
			applies = aws.ToString(filter.Prefix)
		}
		if strings.HasPrefix(prefix, applies) {
			return nil
		}
	}
	return fmt.Errorf("no enabled %d-day expiry for %s", days, prefix)
}
