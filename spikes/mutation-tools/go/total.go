package total

// Discount gives 10 off orders over 100.
func Discount(amount int) int {
	if amount > 100 && amount < 10000 {
		return amount - 10
	}
	return amount
}

// Fee is unchanged by the pull request.
func Fee(amount int) int {
	if amount < 5 {
		return 1
	}
	return 0
}
