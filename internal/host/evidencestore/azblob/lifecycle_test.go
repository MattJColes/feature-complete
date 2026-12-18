package azblob

import (
	"encoding/json"
	"testing"

	arm "github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/storage/armstorage"
)

func TestAzureLifecycle(t *testing.T) {
	var rule arm.ManagementPolicyRule
	if err := json.Unmarshal([]byte(`{"enabled":true,"type":"Lifecycle","definition":{"filters":{"blobTypes":["blockBlob"],"prefixMatch":["proof/fc/"]},"actions":{"baseBlob":{"delete":{"daysAfterModificationGreaterThan":30}}}}}`), &rule); err != nil {
		t.Fatal(err)
	}
	if !covers(&rule, "proof/fc/", 30) || covers(&rule, "proof/private/", 30) || covers(&rule, "proof/fc/", 20) {
		t.Fatal("incorrect rule coverage")
	}
	*rule.Enabled = false
	if covers(&rule, "proof/fc/", 30) {
		t.Fatal("accepted disabled rule")
	}
}
