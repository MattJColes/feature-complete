package evidencestore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/render"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestPrivateBucketsRequireAcknowledgement(t *testing.T) {
	for _, kind := range []string{"s3", "r2", "gcs", "azure_blob"} {
		cfg := &contract.StoreConfig{Kind: kind}
		got, warning, err := Policy(cfg, true)
		if err != nil || got != "artifact" || warning == "" {
			t.Errorf("%s: %q %q %v", kind, got, warning, err)
		}
		cfg.PrivateRepoAck = "capability_urls"
		got, warning, err = Policy(cfg, true)
		if err != nil || got != kind || warning != "" {
			t.Errorf("opt in: %q %q %v", got, warning, err)
		}
	}
}

func TestMemoryStoreGolden(t *testing.T) {
	dir := "../../../examples/report"
	var result contract.Result
	var idx contract.EvidenceIndex
	for name, out := range map[string]any{"report.json": &result, "evidence/evidence.json": &idx} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	opts, err := Publish(t.Context(), MemStore{Base: "https://media.example.org"}, "1", dir, idx.Items)
	if err != nil {
		t.Fatal(err)
	}
	opts.ReportURL = "https://example.org/bundle"
	md := render.Markdown(result, idx, opts)
	if !strings.Contains(md, "![Criterion 1, ") || strings.Contains(md, "![](") {
		t.Fatal("missing image descriptions")
	}
	const name = "testdata/inline.md"
	if os.Getenv("FC_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(name, []byte(md), 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(name)
	if err != nil || string(raw) != md {
		t.Fatalf("inline report differs from golden: %v", err)
	}
}
