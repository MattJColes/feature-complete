import { NextResponse, type NextRequest } from "next/server";
import { lineTotal } from "./cart.ts";
import { cartExists, cartIdOrNull, createCart, type Cart } from "./store.ts";

export const CART_COOKIE = "cart_id";

// The pages post HTML forms to the same routes the JSON API uses. A form
// post gets a redirect back to a page; a JSON post gets JSON.
export type Input = { form: boolean; fields: Record<string, unknown> | null };

export async function readInput(req: NextRequest): Promise<Input> {
  const type = req.headers.get("content-type") ?? "";
  if (type.startsWith("application/x-www-form-urlencoded") || type.startsWith("multipart/form-data")) {
    const data = await req.formData();
    const fields: Record<string, unknown> = {};
    for (const [key, value] of data) {
      if (typeof value === "string") {
        fields[key] = value;
      }
    }
    return { form: true, fields };
  }
  const text = await req.text();
  if (text.trim() === "") {
    return { form: false, fields: {} };
  }
  try {
    const body: unknown = JSON.parse(text);
    if (body && typeof body === "object" && !Array.isArray(body)) {
      return { form: false, fields: body as Record<string, unknown> };
    }
  } catch {
    // Not JSON: answered as a bad request below.
  }
  return { form: false, fields: null };
}

export function fail(status: number, message: string, form: boolean): NextResponse {
  if (form) {
    return new NextResponse(message, { status, headers: { "Content-Type": "text/plain; charset=utf-8" } });
  }
  return NextResponse.json({ error: message }, { status });
}

// seeOther sends a form post on to a page.
export function seeOther(path: string): NextResponse {
  return new NextResponse(null, { status: 303, headers: { Location: path } });
}

export function setCartCookie(res: NextResponse, id: string): NextResponse {
  res.cookies.set(CART_COOKIE, id, { httpOnly: true, sameSite: "lax", path: "/", maxAge: 60 * 60 * 24 * 30 });
  return res;
}

// cartFor finds the cart a change is for: the one the body names with
// cart_id, else the browser's own, made on first use.
export async function cartFor(req: NextRequest, fields: Record<string, unknown>): Promise<string | null> {
  if (fields.cart_id !== undefined) {
    const named = cartIdOrNull(fields.cart_id);
    return named !== null && (await cartExists(named)) ? named : null;
  }
  const own = cartIdOrNull(req.cookies.get(CART_COOKIE)?.value);
  return own !== null && (await cartExists(own)) ? own : createCart();
}

export function cartJSON(cart: Cart) {
  return {
    cart_id: cart.id,
    items: cart.lines.map((l) => ({
      product_id: l.productId,
      name: l.name,
      unit_price_cents: l.unitPriceCents,
      quantity: l.quantity,
      line_total_cents: lineTotal(l),
    })),
    item_count: cart.itemCount,
    total_cents: cart.totalCents,
  };
}
