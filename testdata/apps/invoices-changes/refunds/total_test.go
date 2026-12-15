package main

import "testing"

func TestTotalSums(t *testing.T) {
	if got := total([]invoice{{Cents: 100}, {Cents: 250}}); got != 350 {
		t.Fatalf("total = %d, want 350", got)
	}
}

func TestTotalLeavesOutRefunds(t *testing.T) {
	if got := total([]invoice{{Cents: 100}, {Cents: -40}}); got != 100 {
		t.Fatalf("total = %d, want 100", got)
	}
}

func TestTotalOfNoInvoicesIsZero(t *testing.T) {
	if got := total(nil); got != 0 {
		t.Fatalf("total = %d, want 0", got)
	}
}

func TestTotalOfOnlyRefundsIsZero(t *testing.T) {
	if got := total([]invoice{{Cents: -5}}); got != 0 {
		t.Fatalf("total = %d, want 0", got)
	}
}
