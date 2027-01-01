package tests

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/evidencefacts"
)

const invoiceListCriteria = `{"criteria": [
	{"given": "a member with an invoice", "when": "they view the list and export it",
	 "expected": {"kind":"aria_snapshot","contains":"Acme: 500 cents"},
	 "then": "the same customer appears on the page and in the CSV", "surface": "ui", "risk": "medium",
	 "source": "stated", "quote": "The invoice list shows the same customer as the CSV", "route": "/", "role": "member"},
	` + exportFilterCriterion + `]}`

func TestInvoiceListAndExport(t *testing.T) {
	for _, mode := range []string{"serial", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			parallel := mode == "parallel"
			// Keep the initial POST before the rendezvous with the filter criterion.
			listAndExport := slices.Insert(exerciseScript("ac-1"), 1,
				loopTurn{"browser", `{"action":"navigate","url":"/"}`},
				loopTurn{"browser", `{"action":"snapshot"}`},
				loopTurn{"check", `{"evidence_id":"{{ev}}","contains":"Acme: 500 cents"}`},
			)
			r := verifyFixture(t, exportOptions{disableSynthesis: true, parallel: parallel}, fixtureChange{
				app: "invoices", change: "export", exit: 1,
				message: exportTitle + "\n\n" + exportBody + " The invoice list shows the same customer as the CSV.",
				model: &exportModel{t: t, criteria: invoiceListCriteria, byCriterion: map[string][]loopTurn{
					"ac-1": listAndExport, "ac-2": exerciseScript("ac-2"),
				}},
			})
			first, idx := checkInvoiceResult(t, r, parallel)
			checkInvoiceListEvidence(t, r.dir, first, idx)
		})
	}
}

func checkInvoiceListEvidence(t *testing.T, dir string, row contract.CriterionResult, idx contract.EvidenceIndex) {
	t.Helper()
	var checks []string
	var snapshot, csv, video, trace bool
	for _, item := range idx.Items {
		if item.CriterionID != row.Criterion.ID || !slices.Contains(row.EvidenceIDs, item.ID) {
			continue
		}
		path := filepath.Join(dir, "evidence", item.Path)
		switch {
		case item.Kind == contract.EvidenceLog && item.Subkind == "aria_snapshot":
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			snapshot = strings.Contains(string(raw), "Acme: 500 cents")
		case item.Kind == contract.EvidenceNetwork && item.Subkind == "exchange":
			var ex evidencefacts.Exchange
			readJSON(t, path, &ex)
			if ex.Request.Method == "GET" && strings.HasSuffix(ex.Request.URL, "/api/invoices/export") {
				csv = ex.Response.Status == 200 && strings.Contains(ex.Response.Body, "Acme,500,2026-01-10")
			}
		case item.Kind == contract.EvidenceCheck:
			checks = append(checks, item.Outcome)
		case item.Kind == contract.EvidenceVideo:
			video = item.MediaType == "video/mp4" && item.Size > 0
		case item.Kind == contract.EvidenceTrace:
			trace = item.Size > 0
		}
	}
	if !slices.Equal(checks, []string{"pass", "pass", "pass"}) {
		t.Errorf("ac-1 checks %v, want the invoice on the page, a successful export and the same CSV row", checks)
	}
	if !snapshot || !csv || !video || !trace {
		t.Errorf("want the same invoice on the page and in the CSV with a recording: snapshot=%t csv=%t video=%t trace=%t", snapshot, csv, video, trace)
	}
}
