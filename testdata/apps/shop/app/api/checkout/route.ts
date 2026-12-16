import { NextResponse, type NextRequest } from "next/server";
import { lineTotal } from "@/lib/cart.ts";
import { CART_COOKIE, fail, readInput, seeOther } from "@/lib/http.ts";
import { cartExists, cartIdOrNull, placeOrder } from "@/lib/store.ts";

export const dynamic = "force-dynamic";

// POST /api/checkout places an order for everything in the cart, empties
// the cart and answers with what the order was charged. The body names the
// cart with cart_id; without one it is the browser's cart.
export async function POST(req: NextRequest) {
  const { form, fields } = await readInput(req);
  if (fields === null) {
    return fail(400, "the body must be a JSON object", form);
  }
  const named = fields.cart_id !== undefined;
  const id = cartIdOrNull(named ? fields.cart_id : req.cookies.get(CART_COOKIE)?.value);
  if (id === null || !(await cartExists(id))) {
    return named ? fail(404, "no such cart", form) : fail(400, "the cart is empty", form);
  }
  const order = await placeOrder(id);
  if (order === null) {
    return fail(400, "the cart is empty", form);
  }
  if (form) {
    return seeOther(`/orders/${order.id}`);
  }
  return NextResponse.json(
    {
      order_id: order.id,
      items: order.lines.map((l) => ({
        product_id: l.productId,
        name: l.name,
        unit_price_cents: l.unitPriceCents,
        quantity: l.quantity,
        line_total_cents: lineTotal(l),
      })),
      charged_cents: order.chargedCents,
    },
    { status: 201 },
  );
}
