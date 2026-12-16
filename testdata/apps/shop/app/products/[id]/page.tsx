import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { MAX_QUANTITY } from "@/lib/cart.ts";
import { formatCents } from "@/lib/money.ts";
import { getProduct } from "@/lib/store.ts";

export const dynamic = "force-dynamic";

type Props = { params: Promise<{ id: string }> };

async function load(params: Props["params"]) {
  const { id } = await params;
  return /^\d+$/.test(id) ? getProduct(Number(id)) : null;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const product = await load(params);
  return { title: product?.name ?? "Not found" };
}

export default async function ProductPage({ params }: Props) {
  const product = await load(params);
  if (!product) {
    notFound();
  }
  return (
    <>
      <h1>{product.name}</h1>
      <p>{product.description}</p>
      <p className="price">{formatCents(product.priceCents)}</p>
      <form method="post" action="/api/cart" className="inline">
        <input type="hidden" name="action" value="add" />
        <input type="hidden" name="product_id" value={product.id} />
        <label>
          Quantity{" "}
          <input type="number" name="quantity" min={1} max={MAX_QUANTITY} defaultValue={1} required />
        </label>
        <button type="submit">Add to cart</button>
      </form>
      <p>
        <a href="/">Back to products</a>
      </p>
    </>
  );
}
