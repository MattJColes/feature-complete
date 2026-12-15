package main

// total sums the invoices' amounts in cents.
func total(invs []invoice) int {
	sum := 0
	for _, inv := range invs {
		sum += inv.Cents
	}
	return sum
}
