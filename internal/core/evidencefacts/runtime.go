package evidencefacts

import (
	"fmt"
	"io"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// RecordsRuntime identifies evidence used to decide rule C6.
func RecordsRuntime(it contract.EvidenceItem) bool {
	return it.Kind == contract.EvidenceTrace || it.Kind == contract.EvidenceNetwork && (it.Subkind == "har" || it.Subkind == "exchange")
}

// RuntimeErrors collects page errors and server errors from a recorded item.
func RuntimeErrors(r io.Reader, it contract.EvidenceItem, allows func(string) bool) ([]string, error) {
	var errs []string
	switch {
	case it.Kind == contract.EvidenceTrace:
		page, err := TracePageErrors(r, ArchiveLimit)
		if err != nil {
			return nil, err
		}
		for _, e := range page {
			errs = append(errs, "uncaught page error: "+e)
		}
	case it.Kind == contract.EvidenceNetwork && it.Subkind == "har":
		failed, err := HARServerErrors(r, ArchiveLimit, allows)
		if err != nil {
			return nil, err
		}
		for _, f := range failed {
			errs = append(errs, fmt.Sprintf("%s %s returned %d", f.Method, f.URL, f.Status))
		}
	case it.Kind == contract.EvidenceNetwork && it.Subkind == "exchange":
		status, err := ExchangeStatus(r, ExchangeLimit)
		if err != nil {
			return nil, err
		}
		if status >= 500 {
			errs = append(errs, fmt.Sprintf("an http call returned %d (%s)", status, it.ID))
		}
	}
	return errs, nil
}
