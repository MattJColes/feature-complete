// Package cloud selects the same bucket and identity for post and doctor.
package cloud

import (
	"context"
	"fmt"
	"net/http"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/azblob"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/gcs"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore/s3"
	"github.com/MattJColes/feature-complete/internal/host/federation"
)

// Bucket supports publishing and checking expiry.
type Bucket interface {
	evidencestore.EvidenceStore
	CheckLifecycle(context.Context) error
}

// Open returns the bucket and a cleanup function for its temporary credentials.
func Open(ctx context.Context, c contract.StoreConfig) (Bucket, func(), error) {
	cleanup, err := federation.Prepare(ctx, http.DefaultClient, c.Kind)
	if err != nil {
		return nil, nil, err
	}
	var store Bucket
	switch c.Kind {
	case "s3", "r2":
		store, err = s3.New(ctx, c)
	case "gcs":
		store, err = gcs.New(ctx, c)
	case "azure_blob":
		store, err = azblob.New(ctx, c)
	default:
		err = fmt.Errorf("unsupported bucket %q", c.Kind)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return store, cleanup, nil
}
