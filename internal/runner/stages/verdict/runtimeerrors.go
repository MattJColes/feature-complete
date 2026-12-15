package verdict

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// maxExchange caps an http exchange file read for its status. The tool
// cuts the body well below it.
const maxExchange = 8 << 20

// runtimeErrors lists what went wrong at runtime in one attempt's evidence:
// an uncaught page error in its trace, or a 5xx from the app in its HAR or
// one of its http exchanges. The rules call that a runtime error (C6).
func runtimeErrors(root *os.Root, lock *browser.Lock, items []contract.EvidenceItem) ([]string, error) {
	var errs []string
	for _, it := range items {
		switch {
		case it.Kind == contract.EvidenceTrace:
			p, err := localPath(root, it.Path)
			if err != nil {
				return nil, err
			}
			page, err := browser.TracePageErrors(p)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", it.ID, err)
			}
			for _, e := range page {
				errs = append(errs, "uncaught page error: "+e)
			}
		case it.Kind == contract.EvidenceNetwork && it.Subkind == "har":
			p, err := localPath(root, it.Path)
			if err != nil {
				return nil, err
			}
			failed, err := browser.HARServerErrors(p, lock)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", it.ID, err)
			}
			for _, f := range failed {
				errs = append(errs, fmt.Sprintf("%s %s returned %d", f.Method, f.URL, f.Status))
			}
		case it.Kind == contract.EvidenceNetwork && it.Subkind == "exchange":
			status, err := exchangeStatus(root, it)
			if err != nil {
				return nil, err
			}
			if status >= 500 {
				errs = append(errs, fmt.Sprintf("an http call returned %d (%s)", status, it.ID))
			}
		}
	}
	return errs, nil
}

// exchangeStatus reads the response status of an http tool exchange.
func exchangeStatus(root *os.Root, it contract.EvidenceItem) (int, error) {
	raw, err := readCapped(root, it.Path, maxExchange)
	if err != nil {
		return 0, err
	}
	var ex struct {
		Response struct {
			Status int `json:"status"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &ex); err != nil {
		return 0, fmt.Errorf("%s: read the exchange: %w", it.ID, err)
	}
	return ex.Response.Status, nil
}
