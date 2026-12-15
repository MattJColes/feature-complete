package main

// total sums the invoices' amounts in cents. Refunds, with negative
// amounts, are left out.
func total(invs []invoice) int {
	sum := 0
	for _, inv := range invs {
		if inv.Cents > 0 {
			sum += inv.Cents
		}
	}
	return sum
}
