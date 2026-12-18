package main

import (
	"strings"
	"testing"
)

func TestExportWritesAHeaderAndARowPerInvoice(t *testing.T) {
	var b strings.Builder
	invs := []invoice{{ID: 1, Customer: "Acme", Cents: 500, Date: "2026-03-02"}}
	if err := exportCSV(&b, invs, "", ""); err != nil {
		t.Fatal(err)
	}
	want := "id,customer,amount_cents,date\n1,Acme,500,2026-03-02\n"
	if b.String() != want {
		t.Errorf("export = %q, want %q", b.String(), want)
	}
}
