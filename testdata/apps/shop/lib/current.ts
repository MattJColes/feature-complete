import { cookies } from "next/headers";
import { CART_COOKIE } from "./http.ts";
import { cartIdOrNull, getCart, type Cart } from "./store.ts";

// currentCart is the browser's own cart, empty when it has none yet.
export async function currentCart(): Promise<Cart> {
  const jar = await cookies();
  return getCart(cartIdOrNull(jar.get(CART_COOKIE)?.value));
}
