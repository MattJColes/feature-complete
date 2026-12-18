package s3_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	store "github.com/MattJColes/feature-complete/internal/host/evidencestore/s3"
)

// Bitnami MinIO 2025.5.24-debian-12-r5, pinned for both amd64 and arm64.
const minioImage = "mirror.gcr.io/bitnamilegacy/minio@sha256:451fe6858cb770cc9d0e77ba811ce287420f781c7c1b806a386f6896471a349c"

func startMinIO(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatalf("Docker required: %v", err)
		}
		t.Skipf("Docker unavailable: %v", err)
	}
	key := rand.Text()
	secret := rand.Text()
	t.Setenv("AWS_ACCESS_KEY_ID", key)
	t.Setenv("AWS_SECRET_ACCESS_KEY", secret)
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_WEB_IDENTITY_TOKEN_FILE", "")
	t.Setenv("AWS_ROLE_ARN", "")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	cmd := exec.CommandContext(ctx, "docker", "run", "--detach", "--rm", "--publish", "127.0.0.1::9000", "--env", "MINIO_ROOT_USER", "--env", "MINIO_ROOT_PASSWORD", minioImage)
	cmd.Env = append(os.Environ(), "MINIO_ROOT_USER="+key, "MINIO_ROOT_PASSWORD="+secret)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("start MinIO: %v: %s", err, stderr.String())
	}
	id := strings.TrimSpace(string(raw))
	t.Cleanup(func() {
		stop, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		if out, err := exec.CommandContext(stop, "docker", "rm", "--force", "--volumes", id).CombinedOutput(); err != nil {
			t.Errorf("remove MinIO: %v: %s", err, out)
		}
	})
	addr, err := exec.CommandContext(ctx, "docker", "port", id, "9000/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "http://" + strings.TrimSpace(string(addr))
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/minio/health/ready", nil)
		if err != nil {
			t.Fatal(err)
		}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return endpoint
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("MinIO never became ready")
	return ""
}

func anonymousGet(ctx context.Context, t *testing.T, location string, want int) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("GET status %d, want %d: %s", res.StatusCode, want, raw)
	}
	return raw
}

func TestMinIOEvidence(t *testing.T) {
	endpoint := startMinIO(t)
	const bucket = "fc-evidence"
	cfg := contract.StoreConfig{Kind: "s3", Region: "us-east-1", Bucket: bucket, Endpoint: endpoint, PublicBaseURL: endpoint + "/" + bucket, Prefix: "fc", TTLDays: new(30)}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	sdk, err := config.LoadDefaultConfig(ctx, config.WithRegion(cfg.Region), config.WithHTTPClient(&http.Client{Timeout: 10 * time.Second}))
	if err != nil {
		t.Fatal(err)
	}
	client := s3.NewFromConfig(sdk, func(o *s3.Options) { o.BaseEndpoint = aws.String(endpoint); o.UsePathStyle = true })
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Fatal(err)
	}
	policy := fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/fc/*"]}]}`, bucket)
	if _, err := client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{Bucket: aws.String(bucket), Policy: aws.String(policy)}); err != nil {
		t.Fatal(err)
	}
	adapter, err := store.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("anonymous read without listing", func(t *testing.T) {
		var data bytes.Buffer
		if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data.Bytes())
		item := contract.EvidenceItem{Kind: contract.EvidencePhoto, ID: "ev-0001", MediaType: "image/png", SHA256: hex.EncodeToString(digest[:]), Size: int64(data.Len())}
		links, err := adapter.Publish(ctx, "482", []evidencestore.File{{Item: item, Data: data.Bytes()}})
		if err != nil {
			t.Fatal(err)
		}
		link := links[item.ID]
		pattern := "^" + regexp.QuoteMeta(cfg.PublicBaseURL) + "/fc/[a-f0-9]{64}/" + item.SHA256 + `\.png$`
		if link.Access != evidencestore.Capability || !regexp.MustCompile(pattern).MatchString(link.URL) {
			t.Fatalf("expected unsigned capability link, got %v", link)
		}
		if got := anonymousGet(ctx, t, link.URL, http.StatusOK); !bytes.Equal(got, data.Bytes()) {
			t.Fatal("anonymous read returned different bytes")
		}
		anonymousGet(ctx, t, cfg.PublicBaseURL+"?list-type=2&prefix=fc%2F", http.StatusForbidden)
	})
	t.Run("lifecycle covers the configured prefix", func(t *testing.T) {
		if err := adapter.CheckLifecycle(ctx); err == nil {
			t.Fatal("bucket without lifecycle passed")
		}
		for _, prefix := range []string{"other/", "fc/"} {
			rules := []types.LifecycleRule{{ID: aws.String("expire-evidence"), Status: types.ExpirationStatusEnabled, Filter: &types.LifecycleRuleFilter{Prefix: aws.String(prefix)}, Expiration: &types.LifecycleExpiration{Days: aws.Int32(30)}}}
			if _, err := client.PutBucketLifecycleConfiguration(ctx, &s3.PutBucketLifecycleConfigurationInput{Bucket: aws.String(bucket), LifecycleConfiguration: &types.BucketLifecycleConfiguration{Rules: rules}}); err != nil {
				t.Fatal(err)
			}
			if err := adapter.CheckLifecycle(ctx); (err == nil) != (prefix == "fc/") {
				t.Fatalf("prefix %s: lifecycle error %v", prefix, err)
			}
		}
	})
}
