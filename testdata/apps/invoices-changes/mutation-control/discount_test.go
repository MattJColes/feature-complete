package main

import "testing"

func TestBulkDiscountOnALargeOrder(t *testing.T) {
	if got := bulkDiscount(20000); got != 2000 {
		t.Fatalf("bulkDiscount(20000) = %d, want 2000", got)
	}
}

func TestNoBulkDiscountOnASmallOrder(t *testing.T) {
	if got := bulkDiscount(500); got != 0 {
		t.Fatalf("bulkDiscount(500) = %d, want 0", got)
	}
}

func TestNoBulkDiscountAtTheThreshold(t *testing.T) {
	if got := bulkDiscount(10000); got != 0 {
		t.Fatalf("bulkDiscount(10000) = %d, want 0", got)
	}
}
