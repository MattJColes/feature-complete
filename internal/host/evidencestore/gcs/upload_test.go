package gcs_test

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

	"google.golang.org/api/googleapi"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/gcs"
)

// A denied upload must keep the API cause, not drop it behind the wrapper.
func TestGCSUploadFailureKeepsTheCause(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":{"code":403,"message":"fc-denied"}}`)
	}))
	defer server.Close()
	t.Setenv("STORAGE_EMULATOR_HOST", server.URL)
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	cfg := contract.StoreConfig{Kind: "gcs", Bucket: "fc-evidence", Prefix: "fc", TTLDays: new(30), PublicBaseURL: server.URL}
	adapter, err := gcs.New(t.Context(), cfg)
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
	if err == nil || !strings.Contains(err.Error(), "GCS upload failed for ev-0001") {
		t.Fatalf("want a wrapped GCS upload failure, got %v", err)
	}
	var apiErr *googleapi.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("the API cause was dropped: %v", err)
	}
}
