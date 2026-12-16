// The cart's rules, kept apart from the database so the tests can run them
// without one.

export const MAX_QUANTITY = 99;

export type CartLine = {
  productId: number;
  name: string;
  unitPriceCents: number;
  quantity: number;
};

export type CartAction = {
  kind: "add" | "set" | "remove";
  productId: number;
  quantity: number;
};

export function lineTotal(line: CartLine): number {
  return line.unitPriceCents * line.quantity;
}

// cartTotal is what the cart's lines cost together, in cents.
export function cartTotal(lines: CartLine[]): number {
  return lines.reduce((sum, line) => sum + lineTotal(line), 0);
}

export function itemCount(lines: CartLine[]): number {
  return lines.reduce((sum, line) => sum + line.quantity, 0);
}

function wholeNumber(raw: unknown): number | null {
  if (typeof raw === "number") {
    return Number.isInteger(raw) ? raw : null;
  }
  if (typeof raw === "string" && /^\d+$/.test(raw.trim())) {
    return Number(raw.trim());
  }
  return null;
}

// parseCartAction reads a cart change from a JSON body or a form. action is
// add (the default), set or remove; set with quantity 0 removes the line.
export function parseCartAction(input: Record<string, unknown>): CartAction | { error: string } {
  const kind = input.action ?? "add";
  if (kind !== "add" && kind !== "set" && kind !== "remove") {
    return { error: "action must be add, set or remove" };
  }
  const productId = wholeNumber(input.product_id);
  if (productId === null || productId < 1) {
    return { error: "product_id must be a product's id" };
  }
  if (kind === "remove") {
    return { kind, productId, quantity: 0 };
  }
  const quantity = wholeNumber(input.quantity ?? (kind === "add" ? 1 : undefined));
  const min = kind === "add" ? 1 : 0;
  if (quantity === null || quantity < min || quantity > MAX_QUANTITY) {
    return { error: `quantity must be a whole number from ${min} to ${MAX_QUANTITY}` };
  }
  return { kind, productId, quantity };
}

// nextQuantity is a line's quantity after the action; 0 means the line goes.
export function nextQuantity(current: number, action: CartAction): number {
  switch (action.kind) {
    case "add":
      return Math.min(current + action.quantity, MAX_QUANTITY);
    case "set":
      return action.quantity;
    case "remove":
      return 0;
  }
}
