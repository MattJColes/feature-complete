// formatCents shows an amount of cents as dollars, such as $12.50.
export function formatCents(cents: number): string {
  const sign = cents < 0 ? "-" : "";
  const abs = Math.abs(cents);
  const dollars = Math.floor(abs / 100);
  return `${sign}$${dollars}.${String(abs % 100).padStart(2, "0")}`;
}
