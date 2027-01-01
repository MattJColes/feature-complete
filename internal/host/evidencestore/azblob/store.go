// Package azblob publishes evidence to Azure Blob Storage.
package azblob

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	arm "github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/storage/armstorage"
	sdk "github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/evidencestore"
)

// Store holds the bucket configuration and its SDK client.
type Store struct {
	cfg        contract.StoreConfig
	client     *sdk.Client
	account    string
	credential azcore.TokenCredential
}

// New uses the default credential chain outside local emulators.
func New(_ context.Context, c contract.StoreConfig) (*Store, error) {
	if _, _, err := evidencestore.BucketPolicy(c); err != nil {
		return nil, err
	}
	opts := &sdk.ClientOptions{}
	opts.Transport = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if conn := os.Getenv("AZURE_STORAGE_CONNECTION_STRING"); conn != "" {
		if !regexp.MustCompile(`^DefaultEndpointsProtocol=http;AccountName=[a-z0-9]+;AccountKey=[A-Za-z0-9+/=]+;BlobEndpoint=http://(localhost|127\.0\.0\.1):[0-9]+/[a-z0-9]+;?$`).MatchString(conn) {
			return nil, fmt.Errorf("connection strings are limited to local Azurite")
		}
		client, err := sdk.NewClientFromConnectionString(conn, opts)
		return &Store{cfg: c, client: client}, err
	}
	account := os.Getenv("AZURE_STORAGE_ACCOUNT")
	if !regexp.MustCompile(`^[a-z0-9]{3,24}$`).MatchString(account) {
		return nil, fmt.Errorf("invalid AZURE_STORAGE_ACCOUNT")
	}
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, err
	}
	client, err := sdk.NewClient("https://"+account+".blob.core.windows.net/", cred, opts)
	return &Store{cfg: c, client: client, account: account, credential: cred}, err
}

// Publish uploads a batch under a fresh capability path.
func (s *Store) Publish(ctx context.Context, _ string, files []evidencestore.File) (map[string]evidencestore.MediaURL, error) {
	batch, err := evidencestore.NewBatch(s.cfg)
	if err != nil {
		return nil, err
	}
	return batch.Upload(ctx, files, func(ctx context.Context, key string, file evidencestore.File) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		_, err := s.client.UploadBuffer(ctx, s.cfg.Bucket, key, file.Data, &sdk.UploadBufferOptions{HTTPHeaders: &blob.HTTPHeaders{BlobContentType: &file.Item.MediaType}})
		if err != nil {
			return fmt.Errorf("upload to Azure failed for %s: %w", file.Item.ID, err)
		}
		return nil
	})
}

// CheckLifecycle checks that the deletion rule covers every uploaded file.
func (s *Store) CheckLifecycle(ctx context.Context) error {
	sub, group := os.Getenv("AZURE_SUBSCRIPTION_ID"), os.Getenv("AZURE_RESOURCE_GROUP")
	if sub == "" || group == "" || s.credential == nil {
		return fmt.Errorf("checking Azure lifecycle needs AZURE_SUBSCRIPTION_ID and AZURE_RESOURCE_GROUP and a live account")
	}
	client, err := arm.NewManagementPoliciesClient(sub, s.credential, nil)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	response, err := client.Get(ctx, group, s.account, arm.ManagementPolicyNameDefault, nil)
	if err != nil {
		return fmt.Errorf("read Azure lifecycle: %w", err)
	}
	prefix, days, err := evidencestore.BucketPolicy(s.cfg)
	if err != nil {
		return err
	}
	if response.Properties != nil && response.Properties.Policy != nil {
		for _, rule := range response.Properties.Policy.Rules {
			if covers(rule, s.cfg.Bucket+"/"+prefix, days) {
				return nil
			}
		}
	}
	return fmt.Errorf("no matching Azure lifecycle rule")
}

func covers(rule *arm.ManagementPolicyRule, prefix string, days int) bool {
	if rule == nil || rule.Enabled != nil && !*rule.Enabled || rule.Definition == nil {
		return false
	}
	d := rule.Definition
	if d.Actions == nil || d.Actions.BaseBlob == nil || d.Actions.BaseBlob.Delete == nil || !matches(d.Filters, prefix) {
		return false
	}
	age := d.Actions.BaseBlob.Delete
	if age.DaysAfterLastAccessTimeGreaterThan != nil || age.DaysAfterLastTierChangeGreaterThan != nil {
		return false
	}
	n := age.DaysAfterModificationGreaterThan
	if n == nil {
		n = age.DaysAfterCreationGreaterThan
	} else if age.DaysAfterCreationGreaterThan != nil {
		return false
	}
	return n != nil && float64(*n) == float64(days)
}

func matches(filter *arm.ManagementPolicyFilter, prefix string) bool {
	if filter == nil || len(filter.BlobIndexMatch) > 0 {
		return false
	}
	block := false
	for _, t := range filter.BlobTypes {
		if t != nil && *t == "blockBlob" {
			block = true
		}
	}
	for _, p := range filter.PrefixMatch {
		if p != nil && strings.HasPrefix(prefix, *p) {
			return block
		}
	}
	return block && len(filter.PrefixMatch) == 0
}
