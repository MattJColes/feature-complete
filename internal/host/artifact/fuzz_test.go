package artifact

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func FuzzResult(f *testing.F) {
	seedExample(f, "report.json")
	fuzzDocument[contract.Result](f, contract.KindResult)
}

func FuzzIndex(f *testing.F) {
	seedExample(f, "evidence/evidence.json")
	fuzzDocument[contract.EvidenceIndex](f, contract.KindEvidenceIndex)
}

func seedExample(f *testing.F, path string) {
	f.Helper()
	data, err := os.ReadFile("../../../examples/report/" + path)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
}

func fuzzDocument[T any](f *testing.F, kind contract.Kind) {
	v, err := contract.NewValidator()
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		var doc T
		_ = decode(v, kind, raw, &doc)
	})
}

func FuzzSniffer(f *testing.F) {
	f.Fuzz(func(t *testing.T, raw []byte) {
		for _, typ := range []string{"video/mp4", "image/gif", "image/webp", "image/png", "application/zip", "application/json", "application/x-ndjson", "application/xml", "text/plain", "text/csv"} {
			if matches(raw, typ) && strings.HasPrefix(http.DetectContentType(raw), "text/html") {
				t.Fatal("accepted active HTML")
			}
		}
	})
}
