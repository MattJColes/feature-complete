package evidencefacts_test

import (
	"errors"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

func TestReplayUsesTheRecordedResult(t *testing.T) {
	for _, tc := range []struct {
		name         string
		surface      contract.Surface
		item         contract.EvidenceItem
		assertion    evidencefacts.Assertion
		right, wrong string
	}{
		{"response body", contract.SurfaceAPI, contract.EvidenceItem{Kind: contract.EvidenceNetwork, Subkind: "exchange", Tool: "http"},
			evidencefacts.Assertion{Status: new(200), Contains: "paid"},
			`{"response":{"status":200,"body":"paid"}}`, `{"response":{"status":200,"headers":{"x-status":"paid"},"body":"pending"}}`},
		{"selected option", contract.SurfaceUI, contract.EvidenceItem{Kind: contract.EvidenceLog, Subkind: "browser_property", Tool: "browser"},
			evidencefacts.Assertion{Equals: new("true")},
			`{"property":"selected","value":"true"}`, `{"property":"selected","value":"false"}`},
		{"browser URL", contract.SurfaceUI, contract.EvidenceItem{Kind: contract.EvidenceLog, Subkind: "aria_snapshot", Tool: "browser"},
			evidencefacts.Assertion{PageURL: "/saved"},
			"Page URL: http://app/saved\n- text: saved", "Page URL: http://app/edit\n- link: /saved"},
		{"shell output", contract.SurfaceCLI, contract.EvidenceItem{Kind: contract.EvidenceLog, Subkind: "transcript", Tool: "shell"},
			evidencefacts.Assertion{Contains: "exported 3 rows"},
			"exported 3 rows\nexit 0", "exported 0 rows\nexit 0"},
		{"worker completion", contract.SurfaceCLI, contract.EvidenceItem{Kind: contract.EvidenceLog, Subkind: "transcript", Tool: "shell"},
			evidencefacts.Assertion{Contains: "job 7 completed"},
			"job 7 completed", "job 7 queued\njob 8 completed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.item.ID = "ev-0001"
			tc.assertion.EvidenceID = tc.item.ID
			for want, raw := range map[string]string{"pass": tc.right, "fail": tc.wrong} {
				record, err := tc.assertion.Evaluate(tc.item, []byte(raw), tc.surface, "http://app")
				if err != nil || record.Outcome != want || record.Of != tc.item.ID || record.Asserted != tc.assertion || len(record.Detail) == 0 {
					t.Fatalf("wanted %s, got %+v, %v", want, record, err)
				}
			}
		})
	}
}

func TestReplayDistinguishesInvalidAssertionsFromUnreadableEvidence(t *testing.T) {
	item := contract.EvidenceItem{ID: "ev-0001", Kind: contract.EvidenceNetwork, Subkind: "exchange"}
	for _, tc := range []struct {
		assertion evidencefacts.Assertion
		invalid   bool
	}{
		{evidencefacts.Assertion{EvidenceID: item.ID, Equals: new("x")}, true},
		{evidencefacts.Assertion{EvidenceID: "ev-0002", Contains: "x"}, true},
		{evidencefacts.Assertion{EvidenceID: item.ID, Contains: "x"}, false},
	} {
		record, err := tc.assertion.Evaluate(item, []byte("{"), contract.SurfaceAPI, "")
		_, invalid := errors.AsType[evidencefacts.InvalidAssertion](err)
		if err == nil || invalid != tc.invalid || record.Outcome != "" {
			t.Fatalf("unexpected replay result %+v, %v", record, err)
		}
	}
}
