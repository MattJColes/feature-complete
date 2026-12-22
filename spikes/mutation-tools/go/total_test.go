package total

import "testing"

func TestDiscount(t *testing.T) {
	if Discount(200) != 190 {
		t.Fatal("big order")
	}
	if Discount(50) != 50 {
		t.Fatal("small order")
	}
}

func TestFee(t *testing.T) {
	if Fee(1) != 1 || Fee(10) != 0 {
		t.Fatal("fee")
	}
}
