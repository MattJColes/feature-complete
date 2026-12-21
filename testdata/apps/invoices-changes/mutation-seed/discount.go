package main

// bulkDiscount is the discount in cents on an order over 10000 cents: a
// tenth of it.
func bulkDiscount(cents int) int {
	if cents > 10000 {
		return cents / 10
	}
	return 0
}
