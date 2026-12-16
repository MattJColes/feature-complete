import type { Metadata } from "next";
import { lineTotal, MAX_QUANTITY } from "@/lib/cart.ts";
import { currentCart } from "@/lib/current.ts";
import { formatCents } from "@/lib/money.ts";

export const dynamic = "force-dynamic";

export const metadata: Metadata = { title: "Cart" };

export default async function CartPage() {
  const cart = await currentCart();
  if (cart.lines.length === 0) {
    return (
      <>
        <h1>Your cart</h1>
        <p>Your cart is empty.</p>
        <p>
          <a href="/">Browse the products</a>
        </p>
      </>
    );
  }
  return (
    <>
      <h1>Your cart</h1>
      <table>
        <thead>
          <tr>
            <th scope="col">Product</th>
            <th scope="col" className="num">Price</th>
            <th scope="col">Quantity</th>
            <th scope="col" className="num">Subtotal</th>
            <th scope="col">
              <span className="sr-only">Remove</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {cart.lines.map((line) => (
            <tr key={line.productId}>
              <td>
                <a href={`/products/${line.productId}`}>{line.name}</a>
              </td>
              <td className="num">{formatCents(line.unitPriceCents)}</td>
              <td>
                <form method="post" action="/api/cart" className="inline">
                  <input type="hidden" name="action" value="set" />
                  <input type="hidden" name="product_id" value={line.productId} />
                  <input
                    type="number"
                    name="quantity"
                    min={1}
                    max={MAX_QUANTITY}
                    defaultValue={line.quantity}
                    required
                    aria-label={`Quantity of ${line.name}`}
                  />
                  <button type="submit" className="secondary">Update</button>
                </form>
              </td>
              <td className="num">{formatCents(lineTotal(line))}</td>
              <td>
                <form method="post" action="/api/cart">
                  <input type="hidden" name="action" value="remove" />
                  <input type="hidden" name="product_id" value={line.productId} />
                  <button type="submit" className="secondary" aria-label={`Remove ${line.name}`}>Remove</button>
                </form>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="total">
        Total: <strong id="cart-total">{formatCents(cart.totalCents)}</strong>
      </p>
      <p>
        <a href="/checkout">Go to checkout</a>
      </p>
    </>
  );
}
