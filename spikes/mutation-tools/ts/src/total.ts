export function discount(amount: number): number {
  if (amount > 100 && amount < 10000) {
    return amount - 10;
  }
  return amount;
}

export function fee(amount: number): number {
  if (amount < 5) {
    return 1;
  }
  return 0;
}
