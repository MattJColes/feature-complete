package main

import "testing"

func TestExportTotal(t *testing.T) {
	if got := total([]invoice{{Cents: 125}}); got != 125 {
		t.Fatalf("invoice total = %d, want 125", got)
	}
}
