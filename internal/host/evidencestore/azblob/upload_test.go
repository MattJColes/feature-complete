package azblob_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	store "github.com/MattJColes/feature-complete/internal/host/evidencestore/azblob"
)

// A denied upload must keep the service cause, not drop it behind the wrapper.
func TestAzBlobUploadFailureKeepsTheCause(t *testing.T) {
	var key [32]byte
	rand.Read(key[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":"AuthenticationFailed","message":"fc-denied"}}`)
	}))
	defer server.Close()
	t.Setenv("AZURE_STORAGE_CONNECTION_STRING", fmt.Sprintf("DefaultEndpointsProtocol=http;AccountName=fcevidence;AccountKey=%s;BlobEndpoint=%s/fcevidence", base64.StdEncoding.EncodeToString(key[:]), server.URL))
	t.Setenv("AZURE_STORAGE_ACCOUNT", "")
	cfg := contract.StoreConfig{Kind: "azure_blob", Bucket: "fc-evidence", Prefix: "fc", TTLDays: new(30), PublicBaseURL: server.URL}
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
	if err == nil || !strings.Contains(err.Error(), "upload to Azure failed for ev-0001") {
		t.Fatalf("want a wrapped Azure upload failure, got %v", err)
	}
	var respErr *azcore.ResponseError
	if !errors.As(err, &respErr) {
		t.Fatalf("the service cause was dropped: %v", err)
	}
}
