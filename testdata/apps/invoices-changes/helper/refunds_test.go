package main

import "testing"

func TestRefundsSumsTheNegatives(t *testing.T) {
	if got := refunds([]invoice{{Cents: 100}, {Cents: -40}, {Cents: -5}}); got != 45 {
		t.Fatalf("refunds = %d, want 45", got)
	}
}
