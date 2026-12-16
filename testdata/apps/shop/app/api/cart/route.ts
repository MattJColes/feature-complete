import { NextResponse, type NextRequest } from "next/server";
import { parseCartAction } from "@/lib/cart.ts";
import { CART_COOKIE, cartFor, cartJSON, fail, readInput, seeOther, setCartCookie } from "@/lib/http.ts";
import { cartExists, cartIdOrNull, changeCart, getCart, getProduct } from "@/lib/store.ts";

export const dynamic = "force-dynamic";

// GET /api/cart shows a cart: the one named by ?cart_id=, else the
// browser's own.
export async function GET(req: NextRequest) {
  const named = req.nextUrl.searchParams.get("cart_id");
  const id = cartIdOrNull(named ?? req.cookies.get(CART_COOKIE)?.value);
  const known = id !== null && (await cartExists(id));
  if (named !== null && !known) {
    return fail(404, "no such cart", false);
  }
  return NextResponse.json(cartJSON(await getCart(known ? id : null)));
}

// POST /api/cart changes a cart and answers with it. The body names the
// cart with cart_id; without one it is the browser's cart, made on first
// use. See parseCartAction for the change itself.
export async function POST(req: NextRequest) {
  const { form, fields } = await readInput(req);
  if (fields === null) {
    return fail(400, "the body must be a JSON object", form);
  }
  const action = parseCartAction(fields);
  if ("error" in action) {
    return fail(400, action.error, form);
  }
  if (!(await getProduct(action.productId))) {
    return fail(404, "no such product", form);
  }
  const id = await cartFor(req, fields);
  if (id === null) {
    return fail(404, "no such cart", form);
  }
  await changeCart(id, action);
  const res = form ? seeOther("/cart") : NextResponse.json(cartJSON(await getCart(id)));
  return setCartCookie(res, id);
}
