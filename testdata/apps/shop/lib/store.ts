import { randomUUID } from "node:crypto";
import { db } from "./db.ts";
import { cartTotal, itemCount, nextQuantity, type CartAction, type CartLine } from "./cart.ts";

export type Product = {
  id: number;
  name: string;
  description: string;
  priceCents: number;
};

export type Cart = {
  id: string | null;
  lines: CartLine[];
  itemCount: number;
  totalCents: number;
};

export type Order = {
  id: number;
  lines: CartLine[];
  chargedCents: number;
  placedAt: Date;
};

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

// cartIdOrNull keeps a cart id only when it has the shape of one.
export function cartIdOrNull(raw: unknown): string | null {
  return typeof raw === "string" && uuid.test(raw) ? raw : null;
}

type ProductRow = { id: number; name: string; description: string; price_cents: number };

function product(row: ProductRow): Product {
  return { id: row.id, name: row.name, description: row.description, priceCents: row.price_cents };
}

export async function listProducts(): Promise<Product[]> {
  const { rows } = await db().query<ProductRow>(
    "SELECT id, name, description, price_cents FROM products ORDER BY id",
  );
  return rows.map(product);
}

export async function getProduct(id: number): Promise<Product | null> {
  const { rows } = await db().query<ProductRow>(
    "SELECT id, name, description, price_cents FROM products WHERE id = $1",
    [id],
  );
  return rows[0] ? product(rows[0]) : null;
}

export async function cartExists(id: string): Promise<boolean> {
  const { rowCount } = await db().query("SELECT 1 FROM carts WHERE id = $1", [id]);
  return rowCount === 1;
}

export async function createCart(): Promise<string> {
  const id = randomUUID();
  await db().query("INSERT INTO carts (id) VALUES ($1)", [id]);
  return id;
}

type LineRow = { product_id: number; name: string; price_cents: number; quantity: number };

export async function getCart(id: string | null): Promise<Cart> {
  if (id === null) {
    return { id: null, lines: [], itemCount: 0, totalCents: 0 };
  }
  const { rows } = await db().query<LineRow>(
    `SELECT p.id AS product_id, p.name, p.price_cents, ci.quantity
       FROM cart_items ci JOIN products p ON p.id = ci.product_id
      WHERE ci.cart_id = $1
      ORDER BY ci.added_at, p.id`,
    [id],
  );
  const lines = rows.map((r) => ({
    productId: r.product_id,
    name: r.name,
    unitPriceCents: r.price_cents,
    quantity: r.quantity,
  }));
  return { id, lines, itemCount: itemCount(lines), totalCents: cartTotal(lines) };
}

export async function changeCart(id: string, action: CartAction): Promise<void> {
  const client = await db().connect();
  try {
    await client.query("BEGIN");
    const { rows } = await client.query<{ quantity: number }>(
      "SELECT quantity FROM cart_items WHERE cart_id = $1 AND product_id = $2 FOR UPDATE",
      [id, action.productId],
    );
    const quantity = nextQuantity(rows[0]?.quantity ?? 0, action);
    if (quantity === 0) {
      await client.query("DELETE FROM cart_items WHERE cart_id = $1 AND product_id = $2", [id, action.productId]);
    } else {
      await client.query(
        `INSERT INTO cart_items (cart_id, product_id, quantity) VALUES ($1, $2, $3)
         ON CONFLICT (cart_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity`,
        [id, action.productId, quantity],
      );
    }
    await client.query("COMMIT");
  } catch (err) {
    await client.query("ROLLBACK");
    throw err;
  } finally {
    client.release();
  }
}

// placeOrder turns the cart into an order and empties the cart. It returns
// null when the cart is empty.
export async function placeOrder(cartId: string): Promise<Order | null> {
  const cart = await getCart(cartId);
  if (cart.lines.length === 0) {
    return null;
  }
  const charged = cartTotal(cart.lines);
  const client = await db().connect();
  try {
    await client.query("BEGIN");
    const { rows } = await client.query<{ id: number; placed_at: Date }>(
      "INSERT INTO orders (charged_cents) VALUES ($1) RETURNING id, placed_at",
      [charged],
    );
    const order = rows[0];
    for (const line of cart.lines) {
      await client.query(
        `INSERT INTO order_items (order_id, product_id, name, unit_price_cents, quantity)
         VALUES ($1, $2, $3, $4, $5)`,
        [order.id, line.productId, line.name, line.unitPriceCents, line.quantity],
      );
    }
    await client.query("DELETE FROM cart_items WHERE cart_id = $1", [cartId]);
    await client.query("COMMIT");
    return { id: order.id, lines: cart.lines, chargedCents: charged, placedAt: order.placed_at };
  } catch (err) {
    await client.query("ROLLBACK");
    throw err;
  } finally {
    client.release();
  }
}

export async function getOrder(id: number): Promise<Order | null> {
  const { rows } = await db().query<{ id: number; charged_cents: number; placed_at: Date }>(
    "SELECT id, charged_cents, placed_at FROM orders WHERE id = $1",
    [id],
  );
  if (!rows[0]) {
    return null;
  }
  const items = await db().query<{ product_id: number; name: string; unit_price_cents: number; quantity: number }>(
    "SELECT product_id, name, unit_price_cents, quantity FROM order_items WHERE order_id = $1 ORDER BY id",
    [id],
  );
  return {
    id: rows[0].id,
    chargedCents: rows[0].charged_cents,
    placedAt: rows[0].placed_at,
    lines: items.rows.map((r) => ({
      productId: r.product_id,
      name: r.name,
      unitPriceCents: r.unit_price_cents,
      quantity: r.quantity,
    })),
  };
}
