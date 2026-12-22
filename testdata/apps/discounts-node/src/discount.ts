// Discounts on an order, in cents.
export function bulkDiscount(cents: number): number {
  return Math.floor(cents / 20);
}
