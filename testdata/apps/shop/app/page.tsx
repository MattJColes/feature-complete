import { formatCents } from "@/lib/money.ts";
import { listProducts } from "@/lib/store.ts";

export const dynamic = "force-dynamic";

export default async function ProductsPage() {
  const products = await listProducts();
  return (
    <>
      <h1>Products</h1>
      <ul className="products">
        {products.map((p) => (
          <li key={p.id}>
            <a href={`/products/${p.id}`}>{p.name}</a>
            <span className="price">{formatCents(p.priceCents)}</span>
          </li>
        ))}
      </ul>
    </>
  );
}
