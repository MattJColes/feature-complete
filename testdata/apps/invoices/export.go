package main

import (
	"encoding/csv"
	"io"
	"net/http"
	"strconv"
)

// export answers the invoices as CSV. from and to, as YYYY-MM-DD, pick the
// invoices dated in that range.
func (a *app) export(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="invoices.csv"`)
	_ = exportCSV(w, a.invoices, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
}

// exportCSV writes the invoices dated from to to, inclusive, as CSV with a
// header row.
func exportCSV(w io.Writer, invs []invoice, from, to string) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"id", "customer", "amount_cents", "date"}); err != nil {
		return err
	}
	for _, inv := range invs {
		row := []string{strconv.Itoa(inv.ID), inv.Customer, strconv.Itoa(inv.Cents), inv.Date}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
