package main

import "testing"

func TestTotalSums(t *testing.T) {
	if got := total([]invoice{{Cents: 100}, {Cents: 250}}); got != 350 {
		t.Fatalf("total = %d, want 350", got)
	}
}
