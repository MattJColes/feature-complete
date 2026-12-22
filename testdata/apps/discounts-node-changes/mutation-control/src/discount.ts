// Discounts on an order, in cents.
export function bulkDiscount(cents: number): number {
  if (cents > 10000) {
    return Math.floor(cents / 10);
  }
  return 0;
}
