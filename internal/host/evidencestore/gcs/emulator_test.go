package gcs_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/gcs"
)

// fake-gcs-server 1.54.0.
const emulatorImage = "fsouza/fake-gcs-server@sha256:3730da0e31f7e5186a90ec4899dc2c336104e7599df400411392ef17e684c31f"

func startGCS(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatalf("Docker required: %v", err)
		}
		t.Skipf("Docker unavailable: %v", err)
	}
	cmd := exec.CommandContext(ctx, "docker", "run", "--detach", "--rm", "--publish", "127.0.0.1::4443", emulatorImage, "-scheme", "http", "-backend", "memory")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("start GCS emulator: %v: %s", err, stderr.String())
	}
	id := strings.TrimSpace(string(raw))
	t.Cleanup(func() {
		stop, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		if out, err := exec.CommandContext(stop, "docker", "rm", "--force", "--volumes", id).CombinedOutput(); err != nil {
			t.Errorf("remove GCS emulator: %v: %s", err, out)
		}
	})
	addr, err := exec.CommandContext(ctx, "docker", "port", id, "4443/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "http://" + strings.TrimSpace(string(addr))
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/storage/v1/b?project=fixture", nil)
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
	t.Fatal("GCS emulator never became ready")
	return ""
}

func TestGCSEmulator(t *testing.T) {
	endpoint := startGCS(t)
	t.Setenv("STORAGE_EMULATOR_HOST", endpoint)
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Second}
	create, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/storage/v1/b?project=fixture", strings.NewReader(`{"name":"fc-evidence"}`))
	if err != nil {
		t.Fatal(err)
	}
	create.Header.Set("Content-Type", "application/json")
	created, err := client.Do(create)
	if err != nil {
		t.Fatal(err)
	}
	_ = created.Body.Close()
	if created.StatusCode != http.StatusOK {
		t.Fatalf("create bucket: %s", created.Status)
	}
	cfg := contract.StoreConfig{Kind: "gcs", Bucket: "fc-evidence", Prefix: "fc", TTLDays: new(30), PublicBaseURL: endpoint + "/fc-evidence"}
	adapter, err := gcs.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// The emulator ignores lifecycle rules and IAM permissions, so it can
	// exercise the missing-rule case but cannot prove a real bucket denies listing.
	if err := adapter.CheckLifecycle(ctx); err == nil {
		t.Error("bucket without lifecycle passed")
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
	get, err := http.NewRequestWithContext(ctx, http.MethodGet, link.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The emulator routes public object reads by Host, unlike the JSON API.
	get.Host = "storage.googleapis.com"
	res, err := client.Do(get)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || !bytes.Equal(raw, data.Bytes()) {
		t.Fatalf("anonymous GET: %s, %d bytes", res.Status, len(raw))
	}
}
