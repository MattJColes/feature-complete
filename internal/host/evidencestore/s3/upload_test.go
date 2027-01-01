package s3_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/smithy-go"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	store "github.com/MattJColes/feature-complete/internal/host/evidencestore/s3"
)

// A denied upload must keep the SDK cause, not drop it behind the wrapper.
func TestS3UploadFailureKeepsTheCause(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "fc-test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fc-test")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_WEB_IDENTITY_TOKEN_FILE", "")
	t.Setenv("AWS_ROLE_ARN", "")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `<Error><Code>AccessDenied</Code><Message>fc-denied</Message></Error>`)
	}))
	defer server.Close()
	cfg := contract.StoreConfig{Kind: "s3", Region: "us-east-1", Bucket: "fc-evidence", Endpoint: server.URL, PublicBaseURL: server.URL, Prefix: "fc", TTLDays: new(30)}
	adapter, err := store.New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data.Bytes())
	item := contract.EvidenceItem{Kind: contract.EvidencePhoto, ID: "ev-0001", MediaType: "image/png", SHA256: hex.EncodeToString(digest[:]), Size: int64(data.Len())}
	_, err = adapter.Publish(t.Context(), "482", []evidencestore.File{{Item: item, Data: data.Bytes()}})
	if err == nil || !strings.Contains(err.Error(), "S3 upload failed for ev-0001") {
		t.Fatalf("want a wrapped S3 upload failure, got %v", err)
	}
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("the SDK cause was dropped: %v", err)
	}
}
