import type { Metadata } from "next";
import { lineTotal } from "@/lib/cart.ts";
import { currentCart } from "@/lib/current.ts";
import { formatCents } from "@/lib/money.ts";

export const dynamic = "force-dynamic";

export const metadata: Metadata = { title: "Checkout" };

export default async function CheckoutPage() {
  const cart = await currentCart();
  if (cart.lines.length === 0) {
    return (
      <>
        <h1>Checkout</h1>
        <p>Your cart is empty.</p>
        <p>
          <a href="/">Browse the products</a>
        </p>
      </>
    );
  }
  return (
    <>
      <h1>Checkout</h1>
      <table>
        <thead>
          <tr>
            <th scope="col">Product</th>
            <th scope="col" className="num">Quantity</th>
            <th scope="col" className="num">Subtotal</th>
          </tr>
        </thead>
        <tbody>
          {cart.lines.map((line) => (
            <tr key={line.productId}>
              <td>{line.name}</td>
              <td className="num">{line.quantity}</td>
              <td className="num">{formatCents(lineTotal(line))}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="total">
        Order total: <strong id="order-total">{formatCents(cart.totalCents)}</strong>
      </p>
      <form method="post" action="/api/checkout">
        <button type="submit">Place order</button>
      </form>
      <p>
        <a href="/cart">Back to cart</a>
      </p>
    </>
  );
}
