import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { lineTotal } from "@/lib/cart.ts";
import { formatCents } from "@/lib/money.ts";
import { getOrder } from "@/lib/store.ts";

export const dynamic = "force-dynamic";

type Props = { params: Promise<{ id: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { id } = await params;
  return { title: `Order ${id}` };
}

export default async function OrderPage({ params }: Props) {
  const { id } = await params;
  const order = /^\d+$/.test(id) ? await getOrder(Number(id)) : null;
  if (!order) {
    notFound();
  }
  return (
    <>
      <h1>Thank you for your order</h1>
      <p>
        Order number <strong id="order-number">{order.id}</strong> is placed.
      </p>
      <table>
        <thead>
          <tr>
            <th scope="col">Product</th>
            <th scope="col" className="num">Quantity</th>
            <th scope="col" className="num">Subtotal</th>
          </tr>
        </thead>
        <tbody>
          {order.lines.map((line) => (
            <tr key={line.productId}>
              <td>{line.name}</td>
              <td className="num">{line.quantity}</td>
              <td className="num">{formatCents(lineTotal(line))}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="total">
        Charged: <strong id="charged-total">{formatCents(order.chargedCents)}</strong>
      </p>
      <p>
        <a href="/">Keep shopping</a>
      </p>
    </>
  );
}
