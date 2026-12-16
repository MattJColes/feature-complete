import { NextResponse } from "next/server";
import { listProducts } from "@/lib/store.ts";

export const dynamic = "force-dynamic";

// GET /api/products lists the catalogue.
export async function GET() {
  const products = await listProducts();
  return NextResponse.json({
    products: products.map((p) => ({
      id: p.id,
      name: p.name,
      description: p.description,
      price_cents: p.priceCents,
    })),
  });
}
