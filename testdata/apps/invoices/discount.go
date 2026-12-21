package main

// bulkDiscount is the discount in cents on an order: a twentieth of it.
func bulkDiscount(cents int) int {
	return cents / 20
}
