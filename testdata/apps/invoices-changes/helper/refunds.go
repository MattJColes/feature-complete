package main

// refunds sums the refunds among the invoices, as a positive amount in
// cents.
func refunds(invs []invoice) int {
	sum := 0
	for _, inv := range invs {
		if inv.Cents < 0 {
			sum -= inv.Cents
		}
	}
	return sum
}
