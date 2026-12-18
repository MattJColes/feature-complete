package evidencestore

import (
	"regexp"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestBucketKeys(t *testing.T) {
	cfg := contract.StoreConfig{Bucket: "my-bucket", Prefix: "public/fc", PublicBaseURL: "https://cdn.example.org/files"}
	a, err := NewBatch(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBatch(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^public/fc/[0-9a-f]{64}$`).MatchString(a.Path) || a.Path == b.Path {
		t.Fatal("expected fresh 256-bit paths")
	}
	for _, bad := range []string{"../private", "/root", "fc/../secret", "a?b"} {
		cfg.Prefix = bad
		if _, err := NewBatch(cfg); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
