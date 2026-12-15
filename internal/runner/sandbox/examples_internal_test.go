package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// TestEveryExampleManifestBoots checks each manifest in examples/manifests
// passes the checks boot makes on its commands, so an example never shows a
// command the sandbox refuses.
func TestEveryExampleManifestBoots(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "examples", "manifests", "*.yml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no example manifests: %v", err)
	}
	for _, p := range paths {
		t.Run(filepath.Base(p), func(t *testing.T) {
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var doc any
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			js, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			var m contract.Manifest
			if err := json.Unmarshal(js, &m); err != nil {
				t.Fatal(err)
			}
			if m.Tests == nil || m.Tests.Command == "" {
				t.Fatal("the example has no tests.command to check")
			}
			if _, err := parsePlan(m); err != nil {
				t.Errorf("boot refuses the example: %v", err)
			}
		})
	}
}
