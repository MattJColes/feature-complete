// Package evidencefacts reads recorded runtime errors for both verdict checks.
package evidencefacts

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
)

// ArchiveLimit bounds both the compressed zip and the member being read.
// ExchangeLimit bounds a recorded HTTP response. Both are defaults to tune.
const (
	ArchiveLimit  = 64 << 20
	ExchangeLimit = 8 << 20
)

func bounded(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return nil, fmt.Errorf("invalid evidence limit %d", limit)
	}
	if sized, ok := r.(interface{ Len() int }); ok && int64(sized.Len()) > limit {
		return nil, fmt.Errorf("evidence exceeds %d bytes", limit)
	}
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read evidence: %w", err)
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("evidence exceeds %d bytes", limit)
	}
	return raw, nil
}

func member(r io.Reader, limit int64, name string) ([]byte, error) {
	raw, err := bounded(r, limit)
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("open evidence zip: %w", err)
	}
	var found *zip.File
	for _, f := range z.File {
		if f.Name != name && (name != ".har" || !strings.HasSuffix(f.Name, name)) {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("multiple %s members", name)
		}
		found = f
	}
	if found == nil {
		return nil, fmt.Errorf("zip has no %s", name)
	}
	if limit < 0 || found.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, limit)
	}
	file, err := found.Open()
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	defer file.Close()
	return bounded(file, limit)
}

// ExchangeStatus reads a status from an HTTP tool exchange.
func ExchangeStatus(r io.Reader, limit int64) (int, error) {
	raw, err := bounded(r, limit)
	if err != nil {
		return 0, err
	}
	var ex struct{ Response struct{ Status int } }
	if err := json.Unmarshal(raw, &ex); err != nil {
		return 0, fmt.Errorf("read exchange: %w", err)
	}
	return ex.Response.Status, nil
}
