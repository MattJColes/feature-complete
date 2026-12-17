package artifact

import (
	"bytes"
	"fmt"

	"sigs.k8s.io/json"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

// A matching hash says nothing about the outcome claimed in the index.
func checkFacts(it contract.EvidenceItem, data []byte, gate Gate) error {
	r := bytes.NewReader(data)
	switch it.Kind {
	case contract.EvidenceCheck:
		var check struct {
			Outcome string `json:"outcome"`
		}
		problems, err := json.UnmarshalStrict(data, &check, json.DisallowDuplicateFields)
		if err != nil {
			return fmt.Errorf("read check: %w", err)
		}
		if len(problems) > 0 || check.Outcome == "" || check.Outcome != it.Outcome {
			return fmt.Errorf("check outcome differs from index")
		}
	case contract.EvidenceTrace:
		count, err := evidencefacts.TraceActions(r, evidencefacts.ArchiveLimit)
		if err != nil {
			return fmt.Errorf("measure actions: %w", err)
		}
		if it.Actions == nil || count != *it.Actions {
			return fmt.Errorf("trace actions differ from index")
		}
	case contract.EvidenceNetwork:
		count := 0
		switch it.Subkind {
		case "har":
			if gate.Allows == nil {
				return fmt.Errorf("missing sandbox origins")
			}
			n, err := evidencefacts.HARRequestsCompleted(r, evidencefacts.ArchiveLimit, gate.Allows)
			if err != nil {
				return fmt.Errorf("measure requests: %w", err)
			}
			count = n
		case "exchange":
			status, err := evidencefacts.ExchangeStatus(r, evidencefacts.ExchangeLimit)
			if err != nil {
				return fmt.Errorf("measure exchange: %w", err)
			}
			if status < 100 || status > 599 {
				return fmt.Errorf("invalid exchange status")
			}
			count = 1
		}
		if it.RequestsCompleted == nil || count != *it.RequestsCompleted {
			return fmt.Errorf("completed requests differ from index")
		}
	}
	return nil
}
