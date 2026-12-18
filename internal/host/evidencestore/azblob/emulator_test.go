package azblob_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	store "github.com/MattJColes/feature-complete/internal/host/evidencestore/azblob"
)

// Azurite 3.35.0, pinned for both amd64 and arm64.
const azuriteImage = "mcr.microsoft.com/azure-storage/azurite@sha256:647c63a91102a9d8e8000aab803436e1fc85fbb285e7ce830a82ee5d6661cf37"

func startAzurite(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatalf("Docker required: %v", err)
		}
		t.Skipf("Docker unavailable: %v", err)
	}
	var key [32]byte
	rand.Read(key[:])
	secret := base64.StdEncoding.EncodeToString(key[:])
	cmd := exec.CommandContext(ctx, "docker", "run", "--detach", "--rm", "--publish", "127.0.0.1::10000", "--env", "AZURITE_ACCOUNTS", azuriteImage, "azurite-blob", "--blobHost", "0.0.0.0", "--skipApiVersionCheck")
	cmd.Env = append(os.Environ(), "AZURITE_ACCOUNTS=fcevidence:"+secret)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("start Azurite: %v: %s", err, stderr.String())
	}
	id := strings.TrimSpace(string(raw))
	t.Cleanup(func() {
		stop, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		if out, err := exec.CommandContext(stop, "docker", "rm", "--force", "--volumes", id).CombinedOutput(); err != nil {
			t.Errorf("remove Azurite: %v: %s", err, out)
		}
	})
	addr, err := exec.CommandContext(ctx, "docker", "port", id, "10000/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "http://" + strings.TrimSpace(string(addr))
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/fcevidence?comp=list", nil)
		if err != nil {
			t.Fatal(err)
		}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusForbidden {
				t.Setenv("AZURE_STORAGE_CONNECTION_STRING", fmt.Sprintf("DefaultEndpointsProtocol=http;AccountName=fcevidence;AccountKey=%s;BlobEndpoint=%s/fcevidence;", secret, endpoint))
				return endpoint + "/fcevidence"
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Azurite never became ready")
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

func TestAzuriteEvidence(t *testing.T) {
	endpoint := startAzurite(t)
	const bucket = "fc-evidence"
	cfg := contract.StoreConfig{Kind: "azure_blob", Bucket: bucket, PublicBaseURL: endpoint + "/" + bucket, Prefix: "fc", TTLDays: new(30)}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	client, err := container.NewClientFromConnectionString(os.Getenv("AZURE_STORAGE_CONNECTION_STRING"), bucket, nil)
	if err != nil {
		t.Fatal(err)
	}
	access := container.PublicAccessTypeBlob
	if _, err := client.Create(ctx, &container.CreateOptions{Access: &access}); err != nil {
		t.Fatal(err)
	}
	adapter, err := store.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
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
	anonymousGet(ctx, t, cfg.PublicBaseURL+"?restype=container&comp=list&prefix=fc%2F", http.StatusForbidden)
}
