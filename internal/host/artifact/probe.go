package artifact

import (
	"fmt"
	"net/url"

	"sigs.k8s.io/json"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

// Supporting files may be cited, but only a recorded exchange can back confirmation.
func probeRoute(it contract.EvidenceItem, data []byte, gate Gate) (contract.FindingRoute, error) {
	var route contract.FindingRoute
	if it.CriterionID != "" || it.Kind != contract.EvidenceNetwork || (it.Subkind != "exchange" && it.Subkind != "replay") {
		return route, nil
	}
	if it.MediaType != "application/json" || it.Redaction != contract.RedactionApplied || len(data) > evidencefacts.ExchangeLimit {
		return route, fmt.Errorf("invalid probe exchange metadata")
	}
	var ex struct {
		Request struct {
			Method string `json:"method"`
			URL    string `json:"url"`
		} `json:"request"`
		Response struct {
			Status int `json:"status"`
		} `json:"response"`
	}
	problems, err := json.UnmarshalStrict(data, &ex, json.DisallowDuplicateFields)
	if err != nil || len(problems) != 0 || ex.Request.Method == "" || ex.Response.Status < 100 || ex.Response.Status > 599 {
		return route, fmt.Errorf("invalid probe exchange")
	}
	if it.RequestsCompleted == nil || *it.RequestsCompleted != 1 {
		return route, fmt.Errorf("completed requests differ from index")
	}
	u, err := url.Parse(ex.Request.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || gate.Allows == nil || !gate.Allows(ex.Request.URL) {
		return route, fmt.Errorf("probe exchange outside sandbox origins")
	}
	return contract.FindingRoute{Method: ex.Request.Method, Path: u.EscapedPath()}, nil
}

func checkProbeFindings(r contract.Result, items map[string]contract.FindingRoute) error {
	for _, f := range r.Findings {
		probe := f.Source == string(contract.StageProbe)
		if probe != (f.Category == "security") {
			return fmt.Errorf("%s: probe source and security category disagree", f.ID)
		}
		if !probe {
			continue
		}
		if r.Security == nil || r.Security.Level == "off" {
			return fmt.Errorf("%s: inconsistent probe finding", f.ID)
		}
		matched := false
		for _, id := range f.EvidenceIDs {
			route, ok := items[id]
			if !ok {
				return fmt.Errorf("%s: %s is not probe tool evidence", f.ID, id)
			}
			if route.Method == "" || f.Route == nil {
				continue
			}
			if route.Path == f.Route.Path && (f.Route.Method == "" || route.Method == f.Route.Method) {
				matched = true
			}
		}
		if f.Confirmed && !matched {
			return fmt.Errorf("%s: confirmed probe finding lacks a matching exchange", f.ID)
		}
	}
	return nil
}
