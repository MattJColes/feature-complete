package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The examples are validated against the schemas in CI, so they carry the
// contract version the schemas describe. The Go constant must match.
func TestVersionMatchesTheExamples(t *testing.T) {
	for _, name := range []string{"contract/run-request.json", "report/report.json"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "examples", name))
			if err != nil {
				t.Fatalf("read example: %v", err)
			}
			var doc struct {
				ContractVersion string `json:"contract_version"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("parse example: %v", err)
			}
			if doc.ContractVersion != Version {
				t.Errorf("example has contract_version %q, Version is %q", doc.ContractVersion, Version)
			}
		})
	}
}
